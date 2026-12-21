package store

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"time"
)

var (
	reArXivNew    = regexp.MustCompile(`(?i)^(\d{4}\.\d{4,5})(?:v\d+)?$`)
	reArXivOld    = regexp.MustCompile(`(?i)^([a-z-]+(?:\.[a-z-]+)?/\d{7})(?:v\d+)?$`)
	reArXivURL    = regexp.MustCompile(`(?i)arxiv\.org/(?:abs|pdf|html)/([^/?#]+)`)
	reArXivDOI    = regexp.MustCompile(`(?i)^(?:https?://(?:dx\.)?doi\.org/|doi:)?10\.48550/arxiv\.(.+)$`)
	reDOIURL      = regexp.MustCompile(`(?i)^https?://(?:dx\.)?doi\.org/(.+)$`)
	reDOIBare     = regexp.MustCompile(`(?i)^10\.\d{4,9}/\S+$`)
	reOpenAlexURL = regexp.MustCompile(`(?i)^(?:https?://openalex\.org/|openalex:)?(W\d{5,})$`)
)

// IsClueIDFormat reports whether raw looks like a Clue ID (e.g. "C1", "c12").
func IsClueIDFormat(raw string) bool {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) < 2 || s[0] != 'C' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// NormalizeClueSource canonicalizes external paper/reference identifiers so arXiv URLs,
// arXiv DOIs, versioned IDs (v1/v2), DOIs, and OpenAlex IDs deduplicate reliably.
func NormalizeClueSource(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Strip wrapping angle brackets if pasted from markdown.
	s = strings.Trim(s, "<>")
	s = strings.TrimSpace(s)

	// 1. arXiv DOI: 10.48550/arXiv.2501.00663 -> arxiv:2501.00663
	if m := reArXivDOI.FindStringSubmatch(s); len(m) == 2 {
		return "arxiv:" + cleanArXivID(m[1])
	}

	// 2. arXiv URL: https://arxiv.org/abs/2501.00663v1 or /pdf/2501.00663v1.pdf
	if m := reArXivURL.FindStringSubmatch(s); len(m) == 2 {
		return "arxiv:" + cleanArXivID(m[1])
	}

	// 3. Explicit arxiv: prefix
	if len(s) > 6 && strings.EqualFold(s[:6], "arxiv:") {
		return "arxiv:" + cleanArXivID(s[6:])
	}

	// 4. Bare new-style or legacy arXiv ID
	if reArXivNew.MatchString(s) || reArXivOld.MatchString(s) {
		return "arxiv:" + cleanArXivID(s)
	}

	// 5. OpenAlex ID / URL
	if m := reOpenAlexURL.FindStringSubmatch(s); len(m) == 2 {
		return "openalex:" + strings.ToUpper(m[1])
	}

	// 6. DOI URL / prefix / bare DOI
	if m := reDOIURL.FindStringSubmatch(s); len(m) == 2 {
		return "doi:" + strings.ToLower(strings.TrimSpace(m[1]))
	}
	if len(s) > 4 && strings.EqualFold(s[:4], "doi:") {
		inner := strings.TrimSpace(s[4:])
		if m := reArXivDOI.FindStringSubmatch(inner); len(m) == 2 {
			return "arxiv:" + cleanArXivID(m[1])
		}
		return "doi:" + strings.ToLower(inner)
	}
	if reDOIBare.MatchString(s) {
		return "doi:" + strings.ToLower(s)
	}

	// 7. Generic URL or free-form reference (e.g. GitHub repo, textbook, blog)
	if strings.HasPrefix(strings.ToLower(s), "http://") || strings.HasPrefix(strings.ToLower(s), "https://") {
		return strings.TrimRight(s, "/")
	}
	return s
}

func cleanArXivID(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimSuffix(s, ".pdf")
	s = strings.TrimSuffix(s, ".PDF")
	if m := reArXivNew.FindStringSubmatch(s); len(m) == 2 {
		return m[1]
	}
	if m := reArXivOld.FindStringSubmatch(s); len(m) == 2 {
		return strings.ToLower(m[1])
	}
	// Strip trailing version suffix vN if present.
	if idx := strings.LastIndexAny(s, "vV"); idx > 0 && idx < len(s)-1 {
		allDigits := true
		for i := idx + 1; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			s = s[:idx]
		}
	}
	return strings.ToLower(s)
}

// NormalizeClueRelation normalizes citation-walk relation tags.
func NormalizeClueRelation(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case "search", "arxiv", "frontier":
		return ClueRelSearch, nil
	case "ref", "refs", "reference", "references", "back":
		return ClueRelRef, nil
	case "cited", "cited_by", "cited-by", "citation", "citations", "forward":
		return ClueRelCitedBy, nil
	case "related", "rel", "co-cited", "cocited":
		return ClueRelRelated, nil
	default:
		return "", fmt.Errorf("无效引文关系 %q，可选值: search | ref | cited_by | related", raw)
	}
}

// FindClue looks up a Clue globally by ID (case-insensitive).
func (st *Store) FindClue(id string) *Clue {
	needle := strings.ToUpper(strings.TrimSpace(id))
	if needle == "" {
		return nil
	}
	for _, c := range st.Clues {
		if strings.ToUpper(c.ID) == needle {
			return c
		}
	}
	return nil
}

// FindClueBySource looks up a Clue by canonical normalized Source (case-insensitive).
func (st *Store) FindClueBySource(raw string) *Clue {
	norm := NormalizeClueSource(raw)
	if norm == "" {
		return nil
	}
	for _, c := range st.Clues {
		if strings.EqualFold(NormalizeClueSource(c.Source), norm) {
			return c
		}
	}
	return nil
}

// FindClueMatchingSources checks multiple source aliases (e.g. arXiv ID, DOI, OpenAlex ID)
// and returns the first matching Clue in the store.
func (st *Store) FindClueMatchingSources(sources ...string) *Clue {
	for _, s := range sources {
		if strings.TrimSpace(s) == "" {
			continue
		}
		if c := st.FindClueBySource(s); c != nil {
			return c
		}
	}
	return nil
}

// CluesForGoal returns clues attached to goalID.
func (st *Store) CluesForGoal(goalID string) []*Clue {
	var out []*Clue
	for _, c := range st.Clues {
		if containsID(c.GoalIDs, goalID) {
			out = append(out, c)
		}
	}
	return out
}

// OpenClues returns all open clues globally.
func (st *Store) OpenClues() []*Clue {
	var out []*Clue
	for _, c := range st.Clues {
		if c.Status == ClueOpen {
			out = append(out, c)
		}
	}
	return out
}

// UnassignedOpenClues returns open global clues not yet attached to any goal.
func (st *Store) UnassignedOpenClues() []*Clue {
	var out []*Clue
	for _, c := range st.Clues {
		if c.Status == ClueOpen && len(c.GoalIDs) == 0 {
			out = append(out, c)
		}
	}
	return out
}

// OpenCluesForGoal returns open clues attached to goalID.
func (st *Store) OpenCluesForGoal(goalID string) []*Clue {
	var out []*Clue
	for _, c := range st.Clues {
		if c.Status == ClueOpen && containsID(c.GoalIDs, goalID) {
			out = append(out, c)
		}
	}
	return out
}

// ChildCluesOf returns clues discovered by walking citations from parentClueID.
func (st *Store) ChildCluesOf(parentClueID string) []*Clue {
	needle := strings.ToUpper(strings.TrimSpace(parentClueID))
	var out []*Clue
	for _, c := range st.Clues {
		if strings.ToUpper(c.FromClue) == needle {
			out = append(out, c)
		}
	}
	return out
}

// ParseClueIDs parses a comma/space-separated list of global clue IDs, validates that each
// exists and is not dead, and returns deduplicated uppercase IDs in order.
func (st *Store) ParseClueIDs(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == ' ' || r == '\t'
	})
	var out []string
	seen := make(map[string]bool)
	for _, tok := range tokens {
		id := strings.ToUpper(strings.TrimSpace(tok))
		if id == "" {
			continue
		}
		c := st.FindClue(id)
		if c == nil {
			return nil, fmt.Errorf("未找到外部线索 %q（请先运行 expnote clue 查看或录入）", tok)
		}
		if c.Status == ClueDead {
			reason := c.Note
			if reason == "" {
				reason = "已标为无效/水文"
			}
			return nil, fmt.Errorf("外部线索 %s「%s」已标为 dead（%s）；若确认要重新启用请先 expnote clue %s --reopen", c.ID, c.Title, reason, c.ID)
		}
		if !seen[c.ID] {
			seen[c.ID] = true
			out = append(out, c.ID)
		}
	}
	return out, nil
}

type AddClueOptions struct {
	GoalIDs   []string // Empty => unassigned global clue
	Source    string
	Title     string
	Year      int
	Field     string
	Mechanism string
	FromClue  string
	Relation  string
	Dead      bool
	Note      string
	By        string
}

// AddClue adds a distilled external clue to the global store with canonical source deduplication.
func (st *Store) AddClue(opts AddClueOptions) (*Clue, error) {
	source := NormalizeClueSource(opts.Source)
	if source == "" {
		return nil, fmt.Errorf("必须通过 --source 指定外部来源（如 arxiv:2501.00663、doi:10.xxxx 或 URL）")
	}
	if existing := st.FindClueBySource(source); existing != nil {
		detail := existing.Note
		if detail == "" {
			detail = existing.Mechanism
		}
		if detail != "" {
			detail = " | " + detail
		}
		return nil, fmt.Errorf("来源 %s 已收录为 %s [%s]「%s」%s（无需重复录入；可用 expnote show %s 查看，或 --attach 关联到其他目标）",
			source, existing.ID, existing.Status, existing.Title, detail, existing.ID)
	}

	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("外部线索标题不能为空")
	}
	mech := strings.TrimSpace(opts.Mechanism)
	note := strings.TrimSpace(opts.Note)
	if !opts.Dead && mech == "" {
		return nil, fmt.Errorf("录入可用线索必须通过 --mech 写明剥掉包装后的核心机制/可借原语（若仅为排除防重请加 --dead \"原因\"）")
	}
	if opts.Dead && note == "" {
		return nil, fmt.Errorf("标记 dead 线索必须写明排除原因（如 --dead \"仅调参换皮，无新动力学\"）")
	}

	rel, err := NormalizeClueRelation(opts.Relation)
	if err != nil {
		return nil, err
	}
	fromID := ""
	if rawFrom := strings.TrimSpace(opts.FromClue); rawFrom != "" {
		parent := st.FindClue(rawFrom)
		if parent == nil {
			// Also allow matching by parent paper's source (e.g. --from arxiv:2501.00663)
			parent = st.FindClueBySource(rawFrom)
		}
		if parent == nil {
			return nil, fmt.Errorf("未找到父线索 %q（请传已有 C# 或已收录的来源 ID）", rawFrom)
		}
		fromID = parent.ID
		if rel == "" {
			rel = ClueRelRef
		}
	}

	var goalIDs []string
	for _, ref := range opts.GoalIDs {
		if strings.TrimSpace(ref) == "" {
			continue
		}
		g := st.FindGoal(ref)
		if g == nil {
			return nil, fmt.Errorf("未找到目标 %q", ref)
		}
		if !containsID(goalIDs, g.ID) {
			goalIDs = append(goalIDs, g.ID)
		}
	}

	status := ClueOpen
	if opts.Dead {
		status = ClueDead
	}

	st.NextCSeq++
	now := time.Now().UTC()
	c := &Clue{
		ID:        fmt.Sprintf("C%d", st.NextCSeq),
		GoalIDs:   goalIDs,
		Source:    source,
		Title:     title,
		Year:      opts.Year,
		Field:     strings.TrimSpace(opts.Field),
		Mechanism: mech,
		FromClue:  fromID,
		Relation:  rel,
		Status:    status,
		Note:      note,
		By:        strings.TrimSpace(opts.By),
		CreatedAt: now,
		UpdatedAt: now,
	}
	st.Clues = append(st.Clues, c)
	st.UpdatedAt = now
	return c, nil
}

type UpdateClueOptions struct {
	ID           string
	Title        string
	Field        string
	Year         int
	Mechanism    string
	Note         string
	SetTitle     bool
	SetField     bool
	SetYear      bool
	SetMechanism bool
	SetNote      bool
}

// UpdateClue updates metadata/mechanism/note fields on an existing clue.
func (st *Store) UpdateClue(opts UpdateClueOptions) (*Clue, error) {
	c := st.FindClue(opts.ID)
	if c == nil {
		return nil, fmt.Errorf("未找到外部线索 %q", opts.ID)
	}
	if !opts.SetTitle && !opts.SetField && !opts.SetYear && !opts.SetMechanism && !opts.SetNote {
		return nil, fmt.Errorf("请至少指定 --title、--mech、--field、--year 或 --note 之一进行更新")
	}
	if opts.SetTitle {
		t := strings.TrimSpace(opts.Title)
		if t == "" {
			return nil, fmt.Errorf("外部线索标题不能为空")
		}
		c.Title = t
	}
	if opts.SetField {
		c.Field = strings.TrimSpace(opts.Field)
	}
	if opts.SetYear {
		c.Year = opts.Year
	}
	if opts.SetMechanism {
		c.Mechanism = strings.TrimSpace(opts.Mechanism)
	}
	if opts.SetNote {
		c.Note = strings.TrimSpace(opts.Note)
	}
	now := time.Now().UTC()
	c.UpdatedAt = now
	st.UpdatedAt = now
	return c, nil
}

// AttachClue links a clue to a goal (idempotent).
func (st *Store) AttachClue(clueID, goalRef string) (*Clue, *Goal, error) {
	c := st.FindClue(clueID)
	if c == nil {
		return nil, nil, fmt.Errorf("未找到外部线索 %q", clueID)
	}
	g := st.FindGoal(goalRef)
	if g == nil {
		return nil, nil, fmt.Errorf("未找到目标 %q", goalRef)
	}
	if !containsID(c.GoalIDs, g.ID) {
		c.GoalIDs = append(c.GoalIDs, g.ID)
		now := time.Now().UTC()
		c.UpdatedAt = now
		st.UpdatedAt = now
	}
	return c, g, nil
}

// DetachClue unlinks a clue from a goal.
func (st *Store) DetachClue(clueID, goalRef string) (*Clue, *Goal, error) {
	c := st.FindClue(clueID)
	if c == nil {
		return nil, nil, fmt.Errorf("未找到外部线索 %q", clueID)
	}
	g := st.FindGoal(goalRef)
	if g == nil {
		return nil, nil, fmt.Errorf("未找到目标 %q", goalRef)
	}
	var next []string
	removed := false
	for _, gid := range c.GoalIDs {
		if strings.EqualFold(gid, g.ID) {
			removed = true
			continue
		}
		next = append(next, gid)
	}
	if !removed {
		return nil, nil, fmt.Errorf("外部线索 %s 未关联目标 %s", c.ID, g.ID)
	}
	c.GoalIDs = next
	now := time.Now().UTC()
	c.UpdatedAt = now
	st.UpdatedAt = now
	return c, g, nil
}

// MarkClueDead marks a clue as dead/irrelevant with a reason so concurrent scouts skip it.
func (st *Store) MarkClueDead(clueID, reason string) (*Clue, error) {
	c := st.FindClue(clueID)
	if c == nil {
		return nil, fmt.Errorf("未找到外部线索 %q", clueID)
	}
	r := strings.TrimSpace(reason)
	if r == "" {
		return nil, fmt.Errorf("标记 dead 线索必须写明排除原因")
	}
	now := time.Now().UTC()
	c.Status = ClueDead
	c.Note = r
	c.UpdatedAt = now
	st.UpdatedAt = now
	return c, nil
}

// MarkClueUsed marks a clue as used/digested.
func (st *Store) MarkClueUsed(clueID string) (*Clue, error) {
	c := st.FindClue(clueID)
	if c == nil {
		return nil, fmt.Errorf("未找到外部线索 %q", clueID)
	}
	now := time.Now().UTC()
	c.Status = ClueUsed
	c.UpdatedAt = now
	st.UpdatedAt = now
	return c, nil
}

// ReopenClue restores a used or dead clue back to open status.
func (st *Store) ReopenClue(clueID string) (*Clue, error) {
	c := st.FindClue(clueID)
	if c == nil {
		return nil, fmt.Errorf("未找到外部线索 %q", clueID)
	}
	now := time.Now().UTC()
	c.Status = ClueOpen
	c.UpdatedAt = now
	st.UpdatedAt = now
	return c, nil
}

// ClueUsage summarizes which routes drew inspiration from a clue.
type ClueUsage struct {
	LiveRoutes   []string
	ClosedRoutes []string
}

// UsageForClue computes route references to clueID across the store (or scoped to goalID).
func (st *Store) UsageForClue(clueID, goalID string) ClueUsage {
	needle := strings.ToUpper(strings.TrimSpace(clueID))
	var u ClueUsage
	for _, it := range st.Items {
		if it.Kind != KindRoute {
			continue
		}
		if goalID != "" && !strings.EqualFold(it.GoalID, goalID) {
			continue
		}
		if !containsID(it.Clues, needle) {
			continue
		}
		label := it.ID
		if goalID == "" {
			label = fmt.Sprintf("%s(%s)", it.ID, st.GoalLabel(it.GoalID))
		}
		if it.Status == StatusAbandoned || it.Status == StatusBaseline {
			u.ClosedRoutes = append(u.ClosedRoutes, label)
		} else {
			u.LiveRoutes = append(u.LiveRoutes, label)
		}
	}
	return u
}

// PickWildClue returns a stateless random open external clue for this goal
// (falling back to unassigned global open clues if the goal has none yet).
func (v *GoalView) PickWildClue() *Clue {
	pool := v.Store.OpenCluesForGoal(v.Goal.ID)
	if len(pool) == 0 {
		pool = v.Store.UnassignedOpenClues()
	}
	if len(pool) == 0 {
		return nil
	}
	return pool[rand.Intn(len(pool))]
}

// WildInternalStreak counts how many consecutive most-recent wild routes (routes with Novelty != "")
// in this goal were proposed without referencing any external Clue (len(Clues) == 0).
func (v *GoalView) WildInternalStreak() int {
	routes := v.Routes()
	streak := 0
	for i := len(routes) - 1; i >= 0; i-- {
		r := routes[i]
		if strings.TrimSpace(r.Novelty) == "" {
			continue
		}
		if len(r.Clues) > 0 {
			break
		}
		streak++
	}
	return streak
}
