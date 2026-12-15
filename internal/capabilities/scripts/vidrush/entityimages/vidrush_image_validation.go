package entityimages

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/imageverify"

	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

const vidRushImageUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

var (
	ErrVidRushImageTooLarge = imageverify.ErrImageTooLarge
	ErrVidRushImageInvalid  = imageverify.ErrImageInvalid
	ErrVidRushImageCollage  = imageverify.ErrImageCollage
	ErrVidRushSSRFBlocked   = errors.New("vidrush remote image URL blocked by SSRF policy")
	vidRushImageTransport   = newVidRushImageTransport()
)

func newVidRushImageTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxIdleConns = 100
	transport.MaxIdleConnsPerHost = 4
	transport.IdleConnTimeout = 90 * time.Second
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, fmt.Errorf("vidrush image: invalid upstream address: %w", err)
		}
		if err := validateVidRushResolvedHost(ctx, host); err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil || len(ips) == 0 {
			if err == nil {
				err = ErrVidRushSSRFBlocked
			}
			return nil, fmt.Errorf("vidrush image: resolve upstream: %w", err)
		}
		for _, resolved := range ips {
			if isVidRushPrivateIP(resolved.IP) {
				continue
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
		}
		return nil, ErrVidRushSSRFBlocked
	}
	return transport
}

// VidRushImagePolicy is deliberately conservative and CPU-friendly. The
// policy is shared by web-image and generated-image verification.
type VidRushImagePolicy = imageverify.Policy

func DefaultVidRushImagePolicy() VidRushImagePolicy { return imageverify.DefaultPolicy() }

func NormalizeVidRushImagePolicy(policy VidRushImagePolicy) VidRushImagePolicy {
	return imageverify.NormalizePolicy(policy)
}

// WithinPixelBudget reports whether the declared dimensions fit the decode
// budget. It is a header check only; it never allocates the pixel buffer.

// AcceptsDimensions applies the orientation-aware minimum: long side, short
// side, area and aspect ratio. A portrait 600x900 passes; a 1200x300 banner
// and a tiny 320x240 thumbnail fail. It does not apply the upper pixel bound;
// callers check WithinPixelBudget separately so a bomb maps to "too large"
// rather than "invalid".

// ValidateVidRushRemoteImageURL rejects non-web schemes, credentials,
// loopback and literal private/link-local addresses before any request is
// made. The HTTP client below repeats this check after every redirect.
func ValidateVidRushRemoteImageURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.Hostname() == "" {
		return ErrVidRushSSRFBlocked
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.User != nil {
		return ErrVidRushSSRFBlocked
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if config.IsLoopbackHost(host) || host == "metadata.google.internal" {
		return ErrVidRushSSRFBlocked
	}
	if ip := net.ParseIP(host); ip != nil && isVidRushPrivateIP(ip) {
		return ErrVidRushSSRFBlocked
	}
	return nil
}

func isVidRushPrivateIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

// DownloadVidRushImageForCandidate carries the result page as a referrer when
// the image host requires a normal browser-like navigation context. The image
// URL itself still goes through the same SSRF, size, MIME and redirect guards.
// ProviderImageHTTPClient is the bounded client for provider image downloads.
// It exists so call sites stop passing http.DefaultClient — which has no
// timeout at all — for a fetch that can hang on a slow origin.
var providerImageHTTPClient = &http.Client{
	Timeout: 60 * time.Second,
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	},
}

// ProviderImageHTTPClient returns the shared bounded client for image fetches.
func ProviderImageHTTPClient() *http.Client { return providerImageHTTPClient }

func DownloadVidRushImageForCandidate(ctx context.Context, client *http.Client, candidate scriptpkg.SegmentAssetCandidate, policy VidRushImagePolicy) ([]byte, string, error) {
	rawURL := strings.TrimSpace(candidate.SourceURL)
	if rawURL == "" {
		rawURL = strings.TrimSpace(candidate.PreviewURL)
	}
	return downloadVidRushImage(ctx, client, rawURL, candidate.SourcePageURL, policy)
}

func downloadVidRushImage(ctx context.Context, client *http.Client, rawURL, sourcePageURL string, policy VidRushImagePolicy) ([]byte, string, error) {
	if err := ValidateVidRushRemoteImageURL(rawURL); err != nil {
		return nil, "", err
	}
	if err := validateVidRushResolvedHost(ctx, rawURL); err != nil {
		return nil, "", err
	}
	policy = NormalizeVidRushImagePolicy(policy)
	if client == nil {
		client = &http.Client{}
	}
	copyClient := *client
	copyClient.Timeout = policy.Timeout
	// Reuse a shared transport so repeated image hosts benefit from pooled
	// connections. Its dialer validates the resolved address at connect time;
	// caller transports and environment proxies cannot bypass the SSRF policy.
	copyClient.Transport = vidRushImageTransport
	copyClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > policy.MaxRedirects {
			return fmt.Errorf("vidrush image: maximum redirects exceeded")
		}
		if err := ValidateVidRushRemoteImageURL(req.URL.String()); err != nil {
			return err
		}
		return validateVidRushResolvedHost(req.Context(), req.URL.String())
	}
	// A bounded GET performs the authoritative validation in one request.
	// HEAD was only advisory, added latency and often disagreed with the bytes
	// actually served by image CDNs.
	request, err := NewVidRushImageRequest(ctx, rawURL, sourcePageURL)
	if err != nil {
		return nil, "", err
	}
	response, err := copyClient.Do(request)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, "", fmt.Errorf("vidrush image: upstream status %d", response.StatusCode)
	}
	if response.ContentLength > policy.MaxBytes {
		return nil, "", ErrVidRushImageTooLarge
	}
	limited := io.LimitReader(response.Body, policy.MaxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > policy.MaxBytes {
		return nil, "", ErrVidRushImageTooLarge
	}
	mime := http.DetectContentType(data)
	if !allowedVidRushImageMIME(mime) {
		return nil, mime, ErrVidRushImageInvalid
	}
	declared := strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0])
	if declared != "" && declared != "application/octet-stream" && !strings.EqualFold(declared, mime) {
		return nil, declared, ErrVidRushImageInvalid
	}
	return data, mime, nil
}

func NewVidRushImageRequest(ctx context.Context, rawURL, sourcePageURL string) (*http.Request, error) {
	return newVidRushImageRequestMethod(ctx, http.MethodGet, rawURL, sourcePageURL)
}

func newVidRushImageRequestMethod(ctx context.Context, method, rawURL, sourcePageURL string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", vidRushImageUserAgent)
	// Advertise only formats the verifier can decode. CDNs honour AVIF in
	// Accept and serve it for a .jpg URL; the Go decoder cannot verify AVIF,
	// so requesting it turns valid candidates into ErrVidRushImageInvalid.
	request.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif")
	request.Header.Set("Accept-Language", "en-US,en;q=0.8")
	if strings.TrimSpace(sourcePageURL) != "" && ValidateVidRushRemoteImageURL(sourcePageURL) == nil {
		request.Header.Set("Referer", sourcePageURL)
	}
	return request, nil
}

func validateVidRushResolvedHost(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return ErrVidRushSSRFBlocked
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if !strings.Contains(raw, "://") {
		host = strings.TrimSuffix(strings.ToLower(raw), ".")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isVidRushPrivateIP(ip) {
			return ErrVidRushSSRFBlocked
		}
		return nil
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("vidrush image: resolve host: %w", err)
	}
	if len(addresses) == 0 {
		return ErrVidRushSSRFBlocked
	}
	for _, address := range addresses {
		if isVidRushPrivateIP(address.IP) {
			return ErrVidRushSSRFBlocked
		}
	}
	return nil
}

// VerifyVidRushImageBytes performs the deterministic technical checks after
// acquisition. It does not assert rights: rights are a separate policy input.
func VerifyVidRushImageBytes(candidate scriptpkg.SegmentAssetCandidate, data []byte, mime string, policy VidRushImagePolicy) (scriptports.VerifiedArtifact, error) {
	return imageverify.VerifyBytes(candidate, data, mime, policy)
}

// VerifyVidRushImageFile is the file-based bridge used by providers that
// stage bytes on disk. It intentionally shares all validation with the byte
// path and never writes database state.
//
// A valid JPEG/PNG is verified in place and never rewritten: the path may be
// an immutable CAS object or a provider's verified archive. Formats that the
// renderer cannot consume are converted into a fresh temporary file, and the
// caller finalizes verified.LocalPath rather than the input path.
func VerifyVidRushImageFile(candidate scriptpkg.SegmentAssetCandidate, path string, policy VidRushImagePolicy) (scriptports.VerifiedArtifact, error) {
	policy = NormalizeVidRushImagePolicy(policy)
	info, err := os.Stat(path)
	if err != nil {
		return scriptports.VerifiedArtifact{}, err
	}
	if info.Size() <= 0 || info.Size() > policy.MaxBytes {
		return scriptports.VerifiedArtifact{}, ErrVidRushImageTooLarge
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return scriptports.VerifiedArtifact{}, err
	}
	mime := http.DetectContentType(data)
	verifiedPath := path
	if mime != "image/jpeg" && mime != "image/png" {
		canonical, canonicalMIME, canonicalErr := canonicalizeVidRushImageBytes(data, policy)
		if canonicalErr != nil {
			return scriptports.VerifiedArtifact{}, canonicalErr
		}
		tmp, createErr := os.CreateTemp("", "vidrush-canonical-*")
		if createErr != nil {
			return scriptports.VerifiedArtifact{}, createErr
		}
		verifiedPath = tmp.Name()
		if _, writeErr := tmp.Write(canonical); writeErr != nil {
			_ = tmp.Close()
			_ = os.Remove(verifiedPath)
			return scriptports.VerifiedArtifact{}, writeErr
		}
		if closeErr := tmp.Close(); closeErr != nil {
			_ = os.Remove(verifiedPath)
			return scriptports.VerifiedArtifact{}, closeErr
		}
		data, mime = canonical, canonicalMIME
	}
	verified, err := VerifyVidRushImageBytes(candidate, data, mime, policy)
	if err != nil {
		if verifiedPath != path {
			_ = os.Remove(verifiedPath)
		}
		return scriptports.VerifiedArtifact{}, err
	}
	verified.LocalPath = verifiedPath
	verified.Candidate.LocalPath = verifiedPath
	return verified, nil
}

// CanonicalizeVidRushImageFile is a compatibility validation shim. It never
// changes the source file; VerifyVidRushImageFile owns any required conversion
// and returns the new temporary path. CAS paths are rejected explicitly so a
// future caller cannot accidentally restore the old in-place mutation.
func CanonicalizeVidRushImageFile(path string, policy VidRushImagePolicy) error {
	policy = NormalizeVidRushImagePolicy(policy)
	if IsCASContentAddressPath(path) {
		return fmt.Errorf("vidrush image: refusing to mutate immutable CAS object %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, _, err = canonicalizeVidRushImageBytes(data, policy)
	return err
}

func canonicalizeVidRushImageBytes(data []byte, policy VidRushImagePolicy) ([]byte, string, error) {
	if len(data) == 0 || int64(len(data)) > policy.MaxBytes {
		return nil, "", ErrVidRushImageTooLarge
	}
	config, _, err := digest.DecodeImageConfigBounded(data, policy.MaxPixels)
	if err != nil {
		if errors.Is(err, digest.ErrImagePixelBudget) {
			return nil, "", ErrVidRushImageTooLarge
		}
		return nil, "", ErrVidRushImageInvalid
	}
	if !policy.AcceptsDimensions(config.Width, config.Height) {
		return nil, "", ErrVidRushImageInvalid
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", ErrVidRushImageInvalid
	}
	if format == "jpeg" {
		return data, "image/jpeg", nil
	}
	if format == "png" {
		return data, "image/png", nil
	}
	img, _, err := digest.DecodeImageBounded(data, policy.MaxPixels)
	if err != nil {
		if errors.Is(err, digest.ErrImagePixelBudget) {
			return nil, "", ErrVidRushImageTooLarge
		}
		return nil, "", ErrVidRushImageInvalid
	}
	opaque := true
	if probe, ok := img.(interface{ Opaque() bool }); ok {
		opaque = probe.Opaque()
	}
	var encoded bytes.Buffer
	mime := "image/jpeg"
	if !opaque {
		mime = "image/png"
		err = png.Encode(&encoded, img)
	} else {
		err = jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 90})
	}
	if err != nil || encoded.Len() == 0 || int64(encoded.Len()) > policy.MaxBytes {
		return nil, "", ErrVidRushImageInvalid
	}
	return encoded.Bytes(), mime, nil
}

// IsCASContentAddressPath is the fallback shape check for callers without a
// cas.Store. The canonical layout is root/<sha[0:2]>/<sha[2:4]>/<sha>
// (internal/platform/cas/store.go): the grandparent is the first shard, the
// parent is the second. The branch implementation had these two swapped.
func IsCASContentAddressPath(path string) bool {
	base := filepath.Base(filepath.Clean(path))
	if len(base) != 64 {
		return false
	}
	for _, char := range base {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')) {
			return false
		}
	}
	parent := filepath.Base(filepath.Dir(filepath.Clean(path)))
	grandparent := filepath.Base(filepath.Dir(filepath.Dir(filepath.Clean(path))))
	return grandparent == base[:2] && parent == base[2:4]
}

func allowedVidRushImageMIME(mime string) bool {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0])) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}
