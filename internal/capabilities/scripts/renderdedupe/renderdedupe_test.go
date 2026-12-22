package renderdedupe

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func key(clip, ass string, in, out int64) VariantKey {
	return VariantKey{
		SourceSHA256: clip, ASSSHA256: ass, Language: "it",
		SourceInMS: in, SourceOutMS: out,
		ProfileSHA256: "v3", RendererVersion: "overlay-v7", Scope: "objectstore",
	}
}

func req(id, scene string, k VariantKey, burn bool) Request {
	return Request{Key: k, PlacementID: id, SceneID: scene, Index: 0, BurnIn: burn}
}

func TestCompileDedupesSameVariantKeepsPlacements(t *testing.T) {
	k := key(strings.Repeat("a", 64), strings.Repeat("b", 64), 0, 10000)
	reqs := []Request{
		req("p1", "scene-01", k, true),
		req("p2", "scene-08", k, true),
		req("p3", "scene-17", k, true),
	}
	got := Compile(reqs)
	if got.Stats.Placements != 3 || got.Stats.RenderRequests != 3 || got.Stats.UniqueVariants != 1 || got.Stats.DedupSavings != 2 {
		t.Fatalf("unexpected stats: %+v", got.Stats)
	}
	if len(got.Groups) != 1 || len(got.Groups[0].Placements) != 3 {
		t.Fatalf("one group with three placements expected: %+v", got.Groups)
	}
	if got.Groups[0].Placements[0].PlacementID != "p1" || got.Groups[0].Placements[2].PlacementID != "p3" {
		t.Fatal("Compile must preserve editorial order")
	}
}

func TestCompileSeparatesVisualChanges(t *testing.T) {
	base := key(strings.Repeat("a", 64), strings.Repeat("b", 64), 0, 10000)
	mutations := []VariantKey{
		func() VariantKey { k := base; k.ASSSHA256 = strings.Repeat("c", 64); return k }(),
		func() VariantKey { k := base; k.RequiredAvcC = "avcc-2"; return k }(),
		func() VariantKey { k := base; k.RendererVersion = "overlay-v8"; return k }(),
		func() VariantKey { k := base; k.Language = "en"; return k }(),
	}
	reqs := []Request{req("base", "s0", base, true)}
	for i, k := range mutations {
		reqs = append(reqs, req("m"+strconv.Itoa(i), "s", k, true))
	}
	got := Compile(reqs)
	if got.Stats.UniqueVariants != 5 {
		t.Fatalf("every visual change must create a variant, got %+v", got.Stats)
	}
}

func TestCompileInclusionAndPartialOverlap(t *testing.T) {
	source := strings.Repeat("a", 64)
	ass := strings.Repeat("b", 64)
	wide := key(source, ass, 0, 20000)
	narrow := key(source, ass, 5000, 10000)
	partial := key(source, ass, 15000, 25000)
	got := Compile([]Request{
		req("wide", "s1", wide, false),
		req("narrow", "s2", narrow, false),
		req("partial", "s3", partial, false),
	})
	if got.Stats.UniqueVariants != 2 {
		t.Fatalf("a contained window shares, a partial overlap must not: %+v", got.Stats)
	}
	if got.Groups[0].InMS != 0 || got.Groups[0].OutMS != 20000 {
		t.Fatalf("the group must carry the widest certified window: %+v", got.Groups[0])
	}
}

func TestCompileNeverGuessesIncompleteKey(t *testing.T) {
	k := VariantKey{SourceSHA256: "a", Language: "it"} // no profile/renderer, burn-in without ASS
	got := Compile([]Request{req("p1", "s1", k, true), req("p2", "s2", k, true)})
	if got.Stats.IncompleteKeys != 2 || got.Stats.UniqueVariants != 2 {
		t.Fatalf("unsafe keys must never be merged: %+v", got.Stats)
	}
}

func TestInFlightSingleOwnerAndFanOut(t *testing.T) {
	r := NewRegistry()
	ctx := context.Background()
	keyID := "variant-1"
	owner, isOwner, err := r.Acquire(ctx, keyID)
	if err != nil || !isOwner {
		t.Fatalf("first caller must own: %v %v", isOwner, err)
	}
	var wg sync.WaitGroup
	var results [3]Artifact
	var errs [3]error
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			h, own, err := r.Acquire(ctx, keyID)
			if err != nil || own {
				errs[i] = errors.New("expected a waiter")
				return
			}
			defer h.Close()
			results[i], errs[i] = h.Wait(ctx)
		}(i)
	}
	time.Sleep(20 * time.Millisecond) // waiters register before publish
	owner.Publish(Artifact{SHA256: strings.Repeat("e", 64), Path: "/cache/clip.mp4", DurationMS: 10000}, nil)
	wg.Wait()
	owner.Close()
	for i := range results {
		if errs[i] != nil || results[i].SHA256 != strings.Repeat("e", 64) {
			t.Fatalf("waiter %d got %+v / %v", i, results[i], errs[i])
		}
	}
}

func TestInFlightFailureAndCancellationDoNotCancelOwner(t *testing.T) {
	r := NewRegistry()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	owner, isOwner, _ := r.Acquire(ctx, "v")
	if !isOwner {
		t.Fatal("first caller must own")
	}
	waitCtx, waitCancel := context.WithCancel(ctx)
	waiter, own, _ := r.Acquire(waitCtx, "v")
	if own {
		t.Fatal("second caller must wait")
	}
	waitCancel()
	if _, err := waiter.Wait(waitCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled waiter: %v", err)
	}
	waiter.Close()
	boom := errors.New("renderer down")
	owner.Publish(Artifact{}, boom)
	lateCtx := context.Background()
	late, own, _ := r.Acquire(lateCtx, "v")
	if own {
		t.Fatal("late caller must join the published result")
	}
	defer late.Close()
	if _, err := late.Wait(lateCtx); !errors.Is(err, ErrInflightOwnerFailed) {
		t.Fatalf("failure must propagate typed: %v", err)
	}
	owner.Close()
}

func TestInFlightOwnerIsSingleEvenUnderRace(t *testing.T) {
	r := NewRegistry()
	var owners int32
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h, own, err := r.Acquire(context.Background(), "race")
			if err != nil {
				return
			}
			if own {
				atomic.AddInt32(&owners, 1)
				time.Sleep(5 * time.Millisecond)
				h.Publish(Artifact{SHA256: "x"}, nil)
			}
			h.Close()
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&owners); got != 1 {
		t.Fatalf("expected exactly one owner, got %d", got)
	}
}

func TestRenderPlanCompiledEventSeparatesPlacementsFromGPUWork(t *testing.T) {
	stats := Stats{Placements: 185, RenderRequests: 112, UniqueVariants: 38, DedupSavings: 74}
	e := NewRenderPlanCompiledEvent("run-sauce-02", stats, 24, 2)
	if e.GPURequired != 12 {
		t.Fatalf("gpu_required = %d, want 38-24-2=12", e.GPURequired)
	}
	if e.Event != "RENDER_PLAN_COMPILED" || e.RunID != "run-sauce-02" {
		t.Fatalf("event identity missing: %+v", e)
	}
	want := "placements=185 render_requests=112 unique_variants=38 cache=24 in_flight=2 gpu_required=12"
	if got := e.OperatorDetail(); got != want {
		t.Fatalf("detail = %q, want %q", got, want)
	}
}
