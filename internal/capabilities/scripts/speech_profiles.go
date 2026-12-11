package scriptgeneration

// speech_profiles.go loads the measured words-per-minute table produced by
// scripts/calibrate-speech-rate.py. The old estimator used one global 150 wpm
// constant; the 2026-12-10 session proved that Italian voiceovers run at
// ~159.65 wpm and English at ~188.25 wpm, which is why a declared 35-37 minute
// Italian payload was estimated at 52 minutes and then delivered 33.
//
// The table is generated from job_results (scene_speech_timings), read-only,
// and committed with its sample size and job ids so a review can audit it.

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

//go:embed speech_profiles.json
var speechProfilesJSON []byte

type speechProfile struct {
	WPMMedian float64  `json:"wpm_median"`
	WPMP10    float64  `json:"wpm_p10"`
	WPMP90    float64  `json:"wpm_p90"`
	Samples   int      `json:"samples"`
	Jobs      []string `json:"jobs,omitempty"`
}

type speechProfileTable struct {
	Schema   string                   `json:"schema"`
	Profiles map[string]speechProfile `json:"profiles"`
}

var (
	speechProfilesOnce sync.Once
	speechProfiles     speechProfileTable
)

func loadSpeechProfiles() speechProfileTable {
	speechProfilesOnce.Do(func() {
		if err := json.Unmarshal(speechProfilesJSON, &speechProfiles); err != nil {
			speechProfiles = speechProfileTable{}
		}
	})
	return speechProfiles
}

// SpeechWordsPerMinute returns the measured rate for a language and whether a
// calibrated profile exists. Unknown languages keep DefaultSpeechWordsPerMinute
// rather than borrowing another language's pace.
func SpeechWordsPerMinute(language string) (float64, bool) {
	table := loadSpeechProfiles()
	key := normalizeSpeechLanguage(language)
	profile, ok := table.Profiles[key]
	if !ok || profile.WPMMedian <= 0 {
		return scriptpkg.DefaultSpeechWordsPerMinute, false
	}
	return profile.WPMMedian, true
}

// normalizeSpeechLanguage maps the wire spellings to the table's ISO prefixes:
// "it-IT", "IT", "Italian" all select the Italian profile.
func normalizeSpeechLanguage(language string) string {
	raw := strings.ToLower(strings.TrimSpace(language))
	if raw == "" {
		return ""
	}
	raw = strings.ReplaceAll(raw, "_", "-")
	base, _, _ := strings.Cut(raw, "-")
	switch base {
	case "italian":
		return "it"
	case "english":
		return "en"
	case "spanish":
		return "es"
	case "french":
		return "fr"
	case "german":
		return "de"
	case "polish":
		return "pl"
	case "russian":
		return "ru"
	case "turkish":
		return "tr"
	case "indonesian":
		return "id"
	case "portuguese":
		return "pt"
	}
	return base
}
