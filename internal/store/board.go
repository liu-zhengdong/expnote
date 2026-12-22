package store

import (
	"fmt"
	"strings"
	"time"
)

// IsPostIDFormat reports whether s looks like B1, B2, ...
func IsPostIDFormat(s string) bool {
	return parseIDSeq(s, 'B') > 0
}

// NormalizePostKind normalizes board post kinds.
func NormalizePostKind(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "tip", "note", "info":
		return PostTip, nil
	case "warn", "warning", "alert", "pitfall", "bug":
		return PostWarn, nil
	case "directive", "dir", "constraint", "rule", "steer":
		return PostDirective, nil
	case "sync", "status", "coord":
		return PostSync, nil
	default:
		return "", fmt.Errorf("无效公告类型 %q，可选值: warn | tip | directive | sync", raw)
	}
}

// NormalizeVerdict normalizes peer verification verdicts.
func NormalizeVerdict(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pass", "ok", "verified", "confirm", "confirmed", "approve":
		return VerdictPass, nil
	case "challenge", "fail", "refute", "dispute", "question", "reject":
		return VerdictChallenge, nil
	default:
		return "", fmt.Errorf("无效复核结论 %q，可选值: pass | challenge", raw)
	}
}

// FindPost looks up a board post by ID (case-insensitive).
func (st *Store) FindPost(id string) *Post {
	target := strings.ToUpper(strings.TrimSpace(id))
	if target == "" {
		return nil
	}
	for _, p := range st.Posts {
		if strings.ToUpper(p.ID) == target {
			return p
		}
	}
	return nil
}

// PostsForGoal returns posts scoped to goalID (plus global posts when includeGlobal is true).
func (st *Store) PostsForGoal(goalID string, includeGlobal, includeResolved bool) []*Post {
	var out []*Post
	for _, p := range st.Posts {
		if !includeResolved && p.Status == PostResolved {
			continue
		}
		if goalID == "" {
			out = append(out, p)
			continue
		}
		if strings.EqualFold(p.GoalID, goalID) || (includeGlobal && p.GoalID == "") {
			out = append(out, p)
		}
	}
	return out
}

// OpenBoardSummary returns pinned open posts and latest unpinned open posts (newest first).
func (st *Store) OpenBoardSummary(goalID string, recentLimit int) (pinned []*Post, recent []*Post, extraRecent int) {
	all := st.PostsForGoal(goalID, true, false)
	var unpinned []*Post
	for i := len(all) - 1; i >= 0; i-- {
		p := all[i]
		if p.Pinned {
			pinned = append(pinned, p)
		} else {
			unpinned = append(unpinned, p)
		}
	}
	if recentLimit > 0 && len(unpinned) > recentLimit {
		extraRecent = len(unpinned) - recentLimit
		recent = unpinned[:recentLimit]
	} else {
		recent = unpinned
	}
	return pinned, recent, extraRecent
}

type AddPostOptions struct {
	GoalID  string
	Kind    string
	Message string
	Refs    string
	By      string
	Pin     bool
	NoPin   bool
}

// AddPost publishes a concise high-signal message to the shared board.
func (st *Store) AddPost(opts AddPostOptions) (*Post, error) {
	msg := strings.TrimSpace(opts.Message)
	if msg == "" {
		return nil, fmt.Errorf("公告内容不能为空")
	}
	kind, err := NormalizePostKind(opts.Kind)
	if err != nil {
		return nil, err
	}
	goalID := strings.TrimSpace(opts.GoalID)
	if goalID != "" {
		g := st.FindGoal(goalID)
		if g == nil {
			return nil, fmt.Errorf("未找到目标 %q", goalID)
		}
		goalID = g.ID
	}
	refs, err := st.parsePostRefs(opts.Refs)
	if err != nil {
		return nil, err
	}

	pinned := opts.Pin
	if kind == PostDirective && !opts.NoPin {
		pinned = true
	}

	st.NextBSeq++
	now := time.Now().UTC()
	p := &Post{
		ID:        fmt.Sprintf("B%d", st.NextBSeq),
		GoalID:    goalID,
		Kind:      kind,
		Message:   msg,
		Refs:      refs,
		By:        strings.TrimSpace(opts.By),
		Pinned:    pinned,
		Status:    PostOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}
	st.Posts = append(st.Posts, p)
	st.UpdatedAt = now
	return p, nil
}

func (st *Store) parsePostRefs(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	tokens := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == ';' || r == '，'
	})
	var out []string
	seen := make(map[string]bool)
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		var resolved string
		switch {
		case st.FindItem(tok) != nil:
			resolved = st.FindItem(tok).ID
		case st.FindDelta(tok) != nil:
			resolved = st.FindDelta(tok).ID
		case st.FindMilestone(tok) != nil:
			resolved = st.FindMilestone(tok).ID
		case st.FindScene(tok) != nil:
			resolved = st.FindScene(tok).ID
		case st.FindClue(tok) != nil:
			resolved = st.FindClue(tok).ID
		case st.FindPost(tok) != nil:
			resolved = st.FindPost(tok).ID
		default:
			return nil, fmt.Errorf("公告引用了不存在的对象 %q", tok)
		}
		if !seen[resolved] {
			seen[resolved] = true
			out = append(out, resolved)
		}
	}
	return out, nil
}

type UpdatePostOptions struct {
	ID         string
	Pin        bool
	Unpin      bool
	Resolve    bool
	Reopen     bool
	Resolution string
}

// UpdatePost pins, unpins, resolves, or reopens an existing board post.
func (st *Store) UpdatePost(opts UpdatePostOptions) (*Post, error) {
	p := st.FindPost(opts.ID)
	if p == nil {
		return nil, fmt.Errorf("未找到公告 %q", opts.ID)
	}
	if opts.Pin && opts.Unpin {
		return nil, fmt.Errorf("--pin 与 --unpin 不能同时使用")
	}
	if opts.Resolve && opts.Reopen {
		return nil, fmt.Errorf("--resolve 与 --reopen 不能同时使用")
	}
	changed := false
	if opts.Pin {
		p.Pinned = true
		changed = true
	}
	if opts.Unpin {
		p.Pinned = false
		changed = true
	}
	if opts.Resolve {
		p.Status = PostResolved
		p.Pinned = false
		if r := strings.TrimSpace(opts.Resolution); r != "" {
			p.Resolution = r
		}
		changed = true
	}
	if opts.Reopen {
		p.Status = PostOpen
		p.Resolution = ""
		changed = true
	}
	if !changed {
		return nil, fmt.Errorf("请指定至少一项操作：--pin / --unpin / --resolve / --reopen")
	}
	now := time.Now().UTC()
	p.UpdatedAt = now
	st.UpdatedAt = now
	return p, nil
}

type VerifyOptions struct {
	TargetID string
	By       string
	Verdict  string
	Evidence string
	Note     string
}

type VerifyResult struct {
	TargetKind   string // "route" | "flaw" | "delta" | "milestone"
	TargetID     string
	TargetTitle  string
	GoalID       string
	Verification Verification
}

// VerifyTarget records an independent peer verification (pass) or counterexample challenge
// on a Route, Flaw, Delta, or Milestone. Self-passing one's own work is blocked with GateError.
func (st *Store) VerifyTarget(opts VerifyOptions) (*VerifyResult, error) {
	by := strings.TrimSpace(opts.By)
	if by == "" {
		return nil, fmt.Errorf("独立复核必须指定复核者（传 --by <名称> 或设置环境变量 EXPNOTE_ACTOR）")
	}
	verdict, err := NormalizeVerdict(opts.Verdict)
	if err != nil {
		return nil, err
	}
	ev := strings.TrimSpace(opts.Evidence)
	note := strings.TrimSpace(opts.Note)
	if verdict == VerdictChallenge && ev == "" && note == "" {
		return nil, fmt.Errorf("提出独立质疑 (--verdict challenge) 时须提供 --note 或 --evidence 说明反例依据")
	}

	now := time.Now().UTC()
	ver := Verification{
		By:        by,
		Verdict:   verdict,
		Evidence:  ev,
		Note:      note,
		CreatedAt: now,
	}

	target := strings.TrimSpace(opts.TargetID)
	if it := st.FindItem(target); it != nil {
		if verdict == VerdictPass {
			if err := checkIndependentAuthor(it.ID, by, itemAuthor(it)); err != nil {
				return nil, err
			}
		}
		it.Verifications = append(it.Verifications, ver)
		it.UpdatedAt = now
		st.UpdatedAt = now
		return &VerifyResult{
			TargetKind:   it.Kind,
			TargetID:     it.ID,
			TargetTitle:  it.Title,
			GoalID:       it.GoalID,
			Verification: ver,
		}, nil
	}
	if d := st.FindDelta(target); d != nil {
		if verdict == VerdictPass && d.FromID != "" {
			if src := st.FindItem(d.FromID); src != nil {
				if err := checkIndependentAuthor(d.ID, by, itemAuthor(src)); err != nil {
					return nil, err
				}
			}
		}
		d.Verifications = append(d.Verifications, ver)
		d.UpdatedAt = now
		st.UpdatedAt = now
		return &VerifyResult{
			TargetKind:   "delta",
			TargetID:     d.ID,
			TargetTitle:  d.Title,
			GoalID:       d.SourceGoalID,
			Verification: ver,
		}, nil
	}
	if m := st.FindMilestone(target); m != nil {
		if verdict == VerdictPass && m.ChampionID != "" {
			if champ := st.FindItem(m.ChampionID); champ != nil {
				if err := checkIndependentAuthor(m.ID, by, itemAuthor(champ)); err != nil {
					return nil, err
				}
			}
		}
		m.Verifications = append(m.Verifications, ver)
		m.UpdatedAt = now
		st.UpdatedAt = now
		return &VerifyResult{
			TargetKind:   "milestone",
			TargetID:     m.ID,
			TargetTitle:  m.Title,
			GoalID:       m.GoalID,
			Verification: ver,
		}, nil
	}
	return nil, fmt.Errorf("未找到可复核的对象 %q（支持 R# / F# / D# / M#）", target)
}

func itemAuthor(it *Item) string {
	for i := len(it.Runs) - 1; i >= 0; i-- {
		if a := strings.TrimSpace(it.Runs[i].By); a != "" {
			return a
		}
	}
	if a := strings.TrimSpace(it.Owner); a != "" {
		return a
	}
	return strings.TrimSpace(it.ProposedBy)
}

func checkIndependentAuthor(targetID, verifier, author string) error {
	if author != "" && strings.EqualFold(author, verifier) {
		return &GateError{
			Code:    "SELF_VERIFY_BLOCKED",
			ItemID:  targetID,
			Message: fmt.Sprintf("背靠背复核拦截：%s 的最新产物执行者正是 %s，禁止自签 pass", targetID, author),
			Hint:    fmt.Sprintf("请由其他独立成员/审计员核对原始产物后执行 expnote verify %s --verdict pass --by <他人名称>（若要自查翻车反例，可使用 --verdict challenge）", targetID),
		}
	}
	return nil
}

// LatestVerification returns the most recent verification entry if any.
func LatestVerification(list []Verification) *Verification {
	if len(list) == 0 {
		return nil
	}
	v := list[len(list)-1]
	return &v
}
