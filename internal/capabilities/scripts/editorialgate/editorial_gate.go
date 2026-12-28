// Package editorialgate is the automatic pre-render editorial QA gate
// (ITCLOSE-05 §4.8, AUGRENDER-04/05).
//
// The defects it covers were all measured on a real plan but only discovered
// after the GPU render: 14.64% overlay coverage with a 59.64 s hole, ambiguous
// entity cards, a 125 ms numeric card, categories enabled in the payload that
// produced zero items, and imperative stage directions that reached the TTS.
// The gate runs on the SEALED plan, before any render work, and reports each
// criterion as a pass/fail value. Warn publishes the report and lets the run
// continue; strict fails closed with ErrEditorialQualityGate.
package editorialgate

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Gate policies. Warn is the compatibility default: the run keeps rendering and
// the persisted report explains what would fail. Strict refuses the render.
const (
	PolicyWarn           = "warn"
	PolicyStrict         = "strict"
	PolicyRepairThenWarn = "repair_then_warn"
)

const ProfileDocumentaryV1 = "documentary.v1"

// SchemaVersion is the wire version of the persisted report.
const SchemaVersion = "editorial-gate.v1"

// Criterion statuses.
const (
	StatusPass = "pass"
	StatusFail = "fail"
)

// Editorial thresholds. They are the ITCLOSE-05 §4.8 contract, not tunables of
// convenience: a plan that misses one of them is not publishable.
const (
	DefaultMaxGapMS           int64   = 25_000
	DefaultMinCoveragePercent float64 = 25.0
	DefaultMinCardDurationMS  int64   = 600
)

// ErrEditorialQualityGate marks a strict-policy refusal. It is typed so a
// durable runner can classify the failure without parsing the message.
var ErrEditorialQualityGate = errors.New("editorial quality gate failed")

// Config is everything the gate needs, all of it already certified upstream.
type Config struct {
	// Policy is PolicyWarn (default) or PolicyStrict.
	Policy            string
	AcceptanceProfile string
	// DurationMS is the plan extent. Zero derives it from the items.
	DurationMS int64
	Items      []capmodel.OverlayItem
	// SceneIDs lists generated scenes, including scenes with no planned
	// overlays, so an empty scene cannot disappear from the density check.
	SceneIDs []string
	// MinVisualMomentsPerScene is disabled when zero. Chain segments count as
	// individual on-screen moments in addition to their parent chain item.
	MinVisualMomentsPerScene int
	// EnabledCategories is the run-level overlay toggle map. Only entries set
	// to "enabled" are checked for silent zero-item output.
	EnabledCategories map[string]string
	// SourceTexts are the authored narration surfaces. Each one is scanned for
	// imperative editorial directives.
	SourceTexts []string
	// MediaContract is the plan's declared contract ID. Empty means the
	// renderer default (alpha-bearing overlay-v1).
	MediaContract string
	// MaxGapMS, MinCoveragePercent and MinCardDurationMS override the
	// editorial defaults when positive.
	MaxGapMS           int64
	MinCoveragePercent float64
	MinCardDurationMS  int64
	// AutoRepairedGaps is the count the deterministic pre-gate repair closed.
	// It travels through the config so the published report can distinguish a
	// plan that passed on its own from one that was repaired.
	AutoRepairedGaps int
}

// Criterion is one measured rule.
type Criterion struct {
	Name      string  `json:"name"`
	Status    string  `json:"status"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	Detail    string  `json:"detail,omitempty"`
}

// Report is the persisted gate verdict. It is additive by contract: a consumer
// that only knows status/violations reads the same document.
type Report struct {
	SchemaVersion         string         `json:"schema_version"`
	Policy                string         `json:"policy"`
	AcceptanceProfile     string         `json:"acceptance_profile,omitempty"`
	EvidenceStage         string         `json:"evidence_stage"`
	Status                string         `json:"status"`
	CoveragePercent       float64        `json:"coverage_percent"`
	MaxGapMS              int64          `json:"max_gap_ms"`
	OverlapCount          int            `json:"overlap_count"`
	Criteria              []Criterion    `json:"criteria"`
	VisualMomentsPerScene map[string]int `json:"visual_moments_per_scene,omitempty"`
	// AutoRepairedGaps counts uncovered intervals the deterministic pre-gate
	// repair closed. Zero means the plan passed on its own; a positive value
	// keeps the repair auditable instead of silently changing the plan.
	AutoRepairedGaps int      `json:"auto_repaired_gaps,omitempty"`
	Violations       []string `json:"violations,omitempty"`
}

// OK reports whether every criterion passed.
func (r Report) OK() bool { return r.Status == StatusPass }

// Enforce returns ErrEditorialQualityGate when the report has violations and
// the policy is strict. A warn report is always enforced as a no-op: the report
// itself is the warning.
func (r Report) Enforce() error {
	// Only strict fails the run. Warn publishes the report and continues;
	// repair_then_warn runs the deterministic repair and then behaves like
	// warn for whatever the repair could not close.
	if r.OK() || r.Policy != PolicyStrict {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrEditorialQualityGate, strings.Join(r.Violations, "; "))
}

// NormalizePolicy maps a configured value onto the accepted policies. Unknown
// values return the empty string so the caller owns the fallback (the gate's
// config defaults to warn; a per-job override fails closed as strict).
func NormalizePolicy(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case PolicyWarn:
		return PolicyWarn
	case PolicyStrict:
		return PolicyStrict
	case PolicyRepairThenWarn:
		return PolicyRepairThenWarn
	}
	return ""
}

func (cfg Config) normalized() Config {
	policy := NormalizePolicy(cfg.Policy)
	if policy == "" {
		policy = PolicyWarn
	}
	cfg.Policy = policy
	if cfg.MaxGapMS <= 0 {
		cfg.MaxGapMS = DefaultMaxGapMS
	}
	if cfg.MinCoveragePercent <= 0 {
		cfg.MinCoveragePercent = DefaultMinCoveragePercent
	}
	if cfg.MinCardDurationMS <= 0 {
		cfg.MinCardDurationMS = DefaultMinCardDurationMS
	}
	return cfg
}

// Evaluate measures the sealed plan against the editorial contract.
func Evaluate(cfg Config) Report {
	cfg = cfg.normalized()
	report := Report{SchemaVersion: SchemaVersion, Policy: cfg.Policy, Status: StatusPass, AutoRepairedGaps: cfg.AutoRepairedGaps, AcceptanceProfile: strings.TrimSpace(cfg.AcceptanceProfile), EvidenceStage: "sealed_plan"}

	intervals := coverageIntervals(cfg.Items)
	planEndMS := cfg.DurationMS
	if planEndMS <= 0 {
		for _, interval := range intervals {
			if interval[1] > planEndMS {
				planEndMS = interval[1]
			}
		}
	}
	coveredMS := int64(0)
	for _, interval := range intervals {
		end := interval[1]
		if planEndMS > 0 && end > planEndMS {
			end = planEndMS
		}
		if end > interval[0] {
			coveredMS += end - interval[0]
		}
	}
	coveragePercent := 0.0
	if planEndMS > 0 {
		coveragePercent = float64(coveredMS) / float64(planEndMS) * 100
	}
	report.CoveragePercent = round2(coveragePercent)
	report.Criteria = append(report.Criteria, criterion(
		"coverage",
		coveragePercent,
		cfg.MinCoveragePercent,
		coveragePercent+1e-9 >= cfg.MinCoveragePercent,
		fmt.Sprintf("covered %d ms of %d ms", coveredMS, planEndMS),
	))

	maxGapMS := largestGapMS(intervals, planEndMS)
	report.MaxGapMS = maxGapMS
	report.Criteria = append(report.Criteria, criterion(
		"max_gap",
		float64(maxGapMS),
		float64(cfg.MaxGapMS),
		maxGapMS <= cfg.MaxGapMS,
		"",
	))

	overlaps := overlappingTextCards(cfg.Items)
	report.OverlapCount = len(overlaps)
	report.Criteria = append(report.Criteria, criterion(
		"overlap",
		float64(len(overlaps)),
		0,
		len(overlaps) == 0,
		strings.Join(overlaps, ", "),
	))

	shortCards := unreadableCards(cfg.Items, cfg.MinCardDurationMS)
	report.Criteria = append(report.Criteria, criterion(
		"card_duration",
		float64(shortestCardMS(cfg.Items, cfg.MinCardDurationMS)),
		float64(cfg.MinCardDurationMS),
		len(shortCards) == 0,
		strings.Join(shortCards, ", "),
	))

	silentCategories := emptyEnabledCategories(cfg.Items, cfg.EnabledCategories)
	report.Criteria = append(report.Criteria, criterion(
		"category_population",
		0,
		0,
		len(silentCategories) == 0,
		strings.Join(silentCategories, ", "),
	))

	transparency := unsupportedTransparency(cfg.Items, cfg.MediaContract)
	report.Criteria = append(report.Criteria, criterion(
		"alpha_contract",
		0,
		0,
		len(transparency) == 0,
		strings.Join(transparency, ", "),
	))

	directives := sourceDirectives(cfg.SourceTexts)
	report.Criteria = append(report.Criteria, criterion(
		"source_directives",
		0,
		0,
		len(directives) == 0,
		strings.Join(directives, ", "),
	))
	if cfg.MinVisualMomentsPerScene > 0 {
		moments := visualMomentsPerScene(cfg.Items, cfg.SceneIDs)
		report.VisualMomentsPerScene = moments
		minimum, detail := minSceneMoments(moments)
		report.Criteria = append(report.Criteria, criterion(
			"visual_moments_per_scene",
			float64(minimum),
			float64(cfg.MinVisualMomentsPerScene),
			minimum >= cfg.MinVisualMomentsPerScene,
			detail,
		))
	}
	if cfg.AcceptanceProfile != "" {
		report.Criteria = append(report.Criteria, acceptanceProfileCriteria(cfg.AcceptanceProfile, cfg.Items)...)
	}

	for _, entry := range report.Criteria {
		if entry.Status != StatusFail {
			continue
		}
		detail := entry.Detail
		if detail == "" {
			detail = fmt.Sprintf("value %.2f, threshold %.2f", entry.Value, entry.Threshold)
		}
		report.Violations = append(report.Violations, entry.Name+": "+detail)
		report.Status = StatusFail
	}
	return report
}

func criterion(name string, value, threshold float64, ok bool, detail string) Criterion {
	status := StatusPass
	if !ok {
		status = StatusFail
	}
	return Criterion{Name: name, Status: status, Value: round2(value), Threshold: threshold, Detail: detail}
}

type visibleEditorialLeaf struct {
	kind       string
	role       string
	fontFamily string
	entity     bool
	digests    []string
}

func acceptanceProfileCriteria(profile string, items []capmodel.OverlayItem) []Criterion {
	profile = strings.ToLower(strings.TrimSpace(profile))
	if profile != ProfileDocumentaryV1 {
		return []Criterion{criterion("acceptance_profile", 0, 1, false, "unsupported profile "+profile)}
	}
	leaves := visibleEditorialLeaves(items)
	phrases := 0
	forbidden := make([]string, 0)
	fonts := make(map[string]struct{})
	missingFont := 0
	imageDigests := make(map[string]struct{})
	for _, leaf := range leaves {
		kind := strings.ToLower(leaf.kind)
		role := strings.ToLower(leaf.role)
		if strings.Contains(kind, "phrase") && !strings.Contains(role, "chapter") && !strings.Contains(role, "bullet") {
			phrases++
		}
		if strings.Contains(kind, "chapter") || strings.Contains(kind, "scene_title") || strings.Contains(role, "chapter") || strings.Contains(role, "bullet") {
			forbidden = append(forbidden, leaf.kind+"/"+leaf.role)
		}
		if editorialTextLeaf(leaf.kind, leaf.role) {
			family := strings.ToLower(strings.TrimSpace(leaf.fontFamily))
			if family == "" {
				missingFont++
			} else {
				fonts[family] = struct{}{}
			}
		}
		if leaf.entity {
			for _, digest := range leaf.digests {
				if digest = strings.ToLower(strings.TrimSpace(digest)); digest != "" {
					imageDigests[digest] = struct{}{}
				}
			}
		}
	}
	fontOK := len(fonts) == 1 && missingFont == 0
	fontDetail := fmt.Sprintf("families=%v missing=%d", sortedSet(fonts), missingFont)
	return []Criterion{
		criterion("important_phrase_leaves", float64(phrases), 2, phrases >= 2, fmt.Sprintf("visible standalone phrases=%d", phrases)),
		criterion("no_chapter_or_bullet_leaves", float64(len(forbidden)), 0, len(forbidden) == 0, strings.Join(forbidden, ", ")),
		criterion("uniform_text_font", float64(len(fonts)), 1, fontOK, fontDetail),
		criterion("distinct_entity_image_digests", float64(len(imageDigests)), 2, len(imageDigests) >= 2, fmt.Sprintf("unique entity image SHA-256 digests=%d", len(imageDigests))),
	}
}

func visibleEditorialLeaves(items []capmodel.OverlayItem) []visibleEditorialLeaf {
	leaves := make([]visibleEditorialLeaf, 0, len(items))
	for _, item := range items {
		if segments, ok := item.Segments(); ok && len(segments) > 0 {
			for _, segment := range segments {
				leaves = append(leaves, visibleEditorialLeaf{
					kind: segment.Kind, role: editorialRole(segment.Params),
					fontFamily: editorialFont(segment.CaptionFontFamily, segment.Style, segment.Params),
					entity:     strings.Contains(strings.ToLower(segment.Kind), "entity") || strings.TrimSpace(segment.EntityID) != "",
					digests:    editorialDigests(segment.Assets),
				})
			}
			continue
		}
		leaves = append(leaves, visibleEditorialLeaf{
			kind: item.Kind, role: editorialRole(item.Params),
			fontFamily: editorialFont(item.CaptionFontFamily, item.Style, item.Params),
			entity:     strings.Contains(strings.ToLower(item.Kind), "entity") || strings.TrimSpace(item.EntityID) != "" || item.EntityRef != nil,
			digests:    editorialDigests(item.AssetRefs),
		})
	}
	return leaves
}

func editorialRole(params map[string]any) string {
	if params == nil {
		return ""
	}
	role, _ := params["editorial_role"].(string)
	return strings.TrimSpace(role)
}

func editorialFont(caption string, style, params map[string]any) string {
	if strings.TrimSpace(caption) != "" {
		return strings.TrimSpace(caption)
	}
	for _, source := range []map[string]any{style, params} {
		if source == nil {
			continue
		}
		if family, ok := source["font_family"].(string); ok && strings.TrimSpace(family) != "" {
			return strings.TrimSpace(family)
		}
	}
	return ""
}

func editorialTextLeaf(kind, role string) bool {
	kind = strings.ToLower(strings.TrimSpace(kind))
	role = strings.ToLower(strings.TrimSpace(role))
	return strings.Contains(kind, "phrase") || kind == "number" || kind == "timeline_date" || kind == "entity_card" || kind == "lower_third" || strings.Contains(role, "bullet") || strings.Contains(role, "title")
}

func editorialDigests(refs []capmodel.OverlayAssetRef) []string {
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		if digest := strings.TrimSpace(ref.SHA256); digest != "" {
			out = append(out, digest)
		}
	}
	return out
}

func sortedSet(values map[string]struct{}) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func round2(value float64) float64 {
	return float64(int64(value*100+0.5)) / 100
}

func visualMomentsPerScene(items []capmodel.OverlayItem, sceneIDs []string) map[string]int {
	moments := make(map[string]int, len(sceneIDs))
	for _, sceneID := range sceneIDs {
		if sceneID = strings.TrimSpace(sceneID); sceneID != "" {
			moments[sceneID] = 0
		}
	}
	for _, item := range items {
		sceneID := strings.TrimSpace(item.SceneID)
		if sceneID == "" {
			continue
		}
		moments[sceneID]++
		if segments, ok := item.Segments(); ok && len(segments) > 1 {
			moments[sceneID] += len(segments) - 1
		}
	}
	return moments
}

func minSceneMoments(moments map[string]int) (int, string) {
	if len(moments) == 0 {
		return 0, "no scene IDs were supplied"
	}
	sceneIDs := make([]string, 0, len(moments))
	for sceneID := range moments {
		sceneIDs = append(sceneIDs, sceneID)
	}
	sort.Strings(sceneIDs)
	minimum := int(^uint(0) >> 1)
	details := make([]string, 0, len(sceneIDs))
	for _, sceneID := range sceneIDs {
		count := moments[sceneID]
		if count < minimum {
			minimum = count
		}
		details = append(details, fmt.Sprintf("%s=%d", sceneID, count))
	}
	return minimum, strings.Join(details, ", ")
}

// coverageKind mirrors the planner's coverage owner: decorative light leaks and
// full-canvas backgrounds are not editorial cards and cannot mask a desert.
func coverageKind(item capmodel.OverlayItem) bool {
	if kind := strings.ToLower(strings.TrimSpace(item.Kind)); kind == "light_leak" || kind == "clip_transition" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(item.TemplateID)) {
	case "background", "video_background":
		return false
	}
	return true
}

func itemWindowMS(item capmodel.OverlayItem) (int64, int64) {
	start, end := item.StartMs, item.EndMs
	if item.DurationUS > 0 {
		start = item.StartUS / 1000
		end = (item.StartUS + item.DurationUS + 999) / 1000
	}
	if end < start {
		end = start
	}
	return start, end
}

// CoverageIntervals is the exported projection of the gate's coverage rule.
// The deterministic gap repair runs before Evaluate and must measure the exact
// intervals the gate will measure; exporting this one function is what keeps a
// repair from closing a gap the gate never saw (or vice versa).
func CoverageIntervals(items []capmodel.OverlayItem) [][2]int64 {
	return coverageIntervals(items)
}

func coverageIntervals(items []capmodel.OverlayItem) [][2]int64 {
	intervals := make([][2]int64, 0, len(items))
	for _, item := range items {
		if !coverageKind(item) {
			continue
		}
		start, end := itemWindowMS(item)
		if end <= start {
			continue
		}
		intervals = append(intervals, [2]int64{start, end})
	}
	sort.Slice(intervals, func(i, j int) bool {
		if intervals[i][0] != intervals[j][0] {
			return intervals[i][0] < intervals[j][0]
		}
		return intervals[i][1] < intervals[j][1]
	})
	merged := intervals[:0]
	for _, interval := range intervals {
		if len(merged) > 0 && interval[0] <= merged[len(merged)-1][1] {
			if interval[1] > merged[len(merged)-1][1] {
				merged[len(merged)-1][1] = interval[1]
			}
			continue
		}
		merged = append(merged, interval)
	}
	return merged
}

func largestGapMS(intervals [][2]int64, planEndMS int64) int64 {
	var largest int64
	cursor := int64(0)
	for _, interval := range intervals {
		if interval[0] > cursor && interval[0]-cursor > largest {
			largest = interval[0] - cursor
		}
		if interval[1] > cursor {
			cursor = interval[1]
		}
	}
	if planEndMS > cursor && planEndMS-cursor > largest {
		largest = planEndMS - cursor
	}
	return largest
}

// textSurface is true for the card kinds that share the centered text plane.
// Images are a background layer and may legally sit under a phrase.
func textSurface(item capmodel.OverlayItem) bool {
	switch strings.ToLower(strings.TrimSpace(item.Kind)) {
	case "text_phrase", "quote", "number", "entity_card", "organization", "location", "concept", "lower_third":
		return true
	}
	return false
}

func overlappingTextCards(items []capmodel.OverlayItem) []string {
	var violations []string
	for i := range items {
		if !textSurface(items[i]) {
			continue
		}
		start, end := itemWindowUS(items[i])
		if end <= start {
			continue
		}
		for j := i + 1; j < len(items); j++ {
			if !textSurface(items[j]) {
				continue
			}
			if items[i].SceneID != "" && items[j].SceneID != "" && items[i].SceneID != items[j].SceneID {
				continue
			}
			otherStart, otherEnd := itemWindowUS(items[j])
			if otherEnd <= otherStart {
				continue
			}
			if start < otherEnd && otherStart < end {
				violations = append(violations, fmt.Sprintf("%s/%s [%d,%d)", items[i].ID, items[j].ID, start, end))
			}
		}
	}
	return violations
}

func itemWindowUS(item capmodel.OverlayItem) (int64, int64) {
	if item.DurationUS > 0 {
		start := item.StartUS
		return start, start + item.DurationUS
	}
	return item.StartMs * 1000, item.EndMs * 1000
}

// shortestCardMS reports the smallest centered-text hold in the plan, so the
// criterion value is a measurement rather than a restatement of its threshold.
func shortestCardMS(items []capmodel.OverlayItem, fallback int64) int64 {
	shortest := int64(0)
	for _, item := range items {
		if !textSurface(item) {
			continue
		}
		start, end := itemWindowMS(item)
		if end <= start {
			continue
		}
		if duration := end - start; shortest == 0 || duration < shortest {
			shortest = duration
		}
	}
	if shortest == 0 {
		return fallback
	}
	return shortest
}

func unreadableCards(items []capmodel.OverlayItem, minMS int64) []string {
	var violations []string
	for _, item := range items {
		if !textSurface(item) {
			continue
		}
		start, end := itemWindowMS(item)
		if end-start >= minMS {
			continue
		}
		violations = append(violations, fmt.Sprintf("%s (%d ms)", item.ID, end-start))
	}
	return violations
}

// CategoryFor maps an item onto the run-level overlay category that owns it.
// It mirrors the planner's group/category mapping so a zero-item category is
// measured on the same vocabulary the payload used.
func CategoryFor(item capmodel.OverlayItem) string {
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	role := ""
	if item.Params != nil {
		if value, ok := item.Params["editorial_role"].(string); ok {
			role = value
		}
	}
	switch kind {
	case "text_phrase":
		switch role {
		case "scene_title", "chapter_title":
			return "titles"
		case "scene_bullet", "chapter_bullet":
			return "bullets"
		}
		return "phrases"
	case "image", "entity_image", "product", "logo":
		return "images"
	case "map":
		return "maps"
	case "number":
		return "numbers"
	case "quote":
		return "quotes"
	case "brand_text":
		return "brand_text"
	case "entity_card", "organization", "location", "concept":
		return "entities"
	}
	return "phrases"
}

func emptyEnabledCategories(items []capmodel.OverlayItem, enabled map[string]string) []string {
	if len(enabled) == 0 {
		return nil
	}
	counts := make(map[string]int, len(enabled))
	for _, item := range items {
		counts[CategoryFor(item)]++
		if segments, ok := item.Segments(); ok {
			for _, segment := range segments {
				counts[CategoryFor(capmodel.OverlayItem{Kind: segment.Kind, Params: segment.Params})]++
			}
		}
	}
	names := make([]string, 0, len(enabled))
	for name := range enabled {
		names = append(names, name)
	}
	sort.Strings(names)
	var silent []string
	for _, name := range names {
		if strings.ToLower(strings.TrimSpace(enabled[name])) != "enabled" {
			continue
		}
		if counts[name] == 0 {
			silent = append(silent, name)
		}
	}
	return silent
}

// unsupportedTransparency finds items that ask the compositor for a real alpha
// channel while the plan declares a contract that has none. r80 forced
// transparency on `overlay-v1-noalpha` and the opaque windows turned into black
// artifacts. The structural rule is simple: alpha is a property of the
// contract, never of an individual item.
func unsupportedTransparency(items []capmodel.OverlayItem, contractID string) []string {
	supported, err := capmodel.SupportsTransparency(contractID)
	if err == nil && supported {
		return nil
	}
	var violations []string
	for _, item := range items {
		if !requestsTransparency(item) {
			continue
		}
		violations = append(violations, fmt.Sprintf("%s (contract %q has no alpha)", item.ID, strings.TrimSpace(contractID)))
	}
	return violations
}

func requestsTransparency(item capmodel.OverlayItem) bool {
	if truthy(item.Params, "transparent") || truthy(item.Params, "alpha") {
		return true
	}
	if item.Params != nil {
		if value, ok := item.Params["background"].(string); ok && strings.EqualFold(strings.TrimSpace(value), "transparent") {
			return true
		}
	}
	return truthy(item.Style, "transparent") || truthy(item.Style, "alpha")
}

func truthy(object map[string]any, key string) bool {
	if object == nil {
		return false
	}
	value, ok := object[key]
	if !ok {
		return false
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	case float64:
		return typed != 0
	}
	return false
}

func sourceDirectives(texts []string) []string {
	var violations []string
	for index, text := range texts {
		for _, directive := range scriptpkg.FindEditorialDirectives(text) {
			violations = append(violations, fmt.Sprintf("source_text[%d]: %q", index, clamp(directive.Phrase, 96)))
		}
	}
	return violations
}

func clamp(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}
