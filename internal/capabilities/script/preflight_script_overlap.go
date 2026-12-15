package script

import (
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// scriptOverlapShingleSize is the canonical comparison window. Eight words is
// long enough that shared boilerplate ("in questo video vedremo") does not
// trigger the gate, and short enough that a copied passage does.
const scriptOverlapShingleSize = 8

// scriptOverlapDefaultMax is the share of the candidate's shingles that may
// also appear in one previous episode. Above this the run is a rewrite of an
// existing episode, not a new one (ticket 12: a 30-minute remake reused the
// v6 text too closely).
const scriptOverlapDefaultMax = 0.35

// scriptOverlapReport is the auditable verdict of the duplicate gate: which
// episode was closest, how close, and whether the check could run at all.
type scriptOverlapReport struct {
	Checked    bool    `json:"checked"`
	Unverified bool    `json:"unverified,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	Threshold  float64 `json:"threshold"`
	MaxOverlap float64 `json:"max_overlap,omitempty"`
	ScriptID   int64   `json:"script_id,omitempty"`
	Topic      string  `json:"topic,omitempty"`
	// LegacyRows counts compared episodes that carry no project key. They are
	// still compared (excluding them would silently disable the gate for the
	// existing library) but the report says so.
	LegacyRows int `json:"legacy_rows,omitempty"`
	// EpisodeID and EpisodeRevision identify the candidate episode and its
	// editorial revision; only rows with the same pair are technical retries
	// and are excluded. Another revision of the same episode is compared.
	EpisodeID       string `json:"episode_id,omitempty"`
	EpisodeRevision string `json:"episode_revision,omitempty"`
	// Authorization is the audited proof of an explicit overlap override.
	Authorization *scriptpkg.ScriptOverlapAuthorization `json:"authorization,omitempty"`
}

// scriptOverlapMax reads the operator threshold. An unparsable value falls
// back to the default instead of disabling the gate.
func scriptOverlapMax() float64 {
	raw := strings.TrimSpace(os.Getenv("VELOX_SCRIPT_OVERLAP_MAX"))
	if raw == "" {
		return scriptOverlapDefaultMax
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 || value > 1 {
		return scriptOverlapDefaultMax
	}
	return value
}

// candidateNarrationText returns the words the voice would say for one item,
// which is what a duplicate check must compare. Generated scenes have no text
// at preflight time; a verbatim source or segment texts do.
func candidateNarrationText(item *scriptpkg.GenerationItemV2) string {
	if item == nil {
		return ""
	}
	parts := make([]string, 0, len(item.ScriptParams.Segments)+1)
	for _, segment := range item.ScriptParams.Segments {
		if text := strings.TrimSpace(segment.SourceText); text != "" {
			parts = append(parts, text)
		}
	}
	if text := strings.TrimSpace(item.Source.SourceText); text != "" {
		parts = append(parts, text)
	}
	return strings.Join(parts, " ")
}

// normalizedShingles lowercases, strips punctuation and emits every
// consecutive n-word window. A text shorter than one window yields no
// shingles, which the caller reports as unverified rather than as 0% overlap.
func normalizedShingles(text string, n int) map[string]struct{} {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r < 0x80
	})
	if n <= 0 || len(fields) < n {
		return nil
	}
	out := make(map[string]struct{}, len(fields)-n+1)
	for i := 0; i+n <= len(fields); i++ {
		out[strings.Join(fields[i:i+n], " ")] = struct{}{}
	}
	return out
}

// shingleContainment is |candidate ∩ previous| / |candidate|. Direction
// matters: a new episode quoting one long passage from a 20-minute episode
// should be measured against the new text, not against the whole archive.
func shingleContainment(candidate, previous string, n int) float64 {
	candidateShingles := normalizedShingles(candidate, n)
	if len(candidateShingles) == 0 {
		return 0
	}
	previousShingles := normalizedShingles(previous, n)
	if len(previousShingles) == 0 {
		return 0
	}
	shared := 0
	for shingle := range candidateShingles {
		if _, ok := previousShingles[shingle]; ok {
			shared++
		}
	}
	return float64(shared) / float64(len(candidateShingles))
}

// collectScriptOverlap refuses a text that copies too much of an episode
// already delivered for the same project/language. It runs in preflight (not
// payloadcheck) because it reads the script ledger; a missing reader or an
// unknown project degrades to an explicit `unverified`, never to a silent
// green.
func (h *HandlerGenerate) collectScriptOverlap(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if h == nil || env == nil || report == nil {
		return
	}
	// A payload with no narration text to compare (a clip-only or Drive-only
	// run) has no verdict to give. Staying silent keeps the gate from adding a
	// warning to every legacy payload that never carried a script.
	comparable := false
	for index := range env.Items {
		if text := candidateNarrationText(&env.Items[index]); text != "" &&
			len(normalizedShingles(text, scriptOverlapShingleSize)) > 0 {
			comparable = true
			break
		}
	}
	if !comparable {
		return
	}
	threshold := scriptOverlapMax()
	sum := &scriptOverlapReport{Threshold: threshold}
	report.ScriptOverlap = sum
	overrideAuthorized := false
	if env.AllowScriptOverlap {
		if err := scriptpkg.ValidateScriptOverlapAuthorization(env.AllowScriptOverlap, env.ScriptOverlapAuthorization); err != nil {
			report.Errors = append(report.Errors, err.Error())
		} else {
			overrideAuthorized = true
			sum.Authorization = env.ScriptOverlapAuthorization
			report.OverlapAuthorization = env.ScriptOverlapAuthorization
		}
	} else if env.ScriptOverlapAuthorization != nil {
		report.Errors = append(report.Errors, "SCRIPT_OVERLAP_AUTHORIZATION_REQUIRED: script_overlap_authorization requires allow_script_overlap=true")
	}
	if h.preflightRecentScripts == nil {
		sum.Reason = "recent-script reader is not wired"
		sum.Unverified = true
		report.Warnings = append(report.Warnings,
			"SCRIPT_DUPLICATE_OVERLAP_UNVERIFIED: no recent-script reader is wired; the text was not compared with delivered episodes")
		return
	}

	var readerErrs []string
	for index := range env.Items {
		item := &env.Items[index]
		candidate := candidateNarrationText(item)
		if candidate == "" {
			continue
		}
		if len(normalizedShingles(candidate, scriptOverlapShingleSize)) == 0 {
			continue
		}
		project := strings.TrimSpace(item.Project)
		episodeID := scriptpkg.EpisodeID(project, item.ID)
		episodeRevision := scriptpkg.NormalizeEpisodeRevision(item.EpisodeRevision)
		sum.EpisodeID = episodeID
		sum.EpisodeRevision = episodeRevision
		previous, err := h.preflightRecentScripts.RecentNarratives(ctx, project, episodeID, episodeRevision, strings.TrimSpace(item.Language), 10)
		if err != nil {
			readerErrs = append(readerErrs, fmt.Sprintf("%v", err))
			continue
		}
		sum.Checked = true
		if len(previous) == 0 {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"SCRIPT_DUPLICATE_OVERLAP_UNVERIFIED: no comparable prior %s episode is recorded; the text could not be compared",
				displayLanguage(item.Language)))
			continue
		}
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		for _, past := range previous {
			if past.Project == "" {
				sum.LegacyRows++
			}
			overlap := shingleContainment(candidate, past.Text, scriptOverlapShingleSize)
			if overlap > sum.MaxOverlap {
				sum.MaxOverlap = overlap
				sum.ScriptID = past.ScriptID
				sum.Topic = past.Topic
			}
			// Below the threshold is a normal echo of shared vocabulary, not a
			// duplicate: only a share above the configured limit refuses.
			if overlap <= threshold {
				continue
			}
			message := fmt.Sprintf(
				"%s: SCRIPT_DUPLICATE_OVERLAP: the text shares %.0f%% of its %d-word shingles with episode %d (%q, %s). Rewrite the shared passages or change the narrative angle; the limit is %.0f%%",
				label, overlap*100, scriptOverlapShingleSize, past.ScriptID, past.Topic, formatScriptDate(past.CreatedAt), threshold*100)
			if overrideAuthorized {
				auth := env.ScriptOverlapAuthorization
				report.Warnings = append(report.Warnings, fmt.Sprintf("ALLOWED %s authorized_by=%s reference=%s reason=%s",
					message, strings.TrimSpace(auth.Operator), strings.TrimSpace(auth.Reference), strings.TrimSpace(auth.Reason)))
				continue
			}
			report.Errors = append(report.Errors, message)
		}
	}
	if len(readerErrs) > 0 {
		sum.Unverified = true
		sum.Reason = strings.Join(readerErrs, "; ")
		report.Warnings = append(report.Warnings, "SCRIPT_DUPLICATE_OVERLAP_UNVERIFIED: recent-script read failed: "+sum.Reason)
	}
}

func displayLanguage(language string) string {
	if trimmed := strings.TrimSpace(language); trimmed != "" {
		return trimmed
	}
	return "(no language)"
}

func displayProject(project string) string {
	if strings.TrimSpace(project) == "" {
		return "(unknown project)"
	}
	return project
}

func formatScriptDate(created time.Time) string {
	if created.IsZero() {
		return "date unknown"
	}
	return created.UTC().Format("2006-01-02")
}
