package scriptgeneration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

func newWaitObserverTestCoordinator(observer func(operation string, completed, total int)) *sceneReadyCoordinator {
	return &sceneReadyCoordinator{
		runner:       &Runner{log: zap.NewNop()},
		results:      map[int]contract.Scene{},
		localized:    map[int]map[contract.Language]*scriptpkg.SceneAnnotations{},
		waitObserver: observer,
	}
}

func TestSceneReadyWaitReportsDistinctBarriers(t *testing.T) {
	var got []string
	c := newWaitObserverTestCoordinator(func(operation string, _, _ int) {
		got = append(got, operation)
	})

	if _, _, _, err := c.wait(context.Background(), nil); err != nil {
		t.Fatalf("wait: %v", err)
	}

	want := []string{
		"scene_ready_wait_tts",
		"scene_ready_wait_nlp",
		"scene_ready_wait_localized_renders",
	}
	if len(got) != len(want) {
		t.Fatalf("barriers = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("barrier %d = %q, want %q (all: %v)", i, got[i], want[i], got)
		}
	}
}

func TestSceneReadyWaitReportsRenderProgress(t *testing.T) {
	var completed, total int
	c := newWaitObserverTestCoordinator(func(operation string, c, t int) {
		if operation == "scene_ready_wait_localized_renders" {
			completed, total = c, t
		}
	})
	c.rendersDispatched = 3
	c.rendered = []contract.LocalizedRenderResult{{}}

	if _, _, _, err := c.wait(context.Background(), nil); err != nil {
		t.Fatalf("wait: %v", err)
	}
	if completed != 1 || total != 3 {
		t.Fatalf("render progress = %d/%d, want 1/3", completed, total)
	}
}

func TestSceneReadyWaitObserverIsNilSafe(t *testing.T) {
	c := newWaitObserverTestCoordinator(nil)
	if _, _, _, err := c.wait(context.Background(), nil); err != nil {
		t.Fatalf("wait without observer: %v", err)
	}
}

// TestSceneReadyWaitReportsProgressWhileRenderBarrierIsBlocked covers the
// long-render case: the render barrier must keep reporting completed/total
// while it waits, not only once when it is entered.
func TestSceneReadyWaitReportsProgressWhileRenderBarrierIsBlocked(t *testing.T) {
	previous := sceneReadyRenderWaitReportInterval
	sceneReadyRenderWaitReportInterval = 5 * time.Millisecond
	t.Cleanup(func() { sceneReadyRenderWaitReportInterval = previous })

	var mu sync.Mutex
	var progress []int
	c := newWaitObserverTestCoordinator(func(operation string, completed, _ int) {
		if operation != "scene_ready_wait_localized_renders" {
			return
		}
		mu.Lock()
		progress = append(progress, completed)
		mu.Unlock()
	})
	c.rendersDispatched = 2
	c.renderWg.Add(1)
	go func() {
		time.Sleep(25 * time.Millisecond)
		c.mu.Lock()
		c.rendered = append(c.rendered, contract.LocalizedRenderResult{})
		c.mu.Unlock()
		c.renderWg.Done()
	}()

	if _, _, _, err := c.wait(context.Background(), nil); err != nil {
		t.Fatalf("wait: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(progress) < 2 {
		t.Fatalf("progress reports = %v, want the barrier entry plus at least one tick", progress)
	}
	if progress[0] != 0 {
		t.Fatalf("first progress = %d, want 0", progress[0])
	}
	if last := progress[len(progress)-1]; last != 1 {
		t.Fatalf("last progress = %d, want 1 after the render completes", last)
	}
}
