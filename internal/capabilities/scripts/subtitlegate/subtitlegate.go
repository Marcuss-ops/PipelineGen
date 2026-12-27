// Package subtitlegate is the pure per-window subtitle preflight for the
// effective render window (ticket #137).
//
// It reuses the canonical cue-window predicate (detail.CuesWithinWindow /
// detail.UsableSubtitleSource) and freezes a deterministic certificate that
// binds asset, language, window and track/cue digest. The enqueue gate can
// verify the certificate after translation/ASR materialization so a track that
// changed between preflight and render fails as a typed stale-certificate error
// instead of a late render failure or a wrong-language fallback.
package subtitlegate

import (
	"encoding/json"
	"errors"
	"fmt"
	kgdigest "github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

const CertificateVersion = "subtitle.window.v1"

// Request is one effective render window whose subtitles must be certified.
type Request struct {
	SceneID        string `json:"scene_id"`
	AssetID        string `json:"asset_id"`
	Language       string `json:"language"`
	StartMS        int64  `json:"start_ms"`
	EndMS          int64  `json:"end_ms"`
	NoSpeech       bool   `json:"no_speech,omitempty"`
	AcceptNoSpeech bool   `json:"accept_no_speech,omitempty"`
}

// Violation is a deterministic preflight/enqueue refusal (HTTP 422 class).
type Violation struct {
	Code          string `json:"code"`
	SceneID       string `json:"scene_id,omitempty"`
	AssetID       string `json:"asset_id,omitempty"`
	Language      string `json:"language,omitempty"`
	WindowStartMS int64  `json:"window_start_ms,omitempty"`
	WindowEndMS   int64  `json:"window_end_ms,omitempty"`
	CueStartMS    int64  `json:"cue_start_ms,omitempty"`
	CueEndMS      int64  `json:"cue_end_ms,omitempty"`
	Message       string `json:"message"`
	Remediation   string `json:"remediation"`
	Retryable     bool   `json:"retryable"`
	HTTPStatus    int    `json:"http_status"`
}

func (v *Violation) Error() string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%s [%s]: %s", v.AssetCode(), v.Code, v.Message)
}

func (v *Violation) AssetCode() string {
	if v == nil {
		return ""
	}
	if v.AssetID != "" {
		return v.AssetID
	}
	return v.Language
}

type Certificate struct {
	Version       string `json:"version"`
	SceneID       string `json:"scene_id"`
	AssetID       string `json:"asset_id"`
	Language      string `json:"language"`
	StartMS       int64  `json:"start_ms"`
	EndMS         int64  `json:"end_ms"`
	TrackID       int64  `json:"track_id"`
	TrackTextHash string `json:"track_text_hash"`
	CueCount      int    `json:"cue_count"`
	CueStartMS    int64  `json:"cue_start_ms"`
	CueEndMS      int64  `json:"cue_end_ms,omitempty"`
	NoSpeech      bool   `json:"no_speech,omitempty"`
	Digest        string `json:"digest"`
}

// Issue validates the effective window and freezes the certificate. NO_SPEECH
// is accepted only when req.AcceptNoSpeech is explicitly set by policy/plan.
func Issue(req Request, track *detail.TextTrack, cues []detail.TimedCue) (Certificate, *Violation) {
	cert := Certificate{
		Version: CertificateVersion, SceneID: req.SceneID, AssetID: req.AssetID,
		StartMS: req.StartMS, EndMS: req.EndMS, NoSpeech: req.NoSpeech,
	}
	if strings.TrimSpace(req.AssetID) == "" {
		return cert, violation("asset_id_missing", req, "asset_id is required for a subtitle window certificate", "bind the scene to a clip asset")
	}
	if req.StartMS < 0 || req.EndMS < req.StartMS {
		return cert, violation("invalid_window", req, fmt.Sprintf("window [%d,%d] ms is invalid", req.StartMS, req.EndMS), "declare source_out_ms > source_in_ms >= 0")
	}
	lang, err := asset.Normalize(strings.TrimSpace(req.Language))
	if err != nil || lang == "und" {
		return cert, violation("invalid_language", req, fmt.Sprintf("language %q is not a concrete BCP-47 tag", req.Language), "use a concrete BCP-47 language such as it or en")
	}
	cert.Language = lang
	if req.NoSpeech {
		if !req.AcceptNoSpeech {
			return cert, violation("NO_SPEECH", req, "asset declares NO_SPEECH but the scene policy requires subtitles", "enable the explicit no-speech policy for this fixed/mute scene or replace the clip")
		}
		cert.CueCount = 0
		cert.Digest = certificateDigest(cert, nil)
		return cert, nil
	}
	if track == nil {
		return cert, violation("missing_track", req, fmt.Sprintf("no timed subtitle track for %q/%q", req.AssetID, lang), "materialize the requested language track on demand before enqueue")
	}
	trackLang, normErr := asset.Normalize(strings.TrimSpace(track.LanguageCode))
	if normErr != nil || !strings.EqualFold(trackLang, lang) {
		return cert, violation("language_mismatch", req, fmt.Sprintf("track language %q does not match requested %q", track.LanguageCode, lang), "select the track for the requested language; never fall back to another language")
	}
	if track.Status != detail.TextTrackReady || !track.IsCurrent {
		return cert, violation("track_not_ready", req, fmt.Sprintf("track %d status=%s is_current=%t is not READY/current", track.ID, track.Status, track.IsCurrent), "regenerate or mark the track current before rendering")
	}
	if !detail.UsableSubtitleSource(track, cues) {
		return cert, violation("track_unusable", req, fmt.Sprintf("track %d has no usable timed subtitle source (prompt/brief text or non-authoritative source)", track.ID), "regenerate the transcript for this source")
	}
	selected := detail.CuesWithinWindow(cues, req.StartMS, req.EndMS)
	if len(selected) == 0 {
		first, last := cueRange(cues)
		return cert, &Violation{
			Code: "window_empty", SceneID: req.SceneID, AssetID: req.AssetID, Language: lang,
			WindowStartMS: req.StartMS, WindowEndMS: req.EndMS,
			CueStartMS: first, CueEndMS: last,
			Message:     fmt.Sprintf("no cue overlaps window [%d,%d) ms (track cues cover %d–%d ms)", req.StartMS, req.EndMS, first, last),
			Remediation: "move the window onto the speech or regenerate the transcript; never add fictitious captions",
			Retryable:   false, HTTPStatus: 422,
		}
	}
	cert.TrackID = track.ID
	cert.TrackTextHash = trackTextHash(track)
	cert.CueCount = len(selected)
	cert.CueStartMS, cert.CueEndMS = cueRange(selected)
	cert.Digest = certificateDigest(cert, cues)
	return cert, nil
}

// Verify rejects a stale certificate after the track, cues, language or window
// changed between preflight and enqueue. A track swapped to another language
// is a distinct refusal from a cue text change.
func Verify(cert Certificate, req Request, track *detail.TextTrack, cues []detail.TimedCue) error {
	if cert.Version != CertificateVersion {
		return errorViolation("certificate_version", req, fmt.Sprintf("certificate version %q is not %q", cert.Version, CertificateVersion), "regenerate the subtitle certificate")
	}
	if cert.AssetID != req.AssetID || cert.SceneID != req.SceneID {
		return errorViolation("certificate_identity_changed", req, "certificate asset/scene identity does not match this request", "re-run subtitle preflight for this scene")
	}
	if cert.StartMS != req.StartMS || cert.EndMS != req.EndMS {
		return errorViolation("window_changed", req, fmt.Sprintf("certificate window [%d,%d] != effective window [%d,%d]", cert.StartMS, cert.EndMS, req.StartMS, req.EndMS), "re-run subtitle preflight with the frozen effective window")
	}
	if cert.NoSpeech != req.NoSpeech {
		return errorViolation("no_speech_changed", req, "NO_SPEECH declaration changed after certificate issuance", "re-run subtitle preflight")
	}
	if req.NoSpeech {
		if !req.AcceptNoSpeech {
			return errorViolation("NO_SPEECH", req, "NO_SPEECH is not accepted by the scene policy", "enable explicit no-speech policy or replace the clip")
		}
		if cert.Digest != certificateDigest(cert, nil) {
			return errorViolation("certificate_tampered", req, "NO_SPEECH certificate digest is invalid", "re-run subtitle preflight")
		}
		return nil
	}
	if track == nil {
		return errorViolation("track_missing", req, "subtitle track disappeared after preflight", "re-materialize the requested track")
	}
	trackLang, err := asset.Normalize(strings.TrimSpace(track.LanguageCode))
	if err != nil || !strings.EqualFold(trackLang, cert.Language) {
		return errorViolation("track_language_changed", req, fmt.Sprintf("track language changed from %q to %q", cert.Language, track.LanguageCode), "re-run subtitle preflight; never silently switch language")
	}
	if cert.TrackID != track.ID || cert.TrackTextHash != trackTextHash(track) {
		return errorViolation("track_changed", req, "subtitle track row/text changed after certificate issuance", "re-run preflight on the new READY track")
	}
	expected := cert
	expected.Digest = ""
	if got := certificateDigest(expected, cues); got != cert.Digest {
		return errorViolation("cues_changed", req, "subtitle cues changed after certificate issuance", "re-run preflight; the frozen cue set is no longer certified")
	}
	if !detail.UsableCuesWithinWindow(cues, req.StartMS, req.EndMS) {
		return errorViolation("window_empty", req, "no cue remains inside the effective window", "move the window onto speech")
	}
	return nil
}

// EffectiveWindow resolves [source_in, source_out) from a placement; when
// only maxDurationMS is set it starts at zero. Zero length means unbounded and
// is rejected for narrated windows because every narrated scene has a frozen
// duration after TTS.
func EffectiveWindow(sourceInMS, sourceOutMS, maxDurationMS int64) (startMS, endMS int64, bounded bool) {
	if sourceOutMS > sourceInMS && sourceInMS >= 0 {
		return sourceInMS, sourceOutMS, true
	}
	if sourceInMS > 0 && maxDurationMS > 0 {
		return sourceInMS, sourceInMS + maxDurationMS, true
	}
	if maxDurationMS > 0 {
		return 0, maxDurationMS, true
	}
	return 0, 0, false
}

func violation(code string, req Request, message, remediation string) *Violation {
	return &Violation{
		Code: code, SceneID: req.SceneID, AssetID: req.AssetID, Language: req.Language,
		WindowStartMS: req.StartMS, WindowEndMS: req.EndMS,
		Message: message, Remediation: remediation, Retryable: false, HTTPStatus: 422,
	}
}

func errorViolation(code string, req Request, message, remediation string) error {
	return violation(code, req, message, remediation)
}

func cueRange(cues []detail.TimedCue) (first, last int64) {
	for _, c := range cues {
		if strings.TrimSpace(c.Text) == "" || c.EndMs <= c.StartMs {
			continue
		}
		if first == 0 || c.StartMs < first {
			first = c.StartMs
		}
		if c.EndMs > last {
			last = c.EndMs
		}
	}
	return first, last
}

func trackTextHash(track *detail.TextTrack) string {
	if track == nil {
		return ""
	}
	body := strings.TrimSpace(track.TextHash) + "\x00" + strings.TrimSpace(track.TextContent)
	return kgdigest.SHA256String(body)
}

func certificateDigest(cert Certificate, cues []detail.TimedCue) string {
	type canonical struct {
		Version       string            `json:"version"`
		SceneID       string            `json:"scene_id"`
		AssetID       string            `json:"asset_id"`
		Language      string            `json:"language"`
		StartMS       int64             `json:"start_ms"`
		EndMS         int64             `json:"end_ms"`
		TrackID       int64             `json:"track_id"`
		TrackTextHash string            `json:"track_text_hash"`
		CueCount      int               `json:"cue_count"`
		CueStartMS    int64             `json:"cue_start_ms"`
		CueEndMS      int64             `json:"cue_end_ms"`
		NoSpeech      bool              `json:"no_speech"`
		Cues          []detail.TimedCue `json:"cues,omitempty"`
	}
	c := canonical{
		Version: cert.Version, SceneID: cert.SceneID, AssetID: cert.AssetID,
		Language: cert.Language, StartMS: cert.StartMS, EndMS: cert.EndMS,
		TrackID: cert.TrackID, TrackTextHash: cert.TrackTextHash,
		CueCount: cert.CueCount, CueStartMS: cert.CueStartMS, CueEndMS: cert.CueEndMS,
		NoSpeech: cert.NoSpeech,
	}
	if !cert.NoSpeech {
		c.Cues = detail.CuesWithinWindow(cues, cert.StartMS, cert.EndMS)
		sort.SliceStable(c.Cues, func(i, j int) bool {
			if c.Cues[i].StartMs != c.Cues[j].StartMs {
				return c.Cues[i].StartMs < c.Cues[j].StartMs
			}
			if c.Cues[i].EndMs != c.Cues[j].EndMs {
				return c.Cues[i].EndMs < c.Cues[j].EndMs
			}
			return c.Cues[i].Text < c.Cues[j].Text
		})
	}
	raw, _ := json.Marshal(c)
	return kgdigest.SHA256Bytes(raw)
}

var ErrStaleCertificate = errors.New("subtitle window certificate is stale")

// BatchResult freezes every requested window before a fan-out. A single
// violation blocks the whole set: a worker must never be enqueued for a plan
// whose other scene has an unusable track.
type BatchResult struct {
	Certificates map[string]Certificate `json:"certificates,omitempty"`
	Violations   []*Violation           `json:"violations,omitempty"`
}

// OK reports whether all windows in the batch can be enqueued.
func (b BatchResult) OK() bool { return len(b.Violations) == 0 }

// IssueAll validates all windows with one lookup seam. The lookup is supplied
// by the caller (a PostgreSQL batch read in production, a fixture in tests) so
// this validator stays pure and cannot perform I/O.
func IssueAll(requests []Request, lookup func(Request) (*detail.TextTrack, []detail.TimedCue, error)) BatchResult {
	out := BatchResult{Certificates: make(map[string]Certificate, len(requests))}
	for _, req := range requests {
		var track *detail.TextTrack
		var cues []detail.TimedCue
		if lookup != nil {
			found, foundCues, err := lookup(req)
			if err != nil {
				out.Violations = append(out.Violations, violation("track_lookup_failed", req,
					fmt.Sprintf("read subtitle track: %v", err), "retry after the media catalog is available"))
				continue
			}
			track, cues = found, foundCues
		}
		cert, violation := Issue(req, track, cues)
		if violation != nil {
			out.Violations = append(out.Violations, violation)
			continue
		}
		out.Certificates[req.SceneID] = cert
	}
	return out
}
