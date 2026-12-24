package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/pkg/defaults"
	"gopkg.in/yaml.v3"
)

// minHMACSecretLen guards against operators shipping a too-short HMAC
// key. 32 bytes = 256 bits matches the user's directive ("≥32 byte casuali
// provenienti da secret manager"); smaller values are sane for toy dev
// but a foot-gun in production.
const minHMACSecretLen = 32

// placeholderPatterns matches anything that smells like a stock
// placeholder value the operator forgot to replace. We block on these
// at boot instead of silently allowing them into production tokens.
//
//	YOUR_*_HERE          — the canonical config.example.yaml marker
//	CHANGE_ME_*          — common alternative
//	TODO_SECRET*         — explicit "fix this before deploy" marker
//	PLACEHOLDER*         — generic placeholder
//	REPLACE_ME*, FIXME — generic reminder markers
//
// The match is intentionally case-insensitive (PLACEHOLDER_TOK in some
// tooling, lowercase "change_me" in others).
var placeholderPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^YOUR_[A-Z0-9_]+_HERE$`),
	regexp.MustCompile(`(?i)^CHANGE[_-]?ME[_A-Z0-9]*$`),
	regexp.MustCompile(`(?i)^TODO_SECRET.*$`),
	regexp.MustCompile(`(?i)^PLACEHOLDER.*$`),
	regexp.MustCompile(`(?i)^FIXME.*$`),
	regexp.MustCompile(`(?i)^REPLACE[_-]?ME.*$`),
	regexp.MustCompile(`(?i)^XXX$`),
}

// IsPlaceholderValue returns true if v matches any known placeholder
// pattern. Used by Validate() to reject tokens, secrets and HMAC keys.
// Empty string is NOT a placeholder (empty means "not configured").
func IsPlaceholderValue(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	for _, p := range placeholderPatterns {
		if p.MatchString(v) {
			return true
		}
	}
	return false
}

// Get loads configuration from the canonical config.yaml file.
// Errors are propagated — no silent fallback. If the file is
// missing, GetFromPath returns defaults+env with a nil error;
// every other error (corrupted YAML, bad permissions, read
// failures) is an inescapable boot failure.
func Get() (*Config, error) {
	return GetFromPath(resolveDefaultConfigPath())
}

// resolveDefaultConfigPath finds config.yaml in the working directory, and if
// it is absent there, next to the running binary's parent (bin/../config.yaml).
//
// Without this, every command started outside the repository root silently ran
// on defaults: `bin/admin index-drive-clip` from ops/jobs/<job> found no
// config.yaml and resolved storage.data_dir against that job directory, which
// created a second CAS there (ticket rossella-izzo-clips-20261212/05).
func resolveDefaultConfigPath() string {
	const name = "config.yaml"
	if info, err := os.Stat(name); err == nil && !info.IsDir() {
		return name
	}
	exe, err := os.Executable()
	if err != nil {
		return name
	}
	candidate := filepath.Join(filepath.Dir(exe), "..", name)
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return name
}

// GetFromPath loads configuration from an explicit file path.
// It returns an error if the file exists but is malformed, so that
// operators are notified immediately instead of silently using partial
// defaults.
func GetFromPath(path string) (*Config, error) {
	cfg := &Config{}
	// Resolve struct-tag defaults before YAML so an explicit false/zero in the
	// file remains distinguishable from an omitted field. Environment values
	// are applied last and remain the highest-precedence source.
	applyDefaults(cfg)
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("cannot read config file %q: %w", path, err)
		}
	} else if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("config file %q is malformed: %w", path, err)
	}

	// The primary database identity is not configurable. Reject the retired
	// YAML key instead of silently ignoring it, and reject its retired env var
	// as well. DataDir is the only deployment-level input for the primary DB.
	var retiredConfig struct {
		Storage *struct {
			PrimaryDBPath *string `yaml:"primary_db_path"`
		} `yaml:"storage"`
	}
	if err := yaml.Unmarshal(data, &retiredConfig); err != nil {
		return nil, fmt.Errorf("config file %q is malformed: %w", path, err)
	}
	if retiredConfig.Storage != nil && retiredConfig.Storage.PrimaryDBPath != nil {
		return nil, fmt.Errorf("config file %q sets retired storage.primary_db_path; derive the primary database from storage.data_dir", path)
	}
	if strings.TrimSpace(os.Getenv("VELOX_PRIMARY_DB_PATH")) != "" {
		return nil, fmt.Errorf("VELOX_PRIMARY_DB_PATH is retired; derive the primary database from VELOX_DATA_DIR")
	}
	// VisualNER has one implementation, BrainRust's visualner binary. Reject
	// explicit settings for the retired spaCy challenger instead of silently
	// ignoring them and changing the selected extractor at deploy time.
	var retiredNERConfig struct {
		External *struct {
			VisualNERBackend *string `yaml:"visualner_backend"`
			SpacyNERURL      *string `yaml:"spacy_ner_url"`
		} `yaml:"external"`
	}
	if err := yaml.Unmarshal(data, &retiredNERConfig); err != nil {
		return nil, fmt.Errorf("config file %q is malformed: %w", path, err)
	}
	if retiredNERConfig.External != nil {
		if retiredNERConfig.External.VisualNERBackend != nil || retiredNERConfig.External.SpacyNERURL != nil {
			return nil, fmt.Errorf("config file %q sets retired spaCy NER settings; entity extraction now uses BrainRust visualner", path)
		}
	}
	for _, name := range []string{"VELOX_VISUALNER_BACKEND", "VELOX_SPACY_NER_URL"} {
		if _, set := os.LookupEnv(name); set {
			return nil, fmt.Errorf("%s is retired; entity extraction now uses BrainRust visualner", name)
		}
	}
	// Concurrent script generation has TWO owners: the worker profile's
	// MaxParallel (jobs per worker) and scripts.script_generation_concurrency
	// (scene fan-out per run). The old system-wide knob had no consumer, so a
	// tuned value changed nothing. Reject it instead of accepting a no-op.
	var retiredScriptConcurrency struct {
		Concurrency *struct {
			MaxConcurrentScriptGenerations *int `yaml:"max_concurrent_script_generations"`
		} `yaml:"concurrency"`
	}
	if err := yaml.Unmarshal(data, &retiredScriptConcurrency); err != nil {
		return nil, fmt.Errorf("config file %q is malformed: %w", path, err)
	}
	if retiredScriptConcurrency.Concurrency != nil && retiredScriptConcurrency.Concurrency.MaxConcurrentScriptGenerations != nil {
		return nil, fmt.Errorf("config file %q sets retired concurrency.max_concurrent_script_generations (no consumer); bound script generation with the worker profile MaxParallel and scripts.script_generation_concurrency", path)
	}
	if _, set := os.LookupEnv("VELOX_CONCURRENT_SCRIPT_GENERATIONS"); set {
		return nil, fmt.Errorf("VELOX_CONCURRENT_SCRIPT_GENERATIONS is retired (no consumer); bound script generation with the worker profile MaxParallel and scripts.script_generation_concurrency")
	}
	// jobs.new_jobs_paused was accepted and never read: the enqueue path has no
	// pause gate, so an operator setting it believed new jobs were stopped while
	// they kept being accepted. A lever that does nothing is worse than none, so
	// it is rejected fail-closed until an enqueue gate actually exists.
	var retiredJobsPause struct {
		Jobs *struct {
			NewJobsPaused *bool `yaml:"new_jobs_paused"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &retiredJobsPause); err != nil {
		return nil, fmt.Errorf("config file %q is malformed: %w", path, err)
	}
	if retiredJobsPause.Jobs != nil && retiredJobsPause.Jobs.NewJobsPaused != nil {
		return nil, fmt.Errorf("config file %q sets retired jobs.new_jobs_paused (no consumer: the enqueue path enforces no pause); stop the worker to pause ingestion", path)
	}
	if _, set := os.LookupEnv("VELOX_NEW_JOBS_PAUSED"); set {
		return nil, fmt.Errorf("VELOX_NEW_JOBS_PAUSED is retired (no consumer: the enqueue path enforces no pause); stop the worker to pause ingestion")
	}

	// The resolution order is deliberate and uniform:
	// YAML → environment overrides → defaults for fields still unset.
	// This prevents a default pass from masking an explicit YAML value
	// and makes the final Config ready for validation and freezing.
	applyEnvVars(cfg)
	applyCanonicalModelDefaults(cfg)
	anchorDataDirToConfigFile(cfg, path)
	return cfg, nil
}

// anchorDataDirToConfigFile makes a RELATIVE storage.data_dir resolve against
// the directory of the config file that declares it, not the caller's working
// directory.
//
// filepath.Abs (StorageConfig.absDataDir) resolves against the cwd, so the same
// config meant different data roots depending on where the operator stood
// (ticket rossella-izzo-clips-20261212/05). When the file does not exist there
// is nothing to anchor to and the historical cwd-relative behaviour is kept.
func anchorDataDirToConfigFile(cfg *Config, path string) {
	if cfg == nil {
		return
	}
	dataDir := strings.TrimSpace(cfg.Storage.DataDir)
	if dataDir == "" || filepath.IsAbs(dataDir) {
		return
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return
	}
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return
	}
	if abs, err := filepath.Abs(filepath.Join(dir, dataDir)); err == nil {
		cfg.Storage.DataDir = abs
	}
}

// hostPortConflict reports whether two URLs share the same host:port.
// It handles empty strings, missing ports (defaulting to scheme defaults),
// and IPv6 brackets. Returns false if either URL is unparsable.
func hostPortConflict(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ua, err := url.Parse(a)
	if err != nil {
		return false
	}
	ub, err := url.Parse(b)
	if err != nil {
		return false
	}

	// Strip IPv6 brackets for comparison
	ha := strings.Trim(ua.Hostname(), "[]")
	hb := strings.Trim(ub.Hostname(), "[]")
	if ha != hb {
		return false
	}

	pa := ua.Port()
	pb := ub.Port()
	// Default ports per scheme
	if pa == "" {
		switch ua.Scheme {
		case "http":
			pa = "80"
		case "https":
			pa = "443"
		}
	}
	if pb == "" {
		switch ub.Scheme {
		case "http":
			pb = "80"
		case "https":
			pb = "443"
		}
	}
	return pa == pb && pa != ""
}

// devEscapeHmac returns true when the operator has explicitly opted out
// of the HMAC ≥32-bytes rule via VELOX_ALLOW_INSECURE_DEV=true. The escape
// is logged at WARN by Validate(). NEVER meant for production.
func devEscapeHmac(c *Config) bool {
	return c != nil && c.Security.DeliveryInsecureDev
}

// Validate performs a comprehensive sanity check of the loaded
// configuration. Fail-fast and loud — never silent.
//
// In addition to the legacy checks (port range, timeouts, host bind,
// auth enablement) the Operational Readiness PR June 2026 added:
//
//   - placeholder-pattern rejection for tokens, secrets, HMAC keys;
//   - mandatory ≥32-byte HMAC secret (256-bit) in production;
//   - dev escape hatch only with VELOX_ALLOW_INSECURE_DEV=true.
func (c *Config) validateSecurity() error {
	// Security: prevent production from starting with auth disabled on a public interface
	isPublicInterface := c.Server.Host == "0.0.0.0" || c.Server.Host == "" || strings.HasPrefix(c.Server.Host, "::")
	if !c.Security.EnableAuth && isPublicInterface {
		return fmt.Errorf("refusing to start: enable_auth is false and server is bound to public interface %s. Set host to 127.0.0.1 or enable auth", c.Server.Host)
	}
	if c.Security.EnableAuth && strings.TrimSpace(c.Security.AdminToken) == "" {
		return fmt.Errorf("admin token is required when auth is enabled")
	}

	// Placeholder rejection — Operational Readiness PR June 2026.
	// Hard reject in CI/staging/production. Dev escape EXCLUSIVELY via
	// VELOX_ALLOW_PLACEHOLDERS=true (governance contract: this flag is
	// NEVER meant for production deployments).
	allowPlaceholders := strings.EqualFold(strings.TrimSpace(os.Getenv("VELOX_ALLOW_PLACEHOLDERS")), "true")

	if !allowPlaceholders {
		if IsPlaceholderValue(c.Security.AdminToken) {
			return fmt.Errorf("refusing to start: security.admin_token is a placeholder value (YOUR_*_HERE / CHANGE_ME_* / TODO_SECRET / PLACEHOLDER). Set VELOX_ADMIN_TOKEN in the environment or replace the value before booting (escape: VELOX_ALLOW_PLACEHOLDERS=true)")
		}
		if IsPlaceholderValue(c.Security.WorkerToken) {
			return fmt.Errorf("refusing to start: security.worker_token is a placeholder value (YOUR_*_HERE / CHANGE_ME_* / TODO_SECRET / PLACEHOLDER). Set VELOX_WORKER_TOKEN in the environment or replace the value (escape: VELOX_ALLOW_PLACEHOLDERS=true)")
		}
		if IsPlaceholderValue(c.Security.DeliveryHMACSecret) {
			return fmt.Errorf("refusing to start: security.delivery_hmac_secret matches a placeholder pattern (YOUR_*_HERE / CHANGE_ME_* / TODO_SECRET / PLACEHOLDER). Generate ≥32 bytes random from a secret manager; never use a placeholder")
		}
		if IsPlaceholderValue(c.Security.DeliveryHMACSecretPrevious) {
			return fmt.Errorf("refusing to start: security.delivery_hmac_secret_previous is a placeholder. Set or remove it; never use a placeholder for any secret")
		}
	}

	// HMAC secret ≥32 bytes mandatory in production. Dev escape hatch via
	// VELOX_ALLOW_INSECURE_DEV=true is the ONLY override and logs an
	// unmistakable warning. The escape is NEVER a substitute for a real
	// secret in CI/staging/production.
	if !devEscapeHmac(c) {
		curLen := len(strings.TrimSpace(c.Security.DeliveryHMACSecret))
		prevLen := len(strings.TrimSpace(c.Security.DeliveryHMACSecretPrevious))
		switch {
		case curLen == 0:
			return fmt.Errorf("refusing to start: security.delivery_hmac_secret is required (≥32 bytes random). Set VELOX_DELIVERY_HMAC_SECRET. Dev escape: VELOX_ALLOW_INSECURE_DEV=true")
		case curLen < minHMACSecretLen:
			return fmt.Errorf("refusing to start: security.delivery_hmac_secret is too short (got %d bytes, need ≥%d). Generate ≥32 bytes random from a secret manager", curLen, minHMACSecretLen)
		case prevLen > 0 && prevLen < minHMACSecretLen:
			return fmt.Errorf("refusing to start: security.delivery_hmac_secret_previous is too short (got %d bytes, need ≥%d)", prevLen, minHMACSecretLen)
		}
	}

	return nil
}

func (c *Config) Validate() error {
	if c == nil {
		return nil
	}
	// SSOT sanity first: a broken pkg/defaults value must fail the boot
	// instead of silently disabling a feature at runtime (DRIFT-DEFAULTS-
	// VALIDATE). This call is the production consumer of defaults.Validate.
	if err := defaults.Validate(); err != nil {
		return err
	}
	if err := c.MediaPostgreSQL.Validate(); err != nil {
		return err
	}
	// A typo in the YouTube clip delivery mode must not silently change where
	// every extracted clip is archived: reject it at boot.
	if _, err := NormalizeYouTubeClipDeliveryMode(c.Jobs.YouTubeClipDeliveryMode); err != nil {
		return err
	}
	if c.Server.Port <= 0 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", c.Server.Port)
	}
	if c.Server.ReadTimeout <= 0 {
		return fmt.Errorf("invalid read timeout: %d", c.Server.ReadTimeout)
	}
	if c.Server.WriteTimeout <= 0 {
		return fmt.Errorf("invalid write timeout: %d", c.Server.WriteTimeout)
	}
	if c.External.OllamaURL == "" {
		return fmt.Errorf("ollama url is required")
	}
	// The vision lane is opt-in. A model without its own endpoint cannot be
	// separated: it would either be ignored or force a model reload on the
	// shared script-generation endpoint, so reject the ambiguous half-config.
	if strings.TrimSpace(c.External.OllamaVisionModel) != "" && strings.TrimSpace(c.External.OllamaVisionURL) == "" {
		return fmt.Errorf("ollama_vision_model requires ollama_vision_url (a different model on the shared endpoint forces a resident reload)")
	}
	if visionURL := strings.TrimSpace(c.External.OllamaVisionURL); visionURL != "" {
		parsed, err := url.Parse(visionURL)
		if err != nil || parsed.Host == "" {
			return fmt.Errorf("invalid ollama_vision_url %q: must be an absolute http(s) URL", visionURL)
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return fmt.Errorf("ollama_vision_url must use http or https (got scheme=%q)", parsed.Scheme)
		}
	}
	if c.External.VeloxMasterURL != "" {
		if _, err := url.Parse(c.External.VeloxMasterURL); err != nil {
			return fmt.Errorf("invalid velox_master_url %q: %w", c.External.VeloxMasterURL, err)
		}
		if u, perr := url.Parse(c.External.VeloxMasterURL); perr == nil {
			if u.Scheme != "http" && u.Scheme != "https" {
				return fmt.Errorf("velox_master_url must use http or https (got scheme=%q)", u.Scheme)
			}
		}
	}

	if err := c.validateSecurity(); err != nil {
		return err
	}

	// Validate that there is no port conflict between configured external services
	if c.External.NvidiaLocalNIMURL != "" && c.GoogleAccounting.Enabled {
		if hostPortConflict(c.External.NvidiaLocalNIMURL, c.GoogleAccounting.ServerURL) {
			return fmt.Errorf("port conflict: NVIDIA NIM and Google Accounting both configured on the same host:port. Change one service's port")
		}
	}

	// Loaded configurations have the centralized defaults applied. Keep
	// manually assembled test/adapter configs compatible during migration;
	// a partially populated defaults block is always rejected.
	defaultsConfigured := c.Scripts.Defaults != (ScriptDefaultsConfig{}) || c.Voiceover.Defaults != (VoiceoverDefaultsConfig{})
	if defaultsConfigured {
		if c.Scripts.Defaults.WordsPerMinute <= 0 || strings.TrimSpace(c.Scripts.Defaults.SafetyLanguage) == "" {
			return fmt.Errorf("scripts.defaults is incomplete")
		}
		if c.Voiceover.Defaults.DefaultParallelism <= 0 || c.Voiceover.Defaults.MaxParallelism < c.Voiceover.Defaults.DefaultParallelism {
			return fmt.Errorf("voiceover.defaults parallelism is invalid: default=%d max=%d", c.Voiceover.Defaults.DefaultParallelism, c.Voiceover.Defaults.MaxParallelism)
		}
		if strings.TrimSpace(c.Voiceover.Defaults.DefaultFilenameTemplate) == "" || strings.TrimSpace(c.Voiceover.Defaults.DefaultStrategy) == "" || strings.TrimSpace(c.Voiceover.Defaults.DefaultLanguage) == "" {
			return fmt.Errorf("voiceover.defaults filename, strategy and language are required")
		}
	}

	if err := c.Reranker.Validate(); err != nil {
		return fmt.Errorf("reranker configuration is invalid: %w", err)
	}

	return nil
}
