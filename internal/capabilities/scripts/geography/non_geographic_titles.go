package geography

import (
	"regexp"
	"strings"
)

// knownNonGeographicTitleRE contains curated, multiword Italian programme
// titles that have appeared as false GPEs in the source pipeline. The policy
// is occurrence based: it protects only the exact text span of the title, not
// the constituent words elsewhere in the narration.
var knownNonGeographicTitleRE = regexp.MustCompile(`(?i)\bUomini\s+e\s+donne\b|\bC['’]è\s+posta\s+per\s+te\b`)
var knownAmiciTitleRE = regexp.MustCompile(`(?i)\b(?:programma|talent(?:\s+show)?|reality)\s+(Amici)\b|\b(Amici\s+di\s+Maria\s+De\s+Filippi)\b`)

func knownNonGeographicTitleRanges(text, language string) [][2]int {
	if !strings.EqualFold(languageSubtag(language), "it") || strings.TrimSpace(text) == "" {
		return nil
	}
	indices := knownNonGeographicTitleRE.FindAllStringIndex(text, -1)
	ranges := make([][2]int, 0, len(indices))
	for _, index := range indices {
		ranges = append(ranges, [2]int{index[0], index[1]})
	}
	// “Amici” is also a plausible proper name. Protect it only when the source
	// carries a programme cue or the full programme title, so an independent
	// geographic use is still eligible for lookup.
	for _, match := range knownAmiciTitleRE.FindAllStringSubmatchIndex(text, -1) {
		for group := 2; group+1 < len(match); group += 2 {
			if match[group] >= 0 && match[group+1] > match[group] {
				ranges = append(ranges, [2]int{match[group], match[group+1]})
			}
		}
	}
	return ranges
}

func spanInsideKnownNonGeographicTitle(text string, start, end int, language string) bool {
	if start < 0 || end <= start || end > len(text) {
		return false
	}
	for _, title := range knownNonGeographicTitleRanges(text, language) {
		if start >= title[0] && end <= title[1] {
			return true
		}
	}
	return false
}

// entityOccursOnlyWithinKnownNonGeographicTitle protects an annotation only
// when every exact source occurrence is inside a recognized title. A second,
// independent geographic use of the same surface remains eligible.
func entityOccursOnlyWithinKnownNonGeographicTitle(text, name, language string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	ranges := knownNonGeographicTitleRanges(text, language)
	if len(ranges) == 0 {
		return false
	}
	foldedText, foldedName := strings.ToLower(text), strings.ToLower(name)
	found := false
	for offset := 0; offset <= len(foldedText)-len(foldedName); {
		index := strings.Index(foldedText[offset:], foldedName)
		if index < 0 {
			break
		}
		start, end := offset+index, offset+index+len(foldedName)
		// Require token boundaries so a title fragment cannot match a larger
		// proper name that merely contains the same letters.
		leftOK := start == 0 || !isTitleWordByte(foldedText[start-1])
		rightOK := end == len(foldedText) || !isTitleWordByte(foldedText[end])
		if leftOK && rightOK {
			found = true
			inside := false
			for _, title := range ranges {
				if start >= title[0] && end <= title[1] {
					inside = true
					break
				}
			}
			if !inside {
				return false
			}
		}
		offset = start + 1
	}
	return found
}

func isTitleWordByte(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= '0' && value <= '9'
}
