package stockpool

import (
	"errors"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

func TestSelectCanonicalIsIndependentOfRowOrder(t *testing.T) {
	const driveID = "drive-1"
	const canonicalSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const staleSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	canonical := stockAsset(driveID, driveID, canonicalSHA, true)
	stale := stockAsset("legacy-row", driveID, staleSHA, true)

	for _, rows := range [][]*asset.Asset{{canonical, stale}, {stale, canonical}} {
		got, err := SelectCanonical(driveID, rows)
		if err != nil {
			t.Fatalf("canonical row must resolve without ambiguity: %v", err)
		}
		if got == nil || got.ID != driveID {
			t.Fatalf("selected %+v, want canonical row %q", got, driveID)
		}
	}
}

func TestSelectCanonicalIgnoresInactiveRowsWhenAnActiveRowExists(t *testing.T) {
	const driveID = "drive-2"
	const activeSHA = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	deleted := stockAsset("retired", driveID, strings.Repeat("d", 64), true)
	deleted.LifecycleState = asset.StateDeleted
	active := stockAsset("still-live", driveID, activeSHA, true)

	got, err := SelectCanonical(driveID, []*asset.Asset{deleted, active})
	if err != nil {
		t.Fatalf("a retired duplicate is not an ambiguity: %v", err)
	}
	if got == nil || got.ID != "still-live" {
		t.Fatalf("selected %+v, want the active row", got)
	}
}

func TestSelectCanonicalTieBreaksAgreeingLegacyRowsDeterministically(t *testing.T) {
	const driveID = "drive-3"
	const sha = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	first := stockAsset("legacy-a", driveID, sha, true)
	second := stockAsset("legacy-b", driveID, sha, true)

	for _, rows := range [][]*asset.Asset{{first, second}, {second, first}} {
		got, err := SelectCanonical(driveID, rows)
		if err != nil {
			t.Fatalf("agreeing identities must not conflict: %v", err)
		}
		if got == nil || got.ID != "legacy-a" {
			t.Fatalf("selected %+v, want the lexicographically smallest id", got)
		}
	}
}

func TestSelectCanonicalRefusesConflictingLegacyRows(t *testing.T) {
	const driveID = "drive-4"
	first := stockAsset("legacy-a", driveID, strings.Repeat("1", 64), true)
	second := stockAsset("legacy-b", driveID, strings.Repeat("2", 64), true)

	_, err := SelectCanonical(driveID, []*asset.Asset{first, second})
	if err == nil {
		t.Fatal("two different live identities for one Drive locator must fail closed")
	}
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("error %T is not *ConflictError: %v", err, err)
	}
	for _, want := range []string{"conflicting catalog identities", driveID, "legacy-a", "legacy-b"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not name %q", err.Error(), want)
		}
	}
}

func TestSelectCanonicalEmptyAndUnrelatedRows(t *testing.T) {
	if got, err := SelectCanonical("missing", nil); err != nil || got != nil {
		t.Fatalf("empty resolution = (%v, %v), want (nil, nil)", got, err)
	}
	other := stockAsset("asset-other", "drive-other", strings.Repeat("f", 64), true)
	if got, err := SelectCanonical("missing", []*asset.Asset{other}); err != nil || got != nil {
		t.Fatalf("unrelated row resolution = (%v, %v), want (nil, nil)", got, err)
	}
}

func TestSelectCanonicalByDriveIDUsesTheSameConflictRule(t *testing.T) {
	const driveID = "drive-5"
	rows := []*asset.Asset{
		stockAsset("legacy-a", driveID, strings.Repeat("3", 64), true),
		stockAsset("legacy-b", driveID, strings.Repeat("4", 64), true),
	}
	resolution := SelectCanonicalByDriveID(rows)[driveID]
	if !resolution.Conflict || resolution.Asset != nil {
		t.Fatalf("resolution = %+v, want Conflict with no asset", resolution)
	}
}
