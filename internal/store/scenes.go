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

// FindScene looks up a scene by ID (case-insensitive).
func (nb *Notebook) FindScene(id string) *Scene {
	needle := strings.ToUpper(strings.TrimSpace(id))
	if needle == "" {
		return nil
	}
	for _, sc := range nb.Scenes {
		if strings.ToUpper(sc.ID) == needle {
			return sc
		}
	}
	return nil
}

// ActiveScenes returns all non-retired scenes in creation order.
func (nb *Notebook) ActiveScenes() []*Scene {
	var out []*Scene
	for _, sc := range nb.Scenes {
		if sc.Status != SceneRetired {
			out = append(out, sc)
		}
	}
	return out
}

// ParseSceneIDs parses a comma/space-separated list of scene IDs, validates that each
// exists and is not retired, and returns deduplicated uppercase IDs in order.
func (nb *Notebook) ParseSceneIDs(raw string) ([]string, error) {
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
		sc := nb.FindScene(id)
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
	Title    string
	Observed string
	Expected string
}

// AddScene appends a concrete phenomenon/scenario anchor under the Goal.
func (nb *Notebook) AddScene(opts AddSceneOptions) (*Scene, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("具体场景标题或观察内容不能为空")
	}
	nb.NextSSeq++
	now := time.Now().UTC()
	sc := &Scene{
		ID:        fmt.Sprintf("S%d", nb.NextSSeq),
		Title:     title,
		Observed:  strings.TrimSpace(opts.Observed),
		Expected:  strings.TrimSpace(opts.Expected),
		Status:    SceneOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}
	nb.Scenes = append(nb.Scenes, sc)
	nb.UpdatedAt = now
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
func (nb *Notebook) UpdateScene(opts UpdateSceneOptions) (*Scene, error) {
	sc := nb.FindScene(opts.ID)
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
	nb.UpdatedAt = now
	return sc, nil
}

// MarkSceneEmerged marks a scene as verified/emerged with optional source item and evidence.
func (nb *Notebook) MarkSceneEmerged(sceneID, byID, evidence string) (*Scene, error) {
	sc := nb.FindScene(sceneID)
	if sc == nil {
		return nil, fmt.Errorf("未找到具体场景 %q", sceneID)
	}
	if sc.Status == SceneRetired {
		return nil, fmt.Errorf("场景 %s 已归档，请先 --reopen 再标记已涌现", sc.ID)
	}
	verifiedBy := ""
	if trimmedBy := strings.TrimSpace(byID); trimmedBy != "" {
		it := nb.FindItem(trimmedBy)
		if it == nil {
			return nil, fmt.Errorf("未找到验证路线或矛盾 %q", trimmedBy)
		}
		verifiedBy = it.ID
	}
	now := time.Now().UTC()
	sc.Status = SceneEmerged
	sc.VerifiedBy = verifiedBy
	sc.Evidence = strings.TrimSpace(evidence)
	sc.UpdatedAt = now
	nb.UpdatedAt = now
	return sc, nil
}

// RetireScene archives a scene out of active focus while preserving history.
func (nb *Notebook) RetireScene(sceneID, reason string) (*Scene, error) {
	sc := nb.FindScene(sceneID)
	if sc == nil {
		return nil, fmt.Errorf("未找到具体场景 %q", sceneID)
	}
	now := time.Now().UTC()
	sc.Status = SceneRetired
	if r := strings.TrimSpace(reason); r != "" {
		sc.Evidence = r
	}
	sc.UpdatedAt = now
	nb.UpdatedAt = now
	return sc, nil
}

// ReopenScene restores an emerged or retired scene back to open status.
func (nb *Notebook) ReopenScene(sceneID string) (*Scene, error) {
	sc := nb.FindScene(sceneID)
	if sc == nil {
		return nil, fmt.Errorf("未找到具体场景 %q", sceneID)
	}
	now := time.Now().UTC()
	sc.Status = SceneOpen
	sc.VerifiedBy = ""
	sc.Evidence = ""
	sc.UpdatedAt = now
	nb.UpdatedAt = now
	return sc, nil
}

// SceneCoverage summarizes which routes currently target/probe a scene vs closed ones that tried it.
type SceneCoverage struct {
	LiveRoutes   []string
	ClosedRoutes []string
}

// CoverageForScene computes route coverage dynamically from routes and subtree runs.
func (nb *Notebook) CoverageForScene(sceneID string) SceneCoverage {
	needle := strings.ToUpper(strings.TrimSpace(sceneID))
	var cov SceneCoverage
	for _, r := range nb.Routes() {
		if !nb.routeSubtreeTouchesScene(r, needle) {
			continue
		}
		if r.Status == StatusAbandoned || r.Status == StatusBaseline {
			cov.ClosedRoutes = append(cov.ClosedRoutes, r.ID)
		} else {
			cov.LiveRoutes = append(cov.LiveRoutes, r.ID)
		}
	}
	return cov
}

func (nb *Notebook) routeSubtreeTouchesScene(it *Item, sceneID string) bool {
	if containsID(it.Scenes, sceneID) {
		return true
	}
	for _, run := range it.Runs {
		if containsID(run.Scenes, sceneID) || containsID(run.Emerges, sceneID) {
			return true
		}
	}
	for _, ch := range nb.ChildrenOf(it.ID) {
		if nb.routeSubtreeTouchesScene(ch, sceneID) {
			return true
		}
	}
	return false
}

// UntouchedOpenScenes returns open scenes with zero live routes currently covering them.
func (nb *Notebook) UntouchedOpenScenes() []*Scene {
	var out []*Scene
	for _, sc := range nb.Scenes {
		if sc.Status != SceneOpen {
			continue
		}
		if len(nb.CoverageForScene(sc.ID).LiveRoutes) == 0 {
			out = append(out, sc)
		}
	}
	return out
}

// SceneRunRef links a specific run to a scene for detail views (`expnote show S1`).
type SceneRunRef struct {
	ItemID  string
	Run     Run
	Emerged bool
}

// RunsForScene returns all runs across the notebook that referenced or verified sceneID.
func (nb *Notebook) RunsForScene(sceneID string) []SceneRunRef {
	needle := strings.ToUpper(strings.TrimSpace(sceneID))
	var refs []SceneRunRef
	for _, it := range nb.Items {
		for _, r := range it.Runs {
			em := containsID(r.Emerges, needle)
			if em || containsID(r.Scenes, needle) {
				refs = append(refs, SceneRunRef{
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
	for _, s := range list {
		if strings.ToUpper(strings.TrimSpace(s)) == target {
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
