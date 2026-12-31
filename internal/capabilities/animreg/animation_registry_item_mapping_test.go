package animreg

import (
	"reflect"
	"testing"
)

func TestUnsupportedTextMotionIsExcludedFromAutomaticSelection(t *testing.T) {
	registry := Canonical()
	entry, ok := registry.byID["isometric_plane_fold"]
	if !ok {
		t.Fatal("isometric_plane_fold must remain catalogued for auditability")
	}
	if entry.Status != "active" || entry.RendererSupported {
		t.Fatalf("isometric_plane_fold metadata = status %q, renderer_supported=%v; want active but not selectable until its GPU text path is fixed", entry.Status, entry.RendererSupported)
	}
	for _, group := range []string{"phrase.modern_apple", "phrase.all", "phrase.long"} {
		for _, id := range registry.Candidates(group) {
			if id == entry.ID {
				t.Errorf("unsupported motion %q leaked into automatic group %q", id, group)
			}
		}
	}
}

// TestItemMotionGroupsAreRegistryAuthored pins the overlay-kind → group mapping
// to the registry document. The mapping lives in `item_motion_groups.by_kind`,
// never in a Go switch, so an authored kind must resolve to exactly its authored
// groups and an unauthored kind must resolve to nil (callers then fall back to
// the default set).
func TestItemMotionGroupsAreRegistryAuthored(t *testing.T) {
	cases := map[string][]string{
		"text_phrase":      {"phrase.all", "phrase.short", "phrase.long", "bullet"},
		"important_phrase": {"phrase.all", "phrase.short", "phrase.long", "bullet"},
		"bullet":           {"phrase.all", "phrase.short", "phrase.long", "bullet"},
		"chart":            {"data"},
		"data":             {"data"},
		"shape":            {"phrase.all", "image.all", "data"},
		"logo":             {"image.all", "image.lightleak", "phrase.all"},
		"image":            {"image.all", "image.lightleak", "phrase.all"},
		"entity_image":     {"image.all", "image.lightleak", "phrase.all"},
		"image_popup":      {"image.all", "image.lightleak", "phrase.all"},
		"product":          {"image.all", "image.lightleak", "phrase.all"},
		"chapter_card":     {"phrase.all", "bullet"},
		"map":              {"image.map_centered"},
	}
	authored := Canonical().itemMotionGroups.ByKind
	if len(authored) != len(cases) {
		t.Fatalf("registry authors %d item kinds, test pins %d: a kind was added or removed without pinning it here", len(authored), len(cases))
	}
	for kind, want := range cases {
		if got := ItemMotionGroups(kind); !reflect.DeepEqual(got, want) {
			t.Errorf("ItemMotionGroups(%q) = %v, want %v", kind, got, want)
		}
		if got := ItemMotionGroups("  " + kind + " "); !reflect.DeepEqual(got, want) {
			t.Errorf("ItemMotionGroups must normalize the kind spelling, got %v for %q", got, kind)
		}
	}
	if got := ItemMotionGroups("definitely_not_a_kind"); got != nil {
		t.Errorf("unauthored kind must resolve to nil so the caller falls back, got %v", got)
	}
	if got := ItemDefaultMotionGroups(); len(got) == 0 {
		t.Error("the default item group set must not be empty")
	} else if !reflect.DeepEqual(got, []string{"phrase.all", "phrase.short", "image.all", "image.lightleak", "entity.caption", "entity.date", "entity.metric", "data", "bullet"}) {
		t.Errorf("default item groups = %v", got)
	}
}

// TestItemMotionGroupsReturnCopies keeps the pre-built index internal: a caller
// mutating the returned slice must not corrupt the registry for everyone else.
func TestItemMotionGroupsReturnCopies(t *testing.T) {
	groups := ItemMotionGroups("map")
	if len(groups) == 0 {
		t.Fatal("map kind must author at least one group")
	}
	groups[0] = "mutated_by_caller"
	if ItemMotionGroups("map")[0] == "mutated_by_caller" {
		t.Error("ItemMotionGroups handed out the registry index itself")
	}
	defaults := ItemDefaultMotionGroups()
	defaults[0] = "mutated_by_caller"
	if ItemDefaultMotionGroups()[0] == "mutated_by_caller" {
		t.Error("ItemDefaultMotionGroups handed out the registry index itself")
	}
}

// TestNumberMotionGroupsFollowTemplateRules pins the ordered template rules: the
// first rule whose token appears in the upper-cased template wins, and the
// fallback covers everything else.
func TestNumberMotionGroupsFollowTemplateRules(t *testing.T) {
	cases := []struct {
		template string
		want     []string
	}{
		{"date_card", []string{"entity.date"}},
		{"DATE_range", []string{"entity.date"}},
		{"metric_big", []string{"entity.metric"}},
		{"stat_block", []string{"entity.metric"}},
		{"plain_number", []string{"entity.date", "entity.metric", "phrase.all"}},
		{"", []string{"entity.date", "entity.metric", "phrase.all"}},
	}
	for _, tc := range cases {
		if got := ItemNumberMotionGroups(tc.template); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ItemNumberMotionGroups(%q) = %v, want %v", tc.template, got, tc.want)
		}
	}
}

func TestAutomaticCaptionAndImageRecipePoolsAreDerived(t *testing.T) {
	captions := canonicalAnimationRegistry.Candidates("entity.caption")
	if len(captions) != 31 {
		t.Fatalf("entity.caption = %d motions, want 31 across the three caption families", len(captions))
	}
	for _, id := range []string{"entity_caption_rise", "text_word_rise", "trump_entity_text_04"} {
		if !containsMotion(captions, id) {
			t.Errorf("entity.caption is missing %q", id)
		}
	}
	automatic := 0
	for _, id := range captions {
		if canonicalAnimationRegistry.AutomaticallySelectable(id) {
			automatic++
		}
	}
	if automatic != 9 {
		t.Fatalf("automatic caption pool = %d, want 9 after retirement and automatic-lane exclusions", automatic)
	}
	for id := range retiredAutomaticMotions {
		if canonicalAnimationRegistry.AutomaticallySelectable(id) {
			t.Errorf("retired automatic motion %q remains automatically selectable", id)
		}
	}

	recipes := canonicalAnimationRegistry.Candidates("image.recipe")
	if len(recipes) != 69 {
		t.Fatalf("image.recipe = %d motions, want 69 single-image recipe entrances", len(recipes))
	}
	for _, id := range []string{"image_border_draw_in", "brush_arrow_point", "web_browser_depth_dolly", "web_rect_border_trace", "paint_blob_reveal"} {
		if !containsMotion(recipes, id) {
			t.Errorf("image.recipe is missing %q", id)
		}
	}
	for _, excluded := range []string{"image_caption_frame_combo", "image_stack_focus"} {
		if containsMotion(recipes, excluded) {
			t.Errorf("image.recipe contains preconditioned motion %q", excluded)
		}
	}
}

func TestPresentationFamilyGroupsAreDerivedFromChrononTemplateFamily(t *testing.T) {
	hasPrefix := func(ids []string, prefix string) bool {
		for _, id := range ids {
			if len(id) >= len(prefix) && id[:len(prefix)] == prefix {
				return true
			}
		}
		return false
	}

	date := canonicalAnimationRegistry.Candidates("entity.date")
	for _, id := range []string{"date_fade_rise", "date_didone_archive_fade", "date_typewriter_year_type"} {
		if !containsMotion(date, id) {
			t.Errorf("entity.date is missing %q", id)
		}
		if !canonicalAnimationRegistry.Selectable(id, "entity.date") {
			t.Errorf("%q is not selectable in entity.date", id)
		}
	}
	if !hasPrefix(date, "date_didone_") || !hasPrefix(date, "date_typewriter_") {
		t.Errorf("entity.date does not cover every date presentation family: %v", date)
	}
	if !containsMotion(date, "date_calendar_flip") {
		t.Error("date_calendar_flip must stay certified in entity.date; the planner excludes it at selection time")
	}

	metric := canonicalAnimationRegistry.Candidates("entity.metric")
	if !containsMotion(metric, "metric_counter_scale_settle") {
		t.Error("entity.metric is missing metric_counter_scale_settle")
	}
	if !hasPrefix(metric, "metric_didone_") || !hasPrefix(metric, "metric_typewriter_") {
		t.Errorf("entity.metric does not cover every metric presentation family: %v", metric)
	}
}

// TestChartUpgradeIsRegistryAuthored pins the chart upgrade data and the fact
// that the chart/data kinds already resolve to the same group.
func TestChartUpgradeIsRegistryAuthored(t *testing.T) {
	chartGroups := ItemChartGroups()
	if !reflect.DeepEqual(chartGroups, []string{"data"}) {
		t.Fatalf("chart groups = %v, want [data]", chartGroups)
	}
	if got := ItemChartParams(); !reflect.DeepEqual(got, []string{"chart_bar", "chart_card"}) {
		t.Fatalf("chart params = %v, want [chart_bar chart_card]", got)
	}
	for _, kind := range []string{"chart", "data"} {
		if got := ItemMotionGroups(kind); !reflect.DeepEqual(got, chartGroups) {
			t.Errorf("kind %q must already resolve to the chart group, got %v", kind, got)
		}
	}
}

// TestVisualIntentsTableIsRegistryAuthored pins the semantic-type table to the
// registry document: the preset families and the editorial priorities are data,
// so the planner's typed vocabulary must be a pure projection of them.
func TestVisualIntentsTableIsRegistryAuthored(t *testing.T) {
	intents := VisualIntents()
	if len(intents) != 18 {
		t.Fatalf("visual intents = %d, want the 18 canonical semantic types", len(intents))
	}
	want := map[string]VisualIntentSpec{
		"PERSON":           {Kind: "ENTITY_IMAGE", Family: "person_image", Priority: 80},
		"ORGANIZATION":     {Kind: "ORGANIZATION_CARD", Family: "organization", Priority: 50},
		"LOCATION":         {Kind: "LOCATION_CARD", Family: "location", Priority: 55},
		"DATE":             {Kind: "DATE_BADGE", Family: "date", Priority: 60},
		"MONEY":            {Kind: "IMPORTANT_NUMBER", Family: "money", Priority: 90},
		"NUMBER":           {Kind: "IMPORTANT_NUMBER", Family: "number", Priority: 70},
		"PERCENTAGE":       {Kind: "IMPORTANT_NUMBER", Family: "percentage", Priority: 88},
		"IMPORTANT_PHRASE": {Kind: "IMPORTANT_TEXT", Family: "important_phrase", Priority: 100},
		"QUOTE":            {Kind: "QUOTE_CARD", Family: "quote", Priority: 75},
		"CLAIM":            {Kind: "IMPORTANT_TEXT", Family: "claim", Priority: 72},
		"STATISTIC":        {Kind: "IMPORTANT_NUMBER", Family: "statistic", Priority: 85},
		"RANKING":          {Kind: "RANKING_BADGE", Family: "ranking", Priority: 75},
		"TITLE":            {Kind: "TITLE_CARD", Family: "title", Priority: 70},
		"EVENT":            {Kind: "EVENT_BADGE", Family: "event", Priority: 50},
		"IMAGE_ENTITY":     {Kind: "ENTITY_IMAGE", Family: "image_entity", Priority: 60},
		"PRODUCT":          {Kind: "ENTITY_IMAGE", Family: "product", Priority: 65},
		"TIME":             {Kind: "IMPORTANT_NUMBER", Family: "time", Priority: 58},
		"CHAPTER":          {Kind: "CHAPTER_CARD", Family: "chapter_card", Priority: 68},
	}
	for semanticType, spec := range want {
		if got := intents[semanticType]; got != spec {
			t.Errorf("visual intent %q = %+v, want %+v", semanticType, got, spec)
		}
	}
	intents["PERSON"] = VisualIntentSpec{Kind: "mutated_by_caller"}
	if VisualIntents()["PERSON"].Kind == "mutated_by_caller" {
		t.Error("VisualIntents handed out the registry table itself")
	}
}

// TestMotionFamiliesClassifiesEveryNumericCandidate pins ANIMRAND-12: every
// date/metric motion the planner can select carries a registry-derived family,
// so the planner never has to read the id prefix.
func TestMotionFamiliesClassifiesEveryNumericCandidate(t *testing.T) {
	families := MotionFamilies()
	for _, group := range []string{"entity.date", "entity.metric"} {
		candidates := AnimationCandidates(group)
		if len(candidates) == 0 {
			t.Fatalf("%s has no candidates", group)
		}
		for _, id := range candidates {
			if _, ok := families[id]; !ok {
				t.Fatalf("%s candidate %q has no registry family", group, id)
			}
		}
	}
	if got := families["date_fade_rise"]; got != "classic" {
		t.Fatalf("date_fade_rise family=%q, want classic", got)
	}
	if got := families["date_didone_era_settle"]; got != "didone" {
		t.Fatalf("date_didone_era_settle family=%q, want didone", got)
	}
	if got := families["metric_typewriter_key_strike"]; got != "typewriter" {
		t.Fatalf("metric_typewriter_key_strike family=%q, want typewriter", got)
	}
}

// TestPhraseMotionFamiliesCoversEveryActivePhrase pins ANIMRAND-12 for the
// phrase lanes: every active phrase motion carries registry metadata, so the
// planner never has to infer a family from the id prefix. A new catalog entry
// without a family fails this gate instead of silently becoming `other`.
func TestPhraseMotionFamiliesCoversEveryActivePhrase(t *testing.T) {
	families := PhraseMotionFamilies()
	allowed := map[string]bool{
		"typewriter":    true,
		"web":           true,
		"product":       true,
		"editorial":     true,
		"classic_apple": true,
		"modern_apple":  true,
		"apple_clean":   true,
		"documentary":   true,
		"text_3d":       true,
		"brush":         true,
		"other":         true,
	}
	for _, entry := range canonicalAnimationRegistry.entries {
		if entry.Status != "active" || !entry.RendererSupported || !isPhraseMotionEntry(entry) {
			continue
		}
		family, ok := families[entry.ID]
		if !ok {
			t.Errorf("active phrase %q has no registry phrase_family", entry.ID)
			continue
		}
		if !allowed[family] {
			t.Errorf("active phrase %q has unknown family %q", entry.ID, family)
		}
	}
	for id, want := range map[string]string{
		"short_phrase_web_aperture_scan":         "web",
		"typewriter_glyph_drift_short":           "typewriter",
		"typewriter_glyph_wrap_long":             "typewriter",
		"short_phrase_product_per_word_rise":     "product",
		"short_phrase_editorial_focus_resolve":   "editorial",
		"classic_playfair_baseline_rise":         "classic_apple",
		"phrase_apple_clean_01_blur_soft_reveal": "apple_clean",
		"doc_01_yellow_marker_sweep":             "documentary",
		"text_3d_camera_push":                    "text_3d",
	} {
		if got := families[id]; got != want {
			t.Errorf("phrase family %q=%q, want %q", id, got, want)
		}
	}
	delete(families, "short_phrase_web_aperture_scan")
	if _, ok := PhraseMotionFamilies()["short_phrase_web_aperture_scan"]; !ok {
		t.Error("PhraseMotionFamilies handed out the registry map itself")
	}
}

func TestPhraseFamilySelectorAliasMatchesPlannerMetadata(t *testing.T) {
	if got := CanonicalPhraseMotionFamily("documentary_highlighting_v1"); got != "documentary" {
		t.Fatalf("canonical documentary selector = %q, want the BrainRust family label", got)
	}
	ids := AnimationCandidatesForFamily("phrase.documentary", "documentary_highlighting_v1")
	if len(ids) == 0 {
		t.Fatal("preflight found no documentary candidates for the same alias sent to BrainRust")
	}
	families := PhraseMotionFamilies()
	for _, id := range ids {
		if families[id] != "documentary" {
			t.Errorf("candidate %q has planner family %q, want documentary", id, families[id])
		}
	}
	if got := CanonicalPhraseMotionFamily("modern_product_v1"); got != "" {
		t.Fatalf("unknown historical selector must fail closed, got %q", got)
	}
}
