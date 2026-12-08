// Package youtube — whisper_transcriber_test.go: unit test for
// the concrete WhisperTranscriberAdapter. Covers the fail-closed
// contract locked in by the Fase 5 wiring.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 5 (July 2026).
package youtube

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// writeStubScript writes a minimal Python script that
// emulates the real bridge (reads argv[1], writes JSON to
// stdout, exits 0). The script body is provided by the
// caller so each test can exercise a different branch.
func writeStubScript(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "stub_whisper.py")
	if err := os.WriteFile(path, []byte("#!/usr/bin/env python3\n"+body), 0o755); err != nil {
		t.Fatalf("write stub script: %v", err)
	}
	return path
}

func TestNewWhisperTranscriberAdapter_MissingPython(t *testing.T) {
	log := zap.NewNop()
	_, err := NewWhisperTranscriberAdapter(WhisperTranscriberConfig{
		PythonBin:  "definitely-not-a-real-python-binary-xyz",
		ScriptPath: "/dev/null",
	}, log)
	if err == nil {
		t.Fatalf("expected error for missing Python interpreter, got nil")
	}
	if !errors.Is(err, ErrWhisperBridgeUnavailable) {
		t.Fatalf("expected ErrWhisperBridgeUnavailable, got: %v", err)
	}
}

func TestNewWhisperTranscriberAdapter_MissingScript(t *testing.T) {
	log := zap.NewNop()
	_, err := NewWhisperTranscriberAdapter(WhisperTranscriberConfig{
		PythonBin:  "python3",
		ScriptPath: "/nonexistent/path/to/whisper_bridge.py",
	}, log)
	if err == nil {
		t.Fatalf("expected error for missing script, got nil")
	}
	if !errors.Is(err, ErrWhisperBridgeUnavailable) {
		t.Fatalf("expected ErrWhisperBridgeUnavailable, got: %v", err)
	}
}

func TestWhisperTranscriberAdapter_ValidJSON(t *testing.T) {
	// Fake bridge script that returns a real transcript.
	script := writeStubScript(t, `
import json, sys
print(json.dumps({"text": "hello world from bridge", "detected_language": "en", "confidence": 0.92}))
`)
	log := zap.NewNop()
	adapter, err := NewWhisperTranscriberAdapter(WhisperTranscriberConfig{
		PythonBin:  "python3",
		ScriptPath: script,
		// These tests pin the SUBPROCESS transport; the host may well have the
		// resident daemon running, and a test that silently answered from it
		// would stop proving anything about the bridge script.
		DaemonSocket: "off",
	}, log)
	if err != nil {
		t.Fatalf("NewWhisperTranscriberAdapter: %v", err)
	}

	tmpFile := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(tmpFile, []byte("fake"), 0o644); err != nil {
		t.Fatalf("write tmp file: %v", err)
	}

	res, err := adapter.TranscribeAudioWithDetection(context.Background(), tmpFile)
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	// The transcript is sentence-cased by the ASR cleanup (whisper_cues.go).
	if res.Text != "Hello world from bridge" {
		t.Fatalf("expected sentence-cased text 'Hello world from bridge', got: %q", res.Text)
	}
	if res.DetectedLanguage != "en" {
		t.Fatalf("expected detected_language 'en', got: %q", res.DetectedLanguage)
	}
	if res.Confidence == nil || *res.Confidence != 0.92 {
		t.Fatalf("expected confidence 0.92, got: %v", res.Confidence)
	}
}

func TestWhisperTranscriberAdapter_ScriptErrorJSON(t *testing.T) {
	// Stub script that returns an error JSON on stderr.
	script := writeStubScript(t, `
import json, sys
print(json.dumps({"error": "model not loaded"}), file=sys.stderr)
sys.exit(1)
`)
	log := zap.NewNop()
	adapter, err := NewWhisperTranscriberAdapter(WhisperTranscriberConfig{
		PythonBin:  "python3",
		ScriptPath: script,
		// These tests pin the SUBPROCESS transport; the host may well have the
		// resident daemon running, and a test that silently answered from it
		// would stop proving anything about the bridge script.
		DaemonSocket: "off",
	}, log)
	if err != nil {
		t.Fatalf("NewWhisperTranscriberAdapter: %v", err)
	}

	tmpFile := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(tmpFile, []byte("fake"), 0o644); err != nil {
		t.Fatalf("write tmp file: %v", err)
	}

	_, err = adapter.TranscribeAudioWithDetection(context.Background(), tmpFile)
	if err == nil {
		t.Fatalf("expected error from script failure, got nil")
	}
	// The subprocess failure should propagate (non-zero exit).
	if !strings.Contains(err.Error(), "subprocess") {
		t.Fatalf("expected subprocess error, got: %v", err)
	}
}

func TestWhisperTranscriberAdapter_EmptyText(t *testing.T) {
	// Stub script that returns empty text (non-error, but
	// no transcript). The AcquireService treats this as
	// "priority returned nothing" and falls through.
	script := writeStubScript(t, `
import json
print(json.dumps({"text": "", "detected_language": "und", "confidence": 0.0}))
`)
	log := zap.NewNop()
	adapter, err := NewWhisperTranscriberAdapter(WhisperTranscriberConfig{
		PythonBin:  "python3",
		ScriptPath: script,
		// These tests pin the SUBPROCESS transport; the host may well have the
		// resident daemon running, and a test that silently answered from it
		// would stop proving anything about the bridge script.
		DaemonSocket: "off",
	}, log)
	if err != nil {
		t.Fatalf("NewWhisperTranscriberAdapter: %v", err)
	}

	tmpFile := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(tmpFile, []byte("fake"), 0o644); err != nil {
		t.Fatalf("write tmp file: %v", err)
	}

	res, err := adapter.TranscribeAudioWithDetection(context.Background(), tmpFile)
	if err != nil {
		t.Fatalf("expected nil error for empty text (caller decides), got: %v", err)
	}
	if res.Text != "" {
		t.Fatalf("expected empty text, got: %q", res.Text)
	}
}

func TestWhisperTranscriberAdapter_ForcedLanguagePassesFlagAndUsesDecodeLanguage(t *testing.T) {
	// The stub asserts the adapter really passes --language; a silent drop
	// would leave the backfill on auto-detect and recreate the poisoned
	// es/hr/bn tracks this path exists to repair.
	script := writeStubScript(t, `
import json, sys
argv = sys.argv[1:]
assert "--language" in argv, argv
assert argv[argv.index("--language") + 1] == "it", argv
print(json.dumps({
    "text": "ciao a tutti",
    "language": "it",
    "detected_language": "es",
    "language_forced": True,
    "confidence": 0.42,
    "language_probability": 0.42,
    "duration_ms": 4000,
    "cues": [{"start_ms": 0, "end_ms": 1000, "text": "ciao a tutti"}],
}))
`)
	adapter, err := NewWhisperTranscriberAdapter(WhisperTranscriberConfig{
		PythonBin:  "python3",
		ScriptPath: script,
		// These tests pin the SUBPROCESS transport; the host may well have the
		// resident daemon running, and a test that silently answered from it
		// would stop proving anything about the bridge script.
		DaemonSocket: "off",
	}, zap.NewNop())
	if err != nil {
		t.Fatalf("NewWhisperTranscriberAdapter: %v", err)
	}

	tmpFile := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(tmpFile, []byte("fake"), 0o644); err != nil {
		t.Fatalf("write tmp file: %v", err)
	}

	res, err := adapter.TranscribeAudioWithLanguage(context.Background(), tmpFile, "it")
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if res.Text != "Ciao a tutti" {
		t.Fatalf("expected Italian sentence-cased text, got: %q", res.Text)
	}
	if res.DetectedLanguage != "it" {
		t.Fatalf("DetectedLanguage = %q, want the forced decode language 'it'", res.DetectedLanguage)
	}
	if res.Confidence != nil {
		t.Fatalf("Confidence = %v, want nil: a forced language is not a detection", *res.Confidence)
	}
}

func TestWhisperTranscriberAdapter_EmptyLocalPath(t *testing.T) {
	log := zap.NewNop()
	script := writeStubScript(t, `
import json
print(json.dumps({"text": "ok", "detected_language": "en", "confidence": 0.9}))
`)
	adapter, err := NewWhisperTranscriberAdapter(WhisperTranscriberConfig{
		PythonBin:  "python3",
		ScriptPath: script,
		// These tests pin the SUBPROCESS transport; the host may well have the
		// resident daemon running, and a test that silently answered from it
		// would stop proving anything about the bridge script.
		DaemonSocket: "off",
	}, log)
	if err != nil {
		t.Fatalf("NewWhisperTranscriberAdapter: %v", err)
	}

	_, err = adapter.TranscribeAudioWithDetection(context.Background(), "")
	if err == nil {
		t.Fatalf("expected error for empty localPath, got nil")
	}
	if !strings.Contains(err.Error(), "localPath is empty") {
		t.Fatalf("expected 'localPath is empty' error, got: %v", err)
	}
}

// startStubDaemon listens on a fake ASR daemon socket and answers one request
// with the given bridge-shaped payload, recording the request it received.
func startStubDaemon(t *testing.T, payload string) (socketPath string, requests chan map[string]string) {
	t.Helper()
	socketPath = filepath.Join(t.TempDir(), "whisper.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	requests = make(chan map[string]string, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		line, _ := bufio.NewReader(conn).ReadBytes('\n')
		var request map[string]string
		_ = json.Unmarshal(line, &request)
		requests <- request
		_, _ = conn.Write([]byte(payload + "\n"))
	}()
	return socketPath, requests
}

// The daemon is the fast path: it must be used when reachable, and it must
// receive the clip path plus any forced language verbatim.
func TestWhisperTranscriberAdapter_UsesResidentDaemon(t *testing.T) {
	socketPath, requests := startStubDaemon(t,
		`{"text":"trascrizione dal daemon","language":"it","detected_language":"it","cues":[{"start_ms":0,"end_ms":900,"text":"trascrizione dal daemon"}]}`)

	// A bridge script that would fail the test if the subprocess ran at all.
	script := writeStubScript(t, `
import sys
sys.exit(7)
`)
	adapter, err := NewWhisperTranscriberAdapter(WhisperTranscriberConfig{
		PythonBin:    "python3",
		ScriptPath:   script,
		DaemonSocket: socketPath,
	}, zap.NewNop())
	if err != nil {
		t.Fatalf("NewWhisperTranscriberAdapter: %v", err)
	}

	tmpFile := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(tmpFile, []byte("fake"), 0o644); err != nil {
		t.Fatalf("write tmp file: %v", err)
	}

	res, err := adapter.TranscribeAudioWithLanguage(context.Background(), tmpFile, "it")
	if err != nil {
		t.Fatalf("daemon transport must succeed, got: %v", err)
	}
	if res.Text != "Trascrizione dal daemon" {
		t.Fatalf("text = %q, want the daemon transcript (sentence-cased)", res.Text)
	}
	if len(res.Cues) != 1 {
		t.Fatalf("cues = %d, want 1 from the daemon payload", len(res.Cues))
	}
	select {
	case request := <-requests:
		if request["path"] != tmpFile {
			t.Fatalf("daemon path = %q, want %q", request["path"], tmpFile)
		}
		if request["language"] != "it" {
			t.Fatalf("daemon language = %q, want the forced 'it'", request["language"])
		}
		if request["op"] != "transcribe" {
			t.Fatalf("daemon op = %q, want transcribe", request["op"])
		}
	default:
		t.Fatalf("the daemon never received a request")
	}
}

// Fail-soft: a dead socket must cost nothing but a dial attempt, and the
// subprocess bridge must still produce the transcript.
func TestWhisperTranscriberAdapter_FallsBackWhenDaemonSocketMissing(t *testing.T) {
	script := writeStubScript(t, `
import json, sys
print(json.dumps({"text": "fallback transcript", "detected_language": "en", "confidence": 0.9}))
`)
	adapter, err := NewWhisperTranscriberAdapter(WhisperTranscriberConfig{
		PythonBin:    "python3",
		ScriptPath:   script,
		DaemonSocket: filepath.Join(t.TempDir(), "not-listening.sock"),
	}, zap.NewNop())
	if err != nil {
		t.Fatalf("NewWhisperTranscriberAdapter: %v", err)
	}

	tmpFile := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(tmpFile, []byte("fake"), 0o644); err != nil {
		t.Fatalf("write tmp file: %v", err)
	}

	res, err := adapter.TranscribeAudioWithDetection(context.Background(), tmpFile)
	if err != nil {
		t.Fatalf("missing daemon must fall back to the bridge, got: %v", err)
	}
	if res.Text != "Fallback transcript" {
		t.Fatalf("text = %q, want the subprocess transcript", res.Text)
	}
}

func TestResolveWhisperDaemonSocket(t *testing.T) {
	t.Run("off disables", func(t *testing.T) {
		if got := resolveWhisperDaemonSocket("off"); got != "" {
			t.Fatalf("resolveWhisperDaemonSocket(off) = %q, want empty", got)
		}
	})
	t.Run("explicit path wins", func(t *testing.T) {
		if got := resolveWhisperDaemonSocket("/tmp/x.sock"); got != "/tmp/x.sock" {
			t.Fatalf("resolveWhisperDaemonSocket = %q, want /tmp/x.sock", got)
		}
	})
	t.Run("default when unset", func(t *testing.T) {
		t.Setenv(EnvWhisperDaemonSocket, "")
		if got := resolveWhisperDaemonSocket(""); got != DefaultWhisperDaemonSocket {
			t.Fatalf("resolveWhisperDaemonSocket = %q, want %q", got, DefaultWhisperDaemonSocket)
		}
	})
}
