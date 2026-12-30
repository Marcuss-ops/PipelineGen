package mediaregistry

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// EditorialBackgroundAsset is the canonical identity and editorial metadata
// for a curated video background plate.
//
// Backgrounds are editorial assets exactly like BGM and SFX: they are selected
// by a stable alias, bound to one Drive identity, and consumed by the renderer.
// This registry is therefore the single owner of the alias -> Drive mapping.
// RenderingGen's assets/backgrounds/manifest.json is a PROJECTION of this
// catalog (the same role ops/jobs/bgm_catalog.json plays for the audio
// catalog); it must never become a second source of truth.
type EditorialBackgroundAsset struct {
	// ID is the stable public alias and the media-registry asset id.
	ID string
	// DriveFileID is the original supplied Drive identity. It is the only
	// link back to the source bytes.
	DriveFileID string `json:"-"`
	// Filename is the normalized local filename (video-only, no audio).
	Filename string
	// SHA256 is the certified content address of the normalized bytes.
	SHA256 string
	// MediaType is the container media type of the plate.
	MediaType string
	// Role is the editorial role of the plate (soft-light, etc.).
	Role string
}

// Background plate contract dimensions. They are invariants of the normalized
// fixture set, not per-job options: a plate with a different canvas, frame
// rate, duration or audio layout would silently change the master timeline.
const (
	// EditorialBackgroundContract is the published contract the RenderingGen
	// VIDEO_BACKGROUND template consumes.
	EditorialBackgroundContract = "video-background-v1"

	EditorialBackgroundWidth        = 1920
	EditorialBackgroundHeight       = 1080
	EditorialBackgroundFPS          = 30
	EditorialBackgroundDurationSecs = 15
	// EditorialBackgroundAudioStreams is always zero: the plates are normalized
	// with `-an` so they cannot double the master voiceover/BGM audio.
	EditorialBackgroundAudioStreams = 0
)

var editorialBackgroundAssets = []EditorialBackgroundAsset{
	{ID: "drive-background-01", DriveFileID: "16j67if3LUqMeVVSpOjPd5rD0cPwn9l0A", Filename: "drive-background-01.mp4", SHA256: "0dffb796fbb3137ba4949facfa01b6cb7bca1a7a375600df2da4eb1258df74c5", MediaType: "video/mp4", Role: "soft-light"},
	{ID: "drive-background-02", DriveFileID: "1uMfjYjcmbbfv0fkYfvqSO9kIvNSK_XEX", Filename: "drive-background-02.mp4", SHA256: "bbd836c7b78afff663c9eee3e4ee0da63483824cbaff84c014a6455f1533971b", MediaType: "video/mp4", Role: "soft-light"},
	{ID: "drive-background-03", DriveFileID: "1s_BK1pnUVwQrzJHRs9_WyuuuPxoJiZpJ", Filename: "drive-background-03.mp4", SHA256: "9636b10ef18489986d09190ab35dd5b46267ce45d6e8de5a17558645174c32d8", MediaType: "video/mp4", Role: "soft-light"},
	{ID: "drive-background-04", DriveFileID: "1fyOTMeb7pP1MuWfAO8o2w1p6aQedt0lE", Filename: "drive-background-04.mp4", SHA256: "abdbeab67299efcb482cbc152e4503f1128109fd895c2e8aef87381a997f2201", MediaType: "video/mp4", Role: "soft-light"},
	{ID: "drive-background-05", DriveFileID: "1_zY3WNxbkDfIUA0692ZPexpqRXq55oHG", Filename: "drive-background-05.mp4", SHA256: "0dffb796fbb3137ba4949facfa01b6cb7bca1a7a375600df2da4eb1258df74c5", MediaType: "video/mp4", Role: "soft-light"},
	{ID: "drive-background-06", DriveFileID: "1bwq06sbP845PQB4t59pPoAJSZ3vs-ej2", Filename: "drive-background-06.mp4", SHA256: "768c962ceab221caf7f7d5f20bf3d98056998615817a1ebd7c6f7b12a0d12476", MediaType: "video/mp4", Role: "soft-light"},
	{ID: "drive-background-boxe", DriveFileID: "1_w4IIqCn7z4zG2U_RsG85c0clyhb-otW", Filename: "background-boxe.mp4", SHA256: "c5ccaa3a024059a081923ffc25786642b8ed597e6d25ba3ac7cca92e896fbcba", MediaType: "video/mp4", Role: "channel-boxe"},
	{ID: "drive-background-music", DriveFileID: "1uTRyOi12d3J55f_XxGOCArnx2on2otDZ", Filename: "background-music.mp4", SHA256: "bbdc74d29cd0bcf0e439c20ddcfba97902e2cb81b382ccd0687853dd26808990", MediaType: "video/mp4", Role: "channel-music"},
	{ID: "drive-background-wwe", DriveFileID: "1ykYsbTjBEyynwy12jy_d_-XQqawwgKCw", Filename: "background-wwe.mp4", SHA256: "193626b148a92da7764a21f61898dbd609009ae62ee8a5112bd21a2987070c5a", MediaType: "video/mp4", Role: "channel-wwe"},
	{ID: "drive-background-discovery", DriveFileID: "1q6MKUZAHL1CjME2kGotK6sKacH94ViIh", Filename: "background-discovery.mp4", SHA256: "4e6e3b9c9e3d72852841e3d07009347ce905d3f6445ca3ef6eaf6927a51bb93c", MediaType: "video/mp4", Role: "channel-discovery"},
	{ID: "drive-background-boxe-v2", DriveFileID: "16IOlpLp4BlERuaE_jYBplblfTyGWuA_d", Filename: "background-boxe-v2.mp4", SHA256: "9fa4486b019542ca1638186194e66b9cdb89efb6417ee567dd421abd42ec867d", MediaType: "video/mp4", Role: "channel-boxe"},
	{ID: "drive-background-crime-v2", DriveFileID: "1SbgS8j0zsEGQvV5f6rv-0O0InealS15G", Filename: "background-crime-v2.mp4", SHA256: "009b1e4019c652d138135d7986e40606b956fc7c833db3d5ed03b8579cc3c022", MediaType: "video/mp4", Role: "channel-crime"},
	{ID: "drive-background-discovery-v2", DriveFileID: "1jyotC-cavH280bnL1dZSzbhVIGIe203W", Filename: "background-discovery-v2.mp4", SHA256: "7b44c7d6ffdacca686df72f96dd36ce5db48902c2182bdf7d47d9a0cbf21bc42", MediaType: "video/mp4", Role: "channel-discovery"},
	{ID: "drive-background-pop", DriveFileID: "1R5hfzGGcujLwaZUv1iwpftlUnNqlP2Ig", Filename: "background-pop.mp4", SHA256: "2baa0907522c9bb7248fc6616fd6d2cb8cfbb4a8bbc5e4cdea8bf4cfe928672f", MediaType: "video/mp4", Role: "channel-pop"},
	{ID: "drive-background-rap-americano", DriveFileID: "1w0Q55n7l1RfsjWqZv8S8WSJSZjvKne7n", Filename: "background-rap-americano.mp4", SHA256: "021b9dbc68cd3dad78f2c6e3ee4160a24a8b784645888a7a198aa0a73815591a", MediaType: "video/mp4", Role: "channel-rap-americano"},
	{ID: "drive-background-vecchie-celebrity", DriveFileID: "1a5LMQDo361AFuJBWUBTjMbf_NR9RvJZE", Filename: "background-vecchie-celebrity.mp4", SHA256: "79b93e03ef5abf106eb9831f872b4a6fed93f1228b4bdb9fd0116ece94affcbf", MediaType: "video/mp4", Role: "channel-vecchie-celebrity"},
	{ID: "drive-background-gossip-totti", DriveFileID: "1rO3UujLrnRUIEF8JdjI8Xm4BRYYGvBl6", Filename: "gossip-background-normalized.mp4", SHA256: "4eab4e4f8036dc1097a95606ef77c608d811e3121c5c87f838e65d7528f27ebb", MediaType: "video/mp4", Role: "channel-gossip-totti"},
}

// EditorialBackgroundAssets returns a defensive copy so a caller cannot mutate
// the canonical registry.
func EditorialBackgroundAssets() []EditorialBackgroundAsset {
	out := make([]EditorialBackgroundAsset, len(editorialBackgroundAssets))
	copy(out, editorialBackgroundAssets)
	return out
}

// EditorialBackgroundIDs returns the stable public aliases in declaration
// order. It is the canonical pool a selection policy may choose from.
func EditorialBackgroundIDs() []string {
	out := make([]string, len(editorialBackgroundAssets))
	for i, asset := range editorialBackgroundAssets {
		out[i] = asset.ID
	}
	return out
}

// EditorialBackgroundIdentities returns the stable alias -> Drive identity map.
// LookupEditorialBackground resolves a public alias to its canonical asset.
// Matching is case-insensitive and whitespace-tolerant, consistent with the
// audio alias resolution.
func LookupEditorialBackground(id string) (EditorialBackgroundAsset, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, asset := range editorialBackgroundAssets {
		if asset.ID == id {
			return asset, true
		}
	}
	return EditorialBackgroundAsset{}, false
}

// ResolveEditorialBackgroundReference accepts both canonical asset ids and
// the short channel labels used in human-authored payloads. The returned id is
// always a registry-owned alias, so the renderer still resolves one verified
// asset identity and never guesses from a filename.
func ResolveEditorialBackgroundReference(reference string) (EditorialBackgroundAsset, bool) {
	ref := strings.ToLower(strings.TrimSpace(reference))
	ref = strings.ReplaceAll(ref, "_", "-")
	ref = strings.Join(strings.Fields(strings.ReplaceAll(ref, ":", " ")), " ")
	ref = strings.TrimSpace(strings.TrimPrefix(ref, "background "))
	ref = strings.TrimSpace(strings.TrimPrefix(ref, "background-"))
	if id, ok := map[string]string{
		"boxe":              "drive-background-boxe",
		"boxing":            "drive-background-boxe",
		"sport":             "drive-background-boxe",
		"sports":            "drive-background-boxe",
		"music":             "drive-background-music",
		"rap":               "drive-background-music",
		"wwe":               "drive-background-wwe",
		"wrestling":         "drive-background-wwe",
		"discovery":         "drive-background-discovery",
		"documentary":       "drive-background-discovery",
		"pop":               "drive-background-pop",
		"rap-americano":     "drive-background-rap-americano",
		"vecchie-celebrity": "drive-background-vecchie-celebrity",
		"gossip-totti":      "drive-background-gossip-totti",
		"crime-v2":          "drive-background-crime-v2",
		"boxe-v2":           "drive-background-boxe-v2",
		"discovery-v2":      "drive-background-discovery-v2",
	}[ref]; ok {
		return LookupEditorialBackground(id)
	}
	return LookupEditorialBackground(reference)
}

// ValidateEditorialBackgroundIdentity checks that a registered asset which
// claims a canonical plate id actually carries the certified plate bytes.
//
// The registered SHA-256 is the hash of the NORMALIZED, video-only bytes.
// The original supplied Drive file is a different artifact: it carries an ACC
// audio stream, and registering it under a plate id would put a second audio
// source under the master voiceover/BGM. A mismatch is therefore a hard
// failure, never a warning. An asset id that is not a canonical plate is not
// this function's business and is accepted unchanged (the legacy `classic1`
// plate, for example, is deliberately outside the curated set).
func ValidateEditorialBackgroundIdentity(assetID, sha256 string) error {
	asset, ok := LookupEditorialBackground(assetID)
	if !ok {
		return nil
	}
	got := strings.ToLower(strings.TrimSpace(sha256))
	if got != asset.SHA256 {
		return fmt.Errorf("background %q is registered with content hash %q, want the certified normalized plate hash %q (the original Drive file carries audio and must not be used)", asset.ID, sha256, asset.SHA256)
	}
	return nil
}

// ValidateEditorialBackgroundCatalog protects the identity invariant of the
// background registry: every plate must carry one alias, one Drive identity,
// one certified content hash and the normalized contract dimensions.
//
// Note that a SHA256 is NOT required to be unique. drive-background-01 and
// drive-background-05 are deliberately checked in as the same bytes (01 is a
// symlink to 05 in the fixture tree), so uniqueness of the content address
// would reject a valid fixture set. Uniqueness is enforced on the alias and on
// the Drive identity, which is what an asset-selection bug can actually
// confuse.
func ValidateEditorialBackgroundCatalog() error {
	if len(editorialBackgroundAssets) == 0 {
		return fmt.Errorf("editorial background catalog: no assets declared")
	}
	ids := make(map[string]struct{}, len(editorialBackgroundAssets))
	identities := make(map[string]string, len(editorialBackgroundAssets))
	for _, asset := range editorialBackgroundAssets {
		if strings.TrimSpace(asset.ID) == "" || strings.TrimSpace(asset.DriveFileID) == "" {
			return fmt.Errorf("editorial background catalog: id and Drive identity are required")
		}
		if _, exists := ids[asset.ID]; exists {
			return fmt.Errorf("editorial background catalog: duplicate id %q", asset.ID)
		}
		ids[asset.ID] = struct{}{}
		if previous, exists := identities[asset.DriveFileID]; exists && previous != asset.ID {
			return fmt.Errorf("editorial background catalog: Drive identity %q is shared by %q and %q", asset.DriveFileID, previous, asset.ID)
		}
		identities[asset.DriveFileID] = asset.ID
		if !digest.IsSHA256(asset.SHA256) || strings.ToLower(asset.SHA256) != asset.SHA256 {
			return fmt.Errorf("editorial background catalog: %s sha256 %q must be a %d-character lowercase hex digest", asset.ID, asset.SHA256, 64)
		}
		if asset.MediaType != "video/mp4" {
			return fmt.Errorf("editorial background catalog: %s media_type %q violates the video/mp4 contract", asset.ID, asset.MediaType)
		}
		if !strings.HasSuffix(asset.Filename, ".mp4") {
			return fmt.Errorf("editorial background catalog: %s filename %q violates the video/mp4 contract", asset.ID, asset.Filename)
		}
	}
	return nil
}
