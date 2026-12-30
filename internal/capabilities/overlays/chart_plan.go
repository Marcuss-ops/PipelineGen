package overlays

// Package overlays — chart_plan.go wires grounded numeric comparisons into
// runtime bar charts.
//
// A chart is a visual comparison of already-grounded number annotations
// ("42% vs 18%"): it is lowered to one IMPORTANT_PHRASE text label and
// preset-less SHAPE rect bars. The unsupported shape.chart pseudo-shape and
// chart data payload are never emitted; worker support is ordinary text/rect.
//
// Provenance and timing rules (fail-soft, never guessed):
//   - values come ONLY from the scene's own grounded Numbers (certified
//     speech timing + NLP entity text); parseChartValue accepts strict
//     verbatim digit strings (optional decimal comma/dot, trailing % or
//     currency sign) and skips everything else — Italian number words,
//     embedded digits ("abc123") and unbounded magnitudes are never
//     coerced, so a qualitative scene yields no chart rather than a
//     fabricated one;
//   - one chart per scene, only when 2..6 values parse (extras beyond 6
//     are dropped in time order; the chart plots exactly its data array);
//   - the chart window is the verbatim span of its plotted numbers
//     (first start → last end), minimum ChartMinWindowUS; anything
//     smaller stays empty (X10: no element outside timing);
//   - BuildPlan applies the emission budget gate: SHAPE is structural
//     (never counted/dropped by DegradeOverlaps), so a chart whose window
//     already carries budget-or-more content items is skipped at emission.
//     Charts therefore compete for screen space like any other content.
// Deterministic: same scenes → same placements → same items.

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

// Chart value/window limits.
const (
	// ChartMinValues/ChartMaxValues bound one chart's data array: fewer
	// than 2 is not a comparison, more than 6 does not stay readable.
	ChartMinValues = 2
	ChartMaxValues = 6
	// ChartMinWindowUS is the smallest chart window worth rendering.
	ChartMinWindowUS int64 = 2_000_000
)

// ChartPlacement is one bar chart bound to a scene's numeric span.
type ChartPlacement struct {
	SceneID       string
	SeriesID      string
	SubjectID     string
	SubjectLabel  string
	UnitCode      string
	UnitLabel     string
	FactIDs       []string
	SourceRefs    []string
	WindowStartUS int64
	WindowEndUS   int64
	Values        []float64
	Labels        []string
}

// parseChartValue parses a strict verbatim numeric label: optional
// whitespace, digits with one decimal separator (dot or comma), one
// optional trailing %/currency sign. Anything else is rejected so the
// chart can never invent or coerce a value.
func ParseChartValue(text string) (float64, bool) {
	t := strings.TrimSpace(text)
	if t == "" {
		return 0, false
	}
	t = strings.Trim(t, "%€$£¥")
	t = strings.TrimSpace(t)
	if t == "" {
		return 0, false
	}
	t = strings.ReplaceAll(t, " ", "")
	if strings.Count(t, ",") == 1 && !strings.Contains(t, ".") {
		t = strings.ReplaceAll(t, ",", ".")
	} else {
		t = strings.ReplaceAll(t, ",", "")
	}
	if t == "" || t == "-" || t == "." || t == "-." {
		return 0, false
	}
	digits := 0
	dot := false
	for i, r := range t {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '.' && !dot && i > 0:
			dot = true
		case r == '-' && i == 0:
			// leading sign only
		default:
			return 0, false
		}
	}
	if digits == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// chartBarMotionID is the entrance motion every chart bar carries. It is
// owned by the RenderingGen runtime catalog (histograms_data_v1): opacity plus
// scale_y, no 3D and no camera, so it lowers to plain rect animation on every
// backend. Keeping it in one constant means a calibration change is one edit
// and the emitted plans stay deterministic.
const chartBarMotionID = "data_histogram_stagger_up"

// BuildChartItems lowers each grounded comparison into a label text layer and
// native rectangular bars. Chronon RenderPlan V3 deliberately rejects
// shape.chart; each rectangle and text layer is a certified primitive and all
// layers retain the exact grounded comparison window. Invalid placements are
// skipped, never guessed.
func BuildChartItems(planID string, placements []ChartPlacement, canvasW, canvasH int) []capmodel.OverlayItem {
	if canvasW <= 0 || canvasH <= 0 {
		return []capmodel.OverlayItem{}
	}
	var out []capmodel.OverlayItem
	usedIDs := map[string]struct{}{}
	for _, p := range placements {
		sceneID := strings.TrimSpace(p.SceneID)
		if sceneID == "" || strings.TrimSpace(p.SeriesID) == "" || strings.TrimSpace(p.SubjectID) == "" ||
			strings.TrimSpace(p.SubjectLabel) == "" || strings.TrimSpace(p.UnitCode) == "" ||
			len(p.FactIDs) != len(p.Values) || len(p.SourceRefs) != len(p.Values) ||
			p.WindowStartUS < 0 || p.WindowEndUS <= p.WindowStartUS ||
			len(p.Values) < ChartMinValues || len(p.Values) > ChartMaxValues || len(p.Labels) != len(p.Values) {
			continue
		}
		valid := true
		maxAbs := 0.0
		seenFacts := make(map[string]struct{}, len(p.FactIDs))
		for i, value := range p.Values {
			factID, sourceRef := strings.TrimSpace(p.FactIDs[i]), strings.TrimSpace(p.SourceRefs[i])
			if math.IsNaN(value) || math.IsInf(value, 0) || strings.TrimSpace(p.Labels[i]) == "" || factID == "" || sourceRef == "" {
				valid = false
				break
			}
			if _, duplicate := seenFacts[factID]; duplicate {
				valid = false
				break
			}
			seenFacts[factID] = struct{}{}
			if math.Abs(value) > maxAbs {
				maxAbs = math.Abs(value)
			}
		}
		if !valid {
			continue
		}
		startMS, endMS := p.WindowStartUS/1000, (p.WindowEndUS+999)/1000
		if endMS <= startMS {
			continue
		}
		chartKey := itemID(sceneID, "chart", strings.Join([]string{strings.TrimSpace(p.SeriesID), strings.TrimSpace(p.SubjectID), strings.TrimSpace(p.UnitCode)}, "-"))
		if _, dup := usedIDs[chartKey]; dup {
			continue
		}
		usedIDs[chartKey] = struct{}{}
		chartW := float64(canvasW) * 0.72
		chartH := float64(canvasH) * 0.42
		left := (float64(canvasW) - chartW) / 2
		top := (float64(canvasH) - chartH) / 2
		rowH := chartH / float64(len(p.Values))
		labelTexts := make([]string, len(p.Labels))
		for i, label := range p.Labels {
			labelTexts[i] = strings.TrimSpace(label)
		}
		heading := strings.TrimSpace(p.SubjectLabel)
		if unitLabel := strings.TrimSpace(p.UnitLabel); unitLabel != "" {
			heading += " (" + unitLabel + ")"
		}
		labelTexts = append([]string{heading}, labelTexts...)
		labelItem := capmodel.OverlayItem{
			ID: chartKey, SceneID: sceneID, Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE",
			// IMPORTANT_PHRASE is a preset-driven template: RenderingGen rejects a
			// label without a preset_id, so the shared label card carries the same
			// certified phrase preset every other phrase item does. The SHAPE bars
			// stay preset-less (structural primitives).
			PresetID: string(PresetModernPhrase),
			Text:     strings.Join(labelTexts, "\n"),
			StartMs:  startMS, EndMs: endMS, StartUS: p.WindowStartUS, DurationUS: p.WindowEndUS - p.WindowStartUS,
			Params: map[string]any{
				"position_x": left + chartW*0.24, "position_y": top + chartH/2,
				"width": chartW * 0.44, "height": chartH,
				"font_size_px": math.Min(float64(canvasH)*0.042, 44), "fill": "#FFFFFF", "position": "center", "style": "headline",
				"chart_card": true, "chart_group_id": chartKey, "series_id": p.SeriesID,
				"subject_id": p.SubjectID, "unit_code": p.UnitCode,
				"fact_ids": append([]string(nil), p.FactIDs...), "source_refs": append([]string(nil), p.SourceRefs...),
			},
		}
		out = append(out, labelItem)
		const maxBarWidthRatio = 0.44
		maxBarWidth := chartW * maxBarWidthRatio
		barHeight := math.Max(4, rowH*0.52)
		for i, value := range p.Values {
			fraction := 0.0
			if maxAbs > 0 {
				fraction = math.Abs(value) / maxAbs
			}
			barWidth := math.Max(4, maxBarWidth*fraction)
			barID := chartKey + fmt.Sprintf("__bar_%02d", i)
			// RenderingGen/Chronon positions shape layers by their center.
			// Keep every bar inside the right-hand plot column by placing its
			// center half its width after the plot's left edge, and center it
			// vertically within its row.
			barX := left + chartW*0.52 + barWidth/2
			barY := top + rowH*(float64(i)+0.5)
			out = append(out, capmodel.OverlayItem{
				ID: barID, SceneID: sceneID, Kind: "shape", TemplateID: "SHAPE",
				// Bars must enter, not pop: a static rect reads as a still image
				// and the certification contract asks for a visible chart
				// animation. data_histogram_stagger_up is the certified
				// histograms_data_v1 entrance (opacity + scale_y, no 3D, no
				// camera) and is registered in the RenderingGen runtime catalog;
				// it is the same motion the worker contract test renders.
				MotionID: chartBarMotionID,
				StartMs:  startMS, EndMs: endMS, StartUS: p.WindowStartUS, DurationUS: p.WindowEndUS - p.WindowStartUS,
				Params: map[string]any{
					"shape": "rect", "width": barWidth, "height": barHeight,
					"position": []float64{barX, barY}, "fill": []float64{0.20, 0.78, 0.94, 1}, "chart_bar": true, "chart_group_id": chartKey,
				},
			})
		}
	}
	if out == nil {
		return []capmodel.OverlayItem{}
	}
	return out
}

// MaterializeChartItems turns the planner's per-value chart candidates into
// the label card plus native bars the renderer actually draws. The Rust
// planner marks each grounded chart value as an ordinary number item with
// `params.chart = true`; without this pass those values render as separate
// number cards and the graph never exists.
//
// It is deterministic and idempotent: a plan that already carries a chart
// card is left untouched, and scenes without a readable comparison keep their
// original cards. Returns the number of chart cards materialized.
type chartMaterializeCandidate struct {
	index        int
	value        float64
	start        int64
	end          int64
	label        string
	factID       string
	sourceRef    string
	seriesID     string
	subjectID    string
	subjectLabel string
	unitCode     string
	unitLabel    string
}

func MaterializeChartItems(plan *capmodel.OverlayPlan) (int, error) {
	if plan == nil || len(plan.Items) == 0 {
		return 0, nil
	}
	for _, item := range plan.Items {
		if item.Params != nil && item.Params["chart_card"] == true {
			return plan.ChartCards, nil
		}
	}
	byScene := map[string][]chartMaterializeCandidate{}
	for index, item := range plan.Items {
		if item.Params == nil || item.Params["chart"] != true || capmodel.IsChainItemKind(item.Kind) {
			continue
		}
		value, ok := ParseChartValue(item.Text)
		if !ok {
			continue
		}
		factID := chartStringParam(item.Params, "fact_id")
		sourceRef := chartStringParam(item.Params, "source_ref")
		seriesID := chartStringParam(item.Params, "series_id")
		subjectID := chartStringParam(item.Params, "subject_id")
		subjectLabel := chartStringParam(item.Params, "subject_label")
		unitCode := chartStringParam(item.Params, "unit_code")
		unitLabel := chartStringParam(item.Params, "unit_label")
		if factID == "" || sourceRef == "" || seriesID == "" || subjectID == "" || subjectLabel == "" || unitCode == "" {
			continue
		}
		startUS, endUS := item.StartUS, item.StartUS+item.DurationUS
		if item.DurationUS <= 0 {
			startUS, endUS = item.StartMs*1000, item.EndMs*1000
		}
		if endUS <= startUS {
			continue
		}
		byScene[item.SceneID] = append(byScene[item.SceneID], chartMaterializeCandidate{
			index: index, value: value, start: startUS, end: endUS, label: strings.TrimSpace(item.Text),
			factID: factID, sourceRef: sourceRef, seriesID: seriesID, subjectID: subjectID,
			subjectLabel: subjectLabel, unitCode: unitCode, unitLabel: unitLabel,
		})
	}
	if len(byScene) == 0 {
		return 0, nil
	}
	scenes := make([]string, 0, len(byScene))
	for scene := range byScene {
		scenes = append(scenes, scene)
	}
	sort.Strings(scenes)
	remove := make(map[int]struct{})
	insertAt := map[int][]capmodel.OverlayItem{}
	cards := 0
	for _, scene := range scenes {
		groups := make(map[string][]chartMaterializeCandidate)
		for _, candidate := range byScene[scene] {
			key := strings.Join([]string{candidate.seriesID, candidate.subjectID, candidate.unitCode, candidate.subjectLabel, candidate.unitLabel}, "\x00")
			groups[key] = append(groups[key], candidate)
		}
		keys := make([]string, 0, len(groups))
		for key := range groups {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			candidates := groups[key]
			if len(candidates) < ChartMinValues || len(candidates) > ChartMaxValues {
				continue
			}
			sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].start < candidates[j].start })
			start, end := candidates[0].start, candidates[0].end
			placement := ChartPlacement{
				SceneID: scene, SeriesID: candidates[0].seriesID, SubjectID: candidates[0].subjectID,
				SubjectLabel: candidates[0].subjectLabel, UnitCode: candidates[0].unitCode, UnitLabel: candidates[0].unitLabel,
				WindowStartUS: start, WindowEndUS: end,
			}
			seenFacts := make(map[string]struct{}, len(candidates))
			valid := true
			for _, candidate := range candidates {
				if _, duplicate := seenFacts[candidate.factID]; duplicate {
					valid = false
					break
				}
				seenFacts[candidate.factID] = struct{}{}
				if candidate.start < placement.WindowStartUS {
					placement.WindowStartUS = candidate.start
				}
				if candidate.end > placement.WindowEndUS {
					placement.WindowEndUS = candidate.end
				}
				placement.Values = append(placement.Values, candidate.value)
				placement.Labels = append(placement.Labels, candidate.label)
				placement.FactIDs = append(placement.FactIDs, candidate.factID)
				placement.SourceRefs = append(placement.SourceRefs, candidate.sourceRef)
			}
			if !valid || placement.WindowEndUS-placement.WindowStartUS < ChartMinWindowUS ||
				chartWindowCrowded(plan.Items, placement.WindowStartUS, placement.WindowEndUS, DefaultOverlapBudget) {
				continue
			}
			built := BuildChartItems(plan.PlanID, []ChartPlacement{placement}, plan.Width, plan.Height)
			if len(built) == 0 {
				continue
			}
			for _, candidate := range candidates {
				remove[candidate.index] = struct{}{}
			}
			insertAt[candidates[0].index] = built
			cards++
		}
	}
	if cards == 0 {
		return 0, nil
	}
	items := make([]capmodel.OverlayItem, 0, len(plan.Items)+cards*4)
	for index, item := range plan.Items {
		if built, ok := insertAt[index]; ok {
			items = append(items, built...)
		}
		if _, drop := remove[index]; drop {
			continue
		}
		items = append(items, item)
	}
	plan.Items = items
	plan.ChartCards = cards
	plan.ChartPlacements = cards
	plan.Fingerprint = ""
	if err := plan.Validate(); err != nil {
		return 0, fmt.Errorf("materialize chart items: %w", err)
	}
	return cards, nil
}

func chartStringParam(params map[string]any, key string) string {
	if params == nil {
		return ""
	}
	value, _ := params[key].(string)
	return strings.TrimSpace(value)
}

// chartWindowCrowded reports whether the chart window already has budget-or-
// more competing content items. A chart's bars are structural rects, while its
// single label card is the admitted content unit; this keeps the comparison
// atomic while allowing it to compete like ordinary content.
func chartWindowCrowded(items []capmodel.OverlayItem, startUS, endUS int64, budget int) bool {
	if budget <= 0 {
		budget = DefaultOverlapBudget
	}
	overlapping := 0
	for _, item := range items {
		if item.Params != nil && item.Params["chart"] == true {
			continue
		}
		if contentPriorityForTemplateLegacy(item) == PriorityStructural {
			continue
		}
		start, end := item.StartUS, item.StartUS+item.DurationUS
		if item.DurationUS <= 0 {
			start, end = item.StartMs*1000, item.EndMs*1000
		}
		if start < endUS && startUS < end {
			overlapping++
			if overlapping >= budget {
				return true
			}
		}
	}
	return false
}
