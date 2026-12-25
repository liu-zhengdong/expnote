package store

import (
	"fmt"
	"strings"
	"time"
)

// IsDeltaIDFormat reports whether raw looks like a Delta ID (e.g. "D1", "d12").
func IsDeltaIDFormat(raw string) bool {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) < 2 || s[0] != 'D' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// FindDelta looks up a global delta by ID (D#) or stable Key (case-insensitive).
func (st *Store) FindDelta(ref string) *Delta {
	needle := strings.ToUpper(strings.TrimSpace(ref))
	if needle == "" {
		return nil
	}
	for _, d := range st.Deltas {
		if strings.ToUpper(d.ID) == needle || (d.Key != "" && strings.ToUpper(d.Key) == needle) {
			return d
		}
	}
	return nil
}

// ProvenDeltas returns all deltas that have cleared the beats-SOTA bar (proven first, then narrowed).
func (st *Store) ProvenDeltas() []*Delta {
	var proven, narrowed []*Delta
	for _, d := range st.Deltas {
		switch d.Status {
		case DeltaProven:
			proven = append(proven, d)
		case DeltaNarrowed:
			narrowed = append(narrowed, d)
		}
	}
	return append(proven, narrowed...)
}

// DeltasForGoal returns deltas originated from goalID.
func (st *Store) DeltasForGoal(goalID string) []*Delta {
	var out []*Delta
	for _, d := range st.Deltas {
		if strings.EqualFold(d.SourceGoalID, goalID) {
			out = append(out, d)
		}
	}
	return out
}

// ParseDeltaIDs parses comma/space-separated global delta refs (D# or Key),
// validates existence and non-retired status, and returns deduplicated canonical D# IDs in order.
func (st *Store) ParseDeltaIDs(raw string) ([]string, error) {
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
		d := st.FindDelta(tok)
		if d == nil {
			return nil, fmt.Errorf("未找到正向增量 %q（请先运行 expnote delta 查看全局武器库）", tok)
		}
		if d.Status == DeltaRetired {
			return nil, fmt.Errorf("正向增量 %s「%s」已归档，如需复用请先 expnote delta %s --reopen", d.ID, d.Title, d.ID)
		}
		if !seen[d.ID] {
			seen[d.ID] = true
			out = append(out, d.ID)
		}
	}
	return out, nil
}

type AddDeltaOptions struct {
	GoalID        string
	SourceProject string
	Title         string
	Domain        string
	FromID        string
	Gain          string
	Scope         string
	CodeRef       string
}

// AddDelta records a reusable positive mechanism in the unified global delta pool.
func (st *Store) AddDelta(opts AddDeltaOptions) (*Delta, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("正向增量/小武器名称不能为空")
	}
	goalID := ""
	if strings.TrimSpace(opts.GoalID) != "" {
		g := st.FindGoal(opts.GoalID)
		if g == nil {
			return nil, fmt.Errorf("未找到来源目标 %q", opts.GoalID)
		}
		goalID = g.ID
	}
	fromID := ""
	if trimmedFrom := strings.TrimSpace(opts.FromID); trimmedFrom != "" {
		it := st.FindItem(trimmedFrom)
		if it == nil {
			return nil, fmt.Errorf("未找到来源路线或矛盾 %q", trimmedFrom)
		}
		fromID = it.ID
		if goalID == "" {
			goalID = it.GoalID
		}
	}
	st.NextDSeq++
	now := time.Now().UTC()
	d := &Delta{
		ID:            fmt.Sprintf("D%d", st.NextDSeq),
		Title:         title,
		Domain:        strings.TrimSpace(opts.Domain),
		SourceGoalID:  goalID,
		SourceProject: strings.TrimSpace(opts.SourceProject),
		FromID:        fromID,
		Gain:          strings.TrimSpace(opts.Gain),
		Scope:         strings.TrimSpace(opts.Scope),
		CodeRef:       strings.TrimSpace(opts.CodeRef),
		Status:        DeltaActive,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	st.Deltas = append(st.Deltas, d)
	st.UpdatedAt = now
	return d, nil
}

type UpdateDeltaOptions struct {
	ID            string
	Title         string
	Domain        string
	FromID        string
	BeatsBaseline string
	Gain          string
	Scope         string
	CodeRef       string
	SetTitle      bool
	SetDomain     bool
	SetFromID     bool
	SetBeats      bool
	SetGain       bool
	SetScope      bool
	SetCodeRef    bool
}

// UpdateDelta edits fields on an existing global delta.
func (st *Store) UpdateDelta(opts UpdateDeltaOptions) (*Delta, error) {
	d := st.FindDelta(opts.ID)
	if d == nil {
		return nil, fmt.Errorf("未找到正向增量 %q", opts.ID)
	}
	if !opts.SetTitle && !opts.SetDomain && !opts.SetFromID && !opts.SetBeats && !opts.SetGain && !opts.SetScope && !opts.SetCodeRef {
		return nil, fmt.Errorf("请至少指定 --title、--domain、--from、--beats、--gain、--scope 或 --code 之一进行更新")
	}
	if opts.SetTitle {
		t := strings.TrimSpace(opts.Title)
		if t == "" {
			return nil, fmt.Errorf("正向增量名称不能为空")
		}
		d.Title = t
	}
	if opts.SetDomain {
		d.Domain = strings.TrimSpace(opts.Domain)
	}
	if opts.SetFromID {
		trimmed := strings.TrimSpace(opts.FromID)
		if trimmed == "" {
			d.FromID = ""
		} else {
			it := st.FindItem(trimmed)
			if it == nil {
				return nil, fmt.Errorf("未找到来源路线或矛盾 %q", trimmed)
			}
			d.FromID = it.ID
			if d.SourceGoalID == "" {
				d.SourceGoalID = it.GoalID
			}
		}
	}
	if opts.SetBeats {
		d.BeatsBaseline = strings.TrimSpace(opts.BeatsBaseline)
	}
	if opts.SetGain {
		d.Gain = strings.TrimSpace(opts.Gain)
	}
	if opts.SetScope {
		d.Scope = strings.TrimSpace(opts.Scope)
	}
	if opts.SetCodeRef {
		d.CodeRef = strings.TrimSpace(opts.CodeRef)
	}
	now := time.Now().UTC()
	d.UpdatedAt = now
	st.UpdatedAt = now
	return d, nil
}

type ProveDeltaOptions struct {
	DeltaRef      string
	Key           string
	Domain        string
	BeatsBaseline string
	OurDelta      string
	Gain          string
	Scope         string
	CodeRef       string
	By            string
}

// ProveDelta upgrades a vetted delta to `proven` in place after enforcing the beats-SOTA bar.
func (st *Store) ProveDelta(opts ProveDeltaOptions) (*Delta, error) {
	d := st.FindDelta(opts.DeltaRef)
	if d == nil {
		return nil, fmt.Errorf("未找到正向增量 %q", opts.DeltaRef)
	}
	if d.Status == DeltaRetired {
		return nil, fmt.Errorf("%s 已归档，请先 --reopen 再升级为 proven", d.ID)
	}

	key := strings.ToUpper(strings.TrimSpace(opts.Key))
	if key == "" {
		key = d.Key
	}
	if key != "" {
		if other := st.FindDelta(key); other != nil && other.ID != d.ID {
			return nil, fmt.Errorf("武器代号 %s 已被 %s 占用，请更换 --key", key, other.ID)
		}
	}

	domain := strings.TrimSpace(opts.Domain)
	if domain == "" {
		domain = d.Domain
	}
	beats := strings.TrimSpace(opts.BeatsBaseline)
	if beats == "" {
		beats = d.BeatsBaseline
	}
	title := strings.TrimSpace(opts.OurDelta)
	if title == "" {
		title = d.Title
	}
	gain := strings.TrimSpace(opts.Gain)
	if gain == "" {
		gain = d.Gain
	}
	scope := strings.TrimSpace(opts.Scope)
	if scope == "" {
		scope = d.Scope
	}
	codeRef := strings.TrimSpace(opts.CodeRef)
	if codeRef == "" {
		codeRef = d.CodeRef
	}

	var missing []string
	if domain == "" {
		missing = append(missing, "--domain（如 streaming-memory）")
	}
	if beats == "" {
		missing = append(missing, "--beats（明确打赢的公开强基线）")
	}
	if gain == "" {
		missing = append(missing, "--gain（受控实证增益）")
	}
	if scope == "" {
		missing = append(missing, "--scope（诚实适用边界）")
	}
	if codeRef == "" {
		missing = append(missing, "--code（源码复用入口）")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("升级为 proven 正向武器门禁拦截，缺少必填项：%s", strings.Join(missing, "、"))
	}
	verified := HasVerifiedPass(d.Verifications)
	if !verified && d.FromID != "" {
		if src := st.FindItem(d.FromID); src != nil {
			verified = HasIndependentPass(src)
		}
	}
	if err := RequireVerified(d.ID, fmt.Sprintf("武器 %s 升格为 proven（胜过公开强基线）", d.ID), opts.By, verified, d.ID); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	d.Key = key
	d.Title = title
	d.Domain = domain
	d.BeatsBaseline = beats
	d.Gain = gain
	d.Scope = scope
	d.CodeRef = codeRef
	d.Status = DeltaProven
	d.RetireNote = ""
	d.UpdatedAt = now
	st.UpdatedAt = now
	return d, nil
}

// NarrowDelta marks a proven delta as narrowed and records the updated honest valid scope.
func (st *Store) NarrowDelta(deltaRef, scope string) (*Delta, error) {
	d := st.FindDelta(deltaRef)
	if d == nil {
		return nil, fmt.Errorf("未找到正向增量 %q", deltaRef)
	}
	trimmed := strings.TrimSpace(scope)
	if trimmed == "" {
		return nil, fmt.Errorf("收缩边界必须通过 --scope 写明新的诚实适用范围与限制")
	}
	now := time.Now().UTC()
	d.Status = DeltaNarrowed
	d.Scope = trimmed
	d.UpdatedAt = now
	st.UpdatedAt = now
	return d, nil
}

// RetireDelta archives a delta when superseded or disproved under stricter tests.
func (st *Store) RetireDelta(deltaRef, reason string) (*Delta, error) {
	d := st.FindDelta(deltaRef)
	if d == nil {
		return nil, fmt.Errorf("未找到正向增量 %q", deltaRef)
	}
	now := time.Now().UTC()
	d.Status = DeltaRetired
	if r := strings.TrimSpace(reason); r != "" {
		d.RetireNote = r
	}
	d.UpdatedAt = now
	st.UpdatedAt = now
	return d, nil
}

// ReopenDelta restores a retired delta back to active (or proven if it already passed the beats-SOTA bar).
func (st *Store) ReopenDelta(deltaRef string) (*Delta, error) {
	d := st.FindDelta(deltaRef)
	if d == nil {
		return nil, fmt.Errorf("未找到正向增量 %q", deltaRef)
	}
	now := time.Now().UTC()
	if d.BeatsBaseline != "" && d.Domain != "" && d.Gain != "" && d.Scope != "" && d.CodeRef != "" {
		d.Status = DeltaProven
	} else {
		d.Status = DeltaActive
	}
	d.RetireNote = ""
	d.UpdatedAt = now
	st.UpdatedAt = now
	return d, nil
}

// DeltaUsage summarizes which routes across the store (or a single goal) reuse a delta.
type DeltaUsage struct {
	LiveRoutes   []string
	ClosedRoutes []string
	Goals        []string
}

// UsageForDelta computes which routes declared `--deltas <D#>`.
// When goalID is empty, labels include goal tags for cross-goal clarity.
func (st *Store) UsageForDelta(deltaID, goalID string) DeltaUsage {
	needle := strings.ToUpper(strings.TrimSpace(deltaID))
	var usage DeltaUsage
	seenGoal := make(map[string]bool)
	for _, it := range st.Items {
		if it.Kind != KindRoute {
			continue
		}
		if goalID != "" && !strings.EqualFold(it.GoalID, goalID) {
			continue
		}
		if !containsID(it.UsesDeltas, needle) {
			continue
		}
		label := it.ID
		if goalID == "" {
			label = fmt.Sprintf("%s(%s)", it.ID, st.GoalLabel(it.GoalID))
		}
		if it.Status == StatusAbandoned || it.Status == StatusBaseline {
			usage.ClosedRoutes = append(usage.ClosedRoutes, label)
		} else {
			usage.LiveRoutes = append(usage.LiveRoutes, label)
		}
		if !seenGoal[it.GoalID] {
			seenGoal[it.GoalID] = true
			usage.Goals = append(usage.Goals, st.GoalLabel(it.GoalID))
		}
	}
	return usage
}

// UnreusedActiveDeltas returns active deltas originated from this goal whose source route
// is closed (or unspecified) and that currently have zero live routes reusing them.
func (v *GoalView) UnreusedActiveDeltas() []*Delta {
	var out []*Delta
	for _, d := range v.Store.DeltasForGoal(v.Goal.ID) {
		if d.Status != DeltaActive {
			continue
		}
		if d.FromID != "" {
			if root := v.RootRouteOf(d.FromID); root != nil && root.Status != StatusAbandoned && root.Status != StatusBaseline {
				continue
			}
		}
		if len(v.Store.UsageForDelta(d.ID, "").LiveRoutes) == 0 {
			out = append(out, d)
		}
	}
	return out
}
