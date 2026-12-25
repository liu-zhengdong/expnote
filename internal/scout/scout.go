package scout

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/liu-zhengdong/expnote/internal/store"
)

const (
	DefaultArXivBaseURL    = "https://export.arxiv.org/api/query"
	DefaultOpenAlexBaseURL = "https://api.openalex.org"
	defaultUserAgent       = "expnote-cli/1.0 (https://github.com/liu-zhengdong/expnote)"
)

// Paper represents a normalized external academic paper returned by arXiv or OpenAlex.
type Paper struct {
	Source     string   // Canonical source ID: "arxiv:2501.00663" | "doi:10.xxxx" | "openalex:W..."
	OpenAlexID string   // e.g. "W4406032263"
	ArXivID    string   // e.g. "2501.00663"
	DOI        string   // e.g. "10.1038/..."
	URL        string   // Clickable landing page URL
	Title      string
	Authors    []string
	Year       int
	Published  string // YYYY-MM-DD when available
	Field      string // Primary arXiv category or OpenAlex topic
	Categories []string
	CitedBy    int // -1 if unknown (e.g. direct arXiv query)
	RefCount   int // -1 if unknown
	RelCount   int // -1 if unknown
	Abstract   string
}

// Aliases returns all canonical source keys identifying this paper for reliable dedup matching.
func (p Paper) Aliases() []string {
	var out []string
	seen := make(map[string]bool)
	add := func(raw string) {
		n := store.NormalizeClueSource(raw)
		if n == "" || seen[n] {
			return
		}
		seen[n] = true
		out = append(out, n)
	}
	add(p.Source)
	if p.ArXivID != "" {
		add("arxiv:" + p.ArXivID)
	}
	if p.DOI != "" {
		add("doi:" + p.DOI)
	}
	if p.OpenAlexID != "" {
		add("openalex:" + p.OpenAlexID)
	}
	return out
}

// Client is a zero-dependency HTTP client for arXiv Atom API and OpenAlex citation graph API.
type Client struct {
	ArXivBaseURL    string
	OpenAlexBaseURL string
	OpenAlexAPIKey  string
	HTTPClient      *http.Client
}

// NewClient constructs a default Client reading optional OPENALEX_API_KEY from env.
func NewClient() *Client {
	return &Client{
		ArXivBaseURL:    DefaultArXivBaseURL,
		OpenAlexBaseURL: DefaultOpenAlexBaseURL,
		OpenAlexAPIKey:  strings.TrimSpace(os.Getenv("OPENALEX_API_KEY")),
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *Client) arxivURL() string {
	if strings.TrimSpace(c.ArXivBaseURL) != "" {
		return strings.TrimRight(c.ArXivBaseURL, "/")
	}
	return DefaultArXivBaseURL
}

func (c *Client) openAlexURL() string {
	if strings.TrimSpace(c.OpenAlexBaseURL) != "" {
		return strings.TrimRight(c.OpenAlexBaseURL, "/")
	}
	return DefaultOpenAlexBaseURL
}

// SearchArXiv searches arXiv Atom API by keywords and/or categories.
// sortBy: "recent" (default, submittedDate desc) or "relevance".
func (c *Client) SearchArXiv(ctx context.Context, query string, cats []string, sortBy string, limit int) ([]Paper, error) {
	qExpr := buildArXivQuery(query, cats)
	if qExpr == "" {
		return nil, fmt.Errorf("请至少提供检索关键词或学科分类（--cat，例如 q-bio.NC,cond-mat.dis-nn）")
	}
	if limit <= 0 {
		limit = 8
	}
	if limit > 25 {
		limit = 25
	}
	apiSort := "submittedDate"
	if strings.EqualFold(strings.TrimSpace(sortBy), "relevance") {
		apiSort = "relevance"
	}

	params := url.Values{}
	params.Set("search_query", qExpr)
	params.Set("sortBy", apiSort)
	params.Set("sortOrder", "descending")
	params.Set("start", "0")
	params.Set("max_results", strconv.Itoa(limit))

	endpoint := c.arxivURL() + "?" + params.Encode()
	body, status, err := c.doGet(ctx, endpoint)
	if err != nil {
		return nil, fmt.Errorf("请求 arXiv API 失败: %w", err)
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("arXiv API 返回 HTTP %d: %s", status, shortBody(body))
	}
	return parseArXivFeed(body)
}

// FetchArXivByID retrieves a single arXiv paper's metadata and abstract directly from arXiv.
func (c *Client) FetchArXivByID(ctx context.Context, arxivID string) (*Paper, error) {
	norm := store.NormalizeClueSource(arxivID)
	if !strings.HasPrefix(norm, "arxiv:") {
		return nil, fmt.Errorf("不是有效的 arXiv ID: %q", arxivID)
	}
	id := strings.TrimPrefix(norm, "arxiv:")
	params := url.Values{}
	params.Set("id_list", id)
	params.Set("max_results", "1")
	endpoint := c.arxivURL() + "?" + params.Encode()
	body, status, err := c.doGet(ctx, endpoint)
	if err != nil {
		return nil, fmt.Errorf("请求 arXiv API 失败: %w", err)
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("arXiv API 返回 HTTP %d: %s", status, shortBody(body))
	}
	papers, err := parseArXivFeed(body)
	if err != nil {
		return nil, err
	}
	if len(papers) == 0 {
		return nil, fmt.Errorf("arXiv 未找到论文 %s", id)
	}
	return &papers[0], nil
}

// WorkDetail holds a resolved paper along with its raw OpenAlex citation graph edges.
type WorkDetail struct {
	Paper       Paper
	RefIDs      []string // OpenAlex W... IDs
	RelatedIDs  []string // OpenAlex W... IDs
	ArXivOnly   bool     // True when OpenAlex hasn't indexed a brand-new arXiv preprint yet
}

// ResolveWork looks up a paper by arXiv ID, DOI, OpenAlex ID, or URL.
func (c *Client) ResolveWork(ctx context.Context, ref string) (*WorkDetail, error) {
	norm := store.NormalizeClueSource(ref)
	if norm == "" {
		return nil, fmt.Errorf("论文标识不能为空")
	}

	var lookupPath string
	var arxivID string
	switch {
	case strings.HasPrefix(norm, "arxiv:"):
		arxivID = strings.TrimPrefix(norm, "arxiv:")
		lookupPath = "https://doi.org/10.48550/arXiv." + arxivID
	case strings.HasPrefix(norm, "doi:"):
		lookupPath = "https://doi.org/" + strings.TrimPrefix(norm, "doi:")
	case strings.HasPrefix(norm, "openalex:"):
		lookupPath = strings.TrimPrefix(norm, "openalex:")
	default:
		return nil, fmt.Errorf("不支持用 %q 直接查引文图，请提供 arXiv ID（如 2501.00663）、DOI（如 10.1038/...）、OpenAlex ID（如 W4406032263）或已有线索 C#", ref)
	}

	params := url.Values{}
	params.Set("select", "id,doi,title,publication_year,publication_date,cited_by_count,primary_topic,authorships,locations,referenced_works,related_works,abstract_inverted_index")
	if c.OpenAlexAPIKey != "" {
		params.Set("api_key", c.OpenAlexAPIKey)
	}
	endpoint := c.openAlexURL() + "/works/" + lookupPath + "?" + params.Encode()
	body, status, err := c.doGet(ctx, endpoint)
	if err != nil {
		return nil, fmt.Errorf("请求 OpenAlex API 失败: %w", err)
	}
	if status == http.StatusNotFound && arxivID != "" {
		p, aErr := c.FetchArXivByID(ctx, arxivID)
		if aErr != nil {
			return nil, fmt.Errorf("OpenAlex 与 arXiv 均未找到 %s (%v)", norm, aErr)
		}
		return &WorkDetail{Paper: *p, ArXivOnly: true}, nil
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("OpenAlex API 返回 HTTP %d: %s", status, shortBody(body))
	}

	var raw openAlexWork
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("解析 OpenAlex 响应失败: %w", err)
	}
	paper := raw.toPaper(arxivID)
	detail := &WorkDetail{
		Paper:      paper,
		RefIDs:     extractOpenAlexShortIDs(raw.ReferencedWorks),
		RelatedIDs: extractOpenAlexShortIDs(raw.RelatedWorks),
	}
	// If OpenAlex has no abstract for an arXiv paper, enrich cleanly from arXiv when available?
	// Keep single round-trip fast; abstract from OpenAlex inverted index is usually present.
	return detail, nil
}

// WalkRefs fetches papers referenced by ref ("论文的论文 — 往回挖根").
// sortBy: "cited" (default), "recent", or "oldest".
func (c *Client) WalkRefs(ctx context.Context, ref, sortBy string, limit int) (*Paper, []Paper, int, error) {
	detail, err := c.ResolveWork(ctx, ref)
	if err != nil {
		return nil, nil, 0, err
	}
	if detail.ArXivOnly {
		return &detail.Paper, nil, 0, fmt.Errorf("论文 %s 刚提交不久，OpenAlex 尚未收录其引文图（已拉到 arXiv 摘要，可用 expnote scout --work %s 查看）", detail.Paper.Source, detail.Paper.Source)
	}
	total := len(detail.RefIDs)
	if total == 0 {
		return &detail.Paper, nil, 0, nil
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 30 {
		limit = 30
	}

	// Select up to 100 reference IDs in at most 2 fast OpenAlex batch calls.
	// When total > 100, sample both the earliest 50 (often seminal roots) and latest 50 (recent methods).
	sampleIDs := detail.RefIDs
	if len(sampleIDs) > 100 {
		sampleIDs = append(append([]string{}, detail.RefIDs[:50]...), detail.RefIDs[len(detail.RefIDs)-50:]...)
	}

	papers, err := c.fetchOpenAlexWorksBatch(ctx, sampleIDs)
	if err != nil {
		return &detail.Paper, nil, total, err
	}
	sortPapers(papers, sortBy)
	if len(papers) > limit {
		papers = papers[:limit]
	}
	return &detail.Paper, papers, total, nil
}

// WalkCitedBy fetches papers that cite ref ("论文的论文 — 往前追魔改/反驳").
// sortBy: "cited" (default) or "recent".
func (c *Client) WalkCitedBy(ctx context.Context, ref, sortBy string, limit int) (*Paper, []Paper, int, error) {
	detail, err := c.ResolveWork(ctx, ref)
	if err != nil {
		return nil, nil, 0, err
	}
	if detail.ArXivOnly || detail.Paper.OpenAlexID == "" {
		return &detail.Paper, nil, 0, fmt.Errorf("论文 %s 尚未在 OpenAlex 建立引文索引，暂无法查询施引文献", detail.Paper.Source)
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 30 {
		limit = 30
	}

	oaSort := "cited_by_count:desc"
	if strings.EqualFold(strings.TrimSpace(sortBy), "recent") {
		oaSort = "publication_date:desc"
	}

	params := url.Values{}
	params.Set("filter", "cites:"+detail.Paper.OpenAlexID)
	params.Set("sort", oaSort)
	params.Set("per-page", strconv.Itoa(limit))
	params.Set("select", "id,doi,title,publication_year,publication_date,cited_by_count,primary_topic,authorships,locations,abstract_inverted_index")
	if c.OpenAlexAPIKey != "" {
		params.Set("api_key", c.OpenAlexAPIKey)
	}

	endpoint := c.openAlexURL() + "/works?" + params.Encode()
	body, status, err := c.doGet(ctx, endpoint)
	if err != nil {
		return &detail.Paper, nil, 0, fmt.Errorf("请求 OpenAlex 施引文献失败: %w", err)
	}
	if status < 200 || status >= 300 {
		return &detail.Paper, nil, 0, fmt.Errorf("OpenAlex API 返回 HTTP %d: %s", status, shortBody(body))
	}

	var resp openAlexListResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return &detail.Paper, nil, 0, fmt.Errorf("解析 OpenAlex 列表响应失败: %w", err)
	}
	papers := make([]Paper, 0, len(resp.Results))
	for _, w := range resp.Results {
		papers = append(papers, w.toPaper(""))
	}
	total := resp.Meta.Count
	if total < len(papers) {
		total = len(papers)
	}
	return &detail.Paper, papers, total, nil
}

// WalkRelated fetches OpenAlex related works for sideways cross-topic jumps.
func (c *Client) WalkRelated(ctx context.Context, ref string, limit int) (*Paper, []Paper, int, error) {
	detail, err := c.ResolveWork(ctx, ref)
	if err != nil {
		return nil, nil, 0, err
	}
	if detail.ArXivOnly {
		return &detail.Paper, nil, 0, fmt.Errorf("论文 %s 尚未在 OpenAlex 建立关联索引，暂无法查询横向相关文献", detail.Paper.Source)
	}
	total := len(detail.RelatedIDs)
	if total == 0 {
		return &detail.Paper, nil, 0, nil
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 25 {
		limit = 25
	}
	ids := detail.RelatedIDs
	if len(ids) > 50 {
		ids = ids[:50]
	}
	papers, err := c.fetchOpenAlexWorksBatch(ctx, ids)
	if err != nil {
		return &detail.Paper, nil, total, err
	}
	sortPapers(papers, "cited")
	if len(papers) > limit {
		papers = papers[:limit]
	}
	return &detail.Paper, papers, total, nil
}

func (c *Client) fetchOpenAlexWorksBatch(ctx context.Context, ids []string) ([]Paper, error) {
	var all []Paper
	const batchSize = 50
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		params := url.Values{}
		params.Set("filter", "openalex:"+strings.Join(chunk, "|"))
		params.Set("per-page", strconv.Itoa(len(chunk)))
		params.Set("select", "id,doi,title,publication_year,publication_date,cited_by_count,primary_topic,authorships,locations,abstract_inverted_index")
		if c.OpenAlexAPIKey != "" {
			params.Set("api_key", c.OpenAlexAPIKey)
		}
		endpoint := c.openAlexURL() + "/works?" + params.Encode()
		body, status, err := c.doGet(ctx, endpoint)
		if err != nil {
			return nil, fmt.Errorf("批量拉取 OpenAlex 文献失败: %w", err)
		}
		if status < 200 || status >= 300 {
			return nil, fmt.Errorf("OpenAlex API 返回 HTTP %d: %s", status, shortBody(body))
		}
		var resp openAlexListResp
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("解析 OpenAlex 批量响应失败: %w", err)
		}
		for _, w := range resp.Results {
			all = append(all, w.toPaper(""))
		}
	}
	return all, nil
}

func (c *Client) doGet(ctx context.Context, endpoint string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "application/json, application/atom+xml, application/xml;q=0.9, */*;q=0.8")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func buildArXivQuery(query string, cats []string) string {
	var parts []string

	var cleanCats []string
	for _, cat := range cats {
		for _, tok := range strings.FieldsFunc(cat, func(r rune) bool {
			return r == ',' || r == '，' || r == ';' || r == ' ' || r == '\t'
		}) {
			t := strings.TrimSpace(tok)
			if t != "" {
				cleanCats = append(cleanCats, "cat:"+t)
			}
		}
	}
	if len(cleanCats) == 1 {
		parts = append(parts, cleanCats[0])
	} else if len(cleanCats) > 1 {
		parts = append(parts, "("+strings.Join(cleanCats, " OR ")+")")
	}

	q := strings.TrimSpace(query)
	if q != "" {
		if hasArXivOperator(q) {
			parts = append(parts, "("+q+")")
		} else {
			terms := tokenizeQueryTerms(q)
			if len(terms) == 1 {
				parts = append(parts, "all:"+terms[0])
			} else if len(terms) > 1 {
				wrapped := make([]string, 0, len(terms))
				for _, t := range terms {
					wrapped = append(wrapped, "all:"+t)
				}
				parts = append(parts, "("+strings.Join(wrapped, " AND ")+")")
			}
		}
	}

	return strings.Join(parts, " AND ")
}

func hasArXivOperator(q string) bool {
	for _, prefix := range []string{"ti:", "au:", "abs:", "co:", "jr:", "cat:", "rn:", "id:", "all:"} {
		if strings.Contains(q, prefix) {
			return true
		}
	}
	return false
}

var reQueryToken = regexp.MustCompile(`"[^"]+"|\S+`)

func tokenizeQueryTerms(q string) []string {
	matches := reQueryToken.FindAllString(q, -1)
	var out []string
	for _, m := range matches {
		m = strings.TrimSpace(m)
		if m != "" {
			out = append(out, m)
		}
	}
	return out
}

// --- arXiv Atom XML decoding ---

type arxivFeed struct {
	Entries []arxivEntry `xml:"entry"`
}

type arxivEntry struct {
	ID              string          `xml:"id"`
	Title           string          `xml:"title"`
	Summary         string          `xml:"summary"`
	Published       string          `xml:"published"`
	Authors         []arxivAuthor   `xml:"author"`
	Categories      []arxivCategory `xml:"category"`
	PrimaryCategory arxivCategory   `xml:"http://arxiv.org/schemas/atom primary_category"`
}

type arxivAuthor struct {
	Name string `xml:"name"`
}

type arxivCategory struct {
	Term string `xml:"term,attr"`
}

func parseArXivFeed(data []byte) ([]Paper, error) {
	var feed arxivFeed
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("解析 arXiv XML 失败: %w", err)
	}
	papers := make([]Paper, 0, len(feed.Entries))
	for _, e := range feed.Entries {
		title := collapseSpace(e.Title)
		if title == "" {
			continue
		}
		norm := store.NormalizeClueSource(e.ID)
		arxivID := strings.TrimPrefix(norm, "arxiv:")
		if norm == "" {
			norm = strings.TrimSpace(e.ID)
		}
		authors := make([]string, 0, len(e.Authors))
		for _, a := range e.Authors {
			if name := collapseSpace(a.Name); name != "" {
				authors = append(authors, name)
			}
		}
		cats := make([]string, 0, len(e.Categories))
		for _, cat := range e.Categories {
			if t := strings.TrimSpace(cat.Term); t != "" {
				cats = append(cats, t)
			}
		}
		field := strings.TrimSpace(e.PrimaryCategory.Term)
		if field == "" && len(cats) > 0 {
			field = cats[0]
		}
		pub := strings.TrimSpace(e.Published)
		pubDate := ""
		year := 0
		if len(pub) >= 10 {
			pubDate = pub[:10]
		}
		if len(pub) >= 4 {
			if y, err := strconv.Atoi(pub[:4]); err == nil {
				year = y
			}
		}
		pageURL := strings.TrimSpace(e.ID)
		if strings.HasPrefix(norm, "arxiv:") {
			pageURL = "https://arxiv.org/abs/" + arxivID
		}
		papers = append(papers, Paper{
			Source:     norm,
			ArXivID:    arxivID,
			URL:        pageURL,
			Title:      title,
			Authors:    authors,
			Year:       year,
			Published:  pubDate,
			Field:      field,
			Categories: cats,
			CitedBy:    -1,
			RefCount:   -1,
			RelCount:   -1,
			Abstract:   collapseSpace(e.Summary),
		})
	}
	return papers, nil
}

// --- OpenAlex JSON decoding ---

type openAlexListResp struct {
	Meta struct {
		Count int `json:"count"`
	} `json:"meta"`
	Results []openAlexWork `json:"results"`
}

type openAlexWork struct {
	ID                    string              `json:"id"`
	DOI                   string              `json:"doi"`
	Title                 string              `json:"title"`
	PublicationYear       int                 `json:"publication_year"`
	PublicationDate       string              `json:"publication_date"`
	CitedByCount          int                 `json:"cited_by_count"`
	PrimaryTopic          *openAlexTopic      `json:"primary_topic"`
	Authorships           []openAlexAuthor    `json:"authorships"`
	Locations             []openAlexLocation  `json:"locations"`
	ReferencedWorks       []string            `json:"referenced_works"`
	RelatedWorks          []string            `json:"related_works"`
	AbstractInvertedIndex map[string][]int    `json:"abstract_inverted_index"`
}

type openAlexTopic struct {
	DisplayName string `json:"display_name"`
	Field       *struct {
		DisplayName string `json:"display_name"`
	} `json:"field"`
}

type openAlexAuthor struct {
	Author struct {
		DisplayName string `json:"display_name"`
	} `json:"author"`
}

type openAlexLocation struct {
	LandingPageURL string `json:"landing_page_url"`
	PDFURL         string `json:"pdf_url"`
}

func (w openAlexWork) toPaper(hintArXivID string) Paper {
	oaID := shortOpenAlexID(w.ID)
	arxivID := strings.TrimSpace(hintArXivID)

	if arxivID == "" && w.DOI != "" {
		if norm := store.NormalizeClueSource(w.DOI); strings.HasPrefix(norm, "arxiv:") {
			arxivID = strings.TrimPrefix(norm, "arxiv:")
		}
	}
	if arxivID == "" {
		for _, loc := range w.Locations {
			for _, u := range []string{loc.LandingPageURL, loc.PDFURL} {
				if strings.Contains(strings.ToLower(u), "arxiv.org") {
					if norm := store.NormalizeClueSource(u); strings.HasPrefix(norm, "arxiv:") {
						arxivID = strings.TrimPrefix(norm, "arxiv:")
						break
					}
				}
			}
			if arxivID != "" {
				break
			}
		}
	}

	doi := ""
	if norm := store.NormalizeClueSource(w.DOI); strings.HasPrefix(norm, "doi:") {
		doi = strings.TrimPrefix(norm, "doi:")
	}

	source := ""
	pageURL := ""
	switch {
	case arxivID != "":
		source = "arxiv:" + arxivID
		pageURL = "https://arxiv.org/abs/" + arxivID
	case doi != "":
		source = "doi:" + doi
		pageURL = "https://doi.org/" + doi
	case oaID != "":
		source = "openalex:" + oaID
		pageURL = "https://openalex.org/" + oaID
	}

	authors := make([]string, 0, len(w.Authorships))
	for _, a := range w.Authorships {
		if name := collapseSpace(a.Author.DisplayName); name != "" {
			authors = append(authors, name)
		}
	}

	field := ""
	if w.PrimaryTopic != nil {
		field = strings.TrimSpace(w.PrimaryTopic.DisplayName)
		if w.PrimaryTopic.Field != nil && strings.TrimSpace(w.PrimaryTopic.Field.DisplayName) != "" && field != w.PrimaryTopic.Field.DisplayName {
			field = w.PrimaryTopic.Field.DisplayName + " / " + field
		}
	}

	refCount := -1
	if w.ReferencedWorks != nil {
		refCount = len(w.ReferencedWorks)
	}
	relCount := -1
	if w.RelatedWorks != nil {
		relCount = len(w.RelatedWorks)
	}

	return Paper{
		Source:     source,
		OpenAlexID: oaID,
		ArXivID:    arxivID,
		DOI:        doi,
		URL:        pageURL,
		Title:      collapseSpace(w.Title),
		Authors:    authors,
		Year:       w.PublicationYear,
		Published:  strings.TrimSpace(w.PublicationDate),
		Field:      field,
		CitedBy:    w.CitedByCount,
		RefCount:   refCount,
		RelCount:   relCount,
		Abstract:   reconstructAbstract(w.AbstractInvertedIndex),
	}
}

func reconstructAbstract(idx map[string][]int) string {
	if len(idx) == 0 {
		return ""
	}
	maxPos := -1
	for _, positions := range idx {
		for _, pos := range positions {
			if pos > maxPos {
				maxPos = pos
			}
		}
	}
	if maxPos < 0 || maxPos > 20000 {
		return ""
	}
	words := make([]string, maxPos+1)
	for word, positions := range idx {
		for _, pos := range positions {
			if pos >= 0 && pos < len(words) {
				words[pos] = word
			}
		}
	}
	var out []string
	for _, w := range words {
		if w != "" {
			out = append(out, w)
		}
	}
	return collapseSpace(strings.Join(out, " "))
}

func shortOpenAlexID(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.ToUpper(strings.TrimSpace(s))
}

func extractOpenAlexShortIDs(urls []string) []string {
	out := make([]string, 0, len(urls))
	seen := make(map[string]bool)
	for _, u := range urls {
		id := shortOpenAlexID(u)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func sortPapers(papers []Paper, sortBy string) {
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "recent":
		sort.SliceStable(papers, func(i, j int) bool {
			if papers[i].Year != papers[j].Year {
				return papers[i].Year > papers[j].Year
			}
			return papers[i].CitedBy > papers[j].CitedBy
		})
	case "oldest":
		sort.SliceStable(papers, func(i, j int) bool {
			yi, yj := papers[i].Year, papers[j].Year
			if yi == 0 {
				yi = 99999
			}
			if yj == 0 {
				yj = 99999
			}
			if yi != yj {
				return yi < yj
			}
			return papers[i].CitedBy > papers[j].CitedBy
		})
	default: // "cited"
		sort.SliceStable(papers, func(i, j int) bool {
			if papers[i].CitedBy != papers[j].CitedBy {
				return papers[i].CitedBy > papers[j].CitedBy
			}
			return papers[i].Year > papers[j].Year
		})
	}
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func shortBody(b []byte) string {
	s := collapseSpace(string(b))
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}
