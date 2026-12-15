// Package voicelanguage is the single certification matrix for TTS voices.
//
// Edge TTS rejects <lang xml:lang="it-IT"> on fr-FR-RemyMultilingualNeural
// with error 1007; the provider then silently synthesized French, burning 12
// retries per job. This matrix is the one place that knows which language a
// certified voice can actually speak. The preflight and the TTS runner both
// read it; neither keeps its own `if voice == ...` condition.
package voicelanguage

import (
	"fmt"
	"sort"
	"strings"
)

// Voice is one certified (provider, voice, languages) row.
type Voice struct {
	ID        string
	Provider  string
	Languages []string
	Certified bool
	Note      string
}

// matrix lists the voices the shipped configurations select. A voice absent
// from this table is not certified by this package; Validate leaves it alone
// rather than inventing a restriction for a deployment-specific voice.
var matrix = []Voice{
	{ID: "fr-FR-RemyMultilingualNeural", Provider: "edge", Languages: []string{"fr"}, Certified: true,
		Note: "Edge rejects it-IT on Remy (error 1007); use a native Italian voice"},
	{ID: "it-IT-GiuseppeNeural", Provider: "edge", Languages: []string{"it"}, Certified: true},
	{ID: "it-IT-DiegoNeural", Provider: "edge", Languages: []string{"it"}, Certified: true},
	{ID: "it-IT-GiuseppeMultilingualNeural", Provider: "edge", Languages: []string{"it"}, Certified: true},
	// Brian Multilingual is a certified Italian narrator choice (operator
	// listen test, 2026-12-15): the multilingual voice speaks Italian with
	// pitch -8Hz and rate 1.1x in the shipped config.
	{ID: "en-US-BrianMultilingualNeural", Provider: "edge", Languages: []string{"it", "en"}, Certified: true},
	{ID: "en-US-ChristopherNeural", Provider: "edge", Languages: []string{"en"}, Certified: true},
	{ID: "en-CA-LiamNeural", Provider: "edge", Languages: []string{"en"}, Certified: true},
	{ID: "pl-PL-MarekNeural", Provider: "edge", Languages: []string{"pl"}, Certified: true},
	{ID: "ru-RU-DmitryNeural", Provider: "edge", Languages: []string{"ru"}, Certified: true},
	{ID: "de-DE-FlorianMultilingualNeural", Provider: "edge", Languages: []string{"de"}, Certified: true},
	{ID: "es-ES-AlvaroNeural", Provider: "edge", Languages: []string{"es"}, Certified: true},
	{ID: "pt-BR-AntonioNeural", Provider: "edge", Languages: []string{"pt"}, Certified: true},
	{ID: "tr-TR-AhmetNeural", Provider: "edge", Languages: []string{"tr"}, Certified: true},
	{ID: "id-ID-ArdiNeural", Provider: "edge", Languages: []string{"id"}, Certified: true},
}

// UnsupportedError is the stable refusal code consumed by the preflight and
// the runner. It is terminal: retrying the same voice/language pair cannot
// succeed, and the voice fallback must not turn it into a different speaker
// without telling the caller.
type UnsupportedError struct {
	Voice        string
	Language     string
	Alternatives []string
}

func (e *UnsupportedError) Error() string {
	alternatives := ""
	if len(e.Alternatives) > 0 {
		alternatives = fmt.Sprintf(" Usa %s", strings.Join(e.Alternatives, " oppure "))
	}
	return fmt.Sprintf("TTS_VOICE_LANGUAGE_UNSUPPORTED: la voce %s non supporta %s su Edge TTS.%s", e.Voice, e.Language, alternatives)
}

// Code is the stable machine-readable code.
func (e *UnsupportedError) Code() string { return "TTS_VOICE_LANGUAGE_UNSUPPORTED" }

// Base normalizes a language or locale tag to its base code ("pt-BR" → "pt").
func Base(language string) string {
	normalized := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(language, "_", "-")))
	if normalized == "" {
		return ""
	}
	return strings.SplitN(normalized, "-", 2)[0]
}

// Validate reports nil when voice can speak language, or an *UnsupportedError
// when the matrix certifies the voice and the language is not in its list.
// An unknown voice is not restricted here (the deployment owns its matrix);
// known voices are fail-closed.
func Validate(language, voice string) error {
	voice = strings.TrimSpace(voice)
	base := Base(language)
	if voice == "" || base == "" {
		return nil
	}
	for _, row := range matrix {
		if !strings.EqualFold(row.ID, voice) {
			continue
		}
		for _, supported := range row.Languages {
			if Base(supported) == base {
				return nil
			}
		}
		return &UnsupportedError{Voice: voice, Language: base, Alternatives: Alternatives(base)}
	}
	return nil
}

// Alternatives lists certified voices for a language, deterministically.
func Alternatives(language string) []string {
	base := Base(language)
	if base == "" {
		return nil
	}
	var out []string
	for _, row := range matrix {
		if !row.Certified {
			continue
		}
		for _, supported := range row.Languages {
			if Base(supported) == base {
				out = append(out, row.ID)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}
