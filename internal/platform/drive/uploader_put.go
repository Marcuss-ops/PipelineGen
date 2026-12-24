// Package drive — uploader_put.go (P0 #1 fix, June 2026; Wave B1+B2, June 2026)
//
// *Uploader.PutFile is the conflict-aware single entry point for Drive
// uploads. It supersedes the pre-refactor UploadFileWithDescription
// method on the Publisher's FileUploaderPort (see publisher.go).
//
// Routing table (ConflictPolicy → action):
//
//	ConflictOverwrite:
//	  - existing match   → Files.Update with Media  → PutActionUpdated
//	  - no match         → Files.Create with Media  → PutActionCreated
//	ConflictSkip:
//	  - existing match   → return existing metadata → PutActionSkipped
//	                        (NO upload performed)
//	  - no match         → Files.Create with Media  → PutActionCreated
//	ConflictRename:
//	  - existing match   → Files.Create with new name (timestamp suffix)
//	                                              → PutActionRenamed
//	  - no match         → Files.Create with Media  → PutActionCreated
//
// P1.1 (July 2026): ConflictOverwrite is no longer the iota-zero
// default — that role moved to ConflictPolicyUnset, which the
// publisher resolves to a registry-driven value before calling
// this seam. The routing table above assumes a non-Unset policy;
// direct PutFile callers MUST NOT pass ConflictPolicyUnset (see
// Publisher.Step0 in publisher.go for the registry-default path).
//
// Retries on transient Drive errors (429, 503, timeouts, network blips)
// via pkg/retry — five bounded attempts with 5s → 15s → 45s → 60s backoff,
// while honoring a larger Retry-After value supplied by Google.
//
// Lookup step (FindFileByName) follows TWO fail-closed rules applied
// in order (Wave B1 + Wave B2, June 2026):
//
//  1. Wave B1 — lookup *error* (rate-limit, timeout, 403, malformed
//     query, ctx.Canceled) is wrapped via fmt.Errorf %w and returned
//     hard. pkg/retry's IsRetryable predicate recognises the inner
//     transient signal and retries; non-retryable errors short-circuit
//     immediately. The previous "warn-and-fall-through" behaviour was
//     a silent-duplicate-create bug: a transient lookup failure
//     produced `existing == nil`, which then took the Create branch
//     on the next line — yielding a Drive file duplicate.
//
//  2. Wave B2 — lookup *ambiguity* (more than one non-trashed match
//     in the same parent folder) is also fail-closed: the typed
//     sentinel ErrAmbiguousDriveFile is returned wrapped with the
//     filename. The pre-Wave B2 first-match truncation silently
//     hid this case, which made overwrite/skip non-deterministic
//     when users manually uploaded sibling copies. Callers can
//     errors.Is(err, drive.ErrAmbiguousDriveFile) to detect the
//     ambiguous-state case specifically (vs a generic lookup error).
//
// The P0 #4 fix on findOrCreateFolder is orthogonal and lands in a
// separate commit.
package drive

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"
	driveapi "google.golang.org/api/drive/v3"

	delivery "github.com/Marcuss-ops/PipelineGen/internal/kernel/delivery"
	retry "github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

// ErrConflictPolicyUnresolved is the typed sentinel a caller of
// PutFile receives when it bypasses the publisher-side registry-
// default path (Publisher.Step0 in publisher.go) and forwards a
// raw ConflictPolicyUnset value into the uploader seam. The publisher
// resolves Unset to a per-destination registry default BEFORE calling
// PutFile, so production never reaches this branch — the guard is
// defense-in-depth so a future admin / migration / test surface that
// constructs PutFileRequest{} directly cannot silently fall through
// to "Plain Create" and lose the registry-driven safety contract
// (P1.1, July 2026). Callers that genuinely want "fresh Drive file on
// collision" must pass ConflictOverwrite explicitly.
var ErrConflictPolicyUnresolved = errors.New("drive: PutFile received ConflictPolicyUnset — caller bypassed Publisher.Step0")

// PutFile is the conflict-aware upload entry point. Implements
// FileUploaderPort.PutFile (used by delivery.Publisher) and
// drive.Admin.PutFile (used by application adapters). Returns a
// structured PutFileResult with an explicit Action so callers do not
// have to infer success semantics from a boolean-style return value.
//
// Lookups use the same FindFileByName surface as the legacy
// path. Reusing the existing helper keeps behaviour consistent and
// avoids re-implementing the query-construction logic.
//
// The retry wrapper covers Create / Update operations AND
// the lookup step (Wave B1 + Wave B2, June 2026). FindFileByName is
// re-run on each retry attempt because race conditions between
// attempt N and attempt N+1 are real — a sibling worker may have
// created the file in between. Lookup errors are FAIL-CLOSED on
// TWO axes: (a) lookup *error* (Wave B1) wrapped via fmt.Errorf %w
// so pkg/retry's IsRetryable predicate surfaces the inner retryable
// signal; non-retryable lookups short-circuit immediately and yield
// the typed error to the caller. (b) lookup *ambiguity* (Wave B2) —
// more than one non-trashed match in the same parent — surfaces
// ErrAmbiguousDriveFile wrapped with the filename; pre-Wave B2 the
// first-match truncation silently hid this case.
//
// P1.1 (July 2026): PutFile rejects ConflictPolicyUnset with the
// typed sentinel ErrConflictPolicyUnresolved. Publisher.Step0
// resolves Unset BEFORE the uploader is called, so production never
// reaches this branch — the guard exists as defense-in-depth so a
// future caller that bypasses Publisher cannot silently fall through
// to "Plain Create" and lose the registry-driven safety contract.
// Callers who genuinely want "create a fresh Drive file on collision"
// must pass ConflictOverwrite explicitly (Overwrite + no-existing
// match → Files.Create, the same end-state Unset would have
// produced here, but explicit).
func (u *Uploader) PutFile(ctx context.Context, req PutFileRequest) (*PutFileResult, error) {
	if u.Service == nil {
		return nil, fmt.Errorf("drive service not configured")
	}
	if strings.TrimSpace(req.LocalPath) == "" && strings.TrimSpace(req.SourceURL) == "" {
		return nil, fmt.Errorf("putFile: local path or source url is required")
	}
	if strings.TrimSpace(req.FolderID) == "" {
		return nil, fmt.Errorf("putFile: folder id is required")
	}
	if strings.TrimSpace(req.Filename) == "" {
		return nil, fmt.Errorf("putFile: filename is required")
	}
	// P1.1 defense-in-depth: ConflictPolicyUnset (= 0, the iota
	// sentinel for "the caller did not pick a policy") MUST NOT
	// reach the uploader. Publisher.Step0 resolves Unset to a
	// registry-driven value before calling us, so production
	// cannot land here. The guard is a typed-sentinel fail-closed
	// gate for any future caller that bypasses Publisher (e.g. a
	// migration / admin / test surface that constructs
	// PutFileRequest{} directly), paralleling the Wave B1 + Wave B2
	// lookup fail-closed axes. Callers that genuinely want a fresh
	// Drive file on collision must pass ConflictOverwrite
	// explicitly.
	if req.ConflictPolicy == delivery.ConflictPolicyUnset {
		return nil, fmt.Errorf("putFile: %w", ErrConflictPolicyUnresolved)
	}

	result, err := retry.DoWithValue(ctx, func() (*PutFileResult, error) {
		if targetID := strings.TrimSpace(req.TargetFileID); targetID != "" {
			file, getErr := u.Service.Files.Get(targetID).
				Fields("id,name,parents,webViewLink,md5Checksum,trashed").
				Context(ctx).Do()
			if getErr != nil {
				return nil, fmt.Errorf("putFile: read target Drive file %s: %w", targetID, getErr)
			}
			if file == nil || file.Id != targetID || file.Trashed {
				return nil, fmt.Errorf("putFile: target Drive file %s is missing or trashed", targetID)
			}
			// An explicit target must still have the requested name for
			// immutable policies (skip/rename). ConflictOverwrite is the
			// deliberate exception: the caller is replacing the bytes of a
			// known asset whose canonical filename may have changed (e.g. a
			// re-cut with a new topic slug, RJ-02). The overwrite branch in
			// doPutFile sets Name=req.Filename on the SAME Drive object, so a
			// mismatch must be allowed there or a replace can never converge.
			if file.Name != req.Filename && req.ConflictPolicy != delivery.ConflictOverwrite {
				return nil, fmt.Errorf("putFile: target Drive file %s name %q does not match requested filename %q", targetID, file.Name, req.Filename)
			}
			parentMatches := false
			for _, parentID := range file.Parents {
				if parentID == req.FolderID {
					parentMatches = true
					break
				}
			}
			if !parentMatches {
				return nil, fmt.Errorf("putFile: target Drive file %s is not in requested folder %s", targetID, req.FolderID)
			}
			existing := &RemoteFile{
				FileID:      file.Id,
				Name:        file.Name,
				WebViewLink: file.WebViewLink,
				MD5Checksum: file.Md5Checksum,
			}
			return u.doPutFile(ctx, req, existing)
		}

		// Step 1: lookup existing. FAIL-CLOSED on BOTH axes (Wave B1 + Wave B2).
		//   - lookup *error* (Wave B1): wrapped via fmt.Errorf %w so
		//     pkg/retry's IsRetryable predicate surfaces the inner
		//     transient signal (429/503/timeout) and retries; non-
		//     retryable errors (context.Canceled, 403 forbidden,
		//     malformed query) short-circuit immediately. The previous
		//     "warn-and-proceed" path was the silent-duplicate-create
		//     bug.
		//   - lookup *ambiguity* (Wave B2): if more than one match
		//     comes back, surface ErrAmbiguousDriveFile wrapped with
		//     the filename. The pre-Wave B2 first-match truncation
		//     silently hid this case, which made overwrite/skip
		//     non-deterministic on sibling copies.
		// P0.6 (July 2026): lookup by idempotency key when
		// available, falling back to filename-based lookup.
		lookup, lookupErr := u.lookupExisting(ctx, req.FolderID, req.Filename, req.IdempotencyKey)
		if lookupErr != nil {
			label := req.Filename
			if req.IdempotencyKey != "" {
				label = truncate16(req.IdempotencyKey) + "..."
			}
			return nil, fmt.Errorf("putFile: lookup existing file %q: %w", label, lookupErr)
		}
		if len(lookup.Matches) > 1 {
			// A prior create race can leave several Drive files carrying the
			// same idempotency key. The key folds in the content hash, so those
			// files are copies of the same logical artifact. ConflictSkip only
			// reads one of them; collapse the set deterministically instead of
			// failing forever on a duplicate that no retry can remove. Any
			// mutating policy (overwrite/rename) still fails closed because
			// updating one sibling would leave the others ambiguous.
			if req.ConflictPolicy == delivery.ConflictSkip && req.IdempotencyKey != "" {
				duplicateCount := len(lookup.Matches)
				existing := lookup.Matches[0]
				for _, match := range lookup.Matches[1:] {
					if match.FileID != "" && (existing.FileID == "" || match.FileID < existing.FileID) {
						existing = match
					}
				}
				if existing.FileID != "" {
					lookup.Matches = []RemoteFile{existing}
					if u.Log != nil {
						u.Log.Warn("putFile: multiple Drive files share the idempotency key; reusing deterministic match",
							zap.String("idempotency_key", truncate16(req.IdempotencyKey)+"..."),
							zap.String("file_id", existing.FileID),
							zap.Int("duplicate_count", duplicateCount),
						)
					}
				} else {
					return nil, fmt.Errorf("putFile: lookup existing file %q: %w", truncate16(req.IdempotencyKey)+"...", ErrAmbiguousDriveFile)
				}
			} else {
				label := req.Filename
				if req.IdempotencyKey != "" {
					label = truncate16(req.IdempotencyKey) + "..."
				}
				return nil, fmt.Errorf("putFile: lookup existing file %q: %w", label, ErrAmbiguousDriveFile)
			}
		}
		var existing *RemoteFile
		if len(lookup.Matches) == 1 {
			existing = &lookup.Matches[0]
		}
		return u.doPutFile(ctx, req, existing)
	}, retry.Options{
		MaxAttempts:    5,
		InitialBackoff: 5 * time.Second,
		MaxBackoff:     60 * time.Second,
		BackoffFactor:  3.0,
		// P1.5 (July 2026): jitter audit found uploader_put.go was
		// the only Drive-side retry site without JitterFraction.
		// ±30% matches the canonical folderLookupJitterFraction
		// (see folder_manager.go) and prevents thundering-herd
		// retries when N workers converge on the same Drive 429.
		JitterFraction: 0.25, // P1: matches pkg/retry.DefaultOptions().JitterFraction
		IsRetryable:    retry.IsTransient,
		OnRetry: func(attempt int, err error) {
			u.Log.Warn("transient drive put error, retrying",
				zap.String("filename", req.Filename),
				zap.Int("attempt", attempt+1),
				zap.Error(err),
			)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("drive put failed after 5 attempts: %w", err)
	}
	// WST-01: fold our own write into the fresh folder index so the next
	// artifact of the same run is found without another listing.
	if result.Action != PutActionSkipped {
		u.rememberFolderFile(req.FolderID, RemoteFile{
			FileID:      result.FileID,
			Name:        result.Filename,
			WebViewLink: result.WebViewLink,
			MD5Checksum: result.MD5Checksum,
		})
	}
	// FASE 10 / Commit 1 (July 2026): post-upload verification
	// runs for actual uploads (Created / Updated / Renamed).
	// PutActionSkipped is intentionally excluded because no upload
	// occurred; its lookup query already filters out trashed files.
	// The user-spec verification gate therefore applies to the bytes
	// sent by this call, not to an existing file reused by Skip.
	//
	// Why not verify Skipped too: pre-Commit-1 the P0.6
	// idempotency tests (uploader_put_p0_6_test.go) inject a
	// fake Drive service that does NOT handle Files.Get.
	// Running the verifier on a Skipped result would break
	// those tests for no additional safety (the lookup's
	// trashed=false filter is the load-bearing invariant for
	// poison-file prevention on the skip path).
	//
	// godlike/06 SSOT: this is the SOLE integration point
	// between PutFile and the verifier. doPutFile's 5
	// successful-return branches (Created / Updated /
	// Renamed / Skipped-x2) all flow through the single
	// `result, err := retry.DoWithValue(...)` above; the
	// verifier runs ONCE after the retry succeeds (when
	// the action is not Skipped). Future branches in
	// doPutFile inherit the verification gate automatically
	// without per-branch wiring.
	if result.Action != PutActionSkipped {
		if verr := u.verifyUploadedFile(ctx, result, req); verr != nil {
			// A post-upload identity, name, or parent divergence is one
			// application-level destination-integrity failure. Preserve
			// both the low-level verifier sentinel and the stable
			// delivery sentinel; never move, rename, or otherwise repair
			// the Drive file here.
			if errors.Is(verr, ErrDriveFileIDMismatch) ||
				errors.Is(verr, ErrDriveFileNameMismatch) ||
				errors.Is(verr, ErrDriveFileParentMismatch) {
				return nil, fmt.Errorf("%w: %w", delivery.ErrDestinationParentMismatch, verr)
			}
			return nil, verr
		}
	}
	if req.PublicRead {
		if err := u.ensurePublicRead(ctx, result.FileID, req.FolderID); err != nil {
			return nil, fmt.Errorf("drive public-read permission for %q: %w", result.FileID, err)
		}
	}
	return result, nil
}

// folderPublicReadTTL bounds how long an in-process folder grant is trusted
// before it is re-checked against Drive.
const folderPublicReadTTL = 30 * time.Minute

// ensurePublicRead makes an upload readable by "anyone with the link".
//
// WST-01: when the upload has a destination folder, the ONE grant that matters
// is on the folder — Drive permissions are inherited by children — so a run
// issues a single Permissions.List (+ at most one Create) per folder instead of
// two calls per artifact, and every later upload into the same folder costs no
// permission call at all. Without a folder (a caller that bypassed the
// publisher) the historical per-file check is preserved.
func (u *Uploader) ensurePublicRead(ctx context.Context, fileID, folderID string) error {
	if strings.TrimSpace(folderID) != "" {
		if u.folderPublicReadFresh(folderID) {
			return nil
		}
		if err := u.ensureFolderPublicRead(ctx, folderID); err != nil {
			return err
		}
		u.markFolderPublicRead(folderID)
		return nil
	}
	return u.ensureFilePublicRead(ctx, fileID)
}

// folderPublicReadFresh reports whether this process already granted public
// read on the folder within folderPublicReadTTL.
func (u *Uploader) folderPublicReadFresh(folderID string) bool {
	u.publicMu.Lock()
	defer u.publicMu.Unlock()
	grantedAt, ok := u.publicFolders[folderID]
	return ok && time.Since(grantedAt) < folderPublicReadTTL
}

// markFolderPublicRead records a successful folder grant.
func (u *Uploader) markFolderPublicRead(folderID string) {
	u.publicMu.Lock()
	defer u.publicMu.Unlock()
	if u.publicFolders == nil {
		u.publicFolders = make(map[string]time.Time)
	}
	u.publicFolders[folderID] = time.Now()
}

// ensureFolderPublicRead grants anyone/reader on the folder once. Fail-closed:
// a List or Create error is returned to the caller.
func (u *Uploader) ensureFolderPublicRead(ctx context.Context, folderID string) error {
	if u.Service == nil {
		return fmt.Errorf("drive not configured")
	}
	permissions, err := u.Service.Permissions.List(folderID).Fields("permissions(type,role)").Context(ctx).Do()
	if err != nil {
		return err
	}
	for _, permission := range permissions.Permissions {
		if permission.Type == "anyone" && permission.Role == "reader" {
			return nil
		}
	}
	_, err = u.Service.Permissions.Create(folderID, &driveapi.Permission{Type: "anyone", Role: "reader"}).Fields("id").Context(ctx).Do()
	if err != nil {
		return err
	}
	if u.Log != nil {
		u.Log.Info("drive folder granted anyone/reader once for the run", zap.String("folder_id", folderID))
	}
	return nil
}

// ensureFilePublicRead is the historical per-file grant, kept for callers that
// upload into no folder (or bypass the publisher).
func (u *Uploader) ensureFilePublicRead(ctx context.Context, fileID string) error {
	permissions, err := u.Service.Permissions.List(fileID).Fields("permissions(type,role)").Context(ctx).Do()
	if err != nil {
		return err
	}
	for _, permission := range permissions.Permissions {
		if permission.Type == "anyone" && permission.Role == "reader" {
			return nil
		}
	}
	_, err = u.Service.Permissions.Create(fileID, &driveapi.Permission{Type: "anyone", Role: "reader"}).Fields("id").Context(ctx).Do()
	return err
}

// verifyUploadedFile is the FASE 10 / Commit 1 post-upload
// verification hook. Called from PutFile after the retry
// succeeds. Construct an UploadVerifier from the canonical
// Reader port (which *Uploader satisfies via ports.go
// compile-time assertion), run Verify with the per-request
// expected metadata, and surface any failure to the caller.
//
// godlike/07 fail-closed: a verification failure wraps the
// typed sentinel via fmt.Errorf %w so the caller can probe
// via errors.Is(err, drive.ErrDriveFileNotFound) etc. without
// substring matching. The wrapper context includes the
// PutAction (Skipped/Created/Updated/Renamed) and the file
// ID for log correlation.
func (u *Uploader) verifyUploadedFile(ctx context.Context, result *PutFileResult, req PutFileRequest) error {
	if u == nil || result == nil || strings.TrimSpace(result.FileID) == "" {
		return fmt.Errorf("drive verifyUploadedFile: nil receiver or empty file_id (composition-root wiring misconfig)")
	}
	verifier := NewUploadVerifier(u)
	filename := result.Filename
	if strings.TrimSpace(filename) == "" {
		filename = req.Filename
	}
	params := VerificationParams{
		ExpectedName:     filename,
		ExpectedFolderID: req.FolderID,
		ExpectedSize:     req.ExpectedSize,
		ExpectedSHA256:   req.ExpectedSHA256,
		// WST-01: the write response is the metadata source when the write
		// path produced one, so the verifier does not re-read the file it just
		// wrote. A nil WriteMeta (Skipped: no write) keeps the Files.Get path.
		WriteMeta: result.WriteMeta,
	}
	verifyCtx := ctx
	var cancel context.CancelFunc
	// The upload can complete just as the caller's render deadline expires.
	// A returned Drive file ID is durable, so give the post-upload metadata
	// check its own short window instead of turning a transient verification
	// timeout into a false render failure. Real not-found/hash/parent errors
	// still fail closed.
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		verifyCtx, cancel = context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
	}
	v, verr := verifier.Verify(verifyCtx, result.FileID, params)
	if errors.Is(verr, context.DeadlineExceeded) || errors.Is(verr, context.Canceled) {
		fallbackCtx, fallbackCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer fallbackCancel()
		v, verr = verifier.Verify(fallbackCtx, result.FileID, params)
	}
	if verr != nil {
		return fmt.Errorf("drive upload verification failed (action=%s, file_id=%s): %w",
			result.Action, result.FileID, verr)
	}
	if u.Log != nil {
		u.Log.Info("drive upload verified",
			zap.String("file_id", result.FileID),
			zap.String("action", string(result.Action)),
			zap.Bool("file_id_present", v.FileIDPresent),
			zap.Bool("file_not_in_trash", v.FileNotInTrash),
		)
	}
	return nil
}

// renameExistingFile converges the Drive display name of an already
// published file onto the canonical filename the current run declares.
//
// Name-only Files.Update (no Media attached): the byte-identical payload is
// never re-uploaded, so the P0.6 content-idempotency contract is preserved
// while the folder stays honest about what each file contains.
//
// Fail-closed: a rename that cannot be applied means the operator-visible
// folder no longer matches the manifest, so the error is surfaced (wrapped
// with the same classification the upload paths use) rather than silently
// returning a name the file does not have.
func (u *Uploader) renameExistingFile(ctx context.Context, fileID, filename string) (*driveapi.File, error) {
	if u.Service == nil {
		return nil, fmt.Errorf("drive not configured")
	}
	updated, err := u.Service.Files.Update(fileID, &driveapi.File{Name: filename}).
		Fields("id,name,parents,size,webViewLink,md5Checksum").
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("drive put (rename reused file to %q): %w", filename, classifyDriveUploadError(err))
	}
	return updated, nil
}

// doPutFile performs the actual Files.Create / Files.Update / skip
// branch based on ConflictPolicy + lookup match. Split out from PutFile
// so the retry wrapper can re-invoke it (FindFileByName is re-run on
// each attempt because race conditions between attempt N and attempt
// N+1 are real — a sibling worker may have created the file in between).
func (u *Uploader) doPutFile(ctx context.Context, req PutFileRequest, existing *RemoteFile) (*PutFileResult, error) {
	// ConflictSkip on existing match: short-circuit, no upload, return
	// existing metadata. This is the only branch where the local file
	// is NOT opened.
	//
	if req.ConflictPolicy == delivery.ConflictSkip && existing != nil && existing.FileID != "" {
		// PR-STOCK-NAME-COHERENCE (Sept 2026): the idempotency key is
		// CONTENT identity (dest:artifactID:sha256:version), so a re-run
		// legitimately reuses the file created by an earlier run instead of
		// re-uploading identical bytes. The Drive display name, however, is a
		// per-run ordinal (Stock: clip_%03d by preparation order), so the
		// reused file can carry a name that has nothing to do with the
		// current run's manifest — an operator scanning the folder then reads
		// clip_003 and downloads the content the manifest calls clip_008.
		// Converge the display name onto the requested filename with a
		// name-only Files.Update (no media attached → byte-identical asset is
		// never re-uploaded) so the folder can never lie about its content.
		result := &PutFileResult{
			FileID:       existing.FileID,
			Filename:     existing.Name,
			WebViewLink:  existing.WebViewLink,
			DownloadLink: "https://drive.google.com/uc?id=" + existing.FileID,
			MD5Checksum:  existing.MD5Checksum,
			Action:       PutActionSkipped,
		}
		if req.Filename != "" && existing.Name != req.Filename {
			renamed, renameErr := u.renameExistingFile(ctx, existing.FileID, req.Filename)
			if renameErr != nil {
				return nil, renameErr
			}
			result.Filename = req.Filename
			result.Action = PutActionUpdated
			// The rename IS the write: its response carries name/parents/size,
			// so the verifier needs no extra Files.Get (WST-01).
			result.WriteMeta = driveWriteMeta(renamed)
			if renamed != nil {
				if renamed.Name != "" {
					result.Filename = renamed.Name
				}
				if renamed.WebViewLink != "" {
					result.WebViewLink = renamed.WebViewLink
				}
				if renamed.Md5Checksum != "" {
					result.MD5Checksum = renamed.Md5Checksum
				}
			}
			if u.Log != nil {
				u.Log.Info("putFile: reused file renamed to the run's canonical filename",
					zap.String("file_id", existing.FileID),
					zap.String("previous_name", existing.Name),
					zap.String("canonical_name", result.Filename),
				)
			}
		}
		return result, nil
	}

	// ConflictSkip without existing match: log explicit so callers
	// reading the audit trail see "skip requested but created" rather
	// than a silent fall-through (P0 #1 #Q2 action-vs-policy mismatch).
	if req.ConflictPolicy == delivery.ConflictSkip {
		label := "skip"
		u.Log.Info("putFile: "+label+" requested but no existing match; creating (no-op skip)",
			zap.String("filename", req.Filename),
			zap.String("folder_id", req.FolderID))
	}

	// Source resolution: a local file, or a remote object-store stream. Both
	// are fed to Drive as an io.Reader, so the locator-first path never writes
	// the artifact to local disk.
	source, size, err := u.openUploadSource(ctx, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = source.Close() }()
	mediaType := mime.TypeByExtension(filepath.Ext(req.Filename))
	if req.ContentType != "" {
		mediaType = req.ContentType
	}
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}

	// ConflictOverwrite on existing match: drive Files.Update (which
	// preserves the file's ID and version history when keepRevisionForever
	// is unset on the file, matching legacy semantics).
	// P0.6: when overwriting a match found by idempotency key (not
	// filename), sync the display filename to the latest request.
	if req.ConflictPolicy == delivery.ConflictOverwrite && existing != nil && existing.FileID != "" {
		updateFile := &driveapi.File{
			Name: req.Filename, // P0.6: sync display name on overwrite
		}
		if req.Description != "" {
			updateFile.Description = req.Description
		}
		// P0.6: carry idempotency key as appProperty for cross-session recovery.
		if req.IdempotencyKey != "" {
			updateFile.AppProperties = map[string]string{
				"pipelinegen_idempotency_key": req.IdempotencyKey,
			}
		}
		updated, err := withUpdateMedia(u.Service.Files.Update(existing.FileID, updateFile).
			Fields("id,name,parents,size,webViewLink,md5Checksum"), ctx, source, size, mediaType).Do()
		if err != nil {
			return nil, fmt.Errorf("drive put (update %q): %w", req.Filename, classifyDriveUploadError(err))
		}
		return &PutFileResult{
			FileID:       updated.Id,
			Filename:     req.Filename,
			WebViewLink:  updated.WebViewLink,
			DownloadLink: "https://drive.google.com/uc?id=" + updated.Id,
			MD5Checksum:  updated.Md5Checksum,
			Action:       PutActionUpdated,
			WriteMeta:    driveWriteMeta(updated),
		}, nil
	}

	// ConflictRename on existing match: Create with timestamp suffix.
	// Drive's API does not provide auto-rename on filename collision
	// (multiple files with the same name + parent get distinct IDs),
	// and visually-duplicate entries are a UI antipattern, so manual
	// suffixing is the canonical workaround. UnixNano is the canonical
	// burst-protection timestamp: UnixSeconds would collide between
	// two renames within the same second (rare but observable) and
	// produce a Drive 409 (not retryable per pkg/retry's isRetryable
	// predicate — only 429/503/timeouts qualify).
	//
	// P0.6: when ConflictRename is combined with IdempotencyKey,
	// idempotency takes precedence — the existing file is returned
	// rather than creating a renamed duplicate (same as ConflictSkip).
	if req.ConflictPolicy == delivery.ConflictRename && existing != nil && existing.FileID != "" {
		if req.IdempotencyKey != "" {
			// Idempotency key means "this IS the same file" —
			// skip, not rename.
			return &PutFileResult{
				FileID:       existing.FileID,
				Filename:     existing.Name,
				WebViewLink:  existing.WebViewLink,
				DownloadLink: "https://drive.google.com/uc?id=" + existing.FileID,
				MD5Checksum:  existing.MD5Checksum,
				Action:       PutActionSkipped,
			}, nil
		}
		newName := renameWithTimestamp(req.Filename, time.Now().UnixNano())
		file := &driveapi.File{Name: newName}
		if req.Description != "" {
			file.Description = req.Description
		}
		file.Parents = []string{req.FolderID}
		setAppProperties(file, req.IdempotencyKey)
		created, err := withCreateMedia(u.Service.Files.Create(file).
			Fields("id,name,parents,size,webViewLink,md5Checksum"), ctx, source, size, mediaType).Do()
		if err != nil {
			return nil, fmt.Errorf("drive put (rename-create %q): %w", newName, classifyDriveUploadError(err))
		}
		u.Log.Info("putFile: renamed to avoid collision",
			zap.String("original", req.Filename),
			zap.String("renamed", newName),
			zap.String("file_id", created.Id),
		)
		return &PutFileResult{
			FileID:       created.Id,
			Filename:     newName,
			WebViewLink:  created.WebViewLink,
			DownloadLink: "https://drive.google.com/uc?id=" + created.Id,
			MD5Checksum:  created.Md5Checksum,
			Action:       PutActionRenamed,
			WriteMeta:    driveWriteMeta(created),
		}, nil
	}

	// Plain Create: covers (a) all policies with no existing match,
	// and (b) ConflictRename/ConflictSkip with no existing match.
	file := &driveapi.File{Name: req.Filename}
	if req.Description != "" {
		file.Description = req.Description
	}
	file.Parents = []string{req.FolderID}
	setAppProperties(file, req.IdempotencyKey)
	created, err := withCreateMedia(u.Service.Files.Create(file).
		Fields("id,name,parents,size,webViewLink,md5Checksum"), ctx, source, size, mediaType).Do()
	if err != nil {
		return nil, fmt.Errorf("drive put (create %q): %w", req.Filename, classifyDriveUploadError(err))
	}
	return &PutFileResult{
		FileID:       created.Id,
		Filename:     req.Filename,
		WebViewLink:  created.WebViewLink,
		DownloadLink: "https://drive.google.com/uc?id=" + created.Id,
		MD5Checksum:  created.Md5Checksum,
		Action:       PutActionCreated,
		WriteMeta:    driveWriteMeta(created),
	}, nil
}

// renameWithTimestamp, setAppProperties, and truncate16 have moved
// to uploader_put_helpers.go (Pattern 5 split, July 2026).
