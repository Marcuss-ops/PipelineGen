package cliprender

import (
	"encoding/json"
	"os"
	"testing"
)

func TestLightLeakRequestValidation(t *testing.T) {
	valid := &LightLeakSpec{MotionID: "lightleak_film_burn", DurationMS: 900}
	if err := ValidateLightLeakSpec(valid, 0); err != nil {
		t.Fatalf("valid spec rejected: %v", err)
	}
	cases := []struct {
		name string
		spec *LightLeakSpec
	}{
		{"unknown motion", &LightLeakSpec{MotionID: "lightleak_nope", DurationMS: 900}},
		{"above cap", &LightLeakSpec{MotionID: "lightleak_pulse", DurationMS: 1001}},
		{"below floor", &LightLeakSpec{MotionID: "lightleak_pulse", DurationMS: 150}},
	}
	for _, tc := range cases {
		if err := ValidateLightLeakSpec(tc.spec, 0); err == nil {
			t.Errorf("%s: expected rejection", tc.name)
		}
	}
	if err := ValidateLightLeakSpec(&LightLeakSpec{MotionID: "lightleak_pulse", DurationMS: 900}, 500); err == nil {
		t.Error("duration longer than the clip must be rejected")
	}
	var nilSpec *LightLeakSpec
	if err := ValidateLightLeakSpec(nilSpec, 0); err != nil {
		t.Errorf("nil spec must validate: %v", err)
	}
	spec := &LightLeakSpec{MotionID: "lightleak_pulse"}
	spec.Normalize()
	if spec.DurationMS != DefaultLightLeakDurationMS {
		t.Errorf("default duration = %d, want %d", spec.DurationMS, DefaultLightLeakDurationMS)
	}
}

// TestFingerprintIncludesLightLeak pins the cache identity: a leak request and
// the same request without a leak must never share a fingerprint, otherwise the
// cache serves a leak-free clip to a caller that asked for the transition.
func TestFingerprintIncludesLightLeak(t *testing.T) {
	base := func() *RenderRequest {
		req := &RenderRequest{SourceAssetID: "asset-source"}
		req.Normalize()
		return req
	}
	plain, err := base().RenderFingerprint()
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	withLeak := base()
	withLeak.LightLeak = &LightLeakSpec{MotionID: "lightleak_film_burn", DurationMS: 900}
	withLeak.Normalize()
	leakFP, err := withLeak.RenderFingerprint()
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if plain == leakFP {
		t.Fatal("light leak must change the render fingerprint")
	}
	other := base()
	other.LightLeak = &LightLeakSpec{MotionID: "lightleak_pulse", DurationMS: 900}
	other.Normalize()
	otherFP, err := other.RenderFingerprint()
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if leakFP == otherFP {
		t.Fatal("a different leak animation must be a different render")
	}
}

// TestCompile_AnchorsLightLeakToLastFrame pins the contract the payload
// documents: the caller sends only the duration, the plan resolves the window
// so the leak ENDS on the clip's last frame.
func TestCompile_AnchorsLightLeakToLastFrame(t *testing.T) {
	in := baseCompileInput()
	in.DurationMS = 10_000
	in.LightLeak = &LightLeakSpec{MotionID: "lightleak_horizontal_sweep", DurationMS: 900}
	plan, err := Compile(in)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if plan.LightLeak == nil {
		t.Fatal("light leak missing from the sealed plan")
	}
	if plan.LightLeak.StartMS != 9_100 || plan.LightLeak.EndMS != 10_000 {
		t.Fatalf("window = [%d,%d), want [9100,10000)", plan.LightLeak.StartMS, plan.LightLeak.EndMS)
	}
	if plan.LightLeak.MotionID != "lightleak_horizontal_sweep" {
		t.Fatalf("motion = %q", plan.LightLeak.MotionID)
	}

	// A leak of exactly the 1s cap is accepted, one millisecond more is not.
	in.LightLeak = &LightLeakSpec{MotionID: "lightleak_pulse", DurationMS: MaxLightLeakDurationMS}
	if _, err := Compile(in); err != nil {
		t.Fatalf("1s leak rejected: %v", err)
	}
	in.LightLeak = &LightLeakSpec{MotionID: "lightleak_pulse", DurationMS: MaxLightLeakDurationMS + 1}
	if _, err := Compile(in); err == nil {
		t.Fatal("leak above the 1s cap must be rejected")
	}

	// Tampering with the sealed end breaks the plan: the window is part of the
	// contract, not a suggestion the worker recomputes.
	in.LightLeak = &LightLeakSpec{MotionID: "lightleak_pulse", DurationMS: 900}
	plan, err = Compile(in)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	plan.LightLeak.EndMS -= 200
	if err := plan.Validate(); err == nil {
		t.Fatal("a leak that does not end on the last frame must fail validation")
	}
}

// TestClipLightLeakMotionsMatchRegistry keeps the accepted motion set in sync
// with the authored light_leak_v1 family: 12 animations, no more, no less.
func TestClipLightLeakMotionsMatchRegistry(t *testing.T) {
	raw, err := os.ReadFile("../animreg/animation_registry.v1.json")
	if err != nil {
		t.Fatalf("read animation registry: %v", err)
	}
	var doc struct {
		Entries []struct {
			ID                    string `json:"id"`
			ChronontemplateFamily string `json:"chronontemplate_family"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode animation registry: %v", err)
	}
	registry := map[string]struct{}{}
	for _, entry := range doc.Entries {
		if entry.ChronontemplateFamily == "light_leak_v1" {
			registry[entry.ID] = struct{}{}
		}
	}
	if len(registry) == 0 {
		// The registry keeps its entries under a different top-level key; fall
		// back to a generic walk so the test never silently passes empty.
		var generic any
		if err := json.Unmarshal(raw, &generic); err != nil {
			t.Fatalf("decode generic registry: %v", err)
		}
		collectLightLeakMotions(generic, registry)
	}
	for id := range registry {
		if _, ok := clipLightLeakMotions[id]; !ok {
			t.Errorf("registry motion %q is not accepted by clip.render", id)
		}
	}
	for id := range clipLightLeakMotions {
		if _, ok := registry[id]; !ok {
			t.Errorf("accepted motion %q is not in the light_leak_v1 registry", id)
		}
	}
	if len(clipLightLeakMotions) < 10 {
		t.Errorf("need at least 10 leak animations, got %d", len(clipLightLeakMotions))
	}
}

func collectLightLeakMotions(node any, out map[string]struct{}) {
	switch value := node.(type) {
	case map[string]any:
		if value["chronontemplate_family"] == "light_leak_v1" {
			if id, ok := value["id"].(string); ok {
				out[id] = struct{}{}
			}
		}
		for _, child := range value {
			collectLightLeakMotions(child, out)
		}
	case []any:
		for _, child := range value {
			collectLightLeakMotions(child, out)
		}
	}
}
