package scout

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleArXivAtom = `<?xml version='1.0' encoding='UTF-8'?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:arxiv="http://arxiv.org/schemas/atom">
  <entry>
    <id>http://arxiv.org/abs/2612.16764v1</id>
    <title>Memory Formation and Organization in
      Adaptive Mechanical Networks</title>
    <summary>We investigate adaptive mechanical networks with memristive synapses.</summary>
    <published>2026-12-10T13:39:36Z</published>
    <category term="q-bio.NC"/>
    <category term="physics.app-ph"/>
    <arxiv:primary_category term="q-bio.NC"/>
    <author><name>Alice Physicist</name></author>
    <author><name>Bob Complex</name></author>
  </entry>
</feed>`

func TestSearchArXivAndQueryBuilder(t *testing.T) {
	var capturedQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedQuery = r.URL.Query().Get("search_query")
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(sampleArXivAtom))
	}))
	defer srv.Close()

	c := &Client{ArXivBaseURL: srv.URL, HTTPClient: srv.Client()}
	papers, err := c.SearchArXiv(context.Background(), "memristive synapse", []string{"q-bio.NC,cond-mat.dis-nn"}, "recent", 5)
	if err != nil {
		t.Fatalf("SearchArXiv: %v", err)
	}
	if !strings.Contains(capturedQuery, "(cat:q-bio.NC OR cat:cond-mat.dis-nn)") {
		t.Fatalf("unexpected category query: %q", capturedQuery)
	}
	if !strings.Contains(capturedQuery, "(all:memristive AND all:synapse)") {
		t.Fatalf("unexpected keyword query: %q", capturedQuery)
	}
	if len(papers) != 1 {
		t.Fatalf("len(papers) = %d, want 1", len(papers))
	}
	p := papers[0]
	if p.Source != "arxiv:2612.16764" || p.Year != 2026 || p.Field != "q-bio.NC" {
		t.Fatalf("unexpected paper: %+v", p)
	}
	if p.Title != "Memory Formation and Organization in Adaptive Mechanical Networks" {
		t.Fatalf("title whitespace not collapsed: %q", p.Title)
	}
}

func TestOpenAlexResolveAndCitationWalk(t *testing.T) {
	seedWork := openAlexWork{
		ID:              "https://openalex.org/W4406032263",
		DOI:             "https://doi.org/10.52202/085713-3786",
		Title:           "Titans: Learning to Memorize at Test Time",
		PublicationYear: 2025,
		CitedByCount:    699,
		PrimaryTopic:    &openAlexTopic{DisplayName: "Neural Memory"},
		Locations: []openAlexLocation{
			{LandingPageURL: "http://arxiv.org/abs/2501.00663"},
		},
		ReferencedWorks: []string{"https://openalex.org/W100", "https://openalex.org/W200"},
		RelatedWorks:    []string{"https://openalex.org/W300"},
		AbstractInvertedIndex: map[string][]int{
			"Neural": {0},
			"memory": {1, 4},
			"learns": {2},
			"fast":   {3},
		},
	}
	refOld := openAlexWork{
		ID:              "https://openalex.org/W100",
		DOI:             "https://doi.org/10.1038/nn.old",
		Title:           "Cascade Models of Synaptic Plasticity",
		PublicationYear: 2005,
		CitedByCount:    1200,
	}
	refNew := openAlexWork{
		ID:              "https://openalex.org/W200",
		DOI:             "https://doi.org/10.48550/arXiv.2407.04620",
		Title:           "Learning to (Learn at Test Time)",
		PublicationYear: 2024,
		CitedByCount:    450,
	}
	citing := openAlexWork{
		ID:              "https://openalex.org/W500",
		DOI:             "https://doi.org/10.48550/arXiv.2506.11111",
		Title:           "Follow-up Critique of Test-Time Memory",
		PublicationYear: 2025,
		CitedByCount:    35,
	}

	oaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/works/https://doi.org/10.48550/arXiv.2501.00663") ||
			strings.HasSuffix(r.URL.Path, "/works/W4406032263"):
			_ = json.NewEncoder(w).Encode(seedWork)
		case r.URL.Path == "/works" && strings.HasPrefix(r.URL.Query().Get("filter"), "openalex:"):
			_ = json.NewEncoder(w).Encode(openAlexListResp{
				Results: []openAlexWork{refNew, refOld},
			})
		case r.URL.Path == "/works" && strings.HasPrefix(r.URL.Query().Get("filter"), "cites:W4406032263"):
			resp := openAlexListResp{Results: []openAlexWork{citing}}
			resp.Meta.Count = 42
			_ = json.NewEncoder(w).Encode(resp)
		default:
			http.NotFound(w, r)
		}
	}))
	defer oaSrv.Close()

	arxivSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(sampleArXivAtom))
	}))
	defer arxivSrv.Close()

	c := &Client{
		ArXivBaseURL:    arxivSrv.URL,
		OpenAlexBaseURL: oaSrv.URL,
		HTTPClient:      oaSrv.Client(),
	}

	// 1. ResolveWork reconstructs abstract & extracts canonical arxiv source from locations
	detail, err := c.ResolveWork(context.Background(), "2501.00663")
	if err != nil {
		t.Fatalf("ResolveWork: %v", err)
	}
	if detail.Paper.Source != "arxiv:2501.00663" || detail.Paper.OpenAlexID != "W4406032263" {
		t.Fatalf("unexpected resolved paper: %+v", detail.Paper)
	}
	if detail.Paper.Abstract != "Neural memory learns fast memory" {
		t.Fatalf("unexpected abstract: %q", detail.Paper.Abstract)
	}

	// 2. WalkRefs with --sort oldest surfaces 2005 paper first
	seed, refs, total, err := c.WalkRefs(context.Background(), "arxiv:2501.00663", "oldest", 5)
	if err != nil {
		t.Fatalf("WalkRefs: %v", err)
	}
	if seed.OpenAlexID != "W4406032263" || total != 2 || len(refs) != 2 {
		t.Fatalf("unexpected walk refs meta: seed=%+v total=%d len=%d", seed, total, len(refs))
	}
	if refs[0].Year != 2005 || refs[0].Source != "doi:10.1038/nn.old" {
		t.Fatalf("expected oldest ref first, got %+v", refs[0])
	}

	// 3. WalkCitedBy returns total count & citing paper
	_, cited, totalCited, err := c.WalkCitedBy(context.Background(), "W4406032263", "recent", 5)
	if err != nil {
		t.Fatalf("WalkCitedBy: %v", err)
	}
	if totalCited != 42 || len(cited) != 1 || cited[0].Source != "arxiv:2506.11111" {
		t.Fatalf("unexpected cited: total=%d items=%+v", totalCited, cited)
	}

	// 4. Fallback to arXiv when OpenAlex returns 404 for brand-new arXiv paper
	fresh, err := c.ResolveWork(context.Background(), "2612.16764")
	if err != nil {
		t.Fatalf("ResolveWork fallback: %v", err)
	}
	if !fresh.ArXivOnly || fresh.Paper.Source != "arxiv:2612.16764" {
		t.Fatalf("expected arXiv fallback detail, got %+v", fresh)
	}
}
