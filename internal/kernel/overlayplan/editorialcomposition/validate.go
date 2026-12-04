package editorialcomposition

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	yearPattern  = regexp.MustCompile(`^\d{3,4}$`)
	isoPattern   = regexp.MustCompile(`^\d{4}-\d{2}(-\d{2})?$`)
	hex64Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Validate runs every contract rule and returns the first rejection. The
// catalog is required: a composition whose motions cannot be resolved is not
// admissible, so a missing catalog fails closed instead of skipping the check.
type validator struct {
	composition   *Composition
	catalog       *Catalog
	memberIDs     map[string]struct{}
	memberKinds   map[string]string
	linkOrders    map[string]map[int]string
	persistentIDs map[string]struct{}
	dateMembers   int
	dateAttached  bool
}

func (v *validator) fail(code, path, detail string) error {
	return &Error{Code: code, Path: path, Detail: detail}
}

func ValidateChapterPolicy(chapter *Chapter) error {
	if chapter == nil {
		return nil
	}
	v := &validator{composition: &Composition{Chapter: chapter}}
	return v.validateChapter()
}

func (v *validator) validateChapter() error {
	chapter := v.composition.Chapter
	if chapter == nil {
		return nil
	}
	switch chapter.StyleFamily {
	case "", StyleDocumentary, StyleEditorialMinimal:
	default:
		return v.fail(CodeChapterStyleUnsupported, "chapter.style_family", chapter.StyleFamily)
	}
	switch chapter.Mode {
	case ChapterOff:
		if len(chapter.Titles) > 0 {
			return v.fail(CodeChapterTitlesUnexpected, "chapter.titles", chapter.Mode)
		}
		return nil
	case ChapterAuto:
		if chapter.Grounding != GroundingTranscript {
			return v.fail(CodeChapterGroundingInvalid, "chapter.grounding", chapter.Grounding)
		}
	case ChapterExplicit:
		if chapter.Grounding != GroundingAuthored {
			return v.fail(CodeChapterGroundingInvalid, "chapter.grounding", chapter.Grounding)
		}
	case ChapterChapterOnly:
		if len(v.composition.Members) > 0 {
			return v.fail(CodeChapterOnlyHasMembers, "members", fmt.Sprintf("%d members", len(v.composition.Members)))
		}
		if chapter.Grounding != GroundingAuthored && chapter.Grounding != GroundingTranscript {
			return v.fail(CodeChapterGroundingInvalid, "chapter.grounding", chapter.Grounding)
		}
	default:
		return v.fail(CodeChapterModeInvalid, "chapter.mode", chapter.Mode)
	}
	if chapter.DurationMS <= 0 {
		return v.fail(CodeChapterDurationInvalid, "chapter.duration_ms", fmt.Sprintf("%d", chapter.DurationMS))
	}
	if chapter.Grounding == GroundingAuthored {
		if len(chapter.Titles) == 0 {
			return v.fail(CodeChapterTitlesMissing, "chapter.titles", "")
		}
	} else if len(chapter.Titles) > 0 {
		return v.fail(CodeChapterTitlesUnexpected, "chapter.titles", "transcript grounding picks the title")
	}
	numbers := make(map[int]struct{}, len(chapter.Titles))
	for index, title := range chapter.Titles {
		titlePath := fmt.Sprintf("chapter.titles[%d]", index)
		if strings.TrimSpace(title.SceneID) == "" {
			return v.fail(CodeChapterTitleInvalid, titlePath+".scene_id", "")
		}
		if strings.TrimSpace(title.Title) == "" {
			return v.fail(CodeChapterTitleInvalid, titlePath+".title", "")
		}
		if title.ChapterNumber < 1 {
			return v.fail(CodeChapterTitleInvalid, titlePath+".chapter_number", fmt.Sprintf("%d", title.ChapterNumber))
		}
		if _, duplicate := numbers[title.ChapterNumber]; duplicate {
			return v.fail(CodeChapterTitleInvalid, titlePath+".chapter_number", fmt.Sprintf("%d", title.ChapterNumber))
		}
		numbers[title.ChapterNumber] = struct{}{}
	}
	return nil
}
