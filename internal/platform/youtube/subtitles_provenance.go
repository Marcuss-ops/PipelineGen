package youtube

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Subtitle provenance kinds (versioned sidecar next to the cached VTT).
const (
	SubtitleProvenanceManualOriginal    = "manual_original"
	SubtitleProvenanceManualTranslated  = "manual_translated"
	SubtitleProvenanceAutoOriginal      = "auto_original"
	SubtitleProvenanceAutoTranslated    = "auto_translated"
	SubtitleProvenanceAutoUnknown       = "auto_unknown"
	SubtitleProvenanceLegacyUnknown     = "legacy_unknown"
	SubtitleProvenanceUnknown           = "unknown"
	subtitleProvenanceRecordVersion     = 1
	subtitleProvenanceRecordVersionJSON = 1
)

type subtitleProvenanceRecord struct {
	Version        int    `json:"version"`
	VideoID        string `json:"video_id,omitempty"`
	TrackLanguage  string `json:"track_language"`
	AudioLanguage  string `json:"audio_language,omitempty"`
	SourceLanguage string `json:"source_language"`
	Kind           string `json:"kind"`
	IsOriginal     bool   `json:"is_original"`
	Provider       string `json:"provider"`
}

type ytdlpInfoSubset struct {
	Language          string                     `json:"language"`
	Subtitles         map[string]json.RawMessage `json:"subtitles"`
	AutomaticCaptions map[string]json.RawMessage `json:"automatic_captions"`
}

func normSubtitleProvLang(value string) string {
	return strings.ToLower(strings.TrimSpace(strings.ReplaceAll(value, "_", "-")))
}

// subtitleLanguageCompatible implements regional-variant matching:
// "it" matches "it", "it-IT", "it-CH"; "it-IT" matches "it" and "it-IT"
// but not "it-CH"; different primary subtags never match.
func subtitleLanguageCompatible(expected, actual string) bool {
	exp := normSubtitleProvLang(expected)
	act := normSubtitleProvLang(actual)
	if exp == "" || act == "" {
		return false
	}
	if exp == act {
		return true
	}
	eb, er, _ := strings.Cut(exp, "-")
	ab, ar, _ := strings.Cut(act, "-")
	if eb != ab {
		return false
	}
	if er == "" || ar == "" {
		return true
	}
	return er == ar
}

func filterCompatibleLangs(langs, explicit string) string {
	if strings.TrimSpace(explicit) == "" {
		return langs
	}
	var out []string
	for _, lang := range splitLangs(langs) {
		if subtitleLanguageCompatible(explicit, lang) {
			out = append(out, lang)
		}
	}
	if len(out) == 0 {
		return explicit
	}
	return strings.Join(out, ",")
}

func subtitleProvenancePath(vttPath string) string {
	return vttPath + ".provenance.json"
}

func loadSubtitleProvenance(vttPath string) (subtitleProvenanceRecord, bool) {
	raw, err := os.ReadFile(subtitleProvenancePath(vttPath))
	if err != nil {
		return subtitleProvenanceRecord{}, false
	}
	var rec subtitleProvenanceRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return subtitleProvenanceRecord{}, false
	}
	if rec.Version != subtitleProvenanceRecordVersion || rec.Kind == "" {
		return subtitleProvenanceRecord{}, false
	}
	return rec, true
}

func saveSubtitleProvenance(vttPath string, rec subtitleProvenanceRecord) error {
	rec.Version = subtitleProvenanceRecordVersion
	data, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := subtitleProvenancePath(vttPath)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readYTDLPInfo(cacheDir, videoID string) (*ytdlpInfoSubset, bool) {
	if cacheDir == "" || videoID == "" {
		return nil, false
	}
	raw, err := os.ReadFile(filepath.Join(cacheDir, videoID+".info.json"))
	if err != nil {
		return nil, false
	}
	var info ytdlpInfoSubset
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, false
	}
	return &info, true
}

func mapHasLanguage(m map[string]json.RawMessage, trackLang string) bool {
	for key := range m {
		if subtitleLanguageCompatible(trackLang, key) || subtitleLanguageCompatible(key, trackLang) {
			return true
		}
	}
	return false
}

func classifySubtitleProvenance(cacheDir, videoID, trackLang string, autoFallback bool) subtitleProvenanceRecord {
	rec := subtitleProvenanceRecord{
		VideoID:        videoID,
		TrackLanguage:  normSubtitleProvLang(trackLang),
		SourceLanguage: normSubtitleProvLang(trackLang),
		Kind:           SubtitleProvenanceLegacyUnknown,
		IsOriginal:     false,
		Provider:       "yt-dlp",
	}
	if autoFallback {
		rec.Kind = SubtitleProvenanceAutoUnknown
	}
	info, ok := readYTDLPInfo(cacheDir, videoID)
	if !ok {
		return rec
	}
	audio := normSubtitleProvLang(info.Language)
	rec.AudioLanguage = audio
	if mapHasLanguage(info.Subtitles, trackLang) {
		if audio != "" && !subtitleLanguageCompatible(audio, trackLang) {
			rec.Kind = SubtitleProvenanceManualTranslated
			rec.IsOriginal = false
			rec.SourceLanguage = audio
			return rec
		}
		rec.Kind = SubtitleProvenanceManualOriginal
		rec.IsOriginal = true
		rec.SourceLanguage = rec.TrackLanguage
		return rec
	}
	if mapHasLanguage(info.AutomaticCaptions, trackLang) {
		if audio != "" {
			if subtitleLanguageCompatible(audio, trackLang) || subtitleLanguageCompatible(trackLang, audio) {
				rec.Kind = SubtitleProvenanceAutoOriginal
				rec.IsOriginal = true
				rec.SourceLanguage = rec.TrackLanguage
				return rec
			}
			rec.Kind = SubtitleProvenanceAutoTranslated
			rec.IsOriginal = false
			rec.SourceLanguage = audio
			return rec
		}
		rec.Kind = SubtitleProvenanceAutoUnknown
		rec.IsOriginal = false
		rec.SourceLanguage = ""
		return rec
	}
	rec.Kind = SubtitleProvenanceUnknown
	rec.IsOriginal = false
	rec.SourceLanguage = rec.TrackLanguage
	return rec
}

func resolveSubtitleProvenance(cacheDir, videoID, vttPath, trackLang string, autoFallback bool) subtitleProvenanceRecord {
	if rec, ok := loadSubtitleProvenance(vttPath); ok {
		return rec
	}
	rec := classifySubtitleProvenance(cacheDir, videoID, trackLang, autoFallback)
	if rec.Kind != SubtitleProvenanceLegacyUnknown && rec.Kind != SubtitleProvenanceUnknown &&
		rec.Kind != SubtitleProvenanceAutoUnknown {
		_ = saveSubtitleProvenance(vttPath, rec)
	} else if _, ok := readYTDLPInfo(cacheDir, videoID); ok {
		_ = saveSubtitleProvenance(vttPath, rec)
	}
	return rec
}
