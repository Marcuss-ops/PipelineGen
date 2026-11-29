package animreg

import (
	"fmt"
	"testing"
)

// TestPhraseLanesCertifyTheShortLongSplit certifies the producer half of
// PHRASEMOT-01/08: the long lane contains only long-capable motions, every
// short bucket contains only short-capable ones, and a motion whose own
// `word_count` is known is never listed in the wrong length bucket.
func TestPhraseLanesCertifyTheShortLongSplit(t *testing.T) {
	long := AnimationCandidates("phrase.long")
	if len(long) == 0 {
		t.Fatal("phrase.long is empty")
	}
	for _, id := range long {
		if !Canonical().LaneCompatible(id, "long") {
			t.Errorf("long lane offers %q, which is not declared long-capable", id)
		}
		if Canonical().IsRetired(id) || !Canonical().RendererSupported(id) {
			t.Errorf("long lane offers non-active motion %q", id)
		}
	}
	for words := 1; words <= 5; words++ {
		bucket := AnimationCandidates(fmt.Sprintf("phrase.short.words_%d", words))
		if len(bucket) == 0 {
			t.Fatalf("short bucket %d is empty", words)
		}
		for _, id := range bucket {
			if !Canonical().LaneCompatible(id, "short") {
				t.Errorf("bucket %d offers %q, which is not declared short-capable", words, id)
			}
			if declared, ok := Canonical().WordCount(id); ok && declared != words {
				t.Errorf("bucket %d offers %q, which declares word_count %d", words, id, declared)
			}
		}
	}
}

// TestSharedPhraseGesturesReachBothLanes pins the other half: a motion that
// declares both lanes must be offered by the long pool and by the short bucket
// its own word_count names (or by at least one bucket when it is length
// agnostic). A shared gesture cannot silently disappear from one side.
func TestSharedPhraseGesturesReachBothLanes(t *testing.T) {
	long := map[string]bool{}
	for _, id := range AnimationCandidates("phrase.long") {
		long[id] = true
	}
	buckets := make(map[int]map[string]bool, 5)
	for words := 1; words <= 5; words++ {
		set := map[string]bool{}
		for _, id := range AnimationCandidates(fmt.Sprintf("phrase.short.words_%d", words)) {
			set[id] = true
		}
		buckets[words] = set
	}
	shared := 0
	for _, entry := range canonicalAnimationRegistry.entries {
		if entry.Status != "active" || !entry.RendererSupported {
			continue
		}
		if !isPhraseMotionEntry(entry) {
			continue
		}
		if !Canonical().LaneCompatible(entry.ID, "short") || !Canonical().LaneCompatible(entry.ID, "long") {
			continue
		}
		shared++
		if !long[entry.ID] {
			t.Errorf("shared motion %q is missing from phrase.long", entry.ID)
		}
		if entry.WordCount >= 1 && entry.WordCount <= 5 {
			if !buckets[entry.WordCount][entry.ID] {
				t.Errorf("shared motion %q declares %d words but is missing from that bucket", entry.ID, entry.WordCount)
			}
			continue
		}
		found := false
		for _, set := range buckets {
			found = found || set[entry.ID]
		}
		if !found {
			t.Errorf("shared motion %q is absent from every short bucket", entry.ID)
		}
	}
	if shared == 0 {
		t.Fatal("registry declares no shared short/long phrase gesture")
	}
}

// TestPhraseMotionFamiliesCoverTheCertifiedLanes ensures the family map the
// planner receives is populated for every lane member, not only for a sample.
func TestPhraseMotionFamiliesCoverTheCertifiedLanes(t *testing.T) {
	families := PhraseMotionFamilies()
	for _, id := range AnimationCandidates("phrase.long") {
		if families[id] == "" {
			t.Errorf("long motion %q has no canonical phrase family", id)
		}
	}
	for words := 1; words <= 5; words++ {
		for _, id := range AnimationCandidates(fmt.Sprintf("phrase.short.words_%d", words)) {
			if families[id] == "" {
				t.Errorf("short motion %q (bucket %d) has no canonical phrase family", id, words)
			}
		}
	}
}
