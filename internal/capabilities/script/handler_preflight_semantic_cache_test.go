package script

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type countingSemanticProbe struct {
	mu       sync.Mutex
	calls    map[string]int
	failLang string
}

func (p *countingSemanticProbe) Probe(_ context.Context, language string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.calls == nil {
		p.calls = map[string]int{}
	}
	p.calls[language]++
	if language == p.failLang {
		return errors.New("boom")
	}
	return nil
}

func (p *countingSemanticProbe) Languages() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, 0, len(p.calls))
	for lang := range p.calls {
		out = append(out, lang)
	}
	sort.Strings(out)
	return out
}

func (p *countingSemanticProbe) Calls(language string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls[language]
}

func TestSemanticProbeCacheDeduplicatesConsecutiveCalls(t *testing.T) {
	probe := &countingSemanticProbe{failLang: "it"}
	h := &HandlerGenerate{}
	h.SetSemanticProbe(probe)
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{Language: "it"}}}
	var r1, r2 preflightReport
	h.collectPreflightSemanticEngine(context.Background(), env, &r1)
	h.collectPreflightSemanticEngine(context.Background(), env, &r2)
	if probe.Calls("it") != 1 {
		t.Fatalf("probe calls = %d, want 1", probe.Calls("it"))
	}
}

func TestSemanticProbeCacheExpiresTTL(t *testing.T) {
	probe := &countingSemanticProbe{}
	h := &HandlerGenerate{}
	h.SetSemanticProbe(probe)
	h.semanticProbeCache = newProbeCache(10 * time.Millisecond)
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{Language: "de"}}}
	var r1, r2 preflightReport
	h.collectPreflightSemanticEngine(context.Background(), env, &r1)
	time.Sleep(20 * time.Millisecond)
	h.collectPreflightSemanticEngine(context.Background(), env, &r2)
	if probe.Calls("de") != 2 {
		t.Fatalf("probe calls = %d, want 2 after TTL expiry", probe.Calls("de"))
	}
}

func TestSemanticProbeCoversAllLanguagesSortedAndDeduplicated(t *testing.T) {
	probe := &countingSemanticProbe{}
	h := &HandlerGenerate{}
	h.SetSemanticProbe(probe)
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{
		{Language: "it"}, {Language: "en"}, {Language: "it"}, {Language: ""},
	}}
	var report preflightReport
	h.collectPreflightSemanticEngine(context.Background(), env, &report)
	if got := probe.Languages(); len(got) != 2 || got[0] != "en" || got[1] != "it" {
		t.Fatalf("probed languages = %v, want [en it]", got)
	}
	if report.SemanticEngine != "ok" || report.SemanticEngines["en"] != "ok" || report.SemanticEngines["it"] != "ok" {
		t.Fatalf("engine verdict = %q engines=%v", report.SemanticEngine, report.SemanticEngines)
	}
}

func TestSemanticProbeFailsClosedWhenOneLanguageFails(t *testing.T) {
	probe := &countingSemanticProbe{failLang: "it"}
	h := &HandlerGenerate{}
	h.SetSemanticProbe(probe)
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{Language: "it"}, {Language: "en"}}}
	var report preflightReport
	h.collectPreflightSemanticEngine(context.Background(), env, &report)
	if len(report.Errors) != 1 || report.SemanticEngines["en"] != "ok" || report.SemanticEngines["it"] == "ok" {
		t.Fatalf("errors=%v engines=%v", report.Errors, report.SemanticEngines)
	}
}
