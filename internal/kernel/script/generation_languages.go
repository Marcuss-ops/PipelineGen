// Merged 2026-10-10 with generation_decode.go: decoding the generation
// payload and validating the language it names are the two halves of one
// input gate, so they are read together.
package script

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
)

// generationEnvelopeFields returns every top-level JSON field name that
// GenerationEnvelopeV2 declares, sorted, with json:"-" fields dropped.
//
// The strict decoder accepts exactly these keys. A hand-written list drifted
// three times (allow_script_overlap, publishing_targets, publication_metadata):
// /api/script/preflight accepted a payload that the worker then refused with
// "unknown field", after the job was already queued. Deriving the list from
// the struct keeps the two gates on one source of truth.
var generationEnvelopeFields = func() []string {
	typ := reflect.TypeOf(GenerationEnvelopeV2{})
	fields := make([]string, 0, typ.NumField())
	for i := 0; i < typ.NumField(); i++ {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		fields = append(fields, name)
	}
	sort.Strings(fields)
	return fields
}()

// GenerationLanguageCodes is the ISO-639-1 code list that generation
// accepts as target output languages. This is a FORMAT vocabulary ("is
// this a well-formed ISO-639-1 code we can generate output in?"), NOT
// the project-wide materialization whitelist — that SSOT is
// asset.SupportedLanguages (internal/kernel/asset/bcp47.go, the 10-code
// BCP-47 production whitelist) + asset.LanguageRegistry (the per-language
// capability registry). Renamed 2026-09-12 from the ambiguous
// "SupportedLanguages" to kill the two-meanings-one-name collision
// flagged by the 2026-09-12 audit (F4).
var GenerationLanguageCodes = []string{
	"aa", "ab", "af", "am", "ar", "as", "ay", "az", "ba", "be",
	"bg", "bh", "bi", "bn", "bo", "br", "bs", "ca", "ce", "ch",
	"co", "cr", "cs", "cv", "cy", "da", "de", "dv", "dz", "ee",
	"el", "en", "eo", "es", "et", "eu", "fa", "ff", "fi", "fj",
	"fo", "fr", "fy", "ga", "gd", "gl", "gn", "gu", "gv", "ha",
	"he", "hi", "ho", "hr", "ht", "hu", "hy", "hz", "ia", "id",
	"ie", "ig", "ii", "ik", "io", "is", "it", "iu", "ja", "jv",
	"ka", "kg", "ki", "kj", "kk", "kl", "km", "kn", "ko", "kr",
	"ks", "ku", "kv", "kw", "ky", "la", "lb", "lg", "li", "ln",
	"lo", "lt", "lu", "lv", "mg", "mh", "mi", "mk", "ml", "mn",
	"mr", "ms", "mt", "my", "na", "nb", "nd", "ne", "ng", "nl",
	"nn", "no", "nr", "nv", "ny", "oc", "oj", "om", "or", "os",
	"pa", "pi", "pl", "ps", "pt", "qu", "rm", "rn", "ro", "ru",
	"rw", "sa", "sc", "sd", "se", "sg", "si", "sk", "sl", "sm",
	"sn", "so", "sq", "sr", "ss", "st", "su", "sv", "sw", "ta",
	"te", "tg", "th", "ti", "tk", "tl", "tn", "to", "tr", "ts",
	"tt", "tw", "ty", "ug", "uk", "ur", "uz", "ve", "vi", "vo",
	"wa", "wo", "xh", "yi", "yo", "za", "zh", "zu",
}

// IsValidGenerationLanguage returns true when code is a supported ISO 639-1
// language code. Empty string is treated as supported (caller will
// apply the configured default language).
func IsValidGenerationLanguage(code string) bool {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return true
	}
	for _, lang := range GenerationLanguageCodes {
		if lang == code {
			return true
		}
	}
	return false
}

// DecodeEnvelopeV2 unmarshals raw JSON into a GenerationEnvelopeV2
// and validates it. Returns the decoded envelope on success, or an
// error wrapping ErrInvalidPayload (malformed JSON) or ErrPlanInvalid
// (structural validation failed).
func DecodeEnvelopeV2(raw json.RawMessage) (*GenerationEnvelopeV2, error) {
	if len(raw) == 0 {
		return nil, ErrInvalidPayload
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	for _, required := range []string{"version", "correlation_id"} {
		value, ok := fields[required]
		if !ok {
			continue
		}
		switch required {
		case "version":
			var version int
			if err := json.Unmarshal(value, &version); err != nil {
				return nil, &PlanInvalidError{Details: []string{"version: expected integer 3"}}
			}
		case "correlation_id":
			var correlation string
			if err := json.Unmarshal(value, &correlation); err != nil {
				return nil, &PlanInvalidError{Details: []string{"correlation_id: expected string"}}
			}
		}
	}
	accepted := make(map[string]struct{}, len(generationEnvelopeFields))
	for _, name := range generationEnvelopeFields {
		accepted[name] = struct{}{}
	}
	for field := range fields {
		if _, ok := accepted[field]; !ok {
			return nil, &PlanInvalidError{Details: []string{field + ": unknown field (accepted schema: " + strings.Join(generationEnvelopeFields, ", ") + ")"}}
		}
	}
	var env GenerationEnvelopeV2
	// The top-level key check above is deliberately only the first gate. The
	// strict decoder also rejects unknown keys inside nested plain structs and
	// inside the custom UnmarshalJSON blocks (output/audio/media_plan), so the
	// replay path applies the same contract as POST /api/script/generate.
	if err := decodeStrictJSON(raw, &env); err != nil {
		return nil, err
	}
	if err := env.Validate(); err != nil {
		return nil, err
	}
	return &env, nil
}
