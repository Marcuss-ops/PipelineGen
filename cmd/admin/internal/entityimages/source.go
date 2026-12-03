// Package entityimages seeds the durable PERSON image catalog from a trusted
// encyclopedia instead of a web image search.
//
// The live runtime only reuses a candidate whose source states the identity:
// a Wikipedia article for the person, and Wikimedia Commons files used by that
// article. A DuckDuckGo hit is a guess, and the fast web search that produced
// boxers for "Gianni De Gennaro" is exactly the failure this package removes.
//
// Identity here is not a model verdict: it is the page title. The article must
// resolve to the requested person, and every imported file name must carry the
// person's tokens. The candidate is then stored with the deterministic
// trusted-source verdict the catalog policy already accepts
// (entitycatalog.IsUsableCandidateQuality).
package entityimages

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// userAgent identifies this client. Wikimedia rejects requests without a
// descriptive agent, and the API-specific header is what their gateway reads.
const userAgent = "PipelineGen/1.0 (entity image catalog import; contact admin)"

// maxJSONBytes bounds one API response; maxImageBytes bounds one download.
const (
	maxJSONBytes  = 8 << 20
	maxImageBytes = 40 << 20
)

// HTTPDoer is the seam tests use to serve canned API payloads.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// SourceClient reads the article and Commons files of one identity.
type SourceClient struct {
	http HTTPDoer
	lang string
	// requestGap throttles consecutive calls: Commons answers a burst with
	// 429, and a throttled import that silently yields nothing is the failure
	// mode this command exists to avoid.
	requestGap time.Duration
	// retryAfter is the delay the last response asked for, reused by the next
	// retry attempt of the same download.
	retryAfter time.Duration
}

// ArticleImage is one image the person's article uses, resolved to
// downloadable bytes metadata.
type ArticleImage struct {
	// FileTitle is the Commons file name with namespace ("File:Name.jpg"),
	// empty when the article embeds a local (non-Commons) upload.
	FileTitle string
	SourceURL string
	PageURL   string
	Width     int
	Height    int
	MIME      string
	// Lead marks the article's representative image.
	Lead bool
}

// ArticleResolution is the identity evidence for one requested person.
type ArticleResolution struct {
	Requested string
	// Title is the resolved page title after redirects. It is the identity
	// proof this package relies on.
	Title   string
	Images  []ArticleImage
	Missing bool
}

// NewSourceClient builds a client for the given Wikipedia language.
func NewSourceClient(doer HTTPDoer, lang string) *SourceClient {
	if doer == nil {
		doer = &http.Client{Timeout: 45 * time.Second}
	}
	lang = strings.TrimSpace(strings.ToLower(lang))
	if lang == "" {
		lang = "it"
	}
	return &SourceClient{http: doer, lang: lang, requestGap: 300 * time.Millisecond}
}

// Article resolves the person's article and the images it uses. A missing
// article is reported (Missing=true), never guessed from a search.
func (c *SourceClient) Article(ctx context.Context, name string) (ArticleResolution, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return ArticleResolution{}, fmt.Errorf("entity image import: empty entity name")
	}
	resolution := ArticleResolution{Requested: name}

	params := url.Values{}
	params.Set("action", "query")
	params.Set("format", "json")
	params.Set("formatversion", "2")
	params.Set("redirects", "1")
	params.Set("titles", name)
	params.Set("prop", "pageimages|images")
	params.Set("piprop", "name|original")
	params.Set("imlimit", "200")
	endpoint := fmt.Sprintf("https://%s.wikipedia.org/w/api.php?%s", c.lang, params.Encode())

	var article articlePayload
	if err := c.getJSON(ctx, endpoint, &article); err != nil {
		return resolution, err
	}
	if len(article.Query.Pages) == 0 {
		resolution.Missing = true
		return resolution, nil
	}
	page := article.Query.Pages[0]
	if page.Missing {
		resolution.Missing = true
		return resolution, nil
	}
	resolution.Title = strings.TrimSpace(page.Title)

	seen := make(map[string]struct{}, len(page.Images)+1)
	if leadURL := strings.TrimSpace(page.Original.Source); leadURL != "" {
		fileTitle := commonsFileTitle(page.PageImage)
		resolution.Images = append(resolution.Images, ArticleImage{
			FileTitle: fileTitle,
			SourceURL: leadURL,
			PageURL:   imagePageURL(leadURL, fileTitle, c.lang, resolution.Title),
			Width:     page.Original.Width,
			Height:    page.Original.Height,
			MIME:      page.Original.Mime,
			Lead:      true,
		})
		seen[strings.ToLower(fileTitle)] = struct{}{}
	}

	// Resolve the remaining article files through Commons: only a file that
	// exists there has a stable, license-bearing source page.
	var pending []string
	for _, image := range page.Images {
		title := strings.TrimSpace(image.Title)
		if !strings.HasPrefix(strings.ToLower(title), "file:") {
			continue
		}
		if _, dup := seen[strings.ToLower(title)]; dup {
			continue
		}
		seen[strings.ToLower(title)] = struct{}{}
		pending = append(pending, title)
	}
	if len(pending) > 0 {
		infos, err := c.commonsImages(ctx, pending)
		if err != nil {
			return resolution, err
		}
		resolution.Images = append(resolution.Images, infos...)
	}
	return resolution, nil
}

// commonsImages resolves up to 50 Commons file titles in one request.
func (c *SourceClient) commonsImages(ctx context.Context, titles []string) ([]ArticleImage, error) {
	params := url.Values{}
	params.Set("action", "query")
	params.Set("format", "json")
	params.Set("formatversion", "2")
	params.Set("prop", "imageinfo")
	params.Set("iiprop", "url|size|mime")
	params.Set("titles", strings.Join(titles, "|"))
	endpoint := fmt.Sprintf("https://commons.wikimedia.org/w/api.php?%s", params.Encode())

	var payload commonsPayload
	if err := c.getJSON(ctx, endpoint, &payload); err != nil {
		return nil, err
	}
	out := make([]ArticleImage, 0, len(payload.Query.Pages))
	for _, page := range payload.Query.Pages {
		if page.Missing || len(page.ImageInfo) == 0 {
			continue
		}
		info := page.ImageInfo[0]
		sourceURL := strings.TrimSpace(info.URL)
		if sourceURL == "" {
			continue
		}
		fileTitle := strings.TrimSpace(page.Title)
		out = append(out, ArticleImage{
			FileTitle: fileTitle,
			SourceURL: sourceURL,
			PageURL:   "https://commons.wikimedia.org/wiki/" + url.PathEscape(fileTitle),
			Width:     info.Width,
			Height:    info.Height,
			MIME:      info.Mime,
		})
	}
	return out, nil
}

// Download fetches image bytes with the encyclopedia's required agent.
// A 429 is retried: the upload hosts throttle a burst, and treating the first
// throttle as a missing image is what silently empties an import.
func (c *SourceClient) Download(ctx context.Context, sourceURL string) ([]byte, error) {
	if c.requestGap > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.requestGap):
		}
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			backoff := c.retryAfter
			if backoff <= 0 {
				backoff = time.Duration(attempt) * 5 * time.Second
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
		c.retryAfter = 0
		body, retry, err := c.downloadOnce(ctx, sourceURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, lastErr
}

func (c *SourceClient) downloadOnce(ctx context.Context, sourceURL string) ([]byte, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, false, fmt.Errorf("entity image import: build download request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("entity image import: download %s: %w", sourceURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		if retry {
			// The upload host states how long to wait; guessing shorter keeps
			// the client in the throttled bucket and the image looks missing.
			c.retryAfter = retryAfterDelay(resp.Header.Get("Retry-After"))
		}
		return nil, retry, fmt.Errorf("entity image import: download %s: HTTP %d", sourceURL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, true, fmt.Errorf("entity image import: read %s: %w", sourceURL, err)
	}
	if len(body) == 0 {
		return nil, false, fmt.Errorf("entity image import: download %s: empty body", sourceURL)
	}
	if len(body) > maxImageBytes {
		return nil, false, fmt.Errorf("entity image import: download %s: larger than %d bytes", sourceURL, maxImageBytes)
	}
	return body, false, nil
}

// retryAfterDelay parses the Retry-After header (delta seconds or HTTP date)
// and caps it so one throttled response cannot park the import indefinitely.
func retryAfterDelay(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return capRetryAfter(time.Duration(seconds) * time.Second)
	}
	if when, err := http.ParseTime(value); err == nil {
		if delay := time.Until(when); delay > 0 {
			return capRetryAfter(delay)
		}
	}
	return 0
}

// capRetryAfter bounds one wait. The upload host answers a shared-IP burst with
// a ten-minute Retry-After; honouring it literally would park the whole run, so
// a candidate that is still throttled after the cap is reported and left for the
// next run instead of blocking every other entity.
func capRetryAfter(delay time.Duration) time.Duration {
	const maxWait = 20 * time.Second
	if delay > maxWait {
		return maxWait
	}
	return delay
}

func (c *SourceClient) getJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("entity image import: build request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Api-User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("entity image import: %s: %w", endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("entity image import: %s: HTTP %d", endpoint, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJSONBytes)).Decode(out); err != nil {
		return fmt.Errorf("entity image import: decode %s: %w", endpoint, err)
	}
	return nil
}

type articlePayload struct {
	Query struct {
		Pages []struct {
			Title     string `json:"title"`
			Missing   bool   `json:"missing"`
			PageImage string `json:"pageimage"`
			Original  struct {
				Source string `json:"source"`
				Width  int    `json:"width"`
				Height int    `json:"height"`
				Mime   string `json:"mime"`
			} `json:"original"`
			Images []struct {
				Title string `json:"title"`
			} `json:"images"`
		} `json:"pages"`
	} `json:"query"`
}

type commonsPayload struct {
	Query struct {
		Pages []struct {
			Title     string `json:"title"`
			Missing   bool   `json:"missing"`
			ImageInfo []struct {
				URL    string `json:"url"`
				Width  int    `json:"width"`
				Height int    `json:"height"`
				Mime   string `json:"mime"`
			} `json:"imageinfo"`
		} `json:"pages"`
	} `json:"query"`
}

// commonsFileTitle maps the API "pageimage" value (a file name without the
// namespace) to the Commons namespace form.
func commonsFileTitle(pageImage string) string {
	pageImage = strings.TrimSpace(pageImage)
	if pageImage == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(pageImage), "file:") {
		return pageImage
	}
	return "File:" + pageImage
}

// imagePageURL names the encyclopedia page the bytes belong to. A Commons
// upload gets its file page; any other host is already the article page.
func imagePageURL(sourceURL, fileTitle, lang, articleTitle string) string {
	if fileTitle != "" && strings.Contains(sourceURL, "/wikipedia/commons/") {
		return "https://commons.wikimedia.org/wiki/" + url.PathEscape(fileTitle)
	}
	if title := strings.TrimSpace(articleTitle); title != "" {
		return fmt.Sprintf("https://%s.wikipedia.org/wiki/%s", lang, url.PathEscape(strings.ReplaceAll(title, " ", "_")))
	}
	return ""
}

// importTokens folds a name or file title into comparable tokens: accents,
// case and punctuation are irrelevant, separators are not part of a token.
func importTokens(value string) []string {
	decomposed := norm.NFD.String(strings.ToLower(strings.TrimSpace(value)))
	var b strings.Builder
	for _, r := range decomposed {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Fields(b.String())
}

// FileNameStatesPerson reports whether the Commons file name carries every
// token of the canonical name, and whether it starts with the full name. Only
// a file that names the person can enter the catalog from this command: the
// article is the identity proof, the file name is the per-file check.
func FileNameStatesPerson(fileTitle, canonicalName string) (matched, leading bool) {
	have := importTokens(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(fileTitle), "File:"), "file:"))
	want := importTokens(canonicalName)
	if len(want) == 0 || len(have) < len(want) {
		return false, false
	}
	present := make(map[string]int, len(have))
	for _, token := range have {
		present[token]++
	}
	for _, token := range want {
		if present[token] == 0 {
			return false, false
		}
		present[token]--
	}
	leading = true
	for i := range want {
		if have[i] != want[i] {
			leading = false
			break
		}
	}
	return true, leading
}
