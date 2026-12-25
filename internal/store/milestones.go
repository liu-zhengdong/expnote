package store

import (
	"fmt"
	"strings"
	"time"
)

// IsMilestoneIDFormat reports whether s looks like M1, M2, ...
func IsMilestoneIDFormat(s string) bool {
	return parseIDSeq(s, 'M') > 0
}

// NormalizeMilestoneStage normalizes North Star milestone stage names.
func NormalizeMilestoneStage(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "open", "todo", "unsolved":
		return MilestoneOpen, nil
	case "primitive", "prim", "local", "s":
		return MilestonePrimitive, nil
	case "e2e", "end_to_end", "end-to-end", "integrated":
		return MilestoneEndToEnd, nil
	case "beaten", "sota", "proven", "done":
		return MilestoneBeaten, nil
	default:
		return "", fmt.Errorf("无效支柱阶段 %q，可选值: open | primitive | e2e | beaten", raw)
	}
}

// FindMilestone looks up a milestone by ID (case-insensitive).
func (st *Store) FindMilestone(id string) *Milestone {
	target := strings.ToUpper(strings.TrimSpace(id))
	if target == "" {
		return nil
	}
	for _, m := range st.Milestones {
		if strings.ToUpper(m.ID) == target {
			return m
		}
	}
	return nil
}

// MilestonesForGoal returns all milestones belonging to goalID in creation order.
func (st *Store) MilestonesForGoal(goalID string) []*Milestone {
	var out []*Milestone
	for _, m := range st.Milestones {
		if m.GoalID == goalID {
			out = append(out, m)
		}
	}
	return out
}

// ParseMilestoneIDs parses comma/whitespace-separated M# references and validates existence.
func (st *Store) ParseMilestoneIDs(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	tokens := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == ';' || r == '，'
	})
	var ids []string
	seen := make(map[string]bool)
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		m := st.FindMilestone(tok)
		if m == nil {
			return nil, fmt.Errorf("未找到北极星支柱 %q（可用 expnote milestone 查看已有 M#）", tok)
		}
		if !seen[m.ID] {
			seen[m.ID] = true
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

type AddMilestoneOptions struct {
	GoalID     string
	Title      string
	Criterion  string
	Stage      string
	ChampionID string
	Metric     string
	Gap        string
	By         string
}

// AddMilestone creates a new North Star capability pillar under a Goal.
func (st *Store) AddMilestone(opts AddMilestoneOptions) (*Milestone, error) {
	g := st.FindGoal(opts.GoalID)
	if g == nil {
		return nil, fmt.Errorf("未找到目标 %q", opts.GoalID)
	}
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("北极星支柱标题不能为空")
	}
	stage, err := NormalizeMilestoneStage(opts.Stage)
	if err != nil {
		return nil, err
	}
	champID := strings.TrimSpace(opts.ChampionID)
	var champItem *Item
	if champID != "" {
		champItem = st.FindItem(champID)
		if champItem == nil {
			return nil, fmt.Errorf("未找到保持者路线/节点 %q", champID)
		}
		champID = champItem.ID
	}
	if stage != MilestoneOpen || champID != "" {
		hintTarget := champID
		if hintTarget == "" {
			hintTarget = g.ID
		}
		if err := RequireVerified(g.ID, fmt.Sprintf("新建支柱直接设为 [%s] / 封王 %s", stage, champID), opts.By, HasIndependentPass(champItem), hintTarget); err != nil {
			return nil, err
		}
	}

	st.NextMSeq++
	now := time.Now().UTC()
	m := &Milestone{
		ID:         fmt.Sprintf("M%d", st.NextMSeq),
		GoalID:     g.ID,
		Title:      title,
		Criterion:  strings.TrimSpace(opts.Criterion),
		Stage:      stage,
		ChampionID: champID,
		Metric:     strings.TrimSpace(opts.Metric),
		Gap:        strings.TrimSpace(opts.Gap),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if stage != MilestoneOpen || champID != "" {
		m.UpdatedRun = g.TotalRuns
	}
	st.Milestones = append(st.Milestones, m)
	st.UpdatedAt = now
	return m, nil
}

type UpdateMilestoneOptions struct {
	ID           string
	Title        string
	Criterion    string
	Stage        string
	ChampionID   string
	Metric       string
	Gap          string
	By           string
	SetTitle     bool
	SetCriterion bool
	SetStage     bool
	SetChampion  bool
	SetMetric    bool
	SetGap       bool
}

// UpdateMilestone updates a North Star pillar's stage, champion, metric, or gap.
func (st *Store) UpdateMilestone(opts UpdateMilestoneOptions) (*Milestone, error) {
	m := st.FindMilestone(opts.ID)
	if m == nil {
		return nil, fmt.Errorf("未找到北极星支柱 %q", opts.ID)
	}
	nextStage := m.Stage
	if opts.SetStage {
		stage, err := NormalizeMilestoneStage(opts.Stage)
		if err != nil {
			return nil, err
		}
		nextStage = stage
	}
	nextChampID := m.ChampionID
	var nextChampItem *Item
	if opts.SetChampion {
		champ := strings.TrimSpace(opts.ChampionID)
		if champ == "" || strings.EqualFold(champ, "none") {
			nextChampID = ""
		} else {
			it := st.FindItem(champ)
			if it == nil {
				return nil, fmt.Errorf("未找到保持者路线/节点 %q", champ)
			}
			nextChampID = it.ID
			nextChampItem = it
		}
	} else if nextChampID != "" {
		nextChampItem = st.FindItem(nextChampID)
	}

	stageUpgraded := opts.SetStage && milestoneStageRank(nextStage) > milestoneStageRank(m.Stage)
	champChanged := opts.SetChampion && nextChampID != "" && nextChampID != m.ChampionID
	if stageUpgraded || champChanged {
		verified := HasVerifiedPass(m.Verifications) || HasIndependentPass(nextChampItem)
		hintTarget := m.ID
		if nextChampID != "" {
			hintTarget = nextChampID
		}
		if err := RequireVerified(m.ID, fmt.Sprintf("推进支柱 %s（stage=%s, champion=%s）", m.ID, nextStage, nextChampID), opts.By, verified, hintTarget); err != nil {
			return nil, err
		}
	}

	advanced := false
	realProgress := stageUpgraded || champChanged
	if opts.SetTitle {
		t := strings.TrimSpace(opts.Title)
		if t == "" {
			return nil, fmt.Errorf("支柱标题不能为空")
		}
		m.Title = t
	}
	if opts.SetCriterion {
		m.Criterion = strings.TrimSpace(opts.Criterion)
	}
	if opts.SetStage {
		if nextStage != m.Stage {
			advanced = true
		}
		m.Stage = nextStage
	}
	if opts.SetChampion {
		if nextChampID != m.ChampionID && nextChampID != "" {
			advanced = true
		}
		m.ChampionID = nextChampID
	}
	if opts.SetMetric {
		m.Metric = strings.TrimSpace(opts.Metric)
		if m.Metric != "" {
			advanced = true
		}
	}
	if opts.SetGap {
		m.Gap = strings.TrimSpace(opts.Gap)
	}
	now := time.Now().UTC()
	if advanced {
		if g := st.FindGoal(m.GoalID); g != nil {
			m.UpdatedRun = g.TotalRuns
			if realProgress {
				st.ViewForGoal(g).ResetStallClock()
			}
		}
	}
	m.UpdatedAt = now
	st.UpdatedAt = now
	return m, nil
}

func milestoneStageRank(stage string) int {
	switch stage {
	case MilestonePrimitive:
		return 1
	case MilestoneEndToEnd:
		return 2
	case MilestoneBeaten:
		return 3
	default:
		return 0
	}
}

// EffectiveWildConvergenceCap returns the maximum consecutive wild specimens allowed
// without advancing any North Star milestone before triggering a convergence warning.
func (v *GoalView) EffectiveWildConvergenceCap() int {
	if v.Goal.Config.WildConvergenceCap > 0 {
		return v.Goal.Config.WildConvergenceCap
	}
	return DefaultWildConvergenceCap
}

// WildConvergenceStatus counts how many frozen wild specimens have accumulated since
// the most recent North Star milestone advancement and checks whether the convergence
// cap is reached.
func (v *GoalView) WildConvergenceStatus() (specimensSince int, capVal int, triggered bool) {
	capVal = v.EffectiveWildConvergenceCap()
	if !v.IsWild() || capVal <= 0 {
		return 0, capVal, false
	}
	var lastAdvanceTime time.Time
	for _, m := range v.Store.MilestonesForGoal(v.Goal.ID) {
		if (m.Stage != MilestoneOpen || m.ChampionID != "") && m.UpdatedAt.After(lastAdvanceTime) {
			lastAdvanceTime = m.UpdatedAt
		}
	}
	for _, r := range v.Routes() {
		if r.Status != StatusBaseline {
			continue
		}
		if r.Novelty == "" && r.Taboo == "" && r.Hybrid == "" {
			continue
		}
		if lastAdvanceTime.IsZero() || r.UpdatedAt.After(lastAdvanceTime) {
			specimensSince++
		}
	}
	return specimensSince, capVal, specimensSince >= capVal
}
