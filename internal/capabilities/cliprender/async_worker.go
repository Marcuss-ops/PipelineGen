package cliprender

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

const payloadKeyContinuation = "continuation"

// continuationPayload is deliberately tiny: the sealed plan and preparation
// values live in CAS, while the job row carries only this address and the
// durable submission facts.
type continuationPayload struct {
	RenderPhase  RenderPhase   `json:"render_phase"`
	Continuation *Continuation `json:"continuation,omitempty"`
}

func decodeContinuationPayload(raw json.RawMessage) (RenderPhase, *Continuation, error) {
	var envelope continuationPayload
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return "", nil, fmt.Errorf("%w: decode render payload: %v", ErrInvalidJobPayload, err)
	}
	phase := envelope.RenderPhase
	if phase == "" {
		phase = RenderPhaseSubmit
	}
	if !phase.IsValid() {
		return "", nil, fmt.Errorf("%w: unknown render_phase=%q", ErrInvalidJobPayload, phase)
	}
	if phase == RenderPhaseSequence {
		// The sequence phase is dispatched before this decoder (sequence.go);
		// reaching it here means a caller bypassed that dispatch.
		return "", nil, fmt.Errorf("%w: render_phase=%q is not a render continuation", ErrInvalidJobPayload, phase)
	}
	if phase == RenderPhaseSettle {
		if envelope.Continuation == nil {
			return "", nil, fmt.Errorf("%w: settle phase requires %s", ErrInvalidJobPayload, payloadKeyContinuation)
		}
		if err := envelope.Continuation.Validate(); err != nil {
			return "", nil, err
		}
		return phase, envelope.Continuation, nil
	}
	return phase, nil, nil
}

func preparedFromResume(doc ResumeDocument) *Prepared {
	prepared := &Prepared{
		RunID:      doc.Plan.RunID,
		Contract:   doc.Contract,
		Transcript: doc.Transcript,
		// The submit half's measured preparation phases ride the resume, so the
		// settle report can attribute the materialize/other phase walls instead
		// of reporting NOT_INSTRUMENTED for work that actually happened. The
		// phases were measured by the same owner on the same bytes, so this is
		// the same measurement, not a second one.
		Timings: doc.PreparationTimings,
		Source: &MaterializedAsset{
			AssetID: doc.Plan.Source.AssetID,
			Title:   doc.SourceTitle,
			// FromCache is TRUE by construction: the resume does not materialize
			// anything. The bytes were staged by the submit half and are still on
			// disk at LocalPath. Reporting this as a cache hit is what keeps
			// `materialization.download_bytes` honest — the historical zero-value
			// struct made the result claim a full re-download of the source
			// (e.g. "download_bytes": 26085444) that never happened, which is a
			// fabricated measurement, not a rounding difference.
			FromCache:  true,
			LocalPath:  doc.Plan.Source.Path,
			SHA256:     doc.Plan.Source.SHA256,
			SizeBytes:  doc.SourceSizeBytes,
			DurationMS: doc.Plan.DurationMS,
		},
	}
	// Same reuse fact for the optional assets: the resume stages nothing, so
	// each one is an already-materialized file (FromCache), never a download.
	if doc.Plan.Watermark != nil {
		prepared.Watermark = &MaterializedAsset{
			AssetID:   doc.Plan.Watermark.AssetID,
			LocalPath: doc.Plan.Watermark.Path,
			SHA256:    doc.Plan.Watermark.SHA256,
			FromCache: true,
		}
	}
	if doc.Plan.Background != nil && doc.Plan.Background.Mode == BackgroundModeAsset {
		prepared.Background = &MaterializedAsset{
			AssetID:   doc.Plan.Background.AssetID,
			LocalPath: doc.Plan.Background.Path,
			SHA256:    doc.Plan.Background.SHA256,
			FromCache: true,
		}
	}
	return prepared
}

func continuationResumeFolder(resolved, fallback string) string {
	if resolved != "" {
		return resolved
	}
	return fallback
}

func (w *Worker) preparePlan(ctx context.Context, req *RenderRequest, runID string, emit func(string, string, map[string]any)) (*Prepared, ClipRenderPlanV1, *SubtitleArtifact, int64, error) {
	prepareStart := time.Now()
	prepared, err := w.preparer.Prepare(ctx, req, runID)
	prepareEnd := time.Now()
	kernobs.RecordStage(ctx, kernobs.StageInfo{Stage: StageClipPrepare}, prepareStart, prepareEnd, err)
	kernobs.RecordClipPhase(ctx, kernobs.ClipPhasePrepare, prepareStart, prepareEnd, kernobs.StageStatusCompleted, err)
	if err != nil {
		return nil, ClipRenderPlanV1{}, nil, -1, fmt.Errorf("clip.render: prepare: %w", err)
	}

	runDir := filepath.Join(w.workspaceDir, "runs", runID)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return nil, ClipRenderPlanV1{}, nil, -1, fmt.Errorf("clip.render: create run directory: %w", err)
	}
	// A freshly ingested asset can reach the render before its registry row
	// has been probed (duration_ms=0). The plan cannot seal without a
	// duration, so probe the materialized bytes once instead of failing the
	// request over missing metadata.
	if prepared.Source != nil && prepared.Source.DurationMS <= 0 {
		probed, probeErr := probeDurationMS(ctx, prepared.Source.LocalPath)
		if probeErr != nil {
			// Probe is a fallback for missing registry metadata, not a second
			// gate: a synthetic/partial test materialization may have no
			// readable media, and the render boundary still rejects a plan
			// whose duration never became positive.
			emit("clip.render.source.duration.probe_failed", "source duration probe failed; keeping registry value", map[string]any{
				"error": probeErr.Error(),
			})
		} else {
			prepared.Source.DurationMS = probed
			emit("clip.render.source.duration.probed", "source duration probed from materialized bytes", map[string]any{
				"duration_ms": probed,
			})
		}
	}
	// Trim is applied BEFORE every timeline consumer: the source bytes, the
	// transcript cues, the SFX windows and the plan duration all describe the
	// same shorter clip (ticket 04).
	if req.Trim != nil {
		prepared.Source, err = w.applyTrim(ctx, prepared.Source, req.Trim, runDir)
		if err != nil {
			return nil, ClipRenderPlanV1{}, nil, -1, err
		}
		if prepared.Transcript != nil {
			prepared.Transcript.Cues = rebaseCues(prepared.Transcript.Cues, req.Trim)
		}
		emit("clip.render.source.trimmed", "source window materialized and cues rebased", map[string]any{
			"start_ms": req.Trim.StartMS, "end_ms": req.Trim.EndMS,
			"duration_ms": prepared.Source.DurationMS, "source_sha256": prepared.Source.SHA256,
		})
	}
	// A mono/incompatible source is normalized by re-encoding ONLY its audio
	// (video copied). The SFX mix already outputs contract stereo, so it owns
	// the normalization when cues are present.
	hasSoundEffects := req.Audio != nil && len(req.Audio.SoundEffects) > 0
	if !hasSoundEffects {
		before := prepared.Source.SHA256
		prepared.Source, err = w.ensureCompatibleSourceAudio(ctx, prepared.Source, prepared.Contract, runDir)
		if err != nil {
			return nil, ClipRenderPlanV1{}, nil, -1, err
		}
		if prepared.Source.SHA256 != before {
			emit("clip.render.source.audio_normalized", "source audio re-encoded to the output contract (video copied)", map[string]any{
				"source_sha256": prepared.Source.SHA256,
			})
		}
	}

	// SFX are mixed into an audio-only master BEFORE the plan is compiled.
	// The video source is untouched: the plan carries its original SHA and a
	// separate external audio asset, so RenderingGen never copies or hashes the
	// whole MP4.
	var soundEffects []ResolvedSoundEffect
	var externalAudio *MaterializedAsset
	if hasSoundEffects {
		soundEffects, err = w.resolveSoundEffects(ctx, req, prepared.Source.DurationMS)
		if err != nil {
			return nil, ClipRenderPlanV1{}, nil, -1, err
		}
		externalAudio, err = w.applySoundEffects(ctx, prepared.Source, soundEffects, runDir)
		if err != nil {
			return nil, ClipRenderPlanV1{}, nil, -1, err
		}
		emit("clip.render.sound_effects.mixed", "sound effects mixed into an audio-only master", map[string]any{
			"cue_count": len(soundEffects), "audio_sha256": externalAudio.SHA256,
		})
	}
	var subtitleArtifact *SubtitleArtifact
	subtitleCompileMS := int64(-1)
	if req.Subtitles.Enabled {
		if w.subtitles == nil {
			return nil, ClipRenderPlanV1{}, nil, -1, fmt.Errorf("%w: subtitles.enabled=true but no SubtitleCompiler is wired", ErrSubtitleCompileUnavailable)
		}
		subtitleCompileStart := time.Now()
		subtitleArtifact, err = w.subtitles.Compile(ctx, SubtitleCompileInput{
			RunID: runID, AssetID: req.SourceAssetID, Language: prepared.Transcript.Language,
			Mode: req.Subtitles.Mode, StyleID: req.Subtitles.StyleID, Style: req.Subtitles.Style,
			Cues:           prepared.Transcript.Cues,
			ClipDurationMS: prepared.Source.DurationMS, SourceSHA256: prepared.Source.SHA256, OutputDir: runDir,
			CanvasWidth: req.Output.Width, CanvasHeight: req.Output.Height,
		})
		kernobs.RecordStage(ctx, kernobs.StageInfo{Stage: StageClipSubtitles}, subtitleCompileStart, time.Now(), err)
		if err != nil {
			return nil, ClipRenderPlanV1{}, nil, -1, fmt.Errorf("clip.render: compile subtitles: %w", err)
		}
		subtitleCompileMS = time.Since(subtitleCompileStart).Milliseconds()
		emit("clip.render.subtitles.compiled", "ASS artifact compiled", map[string]any{
			"path": subtitleArtifact.LocalPath, "sha256": subtitleArtifact.SHA256,
			"mode": subtitleArtifact.Mode, "cue_count": len(prepared.Transcript.Cues),
		})
	}

	var overlayInput *PlanOverlayInput
	if len(req.Overlays) > 0 {
		if w.overlayResolver == nil {
			return nil, ClipRenderPlanV1{}, nil, -1, fmt.Errorf("clip.render: overlay declared but no OverlaySegmentResolver is wired")
		}
		// EVERY declared lineage is resolved and sealed, or the render fails
		// closed: compositing a subset would ship a clip that silently lost an
		// overlay the caller declared. Lineages of one fan-out share a
		// render_key, so the resolver memoizes and the segment is hashed once.
		segments := make([]PlanOverlayInputSegment, 0, len(req.Overlays))
		for i, lineage := range req.Overlays {
			segment, resolveErr := w.overlayResolver.Resolve(ctx, OverlayResolveInput{RenderJobID: lineage.RenderJobID, RenderKey: lineage.RenderKey})
			if resolveErr != nil {
				return nil, ClipRenderPlanV1{}, nil, -1, fmt.Errorf("clip.render: resolve overlay segment %d: %w", i, resolveErr)
			}
			if segment == nil || segment.LocalPath == "" || segment.SHA256 == "" {
				return nil, ClipRenderPlanV1{}, nil, -1, fmt.Errorf("clip.render: overlay resolver returned an invalid segment %d", i)
			}
			startMS, endMS := (lineage.StartUS+500)/1000, (lineage.EndUS+500)/1000
			segments = append(segments, PlanOverlayInputSegment{Segment: segment, StartMS: startMS, EndMS: endMS})
			emit("clip.render.overlay.single_pass", "overlay composited inside the Chronon render pass (single encode)", map[string]any{
				"render_job_id": lineage.RenderJobID, "render_key": lineage.RenderKey,
				"sha256": segment.SHA256, "start_ms": startMS, "end_ms": endMS,
			})
		}
		overlayInput = &PlanOverlayInput{Segments: segments}
	}

	var watermarkSpec *WatermarkSpec
	if req.Watermark != nil && req.Watermark.Enabled {
		watermarkSpec = req.Watermark
	}
	plan, err := Compile(CompileInput{
		RunID: runID, Source: prepared.Source, DurationMS: prepared.Source.DurationMS,
		Watermark: prepared.Watermark, WatermarkSpec: watermarkSpec, Background: prepared.Background,
		BackgroundMode: req.Background.Mode, BackgroundKind: prepared.BackgroundKind,
		BackgroundBlurPX: req.Background.BlurPX, BackgroundZoom: req.Background.Zoom,
		Subtitles: subtitleArtifact, SubtitlesStyle: req.Subtitles.Style,
		Cues: prepared.Transcript.Cues, Contract: prepared.Contract, AudioMode: req.Audio.Mode,
		Style: req.Style, Trim: req.Trim,
		Overlay: overlayInput, OutputPath: filepath.Join(runDir, "rendered-clip.mp4"),
		ForegroundScalePercent: req.Output.ForegroundScalePercent,
		SourceFrame:            req.Output.SourceFrame,
		Effects:                req.Output.Effects, Grid: req.Output.Grid,
		SoundEffects:  soundEffects,
		ExternalAudio: externalAudio,
		LightLeak:     req.LightLeak,
	})
	if err != nil {
		return nil, ClipRenderPlanV1{}, nil, -1, fmt.Errorf("clip.render: compile plan: %w", err)
	}
	return prepared, plan, subtitleArtifact, subtitleCompileMS, nil
}
