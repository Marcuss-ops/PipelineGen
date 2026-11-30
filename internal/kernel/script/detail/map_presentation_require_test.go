package detail

import (
	"strings"
	"testing"
)

// TestNormalizeMapRequirementsIsAClosedVocabulary checks the ingress gate: a
// typo in `require` must never degrade into "no requirement". It fails with the
// field named and the accepted ids listed.
func TestNormalizeMapRequirementsIsAClosedVocabulary(t *testing.T) {
	if _, err := NormalizeMapRequirements([]string{"pin_accent"}); err == nil {
		t.Fatal("an unknown capability id must fail closed at ingress")
	} else if !strings.Contains(err.Error(), "pins, pin_timing, area_glow, pin_presentation") {
		t.Fatalf("the error must list the accepted ids, got %v", err)
	}
	got, err := NormalizeMapRequirements([]string{" PIN_TIMING ", "pins", "pin_timing"})
	if err != nil {
		t.Fatalf("canonical ids must be accepted: %v", err)
	}
	if len(got) != 2 || got[0] != "pin_timing" || got[1] != "pins" {
		t.Fatalf("requirements must be lowercased and de-duplicated in order, got %v", got)
	}
	if _, err := NormalizeMapRequirements([]string{""}); err == nil {
		t.Fatal("an empty capability id must fail closed")
	}
}

// TestNormalizeCarriesTheRequirementList is the end-to-end shape check on the
// canonical owner: the resolved presentation — the ONLY shape downstream owners
// read — carries the mandatory list.
func TestNormalizeCarriesTheRequirementList(t *testing.T) {
	spec := &MapPresentationSpec{Require: []string{"pins", "pin_timing"}}
	resolved, err := spec.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if len(resolved.Require) != 2 || resolved.Require[0] != "pins" || resolved.Require[1] != "pin_timing" {
		t.Fatalf("resolved presentation lost the requirement list: %v", resolved.Require)
	}
	// An absent spec stays absent: no default requirement is invented, because
	// a default requirement would fail maps the caller never constrained.
	absent, err := (*MapPresentationSpec)(nil).Normalize()
	if err != nil {
		t.Fatalf("Normalize(nil): %v", err)
	}
	if len(absent.Require) != 0 {
		t.Fatalf("an absent spec must not invent requirements, got %v", absent.Require)
	}
	// An unknown id in the spec fails at the same gate.
	if _, err := (&MapPresentationSpec{Require: []string{"nope"}}).Normalize(); err == nil {
		t.Fatal("Normalize must reject an unknown requirement")
	}
}
