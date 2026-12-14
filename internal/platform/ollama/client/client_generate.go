package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	logger "github.com/Marcuss-ops/PipelineGen/internal/platform/logging"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/ollama/types"
	concurrent "github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	retry "github.com/Marcuss-ops/PipelineGen/pkg/retry"

	"go.uber.org/zap"
)

// Generate genera testo con Ollama (Legacy API)
func (c *Client) Generate(ctx context.Context, prompt string) (string, error) {
	return c.GenerateWithOptions(ctx, c.model, prompt, nil)
}

// GenerateMetrics carries the timing/token facts returned by Ollama's legacy
// /api/generate endpoint. Durations are nanoseconds, matching Ollama's wire
// contract, so callers can derive cold-start and token-throughput metrics.
type GenerateMetrics struct {
	Model                string
	LoadDurationNS       int64
	PromptEvalCount      int64
	PromptEvalDurationNS int64
	EvalCount            int64
	EvalDurationNS       int64
	TotalDurationNS      int64
}

func (m *GenerateMetrics) ModelLoadMS() int64 {
	if m == nil {
		return 0
	}
	return m.LoadDurationNS / 1e6
}

func (m *GenerateMetrics) TokensPerSecond() float64 {
	if m == nil || m.EvalDurationNS <= 0 {
		return 0
	}
	return float64(m.EvalCount) / (float64(m.EvalDurationNS) / 1e9)
}

// GenerateResult is the metrics-aware result of a legacy generation call.
type GenerateResult struct {
	Content string
	Metrics *GenerateMetrics
}

// GenerateWithOptions genera testo con opzioni esplicite (Legacy API).
// It remains a string-returning compatibility wrapper; use GenerateDetailed
// when the caller needs Ollama timing/token facts.
func (c *Client) GenerateWithOptions(ctx context.Context, model, prompt string, options map[string]any) (string, error) {
	result, err := c.GenerateDetailed(ctx, model, prompt, options)
	if err != nil {
		return "", err
	}
	return result.Content, nil
}

// GenerateDetailed is the metrics-aware legacy /api/generate call.
func (c *Client) GenerateDetailed(ctx context.Context, model, prompt string, options map[string]any) (GenerateResult, error) {
	if model == "" {
		model = c.model
	}

	format, think, keepAlive, options := extractGenerateControls(options)
	req := types.GenerateRequest{
		Model:     model,
		Prompt:    prompt,
		Stream:    false,
		KeepAlive: keepAlive,
		Think:     think,
		Format:    format,
		Options:   options,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Legacy /api/generate callers (entity extraction, important phrases,
	// batch extraction) share the same endpoint budget as the chat pools.
	if err := c.acquireOllamaSlot(ctx); err != nil {
		return GenerateResult{}, err
	}
	defer c.releaseOllamaSlot()

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return GenerateResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return GenerateResult{}, fmt.Errorf("ollama request failed: %w", err)
		}
		return GenerateResult{}, fmt.Errorf("ollama request failed: %w", &retry.TransientInfrastructureError{Err: err})
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusGatewayTimeout {
			return GenerateResult{}, fmt.Errorf("ollama returned status %d: %w", resp.StatusCode, &retry.TransientInfrastructureError{Err: fmt.Errorf("ollama returned status %d", resp.StatusCode)})
		}
		return GenerateResult{}, fmt.Errorf("ollama returned status %d", resp.StatusCode)
	}

	var result types.GenerateResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return GenerateResult{}, fmt.Errorf("failed to decode response: %w", err)
	}

	logger.Info("Ollama generate response received",
		zap.Int("chars", len(result.Response)),
		zap.Int64("eval_count", result.EvalCount),
		zap.Bool("done", result.Done),
	)

	// An empty response is not a result: the caller has no text to validate.
	// Typed retryable so the generation layer retries instead of failing the
	// run (ticket 04: "no segments generated" closed job 9ef08763 at 1/3).
	if strings.TrimSpace(result.Response) == "" {
		logger.Warn("ollama returned an empty response",
			zap.Int("prompt_chars", len(prompt)),
			zap.Int("response_chars", 0),
			zap.Bool("done", result.Done),
			zap.Int64("eval_count", result.EvalCount),
			zap.Int64("prompt_eval_count", result.PromptEvalCount),
			zap.Int64("total_duration_ns", result.TotalDuration),
		)
		return GenerateResult{}, errEmptyGenerateResponse{evalCount: result.EvalCount}
	}

	return GenerateResult{
		Content: result.Response,
		Metrics: &GenerateMetrics{
			Model:                model,
			LoadDurationNS:       result.LoadDuration,
			PromptEvalCount:      result.PromptEvalCount,
			PromptEvalDurationNS: result.PromptEvalDuration,
			EvalCount:            result.EvalCount,
			EvalDurationNS:       result.EvalDuration,
			TotalDurationNS:      result.TotalDuration,
		},
	}, nil
}

// extractGenerateFormat keeps the public options map backward-compatible
// while placing Ollama's structured-output format at the request level. The
// Ollama API ignores format when it is nested inside options.
func extractGenerateControls(options map[string]any) (any, *bool, string, map[string]any) {
	if len(options) == 0 {
		return nil, thinkingDisabled(), residentKeepAlive(), residentRunnerOptions(nil)
	}
	copyOptions := make(map[string]any, len(options))
	var format any
	var think *bool
	keepAlive := residentKeepAlive()
	for key, value := range options {
		if key == "format" {
			format = value
			continue
		}
		if key == "think" {
			if enabled, ok := value.(bool); ok {
				think = &enabled
			}
			continue
		}
		if key == "keep_alive" {
			if value, ok := value.(string); ok && strings.TrimSpace(value) != "" {
				keepAlive = effectiveOllamaKeepAlive(value)
			}
			continue
		}
		copyOptions[key] = value
	}
	// Gemma on /api/generate has the same reasoning-channel trap as chat: when
	// `think` is omitted Ollama may spend the whole num_predict budget in the
	// hidden channel and return an empty `response`. The chat path already pins
	// think=false; the legacy generation path must do it too, otherwise a
	// segment intermittently fails with "no segments generated" (observed on
	// 2026-12-04: 43 generated tokens, response chars=0). An explicit true is
	// still honoured for callers that deliberately want reasoning.
	if think == nil {
		think = thinkingDisabled()
	}
	// Every legacy /api/generate request (entity extraction, important phrases,
	// batch extraction, suggestions) inherits the resident runner bucket here,
	// so no helper can silently invalidate the warm model.
	return format, think, keepAlive, residentRunnerOptions(copyOptions)
}

// thinkingDisabled returns the production default for the reasoning channel.
// A pointer is required because Ollama treats an absent `think` as "model
// default" (reasoning on for Gemma), while false is an explicit contract.
func thinkingDisabled() *bool {
	disabled := false
	return &disabled
}

// SimpleGenerate is a convenience wrapper for the common pattern of calling
// /api/generate with a per-call timeout and model override. It wraps
// GenerateWithOptions and applies context.WithTimeout when timeout > 0.
// Pass opts=nil when no extra options are needed.
func (c *Client) SimpleGenerate(ctx context.Context, model, prompt string, timeout time.Duration, opts map[string]any) (string, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	return c.GenerateWithOptions(ctx, model, prompt, opts)
}

// GenerateStream genera testo con Ollama in modalità streaming
func (c *Client) GenerateStream(ctx context.Context, prompt string) (<-chan string, <-chan error) {
	return c.GenerateStreamWithOptions(ctx, c.model, prompt, nil)
}

// GenerateStreamWithOptions genera testo con opzioni esplicite in modalità streaming.
func (c *Client) GenerateStreamWithOptions(ctx context.Context, model, prompt string, options map[string]any) (<-chan string, <-chan error) {
	textChan := make(chan string, types.StreamBufferSize)
	errChan := make(chan error, 1)

	if model == "" {
		model = c.model
	}

	format, think, keepAlive, requestOptions := extractGenerateControls(options)
	req := types.GenerateRequest{
		Model:     model,
		Prompt:    prompt,
		Stream:    true,
		KeepAlive: keepAlive,
		Think:     think,
		Format:    format,
		Options:   requestOptions,
	}

	body, err := json.Marshal(req)
	if err != nil {
		errChan <- fmt.Errorf("failed to marshal request: %w", err)
		close(textChan)
		close(errChan)
		return textChan, errChan
	}

	concurrent.SafeGo("ollama-generate-stream", func() {
		defer close(textChan)
		defer close(errChan)

		// A stream holds its runner slot until the last token, so the budget
		// must be held for the whole stream, not just the handshake.
		if err := c.acquireOllamaSlot(ctx); err != nil {
			errChan <- err
			return
		}
		defer c.releaseOllamaSlot()

		httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/generate", bytes.NewReader(body))
		if err != nil {
			errChan <- err
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := c.httpClient.Do(httpReq)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				errChan <- fmt.Errorf("ollama request failed: %w", err)
			} else {
				errChan <- fmt.Errorf("ollama request failed: %w", &retry.TransientInfrastructureError{Err: err})
			}
			return
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			if resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusGatewayTimeout {
				errChan <- fmt.Errorf("ollama returned status %d: %w", resp.StatusCode, &retry.TransientInfrastructureError{Err: fmt.Errorf("ollama returned status %d", resp.StatusCode)})
			} else {
				errChan <- fmt.Errorf("ollama returned status %d", resp.StatusCode)
			}
			return
		}

		decoder := json.NewDecoder(resp.Body)
		for {
			var result types.GenerateResponse
			if err := decoder.Decode(&result); err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				errChan <- fmt.Errorf("failed to decode streaming response: %w", err)
				return
			}

			if result.Response != "" {
				textChan <- result.Response
			}

			if result.Done {
				break
			}
		}
	})

	return textChan, errChan
}

// errEmptyGenerateResponse reports a successful HTTP exchange with no text.
// It implements retry.RetryableError so retry.IsTransient recognizes it
// without importing the retry package here: a model that spent its budget in
// the hidden reasoning channel can answer on the next call.
type errEmptyGenerateResponse struct {
	evalCount int64
}

func (e errEmptyGenerateResponse) Error() string {
	return fmt.Sprintf("ollama returned an empty response (eval_count=%d)", e.evalCount)
}

// IsRetryable marks the failure as worth another attempt.
func (e errEmptyGenerateResponse) IsRetryable() bool { return true }
