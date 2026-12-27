package payloadcheck

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/animreg"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// phraseMotionFamilyErrors fails a new submission when it requests a phrase
// motion family that has no selectable candidate in the certified registry.
// The semantic compiler used to discover this only after script, TTS and
// subtitle spend (TR-12); no second hand-maintained family list is introduced.
func phraseMotionFamilyErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
	family := strings.TrimSpace(item.PhraseMotionFamily)
	if family == "" {
		return nil
	}
	for _, group := range []string{"phrase.documentary", "phrase.long", "phrase.all"} {
		if len(animreg.AnimationCandidatesForFamily(group, family)) > 0 {
			return nil
		}
	}
	return []string{fmt.Sprintf("%s: PHRASE_MOTION_FAMILY_EMPTY: family %q has no selectable candidate in the certified animation registry", ref, family)}
}
