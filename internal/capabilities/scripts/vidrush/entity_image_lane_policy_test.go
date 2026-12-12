package vidrush

import (
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestEntityImageLaneKeepsExplicitOnlyAndHonorsDisabled(t *testing.T) {
	if !entityImageLaneEnabled(true, mediadomain.ImageSearchModeExplicitOnly) {
		t.Fatal("entity_images.enabled must keep the identity lane active in explicit_only")
	}
	if !entityImageLaneEnabled(true, "") {
		t.Fatal("the default image-search mode must keep the identity lane active")
	}
	if entityImageLaneEnabled(true, mediadomain.ImageSearchModeDisabled) {
		t.Fatal("image_search_mode=disabled must suppress the identity lane")
	}
	if entityImageLaneEnabled(false, mediadomain.ImageSearchModeAutomatic) {
		t.Fatal("the lane must stay off when entity_images.enabled is false")
	}
}

func TestEntityImageSurfaceEnabledKeepsExplicitOnlyIdentityLane(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		include []string
		mode    string
		want    bool
	}{
		{"explicit_only + entity_images", true, nil, mediadomain.ImageSearchModeExplicitOnly, true},
		{"explicit_only + include entities", false, []string{mediadomain.ExtractionIncludeEntities}, mediadomain.ImageSearchModeExplicitOnly, true},
		{"disabled + entity_images", true, nil, mediadomain.ImageSearchModeDisabled, false},
		{"no surface", false, nil, mediadomain.ImageSearchModeAutomatic, false},
		{"automatic + entity_images", true, nil, mediadomain.ImageSearchModeAutomatic, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := &scriptpkg.ResolvedGenerationPlan{MediaPlan: mediadomain.MediaPlanSpec{Extraction: mediadomain.MediaExtractionPolicy{
				ImageSearchMode: tc.mode,
				Include:         tc.include,
				EntityImages:    mediadomain.EntityImagePolicy{Enabled: tc.enabled},
			}}}
			if got := entityImageSurfaceEnabled(plan); got != tc.want {
				t.Fatalf("entityImageSurfaceEnabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEntityImageDiscoveryKeepsIdentityWithContextPins(t *testing.T) {
	plan := planInternetImageDiscovery(
		nil,
		[]string{"Ana Rossi portrait"},
		[]string{"Garlasco piazza"},
		true,
		false,
		nil,
	)
	if plan.Mode != internetImageDiscoverySearch {
		t.Fatalf("discovery mode = %v, want a search", plan.Mode)
	}
	if len(plan.Queries) != 2 || plan.Queries[0] != "Ana Rossi portrait" || plan.Queries[1] != "Garlasco piazza" {
		t.Fatalf("discovery queries = %#v, want identity first and the context pin retained", plan.Queries)
	}
}

func TestAutomaticEntityDiscoveryKeepsIdentityAndContextualLanes(t *testing.T) {
	plan := planInternetImageDiscoveryWithContext(
		[]string{"Garlasco piazza"},
		[]string{"Alberto Stasi portrait"},
		nil,
		true, true, false, nil,
	)
	want := []string{"Alberto Stasi portrait", "Garlasco piazza"}
	if len(plan.Queries) != len(want) {
		t.Fatalf("automatic queries = %#v, want %#v", plan.Queries, want)
	}
	for i := range want {
		if plan.Queries[i] != want[i] {
			t.Fatalf("automatic queries = %#v, want %#v", plan.Queries, want)
		}
	}
}

func TestExplicitOnlyDiscoveryDropsInferredContextualLane(t *testing.T) {
	plan := planInternetImageDiscoveryWithContext(
		[]string{"Garlasco piazza"},
		[]string{"Alberto Stasi portrait"},
		nil,
		true, false, false, nil,
	)
	if len(plan.Queries) != 1 || plan.Queries[0] != "Alberto Stasi portrait" {
		t.Fatalf("explicit_only queries = %#v, want only the identity lane", plan.Queries)
	}
}

func TestEntityImageDiscoveryDoesNotReuseAWarmHitMissingAnIdentity(t *testing.T) {
	covers := func(query string) bool { return query == "Garlasco piazza" }
	plan := planInternetImageDiscovery(
		nil,
		[]string{"Ana Rossi portrait"},
		[]string{"Garlasco piazza"},
		true,
		true,
		covers,
	)
	if plan.Mode != internetImageDiscoverySearch {
		t.Fatalf("discovery mode = %v, want a search because the portrait is not covered", plan.Mode)
	}
}
