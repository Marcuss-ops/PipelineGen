package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigLoaderRejectsRetiredPrimaryDBOverrides(t *testing.T) {
	t.Run("yaml", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := []byte("storage:\n  data_dir: /srv/pipelinegen/data\n  primary_db_path: /tmp/alternate.sqlite\n")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := GetFromPath(path); err == nil {
			t.Fatal("GetFromPath accepted retired storage.primary_db_path")
		}
	})

	t.Run("environment", func(t *testing.T) {
		t.Setenv("VELOX_PRIMARY_DB_PATH", "/tmp/alternate.sqlite")
		if _, err := GetFromPath(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
			t.Fatal("GetFromPath accepted retired VELOX_PRIMARY_DB_PATH")
		}
	})
}

// TestConfigLoaderRejectsRetiredScriptGenerationConcurrency pins the
// fail-closed retirement of the inert system-wide script-generation knob. It
// had no consumer; the real bounds are the worker profile MaxParallel and
// scripts.script_generation_concurrency. Accepting the key silently is the
// bug: an operator tuning it would see no effect.
func TestConfigLoaderRejectsRetiredScriptGenerationConcurrency(t *testing.T) {
	t.Run("yaml", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := []byte("concurrency:\n  max_concurrent_script_generations: 8\n")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := GetFromPath(path); err == nil {
			t.Fatal("GetFromPath accepted retired concurrency.max_concurrent_script_generations")
		}
	})

	t.Run("environment", func(t *testing.T) {
		t.Setenv("VELOX_CONCURRENT_SCRIPT_GENERATIONS", "8")
		if _, err := GetFromPath(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
			t.Fatal("GetFromPath accepted retired VELOX_CONCURRENT_SCRIPT_GENERATIONS")
		}
	})

	t.Run("default config still loads", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("concurrency:\n  max_concurrent_video_extracts: 3\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := GetFromPath(path); err != nil {
			t.Fatalf("GetFromPath rejected a config without the retired key: %v", err)
		}
	})
}

// TestConfigLoaderRejectsRetiredNewJobsPaused pins the fail-closed retirement of
// jobs.new_jobs_paused. The enqueue path never consulted it, so accepting the
// key was a silent fail-open: an operator believed ingestion was paused while
// new jobs kept arriving. Recovery is explicit (stop the worker), not a knob.
func TestConfigLoaderRejectsRetiredNewJobsPaused(t *testing.T) {
	t.Run("yaml", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := []byte("jobs:\n  new_jobs_paused: true\n")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := GetFromPath(path); err == nil {
			t.Fatal("GetFromPath accepted retired jobs.new_jobs_paused")
		}
	})

	t.Run("environment", func(t *testing.T) {
		t.Setenv("VELOX_NEW_JOBS_PAUSED", "true")
		if _, err := GetFromPath(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
			t.Fatal("GetFromPath accepted retired VELOX_NEW_JOBS_PAUSED")
		}
	})

	t.Run("default config still loads", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("jobs:\n  lease_ttl_seconds: 120\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := GetFromPath(path); err != nil {
			t.Fatalf("GetFromPath rejected a config without the retired key: %v", err)
		}
	})
}

// TestConfigLoaderResolvesStockConcurrencyBounds pins the operator surface for
// the stock pipeline's two independent fan-out bounds. They exist as config
// keys (instead of Go constants) because the right width depends on the host:
// downloads are latency-bound by yt-dlp's fixed per-invocation cost, cuts are
// CPU-bound. The defaults must match the orchestrator's own defensive defaults
// (DefaultMaxConcurrentDownloads / DefaultMaxConcurrentJobs), otherwise an
// unset key and an absent key would behave differently.
func TestConfigLoaderResolvesStockConcurrencyBounds(t *testing.T) {
	// Neutralize inherited env: an empty value makes applyEnvVars skip the key
	// (it only applies non-empty values), so the default tag is what is tested.
	t.Setenv("VELOX_CONCURRENT_STOCK_DOWNLOADS", "")
	t.Setenv("VELOX_CONCURRENT_STOCK_CUTS", "")
	t.Setenv("VELOX_CONCURRENT_STOCK_UPLOADS", "")

	t.Run("defaults when unset", func(t *testing.T) {
		cfg, err := GetFromPath(filepath.Join(t.TempDir(), "missing.yaml"))
		if err != nil {
			t.Fatalf("GetFromPath: %v", err)
		}
		if cfg.Concurrency.MaxConcurrentStockDownloads != 6 {
			t.Fatalf("max_concurrent_stock_downloads default = %d, want 6", cfg.Concurrency.MaxConcurrentStockDownloads)
		}
		if cfg.Concurrency.MaxConcurrentStockCuts != 3 {
			t.Fatalf("max_concurrent_stock_cuts default = %d, want 3", cfg.Concurrency.MaxConcurrentStockCuts)
		}
		if cfg.Concurrency.MaxConcurrentStockUploads != 6 {
			t.Fatalf("max_concurrent_stock_uploads default = %d, want 6", cfg.Concurrency.MaxConcurrentStockUploads)
		}
	})

	t.Run("yaml overrides and unset siblings keep their default", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := []byte("concurrency:\n  max_concurrent_stock_downloads: 9\n")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := GetFromPath(path)
		if err != nil {
			t.Fatalf("GetFromPath: %v", err)
		}
		if cfg.Concurrency.MaxConcurrentStockDownloads != 9 {
			t.Fatalf("yaml value not applied: got %d want 9", cfg.Concurrency.MaxConcurrentStockDownloads)
		}
		if cfg.Concurrency.MaxConcurrentStockCuts != 3 {
			t.Fatalf("sibling key lost its default: got %d want 3", cfg.Concurrency.MaxConcurrentStockCuts)
		}
		if cfg.Concurrency.MaxConcurrentStockUploads != 6 {
			t.Fatalf("sibling key lost its default: got %d want 6", cfg.Concurrency.MaxConcurrentStockUploads)
		}
	})

	t.Run("environment wins over yaml", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := []byte("concurrency:\n  max_concurrent_stock_downloads: 9\n  max_concurrent_stock_cuts: 5\n  max_concurrent_stock_uploads: 4\n")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("VELOX_CONCURRENT_STOCK_DOWNLOADS", "11")
		t.Setenv("VELOX_CONCURRENT_STOCK_CUTS", "2")
		t.Setenv("VELOX_CONCURRENT_STOCK_UPLOADS", "7")
		cfg, err := GetFromPath(path)
		if err != nil {
			t.Fatalf("GetFromPath: %v", err)
		}
		if cfg.Concurrency.MaxConcurrentStockDownloads != 11 {
			t.Fatalf("env value not applied: got %d want 11", cfg.Concurrency.MaxConcurrentStockDownloads)
		}
		if cfg.Concurrency.MaxConcurrentStockCuts != 2 {
			t.Fatalf("env value not applied: got %d want 2", cfg.Concurrency.MaxConcurrentStockCuts)
		}
		if cfg.Concurrency.MaxConcurrentStockUploads != 7 {
			t.Fatalf("env value not applied: got %d want 7", cfg.Concurrency.MaxConcurrentStockUploads)
		}
	})

	t.Run("explicit zero means let the orchestrator default apply", func(t *testing.T) {
		// The default tag only fills a zero BEFORE yaml loading, so an explicit
		// `0` survives as 0 — which every downstream site reads as "unset" and
		// replaces with its own defensive default. Pinned so a future change
		// cannot silently turn operator-supplied 0 into "no concurrency".
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := []byte("concurrency:\n  max_concurrent_stock_downloads: 0\n")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := GetFromPath(path)
		if err != nil {
			t.Fatalf("GetFromPath: %v", err)
		}
		if cfg.Concurrency.MaxConcurrentStockDownloads != 0 {
			t.Fatalf("explicit zero was rewritten to %d", cfg.Concurrency.MaxConcurrentStockDownloads)
		}
	})
}

func TestConfigLoaderResolvesMediaPostgreSQLEnvironment(t *testing.T) {
	t.Setenv("PIPELINEGEN_MEDIA_POSTGRES_ENABLED", "true")
	t.Setenv("PIPELINEGEN_MEDIA_POSTGRES_DSN", "postgres://user:pass@localhost/media")
	t.Setenv("PIPELINEGEN_MEDIA_POSTGRES_MAX_OPEN_CONNECTIONS", "12")
	cfg, err := GetFromPath(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatalf("GetFromPath: %v", err)
	}
	if !cfg.MediaPostgreSQL.Enabled || cfg.MediaPostgreSQL.DSN == "" || cfg.MediaPostgreSQL.MaxOpenConnections != 12 {
		t.Fatalf("media PostgreSQL environment was not resolved: %+v", cfg.MediaPostgreSQL)
	}
}

func TestConfigValidateFailsWithoutAdminTokenWhenAuthEnabled(t *testing.T) {
	cfg := &Config{
		Security: SecurityConfig{
			EnableAuth: true,
			AdminToken: "",
		},
		Server: ServerConfig{
			Port:         8080,
			ReadTimeout:  600,
			WriteTimeout: 600,
		},
		External: ExternalConfig{
			OllamaURL: "http://localhost:11434",
		},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error when auth enabled without admin token")
	}
}

func TestConfigValidateFailsWithInvalidPort(t *testing.T) {
	tests := []struct {
		name string
		port int
	}{
		{"port zero", 0},
		{"port too high", 70000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{
				Security: SecurityConfig{
					EnableAuth: false,
				},
				Server: ServerConfig{
					Port:         tt.port,
					ReadTimeout:  600,
					WriteTimeout: 600,
				},
				External: ExternalConfig{
					OllamaURL: "http://localhost:11434",
				},
			}
			if err := cfg.Validate(); err == nil {
				t.Errorf("expected error for port %d", tt.port)
			}
		})
	}
}

func TestConfigValidateFailsWithMissingOllamaURL(t *testing.T) {
	cfg := &Config{
		Security: SecurityConfig{
			EnableAuth: false,
		},
		Server: ServerConfig{
			Port:         8080,
			ReadTimeout:  600,
			WriteTimeout: 600,
		},
		External: ExternalConfig{
			OllamaURL: "",
		},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error when ollama url is empty")
	}
}

func TestConfigValidateFailsWithZeroReadTimeout(t *testing.T) {
	cfg := &Config{
		Security: SecurityConfig{
			EnableAuth: false,
		},
		Server: ServerConfig{
			Port:         8080,
			ReadTimeout:  0,
			WriteTimeout: 600,
		},
		External: ExternalConfig{
			OllamaURL: "http://localhost:11434",
		},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error when read timeout is zero")
	}
}

func TestConfigValidateFailsWithZeroWriteTimeout(t *testing.T) {
	cfg := &Config{
		Security: SecurityConfig{
			EnableAuth: false,
		},
		Server: ServerConfig{
			Port:         8080,
			ReadTimeout:  600,
			WriteTimeout: 0,
		},
		External: ExternalConfig{
			OllamaURL: "http://localhost:11434",
		},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error when write timeout is zero")
	}
}

// ── DriveConfig resolver tests ──

type driveFolderTestCase struct {
	name     string
	drive    DriveConfig
	expected string
}

func TestDriveConfigRootFolder(t *testing.T) {
	tests := []driveFolderTestCase{
		{"returns media root when set", DriveConfig{MediaRootFolder: "mediaRoot"}, "mediaRoot"},
		{"returns empty when unset", DriveConfig{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.drive.RootFolder(); got != tt.expected {
				t.Errorf("RootFolder() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestDriveConfigResolveFolder(t *testing.T) {
	tests := []struct {
		name         string
		drive        DriveConfig
		specificRoot string
		expected     string
	}{
		// Priority 1: specific root
		{"prefers specific over media root", DriveConfig{MediaRootFolder: "mediaRoot", StockRootFolder: "stockRoot"}, "stockRoot", "stockRoot"},
		{"prefers media root when specific is empty", DriveConfig{MediaRootFolder: "mediaRoot"}, "", "mediaRoot"},
		{"trims spaces on media root", DriveConfig{MediaRootFolder: "  mediaRoot  "}, "", "mediaRoot"},
		// Priority 2: specific root
		{"falls back to specific when media root is empty", DriveConfig{StockRootFolder: "stockRoot"}, "stockRoot", "stockRoot"},
		{"trims spaces on specific root", DriveConfig{StockRootFolder: "  stockRoot  "}, "stockRoot", "stockRoot"},
		// Priority 3: empty
		{"returns empty when both unset", DriveConfig{}, "", ""},
		{"returns empty when both empty strings", DriveConfig{MediaRootFolder: "", StockRootFolder: ""}, "", ""},
		{"returns empty when both whitespace", DriveConfig{MediaRootFolder: "  ", StockRootFolder: "  "}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.drive.ResolveFolder(tt.specificRoot); got != tt.expected {
				t.Errorf("ResolveFolder(%q) = %q, want %q", tt.specificRoot, got, tt.expected)
			}
		})
	}
}

func TestDriveConfigConvenienceMethods(t *testing.T) {
	// Each convenience method is tested across 3 scenarios:
	// 1. MediaRootFolder set, specific root set → returns specific root (post priority change)
	// 2. Only specific root set → returns specific root
	// 3. Neither set → returns ""
	tests := []struct {
		name         string
		setSpecific  func(d *DriveConfig, val string)
		callMethod   func(d DriveConfig) string
		specificName string
	}{
		{"StockFolder", func(d *DriveConfig, v string) { d.StockRootFolder = v }, func(d DriveConfig) string { return d.StockFolder() }, "stockRoot"},
		{"AIClipsFolder", func(d *DriveConfig, v string) { d.AIClipsRootFolder = v }, func(d DriveConfig) string { return d.AIClipsFolder() }, "aiClipsRoot"},
		{"ClipsFolder", func(d *DriveConfig, v string) { d.ClipsRootFolder = v }, func(d DriveConfig) string { return d.ClipsFolder() }, "clipsRoot"},
		{"VoiceoverFolder", func(d *DriveConfig, v string) { d.VoiceoverRootFolder = v }, func(d DriveConfig) string { return d.VoiceoverFolder() }, "voRoot"},
		{"ScriptsFolder", func(d *DriveConfig, v string) { d.ScriptsRootFolder = v }, func(d DriveConfig) string { return d.ScriptsFolder() }, "scriptsRoot"},
		{"ImagesFolder", func(d *DriveConfig, v string) { d.ImagesRootFolder = v }, func(d DriveConfig) string { return d.ImagesFolder() }, "imagesRoot"},
		{"CopertineFolder", func(d *DriveConfig, v string) { d.CopertineRootFolder = v }, func(d DriveConfig) string { return d.CopertineFolder() }, "copertineRoot"},
		{"SoundEffectsFolder", func(d *DriveConfig, v string) { d.SoundEffectsRootFolder = v }, func(d DriveConfig) string { return d.SoundEffectsFolder() }, "sfxRoot"},
		{"MusicFolder", func(d *DriveConfig, v string) { d.MusicRootFolder = v }, func(d DriveConfig) string { return d.MusicFolder() }, "musicRoot"},
		{"DocumentsFolder", func(d *DriveConfig, v string) { d.ScriptsRootFolder = v }, func(d DriveConfig) string { return d.DocumentsFolder() }, "scriptsRoot"},
	}

	for _, tt := range tests {
		t.Run(tt.name+"/mediaRoot", func(t *testing.T) {
			d := DriveConfig{MediaRootFolder: "mediaRoot"}
			tt.setSpecific(&d, "specific")
			if got := tt.callMethod(d); got != "specific" {
				t.Errorf("%s() = %q, want %q when MediaRootFolder is set but specific is also set", tt.name, got, "specific")
			}
		})

		t.Run(tt.name+"/specificRoot", func(t *testing.T) {
			d := DriveConfig{}
			tt.setSpecific(&d, tt.specificName)
			if got := tt.callMethod(d); got != tt.specificName {
				t.Errorf("%s() = %q, want %q when only specific root is set", tt.name, got, tt.specificName)
			}
		})

		t.Run(tt.name+"/empty", func(t *testing.T) {
			d := DriveConfig{}
			if tt.name == "ImagesFolder" {
				// Spec: images always resolve to DefaultImagesRootFolderID
				// (per-image SubFolder layout) even when nothing is configured,
				// so an operator never accidentally writes images to ""/MediaRoot.
				want := DefaultImagesRootFolderID
				if got := tt.callMethod(d); got != want {
					t.Errorf("%s() = %q, want %q (DefaultImagesRootFolderID fallback)", tt.name, got, want)
				}
			} else if got := tt.callMethod(d); got != "" {
				t.Errorf("%s() = %q, want %q when nothing is set", tt.name, got, "")
			}
		})
	}
}

func TestConfigValidateAcceptsValidConfig(t *testing.T) {
	cfg := &Config{
		Security: SecurityConfig{
			EnableAuth:         true,
			AdminToken:         "valid-token",
			DeliveryHMACSecret: "0123456789abcdef0123456789abcdef",
		},
		Server: ServerConfig{
			Port:         8080,
			ReadTimeout:  600,
			WriteTimeout: 600,
		},
		External: ExternalConfig{
			OllamaURL: "http://localhost:11434",
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("expected valid config to pass, got error: %v", err)
	}
}

// TestConfig_RetiredAIImageGenerationKnobsAreGone pins the retirement of the
// three ConcurrencyConfig knobs that belonged to the AI image-generation
// subsystem: GPU (Nvidia) image generation and the Chrome/Google-Slides slide
// pool. Both lanes are retired — the composition root passes ImageGen: nil
// (build_bundles_core.go) and the concrete Chrome infrastructure package
// (internal/platform/images/chrome) was deleted on 2026-09-19 — and no
// production statement read any of these fields, so keeping them documented a
// tunable that had no effect.
//
// The upgrade is deliberately NON-BREAKING and that half is pinned too:
// operators keep a local, git-ignored config.yaml, so a config that still
// carries the retired keys must LOAD rather than fail closed. This is the
// difference from the retired storage.primary_db_path, which is rejected
// loudly: silently ignoring that one would point the process at a different
// database, whereas an inert concurrency limit has no such failure mode.
func TestConfig_RetiredAIImageGenerationKnobsAreGone(t *testing.T) {
	keys := []string{
		"max_concurrent_nvidia_generations",
		"max_concurrent_google_slides_generations",
		"google_slides_profile_id",
	}
	for _, name := range []string{"config.example.yaml", "config.production.example.yaml"} {
		content, err := os.ReadFile(filepath.Join(repoRoot(t), name))
		if err != nil {
			if os.IsNotExist(err) {
				t.Skipf("%s missing", name)
			}
			t.Fatalf("read %s: %v", name, err)
		}
		for _, key := range keys {
			if strings.Contains(string(content), key) {
				t.Errorf("%s still lists retired AI image-generation knob %q, which no production code reads", name, key)
			}
		}
	}

	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "concurrency:\n  " + keys[0] + ": 10\n  " + keys[1] + ": 2\n  " + keys[2] + ": 0\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := GetFromPath(path); err != nil {
		t.Fatalf("GetFromPath rejected a config carrying retired AI image-generation knobs, so the upgrade would break boot: %v", err)
	}
}
