// Package runtimeenv loads the host's canonical environment file before a CLI
// resolves its configuration.
//
// Ticket belen-stefano-postmortem/10: `bin/admin` started without
// /etc/pipelinegen/pipelinegen.env reached
// "canonical AssetCommitter is required" only after opening the database.
// Loading the file first turns that into a readable startup failure, and keeps
// the CLI's view of storage paths, DB paths and credentials identical to the
// service's.
package runtimeenv

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// CanonicalPath is where the host installs the service environment.
const CanonicalPath = "/etc/pipelinegen/pipelinegen.env"

// Path returns the env file the process should load. An explicit override
// (PIPELINEGEN_ENV_FILE) wins; an empty value disables loading entirely.
func Path() string {
	if value, ok := os.LookupEnv("PIPELINEGEN_ENV_FILE"); ok {
		return strings.TrimSpace(value)
	}
	return CanonicalPath
}

// Load reads path and sets every variable that is NOT already present in the
// process environment. An explicit shell/operator value always wins: the file
// supplies defaults, it never overwrites an override.
//
// A missing file is not an error (development and hermetic tests run without
// it); a file that exists but cannot be parsed is.
func Load(path string) (bool, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return false, nil
	}
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("read env file %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	var problems []string
	scanner := bufio.NewScanner(file)
	line := 0
	for scanner.Scan() {
		line++
		key, value, ok := parseLine(scanner.Text())
		if !ok {
			continue
		}
		if key == "" {
			problems = append(problems, fmt.Sprintf("line %d: empty key", line))
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		// Secrets are never loaded in process: the canonical credential file is
		// delivered by scripts/with-velox-auth, and copying a token into a CLI
		// would bypass the wrapper the authentication SSOT requires. The loader
		// still supplies the paths and non-secret settings the CLI needs.
		if IsCredentialKey(key) {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			problems = append(problems, fmt.Sprintf("line %d: set %s: %v", line, key, err))
		}
	}
	if err := scanner.Err(); err != nil {
		return true, fmt.Errorf("read env file %s: %w", path, err)
	}
	if len(problems) > 0 {
		return true, fmt.Errorf("parse env file %s: %s", path, strings.Join(problems, "; "))
	}
	return true, nil
}

// credentialMarkers are the variable-name fragments this loader refuses to
// load. They are matched case-insensitively on the name, not the value, so a
// path that contains "key" is still loaded.
var credentialMarkers = []string{"TOKEN", "SECRET", "PASSWORD", "PASSWD", "APIKEY", "API_KEY", "PRIVATE_KEY", "CREDENTIALS"}

// IsCredentialKey reports whether an environment variable name carries a
// secret that only scripts/with-velox-auth may deliver.
func IsCredentialKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if upper == "" {
		return false
	}
	for _, marker := range credentialMarkers {
		if strings.Contains(upper, marker) {
			return true
		}
	}
	return false
}

// parseLine accepts KEY=VALUE, optional `export `, comments and blank lines.
// Quotes around the value are stripped; no shell expansion is performed.
func parseLine(raw string) (key, value string, ok bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	key, value, found := strings.Cut(line, "=")
	if !found {
		return "", "", false
	}
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return key, value, true
}
