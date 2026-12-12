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

// stockExtradataVerdict is the decoder-configuration verdict for ONE bound
// stock source. It separates two facts that a single boolean used to collapse:
//
//   - the row was never measured (`extradata_sha256` empty): the clip is
//     resolved and certified, but packet-copy compatibility is unknown. This is
//     a WARNING, because the final job probes and certifies the bytes before
//     assembly and fails closed on a foreign configuration. Refusing here would
//     turn a concrete, playable clip into a dead payload — the belt must not
//     become a straitjacket.
//   - the row WAS measured and carries a foreign configuration: a REFUSAL. The
//     run would certainly re-encode or die late, so there is no point starting
//     it. The remedy is named (ticket audit-lean-20261207/archive/05, criteria
//     3 and 5).
//
// The POOL gate is deliberately not relaxed: the Master picks a pool file at
// random, so one unmeasured member is still a refusal (stock_gate.go).
func stockExtradataVerdict(source, extradataSHA256 string) (problems, warnings []string) {
	source = strings.TrimSpace(source)
	measured := strings.TrimSpace(extradataSHA256)
	switch {
	case measured == "":
		return nil, []string{fmt.Sprintf(
			"%s: extradata_sha256 assente in catalogo — la compatibilità packet-copy non è misurata; il final job certifica i byte prima dell'assembly e li rifiuta se non sono canonici. %s",
			source, stockExtradataRemedy)}
	case !media.IsCertifiedVideoExtradata(measured):
		// A measured foreign avcC is refused, but "foreign" now means outside a
		// closed two-lane set: the canonical libx264 record and the measured
		// fixed-GOP NVENC record. Both are assembly sources; the handoff
		// negotiator refuses a mixed plan, so accepting the second lane here
		// cannot silently join two decoder configurations.
		return []string{fmt.Sprintf(
			"%s: extradata codec incompatibile con VELOX_ASSEMBLY_READY_V1: %s (certificati: %s); %s",
			source, measured, media.CertifiedVideoExtradataShortList(), stockExtradataRemedy)}, nil
	}
	return nil, nil
}
