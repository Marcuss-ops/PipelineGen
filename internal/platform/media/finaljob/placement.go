package finaljob

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
)

// Placement identity: a second placement of already-certified bytes is a remux, not a
// render, and it carries its own container identity.
// derivePlacement certifies a second placement of already-certified bytes. The
// assembler binds every placement to its OWN asset with the exact frame span
// (r66: `manifest binding is not exact` when two placements shared one), and
// the plan refuses two assets with one canonical identity (r55), so a duplicate
// placement needs distinct bytes. It does NOT need a second encode: the
// pictures already exist in the fragment this placement repeats, and copying
// them into a tagged container costs a remux instead of a render.
func (p *SegmentPreparer) derivePlacement(ctx context.Context, request segment.VideoSegmentRequest, assetID string, durationUS int64, role string) (map[string]any, error) {
	reuseSHA := strings.ToLower(strings.TrimSpace(request.ReuseFromSHA256))
	tag := strings.TrimSpace(request.PlacementTag)
	// The certified input SHA fully identifies copied packets; no encoder runs.
	cacheKey := p.fragmentCacheKey(request, reuseSHA, "packet-copy")
	if p.cacheDir != "" {
		unlock, err := p.lockFragment(ctx, cacheKey)
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	if cachedPath, cachedSHA, cachedSize, ok := p.cachedFragment(cacheKey, request.FrameCount, durationUS, finalJobFragmentExtradata(request)); ok {
		ref, publishErr := p.publishVerified(ctx, assetID, cachedPath, cachedSHA, cachedSize)
		if publishErr == nil {
			p.rememberFragmentPath(cachedSHA, cachedPath)
			return p.finishFragment(ctx, request, ref, role, cachedSHA, cachedSize, durationUS,
				finalJobSegmentWindow{
					segmentID: request.SegmentID, sourceSHA: reuseSHA, path: finalJobWindowDerived,
					frames: request.FrameCount, bytes: cachedSize,
				},
				func(s *finalJobSegmentStats) { s.segments++; s.derived++ }), nil
		}
	}
	tmpDir, err := os.MkdirTemp("", "velox-final-derived-")
	if err != nil {
		return nil, fmt.Errorf("create derived placement staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	downloaded := time.Duration(0)
	sourcePath := p.fragmentPath(reuseSHA)
	if sourcePath == "" {
		// The reusable fragment came from an earlier run: its certified bytes
		// are already published, so they are fetched once instead of encoded.
		if strings.TrimSpace(request.ReuseFromURI) == "" {
			return nil, fmt.Errorf("placement %q cannot reuse fragment %q: no local copy and no certified URI", tag, reuseSHA)
		}
		sourcePath = filepath.Join(tmpDir, "reused.mp4")
		started := time.Now()
		if err := p.downloadReusedFragment(ctx, request.ReuseFromURI, reuseSHA, sourcePath); err != nil {
			return nil, err
		}
		downloaded = time.Since(started)
	}
	outPath := filepath.Join(tmpDir, "placement.mp4")
	encodeStarted := time.Now()
	if err := p.remuxTaggedFragment(ctx, sourcePath, outPath, tag); err != nil {
		return nil, err
	}
	remuxed := time.Since(encodeStarted)
	// The remux copies certified packets: the container is new, the frames are
	// not. A probe here would re-certify the source it was copied from.
	sha, size, err := p.verifyLocalFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("hash derived placement: %w", err)
	}
	if strings.EqualFold(sha, reuseSHA) {
		return nil, fmt.Errorf("derived placement %q still certifies the bytes of %q; the container tag did not reach the object", tag, reuseSHA)
	}
	publishStarted := time.Now()
	ref, err := p.publishVerified(ctx, assetID, outPath, sha, size)
	if err != nil {
		return nil, fmt.Errorf("publish derived placement to HTTPS Objectstore: %w", err)
	}
	published := time.Since(publishStarted)
	p.storeFragment(cacheKey, outPath, sha, size, request.FrameCount, durationUS, finalJobFragmentExtradata(request))
	if p.cacheDir != "" {
		p.rememberFragmentPath(sha, filepath.Join(p.cacheDir, cacheKey[:2], cacheKey+".mp4"))
	}
	return p.finishFragment(ctx, request, ref, role, sha, size, durationUS,
		finalJobSegmentWindow{
			segmentID: request.SegmentID, sourceSHA: reuseSHA, path: finalJobWindowDerived,
			frames: request.FrameCount, downloadMS: downloaded.Milliseconds(),
			// A remux is not an encode of new pictures, and saying so here is
			// the point of the lane: new bytes, same frames.
			encodeMS: remuxed.Milliseconds(), publishMS: published.Milliseconds(), bytes: size,
		},
		func(s *finalJobSegmentStats) {
			s.segments++
			s.derived++
			s.downloadMS += downloaded.Milliseconds()
			// The remux is reported as encode time so a run's receipt keeps one
			// meaning per field: "time spent producing fragment bytes".
			s.encodeMS += remuxed.Milliseconds()
			s.publishMS += published.Milliseconds()
			s.bytes += size
		}), nil
}

func finalJobSourceIsExactPreparedFragment(source map[string]any, request segment.VideoSegmentRequest, durationUS int64) bool {
	// Two profiles certify an assembly input: the canonical V1 lane (a
	// libx264 encode) and the V3 video-only lane (a clip.render output
	// certified with no audio, 1/90000 and the canonical avcC). Both are
	// packet-copy compatible; anything else must go through prepare.
	profile := strings.TrimSpace(stringValue(source["profile_id"]))
	profileCertified := strings.EqualFold(profile, finalJobSegmentProfile) ||
		strings.EqualFold(profile, kernelmedia.OverlayVideoOnlyProfileID)
	// A declared time base is authoritative when present: the reuse lane
	// republishes the source container as-is (no remux), so a source carrying a
	// scale the plan does not declare would make the plan's identity statement
	// false. An absent fact falls through to the copy lane, which forces the
	// delivery scale.
	if timeBase := strings.TrimSpace(stringValue(source["time_base"])); timeBase != "" && !finalJobSourceTimeBaseCertified(timeBase) {
		return false
	}
	// Reuse AS-IS is allowed only when the certificate says the bytes are
	// video-only: the fragment stream never carries audio, and this lane does
	// not remux, so an audio track would be republished untouched. The V1
	// profile is the assembly input profile and does not by itself mean
	// video-only, so a V1 source must declare audio_streams=0 (our own prepared
	// refs do). Anything else falls through to the copy lane, which drops audio
	// with -an and re-certifies the result.
	if !strings.EqualFold(profile, kernelmedia.OverlayVideoOnlyProfileID) {
		if _, declared := source["audio_streams"]; !declared || int64Value(source["audio_streams"]) != 0 {
			return false
		}
	}
	return profileCertified &&
		strings.EqualFold(strings.TrimSpace(stringValue(source["extradata_sha256"])), finalJobFragmentExtradata(request)) &&
		boolFromAny(source["copy_eligible"]) && boolFromAny(source["first_frame_keyframe"]) && boolFromAny(source["closed_gop"]) &&
		request.SourceInUS == 0 && int64Value(source["source_in_us"]) == 0 && int64Value(source["duration_us"]) == durationUS &&
		int64Value(source["frame_count"]) == request.FrameCount &&
		int64Value(source["width"]) == int64(finalJobDelivery.Width) && int64Value(source["height"]) == int64(finalJobDelivery.Height) &&
		int64Value(source["fps_num"]) == finalJobSegmentFPS && int64Value(source["fps_den"]) == int64(finalJobDelivery.FPS.Den)
}

func finalJobPreparedRef(base map[string]any, sha string, size, durationUS int64, request segment.VideoSegmentRequest) map[string]any {
	ref := make(map[string]any, len(base)+13)
	for key, value := range base {
		ref[key] = value
	}
	ref["sha256"], ref["size_bytes"], ref["duration_us"] = strings.ToLower(sha), size, durationUS
	ref["duration_ms"], ref["frame_count"] = (durationUS+999)/1000, request.FrameCount
	ref["mime"], ref["kind"] = "video/mp4", "video"
	ref["profile_id"], ref["copy_eligible"] = finalJobSegmentProfile, true
	// The decoder configuration is part of the certificate, not a detail of
	// the encoder: the remote mux pins the first copied source's SPS/PPS as the
	// output configuration and rejects every later source that differs. Two
	// fragments are therefore only interchangeable when their avcC is the same
	// bytes, which is the handoff identity this request carries — the canonical
	// libx264 stream unless the whole plan was proven to be one copyable lane.
	ref["extradata_sha256"] = finalJobFragmentExtradata(request)
	ref["first_frame_keyframe"], ref["closed_gop"] = true, true
	// The fragment is video-only (the final audio is a separate asset), so the
	// reference SAYS so instead of leaving a consumer to infer it from the
	// profile: reuse-as-is and the remote gate both key on this fact.
	ref["audio_streams"] = int64(0)
	ref["width"], ref["height"] = finalJobDelivery.Width, finalJobDelivery.Height
	ref["fps_num"], ref["fps_den"] = finalJobSegmentFPS, int64(1)
	ref["timeline_revision"], ref["timeline_sha256"] = request.TimelineRevision, strings.ToLower(request.TimelineSHA256)
	ref["timeline_start_frame"] = request.TimelineStartFrame
	return ref
}

// finalJobPreparedAssetID is the WORK identity of the published fragment: the
// source bytes, the exact window inside them and the number of frames. It
// deliberately excludes the segment id and the timeline position, because the
// assembler binds a placement to the SEGMENT (unique segment_id + position) and
// the asset to the BYTES (unique asset_id + asset_key). Two placements of the
// same pictures are one asset referenced twice, not two assets that happen to
// carry the same hash: the remote resolver rejects two ids sharing one asset_key
// and the render plan refuses two assets with one canonical identity.
func finalJobPreparedAssetID(request segment.VideoSegmentRequest, sourceSHA string) string {
	material := fmt.Sprintf("%s\n%d\n%d", strings.ToLower(sourceSHA), request.SourceInUS, request.FrameCount)
	if tag := strings.TrimSpace(request.PlacementTag); tag != "" {
		// A tagged placement certifies DIFFERENT bytes, so it is a different
		// object and must never reuse the untagged asset id.
		material += "\nplacement:" + tag
	}
	return "final-fragment-" + digest.SHA256String(material)[:32]
}

// finalJobSourceTimeBaseCertified reports whether a source's video-track time
// base is one a 24 fps assembly-ready source may legitimately carry. Two
// authorities are accepted: the delivery grid (1/90000) and x264's container
// time base (1/(fps*512) = 1/12288 at 24 fps), which is what the overlay batch
// encoder writes unless a timescale override is requested. The track timescale
// is metadata, not a copy-safety fact: every fragment is remuxed with
// -video_track_timescale 90000 before it is published, while GOP, B-frames,
// start time and duration remain the gate. Any other time base fails closed.
func finalJobSourceTimeBaseCertified(timeBase string) bool {
	raw := strings.TrimSpace(timeBase)
	num, den, found := strings.Cut(raw, "/")
	if !found {
		return false
	}
	n, numErr := strconv.Atoi(strings.TrimSpace(num))
	d, denErr := strconv.Atoi(strings.TrimSpace(den))
	if numErr != nil || denErr != nil {
		return false
	}
	// The accepted scales are one kernel declaration: the stock probe asks the
	// same question, and a lane that admits a third scale must admit it there
	// too or a source can be certified at ingest and refused at handoff.
	return kernelmedia.AssemblyVideoTimeBaseAccepted(n, d)
}

// --- fragment probe: the facts the copy and reuse gates read ---

// Fragment probe: read the facts the reuse gate and the copy gate need off the
// container itself, without trusting what its metadata claims.
// frames is the frame count the bytes prove: the certified encoder contract (no
// B-frames) makes packet order equal display order, so the packet count IS the
// frame count.
func (p finalJobFragmentProbe) frames() int64 { return p.packets }

// needsDeliveryGeometry reports whether the encode still has to rebuild the
// delivery geometry (1920x1080, 24/1, yuv420p) or only has to cut the window.
func (p finalJobFragmentProbe) needsDeliveryGeometry() bool {
	return !finalJobDeliveryMatches(p.width, p.height, p.avgFPS, p.pixelFmt)
}

func (p finalJobFragmentProbe) certify(frameCount int64) error {
	return p.certifyFragment(kernelmedia.CanonicalVideoExtradataSHA256, frameCount)
}

// certifyFragment is the fragment certificate for ONE handoff identity: the
// emitted bytes must carry that exact avcC, start at zero, cover the requested
// frames and keep the closed fixed GOP. The identity is threaded through because
// the remote copy-only mux compares each input against the first input's
// decoder configuration, not against a global constant: a fragment is only
// interchangeable with its siblings.
func (p finalJobFragmentProbe) certifyFragment(identity string, frameCount int64) error {
	if !p.streamOK {
		return fmt.Errorf("prepared fragment stream does not match %s", finalJobSegmentProfile)
	}
	if p.videoStreams != 1 {
		return fmt.Errorf("prepared fragment carries %d video streams; an assembly input is exactly one", p.videoStreams)
	}
	if p.audioStreams != 0 {
		// The final audio is a separate asset: an audio track inside a fragment
		// would be inherited by the packet-copy mux and duplicated per segment.
		return fmt.Errorf("prepared fragment carries %d audio stream(s); an assembly input is video-only", p.audioStreams)
	}
	// The stream facts above are what the profile DECLARES; the avcC is what
	// the bytes actually carry, and it is the one identity the copy-only mux
	// compares exactly. A source whose profile/level/geometry match but whose
	// SPS/PPS differ would be accepted here, cut by packet copy, and then
	// rejected on the remote side against the segment that came before it.
	if !strings.EqualFold(p.extradataSHA256, identity) {
		return fmt.Errorf("prepared fragment decoder configuration is %q, want the handoff avcC %s",
			p.extradataSHA256, identity)
	}
	if !p.startAtZero {
		return fmt.Errorf("prepared fragment does not start at timestamp zero")
	}
	if p.declaredKnown && p.declaredCount != frameCount {
		return fmt.Errorf("prepared fragment has %q frames; expected %d", p.declaredFrames, frameCount)
	}
	if expected := kernelmedia.FrameDurationUS(frameCount); p.durationUS < expected-1_000 || p.durationUS > expected+1_000 {
		return fmt.Errorf("prepared fragment duration does not match its frame count")
	}
	if !p.gopCloses(frameCount) {
		return fmt.Errorf("prepared fragment GOP is not closed and fixed over %d frames", frameCount)
	}
	if p.packets != frameCount {
		return fmt.Errorf("prepared fragment keyframe probe returned %d frames; expected %d", p.packets, frameCount)
	}
	return nil
}

// sourceContractCertifies reports the SOURCE-side facts a packet copy depends
// on: one video stream that already carries the delivery geometry and the ONE
// decoder configuration this handoff uses, a zero start, and a declared frame
// count that agrees with the packets. It is deliberately separate from the GOP
// cadence check so the census can answer "which fact failed" instead of one
// opaque "not certified".
func (p finalJobFragmentProbe) sourceContractOK() bool {
	if !p.streamOK || !p.startAtZero {
		return false
	}
	if p.declaredKnown && p.declaredCount != p.frames() {
		return false
	}
	expected := kernelmedia.FrameDurationUS(p.frames())
	return p.durationUS >= expected-1_000 && p.durationUS <= expected+1_000
}

// gopCloses reports whether the bytes carry an IDR at frame 0 and at every GOP
// boundary through frameCount. A window that starts on a GOP boundary can then
// be cut by packet copy without decoding: its first packet is a keyframe and no
// later packet references a picture that was left behind.
func (p finalJobFragmentProbe) gopCloses(frameCount int64) bool {
	for index := int64(0); index < frameCount; index++ {
		shouldKey := index == 0 || index%finalJobSegmentGOP == 0
		if p.keyframeAt[index] != shouldKey {
			return false
		}
	}
	return true
}

type finalJobFragmentProbe struct {
	streamOK        bool
	extradataSHA256 string
	startAtZero     bool
	// videoStreams/audioStreams are the container's stream counts. A fragment
	// is video-only by contract, and the probe sees the WHOLE container so the
	// certificate can enforce it: selecting v:0 before counting streams made the
	// "no audio streams" half of the certificate unreachable.
	videoStreams   int
	audioStreams   int
	declaredFrames string
	declaredCount  int64
	declaredKnown  bool
	durationUS     int64
	keyframeAt     map[int64]bool
	packets        int64
	width          int
	height         int
	avgFPS         string
	pixelFmt       string
}

func probeFinalJobFragment(ctx context.Context, path string) (finalJobFragmentProbe, error) {
	var probe finalJobFragmentProbe
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		return probe, fmt.Errorf("ffprobe is required to certify prepared final-job fragments: %w", err)
	}
	// No -select_streams: the certificate must also see the streams it forbids.
	// The packet list is filtered by stream_index below, so the frame count still
	// comes from the video stream alone.
	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error",
		"-show_streams", "-show_format", "-show_entries", "packet=flags,stream_index",
		// The data hash covers the decoder configuration, so the probe can
		// answer the exact question the remote mux asks instead of trusting
		// the stream header's opinion of itself.
		"-show_data_hash", "sha256", "-of", "json", path)
	data, err := cmd.Output()
	if err != nil {
		return probe, fmt.Errorf("probe prepared fragment: %w", err)
	}
	var decoded struct {
		Streams []struct {
			Index     int    `json:"index"`
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Profile   string `json:"profile"`
			Level     int    `json:"level"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			PixelFmt  string `json:"pix_fmt"`
			AvgFPS    string `json:"avg_frame_rate"`
			Frames    string `json:"nb_frames"`
			Duration  string `json:"duration"`
			BFrames   int    `json:"has_b_frames"`
			TimeBase  string `json:"time_base"`
			StartTime string `json:"start_time"`
			Extradata string `json:"extradata_hash"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Packets []struct {
			Flags       string `json:"flags"`
			StreamIndex int    `json:"stream_index"`
		} `json:"packets"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return probe, fmt.Errorf("decode prepared fragment probe: %w", err)
	}
	videoPos := -1
	for pos, candidate := range decoded.Streams {
		switch strings.ToLower(strings.TrimSpace(candidate.CodecType)) {
		case "video":
			probe.videoStreams++
			if videoPos < 0 {
				videoPos = pos
			}
		case "audio":
			probe.audioStreams++
		}
	}
	if videoPos < 0 {
		return probe, fmt.Errorf("prepared fragment carries no video stream")
	}
	s := decoded.Streams[videoPos]
	probe.width, probe.height = s.Width, s.Height
	probe.avgFPS, probe.pixelFmt = s.AvgFPS, s.PixelFmt
	probe.streamOK = strings.EqualFold(s.CodecName, finalJobDelivery.VideoCodec) &&
		strings.EqualFold(s.Profile, finalJobDelivery.VideoProfile) && s.Level == finalJobDeliveryLevelCode() &&
		finalJobDeliveryMatches(s.Width, s.Height, s.AvgFPS, s.PixelFmt) && s.BFrames == 0 &&
		finalJobSourceTimeBaseCertified(s.TimeBase)
	probe.extradataSHA256 = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s.Extradata), "SHA256:"))
	probe.startAtZero = strings.TrimSpace(s.StartTime) == "0.000000"
	probe.declaredFrames = strings.TrimSpace(s.Frames)
	if count, parseErr := strconv.ParseInt(probe.declaredFrames, 10, 64); parseErr == nil {
		probe.declaredCount, probe.declaredKnown = count, true
	}
	// The assembly drops source audio and carries one separate final audio
	// track. Use the video stream duration here: MP4 format duration can be
	// slightly longer when AAC packet padding extends past the last video frame,
	// which does not make the video source non-copyable.
	if seconds, parseErr := strconv.ParseFloat(strings.TrimSpace(s.Duration), 64); parseErr == nil {
		probe.durationUS = int64(seconds * float64(time.Second) / float64(time.Microsecond))
	}
	probe.keyframeAt = make(map[int64]bool, len(decoded.Packets))
	var videoPackets int64
	for _, packet := range decoded.Packets {
		if packet.StreamIndex != s.Index {
			continue
		}
		if strings.Contains(strings.ToUpper(strings.TrimSpace(packet.Flags)), "K") {
			probe.keyframeAt[videoPackets] = true
		}
		videoPackets++
	}
	probe.packets = videoPackets
	if probe.durationUS == 0 && probe.packets > 0 {
		// With no stream duration in the container, the certified fixed 24 fps
		// stream's packet count is the duration authority.
		probe.durationUS = kernelmedia.FrameDurationUS(probe.packets)
	}
	return probe, nil
}
