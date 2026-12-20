package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// legacyNotebook matches the old single-project v1/v2 `.expnote.json` schema for lossless import.
type legacyNotebook struct {
	Version       int             `json:"version"`
	Goal          string          `json:"goal"`
	Mode          string          `json:"mode,omitempty"`
	Config        Config          `json:"config"`
	FocusID       string          `json:"focus_id,omitempty"`
	TotalRuns     int             `json:"total_runs"`
	LastGoalMove  int             `json:"last_goal_move"`
	Scenes        []*legacyScene  `json:"scenes,omitempty"`
	Deltas        []*legacyDelta  `json:"deltas,omitempty"`
	Items         []*Item         `json:"items"`
	Decisions     []*Decision     `json:"decisions,omitempty"`
	PremiseAudits []*PremiseAudit `json:"premise_audits,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type legacyScene struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Observed   string    `json:"observed,omitempty"`
	Expected   string    `json:"expected,omitempty"`
	Status     string    `json:"status"`
	VerifiedBy string    `json:"verified_by,omitempty"`
	Evidence   string    `json:"evidence,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type legacyDelta struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	FromID      string    `json:"from_id,omitempty"`
	Gain        string    `json:"gain,omitempty"`
	Scope       string    `json:"scope,omitempty"`
	CodeRef     string    `json:"code_ref,omitempty"`
	Status      string    `json:"status"`
	PromotedKey string    `json:"promoted_key,omitempty"`
	RetireNote  string    `json:"retire_note,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ImportNotebookResult summarizes a completed legacy notebook import.
type ImportNotebookResult struct {
	Goal         *Goal
	RouteCount   int
	FlawCount    int
	SceneCount   int
	DeltaCount   int
	DecisionCnt  int
	AuditCount   int
	IDRemapCount int
}

// ImportLegacyNotebook reads an old single-project `.expnote.json` (v1/v2), creates a new Goal
// in st, and remaps all internal IDs (R#, F#, S#, D#) cleanly without data loss.
func (st *Store) ImportLegacyNotebook(filePath, slugOverride, dirOverride string, noDir bool) (*ImportNotebookResult, error) {
	absFile, err := cleanAbsPath(filePath)
	if err != nil {
		return nil, fmt.Errorf("解析文件路径失败: %w", err)
	}
	raw, err := os.ReadFile(absFile)
	if err != nil {
		return nil, fmt.Errorf("读取旧笔记本失败: %w", err)
	}
	var old legacyNotebook
	if err := json.Unmarshal(raw, &old); err != nil {
		return nil, fmt.Errorf("解析旧笔记本 JSON 失败: %w", err)
	}
	if strings.TrimSpace(old.Goal) == "" {
		return nil, fmt.Errorf("%s 缺少 goal 字段，不是有效的旧版单项目 .expnote.json", filePath)
	}

	var dirs []string
	if !noDir {
		targetDir := strings.TrimSpace(dirOverride)
		if targetDir == "" {
			targetDir = filepath.Dir(absFile)
		}
		if absDir, err := cleanAbsPath(targetDir); err == nil {
			dirs = append(dirs, absDir)
		}
	}

	slug := strings.TrimSpace(slugOverride)
	if slug == "" && len(dirs) > 0 {
		slug = filepath.Base(dirs[0])
	}

	g, err := st.AddGoal(AddGoalOptions{
		Title:             old.Goal,
		Slug:              slug,
		Dirs:              dirs,
		Mode:              old.Mode,
		MaxDepth:          old.Config.MaxDepth,
		MaxStall:          old.Config.MaxStall,
		MaxRouteRuns:      old.Config.MaxRouteRuns,
		WildRouteRuns:     old.Config.WildRouteRuns,
		MaxParadigmRoutes: old.Config.MaxParadigmRoutes,
		StalePotential:    old.Config.StalePotential,
	})
	if err != nil {
		return nil, err
	}
	if !old.CreatedAt.IsZero() {
		g.CreatedAt = old.CreatedAt
	}
	if !old.UpdatedAt.IsZero() {
		g.UpdatedAt = old.UpdatedAt
	}
	g.TotalRuns = old.TotalRuns
	g.LastGoalMove = old.LastGoalMove

	itemMap := make(map[string]string, len(old.Items))
	sceneMap := make(map[string]string, len(old.Scenes))
	deltaMap := make(map[string]string, len(old.Deltas))
	res := &ImportNotebookResult{Goal: g}

	// Pass 1: assign new global IDs.
	for _, it := range old.Items {
		oldKey := strings.ToUpper(strings.TrimSpace(it.ID))
		var newID string
		if it.Kind == KindFlaw {
			st.NextFSeq++
			newID = fmt.Sprintf("F%d", st.NextFSeq)
			res.FlawCount++
		} else {
			st.NextRSeq++
			newID = fmt.Sprintf("R%d", st.NextRSeq)
			res.RouteCount++
		}
		itemMap[oldKey] = newID
		if oldKey != newID {
			res.IDRemapCount++
		}
	}
	for _, sc := range old.Scenes {
		oldKey := strings.ToUpper(strings.TrimSpace(sc.ID))
		st.NextSSeq++
		newID := fmt.Sprintf("S%d", st.NextSSeq)
		sceneMap[oldKey] = newID
		res.SceneCount++
		if oldKey != newID {
			res.IDRemapCount++
		}
	}
	for _, d := range old.Deltas {
		oldKey := strings.ToUpper(strings.TrimSpace(d.ID))
		if d.PromotedKey != "" {
			if existing := st.FindDelta(d.PromotedKey); existing != nil {
				deltaMap[oldKey] = existing.ID
				continue
			}
		}
		st.NextDSeq++
		newID := fmt.Sprintf("D%d", st.NextDSeq)
		deltaMap[oldKey] = newID
		res.DeltaCount++
		if oldKey != newID {
			res.IDRemapCount++
		}
	}

	remapItem := func(id string) string {
		u := strings.ToUpper(strings.TrimSpace(id))
		if u == "" {
			return ""
		}
		if mapped, ok := itemMap[u]; ok {
			return mapped
		}
		return id
	}
	remapSceneSlice := func(ids []string) []string {
		if len(ids) == 0 {
			return nil
		}
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			u := strings.ToUpper(strings.TrimSpace(id))
			if mapped, ok := sceneMap[u]; ok {
				out = append(out, mapped)
			} else if u != "" {
				out = append(out, u)
			}
		}
		return out
	}
	remapDeltaSlice := func(ids []string) []string {
		if len(ids) == 0 {
			return nil
		}
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			u := strings.ToUpper(strings.TrimSpace(id))
			if mapped, ok := deltaMap[u]; ok {
				out = append(out, mapped)
			} else if u != "" {
				out = append(out, u)
			}
		}
		return out
	}

	// Pass 2: materialize remapped Scenes, Deltas, Items, Decisions, and PremiseAudits.
	for _, sc := range old.Scenes {
		newID := sceneMap[strings.ToUpper(strings.TrimSpace(sc.ID))]
		st.Scenes = append(st.Scenes, &Scene{
			ID:         newID,
			GoalIDs:    []string{g.ID},
			Title:      sc.Title,
			Observed:   sc.Observed,
			Expected:   sc.Expected,
			Status:     sc.Status,
			VerifiedBy: remapItem(sc.VerifiedBy),
			Evidence:   sc.Evidence,
			CreatedAt:  sc.CreatedAt,
			UpdatedAt:  sc.UpdatedAt,
		})
	}

	for _, d := range old.Deltas {
		oldKey := strings.ToUpper(strings.TrimSpace(d.ID))
		if d.PromotedKey != "" {
			if existing := st.FindDelta(d.PromotedKey); existing != nil {
				if existing.SourceGoalID == "" {
					existing.SourceGoalID = g.ID
				}
				if existing.FromID == "" {
					existing.FromID = remapItem(d.FromID)
				}
				continue
			}
		}
		newID := deltaMap[oldKey]
		status := d.Status
		if status == "promoted" {
			status = DeltaProven
		}
		if status == "" {
			status = DeltaActive
		}
		st.Deltas = append(st.Deltas, &Delta{
			ID:           newID,
			Key:          strings.ToUpper(strings.TrimSpace(d.PromotedKey)),
			Title:        d.Title,
			SourceGoalID: g.ID,
			FromID:       remapItem(d.FromID),
			Gain:         d.Gain,
			Scope:        d.Scope,
			CodeRef:      d.CodeRef,
			Status:       status,
			RetireNote:   d.RetireNote,
			CreatedAt:    d.CreatedAt,
			UpdatedAt:    d.UpdatedAt,
		})
	}

	for _, it := range old.Items {
		cp := *it
		cp.ID = remapItem(it.ID)
		cp.GoalID = g.ID
		cp.ParentID = remapItem(it.ParentID)
		cp.OriginID = remapItem(it.OriginID)
		cp.RevivedFrom = remapItem(it.RevivedFrom)
		cp.Scenes = remapSceneSlice(it.Scenes)
		cp.UsesDeltas = remapDeltaSlice(it.UsesDeltas)

		if len(it.Runs) > 0 {
			cp.Runs = make([]Run, len(it.Runs))
			for i, r := range it.Runs {
				r.Scenes = remapSceneSlice(r.Scenes)
				r.Emerges = remapSceneSlice(r.Emerges)
				cp.Runs[i] = r
			}
		}
		if len(it.Sparks) > 0 {
			cp.Sparks = make([]Spark, len(it.Sparks))
			for i, sp := range it.Sparks {
				sp.FromID = remapItem(sp.FromID)
				cp.Sparks[i] = sp
			}
		}
		st.Items = append(st.Items, &cp)
	}

	g.FocusID = remapItem(old.FocusID)

	for _, dec := range old.Decisions {
		cp := *dec
		cp.ItemID = remapItem(dec.ItemID)
		cp.TargetID = remapItem(dec.TargetID)
		g.Decisions = append(g.Decisions, &cp)
		res.DecisionCnt++
	}

	for _, a := range old.PremiseAudits {
		cp := *a
		if len(a.Routes) > 0 {
			cp.Routes = make([]string, len(a.Routes))
			for i, rid := range a.Routes {
				cp.Routes[i] = remapItem(rid)
			}
		}
		g.PremiseAudits = append(g.PremiseAudits, &cp)
		res.AuditCount++
	}

	st.UpdatedAt = time.Now().UTC()
	return res, nil
}

// ExternalDeltaRecord matches a JSON row exported from an external proven_deltas table or JSON list.
type ExternalDeltaRecord struct {
	DeltaKey         string          `json:"delta_key"`
	Key              string          `json:"key"`
	Domain           string          `json:"domain"`
	SourceProject    string          `json:"source_project"`
	BeatsBaseline    string          `json:"beats_baseline"`
	OurDelta         string          `json:"our_delta"`
	Title            string          `json:"title"`
	ProvenGain       string          `json:"proven_gain"`
	Gain             string          `json:"gain"`
	ValidScope       string          `json:"valid_scope"`
	Scope            string          `json:"scope"`
	CodeRef          string          `json:"code_ref"`
	Status           string          `json:"status"`
	VerifiedProjects json.RawMessage `json:"verified_projects"`
}

// ImportDeltasJSON imports proven/narrowed deltas from a JSON array file (idempotent by Key).
func (st *Store) ImportDeltasJSON(filePath string) (imported int, skipped int, err error) {
	absFile, err := cleanAbsPath(filePath)
	if err != nil {
		return 0, 0, fmt.Errorf("解析文件路径失败: %w", err)
	}
	raw, err := os.ReadFile(absFile)
	if err != nil {
		return 0, 0, fmt.Errorf("读取 JSON 失败: %w", err)
	}
	var records []ExternalDeltaRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		return 0, 0, fmt.Errorf("解析武器列表 JSON 失败: %w", err)
	}

	now := time.Now().UTC()
	for _, rec := range records {
		key := strings.ToUpper(strings.TrimSpace(rec.DeltaKey))
		if key == "" {
			key = strings.ToUpper(strings.TrimSpace(rec.Key))
		}
		if key != "" && st.FindDelta(key) != nil {
			skipped++
			continue
		}
		title := strings.TrimSpace(rec.OurDelta)
		if title == "" {
			title = strings.TrimSpace(rec.Title)
		}
		if title == "" {
			title = key
		}
		gain := strings.TrimSpace(rec.ProvenGain)
		if gain == "" {
			gain = strings.TrimSpace(rec.Gain)
		}
		scope := strings.TrimSpace(rec.ValidScope)
		if scope == "" {
			scope = strings.TrimSpace(rec.Scope)
		}

		status := DeltaProven
		switch strings.ToLower(strings.TrimSpace(rec.Status)) {
		case "narrowed":
			status = DeltaNarrowed
		case "retired":
			status = DeltaRetired
		case "active", "proven", "":
			status = DeltaProven
		}

		var verified []string
		if len(rec.VerifiedProjects) > 0 {
			// Support either JSON array ["a","b"] or JSON-encoded string "[\"a\",\"b\"]" (from SQLite).
			var arr []string
			if json.Unmarshal(rec.VerifiedProjects, &arr) == nil {
				verified = arr
			} else {
				var encoded string
				if json.Unmarshal(rec.VerifiedProjects, &encoded) == nil {
					_ = json.Unmarshal([]byte(encoded), &arr)
					verified = arr
				}
			}
		}

		st.NextDSeq++
		d := &Delta{
			ID:            fmt.Sprintf("D%d", st.NextDSeq),
			Key:           key,
			Title:         title,
			Domain:        strings.TrimSpace(rec.Domain),
			SourceProject: strings.TrimSpace(rec.SourceProject),
			BeatsBaseline: strings.TrimSpace(rec.BeatsBaseline),
			Gain:          gain,
			Scope:         scope,
			CodeRef:       strings.TrimSpace(rec.CodeRef),
			Status:        status,
			VerifiedIn:    verified,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if d.SourceProject != "" {
			if g := st.FindGoal(d.SourceProject); g != nil {
				d.SourceGoalID = g.ID
			}
		}
		st.Deltas = append(st.Deltas, d)
		imported++
	}
	if imported > 0 {
		st.UpdatedAt = now
	}
	return imported, skipped, nil
}
