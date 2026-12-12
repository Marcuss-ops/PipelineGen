package planlint

// Overlay plan lint (ticket 12, 2026-12-12).
//
// The overlay audit answers "does the plan promise what the payload asked
// for?" (entities, images, pipeline counters). It does not answer "can a viewer
// read this?" A card can be present, image-backed and still be unreadable:
// 700 ms on screen, 30 words in a 2 s window, every card pinned to the same
// point, a sound cue whose asset does not exist.
//
// The lint runs on the compiled plan, before materialization and before the
// render. It never edits the plan: an issue names the item so the planner gets
// fixed, not the symptom.

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

// Lint policy codes. They are stable: an operator and a dashboard read them.
const (
	LintPositionSaturated       = "POSITION_SATURATED"
	LintCardTooShort            = "CARD_TOO_SHORT"
	LintTextOverflow            = "TEXT_OVERFLOW"
	LintPhraseTemplateMismatch  = "PHRASE_TEMPLATE_MISMATCH"
	LintSFXFamilyEmpty          = "SFX_FAMILY_EMPTY"
	LintGapViolation            = "GAP_VIOLATION"
	LintOverlap                 = "OVERLAP"
	LintZeroItemsWithRequests   = "ZERO_ITEMS_WITH_REQUESTS"
	lintSeverityError           = "error"
	lintSeverityWarning         = "warning"
	lintDefaultMaxPositionShare = 0.6
)

// LintIssue is one violated invariant. It always names the item and the scene
// so the finding is actionable without reading the whole plan.
type LintIssue struct {
	Code     string
	ItemID   string
	SceneID  string
	Severity string
	Detail   string
}

// LintPolicy holds the measurable thresholds. Zero values fall back to the
// defaults in WithDefaults, so a caller only sets what it wants to change.
type LintPolicy struct {
	// MaxPositionShare is the largest share of same-class cards that may use
	// one position before the layout is saturated.
	MaxPositionShare float64
	// MinCardSeconds is the shortest readable duration for a text card.
	MinCardSeconds float64
	// MaxCharsPerSecond bounds the reading speed of a text card.
	MaxCharsPerSecond float64
	// OverflowErrorFactor converts an overflow into a blocking error only when
	// the density is this many times the limit. A card slightly over the
	// target is a quality signal; a card at 7x is not a card.
	OverflowErrorFactor float64
	// MaxShortPhraseWords bounds a short-phrase template.
	MaxShortPhraseWords int
	// MaxOverlapShare is the largest tolerated overlap of two ungrouped items.
	MaxOverlapShare float64
	// GapCooldownMS, when positive, is the minimum distance between two
	// ungrouped items. Zero disables the check (the canvas owns the value).
	GapCooldownMS int64
	// Required makes an empty plan an error (the payload asked for overlays).
	Required bool
	// WarnOnly reports every issue without blocking. A run that stops at scene
	// assets produces intermediate overlays: its layout is not what a viewer
	// sees. A final job renders them, so it enforces.
	WarnOnly bool
}

// warnOnly rewrites every severity to warning.
func (p LintPolicy) warnOnly(issues []LintIssue) []LintIssue {
	if !p.WarnOnly {
		return issues
	}
	for i := range issues {
		issues[i].Severity = lintSeverityWarning
	}
	return issues
}

// WithDefaults fills the zero fields and leaves explicit values untouched.
func (p LintPolicy) WithDefaults() LintPolicy {
	if p.MaxPositionShare <= 0 {
		p.MaxPositionShare = lintDefaultMaxPositionShare
	}
	if p.MinCardSeconds <= 0 {
		p.MinCardSeconds = 1.0
	}
	if p.MaxCharsPerSecond <= 0 {
		p.MaxCharsPerSecond = 22
	}
	if p.OverflowErrorFactor <= 0 {
		p.OverflowErrorFactor = 3
	}
	if p.MaxShortPhraseWords <= 0 {
		p.MaxShortPhraseWords = 8
	}
	if p.MaxOverlapShare <= 0 {
		p.MaxOverlapShare = 0.3
	}
	return p
}

// LintOverlayPlan returns every violated invariant, ordered by start time then
// code, so the report is stable across runs.
func LintOverlayPlan(plan *capmodel.OverlayPlan, policy LintPolicy) []LintIssue {
	policy = policy.WithDefaults()
	if plan == nil {
		if policy.Required {
			return []LintIssue{{Code: LintZeroItemsWithRequests, Severity: lintSeverityError, Detail: "no overlay plan was compiled"}}
		}
		return nil
	}
	items := plan.Items
	if len(items) == 0 {
		if policy.Required {
			return []LintIssue{{Code: LintZeroItemsWithRequests, Severity: lintSeverityError, Detail: "the payload requested overlays but the plan is empty"}}
		}
		return nil
	}

	var issues []LintIssue
	issues = append(issues, lintCards(items, policy)...)
	issues = append(issues, lintPositions(items, policy)...)
	issues = append(issues, lintTimeline(items, policy)...)
	issues = append(issues, lintSoundEffects(items)...)
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].SceneID != issues[j].SceneID {
			return issues[i].SceneID < issues[j].SceneID
		}
		if issues[i].Code != issues[j].Code {
			return issues[i].Code < issues[j].Code
		}
		return issues[i].ItemID < issues[j].ItemID
	})
	return policy.warnOnly(issues)
}

// LintErrors filters the blocking issues; warnings never stop a render.
func LintErrors(issues []LintIssue) []LintIssue {
	out := make([]LintIssue, 0, len(issues))
	for _, issue := range issues {
		if issue.Severity == lintSeverityError {
			out = append(out, issue)
		}
	}
	return out
}

// LintCodes counts issues per code, for the job result and metrics.
func LintCodes(issues []LintIssue) map[string]int {
	out := make(map[string]int, len(issues))
	for _, issue := range issues {
		out[issue.Code]++
	}
	return out
}

func lintCards(items []capmodel.OverlayItem, policy LintPolicy) []LintIssue {
	var issues []LintIssue
	for _, item := range items {
		text := strings.TrimSpace(item.Text)
		if text == "" {
			text = strings.TrimSpace(item.EntityCaption)
		}
		if text == "" {
			continue
		}
		seconds := itemDurationMS(item) / 1000.0
		// The microsecond timing is the authoritative production path. A plan
		// authored on the legacy millisecond path is a fixture or a golden
		// document: its defects are reported, but they must not fail a
		// certification run whose subject is not the layout.
		severity := lintSeverityWarning
		if item.StartUS > 0 || item.DurationUS > 0 {
			severity = lintSeverityError
		}
		// A short card is a quality signal, not a proof of a broken plan: the
		// planner may be forced to shorten a card when the spoken window is
		// short. It stays a warning; unreadable density (overflow) blocks.
		if seconds > 0 && seconds < policy.MinCardSeconds {
			issues = append(issues, LintIssue{
				Code: LintCardTooShort, ItemID: item.ID, SceneID: item.SceneID, Severity: lintSeverityWarning,
				Detail: fmt.Sprintf("%.2fs on screen, minimum %.2fs", seconds, policy.MinCardSeconds),
			})
		}
		chars := float64(utf8.RuneCountInString(text))
		if seconds > 0 && chars/seconds > policy.MaxCharsPerSecond {
			overflowSeverity := lintSeverityWarning
			if chars/seconds > policy.MaxCharsPerSecond*policy.OverflowErrorFactor {
				overflowSeverity = severity
			}
			issues = append(issues, LintIssue{
				Code: LintTextOverflow, ItemID: item.ID, SceneID: item.SceneID, Severity: overflowSeverity,
				Detail: fmt.Sprintf("%.0f chars in %.2fs (%.0f cps, max %.0f)", chars, seconds, chars/seconds, policy.MaxCharsPerSecond),
			})
		}
		if isShortPhraseItem(item) && len(strings.Fields(text)) > policy.MaxShortPhraseWords {
			issues = append(issues, LintIssue{
				Code: LintPhraseTemplateMismatch, ItemID: item.ID, SceneID: item.SceneID, Severity: lintSeverityError,
				Detail: fmt.Sprintf("short-phrase template on %d words (max %d)", len(strings.Fields(text)), policy.MaxShortPhraseWords),
			})
		}
	}
	return issues
}

// lintPositions reports a saturated layout. A single scene can legitimately
// stack cards in one place; every scene doing it means the placement is not a
// choice, it is a default.
func lintPositions(items []capmodel.OverlayItem, policy LintPolicy) []LintIssue {
	type key struct{ class, position string }
	overall := make(map[key]int)
	perScene := make(map[string]map[key]int)
	totals := make(map[string]int)
	for _, item := range items {
		position := itemPosition(item)
		if position == "" {
			continue
		}
		class := itemClass(item)
		k := key{class: class, position: position}
		overall[k]++
		totals[class]++
		if perScene[item.SceneID] == nil {
			perScene[item.SceneID] = make(map[key]int)
		}
		perScene[item.SceneID][k]++
	}
	var issues []LintIssue
	for class, total := range totals {
		if total < 3 {
			continue
		}
		modal := key{class: class}
		best := 0
		for k, count := range overall {
			if k.class != class {
				continue
			}
			if count > best {
				best = count
				modal = k
			}
		}
		share := float64(best) / float64(total)
		if share <= policy.MaxPositionShare {
			continue
		}
		saturatedEverywhere := true
		for _, sceneCounts := range perScene {
			sceneTotal := 0
			for k, count := range sceneCounts {
				if k.class == class {
					sceneTotal += count
				}
			}
			if sceneTotal < 2 {
				continue
			}
			if float64(sceneCounts[modal])/float64(sceneTotal) <= policy.MaxPositionShare {
				saturatedEverywhere = false
				break
			}
		}
		severity := lintSeverityWarning
		// A repeated anchor is a layout warning when cards appear one at a
		// time. Block only when same-class cards at that anchor are actually
		// visible together; several centered cards across a long video are not
		// a collision by themselves.
		if saturatedEverywhere && hasPositionCollision(items, class, modal.position, policy.MaxOverlapShare) {
			severity = lintSeverityError
		}
		issues = append(issues, LintIssue{
			Code: LintPositionSaturated, SceneID: "", Severity: severity,
			Detail: fmt.Sprintf("%s: %.0f%% of %d cards use position %q", class, share*100, total, modal.position),
		})
	}
	return issues
}

func hasPositionCollision(items []capmodel.OverlayItem, class, position string, maxOverlapShare float64) bool {
	type window struct {
		group      string
		start, end int64
	}
	byScene := make(map[string][]window)
	for _, item := range items {
		if itemClass(item) != class || itemPosition(item) != position {
			continue
		}
		start, end := itemWindowMS(item)
		if end <= start {
			continue
		}
		byScene[item.SceneID] = append(byScene[item.SceneID], window{group: item.GroupID, start: start, end: end})
	}
	for _, windows := range byScene {
		for i := range windows {
			for j := i + 1; j < len(windows); j++ {
				a, b := windows[i], windows[j]
				if a.group != "" && a.group == b.group {
					continue
				}
				overlap := minI64(a.end, b.end) - maxI64(a.start, b.start)
				if overlap <= 0 {
					continue
				}
				shorter := minI64(a.end-a.start, b.end-b.start)
				if shorter > 0 && float64(overlap)/float64(shorter) > maxOverlapShare {
					return true
				}
			}
		}
	}
	return false
}

func lintTimeline(items []capmodel.OverlayItem, policy LintPolicy) []LintIssue {
	type window struct {
		id       string
		scene    string
		group    string
		start    int64
		end      int64
		hasMedia bool
		startUS  bool
		endUS    bool
	}
	windows := make([]window, 0, len(items))
	for _, item := range items {
		start, end := itemWindowMS(item)
		if end <= start {
			continue
		}
		windows = append(windows, window{
			id: item.ID, scene: item.SceneID, group: item.GroupID,
			start: start, end: end,
			hasMedia: len(item.AssetRefs) > 0 || len(item.ImageLayers) > 0 || item.SoundEffect != nil,
			startUS:  item.StartUS > 0 || item.DurationUS > 0,
		})
	}
	sort.Slice(windows, func(i, j int) bool {
		if windows[i].start != windows[j].start {
			return windows[i].start < windows[j].start
		}
		return windows[i].id < windows[j].id
	})
	var issues []LintIssue
	var lastEnd int64 = -1
	var lastID string
	var lastGroup string
	for _, w := range windows {
		if policy.GapCooldownMS > 0 && lastEnd >= 0 && w.start > lastEnd && w.start-lastEnd < policy.GapCooldownMS &&
			(w.group == "" || w.group != lastGroup) {
			issues = append(issues, LintIssue{
				Code: LintGapViolation, ItemID: w.id, SceneID: w.scene, Severity: lintSeverityWarning,
				Detail: fmt.Sprintf("%dms after %s, cooldown %dms", w.start-lastEnd, lastID, policy.GapCooldownMS),
			})
		}
		if lastEnd > w.start && lastGroup != w.group && w.hasMedia {
			overlap := float64(minI64(lastEnd, w.end)-w.start) / float64(maxI64(1, w.end-w.start))
			if overlap > policy.MaxOverlapShare {
				severity := lintSeverityWarning
				if w.startUS {
					severity = lintSeverityError
				}
				issues = append(issues, LintIssue{
					Code: LintOverlap, ItemID: w.id, SceneID: w.scene, Severity: severity,
					Detail: fmt.Sprintf("%.0f%% overlapped by %s", overlap*100, lastID),
				})
			}
		}
		if w.end > lastEnd {
			lastEnd = w.end
			lastID = w.id
			lastGroup = w.group
		}
	}
	return issues
}

func lintSoundEffects(items []capmodel.OverlayItem) []LintIssue {
	var issues []LintIssue
	for _, item := range items {
		if item.SoundEffect == nil {
			continue
		}
		ref := item.SoundEffect.AssetRef
		if strings.TrimSpace(ref.AssetID) == "" || strings.TrimSpace(ref.SHA256) == "" {
			issues = append(issues, LintIssue{
				Code: LintSFXFamilyEmpty, ItemID: item.ID, SceneID: item.SceneID, Severity: lintSeverityError,
				Detail: "sound cue without a content-addressed asset",
			})
			continue
		}
		if item.SoundEffect.DurationMS <= 0 {
			issues = append(issues, LintIssue{
				Code: LintSFXFamilyEmpty, ItemID: item.ID, SceneID: item.SceneID, Severity: lintSeverityError,
				Detail: "sound cue with no duration",
			})
		}
	}
	return issues
}

func itemDurationMS(item capmodel.OverlayItem) float64 {
	if item.DurationUS > 0 {
		return float64(item.DurationUS) / 1000
	}
	if item.EndMs > item.StartMs {
		return float64(item.EndMs - item.StartMs)
	}
	return 0
}

func itemWindowMS(item capmodel.OverlayItem) (int64, int64) {
	if item.StartUS > 0 || item.DurationUS > 0 {
		start := item.StartUS / 1000
		return start, start + item.DurationUS/1000
	}
	return item.StartMs, item.EndMs
}

func itemPosition(item capmodel.OverlayItem) string {
	if value, ok := item.Params["position"].(string); ok {
		return strings.ToLower(strings.TrimSpace(value))
	}
	if value, ok := item.Style["position"].(string); ok {
		return strings.ToLower(strings.TrimSpace(value))
	}
	return ""
}

func itemClass(item capmodel.OverlayItem) string {
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	switch {
	case strings.Contains(kind, "image"):
		return "image"
	case kind != "":
		return kind
	case strings.Contains(strings.ToLower(item.TemplateID), "phrase"):
		return "phrase"
	default:
		return "card"
	}
}

func isShortPhraseItem(item capmodel.OverlayItem) bool {
	for _, value := range []string{item.TemplateID, item.PresetID} {
		if strings.Contains(strings.ToLower(strings.TrimSpace(value)), "short-phrase") ||
			strings.Contains(strings.ToLower(strings.TrimSpace(value)), "short_phrase") {
			return true
		}
	}
	return false
}

func minI64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func maxI64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
