package finaljob

import "strings"

// FinalVideoFilename gives the composite a human-readable Drive name while
// keeping it filesystem-safe. It uses the first non-empty candidate, then the
// neutral "final_video" fallback.
//
// It is the ONE owner of that name: the artifact manifest and the delivery plan
// sent to the Master must agree byte-for-byte, otherwise a direct delivery
// would publish a file the run's own manifest cannot address by name.
func FinalVideoFilename(names ...string) string {
	name := ""
	for _, candidate := range names {
		if strings.TrimSpace(candidate) != "" {
			name = strings.TrimSpace(candidate)
			break
		}
	}
	if name == "" {
		name = "final_video"
	}
	name = strings.NewReplacer(
		"/", "-", "\\", "-", ":", "-", "*", "-", "?", "-",
		"\"", "-", "<", "-", ">", "-", "|", "-",
	).Replace(name)
	if !strings.HasSuffix(strings.ToLower(name), ".mp4") {
		name += ".mp4"
	}
	return name
}
