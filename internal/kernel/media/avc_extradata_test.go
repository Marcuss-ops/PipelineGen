package media

import (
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
