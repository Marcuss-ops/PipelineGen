package toolchain

import (
	"context"
	"strings"
	"testing"
)

func fakeRunner(versions map[string]string, fieldOrder string) Runner {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "-version" {
			version, ok := versions[name]
			if !ok {
				return nil, errFake("unknown binary")
			}
			return []byte(name + " version " + version + " Copyright (c)"), nil
		}
		if len(args) > 0 && args[len(args)-1] != "" {
			return []byte(fieldOrder + "\n"), nil
		}
		return nil, errFake("unexpected invocation")
	}
}

type errFake string

func (e errFake) Error() string { return string(e) }

func TestVerifyAcceptsModernToolchain(t *testing.T) {
	info, err := verifyWith(context.Background(), "/usr/local/bin/ffmpeg", "", fakeRunner(map[string]string{
		"/usr/local/bin/ffmpeg":  "7.0.2",
		"/usr/local/bin/ffprobe": "7.0.2",
	}, "progressive"), []byte("fixture"))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !info.Checked || info.FieldOrder != "progressive" {
		t.Fatalf("unexpected info: %+v", info)
	}
	if info.FFprobePath != "/usr/local/bin/ffprobe" {
		t.Fatalf("ffprobe should be derived from ffmpeg sibling, got %q", info.FFprobePath)
	}
	if got := Current(); got.FFprobeVersion != "7.0.2" {
		t.Fatalf("Current() not updated: %+v", got)
	}
}

func TestVerifyRejectsLegacyFieldOrder(t *testing.T) {
	_, err := verifyWith(context.Background(), "/usr/bin/ffmpeg", "/usr/bin/ffprobe", fakeRunner(map[string]string{
		"/usr/bin/ffmpeg":  "4.4.2",
		"/usr/bin/ffprobe": "4.4.2",
	}, "unknown"), []byte("fixture"))
	if err == nil || !strings.Contains(err.Error(), "too old") {
		t.Fatalf("expected too-old error, got %v", err)
	}
}

func TestVerifyRejectsModernVersionWithUnknownFieldOrder(t *testing.T) {
	_, err := verifyWith(context.Background(), "ffmpeg", "ffprobe", fakeRunner(map[string]string{
		"ffmpeg":  "5.0.1",
		"ffprobe": "5.0.1",
	}, "unknown"), []byte("fixture"))
	if err == nil || !strings.Contains(err.Error(), "field_order=\"unknown\"") {
		t.Fatalf("expected field_order error, got %v", err)
	}
}

func TestVerifyRejectsMissingBinary(t *testing.T) {
	_, err := verifyWith(context.Background(), "ffmpeg", "ffprobe", fakeRunner(map[string]string{
		"ffmpeg": "7.0.2",
	}, "progressive"), []byte("fixture"))
	if err == nil || !strings.Contains(err.Error(), "ffprobe") {
		t.Fatalf("expected ffprobe probe error, got %v", err)
	}
}

func TestParseVersion(t *testing.T) {
	cases := map[string]string{
		"ffmpeg version 7.0.2-static":       "7.0.2",
		"ffprobe version 4.4.2-0ubuntu":     "4.4.2",
		"ffmpeg version n6.1 Copyright (c)": "6.1",
		"no version here":                   "",
	}
	for input, want := range cases {
		if got := parseVersion(input); got != want {
			t.Errorf("parseVersion(%q) = %q, want %q", input, got, want)
		}
	}
}
