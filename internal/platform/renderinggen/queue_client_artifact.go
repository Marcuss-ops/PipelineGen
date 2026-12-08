// queue_client_artifact.go owns the artifact projection between the queue's
// wire type and the script capability's projection, including the verbatim
// relay of RenderingGen's complete structural certification (output_facts).
//
// Split out of queue_client.go to stay under the strict per-file line cap;
// the behavior is unchanged.
package renderinggen

import (
	"encoding/json"
	"fmt"
	"strings"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	renderqueue "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	queueclient "github.com/Marcuss-ops/RenderingGen/queue/client"
)

// toScriptArtifact projects a queue artifact onto the script capability's
// artifact. It returns an error when a structural sidecar (provenance or
// output facts) cannot be re-marshalled: a nil raw message means "the worker
// sent nothing", so a marshal failure must never be reported as that absence.
func toScriptArtifact(in *queueclient.Artifact) (*renderqueue.RenderArtifact, error) {
	if in == nil {
		return nil, nil
	}
	outputFacts, err := rawOutputFacts(in.OutputFacts)
	if err != nil {
		return nil, fmt.Errorf("project artifact %q output facts: %w", in.ID, err)
	}
	provenance, err := rawArtifactProvenance(in.Provenance)
	if err != nil {
		return nil, fmt.Errorf("project artifact %q provenance: %w", in.ID, err)
	}
	out := &renderqueue.RenderArtifact{
		ID:                 in.ID,
		Kind:               in.Kind,
		StorageKey:         in.StorageKey,
		URL:                in.ArtifactURL,
		SHA256:             in.ArtifactHash,
		MimeType:           in.ContentType,
		SizeBytes:          in.SizeBytes,
		Width:              in.Width,
		Height:             in.Height,
		FPSNum:             in.FPSNum,
		FPSDen:             in.FPSDen,
		FrameCount:         in.FrameCount,
		DurationUS:         in.DurationUS,
		ProfileID:          in.ProfileID,
		ExtradataSHA256:    outputFactsExtradata(in.OutputFacts),
		CopyEligible:       in.CopyEligible,
		Codec:              in.Codec,
		CodecProfile:       in.CodecProfile,
		Container:          in.Container,
		PixelFormat:        in.PixelFormat,
		AudioStreams:       in.AudioStreams,
		OutputFacts:        outputFacts,
		Provenance:         provenance,
		ClosedGOP:          in.ClosedGOP,
		FirstFrameKeyframe: in.FirstFrameKeyframe,
		RenderMS:           metricMillis(in.Metrics, "render_ms"),
		EncodeMS:           metricMillisEitherMSPrecise(in.Metrics, "encode_ms", "chronon_job_encoder_finalize_ms", "chronon_exclusive_wall_timeline_encoder_drain_finalize_ms"),
		MaterializeMS:      metricMillisEitherPrecise(in.Metrics, "materialize_ms", "materialize_us", "asset_materialize_ms"),
		PlanMS:             metricMillisEitherPrecise(in.Metrics, "overlay_compile_ms", "overlay_compile_us", "plan_ms"),
		ProbeMS:            metricMillisEitherPrecise(in.Metrics, "probe_ms", "probe_us", "chronon_job_ffprobe_ms"),
		HashMS:             metricMillisEitherPrecise(in.Metrics, "sha256_ms", "sha256_us", "chronon_job_sha256_ms"),
		UploadMS:           metricMillisEitherPrecise(in.Metrics, "objectstore_upload_ms", "objectstore_upload_us", ""),
		DrivePublishMS:     metricMillisEither(in.Metrics, "drive_publish_ms", "drive_upload_us"),
		Backend:            in.Backend,
		ChrononVersion:     in.ChrononVersion,
		DriveFileID:        in.DriveFileID,
		DriveLink:          in.DriveLink,
		Metrics:            in.Metrics,
		ChrononTelemetry:   in.ChrononTelemetry,
		// Raw deep-profile sidecar reference (content-addressed preservation).
		ChrononTimingStorageKey:  in.ChrononTimingStorageKey,
		ChrononTimingURL:         in.ChrononTimingURL,
		ChrononTimingSHA256:      in.ChrononTimingSHA256,
		ChrononTimingSizeBytes:   in.ChrononTimingSizeBytes,
		ChrononTimingContentType: in.ChrononTimingContentType,
	}
	if in.OutputFacts != nil {
		for _, segment := range in.OutputFacts.BatchSegments {
			segmentFacts, err := rawOutputFacts(segment.OutputFacts)
			if err != nil {
				return nil, fmt.Errorf("project artifact %q batch segment %q facts: %w", in.ID, segment.ItemID, err)
			}
			artifact := &renderqueue.RenderArtifact{
				Kind: "segment", StorageKey: segment.SHA256, SHA256: segment.SHA256,
				URL: segment.ArtifactURL, MimeType: "video/mp4", SizeBytes: segment.SizeBytes,
				Width: segment.Width, Height: segment.Height, FrameCount: segment.FrameCount,
				DurationUS: segment.DurationUS, OutputFacts: segmentFacts,
				FirstFrameKeyframe: segment.FirstFrameKeyframe, ClosedGOP: segment.ClosedGOP,
				CopyEligible: segment.CopyEligible, Backend: in.Backend, ChrononVersion: in.ChrononVersion,
			}
			if segment.CopyEligible {
				artifact.ProfileID = in.ProfileID
			}
			if facts := segment.OutputFacts; facts != nil {
				artifact.ExtradataSHA256 = strings.ToLower(strings.TrimSpace(facts.CodecConfigSHA256))
				artifact.FPSNum, artifact.FPSDen = facts.FPSNum, facts.FPSDen
				artifact.Container, artifact.Codec = facts.Container, facts.VideoCodec
				artifact.CodecProfile, artifact.PixelFormat = facts.VideoProfile, facts.PixelFormat
				artifact.AudioStreams = facts.AudioStreams
			}
			out.BatchSegments = append(out.BatchSegments, renderqueue.OverlayItemRenderReference{
				ItemID: segment.ItemID, Status: renderqueue.RenderQueueStateCompleted, Artifact: artifact,
			})
		}
	}
	return out, nil
}

// rawArtifactProvenance relays the import-item provenance verbatim. A nil
// provenance stays nil (the worker sent none); a marshal failure is an error.
// outputFactsExtradata projects the certified avcC identity. A legacy worker
// that sent no fact set yields empty, which the overlay cache treats as
// "unverifiable" and refuses to store.
func outputFactsExtradata(facts *queueclient.OutputFacts) string {
	if facts == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(facts.CodecConfigSHA256))
}

func rawArtifactProvenance(provenance *queueclient.ArtifactProvenance) (json.RawMessage, error) {
	if provenance == nil {
		return nil, nil
	}
	raw, err := json.Marshal(provenance)
	if err != nil {
		return nil, fmt.Errorf("marshal artifact provenance: %w", err)
	}
	return raw, nil
}

// rawOutputFacts relays the queue's complete structural certification verbatim.
// The fact set is owned by the rendering boundary, so this projection must not
// re-declare its shape: it marshals the wire object into raw JSON that the
// consumer decodes into its own capability-local struct. A nil fact set stays
// nil (a legacy worker), never an empty object; a marshal failure is an error,
// never a nil that would masquerade as "legacy worker".
func rawOutputFacts(facts *queueclient.OutputFacts) (json.RawMessage, error) {
	if facts == nil {
		return nil, nil
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return nil, fmt.Errorf("marshal output facts: %w", err)
	}
	return raw, nil
}

// decodeCertifiedFacts decodes the raw certification relayed by the script
// artifact into the capability-local fact set. Absent (nil) means the boundary
// certified only the flat summary, which is valid; malformed is an error.
func decodeCertifiedFacts(raw json.RawMessage) (*cliprender.OutputFacts, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var facts cliprender.OutputFacts
	if err := json.Unmarshal(raw, &facts); err != nil {
		return nil, err
	}
	return &facts, nil
}
