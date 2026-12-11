package assemblyready

import (
	"math"
	"strings"
	"testing"
)

func metadataWith(overrides map[string]string) func(string) string {
	metadata := canonicalFacts().Metadata()
	for key, value := range overrides {
		metadata[key] = value
	}
	return func(key string) string { return metadata[key] }
}

// A row that claims the probe measured the start PTS but carries no value must
// not be promoted to a certified zero.
func TestFromMetadataPTSKnownTrueWithEmptyValueIsNotCertified(t *testing.T) {
	facts, ok := FromMetadata(metadataWith(map[string]string{
		MetaVideoFirstPacketPTSKnown: "true",
		MetaVideoFirstPacketPTS:      "",
	}))
	if !ok {
		t.Fatal("a probed row must deserialize")
	}
	if facts.FirstPacketPTSKnown {
		t.Fatal("empty PTS with known=true must stay unmeasured")
	}
	if facts.AssemblyReady() {
		t.Fatal("an unmeasured PTS must fail assembly readiness")
	}
}

func TestFromMetadataPTSKnownTrueWithMalformedValueIsNotCertified(t *testing.T) {
	for _, raw := range []string{"N/A", "abc", "NaN", "Inf", "-Inf", "+Inf", "  "} {
		t.Run(raw, func(t *testing.T) {
			facts, _ := FromMetadata(metadataWith(map[string]string{
				MetaVideoFirstPacketPTSKnown: "true",
				MetaVideoFirstPacketPTS:      raw,
			}))
			if facts.FirstPacketPTSKnown {
				t.Fatalf("PTS %q was accepted as measured", raw)
			}
			if facts.AssemblyReady() {
				t.Fatalf("PTS %q must fail assembly readiness", raw)
			}
		})
	}
}

func TestFromMetadataPTSKnownTrueWithZeroIsCertified(t *testing.T) {
	for _, raw := range []string{"0.000000", "-0.000000", "0"} {
		t.Run(raw, func(t *testing.T) {
			facts, _ := FromMetadata(metadataWith(map[string]string{
				MetaVideoFirstPacketPTSKnown: "true",
				MetaVideoFirstPacketPTS:      raw,
			}))
			if !facts.FirstPacketPTSKnown || facts.FirstPacketPTSTime != 0 {
				t.Fatalf("PTS %q = (%v, %v), want measured zero", raw, facts.FirstPacketPTSKnown, facts.FirstPacketPTSTime)
			}
			if !facts.AssemblyReady() {
				t.Fatalf("measured PTS zero must be assembly ready: %v", facts.Deficiencies())
			}
		})
	}
}

func TestFromMetadataPTSKnownTrueWithNonZeroReportsDeficiency(t *testing.T) {
	facts, _ := FromMetadata(metadataWith(map[string]string{
		MetaVideoFirstPacketPTSKnown: "true",
		MetaVideoFirstPacketPTS:      "0.021000",
	}))
	if !facts.FirstPacketPTSKnown || facts.FirstPacketPTSTime != 0.021 {
		t.Fatalf("facts = (%v, %v), want measured 0.021", facts.FirstPacketPTSKnown, facts.FirstPacketPTSTime)
	}
	if facts.AssemblyReady() {
		t.Fatal("a non-zero start PTS must fail assembly readiness")
	}
	if got := strings.Join(facts.Deficiencies(), " | "); !strings.Contains(got, "0.021000") {
		t.Fatalf("deficiencies = %q, want the measured PTS", got)
	}
}

func TestFromMetadataBFramesMissingOrMalformedIsNotCertified(t *testing.T) {
	for _, raw := range []string{"", "N/A", "-1", "abc"} {
		t.Run(raw, func(t *testing.T) {
			facts, _ := FromMetadata(metadataWith(map[string]string{MetaVideoBFrames: raw}))
			if facts.HasBFrames != -1 {
				t.Fatalf("b_frames %q = %d, want the -1 unmeasured sentinel", raw, facts.HasBFrames)
			}
			if facts.AssemblyReady() {
				t.Fatalf("b_frames %q must fail assembly readiness", raw)
			}
			if got := strings.Join(facts.Deficiencies(), " | "); !strings.Contains(got, "b_frames non misurato") {
				t.Fatalf("deficiencies = %q, want the unmeasured B-frame message", got)
			}
		})
	}
}

func TestFromMetadataMeasuresZeroBFrames(t *testing.T) {
	facts, _ := FromMetadata(metadataWith(map[string]string{MetaVideoBFrames: "0"}))
	if facts.HasBFrames != 0 || !facts.AssemblyReady() {
		t.Fatalf("measured zero B-frames = %d, ready=%v (%v)", facts.HasBFrames, facts.AssemblyReady(), facts.Deficiencies())
	}
}

func TestDeficienciesRejectsNonFinitePTSInMemory(t *testing.T) {
	for name, value := range map[string]float64{"NaN": math.NaN(), "+Inf": math.Inf(1), "-Inf": math.Inf(-1)} {
		t.Run(name, func(t *testing.T) {
			facts := canonicalFacts()
			facts.FirstPacketPTSTime = value
			if facts.AssemblyReady() {
				t.Fatalf("in-memory PTS %v must fail assembly readiness", value)
			}
			if got := strings.Join(facts.Deficiencies(), " | "); !strings.Contains(got, "timestamp iniziale video non valido") {
				t.Fatalf("deficiencies = %q, want the invalid-timestamp message", got)
			}
		})
	}
}

func TestMetadataDoesNotSerializeNonFinitePTSAsKnown(t *testing.T) {
	for name, value := range map[string]float64{"NaN": math.NaN(), "+Inf": math.Inf(1), "-Inf": math.Inf(-1)} {
		t.Run(name, func(t *testing.T) {
			facts := canonicalFacts()
			facts.FirstPacketPTSTime = value
			metadata := facts.Metadata()
			if metadata[MetaVideoFirstPacketPTSKnown] != "false" {
				t.Fatalf("known = %q, want false", metadata[MetaVideoFirstPacketPTSKnown])
			}
			if _, present := metadata[MetaVideoFirstPacketPTS]; present {
				t.Fatal("a non-finite PTS must not be serialized")
			}
		})
	}
}
