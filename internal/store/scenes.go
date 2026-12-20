package store

import (
	"fmt"
	"strings"
	"time"
)

// IsSceneIDFormat reports whether raw looks like a Scene ID (e.g. "S1", "s12").
func IsSceneIDFormat(raw string) bool {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) < 2 || s[0] != 'S' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// FindScene looks up a scene globally by ID (case-insensitive).
func (st *Store) FindScene(id string) *Scene {
	needle := strings.ToUpper(strings.TrimSpace(id))
	if needle == "" {
		return nil
	}
	for _, sc := range st.Scenes {
		if strings.ToUpper(sc.ID) == needle {
			return sc
		}
	}
	return nil
}

// ScenesForGoal returns scenes attached to goalID.
func (st *Store) ScenesForGoal(goalID string) []*Scene {
	var out []*Scene
	for _, sc := range st.Scenes {
		if containsID(sc.GoalIDs, goalID) {
			out = append(out, sc)
		}
	}
	return out
}

// UnassignedScenes returns non-retired global scenes with no GoalIDs attached yet.
func (st *Store) UnassignedScenes(includeRetired bool) []*Scene {
	var out []*Scene
	for _, sc := range st.Scenes {
		if len(sc.GoalIDs) > 0 {
			continue
		}
		if sc.Status == SceneRetired && !includeRetired {
			continue
		}
		out = append(out, sc)
	}
	return out
}

// ParseSceneIDs parses a comma/space-separated list of global scene IDs, validates that each
// exists and is not retired, and returns deduplicated uppercase IDs in order.
func (st *Store) ParseSceneIDs(raw string) ([]string, error) {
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
		sc := st.FindScene(id)
		if sc == nil {
			return nil, fmt.Errorf("未找到具体场景 %q（请先运行 expnote scene 添加或查看）", tok)
		}
		if sc.Status == SceneRetired {
			return nil, fmt.Errorf("场景 %s「%s」已归档，如需关联请先 expnote scene %s --reopen", sc.ID, sc.Title, sc.ID)
		}
		if !seen[sc.ID] {
			seen[sc.ID] = true
			out = append(out, sc.ID)
		}
	}
	return out, nil
}

type AddSceneOptions struct {
	GoalIDs  []string // Empty => global unassigned inspiration/observation
	Title    string
	Observed string
	Expected string
}

// AddScene appends a concrete phenomenon/scenario/inspiration to the global store.
func (st *Store) AddScene(opts AddSceneOptions) (*Scene, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("具体场景标题或观察内容不能为空")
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
	st.NextSSeq++
	now := time.Now().UTC()
	sc := &Scene{
		ID:        fmt.Sprintf("S%d", st.NextSSeq),
		GoalIDs:   goalIDs,
		Title:     title,
		Observed:  strings.TrimSpace(opts.Observed),
		Expected:  strings.TrimSpace(opts.Expected),
		Status:    SceneOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}
	st.Scenes = append(st.Scenes, sc)
	st.UpdatedAt = now
	return sc, nil
}

type UpdateSceneOptions struct {
	ID          string
	Title       string
	Observed    string
	Expected    string
	SetTitle    bool
	SetObserved bool
	SetExpected bool
}

// UpdateScene edits title/observed/expected fields on an existing scene.
func (st *Store) UpdateScene(opts UpdateSceneOptions) (*Scene, error) {
	sc := st.FindScene(opts.ID)
	if sc == nil {
		return nil, fmt.Errorf("未找到具体场景 %q", opts.ID)
	}
	if !opts.SetTitle && !opts.SetObserved && !opts.SetExpected {
		return nil, fmt.Errorf("请至少指定 --title、--obs 或 --expect 之一进行更新")
	}
	if opts.SetTitle {
		t := strings.TrimSpace(opts.Title)
		if t == "" {
			return nil, fmt.Errorf("场景标题不能为空")
		}
		sc.Title = t
	}
	if opts.SetObserved {
		sc.Observed = strings.TrimSpace(opts.Observed)
	}
	if opts.SetExpected {
		sc.Expected = strings.TrimSpace(opts.Expected)
	}
	now := time.Now().UTC()
	sc.UpdatedAt = now
	st.UpdatedAt = now
	return sc, nil
}

// AttachScene links a scene to a goal (idempotent).
func (st *Store) AttachScene(sceneID, goalRef string) (*Scene, *Goal, error) {
	sc := st.FindScene(sceneID)
	if sc == nil {
		return nil, nil, fmt.Errorf("未找到具体场景 %q", sceneID)
	}
	g := st.FindGoal(goalRef)
	if g == nil {
		return nil, nil, fmt.Errorf("未找到目标 %q", goalRef)
	}
	if !containsID(sc.GoalIDs, g.ID) {
		sc.GoalIDs = append(sc.GoalIDs, g.ID)
		now := time.Now().UTC()
		sc.UpdatedAt = now
		st.UpdatedAt = now
	}
	return sc, g, nil
}

// DetachScene unlinks a scene from a goal.
func (st *Store) DetachScene(sceneID, goalRef string) (*Scene, *Goal, error) {
	sc := st.FindScene(sceneID)
	if sc == nil {
		return nil, nil, fmt.Errorf("未找到具体场景 %q", sceneID)
	}
	g := st.FindGoal(goalRef)
	if g == nil {
		return nil, nil, fmt.Errorf("未找到目标 %q", goalRef)
	}
	var next []string
	removed := false
	for _, gid := range sc.GoalIDs {
		if strings.EqualFold(gid, g.ID) {
			removed = true
			continue
		}
		next = append(next, gid)
	}
	if !removed {
		return nil, nil, fmt.Errorf("场景 %s 未关联目标 %s", sc.ID, g.ID)
	}
	sc.GoalIDs = next
	now := time.Now().UTC()
	sc.UpdatedAt = now
	st.UpdatedAt = now
	return sc, g, nil
}

// MarkSceneEmerged marks a scene as verified/emerged with optional source item and evidence.
func (st *Store) MarkSceneEmerged(sceneID, byID, evidence string) (*Scene, error) {
	sc := st.FindScene(sceneID)
	if sc == nil {
		return nil, fmt.Errorf("未找到具体场景 %q", sceneID)
	}
	if sc.Status == SceneRetired {
		return nil, fmt.Errorf("场景 %s 已归档，请先 --reopen 再标记已涌现", sc.ID)
	}
	verifiedBy := ""
	if trimmedBy := strings.TrimSpace(byID); trimmedBy != "" {
		it := st.FindItem(trimmedBy)
		if it == nil {
			return nil, fmt.Errorf("未找到验证路线或矛盾 %q", trimmedBy)
		}
		verifiedBy = it.ID
		if !containsID(sc.GoalIDs, it.GoalID) {
			sc.GoalIDs = append(sc.GoalIDs, it.GoalID)
		}
	}
	now := time.Now().UTC()
	sc.Status = SceneEmerged
	sc.VerifiedBy = verifiedBy
	sc.Evidence = strings.TrimSpace(evidence)
	sc.UpdatedAt = now
	st.UpdatedAt = now
	return sc, nil
}

// RetireScene archives a scene out of active focus while preserving history.
func (st *Store) RetireScene(sceneID, reason string) (*Scene, error) {
	sc := st.FindScene(sceneID)
	if sc == nil {
		return nil, fmt.Errorf("未找到具体场景 %q", sceneID)
	}
	now := time.Now().UTC()
	sc.Status = SceneRetired
	if r := strings.TrimSpace(reason); r != "" {
		sc.Evidence = r
	}
	sc.UpdatedAt = now
	st.UpdatedAt = now
	return sc, nil
}

// ReopenScene restores an emerged or retired scene back to open status.
func (st *Store) ReopenScene(sceneID string) (*Scene, error) {
	sc := st.FindScene(sceneID)
	if sc == nil {
		return nil, fmt.Errorf("未找到具体场景 %q", sceneID)
	}
	now := time.Now().UTC()
	sc.Status = SceneOpen
	sc.VerifiedBy = ""
	sc.Evidence = ""
	sc.UpdatedAt = now
	st.UpdatedAt = now
	return sc, nil
}

// SceneCoverage summarizes which routes currently target/probe a scene vs closed ones that tried it.
type SceneCoverage struct {
	LiveRoutes   []string
	ClosedRoutes []string
}

// CoverageForScene computes route coverage across the whole store (or scoped to goalID if non-empty).
func (st *Store) CoverageForScene(sceneID, goalID string) SceneCoverage {
	needle := strings.ToUpper(strings.TrimSpace(sceneID))
	var cov SceneCoverage
	for _, it := range st.Items {
		if it.Kind != KindRoute {
			continue
		}
		if goalID != "" && !strings.EqualFold(it.GoalID, goalID) {
			continue
		}
		if !st.routeSubtreeTouchesScene(it, needle) {
			continue
		}
		label := it.ID
		if goalID == "" {
			label = fmt.Sprintf("%s(%s)", it.ID, st.GoalLabel(it.GoalID))
		}
		if it.Status == StatusAbandoned || it.Status == StatusBaseline {
			cov.ClosedRoutes = append(cov.ClosedRoutes, label)
		} else {
			cov.LiveRoutes = append(cov.LiveRoutes, label)
		}
	}
	return cov
}

func (st *Store) routeSubtreeTouchesScene(it *Item, sceneID string) bool {
	if containsID(it.Scenes, sceneID) {
		return true
	}
	for _, run := range it.Runs {
		if containsID(run.Scenes, sceneID) || containsID(run.Emerges, sceneID) {
			return true
		}
	}
	for _, ch := range st.childrenOf(it.ID) {
		if st.routeSubtreeTouchesScene(ch, sceneID) {
			return true
		}
	}
	return false
}

func (st *Store) childrenOf(parentID string) []*Item {
	var out []*Item
	for _, it := range st.Items {
		if it.ParentID == parentID && it.Kind == KindFlaw {
			out = append(out, it)
		}
	}
	return out
}

// UntouchedOpenScenes returns open scenes attached to this goal with zero live routes covering them.
func (v *GoalView) UntouchedOpenScenes() []*Scene {
	var out []*Scene
	for _, sc := range v.Store.ScenesForGoal(v.Goal.ID) {
		if sc.Status != SceneOpen {
			continue
		}
		if len(v.Store.CoverageForScene(sc.ID, v.Goal.ID).LiveRoutes) == 0 {
			out = append(out, sc)
		}
	}
	return out
}

// SceneRunRef links a specific run to a scene for detail views (`expnote show S1`).
type SceneRunRef struct {
	GoalID  string
	ItemID  string
	Run     Run
	Emerged bool
}

// RunsForScene returns all runs across the global store that referenced or verified sceneID.
func (st *Store) RunsForScene(sceneID string) []SceneRunRef {
	needle := strings.ToUpper(strings.TrimSpace(sceneID))
	var refs []SceneRunRef
	for _, it := range st.Items {
		for _, r := range it.Runs {
			em := containsID(r.Emerges, needle)
			if em || containsID(r.Scenes, needle) {
				refs = append(refs, SceneRunRef{
					GoalID:  it.GoalID,
					ItemID:  it.ID,
					Run:     r,
					Emerged: em,
				})
			}
		}
	}
	return refs
}

func containsID(list []string, target string) bool {
	needle := strings.ToUpper(strings.TrimSpace(target))
	if needle == "" {
		return false
	}
	for _, s := range list {
		if strings.ToUpper(strings.TrimSpace(s)) == needle {
			return true
		}
	}
	return false
}

func mergeSceneIDs(a, b []string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, id := range append(append([]string{}, a...), b...) {
		u := strings.ToUpper(strings.TrimSpace(id))
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out
}
