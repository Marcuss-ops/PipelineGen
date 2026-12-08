package script

// clip_media_reachability.go — the one owner of "can this bound clip actually
// be resolved to bytes?", shared by POST /api/script/preflight and the
// cmd/velox Stage 0 gate.
//
// Why (2026-11-26, OVL-06): the preflight answered a missing clip with the
// single line "asset non trovato nel catalogo", and the scene-text resolver
// masked its own failure behind "clip X has no Drive link". Neither told an
// operator whether the media was missing locally (rehydratable from Drive) or
// whether the clip had no Drive copy at all (not rehydratable), and neither
// named the path the resolver expects. The verdict below is pure: it reads the
// catalog facts and returns fatal problems plus non-fatal warnings, so the
// server route and the CLI cannot disagree about which of the two cases they
// are looking at.

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// ClipMediaReachability is the physical-location slice of one catalog asset.
//
// HasLocalFile / HasDriveFile come from the location projection (the catalog's
// own answer about the bytes on disk / in Drive); LocalPath and DriveLink come
// from the asset metadata and are what the resolver actually uses.
type ClipMediaReachability struct {
	ClipID       string
	LocalPath    string
	DriveLink    string
	HasLocalFile bool
	HasDriveFile bool
	// ObjectStoreSHA256 is the immutable content address of a durable object
	// store location. The final-job publisher verifies its physical presence and
	// byte size with HEAD before emitting the signed worker reference.
	ObjectStoreSHA256 string
	HasObjectStore    bool
}

// ClipMediaProblems returns the fatal reachability problems for one clip.
//
// A clip with no resolvable local media AND no Drive copy can never render:
// the scene-text resolver needs the local binary (or a Drive-only reference
// when the segment allows it), so the run would fail minutes later. That case
// is fatal and names the path the resolver expects.
//
// A clip whose local media is missing but which resolves to a Drive copy is
// NOT a failure and NOT a warning: clip materialization supports the Drive
// lane, so a resolved Drive location is a usable location. The preflight only
// speaks up when neither lane is usable — either a Drive row that has no
// usable link at all (rehydration needed) or no location whatsoever (the clip
// cannot render). This is what removed the Gratteri r7 false positives.
func ClipMediaProblems(f ClipMediaReachability) (problems, warnings []string) {
	localPath := strings.TrimSpace(f.LocalPath)
	if f.HasLocalFile && localPath != "" {
		return nil, nil
	}
	if strings.TrimSpace(f.DriveLink) != "" {
		return nil, nil
	}
	if f.HasObjectStore && isSHA256(f.ObjectStoreSHA256) {
		return nil, nil
	}

	var reason string
	switch {
	case localPath == "" && f.HasLocalFile:
		reason = "local_path non registrato nel catalogo (la location locale esiste)"
	case localPath == "":
		reason = "local_path non registrato nel catalogo"
	default:
		reason = "atteso " + localPath + " (file assente o illeggibile)"
	}

	if f.HasDriveFile {
		warnings = append(warnings, fmt.Sprintf(
			"%s: media locale non risolvibile — %s; copia Drive registrata ma senza drive_link (drive_file_id presente): reidratare il link prima del render",
			f.ClipID, reason))
	} else {
		problems = append(problems, fmt.Sprintf(
			"%s: media locale non risolvibile — %s; nessun drive_link né drive_file_id nel catalogo: il clip non è reidratabile",
			f.ClipID, reason))
	}
	return problems, warnings
}

func isSHA256(raw string) bool {
	raw = strings.TrimSpace(raw)
	if len(raw) != 64 {
		return false
	}
	_, err := hex.DecodeString(raw)
	return err == nil
}
