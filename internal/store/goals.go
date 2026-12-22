package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// GoalView is a zero-copy handle binding a Store and one of its Goals.
// All mutations write directly into Store so there is only one source of truth.
type GoalView struct {
	Store *Store
	Goal  *Goal
}

// View returns a GoalView handle for goalID or slug.
func (st *Store) View(goalRef string) (*GoalView, error) {
	g := st.FindGoal(goalRef)
	if g == nil {
		return nil, fmt.Errorf("未找到目标 %q（可用 expnote goal 查看全部目标）", goalRef)
	}
	return &GoalView{Store: st, Goal: g}, nil
}

// ViewForGoal returns a GoalView for a non-nil Goal pointer belonging to st.
func (st *Store) ViewForGoal(g *Goal) *GoalView {
	if g == nil {
		return nil
	}
	return &GoalView{Store: st, Goal: g}
}

// ViewForItem resolves the GoalView owning an Item (R#/F#) globally.
func (st *Store) ViewForItem(itemID string) (*GoalView, *Item, error) {
	it := st.FindItem(itemID)
	if it == nil {
		return nil, nil, fmt.Errorf("未找到路线或矛盾 %q", itemID)
	}
	g := st.FindGoal(it.GoalID)
	if g == nil {
		return nil, nil, fmt.Errorf("节点 %s 所属目标 %s 不存在", it.ID, it.GoalID)
	}
	return &GoalView{Store: st, Goal: g}, it, nil
}

// IsGoalIDFormat reports whether raw looks like a Goal ID (e.g. "G1", "g12").
func IsGoalIDFormat(raw string) bool {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) < 2 || s[0] != 'G' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// FindGoal looks up a Goal by ID (G#), slug (case-insensitive), or exact bound dir.
func (st *Store) FindGoal(ref string) *Goal {
	needle := strings.TrimSpace(ref)
	if needle == "" {
		return nil
	}
	upper := strings.ToUpper(needle)
	lower := strings.ToLower(needle)
	for _, g := range st.Goals {
		if strings.ToUpper(g.ID) == upper || strings.ToLower(g.Slug) == lower {
			return g
		}
	}
	return nil
}

// ActiveGoals returns non-archived goals in creation order.
func (st *Store) ActiveGoals() []*Goal {
	var out []*Goal
	for _, g := range st.Goals {
		if g.Status != GoalArchived {
			out = append(out, g)
		}
	}
	return out
}

// FindGoalByDir returns the non-archived goal whose bound directory is the longest
// path prefix of dir. If no non-archived goal matches, falls back to archived goals.
func (st *Store) FindGoalByDir(dir string) *Goal {
	if strings.TrimSpace(dir) == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return nil
		}
	}
	cleanDir, err := cleanAbsPath(dir)
	if err != nil {
		return nil
	}

	match := func(includeArchived bool) *Goal {
		var best *Goal
		bestLen := -1
		for _, g := range st.Goals {
			if !includeArchived && g.Status == GoalArchived {
				continue
			}
			for _, rawBound := range g.Dirs {
				bound, bErr := cleanAbsPath(rawBound)
				if bErr != nil {
					bound = filepath.Clean(rawBound)
				}
				if pathHasPrefix(cleanDir, bound) && len(bound) > bestLen {
					best = g
					bestLen = len(bound)
				}
			}
		}
		return best
	}

	if g := match(false); g != nil {
		return g
	}
	return match(true)
}

func pathHasPrefix(target, prefix string) bool {
	if target == prefix {
		return true
	}
	sep := string(filepath.Separator)
	if strings.HasSuffix(prefix, sep) {
		return strings.HasPrefix(target, prefix)
	}
	return strings.HasPrefix(target, prefix+sep)
}

// ResolveGoal resolves the target goal according to:
//  1. forceGlobal == true -> nil, nil
//  2. explicitRef != "" -> FindGoal(explicitRef) (error if missing)
//  3. cwd matches a bound dir -> that goal
//  4. useActiveFallback && st.ActiveGoal != "" -> FindGoal(st.ActiveGoal)
//  5. otherwise -> nil, nil
func (st *Store) ResolveGoal(explicitRef string, forceGlobal bool, cwd string, useActiveFallback bool) (*Goal, error) {
	if forceGlobal {
		return nil, nil
	}
	if strings.TrimSpace(explicitRef) != "" {
		g := st.FindGoal(explicitRef)
		if g == nil {
			return nil, fmt.Errorf("未找到目标 %q（可用 expnote goal 查看全部目标）", explicitRef)
		}
		return g, nil
	}
	if g := st.FindGoalByDir(cwd); g != nil {
		return g, nil
	}
	if useActiveFallback && st.ActiveGoal != "" {
		if g := st.FindGoal(st.ActiveGoal); g != nil && g.Status != GoalArchived {
			return g, nil
		}
	}
	return nil, nil
}

// FindItem searches all goals in the global store for a route or flaw by ID (case-insensitive).
func (st *Store) FindItem(id string) *Item {
	needle := strings.ToUpper(strings.TrimSpace(id))
	if needle == "" {
		return nil
	}
	for _, it := range st.Items {
		if strings.ToUpper(it.ID) == needle {
			return it
		}
	}
	return nil
}

// GoalLabel returns a compact display label like "G1·live-mind" for a goal ID.
func (st *Store) GoalLabel(goalID string) string {
	g := st.FindGoal(goalID)
	if g == nil {
		return goalID
	}
	if g.Slug != "" && !strings.EqualFold(g.Slug, g.ID) {
		return fmt.Sprintf("%s·%s", g.ID, g.Slug)
	}
	return g.ID
}

type AddGoalOptions struct {
	Title             string
	Slug              string
	Dirs              []string
	Mode              string
	MaxDepth          int
	MaxStall          int
	MaxRouteRuns      int
	WildRouteRuns     int
	MaxParadigmRoutes int
	StalePotential    int
	SetActive         bool
}

// AddGoal creates a new Goal in the global store.
func (st *Store) AddGoal(opts AddGoalOptions) (*Goal, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("研究总目标不能为空")
	}
	mode, err := NormalizeMode(opts.Mode)
	if err != nil {
		return nil, err
	}

	nextID := fmt.Sprintf("G%d", st.NextGSeq+1)
	slug := sanitizeSlug(opts.Slug)
	if slug == "" && len(opts.Dirs) > 0 {
		if abs, err := cleanAbsPath(opts.Dirs[0]); err == nil {
			slug = sanitizeSlug(filepath.Base(abs))
		}
	}
	if slug == "" {
		slug = strings.ToLower(nextID)
	}
	slug = st.ensureUniqueSlug(slug, opts.Slug != "")
	if slug == "" {
		return nil, fmt.Errorf("目标别名 %q 已被占用，请更换 --slug", opts.Slug)
	}

	var normDirs []string
	seenDir := make(map[string]bool)
	for _, d := range opts.Dirs {
		if strings.TrimSpace(d) == "" {
			continue
		}
		abs, err := cleanAbsPath(d)
		if err != nil {
			return nil, fmt.Errorf("解析绑定目录 %q 失败: %w", d, err)
		}
		if !seenDir[abs] {
			seenDir[abs] = true
			normDirs = append(normDirs, abs)
		}
	}

	cfg := Config{
		MaxDepth:          opts.MaxDepth,
		MaxStall:          opts.MaxStall,
		MaxRouteRuns:      opts.MaxRouteRuns,
		WildRouteRuns:     opts.WildRouteRuns,
		MaxParadigmRoutes: opts.MaxParadigmRoutes,
		StalePotential:    opts.StalePotential,
	}
	normalizeConfig(&cfg)

	st.NextGSeq++
	now := time.Now().UTC()
	g := &Goal{
		ID:        fmt.Sprintf("G%d", st.NextGSeq),
		Slug:      slug,
		Title:     title,
		Dirs:      normDirs,
		Mode:      mode,
		Status:    GoalActive,
		Config:    cfg,
		CreatedAt: now,
		UpdatedAt: now,
	}
	st.Goals = append(st.Goals, g)
	if opts.SetActive {
		st.ActiveGoal = g.ID
	}
	st.UpdatedAt = now
	return g, nil
}

func (st *Store) ensureUniqueSlug(candidate string, strict bool) string {
	if st.FindGoal(candidate) == nil {
		return candidate
	}
	if strict {
		return ""
	}
	for i := 2; i < 1000; i++ {
		alt := fmt.Sprintf("%s-%d", candidate, i)
		if st.FindGoal(alt) == nil {
			return alt
		}
	}
	return fmt.Sprintf("g%d", st.NextGSeq+1)
}

func sanitizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-':
			b.WriteRune(r)
			lastDash = r == '-'
		case unicode.IsSpace(r) || r == '/' || r == '.' || r == ':':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-_")
}

// BindDir binds a directory path to goalRef (idempotent).
func (st *Store) BindDir(goalRef, dir string) (*Goal, string, error) {
	g := st.FindGoal(goalRef)
	if g == nil {
		return nil, "", fmt.Errorf("未找到目标 %q", goalRef)
	}
	if strings.TrimSpace(dir) == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return nil, "", err
		}
	}
	abs, err := cleanAbsPath(dir)
	if err != nil {
		return nil, "", err
	}
	for _, existing := range g.Dirs {
		if existing == abs {
			return g, abs, nil
		}
	}
	g.Dirs = append(g.Dirs, abs)
	now := time.Now().UTC()
	g.UpdatedAt = now
	st.UpdatedAt = now
	return g, abs, nil
}

// UnbindDir removes a bound directory path from goalRef.
func (st *Store) UnbindDir(goalRef, dir string) (*Goal, string, error) {
	g := st.FindGoal(goalRef)
	if g == nil {
		return nil, "", fmt.Errorf("未找到目标 %q", goalRef)
	}
	if strings.TrimSpace(dir) == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return nil, "", err
		}
	}
	abs, err := cleanAbsPath(dir)
	if err != nil {
		return nil, "", err
	}
	var next []string
	removed := false
	for _, existing := range g.Dirs {
		if existing == abs {
			removed = true
			continue
		}
		next = append(next, existing)
	}
	if !removed {
		return nil, "", fmt.Errorf("目标 %s 未绑定目录 %s", g.ID, abs)
	}
	g.Dirs = next
	now := time.Now().UTC()
	g.UpdatedAt = now
	st.UpdatedAt = now
	return g, abs, nil
}

// SetActiveGoal sets or clears the default active goal for unbound directories.
func (st *Store) SetActiveGoal(ref string) (*Goal, error) {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "clear") {
		st.ActiveGoal = ""
		st.UpdatedAt = time.Now().UTC()
		return nil, nil
	}
	g := st.FindGoal(trimmed)
	if g == nil {
		return nil, fmt.Errorf("未找到目标 %q", ref)
	}
	if g.Status == GoalArchived {
		return nil, fmt.Errorf("目标 %s (%s) 已归档，请先 reopen 再设为当前默认目标", g.ID, g.Slug)
	}
	st.ActiveGoal = g.ID
	st.UpdatedAt = time.Now().UTC()
	return g, nil
}

// SetGoalStatus changes a goal's status (active | paused | archived).
func (st *Store) SetGoalStatus(goalRef, status string) (*Goal, error) {
	g := st.FindGoal(goalRef)
	if g == nil {
		return nil, fmt.Errorf("未找到目标 %q", goalRef)
	}
	switch status {
	case GoalActive, GoalPaused, GoalArchived:
	default:
		return nil, fmt.Errorf("无效目标状态 %q，可选值: active | paused | archived", status)
	}
	g.Status = status
	if status == GoalArchived && st.ActiveGoal == g.ID {
		st.ActiveGoal = ""
	}
	now := time.Now().UTC()
	g.UpdatedAt = now
	st.UpdatedAt = now
	return g, nil
}

// UpdateGoal updates title and/or slug of an existing goal.
func (st *Store) UpdateGoal(goalRef, newTitle, newSlug string, setTitle, setSlug bool) (*Goal, error) {
	g := st.FindGoal(goalRef)
	if g == nil {
		return nil, fmt.Errorf("未找到目标 %q", goalRef)
	}
	if !setTitle && !setSlug {
		return nil, fmt.Errorf("请至少指定 --title 或 --slug")
	}
	if setTitle {
		t := strings.TrimSpace(newTitle)
		if t == "" {
			return nil, fmt.Errorf("目标描述不能为空")
		}
		g.Title = t
	}
	if setSlug {
		s := sanitizeSlug(newSlug)
		if s == "" {
			return nil, fmt.Errorf("无效的目标别名 %q", newSlug)
		}
		if other := st.FindGoal(s); other != nil && other.ID != g.ID {
			return nil, fmt.Errorf("别名 %q 已被目标 %s 占用", s, other.ID)
		}
		g.Slug = s
	}
	now := time.Now().UTC()
	g.UpdatedAt = now
	st.UpdatedAt = now
	return g, nil
}

type MergeGoalOptions struct {
	FreezeLive bool // Freeze active/paused/candidate routes from source goal as historical baselines
	TagOrigin  bool // Prefix top-level route titles from source goal with [<src.Slug>] if absent
}

type MergeGoalResult struct {
	SourceID      string
	SourceSlug    string
	Target        *Goal
	MovedRoutes   int
	MovedFlaws    int
	FrozenRoutes  int
	MovedScenes   int
	MovedDeltas   int
	MovedClues    int
	MergedDirs    int
	MovedDecision int
	MovedAudits   int
}

// MergeGoal merges all routes, flaws, scenes, deltas, dirs, decisions, and premise audits
// from srcRef into dstRef, then removes the emptied source goal.
func (st *Store) MergeGoal(srcRef, dstRef string, opts MergeGoalOptions) (*MergeGoalResult, error) {
	src := st.FindGoal(srcRef)
	if src == nil {
		return nil, fmt.Errorf("未找到源目标 %q", srcRef)
	}
	dst := st.FindGoal(dstRef)
	if dst == nil {
		return nil, fmt.Errorf("未找到主目标 %q", dstRef)
	}
	if src.ID == dst.ID {
		return nil, fmt.Errorf("源目标与主目标不能是同一个 (%s)", src.ID)
	}

	now := time.Now().UTC()
	res := &MergeGoalResult{
		SourceID:   src.ID,
		SourceSlug: src.Slug,
		Target:     dst,
	}

	prefix := ""
	if opts.TagOrigin && src.Slug != "" {
		prefix = fmt.Sprintf("[%s] ", src.Slug)
	}

	// 1. Move all Items (routes & flaws) from src to dst.
	for _, it := range st.Items {
		if it.GoalID != src.ID {
			continue
		}
		it.GoalID = dst.ID
		if it.Kind == KindRoute {
			res.MovedRoutes++
			if prefix != "" && !strings.HasPrefix(strings.ToLower(it.Title), strings.ToLower(prefix)) {
				it.Title = prefix + it.Title
			}
			if opts.FreezeLive && (it.Status == StatusActive || it.Status == StatusPaused || it.Status == StatusCandidate) {
				it.Status = StatusBaseline
				it.Owner = ""
				it.ClaimedAt = nil
				it.ClaimNote = ""
				it.ClaimExpect = ""
				it.ClaimWorktree = ""
				it.Probation = false
				it.ReviewRequired = false
				it.ReviewReason = ""
				it.ApprovedBudget = 0
				it.StopIf = ""
				if strings.TrimSpace(it.Lesson) == "" {
					it.Lesson = fmt.Sprintf("由历史目标 %s(%s) 合并收口为阶段对照基线", src.ID, src.Slug)
				}
				res.FrozenRoutes++
			}
		} else {
			res.MovedFlaws++
			if opts.FreezeLive && it.Status != StatusAbandoned && it.Status != StatusResolved {
				it.Status = StatusPaused
				it.Owner = ""
				it.ClaimedAt = nil
				it.ClaimNote = ""
				it.ClaimExpect = ""
				it.ClaimWorktree = ""
				it.ReviewRequired = false
				it.ReviewReason = ""
				it.ApprovedBudget = 0
				it.StopIf = ""
			}
		}
		it.UpdatedAt = now
	}

	// 2. Re-link Scenes pointing to src -> dst (deduplicated).
	for _, sc := range st.Scenes {
		if !containsID(sc.GoalIDs, src.ID) {
			continue
		}
		var next []string
		for _, gid := range sc.GoalIDs {
			if strings.EqualFold(gid, src.ID) {
				if !containsID(next, dst.ID) {
					next = append(next, dst.ID)
				}
				continue
			}
			if !containsID(next, gid) {
				next = append(next, gid)
			}
		}
		sc.GoalIDs = next
		sc.UpdatedAt = now
		res.MovedScenes++
	}

	// 3. Re-link Deltas originated from src -> dst.
	for _, d := range st.Deltas {
		if strings.EqualFold(d.SourceGoalID, src.ID) {
			d.SourceGoalID = dst.ID
			d.UpdatedAt = now
			res.MovedDeltas++
		}
	}

	// 3b. Re-link Clues pointing to src -> dst (deduplicated).
	for _, c := range st.Clues {
		if !containsID(c.GoalIDs, src.ID) {
			continue
		}
		var next []string
		for _, gid := range c.GoalIDs {
			if strings.EqualFold(gid, src.ID) {
				if !containsID(next, dst.ID) {
					next = append(next, dst.ID)
				}
				continue
			}
			if !containsID(next, gid) {
				next = append(next, gid)
			}
		}
		c.GoalIDs = next
		c.UpdatedAt = now
		res.MovedClues++
	}

	// 4. Merge bound directories (deduplicated).
	for _, p := range st.Posts {
		if strings.EqualFold(p.GoalID, src.ID) {
			p.GoalID = dst.ID
			p.UpdatedAt = now
		}
	}
	for _, dir := range src.Dirs {
		exists := false
		for _, existing := range dst.Dirs {
			if existing == dir {
				exists = true
				break
			}
		}
		if !exists {
			dst.Dirs = append(dst.Dirs, dir)
			res.MergedDirs++
		}
	}

	// 5. Append Decisions and PremiseAudits with re-indexed Seq.
	for _, dec := range src.Decisions {
		cp := *dec
		cp.Seq = len(dst.Decisions) + 1
		dst.Decisions = append(dst.Decisions, &cp)
		res.MovedDecision++
	}
	for _, a := range src.PremiseAudits {
		cp := *a
		cp.Seq = len(dst.PremiseAudits) + 1
		dst.PremiseAudits = append(dst.PremiseAudits, &cp)
		res.MovedAudits++
	}

	// 6. Merge run counters cleanly without triggering bogus GOAL_DRIFT on a freshly consolidated goal.
	dstHadRuns := dst.TotalRuns > 0
	dst.TotalRuns += src.TotalRuns
	if !dstHadRuns && opts.FreezeLive {
		dst.LastGoalMove = dst.TotalRuns
	} else {
		dst.LastGoalMove += src.LastGoalMove
	}
	if !opts.FreezeLive && dst.FocusID == "" && src.FocusID != "" {
		dst.FocusID = src.FocusID
	}
	if !src.CreatedAt.IsZero() && (dst.CreatedAt.IsZero() || src.CreatedAt.Before(dst.CreatedAt)) {
		dst.CreatedAt = src.CreatedAt
	}
	dst.UpdatedAt = now

	if st.ActiveGoal == src.ID {
		st.ActiveGoal = dst.ID
	}

	// 7. Remove emptied source goal from store.
	var remaining []*Goal
	for _, g := range st.Goals {
		if g.ID == src.ID {
			continue
		}
		remaining = append(remaining, g)
	}
	st.Goals = remaining
	st.UpdatedAt = now
	return res, nil
}

// SearchHit represents one cross-goal match returned by Store.Search.
type SearchHit struct {
	Kind    string // "goal" | "route" | "flaw" | "scene" | "delta"
	ID      string
	GoalRef string // e.g. "G1·live-mind" or "全局"
	Status  string
	Title   string
	Snippet string
}

// Search performs a case-insensitive keyword search across all goals, routes, flaws, lessons, scenes, and deltas.
func (st *Store) Search(query string) []SearchHit {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	match := func(fields ...string) (string, bool) {
		for _, f := range fields {
			if f != "" && strings.Contains(strings.ToLower(f), q) {
				return f, true
			}
		}
		return "", false
	}

	var hits []SearchHit
	for _, g := range st.Goals {
		if _, ok := match(g.ID, g.Slug, g.Title, strings.Join(g.Dirs, " ")); ok {
			hits = append(hits, SearchHit{
				Kind:    "goal",
				ID:      g.ID,
				GoalRef: st.GoalLabel(g.ID),
				Status:  g.Status,
				Title:   g.Title,
			})
		}
	}
	for _, d := range st.Deltas {
		if snip, ok := match(d.ID, d.Key, d.Title, d.Domain, d.BeatsBaseline, d.Gain, d.Scope, d.CodeRef, d.SourceProject); ok {
			ref := "全局"
			if d.SourceGoalID != "" {
				ref = st.GoalLabel(d.SourceGoalID)
			} else if d.SourceProject != "" {
				ref = d.SourceProject
			}
			hits = append(hits, SearchHit{
				Kind:    "delta",
				ID:      d.ID,
				GoalRef: ref,
				Status:  d.Status,
				Title:   d.Title,
				Snippet: snip,
			})
		}
	}
	for _, sc := range st.Scenes {
		if snip, ok := match(sc.ID, sc.Title, sc.Observed, sc.Expected, sc.Evidence); ok {
			ref := "全局未归属"
			if len(sc.GoalIDs) > 0 {
				labels := make([]string, 0, len(sc.GoalIDs))
				for _, gid := range sc.GoalIDs {
					labels = append(labels, st.GoalLabel(gid))
				}
				ref = strings.Join(labels, ",")
			}
			hits = append(hits, SearchHit{
				Kind:    "scene",
				ID:      sc.ID,
				GoalRef: ref,
				Status:  sc.Status,
				Title:   sc.Title,
				Snippet: snip,
			})
		}
	}
	for _, c := range st.Clues {
		if snip, ok := match(c.ID, c.Source, c.Title, c.Field, c.Mechanism, c.Note, c.FromClue); ok {
			ref := "全局"
			if len(c.GoalIDs) > 0 {
				labels := make([]string, 0, len(c.GoalIDs))
				for _, gid := range c.GoalIDs {
					labels = append(labels, st.GoalLabel(gid))
				}
				ref = strings.Join(labels, ",")
			}
			hits = append(hits, SearchHit{
				Kind:    "clue",
				ID:      c.ID,
				GoalRef: ref,
				Status:  c.Status,
				Title:   c.Title,
				Snippet: snip,
			})
		}
	}
	for _, p := range st.Posts {
		if snip, ok := match(p.ID, p.Kind, p.Message, p.By, p.Resolution, strings.Join(p.Refs, " ")); ok {
			ref := "全局"
			if p.GoalID != "" {
				ref = st.GoalLabel(p.GoalID)
			}
			hits = append(hits, SearchHit{
				Kind:    "post",
				ID:      p.ID,
				GoalRef: ref,
				Status:  p.Status,
				Title:   p.Message,
				Snippet: snip,
			})
		}
	}
	for _, it := range st.Items {
		var runTexts []string
		for _, r := range it.Runs {
			if r.Expected != "" {
				runTexts = append(runTexts, r.Expected)
			}
			runTexts = append(runTexts, r.Summary)
		}
		for _, v := range it.Verifications {
			runTexts = append(runTexts, v.By, v.Evidence, v.Note)
		}
		if snip, ok := match(it.ID, it.Title, it.Lesson, it.Solves, it.EndToEnd, it.Ceiling, it.Breaks, it.Novelty, it.Taboo, it.TagWhy, it.ClaimExpect, it.ClaimWorktree, strings.Join(runTexts, " | ")); ok {
			hits = append(hits, SearchHit{
				Kind:    it.Kind,
				ID:      it.ID,
				GoalRef: st.GoalLabel(it.GoalID),
				Status:  it.Status,
				Title:   it.Title,
				Snippet: snip,
			})
		}
	}
	return hits
}
