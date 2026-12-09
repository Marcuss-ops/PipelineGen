package media

import (
	"strings"
	"testing"
)

// TestCanonicalVideoProfileRevisionIsPinned ties the human-readable encoder
// lane revision to the contract it claims to name. The revision is part of the
// fragment work identity, so changing it must never silently describe a
// different level, GOP or bitstream identity.
func TestCanonicalVideoProfileRevisionIsPinned(t *testing.T) {
	contract := DefaultAssemblyMediaContract()
	if CanonicalVideoProfileRevision != "velox-avc1-high40-ref1-bt709-v1" {
		t.Fatalf("canonical profile revision = %q", CanonicalVideoProfileRevision)
	}
	if contract.ID != AssemblyMediaContractID || contract.VideoLevel != "4.0" ||
		contract.KeyframeInterval != 48 || contract.BFrames != 0 || !contract.ClosedGOP ||
		contract.VideoExtradataSHA256 != CanonicalVideoExtradataSHA256 {
		t.Fatalf("revision %q no longer names the High 4.0 / refs 1 / GOP 48 contract", CanonicalVideoProfileRevision)
	}
}

// TestCertifiedVideoIdentitiesAreClosedAndPaired pins the second identity as a
// closed registry, not a wildcard: both hashes are 64 lowercase hex, they are
// distinct, each carries its own encoder revision, and nothing else is
// certified. Every source-facing gate asks this registry, so a typo or a
// driver-specific hash cannot enter one gate and miss another.
func TestCertifiedVideoIdentitiesAreClosedAndPaired(t *testing.T) {
	identities := CertifiedVideoBitstreamIdentities()
	if len(identities) != 2 {
		t.Fatalf("certified identities = %d, want the canonical and NVENC lanes", len(identities))
	}
	seen := make(map[string]bool, len(identities))
	for _, identity := range identities {
		if len(identity.ExtradataSHA256) != 64 || strings.ToLower(identity.ExtradataSHA256) != identity.ExtradataSHA256 {
			t.Fatalf("certified hash %q is not 64 lowercase hex", identity.ExtradataSHA256)
		}
		if seen[identity.ExtradataSHA256] {
			t.Fatalf("duplicate certified hash %s", identity.ExtradataSHA256)
		}
		seen[identity.ExtradataSHA256] = true
		if identity.EncoderRevision == "" {
			t.Fatalf("certified hash %s has no encoder revision", identity.ExtradataSHA256)
		}
		resolved, ok := CertifiedVideoIdentityFor(strings.ToUpper(identity.ExtradataSHA256) + "\n")
		if !ok || resolved != identity {
			t.Fatalf("CertifiedVideoIdentityFor(%s) = %+v/%v, want the registered lane", identity.ExtradataSHA256, resolved, ok)
		}
	}
	if !IsCertifiedVideoExtradata(NVENCVideoExtradataSHA256) || !IsCertifiedVideoExtradata(CanonicalVideoExtradataSHA256) {
		t.Fatal("both certified hashes must be accepted")
	}
	if IsCertifiedVideoExtradata("0556bdf2"+strings.Repeat("0", 56)) || IsCertifiedVideoExtradata("") {
		t.Fatal("the registry must not accept foreign or empty avcC values")
	}
	if NVENCVideoProfileRevision == CanonicalVideoProfileRevision {
		t.Fatal("the NVENC lane must not share the canonical lane revision")
	}
}

// TestCertifiedNVENCContractValidates proves the second identity is a complete
// assembly contract value, not only a preflight exception: an assembly contract
// that names the NVENC bytes satisfies ValidateExact, while a third hash is
// still refused.
func TestCertifiedNVENCContractValidates(t *testing.T) {
	contract := DefaultAssemblyMediaContract()
	contract.VideoExtradataSHA256 = NVENCVideoExtradataSHA256
	if err := contract.ValidateExact(); err != nil {
		t.Fatalf("NVENC assembly contract rejected: %v", err)
	}
	contract.VideoExtradataSHA256 = "0556bdf2" + strings.Repeat("0", 56)
	if err := contract.ValidateExact(); err == nil {
		t.Fatal("a non-certified avcC must not validate as an assembly contract")
	}
}

// TestV2ContractIsSatisfiableByTheCertifiedLane pins the coherence the old V2
// declaration broke: it asked for H.264 level 4.1 while the one certified
// decoder configuration (and therefore the SPS level) is High 4.0, so no
// artifact of the canonical lane could ever satisfy the contract it was
// rendered against.
func TestV2ContractIsSatisfiableByTheCertifiedLane(t *testing.T) {
	contract := DefaultAssemblyMediaContractV2()
	if contract.VideoLevel != CanonicalVideoCodecLevel {
		t.Fatalf("V2 level = %q, want the level the certified avcC carries (%q)", contract.VideoLevel, CanonicalVideoCodecLevel)
	}
	if contract.VideoExtradataSHA256 != CanonicalVideoExtradataSHA256 {
		t.Fatalf("V2 extradata = %q, want the canonical identity", contract.VideoExtradataSHA256)
	}
	if err := contract.ValidateExact(); err != nil {
		t.Fatalf("V2 contract is not satisfiable by the canonical lane: %v", err)
	}
	level41 := DefaultAssemblyMediaContractV2()
	level41.VideoLevel = "4.1"
	if err := level41.ValidateExact(); err == nil {
		t.Fatal("a contract declaring a level the certified bytes do not carry must fail closed")
	}
}

// TestCanonicalFragmentsJoinAndDecode is the Producer-side junction
// certification: two independently encoded fragments must carry the exact same
// avcC, their packet-copy join must keep the exact frame count, and decoding
// across the join must not report an error. The drifted fragment is refused by
// the same gate that guards publication, so it can never reach the muxer.
