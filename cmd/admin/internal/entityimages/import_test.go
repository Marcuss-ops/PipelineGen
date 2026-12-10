package entityimages

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush"
)

func TestFileNameStatesPerson(t *testing.T) {
	cases := []struct {
		file, name string
		matched    bool
		leading    bool
	}{
		{"File:Mario_Mori.JPG", "Mario Mori", true, true},
		{"File:Mario Mori.JPG", "Mario Mori", true, true},
		{"File:Mori_Mario_2019.jpg", "Mario Mori", true, false},
		{"File:Gianni De Gennaro (cropped).jpg", "Gianni De Gennaro", true, true},
		{"File:Giovanni De Gennaro.jpg", "Gianni De Gennaro", false, false},
		{"File:Mario Mori.JPG", "Mario Mori Rossi", false, false},
		{"File:Festival di Open 2024 46.jpg", "Nicola Gratteri", false, false},
		{"File:D'Amato Giovanni.jpg", "Giovanni D'Amato", true, false},
	}
	for _, tc := range cases {
		matched, leading := FileNameStatesPerson(tc.file, tc.name)
		if matched != tc.matched || leading != tc.leading {
			t.Errorf("FileNameStatesPerson(%q, %q) = (%v,%v), want (%v,%v)",
				tc.file, tc.name, matched, leading, tc.matched, tc.leading)
		}
	}
}

// TestCommonsFilePageNamesPerson is the regression for the zero-portrait
// failure: a Commons file page title ends with the media extension, and the
// one shared identity gate must still recognise the person it names.
func TestCommonsFilePageNamesPerson(t *testing.T) {
	if reason := vidrush.PersonImageSourceIdentityFailure("Mario Mori", "", "https://commons.wikimedia.org/wiki/File:Mario_Mori.JPG"); reason != "" {
		t.Fatalf("correct Commons file page was rejected: %s", reason)
	}
	if reason := vidrush.PersonImageSourceIdentityFailure("Nicola Gratteri", "", "https://commons.wikimedia.org/wiki/File:Festival_di_Open_2024_46.jpg"); reason == "" {
		t.Fatal("an unrelated file page was accepted")
	}
}

func TestTextNamesPersonAllowsRedirectSpelling(t *testing.T) {
	if !textNamesPerson("Gian Carlo Caselli", "Giancarlo Caselli") {
		t.Fatal("a redirect that splits a given name was rejected")
	}
	if textNamesPerson("Giovanni Falcone", "Paolo Borsellino") {
		t.Fatal("an unrelated article was accepted")
	}
}

func TestArticleResolvesLeadAndCommonsFiles(t *testing.T) {
	client := NewSourceClient(roundTripDoer(func(req *http.Request) (*http.Response, error) {
		var payload any
		switch {
		case strings.Contains(req.URL.Host, "it.wikipedia.org"):
			payload = map[string]any{"query": map[string]any{"pages": []any{map[string]any{
				"title":     "Mario Mori",
				"pageimage": "Mario Mori.JPG",
				"original":  map[string]any{"source": "https://upload.wikimedia.org/wikipedia/commons/0/07/Mario_Mori.JPG", "width": 3648, "height": 2736, "mime": "image/jpeg"},
				"images": []any{
					map[string]any{"title": "File:Mario Mori.JPG"},
					map[string]any{"title": "File:Flag of Italy.svg"},
				},
			}}}}
		case strings.Contains(req.URL.Host, "commons.wikimedia.org"):
			payload = map[string]any{"query": map[string]any{"pages": []any{map[string]any{
				"title": "File:Flag of Italy.svg",
				"imageinfo": []any{map[string]any{
					"url": "https://upload.wikimedia.org/wikipedia/commons/0/03/Flag_of_Italy.svg", "width": 1500, "height": 1000, "mime": "image/svg+xml",
				}},
			}}}}
		default:
			t.Fatalf("unexpected host %s", req.URL.Host)
		}
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}}, nil
	}), "it")

	article, err := client.Article(context.Background(), "Mario Mori")
	if err != nil {
		t.Fatalf("Article: %v", err)
	}
	if article.Missing || article.Title != "Mario Mori" {
		t.Fatalf("unexpected resolution: %+v", article)
	}
	if len(article.Images) != 2 {
		t.Fatalf("images = %d, want 2 (lead + one Commons file, no duplicate)", len(article.Images))
	}
	lead := article.Images[0]
	if !lead.Lead || lead.Width != 3648 || lead.PageURL != "https://commons.wikimedia.org/wiki/File:Mario%20Mori.JPG" {
		t.Fatalf("unexpected lead image: %+v", lead)
	}
	if article.Images[1].MIME != "image/svg+xml" {
		t.Fatalf("commons MIME was not carried: %+v", article.Images[1])
	}
}

func TestMissingArticleIsReported(t *testing.T) {
	client := NewSourceClient(roundTripDoer(func(*http.Request) (*http.Response, error) {
		body := []byte(`{"query":{"pages":[{"title":"Guido Longo","missing":true}]}}`)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}}, nil
	}), "it")
	article, err := client.Article(context.Background(), "Guido Longo")
	if err != nil {
		t.Fatalf("Article: %v", err)
	}
	if !article.Missing {
		t.Fatalf("missing article was not reported: %+v", article)
	}
}

// TestOrderCandidatesKeepsTheCatalogFloorAndRanksTheLeadFirst is the contract of
// a proposal: size and media type are decided by the tool, identity is not. An
// unnamed image stays in the proposal (a plaque is named, a portrait is often
// not), it is merely ranked after the lead image.
func TestOrderCandidatesKeepsTheCatalogFloorAndRanksTheLeadFirst(t *testing.T) {
	report := entityReport{Entity: "Gianni De Gennaro"}
	images := []ArticleImage{
		{FileTitle: "File:Giovanni De Gennaro (cropped).jpg", SourceURL: "https://upload.wikimedia.org/wikipedia/commons/2/2a/Giovanni_De_Gennaro_%28cropped%29.jpg", PageURL: "https://commons.wikimedia.org/wiki/File:Giovanni_De_Gennaro_(cropped).jpg", Width: 245, Height: 355, MIME: "image/jpeg"},
		{FileTitle: "File:Anagrafe.jpg", SourceURL: "https://upload.wikimedia.org/wikipedia/commons/a/ab/Anagrafe.jpg", PageURL: "https://commons.wikimedia.org/wiki/File:Anagrafe.jpg", Width: 2000, Height: 1500, MIME: "image/jpeg"},
		{FileTitle: "File:Gianni_De_Gennaro_2015.jpg", SourceURL: "https://upload.wikimedia.org/wikipedia/commons/a/ab/Gianni_De_Gennaro_2015.jpg", PageURL: "https://commons.wikimedia.org/wiki/File:Gianni_De_Gennaro_2015.jpg", Width: 1200, Height: 900, MIME: "image/jpeg", Lead: true},
	}
	accepted := orderCandidates("Gianni De Gennaro", images, &report)
	if len(accepted) != 2 {
		t.Fatalf("candidates = %d, want the two large images: %+v", len(accepted), accepted)
	}
	if !accepted[0].Lead {
		t.Fatalf("lead image is not first: %+v", accepted[0])
	}
	if len(report.Skipped) != 1 {
		t.Fatalf("skipped = %d, want 1 size rejection: %+v", len(report.Skipped), report.Skipped)
	}
}

func TestReviewDocumentRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.json")
	if doc, err := loadReview(path); err != nil || doc != nil {
		t.Fatalf("absent document = (%v,%v), want (nil,nil)", doc, err)
	}
	doc := &reviewDoc{Schema: reviewSchema, Entities: map[string]reviewEntity{
		"Paolo Borsellino": {CanonicalEntityID: "person:paolo-borsellino", Requested: 3, Candidates: []reviewCandidate{
			{SourceURL: "https://upload.wikimedia.org/a.jpg", Width: 1944, Height: 2592, SHA256: strings.Repeat("a", 64)},
		}},
	}}
	if err := writeReview(path, doc); err != nil {
		t.Fatalf("writeReview: %v", err)
	}
	loaded, err := loadReview(path)
	if err != nil || loaded == nil {
		t.Fatalf("loadReview = (%v,%v)", loaded, err)
	}
	if names := reviewEntityNames(loaded); len(names) != 1 || names[0] != "Paolo Borsellino" {
		t.Fatalf("entity names = %v", names)
	}
	if !loaded.Entities["Paolo Borsellino"].Candidates[0].Approved == false {
		t.Fatal("a proposal must never start approved")
	}
	if err := os.WriteFile(path, []byte(`{"schema":"other"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadReview(path); err == nil {
		t.Fatal("a document with an unknown schema was accepted")
	}
}

func TestTrustedSourceRequiresSourceIdentityEvidence(t *testing.T) {
	cases := []struct {
		name      string
		candidate reviewCandidate
		want      bool
	}{
		{"article lead", reviewCandidate{Lead: true}, true},
		{"file name states the person", reviewCandidate{NameMatch: true}, true},
		{"commons category or depicts", reviewCandidate{TrustedSource: true}, true},
		{"plain article illustration", reviewCandidate{FileTitle: "File:Stadio Olimpico.jpg"}, false},
	}
	for _, tc := range cases {
		if got := candidateTrustedBySource(tc.candidate); got != tc.want {
			t.Fatalf("%s: candidateTrustedBySource = %t, want %t", tc.name, got, tc.want)
		}
	}
}

func TestTrustedSourceReviewDocumentRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trusted.json")
	doc := &reviewDoc{Schema: reviewSchema, Entities: map[string]reviewEntity{
		"Belén Rodríguez": {CanonicalEntityID: "person:bel-n-rodr-guez", Requested: 15, Candidates: []reviewCandidate{
			{SourceURL: "https://upload.wikimedia.org/b.jpg", Width: 1200, Height: 1600, TrustedSource: true, Provenance: "commons_category", Approved: true},
		}},
	}}
	if err := writeReview(path, doc); err != nil {
		t.Fatalf("writeReview: %v", err)
	}
	loaded, err := loadReview(path)
	if err != nil || loaded == nil {
		t.Fatalf("loadReview = (%v,%v)", loaded, err)
	}
	candidate := loaded.Entities["Belén Rodríguez"].Candidates[0]
	if !candidate.TrustedSource || candidate.Provenance != "commons_category" {
		t.Fatalf("trusted provenance was not round-tripped: %+v", candidate)
	}
	if !candidateTrustedBySource(candidate) {
		t.Fatal("a commons-category candidate must pass the trusted-source gate")
	}
}

func roundTripDoer(fn func(*http.Request) (*http.Response, error)) HTTPDoer {
	return doerFunc(fn)
}

type doerFunc func(*http.Request) (*http.Response, error)

func (f doerFunc) Do(req *http.Request) (*http.Response, error) { return f(req) }
