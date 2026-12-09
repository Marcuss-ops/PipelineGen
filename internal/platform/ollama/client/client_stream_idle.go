package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/ollama/types"
)

// ErrStreamStalled is a model that stopped producing tokens. It is NOT
// retryable: the same prompt on the same wedged runner stalls again, and the
// honest answer is to move to the fallback model or fail while the operator is
// still watching. It is distinct from a deadline (context.DeadlineExceeded),
// which says nothing about the model.
var ErrStreamStalled = errors.New("ollama chat stream stalled")

const (
	// defaultStreamIdleTimeout bounds the silence BETWEEN tokens once the
	// stream has started. On 2026-12-09 a small model sat 10m37s on script 1/6
	// without emitting anything and without failing; nothing measured silence.
	defaultStreamIdleTimeout = 30 * time.Second
	// defaultFirstTokenTimeout covers model load + prompt evaluation, which
	// legitimately take minutes on a cold runner (measured ollama.warm p95
	// 118.8s). A first token is a different signal from a token gap.
	defaultFirstTokenTimeout = 5 * time.Minute
)

func streamWatchdogTimeouts() (idle, first time.Duration) {
	idle = defaultStreamIdleTimeout
	if raw := strings.TrimSpace(os.Getenv("VELOX_OLLAMA_STREAM_IDLE_TIMEOUT")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed >= 0 {
			idle = parsed
		}
	}
	first = defaultFirstTokenTimeout
	if raw := strings.TrimSpace(os.Getenv("VELOX_OLLAMA_FIRST_TOKEN_TIMEOUT")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			first = parsed
		}
	}
	if first < idle {
		first = idle
	}
	return idle, first
}

// decodeChatStream consumes Ollama's NDJSON stream, resetting the watchdog on
// every frame and accumulating message.content. A single non-streaming JSON
// body (older servers, test doubles) decodes as one frame followed by EOF and
// therefore keeps working unchanged.
func decodeChatStream(body io.Reader, idle, first time.Duration, cancel context.CancelFunc) (types.ChatResponse, error) {
	var stalled atomic.Bool
	var windowNanos atomic.Int64
	windowNanos.Store(int64(first))
	timer := time.AfterFunc(first, func() {
		stalled.Store(true)
		cancel()
	})
	defer timer.Stop()

	decoder := json.NewDecoder(body)
	var out types.ChatResponse
	var content strings.Builder
	frames := 0
	for {
		var frame types.ChatResponse
		err := decoder.Decode(&frame)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if stalled.Load() {
				window := time.Duration(windowNanos.Load())
				return out, fmt.Errorf("%w: no frame for %s (first_token=%s idle=%s)", ErrStreamStalled, window, first, idle)
			}
			return out, err
		}
		frames++
		content.WriteString(frame.Message.Content)
		if frame.Done || frame.TotalDuration > 0 {
			out = frame
		}
		out.Done = out.Done || frame.Done
		windowNanos.Store(int64(idle))
		timer.Reset(idle)
	}
	if frames == 0 {
		return out, fmt.Errorf("%w: empty response body", ErrStreamStalled)
	}
	out.Message.Content = content.String()
	return out, nil
}
