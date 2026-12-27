package script

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func (h *HandlerGenerate) collectPreflightBackground(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	for index, item := range env.Items {
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		mode := ""
		assetID := ""
		if background := item.Output.Render.Background; background != nil {
			mode = strings.ToLower(strings.TrimSpace(background.Mode))
			assetID = strings.TrimSpace(background.AssetID)
		}
		if mode == "none" || mode == "blur_source" {
			continue
		}
		// An explicit asset is the author's decision: an unavailable one is a
		// hard error. A plate the policy picks is a preference: an unavailable
		// one must fall back (or be dropped), never block a job that never asked
		// for it. Conflating the two is what turned one dead Drive file into a
		// refusal of every payload (ticket 01, 2026-12-12).
		explicitAsset := assetID != ""
		if !explicitAsset {
			if h.preflightBackground == nil {
				plate, err := policy.SelectBackgroundForChannel(item.MotionSeed, item.ChannelID)
				if err != nil {
					report.Errors = append(report.Errors, fmt.Sprintf("%s: BACKGROUND_PLATE_UNAVAILABLE: %v", label, err))
					continue
				}
				report.recordBackgroundResolved(plate.ID)
				continue
			}
			plate, skipped, err := policy.SelectAvailableBackground(item.MotionSeed, item.ChannelID, h.backgroundAvailableFunc(ctx))
			if err != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf(
					"%s: BACKGROUND_PLATE_NONE_AVAILABLE: nessun plate del pool è disponibile; il job usa lo sfondo neutro (%v)", label, err))
				continue
			}
			if len(skipped) > 0 {
				report.Warnings = append(report.Warnings, fmt.Sprintf(
					"%s: BACKGROUND_PLATE_FALLBACK: %s non disponibile, uso %s", label, strings.Join(skipped, ", "), plate.ID))
				report.recordBackgroundFallback(skipped[0], plate.ID)
			}
			report.recordBackgroundResolved(plate.ID)
			continue
		}
		report.recordBackgroundResolved(assetID)
		if h.preflightBackground == nil {
			// The plate is named (background_resolved), but without a reader this
			// route cannot prove availability. No warning: a per-job warning on
			// every payload would be noise that hides the real ones.
			continue
		}
		available, reason, err := h.preflightBackground.BackgroundAvailable(ctx, assetID)
		if err != nil {
			report.Unverified = true
			report.Errors = append(report.Errors, fmt.Sprintf("%s: BACKGROUND_PLATE_UNAVAILABLE: %s: %v", label, assetID, err))
			continue
		}
		if !available {
			if reason == "" {
				reason = "bytes non materializzabili"
			}
			report.Errors = append(report.Errors, fmt.Sprintf("%s: BACKGROUND_PLATE_UNAVAILABLE: %s: %s", label, assetID, reason))
		}
	}
}

// backgroundAvailableFunc adapts the wired reader to the policy predicate.
// The interface intentionally stays one method: a reader that cannot memoize
// still works, it just asks once per candidate.
func (h *HandlerGenerate) backgroundAvailableFunc(ctx context.Context) func(string) bool {
	if h == nil || h.preflightBackground == nil {
		return nil
	}
	if fn, ok := h.preflightBackground.(interface{ AvailableFunc() func(string) bool }); ok {
		return fn.AvailableFunc()
	}
	return func(assetID string) bool {
		queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		ok, _, _ := h.preflightBackground.BackgroundAvailable(queryCtx, assetID)
		return ok
	}
}

// recordBackgroundResolved keeps the first resolved plate. Later items inform
// the operator about their own fallback through warnings; the top-level field
// stays the plate the first item will render.
func (r *preflightReport) recordBackgroundResolved(assetID string) {
	if r == nil || r.BackgroundResolved != "" || assetID == "" {
		return
	}
	r.BackgroundResolved = assetID
}

// recordBackgroundFallback records the first plate the policy had to skip so a
// job never reports a green background as if the preferred plate were used.
func (r *preflightReport) recordBackgroundFallback(from, to string) {
	if r == nil || r.BackgroundFallbackFrom != "" {
		return
	}
	r.BackgroundFallbackFrom = from
}

// reported as unverified, never as a green contract.
func (h *HandlerGenerate) collectPreflightAssets(ctx context.Context, reqs []scriptpkg.ClipRequirement, report *preflightReport) {
	switch {
	case len(reqs) == 0:
		// No clip bound (pure text run): nothing to verify in the catalog.
	case h.preflightAssets == nil:
		report.Unverified = true
		report.Errors = append(report.Errors, fmt.Sprintf(
			"asset: catalogo non collegato a questa istanza — %d clip(s) non verificati", len(reqs)))
	default:
		report.Assets = h.checkPreflightAssets(ctx, reqs)
		h.collectPreflightSubtitles(ctx, reqs, report.Assets, report)
		for _, check := range report.Assets {
			if check.OK {
				continue
			}
			where := check.ClipID
			if len(check.Scenes) > 0 {
				where += " (" + strings.Join(check.Scenes, ", ") + ")"
			}
			report.Errors = append(report.Errors, "asset "+where+": "+strings.Join(check.Problems, "; "))
		}
	}
}

// collectPreflightSubtitles runs the canonical clip-subtitle predicate for
// every speech-bearing requirement. It replaces the former `TextTracks == 0`
// count: a READY track with prompt-like text (or with all of its cues outside
// the rendered window) is a "1" for a row count and a render failure for the
// runner, which is exactly the 25-minute false green ticket 16 records.
//
// The verdict is attached to the same asset check the catalog produced, so a
// clip never appears both green and broken in one report.
func (h *HandlerGenerate) collectPreflightSubtitles(ctx context.Context, reqs []scriptpkg.ClipRequirement, checks []assetPreflightCheck, report *preflightReport) {
	if h == nil || report == nil {
		return
	}
	type subProbeBinding struct {
		checkIndex int
		language   string
		clipID     string
		scene      string
		windowed   bool
		key        string
	}
	var bindings []subProbeBinding
	var batchReqs []SubtitleProbeRequest
	seen := make(map[string]struct{})
	batch, batchOK := h.preflightSubtitles.(ClipSubtitleBatchProber)
	for i := range reqs {
		req := reqs[i]
		if !req.NeedSpeech {
			continue
		}
		if h.preflightSubtitles == nil {
			report.Unverified = true
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"asset %s: SUBTITLE_PREFLIGHT_UNWIRED: prober sottotitoli non collegato — usabilità delle tracce non verificata per le lingue %s",
				req.ClipID, strings.Join(req.SubtitleLanguages, ", ")))
			continue
		}
		languages := req.SubtitleLanguages
		if len(languages) == 0 {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"asset %s: SUBTITLE_LANGUAGE_UNKNOWN: nessuna lingua dichiarata per un render con sottotitoli; il prober non può scegliere la traccia",
				req.ClipID))
			continue
		}
		windows := req.Windows
		if len(windows) == 0 && req.DurationMS > 0 {
			windows = []scriptpkg.ClipRequirementWindow{{StartMS: req.StartMS, DurationMS: req.DurationMS}}
		}
		if len(windows) == 0 {
			windows = []scriptpkg.ClipRequirementWindow{{}}
		}
		for _, window := range windows {
			for _, language := range languages {
				binding := subProbeBinding{
					checkIndex: i,
					language:   language,
					clipID:     req.ClipID,
					scene:      window.SceneID,
					windowed:   window.DurationMS > 0,
				}
				if binding.windowed {
					binding.key = fmt.Sprintf("%s|%s|%d|%d", req.ClipID, language, window.StartMS, window.StartMS+window.DurationMS)
				} else {
					binding.key = fmt.Sprintf("%s|%s|windowless", req.ClipID, language)
				}
				bindings = append(bindings, binding)
				if _, dup := seen[binding.key]; dup {
					continue
				}
				seen[binding.key] = struct{}{}
				if batchOK {
					startMS, endMS := int64(0), int64(0)
					if binding.windowed {
						startMS = window.StartMS
						endMS = window.StartMS + window.DurationMS
					}
					batchReqs = append(batchReqs, SubtitleProbeRequest{
						ClipID: req.ClipID, Language: language, StartMS: startMS, EndMS: endMS,
					})
				}
			}
		}
	}
	batchErrs := map[string]error{}
	if batchOK && len(batchReqs) > 0 {
		errs, err := batch.ProbeClipSubtitleWindows(ctx, batchReqs)
		if err == nil {
			batchErrs = errs
		} else {
			batchOK = false
		}
	}
	for _, binding := range bindings {
		var err error
		if batchOK {
			if batchErr, ok := batchErrs[binding.key]; ok {
				err = batchErr
			}
		} else if binding.windowed {
			if windowed, ok := h.preflightSubtitles.(scriptgen.ClipWindowSubtitleProber); ok {
				key := strings.Split(binding.key, "|")
				_ = key
				err = windowed.ProbeClipSubtitleWindow(ctx, binding.clipID, binding.language, parseKeyStart(binding.key), parseKeyEnd(binding.key))
			} else {
				err = h.preflightSubtitles.ProbeClipSubtitle(ctx, binding.clipID, binding.language)
			}
		} else {
			err = h.preflightSubtitles.ProbeClipSubtitle(ctx, binding.clipID, binding.language)
		}
		if err == nil {
			continue
		}
		if binding.checkIndex < len(checks) {
			if binding.scene != "" {
				err = fmt.Errorf("scene %s: %w", binding.scene, err)
			}
			checks[binding.checkIndex].Problems = append(checks[binding.checkIndex].Problems, err.Error())
			checks[binding.checkIndex].OK = false
		} else {
			report.Errors = append(report.Errors, "asset "+binding.clipID+": "+err.Error())
		}
	}
}

func parseKeyStart(key string) int64 {
	parts := strings.Split(key, "|")
	if len(parts) != 4 {
		return 0
	}
	var value int64
	fmt.Sscanf(parts[2], "%d", &value)
	return value
}

func parseKeyEnd(key string) int64 {
	parts := strings.Split(key, "|")
	if len(parts) != 4 {
		return 0
	}
	var value int64
	fmt.Sscanf(parts[3], "%d", &value)
	return value
}

// collectFinalJobPlanDryRun publishes the boundary of the final-job verdict.
//
// The route validates what the payload DECLARES; the compiled plan is a product
// of the run (scene text, overlay planning, certified audio). The dry-run itself
// therefore lives at hand-off, where the sealed plan and its runtime assets both
// exist and nothing has been submitted yet. This section exists so a caller
// reading a green preflight knows which part of the promise it got, instead of
// assuming the plan was checked.
func collectFinalJobPlanDryRun(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || !env.FinalJob {
		return
	}
	report.FinalJob = &finalJobPreflightSection{
		PlanDryRun: "deferred",
		// The reason is measured, not generic: the compiled plan needs scene
		// text and the certified audio timeline (both produced after this call),
		// and on a stock_only payload the assets themselves are chosen by the
		// run. r12 died on an asset the payload never named (grep -c = 0), so a
		// plan synthesized here would be a second truth, not this payload.
		Reason: "il piano compilato esiste solo dopo il testo delle scene e l'audio certificato; " +
			"questa rotta verifica gli ingressi che il payload dichiara, non il piano. " +
			"Su un payload stock_only gli asset del piano sono scelti dalla run: r12 è morto su " +
			"un asset che il payload non nomina, quindi un piano sintetizzato qui sarebbe una " +
			"seconda verità da mantenere allineata al compilatore vero",
		Checks: []string{
			"ogni asset del piano presente nei runtime assets con Drive id, URL o source_uri",
			"SHA-256 e dimensione dell'asset coerenti con il piano",
			"finestra sorgente dentro la durata dichiarata dell'asset",
			"copertura della griglia frame e continuità dei segmenti",
			"griglia frame esatta per i segmenti trasportati come stock, che il Master copia interi (STOCK_SEGMENT_FRAME_SHORTFALL)",
			"binding esatto asset/segmento (ValidateFinalJobPlanBindingRules)",
		},
		Deferred: []string{
			"binding degli overlay: richiede il piano overlay, prodotto dopo il testo delle scene",
			"profilo avcC canonico sui byte: ticket 05",
			"durata dell'audio certificato contro la timeline dichiarata: richiede il TTS",
		},
		DeferredChecks: []deferredPreflightCheck{
			{Check: "binding degli overlay", Requires: "piano overlay prodotto dopo il testo delle scene"},
			{Check: "profilo avcC canonico sui byte", Requires: "misura dei byte del render (ticket 05)"},
			{Check: "durata dell'audio certificato contro la timeline", Requires: "audio TTS certificato della run"},
		},
	}
}
