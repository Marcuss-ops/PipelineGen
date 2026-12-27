package finaljob

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/hex"
	"encoding/json"
	"fmt"
	concurrent "github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

// The final-job publisher runs once per clip and once per audio asset, so a
// fresh http.Client per call would discard the connection pool between two
// uploads to the same store. Two package-level clients keep keep-alive reuse
// while preserving the distinct safety bounds: availability probes must not
// hang a job for minutes, uploads may legitimately take that long.
var (
	finalJobObjectStoreHeadClient   = &http.Client{Timeout: 20 * time.Second, Transport: finalJobObjectStoreTransport()}
	finalJobObjectStoreUploadClient = &http.Client{Timeout: 10 * time.Minute, Transport: finalJobObjectStoreTransport()}
	// A signed source URI must be answered by the store itself: following a
	// redirect would resend the signature to another host and hide a broken
	// policy behind a 200 from a proxy.
	finalJobSourceProbeClient = &http.Client{
		Timeout:   20 * time.Second,
		Transport: finalJobObjectStoreTransport(),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return fmt.Errorf("signed source probe: redirect refused")
		},
	}
)

func finalJobObjectStoreTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 32
	transport.MaxIdleConnsPerHost = 16
	return transport
}

// signStoredFinalJobObject is called only after this operation verified the
// object's availability and size. It avoids repeating the same HEAD on every
// publication while retaining the check at the external-reference boundary.
func signStoredFinalJobObject(_ string, storageKey, sha string, sizeBytes int64) (map[string]any, error) {
	sha = strings.ToLower(strings.TrimSpace(sha))
	storageKey = strings.ToLower(strings.TrimSpace(storageKey))
	if len(sha) != 64 || storageKey != sha || sizeBytes <= 0 {
		return nil, fmt.Errorf("objectstore asset requires matching SHA-256 storage key and positive size")
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("OBJECTSTORE_PUBLIC_URL")), "/")
	parsed, err := url.Parse(base)
	if err != nil || parsed == nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.Path != "" {
		return nil, fmt.Errorf("OBJECTSTORE_PUBLIC_URL must be a public HTTPS base URL")
	}
	secret := strings.TrimSpace(os.Getenv("OBJECTSTORE_SIGNING_SECRET"))
	if len(secret) < 32 {
		return nil, fmt.Errorf("OBJECTSTORE_SIGNING_SECRET must contain at least 32 characters")
	}
	expires := time.Now().Add(finalJobObjectStoreURLTTL()).Unix()
	objectPath := "/objects/" + sha
	message := fmt.Sprintf("GET\n%s\n%d", objectPath, expires)
	mac := hmac.New(digest.NewSHA256, []byte(secret))
	_, _ = mac.Write([]byte(message))
	query := url.Values{"expires": {fmt.Sprintf("%d", expires)}, "sig": {hex.EncodeToString(mac.Sum(nil))}}
	// The content address is the only canonical identity for an objectstore
	// asset. The Producer's preferred ID (for example a manual_* alias) is a
	// display hint, not a key the Master bridge can resolve; using it here
	// produced a 404 while the same bytes were available under the SHA.
	AssetID := sha

	assetURL := base + objectPath + "?" + query.Encode()
	return map[string]any{
		"asset_id": AssetID,
		"url":      "velox-asset://" + AssetID, "source_uri": assetURL,
		"sha256": sha, "size_bytes": sizeBytes,
	}, nil
}

// signCertifiedFinalJobObject signs a reference to bytes that another
// certified boundary (RenderingGen) already uploaded and described by its
// immutable content address. It signs only; the caller must have revalidated
// availability with ensureCertifiedFinalJobObjectStored. The certificate
// proves the bytes were uploaded once, not that they still exist: the remote
// sweeper reclaimed a cached overlay while its entry survived, and the run died
// mid-assembly with "asset not found (source=master_asset_bridge)"
// (job_1796805092921884083_5c3ed2fc, 2026-12-09).
func signCertifiedFinalJobObject(storageKey, sha string, sizeBytes int64) (map[string]any, error) {
	if sizeBytes <= 0 {
		return nil, fmt.Errorf("certified objectstore asset requires a positive size")
	}
	return signStoredFinalJobObject("", storageKey, sha, sizeBytes)
}

// ensureCertifiedFinalJobObjectStored revalidates a renderer-certified object
// immediately before the handoff signs it. Re-checking an object the renderer
// just certified used to be skipped as a duplicate round-trip; a reclaimed
// cache entry then failed the whole assembly, which costs far more than one
// HEAD. A miss is fail-closed and names the object and the remedy.
//
// Local recovery is owned by the boundary that holds a local file: callers
// with verified local bytes republish them through publishFinalJobLocalObject
// (or PublishFinalJobLocalObjectVerified) before reaching this check. The
// artifact DTO carries identity only and must not carry a producer path.
func ensureCertifiedFinalJobObjectStored(ctx context.Context, storageKey, sha string, sizeBytes int64) error {
	key := strings.ToLower(strings.TrimSpace(storageKey))
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(sha))
	}
	if err := ensureFinalJobObjectStored(ctx, key, sizeBytes); err != nil {
		return fmt.Errorf("certified final-job object %s (sha=%s) is no longer available in the Objectstore (component=objectstore, local copy absent); re-render the artifact or restore the object (remedy: restore the object under the same SHA or re-render the artifact): %w", key, strings.ToLower(strings.TrimSpace(sha)), err)
	}
	return nil
}

func ensureFinalJobObjectStored(ctx context.Context, sha string, expectedSize int64) error {
	storeURL := finalJobPrivateObjectStoreURL()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, storeURL+"/objects/"+sha, nil)
	if err != nil {
		return fmt.Errorf("build Objectstore availability check: %w", err)
	}
	if token := strings.TrimSpace(os.Getenv("OBJECTSTORE_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := finalJobObjectStoreHeadClient.Do(req)
	if err != nil {
		return fmt.Errorf("check Creator-to-Objectstore path: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("objectstore has no object %s (HEAD returned %d)", sha, resp.StatusCode)
	}
	if resp.ContentLength != expectedSize {
		return fmt.Errorf("objectstore object %s has size %d, expected %d", sha, resp.ContentLength, expectedSize)
	}
	return nil
}

func publishFinalJobLocalObject(ctx context.Context, path, sha string, sizeBytes int64) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("creator-local asset path is required for direct objectstore publication")
	}
	// The object is addressed by its SHA-256: if that address already holds
	// exactly these bytes, the remote will fetch THOSE bytes and re-reading the
	// local file answers nothing new. Checking the address first turns a
	// per-run re-hash of every source into a HEAD, and only a real upload still
	// verifies the file it is about to send.
	if err := ensureFinalJobObjectStored(ctx, strings.ToLower(strings.TrimSpace(sha)), sizeBytes); err == nil {
		return nil
	}
	actualSHA, actualSize, err := digest.SHA256File(path)
	if err != nil {
		return fmt.Errorf("hash Creator-local asset: %w", err)
	}
	if !strings.EqualFold(actualSHA, strings.TrimSpace(sha)) || actualSize != sizeBytes {
		return fmt.Errorf("creator-local asset does not match certified hash/size")
	}
	// The availability probe above already missed (otherwise this function
	// returned), so the upload must not repeat the same HEAD before the PUT.
	return publishFinalJobVerifiedObjectAfterMiss(ctx, path, sha, sizeBytes)
}

// publishFinalJobVerifiedObject uploads bytes whose SHA-256 and size the caller
// computed from this exact file in this process, immediately before the call.
// Re-hashing here would read and digest the same fragment a second time for no
// new information: the fragment was just produced and nobody else can write it.
// Every path that does NOT already hold that identity goes through
// publishFinalJobLocalObject, which always re-hashes.
func publishFinalJobVerifiedObject(ctx context.Context, path, sha string, sizeBytes int64) error {
	if err := ensureFinalJobObjectStored(ctx, strings.ToLower(sha), sizeBytes); err == nil {
		return nil
	}
	return publishFinalJobVerifiedObjectAfterMiss(ctx, path, sha, sizeBytes)
}

// objectStorePutReceipt is the authoritative acknowledgement of a verified
// PUT. The store computes it from the bytes it installed (never from the
// request), so a matching receipt answers the question the post-PUT HEAD used
// to ask: are THESE bytes visible under THIS address with THIS size?
const objectStorePutReceiptVersion = "objectstore.receipt.v1"

type objectStorePutReceipt struct {
	Version        string `json:"version"`
	SHA256         string `json:"sha256"`
	SizeBytes      int64  `json:"size_bytes"`
	CommittedAt    string `json:"committed_at"`
	StoreID        string `json:"store_id"`
	RetentionUntil string `json:"retention_until"`
}

func (r objectStorePutReceipt) matches(sha string, sizeBytes int64) bool {
	return r.Version == objectStorePutReceiptVersion &&
		strings.EqualFold(r.SHA256, sha) &&
		r.SizeBytes == sizeBytes
}

// decodeObjectStoreReceipt reads an optional PUT receipt. An empty body or a
// non-JSON response is a legacy store and returns hasReceipt=false so the
// caller keeps the post-PUT HEAD. Anything that claims to be JSON but is not a
// well-formed receipt is an error: a 201 without a trustworthy acknowledgement
// must not be treated as proof.
func decodeObjectStoreReceipt(resp *http.Response) (objectStorePutReceipt, bool, error) {
	if resp == nil || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type"))), "application/json") {
		return objectStorePutReceipt{}, false, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return objectStorePutReceipt{}, false, fmt.Errorf("read objectstore put receipt: %w", err)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return objectStorePutReceipt{}, false, nil
	}
	var receipt objectStorePutReceipt
	if err := json.Unmarshal(body, &receipt); err != nil {
		return objectStorePutReceipt{}, false, fmt.Errorf("decode objectstore put receipt: %w", err)
	}
	if receipt.Version != objectStorePutReceiptVersion {
		return objectStorePutReceipt{}, false, fmt.Errorf("objectstore put receipt has unsupported version %q", receipt.Version)
	}
	return receipt, true, nil
}

// publishFinalJobVerifiedObjectAfterMiss uploads when the caller has already
// probed the address and did not find the object. The probe is advisory: a
// non-200 answer is treated as a miss on this path, exactly as before, so a
// transient HEAD failure degrades to an idempotent PUT rather than a failed
// publication.
func publishFinalJobVerifiedObjectAfterMiss(ctx context.Context, path, sha string, sizeBytes int64) error {
	storeURL := finalJobPrivateObjectStoreURL()
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open Creator-local asset for Objectstore upload: %w", err)
	}
	defer func() { _ = file.Close() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, storeURL+"/objects/"+strings.ToLower(sha), file)
	if err != nil {
		return fmt.Errorf("build Objectstore upload: %w", err)
	}
	req.ContentLength = sizeBytes
	if token := strings.TrimSpace(os.Getenv("OBJECTSTORE_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := finalJobObjectStoreUploadClient.Do(req)
	if err != nil {
		return fmt.Errorf("upload creator-local asset to objectstore: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("objectstore rejected creator-local asset upload with status %d", resp.StatusCode)
	}
	receipt, hasReceipt, err := decodeObjectStoreReceipt(resp)
	if err != nil {
		return err
	}
	if hasReceipt {
		if !receipt.matches(strings.ToLower(sha), sizeBytes) {
			return fmt.Errorf("objectstore put receipt does not describe the uploaded object %s (%d bytes): sha=%q size=%d", sha, sizeBytes, receipt.SHA256, receipt.SizeBytes)
		}
		// The receipt is authoritative: the store verified and installed these
		// bytes after the upload, so a second HEAD answers nothing new.
		return nil
	}
	// Legacy store without the receipt: keep the post-PUT existence check.
	return ensureFinalJobObjectStored(ctx, strings.ToLower(sha), sizeBytes)
}

// PublishFinalJobLocalObject publishes a Creator-local media file once under
// its verified content address and returns the worker-fetchable reference.
// It is exported for the composition root's media resolver adapter.
func PublishFinalJobLocalObject(ctx context.Context, preferredID, path, sha string, sizeBytes int64) (map[string]any, error) {
	if err := publishFinalJobLocalObject(ctx, path, sha, sizeBytes); err != nil {
		return nil, err
	}
	return signStoredFinalJobObject(preferredID, sha, sha, sizeBytes)
}

// PublishFinalJobLocalObjectVerified publishes a file whose SHA-256 and size the
// caller just computed from that file itself (a freshly encoded fragment, or a
// cache hit re-hashed on the way in). It exists so one fragment is hashed once
// instead of twice; any caller that cannot point at the exact bytes it hashed
// must use PublishFinalJobLocalObject, which always verifies.
func PublishFinalJobLocalObjectVerified(ctx context.Context, preferredID, path, sha string, sizeBytes int64) (map[string]any, error) {
	if err := publishFinalJobVerifiedObject(ctx, path, sha, sizeBytes); err != nil {
		return nil, err
	}
	return signStoredFinalJobObject(preferredID, sha, sha, sizeBytes)
}

// PublishFinalJobExistingObject references a previously published immutable
// object after verifying that the physical object still exists with the
// catalogued size. It is for certified object-store assets that have no local
// or Drive copy, such as ClipRender outputs.
func PublishFinalJobExistingObject(ctx context.Context, preferredID, sha string, sizeBytes int64) (map[string]any, error) {
	sha = strings.ToLower(strings.TrimSpace(sha))
	if len(sha) != 64 || sizeBytes <= 0 {
		return nil, fmt.Errorf("existing objectstore asset requires canonical SHA-256 and positive size")
	}
	if err := ensureFinalJobObjectStored(ctx, sha, sizeBytes); err != nil {
		return nil, err
	}
	return signStoredFinalJobObject(preferredID, sha, sha, sizeBytes)
}

func finalJobPrivateObjectStoreURL() string {
	storeURL := strings.TrimRight(strings.TrimSpace(os.Getenv("RENDERINGGEN_STORE_URL")), "/")
	if storeURL == "" {
		return config.LoopbackURLPrefix + "9000"
	}
	return storeURL
}

// finalJobObjectStoreURLTTL reads VELOX_OBJECTSTORE_URL_TTL: how long a signed
// download link stays valid. The 7-day historical value kept links alive long
// after the Master had consumed (and the sweeper had removed) the bytes. Six
// hours covers the render plus the 15-minute queue budget and retries without
// minting a week-long capability. Values are clamped to [30m, 48h]; a malformed
// value falls back to the default rather than failing a job.
func finalJobObjectStoreURLTTL() time.Duration {
	const (
		defaultTTL = 6 * time.Hour
		minimumTTL = 30 * time.Minute
		maximumTTL = 48 * time.Hour
	)
	raw := strings.TrimSpace(os.Getenv("VELOX_OBJECTSTORE_URL_TTL"))
	if raw == "" {
		return defaultTTL
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return defaultTTL
	}
	if parsed < minimumTTL {
		return minimumTTL
	}
	if parsed > maximumTTL {
		return maximumTTL
	}
	return parsed
}

// DeleteFinalJobObject releases one one-shot object (the final audio master)
// after the Master confirmed the mux. It is BEST-EFFORT by contract: a 404 means
// the object is already gone (the sweeper got there first), a timeout means the
// store is slow, and neither is a reason to fail a finished job. Only a
// malformed content address is reported, because that is a programming error.
func DeleteFinalJobObject(ctx context.Context, sha string) error {
	sha = strings.ToLower(strings.TrimSpace(sha))
	if len(sha) != 64 {
		return fmt.Errorf("delete objectstore asset: %q is not a sha256 content address", sha)
	}
	storeURL := finalJobPrivateObjectStoreURL()
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodDelete, storeURL+"/objects/"+sha, nil)
	if err != nil {
		return fmt.Errorf("build objectstore delete: %w", err)
	}
	if token := strings.TrimSpace(os.Getenv("OBJECTSTORE_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := finalJobObjectStoreHeadClient.Do(req)
	if err != nil {
		// Slow or unreachable store: the TTL sweeper owns the object now.
		return nil
	}
	// Any status is terminal for this release attempt: 204 removed it, 404 means
	// it was already gone, and an auth/server error will be retried by the
	// sweeper. The finished job must not fail on a cleanup call.
	_ = resp.Body.Close()
	return nil
}

func FinalJobObjectStoreConfigured() bool {
	return strings.TrimSpace(os.Getenv("OBJECTSTORE_PUBLIC_URL")) != ""
}

// finalJobAvailabilityCheckConcurrency bounds the pre-FINALIZE availability
// probes. The checks are independent HEADs on the same store, so a small fixed
// window removes the serial latency without turning a large handoff into a
// burst the Objectstore has to absorb. Eight is the same order as the upload
// connection pool (MaxIdleConnsPerHost = 16) and leaves headroom for the
// producer's other requests.
const finalJobAvailabilityCheckConcurrency = 8

// VerifyFinalJobRuntimeAssetAvailability checks every direct-source runtime
// asset against the private Objectstore before FINALIZE. A cached render can be
// certified by its content address while the TTL/LRU sweeper has already
// removed the bytes; signing that identity produces a dead link the Master can
// only discover after it has accepted the job. The check is deduplicated by
// content address because several plan segments can share one fragment.
//
// Stock assets are excluded: they live on Drive and their availability is the
// Master's deferred-Drive responsibility. A miss here is a hard error naming
// the asset, never a silent link to bytes that no longer exist.
//
// The probes run with a bounded concurrency, but the error is chosen by INPUT
// order, not by completion order: a handoff with two missing objects must name
// the same one on every retry, otherwise a diagnosis becomes a race.
func VerifyFinalJobRuntimeAssetAvailability(ctx context.Context, assets []kerneljob.RuntimeAssetV1) error {
	if !FinalJobObjectStoreConfigured() {
		return nil
	}
	type availabilityCheck struct {
		assetID   string
		sha       string
		size      int64
		sourceURI string
	}
	checks := make([]availabilityCheck, 0, len(assets))
	seen := make(map[string]int64, len(assets))
	for _, asset := range assets {
		if strings.EqualFold(strings.TrimSpace(asset.Role), "stock") {
			continue
		}
		sha := strings.ToLower(strings.TrimSpace(asset.SHA256))
		if len(sha) != 64 || asset.SizeBytes <= 0 {
			continue
		}
		if size, ok := seen[sha]; ok && size == asset.SizeBytes {
			continue
		}
		seen[sha] = asset.SizeBytes
		checks = append(checks, availabilityCheck{assetID: asset.AssetID, sha: sha, size: asset.SizeBytes, sourceURI: strings.TrimSpace(asset.SourceURI)})
	}
	if len(checks) == 0 {
		return nil
	}

	failures := make([]error, len(checks))
	gate := make(chan struct{}, finalJobAvailabilityCheckConcurrency)
	var wg sync.WaitGroup
	for index, check := range checks {
		wg.Add(1)
		concurrent.SafeGo("internal/capabilities/scripts/finaljob/final_job_objectstore.go:433", func() {
			index, check := index, check
			defer wg.Done()
			select {
			case gate <- struct{}{}:
				defer func() { <-gate }()
			case <-ctx.Done():
				failures[index] = ctx.Err()
				return
			}
			if err := ensureFinalJobObjectStored(ctx, check.sha, check.size); err != nil {
				failures[index] = fmt.Errorf("final_job runtime asset %q is not available for handoff: %w", check.assetID, err)
				return
			}
			// SL-17: the Master resolves velox-asset:// through the bridge at
			// the SIGNED SOURCE URI, not through the producer's local cache.
			// A local HEAD is not enough when the bridge endpoint is 404.
			if err := verifyRuntimeAssetSourceURI(ctx, check.sourceURI); err != nil {
				failures[index] = fmt.Errorf("final_job runtime asset %q source_uri is not reachable by the Master: %w", check.assetID, err)
			}
		})
	}
	wg.Wait()
	for _, err := range failures {
		if err != nil {
			return err
		}
	}
	return nil
}

type finalJobObjectStoreAssetResolver interface {
	ResolveFinalJobObjectStoreAsset(context.Context, string) (map[string]any, error)
}

func resolveFinalJobAsset(ctx context.Context, resolver FinalJobAssetResolver, id string) (map[string]any, error) {
	if FinalJobObjectStoreConfigured() {
		publisher, ok := resolver.(finalJobObjectStoreAssetResolver)
		if !ok {
			return nil, fmt.Errorf("direct Objectstore mode requires a Creator-side asset publisher")
		}
		return publisher.ResolveFinalJobObjectStoreAsset(ctx, id)
	}
	asset, err := resolver.ResolveFinalJobAsset(ctx, id)
	if err != nil {
		return nil, err
	}
	return asset.Map()
}

func finalJobRenderArtifactRef(ctx context.Context, artifact *contract.RenderArtifact) (map[string]any, error) {
	if artifact == nil {
		return nil, fmt.Errorf("render artifact is missing")
	}
	var ref map[string]any
	var err error
	if FinalJobObjectStoreConfigured() {
		// A queue artifact that names its remote locator is already certified
		// and uploaded by the render boundary: sign that identity without a
		// second HEAD. An artifact with no locator (a legacy or Drive-only
		// producer) has not proven the object exists, so it keeps the
		// fail-closed availability check before signing.
		storageKey := strings.ToLower(strings.TrimSpace(artifact.StorageKey))
		if storageKey == "" {
			storageKey = strings.ToLower(strings.TrimSpace(artifact.SHA256))
		}
		// A storage-keyed artifact still gets one availability HEAD here: a
		// cached overlay can outlive the bytes the sweeper reclaimed, and the
		// failure must name the object before the Master is told it exists.
		// Fresh clip publication keeps its own HEAD-free path; the pre-submit
		// census deduplicates the rest.
		if err := ensureCertifiedFinalJobObjectStored(ctx, storageKey, artifact.SHA256, artifact.SizeBytes); err != nil {
			return nil, err
		}
		ref, err = signCertifiedFinalJobObject(storageKey, artifact.SHA256, artifact.SizeBytes)
	} else {
		driveID := strings.TrimSpace(artifact.DriveFileID)
		if driveID == "" || len(strings.TrimSpace(artifact.SHA256)) != 64 || artifact.SizeBytes <= 0 {
			return nil, fmt.Errorf("render artifact is not certified for final-job delivery")
		}
		ref = map[string]any{"asset_id": firstFinalJobValue(artifact.ID, driveID), "drive_file_id": driveID,
			"url": driveFileWebLink(driveID), "sha256": strings.TrimSpace(artifact.SHA256), "size_bytes": artifact.SizeBytes}
	}
	if err != nil {
		return nil, err
	}
	for key, value := range map[string]any{
		"duration_us": artifact.DurationUS, "frame_count": artifact.FrameCount,
		"width": artifact.Width, "height": artifact.Height, "fps_num": artifact.FPSNum, "fps_den": artifact.FPSDen,
		"profile_id": artifact.ProfileID, "copy_eligible": artifact.CopyEligible,
		"first_frame_keyframe": artifact.FirstFrameKeyframe, "closed_gop": artifact.ClosedGOP,
	} {
		if value != 0 && value != "" && value != false {
			ref[key] = value
		}
	}
	return ref, nil
}

// verifyRuntimeAssetSourceURI probes the exact locator the consumer resolves.
// An empty URI is left to the objectstore check; a non-HTTP scheme is a
// deliberate bridge placeholder and is also left alone.
func verifyRuntimeAssetSourceURI(ctx context.Context, sourceURI string) error {
	if sourceURI == "" {
		return nil
	}
	parsed, err := url.Parse(sourceURI)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// ObjectStore HMAC query signatures bind the HTTP method to GET
	// ("GET\n/objects/<sha>\n<expires>"). Sending HEAD produces a signature
	// mismatch (HTTP 401) and fails every final_job handoff even though the
	// object exists and the Master's GET succeeds (2026-12-26). Probe with a
	// 1-byte ranged GET instead.
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, sourceURI, nil)
	if err != nil {
		return sanitizeSourceProbeError(err, parsed.Host)
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := finalJobSourceProbeClient.Do(req)
	if err != nil {
		return sanitizeSourceProbeError(err, parsed.Host)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusPartialContent:
		cr := resp.Header.Get("Content-Range")
		var first, last, total int64
		if _, scanErr := fmt.Sscanf(cr, "bytes %d-%d/%d", &first, &last, &total); scanErr != nil ||
			first != 0 || last != 0 || total <= 0 {
			return fmt.Errorf("GET %s: invalid Content-Range %q", parsed.Host, cr)
		}
	case http.StatusOK:
		// A server may ignore Range and answer the full object; that is still
		// a usable source only when it actually returns a byte.
	default:
		return fmt.Errorf("GET %s: HTTP %d", parsed.Host, resp.StatusCode)
	}
	var one [1]byte
	if _, err := io.ReadFull(resp.Body, one[:]); err != nil {
		return fmt.Errorf("GET %s: empty or unreadable source body: %w", parsed.Host, err)
	}
	return nil
}

// sanitizeSourceProbeError keeps signed query parameters out of job errors.
func sanitizeSourceProbeError(err error, host string) error {
	if urlErr, ok := err.(*url.Error); ok {
		return fmt.Errorf("GET %s: %s", host, urlErr.Err)
	}
	return fmt.Errorf("GET %s: %s", host, err)
}
