package script

import (
	"math"
	"testing"
)

func TestCosineSimilarity(t *testing.T) {
	if score, ok := CosineSimilarity([]float32{1, 0}, []float32{1, 0}); !ok || math.Abs(score-1) > 1e-9 {
		t.Fatalf("identical vectors = %v ok=%v, want 1", score, ok)
	}
	if score, ok := CosineSimilarity([]float32{1, 0}, []float32{0, 1}); !ok || math.Abs(score) > 1e-9 {
		t.Fatalf("orthogonal vectors = %v ok=%v, want 0", score, ok)
	}
	if _, ok := CosineSimilarity([]float32{1, 0}, []float32{1}); ok {
		t.Fatal("dimension mismatch reported as comparable")
	}
	if _, ok := CosineSimilarity(nil, nil); ok {
		t.Fatal("empty vectors reported as comparable")
	}
}

func TestParseVectorLiteral(t *testing.T) {
	vector, err := ParseVectorLiteral(" [0.5,-1,2] ")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(vector) != 3 || vector[0] != 0.5 || vector[1] != -1 || vector[2] != 2 {
		t.Fatalf("vector = %v", vector)
	}
	if _, err := ParseVectorLiteral("[nope]"); err == nil {
		t.Fatal("malformed component accepted")
	}
}

func TestMatchedNegativeTopics(t *testing.T) {
	matched := matchedNegativeTopics(`{"negative_topics":["war","famine",""]}`, "A wedding in WAR-time")
	if len(matched) != 1 || matched[0] != "war" {
		t.Fatalf("matched = %v, want [war]", matched)
	}
	legacy := matchedNegativeTopics(`{"negative_constraints":["gun"]}`, "guns at the wedding")
	if len(legacy) != 1 || legacy[0] != "gun" {
		t.Fatalf("legacy matched = %v, want [gun]", legacy)
	}
	if got := matchedNegativeTopics(`not-json`, "war"); len(got) != 0 {
		t.Fatalf("malformed metadata matched %v", got)
	}
}
