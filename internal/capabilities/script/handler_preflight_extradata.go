package script

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// stockExtradataRemedy is the command an operator runs to turn an unmeasured or
// foreign stock file into an assembly-ready one. It is a constant because the
// refusal is only useful if it carries the fix, not just the diagnosis.
const stockExtradataRemedy = "re-indicizza il file con `admin ingest-stock-folder` (o `index-drive-clip`) così il bitstream viene misurato e normalizzato"

// stockExtradataProblems is the decoder-configuration verdict for ONE bound
// stock source, and it is a REFUSAL, not a warning.
//
// `concat -c copy` writes only the first segment's avcC, so a source whose bytes
// were never measured — or that carries a foreign encoder's parameter sets —
// becomes either a second encode at the end of the run or a late refusal in
// PUBLISHING_DOCUMENTS. Both are decided here, before TTS and before the render,
// naming the file and the command that fixes it (ticket
// audit-lean-20261207/05, criteria 3 and 5).
func stockExtradataProblems(source, extradataSHA256 string) []string {
	source = strings.TrimSpace(source)
	measured := strings.TrimSpace(extradataSHA256)
	switch {
	case measured == "":
		return []string{fmt.Sprintf(
			"%s: extradata_sha256 assente in catalogo — la compatibilità packet-copy non è misurata, quindi il final job ricodificherebbe o rifiuterebbe il file a fine run; %s",
			source, stockExtradataRemedy)}
	case !strings.EqualFold(measured, media.CanonicalVideoExtradataSHA256):
		return []string{fmt.Sprintf(
			"%s: extradata codec incompatibile con VELOX_ASSEMBLY_READY_V1: %s (richiesto %s); %s",
			source, measured, media.CanonicalVideoExtradataSHA256, stockExtradataRemedy)}
	}
	return nil
}
