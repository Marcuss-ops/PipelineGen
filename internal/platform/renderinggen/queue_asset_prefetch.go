// queue_asset_prefetch.go — HTTP asset prefetch bridge for RenderingGen.
//
// Extracted from queue_client.go (September 2026) to keep the queue
// adapter under the 600-LOC forward-prevention gate (policy
// max_lines_per_file_strict). This file owns the object-store staging
// surface; queue_client.go retains the queue wire adapter and the
// clip-render executor.
package renderinggen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	renderqueue "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	assetmaterializer "github.com/Marcuss-ops/PipelineGen/internal/platform/assets/materializer"
	"golang.org/x/sync/errgroup"
)

// ErrAssetSourceUnavailable is returned when an asset reaches the prefetch
// bridge with neither a content-verified local file nor a fetchable URL. It is
// the typed signal that the failure is a BROKEN PRODUCER CONTRACT (a hint that
// does not match its own content address) rather than a transient cache miss:
// the previous behaviour degraded this into a silent skip, which surfaced later
// as an unexplained "cache miss" on the worker.
var ErrAssetSourceUnavailable = errors.New("renderinggen asset prefetch: no content-verified source available")

// prefetchAssets is the process-lifetime asset materializer
// (platform/assets/materializer), the repository's single owner of the
// question "do these bytes hash to this address?". It is the SAME authority
// the overlay cache and the Drive materializer use, so the prefetch bridge
// cannot disagree with them about a file's identity — and a file that is
// staged N times is read once (the underlying kernel/digest verifier is
// memoized).
var prefetchAssets = assetmaterializer.New(assetmaterializer.Options{})

// objectPresenceCache remembers content addresses the object store has already
// confirmed. A clip render repeatedly stages the SAME background, source,
// watermark and font; without this cache every clip pays another HEAD (and a
// concurrent fan-out pays several at once) before learning what the previous
// clip already proved. Objects are content-addressed and immutable, so a
// positive answer is safe to reuse for the duration of a run. Only positive
// answers are cached: an absent object can be uploaded later, so caching a
// miss would turn a recoverable first upload into a permanent failure.
const objectPresenceTTL = 30 * time.Minute

// maxObjectPresenceEntries caps the positive-presence memo. Entries expire by
// TTL but were only removed when the same key was read again; a long-lived
// process with many distinct keys grew the map without bound.
const maxObjectPresenceEntries = 50_000

type objectPresenceCache struct {
	mu      sync.Mutex
	entries map[string]time.Time
}

var objectPresence = objectPresenceCache{entries: make(map[string]time.Time)}

func objectPresenceKey(store, key string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(store), "/")) + "|" + strings.ToLower(strings.TrimSpace(key))
}

func objectKnownPresent(store, key string) bool {
	key = objectPresenceKey(store, key)
	if strings.HasSuffix(key, "|") {
		return false
	}
	objectPresence.mu.Lock()
	defer objectPresence.mu.Unlock()
	expiresAt, ok := objectPresence.entries[key]
	if !ok {
		return false
	}
	if !time.Now().Before(expiresAt) {
		delete(objectPresence.entries, key)
		return false
	}
	return true
}

func markObjectPresent(store, key string) {
	key = objectPresenceKey(store, key)
	if strings.HasSuffix(key, "|") {
		return
	}
	now := time.Now()
	objectPresence.mu.Lock()
	objectPresence.entries[key] = now.Add(objectPresenceTTL)
	if len(objectPresence.entries) > maxObjectPresenceEntries {
		// Opportunistic sweep: drop expired entries, then evict arbitrary
		// live ones until the cap holds. A positive answer is only a
		// shortcut, so evicting one costs a HEAD at worst.
		for k, expiresAt := range objectPresence.entries {
			if !now.Before(expiresAt) {
				delete(objectPresence.entries, k)
			}
		}
		for k := range objectPresence.entries {
			if len(objectPresence.entries) <= maxObjectPresenceEntries {
				break
			}
			delete(objectPresence.entries, k)
		}
	}
	objectPresence.mu.Unlock()
}

// objectStoreHTTPClient bounds every object-store HTTP call (asset
// prefetch uploads and certified-artifact downloads). Without a timeout
// a hanging store would pin the caller — and the lease it holds —
// forever.
var objectStoreHTTPClient = &http.Client{
	Timeout:   5 * time.Minute,
	Transport: objectStoreTransport(),
}

// objectStoreTransport sizes the shared connection pool for the object
// store's real concurrency. The prefetch bridge uploads up to four assets in
// parallel to the same host (errgroup.SetLimit(4)) and the same client serves
// every subsequent HEAD/PUT/GET, so the default MaxIdleConnsPerHost=2 would
// close and rebuild connections between jobs. A larger idle pool keeps the
// concurrent transfers on reused keep-alive connections instead of paying a
// fresh TCP (and TLS, when configured) handshake per request.
func objectStoreTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 64
	transport.MaxIdleConnsPerHost = 32
	return transport
}

// NewHTTPAssetPrefetcher bridges durable image bindings (verified
// remote URL) into RenderingGen's content-addressed object store. The
// queue worker accepts hashes only; PipelineGen must stage a
// cache-miss asset before enqueueing the render job.
func NewHTTPAssetPrefetcher(storeURL string) *AssetPrefetcher {
	storeURL = strings.TrimRight(strings.TrimSpace(storeURL), "/")
	return NewAssetPrefetcher(func(ctx context.Context, assets []renderqueue.RenderQueueAsset) error {
		// Heal the shared font fleet before staging this job's own assets. The
		// store's retention can evict fonts that no single job manifest
		// references, and a missing font then fails EVERY localized render with
		// "workspace: resolve <sha>: object not found" (ticket 27). The bundled
		// bytes are the producer's, so the producer is the only actor that can
		// restore them without operator intervention. Best-effort on purpose: a
		// store that is genuinely down is reported by the per-asset stage below.
		_ = ensureBundledFontObjects(ctx, storeURL)
		var group errgroup.Group
		group.SetLimit(4)
		seen := make(map[string]struct{}, len(assets))
		for _, asset := range assets {
			asset := asset
			localPath := strings.TrimSpace(asset.LocalPath)
			downloadURL := asset.SourceURL
			if downloadURL == "" {
				downloadURL = asset.URL
			}
			// Official RenderingGen presets reference their font by canonical
			// logical path. That path is intentionally not an HTTP source and
			// LocalPath is producer-only, so resolve it against the configured
			// asset bundle before deciding whether the asset is stageable.
			// Without this bridge the font reaches the queue manifest but is
			// silently skipped by prefetch, leaving the worker with a cache miss.
			if localPath == "" {
				if fontID, ok := canonicalFontAssetID(downloadURL); ok {
					font, err := ResolveFontAsset(fontID)
					if err != nil {
						return fmt.Errorf("resolve preset font %q: %w", downloadURL, err)
					}
					localPath = font.LocalPath
				}
			}
			// The canonical identity is the only digest spelling; the local `Hash`
			// lower-casing that used to live here is the projection's job now.
			identity := asset.Ref()
			if !identity.HasContentAddress() ||
				(localPath == "" && strings.TrimSpace(downloadURL) == "") ||
				(localPath == "" && !strings.HasPrefix(downloadURL, "http")) {
				continue
			}
			hash := identity.SHA256
			if _, ok := seen[hash]; ok {
				continue
			}
			seen[hash] = struct{}{}
			group.Go(func() error {
				present, err := objectStored(ctx, storeURL, hash)
				if err != nil {
					return err
				}
				if present {
					return nil
				}
				// The content address is the ONLY source of truth. Prefer the
				// store's pending staging session for a local hint: the file is
				// read once, the store hashes the same stream, and nothing is
				// visible until the client has compared that digest and finalized.
				// A stale hint is aborted with DELETE and falls through to the
				// verified download source, so wrong bytes are never published.
				localStagingUnsupported := false
				var localStageErr error
				if info, statErr := os.Stat(localPath); statErr == nil && info.Mode().IsRegular() {
					finalized, stageErr := stageLocalPrefetch(ctx, storeURL, hash, localPath, info.Size())
					if finalized {
						return nil
					}
					if stageErr == nil {
						localStagingUnsupported = true
					} else {
						localStageErr = stageErr
					}
				}
				// A backend without the staging route keeps the old memoized
				// pre-verification; its direct PUT must never receive an
				// unverified hint.
				if localStagingUnsupported {
					if verifiedLocalPath(localPath, hash) != "" {
						if err := streamPutFile(ctx, storeURL, hash, localPath); err != nil {
							return prefetchStageError(hash, "local:"+localPath, err)
						}
						return nil
					}
				}
				if localStageErr != nil && !strings.HasPrefix(strings.TrimSpace(downloadURL), "http") {
					if errors.Is(localStageErr, errPrefetchStagingMismatch) {
						return fmt.Errorf("%w: asset %s (local hint %q rejected, url %q)",
							ErrAssetSourceUnavailable, hash, localPath, downloadURL)
					}
					return prefetchStageError(hash, "local:"+localPath, localStageErr)
				}
				if !strings.HasPrefix(strings.TrimSpace(downloadURL), "http") {
					return fmt.Errorf("%w: asset %s (local hint %q rejected, url %q)",
						ErrAssetSourceUnavailable, hash, localPath, downloadURL)
				}
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
				if err != nil {
					return fmt.Errorf("asset %s request: %w", hash, err)
				}
				resp, err := objectStoreHTTPClient.Do(req)
				if err != nil {
					return fmt.Errorf("asset %s download: %w", hash, err)
				}
				if resp.StatusCode < 200 || resp.StatusCode >= 300 {
					_ = resp.Body.Close()
					return fmt.Errorf("asset %s download: HTTP %d", hash, resp.StatusCode)
				}
				// Single-pass: stream remote → object store without temp file.
				err = streamPutReader(ctx, storeURL, hash, resp.Body, resp.ContentLength)
				_ = resp.Body.Close()
				if err != nil {
					return prefetchStageError(hash, downloadURL, err)
				}
				return nil
			})
		}
		return group.Wait()
	})
}

// verifiedLocalPath returns path only when the file exists AND its bytes hash
// to the expected content address. Every other outcome — empty hint, missing
// file, unreadable file, digest mismatch — returns the empty string, so a
// caller can never publish unverified bytes under a content address. The
// verification itself is delegated to the canonical materializer: this bridge
// must not own a second opinion on what "these bytes hash to this address"
// means.
func verifiedLocalPath(path, expectedHash string) string {
	path = strings.TrimSpace(path)
	if path == "" || strings.TrimSpace(expectedHash) == "" {
		return ""
	}
	if !prefetchAssets.Matches(path, expectedHash) {
		return ""
	}
	return path
}

func canonicalFontAssetID(path string) (string, bool) {
	cleaned := strings.TrimSpace(filepath.Clean(path))
	for id, rel := range canonicalFonts {
		if cleaned == rel || cleaned == filepath.Join("fonts", filepath.Base(rel)) || cleaned == filepath.Base(rel) {
			return id, true
		}
	}
	return "", false
}

// objectStoreToken returns the shared bearer token for the object store when
// configured (REL-01 coordinated auth). Empty means the store runs open
// (local/dev posture); callers must not fabricate a credential.
func objectStoreToken() string {
	return strings.TrimSpace(os.Getenv("OBJECTSTORE_TOKEN"))
}

func setObjectStoreAuth(req *http.Request) {
	if tok := objectStoreToken(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
}

// objectStored reports whether the object store already holds key,
// using HEAD so no bytes cross the wire. 404/405 means absent;
// transport errors or other statuses fail closed.
func objectStored(ctx context.Context, store, key string) (bool, error) {
	if objectKnownPresent(store, key) {
		return true, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, store+"/objects/"+key, nil)
	if err != nil {
		return false, err
	}
	setObjectStoreAuth(req)
	resp, err := objectStoreHTTPClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("head %s: %w", key, err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		markObjectPresent(store, key)
		return true, nil
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return false, nil
	default:
		return false, fmt.Errorf("head %s: HTTP %d", key, resp.StatusCode)
	}
}

// bundledFontsEnsured memoizes the canonical font fleet per object store. Font
// bytes are immutable and content-addressed, so one successful pass per process
// is enough; a failed pass evicts its entry so the next job retries the heal
// instead of trusting a half-restored fleet.
var bundledFontsEnsured sync.Map

// ensureBundledFontObjects re-uploads every canonical bundled font the object
// store no longer holds. It is the self-healing half of the font contract: the
// local asset bundle is the source of truth, and the object store is only a
// cache of it, so a retention sweep that drops a font cannot permanently break
// renders.
func ensureBundledFontObjects(ctx context.Context, storeURL string) error {
	storeURL = strings.TrimRight(strings.TrimSpace(storeURL), "/")
	if storeURL == "" {
		return nil
	}
	once, _ := bundledFontsEnsured.LoadOrStore(storeURL, &sync.Once{})
	var healErr error
	once.(*sync.Once).Do(func() {
		ids := make([]string, 0, len(canonicalFonts))
		for id := range canonicalFonts {
			ids = append(ids, id)
		}
		// Deterministic order: the same fleet, the same request sequence, in
		// every process (diagnostics must not depend on map iteration).
		sort.Strings(ids)
		for _, id := range ids {
			font, err := ResolveFontAsset(id)
			if err != nil {
				healErr = fmt.Errorf("resolve bundled font %s: %w", id, err)
				return
			}
			present, err := objectStored(ctx, storeURL, font.Hash)
			if err != nil {
				healErr = err
				return
			}
			if present {
				continue
			}
			if err := streamPutFile(ctx, storeURL, font.Hash, font.LocalPath); err != nil {
				healErr = prefetchStageError(font.Hash, "bundled:"+font.LocalPath, err)
				return
			}
		}
	})
	if healErr != nil {
		bundledFontsEnsured.Delete(storeURL)
	}
	return healErr
}

// errPrefetchStagingMismatch means the staging server hashed the local bytes
// and they do not name the requested content address. It is deterministic: the
// pending object is deleted and the caller must not retry the same hint.
var errPrefetchStagingMismatch = errors.New("asset prefetch: local bytes do not match content address")

// stageLocalPrefetch uses the object store's pending staging session so a
// local asset is read ONCE: PUT /objects/staging/{session} hashes the stream
// server-side, the client compares the returned digest before finalize, and a
// mismatch is deleted while still pending. finalize=true means the object is
// now visible under key. finalized=false with a nil error means the backend
// does not expose the staging route (404/405), so the caller keeps the classic
// verified pre-hash + direct PUT path.
func stageLocalPrefetch(ctx context.Context, store, key, path string, size int64) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("open staged local asset %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	session := fmt.Sprintf("prefetch-%s-%d", key, time.Now().UnixNano())
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, store+"/objects/staging/"+session, file)
	if err != nil {
		return false, err
	}
	req.ContentLength = size
	setObjectStoreAuth(req)
	resp, err := objectStoreHTTPClient.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return false, nil
	}
	if resp.StatusCode != http.StatusCreated {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return false, &objectStorePutError{StatusCode: resp.StatusCode, Detail: strings.TrimSpace(string(detail))}
	}
	var staged struct {
		SHA256    string `json:"sha256"`
		SizeBytes int64  `json:"size_bytes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&staged); err != nil {
		abortPrefetchStaged(ctx, store, session)
		return false, fmt.Errorf("decode staged asset response: %w", err)
	}
	if !strings.EqualFold(staged.SHA256, key) || staged.SizeBytes != size {
		abortPrefetchStaged(ctx, store, session)
		return false, errPrefetchStagingMismatch
	}

	finalizeBody, _ := json.Marshal(map[string]string{"sha256": strings.ToLower(key)})
	finalize, err := http.NewRequestWithContext(ctx, http.MethodPost,
		store+"/objects/staging/"+session+"/finalize", strings.NewReader(string(finalizeBody)))
	if err != nil {
		abortPrefetchStaged(ctx, store, session)
		return false, err
	}
	finalize.Header.Set("Content-Type", "application/json")
	setObjectStoreAuth(finalize)
	finalizeResp, err := objectStoreHTTPClient.Do(finalize)
	if err != nil {
		abortPrefetchStaged(ctx, store, session)
		return false, err
	}
	defer func() { _ = finalizeResp.Body.Close() }()
	if finalizeResp.StatusCode == http.StatusNotFound || finalizeResp.StatusCode == http.StatusMethodNotAllowed {
		abortPrefetchStaged(ctx, store, session)
		return false, nil
	}
	if finalizeResp.StatusCode != http.StatusCreated {
		detail, _ := io.ReadAll(io.LimitReader(finalizeResp.Body, 512))
		abortPrefetchStaged(ctx, store, session)
		return false, &objectStorePutError{StatusCode: finalizeResp.StatusCode, Detail: strings.TrimSpace(string(detail))}
	}
	markObjectPresent(store, key)
	return true, nil
}

// abortPrefetchStaged discards a pending staging object. Best-effort by
// contract: the pending workspace is private and never visible under the
// content address, so cleanup failure must not replace the real error.
func abortPrefetchStaged(ctx context.Context, store, session string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, store+"/objects/staging/"+session, nil)
	if err != nil {
		return
	}
	setObjectStoreAuth(req)
	resp, err := objectStoreHTTPClient.Do(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

// streamPutFile uploads a local file to the object store without
// loading it into RAM or reading it twice.
func streamPutFile(ctx context.Context, store, key, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	return streamPutReader(ctx, store, key, file, info.Size())
}

// objectStorePutError preserves the store's response to an upload. The status
// code is policy input, not decoration: a 422 means the store recomputed the
// digest and refused to keep bytes that do not match the requested address,
// which no retry can repair.
type objectStorePutError struct {
	StatusCode int
	Detail     string
}

func (e *objectStorePutError) Error() string {
	if e.Detail == "" {
		return fmt.Sprintf("HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Detail)
}

// prefetchStageError annotates a failed object-store upload with the content
// address and the source the bytes came from, and types the one deterministic
// case: the store verified the upload against the address and rejected it.
// Without this type a content-address mismatch travels as an untyped HTTP
// string, gets retried as if it were a transient store failure, and is only
// recognised when the same asset is rejected again on the next attempt.
func prefetchStageError(hash, source string, err error) error {
	var putErr *objectStorePutError
	if errors.As(err, &putErr) && putErr.StatusCode == http.StatusUnprocessableEntity {
		detail := putErr.Detail
		if detail == "" {
			detail = "object store rejected the uploaded bytes for this content address"
		}
		return fmt.Errorf("asset %s from %q: %w (HTTP 422: %s)",
			hash, source, kernelasset.ErrContentAddressMismatch, detail)
	}
	return fmt.Errorf("asset %s stage from %q: %w", hash, source, err)
}

// streamPutReader uploads a streaming reader to the object store.
// When size >= 0 it is sent as ContentLength; otherwise chunked.
func streamPutReader(ctx context.Context, store, key string, r io.Reader, size int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, store+"/objects/"+key, r)
	if err != nil {
		return err
	}
	setObjectStoreAuth(req)
	if size >= 0 {
		req.ContentLength = size
	}
	resp, err := objectStoreHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// The store explains a rejected address in the body; keep a bounded
		// prefix so the operator sees which digest tripped the check.
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return &objectStorePutError{
			StatusCode: resp.StatusCode,
			Detail:     strings.TrimSpace(string(detail)),
		}
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	// The store accepted the bytes under this content address, so every
	// remaining clip in the run can skip the HEAD probe for it.
	markObjectPresent(store, key)
	return nil
}
