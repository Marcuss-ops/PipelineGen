package media

import "strings"

// VideoBitstreamIdentity is one decoder configuration this pipeline certifies
// for packet-copy assembly, together with the encoder lane that produces it.
//
// The identity is the exact avcC (SPS/PPS + VUI) SHA-256, not the nominal
// profile: two High 4.0 streams can carry different parameter sets, and a
// `concat -c copy` writes only the first input's record. The revision is the
// human-readable lane that must accompany the hash in a render certificate, so
// two artifacts cannot be conflated because one of their facts matches.
type VideoBitstreamIdentity struct {
	// ExtradataSHA256 is the lowercase SHA-256 of the avcC payload.
	ExtradataSHA256 string
	// EncoderRevision names the encoder lane behind the hash.
	EncoderRevision string
	// Label is the operator-facing name of the lane.
	Label string
}

// certifiedVideoIdentities is the closed set of certified decoder
// configurations. Adding a lane here is a contract change: every gate that
// accepts a source asks IsCertifiedVideoExtradata, and the recertification
// package in docs/tickets/perf-garlasco-longform-20261209/ records the
// measurements and the end-to-end proof required before a hash is added.
//
// The order is stable: the canonical libx264 lane first, so messages read
// "canonical or NVENC" in the order an operator expects.
var certifiedVideoIdentities = [...]VideoBitstreamIdentity{
	{
		ExtradataSHA256: CanonicalVideoExtradataSHA256,
		EncoderRevision: CanonicalVideoProfileRevision,
		Label:           "libx264",
	},
	{
		ExtradataSHA256: NVENCVideoExtradataSHA256,
		EncoderRevision: NVENCVideoProfileRevision,
		Label:           "h264_nvenc fixed-GOP",
	},
}

// CertifiedVideoBitstreamIdentities returns a copy of the closed identity set.
// The copy keeps a caller from mutating the authority.
func CertifiedVideoBitstreamIdentities() []VideoBitstreamIdentity {
	out := make([]VideoBitstreamIdentity, len(certifiedVideoIdentities))
	copy(out, certifiedVideoIdentities[:])
	return out
}

// CertifiedVideoIdentityFor resolves an avcC hash to its certified lane.
// Surrounding whitespace and hex case are ignored because the hash crosses
// ffprobe JSON, SQL and certificates; anything not in the set is rejected.
func CertifiedVideoIdentityFor(extradata string) (VideoBitstreamIdentity, bool) {
	normalized := strings.ToLower(strings.TrimSpace(extradata))
	if normalized == "" {
		return VideoBitstreamIdentity{}, false
	}
	for _, identity := range certifiedVideoIdentities {
		if identity.ExtradataSHA256 == normalized {
			return identity, true
		}
	}
	return VideoBitstreamIdentity{}, false
}

// IsCertifiedVideoExtradata reports whether a SOURCE may carry this decoder
// configuration. It is the one predicate the assembly-ready facts, the stock
// preflight, the render publisher and the inventory ask, so admitting a lane
// cannot drift between them.
//
// It deliberately answers about sources, not about encoder output: a gate that
// certifies bytes this pipeline just encoded with libx264 must keep comparing
// against CanonicalVideoExtradataSHA256, because that encoder can only emit
// that record.
func IsCertifiedVideoExtradata(extradata string) bool {
	_, ok := CertifiedVideoIdentityFor(extradata)
	return ok
}

// CertifiedVideoExtradataList returns the certified hashes in stable order.
// Callers that build SQL or operator messages use it instead of restating the
// constants.
func CertifiedVideoExtradataList() []string {
	out := make([]string, 0, len(certifiedVideoIdentities))
	for _, identity := range certifiedVideoIdentities {
		out = append(out, identity.ExtradataSHA256)
	}
	return out
}

// CertifiedVideoExtradataShortList renders the certified hashes for an error
// message. It is not a wire format: only diagnostics use it.
func CertifiedVideoExtradataShortList() string {
	parts := make([]string, 0, len(certifiedVideoIdentities))
	for _, identity := range certifiedVideoIdentities {
		parts = append(parts, shortIdentity(identity.ExtradataSHA256)+" ("+identity.Label+")")
	}
	return strings.Join(parts, " or ")
}

func shortIdentity(hash string) string {
	if len(hash) <= 12 {
		return hash
	}
	return hash[:12] + "…"
}
