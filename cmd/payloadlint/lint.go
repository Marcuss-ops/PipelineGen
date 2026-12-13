// Command payloadlint — lint.go holds the recursive walk, the envelope
// recogniser and the semantic/compilation checks. main.go keeps only the CLI
// entry point so the command stays thin (cmd_main_max_lines).
package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func lintDirWithOptions(dir string, strict bool, mode string) (lintReport, error) {
	report := lintReport{Dir: dir, Strict: strict, Mode: mode}
	info, err := os.Stat(dir)
	if err != nil {
		return report, fmt.Errorf("read %s: %w", dir, err)
	}
	if !info.IsDir() {
		return report, fmt.Errorf("%s is not a directory", dir)
	}
	var files []string
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if filepath.Ext(entry.Name()) == ".json" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return report, fmt.Errorf("walk %s: %w", dir, err)
	}
	sort.Strings(files)
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			return report, fmt.Errorf("read %s: %w", path, err)
		}
		if !looksLikeEnvelope(raw) {
			// A POST /api/clips/process payload is checked for the one field the
			// endpoint would refuse, then skipped: it is not a script envelope
			// and must never enter the script contract gate.
			if looksLikeExtractRequest(raw) {
				report.Checked++
				if problems := extractRequestProblems(raw); len(problems) > 0 {
					report.Failed++
					report.Payloads = append(report.Payloads, payloadIssue{File: path, Errors: problems})
				}
				continue
			}
			report.Skipped++
			continue
		}
		report.Checked++
		problems, warnings := checkEnvelope(raw, mode)
		if len(problems) == 0 && len(warnings) == 0 {
			continue
		}
		failed := len(problems) > 0 || (strict && len(warnings) > 0)
		if failed {
			report.Failed++
		}
		report.Payloads = append(report.Payloads, payloadIssue{File: path, Errors: problems, Warnings: warnings})
	}
	report.OK = report.Failed == 0
	return report, nil
}

// looksLikeEnvelope distinguishes a real script.generate request from the
// many job-status dumps stored beside it. Only an object carrying both
// version and items enters the contract gate.
func looksLikeEnvelope(raw []byte) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return false
	}
	_, hasVersion := fields["version"]
	_, hasItems := fields["items"]
	return hasVersion && hasItems
}

// looksLikeExtractRequest recognises an extraction payload
// (POST /api/clips/process, ExtractRequest): a non-empty `url` plus a
// `segments` array. Job dumps and poll responses never carry that pair at the
// top level, so the recogniser stays narrow.
func looksLikeExtractRequest(raw []byte) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return false
	}
	url, hasURL := fields["url"]
	segments, hasSegments := fields["segments"]
	if !hasURL || !hasSegments {
		return false
	}
	var value string
	if err := json.Unmarshal(url, &value); err != nil || strings.TrimSpace(value) == "" {
		return false
	}
	var list []json.RawMessage
	return json.Unmarshal(segments, &list) == nil
}

// extractRequestProblems reports the one key that makes an extraction payload
// different from what the operator expects. ExtractRequest has no effects
// field and the endpoint decodes with DisallowUnknownFields, so `effects` is
// rejected with a bare `unknown field`; this check names the reason and the
// path that does add a look (ticket effects-subs-plate-20261213/03).
func extractRequestProblems(raw []byte) []string {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil
	}
	if _, ok := fields["effects"]; !ok {
		return nil
	}
	return []string{"EXTRACTION_HAS_NO_EFFECTS: /api/clips/process cuts only and ExtractRequest has no effects field; enqueue POST /api/clips/render with a style_id after extraction, or use output.render.effects in a script.generate payload"}
}

func checkEnvelope(raw []byte, mode string) (problems, warnings []string) {
	env, err := scriptpkg.DecodeGenerationEnvelopeStrict(raw)
	if err != nil {
		return []string{err.Error()}, nil
	}
	// Version 3 is the canonical wire: the V2-only duplicate spellings are
	// rejected, exactly as the ingress does. Version 2 keeps them readable
	// (with the semantic warnings below), so the recorded corpus stays valid.
	if reason := scriptpkg.RetiredContractFieldReason(raw, env.Version); reason != "" {
		problems = append(problems, reason)
	}
	// gencore's validator IS the API gate (it runs the structural Validate and
	// then the payload-only rules: retired `docs`, segment caps, source_text
	// limits, empty video_metadata). Running it here is what makes "the linter
	// accepts it" equal to "the endpoint accepts it".
	if err := gencore.NewDefaultPayloadValidator().ValidateEnvelope(env); err != nil {
		problems = append(problems, err.Error())
	}
	problems = append(problems, payloadcheck.SemanticErrors(env)...)
	warnings = append(warnings, payloadcheck.SemanticWarnings(env)...)
	if mode == lintModeCompilation {
		problems = append(problems, compilationErrors(env)...)
	}
	return problems, warnings
}

const (
	lintModeDefault     = "default"
	lintModeCompilation = "compilation"

	// A compilation bridge is the short narration that connects two
	// original-audio beats. The band is the editorial contract the delivered
	// compilation used (target 25 / min 15 / max 35).
	compilationBridgeMinWords = 15
	compilationBridgeMaxWords = 35
)

// compilationErrors enforces the editorial COMPILATION contract before submit.
//
// A compilation is not a narrated documentary with illustrations: it is a
// montage of original-audio archive clips (no_voiceover) interleaved with short
// bridge narration, delivered with burned subtitles and the native grid
// treatment. Two delivered jobs (v10/v11) were technically valid payloads that
// produced the wrong FORMAT because none of that was checked before submit
// (ticket 22); the run only revealed the mismatch after paying for LLM, TTS and
// renders.
func compilationErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil {
		return nil
	}
	var out []string
	for i := range env.Items {
		item := &env.Items[i]
		ref := strings.TrimSpace(item.ID)
		if ref == "" {
			ref = fmt.Sprintf("items[%d]", i)
		}
		cutaways, bridges := 0, 0
		for _, segment := range item.ScriptParams.Segments {
			if segment.NoVoiceover {
				cutaways++
				if len(segment.ClipIDs) == 0 {
					out = append(out, fmt.Sprintf("%s: COMPILATION_CUTAWAY_WITHOUT_CLIP: segment %q sets no_voiceover but binds no clip_ids", ref, segment.ID))
				}
				continue
			}
			// A short-form band is a bridge: the narration that connects two
			// original-audio beats. Its declared window must stay 15–35 words.
			if segment.MaxWords > 0 && segment.MaxWords <= compilationBridgeMaxWords {
				bridges++
				if segment.MinWords > 0 && segment.MinWords < compilationBridgeMinWords {
					out = append(out, fmt.Sprintf("%s: COMPILATION_BRIDGE_TOO_SHORT: segment %q declares min_words=%d max_words=%d; a bridge must stay %d–%d words", ref, segment.ID, segment.MinWords, segment.MaxWords, compilationBridgeMinWords, compilationBridgeMaxWords))
				}
			}
		}
		if cutaways == 0 {
			out = append(out, fmt.Sprintf("%s: COMPILATION_NO_CUTAWAY: no segment sets no_voiceover=true; a compilation must carry original-audio archive beats", ref))
		}
		if bridges == 0 {
			out = append(out, fmt.Sprintf("%s: COMPILATION_NO_BRIDGE: no narration segment declares a %d–%d word band; a compilation needs short bridges between cutaways", ref, compilationBridgeMinWords, compilationBridgeMaxWords))
		}
		subtitles := item.Output.Render.Subtitles
		if subtitles == nil || !subtitles.Enabled {
			out = append(out, fmt.Sprintf("%s: COMPILATION_SUBTITLES_DISABLED: output.render.subtitles.enabled must be true (the v9/v11 defect burned no captions)", ref))
		}
		if item.Output.Render.Grid == nil {
			out = append(out, fmt.Sprintf("%s: COMPILATION_NO_GRID: output.render.grid must be active for the compilation treatment", ref))
		}
	}
	return out
}
