package web

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/liu-zhengdong/expnote/internal/store"
)

//go:embed dashboard.html
var dashboardHTML []byte

var (
	reNumID      = regexp.MustCompile(`\d+`)
	reRouteToken = regexp.MustCompile(`R\d+`)
	reCLIFlag    = regexp.MustCompile(`\s+--[a-zA-Z0-9_-]+`)
	rePrefix     = regexp.MustCompile(`^([^:：\(（]{2,26})[:：]`)
	reBracket    = regexp.MustCompile(`^\[([^\]]+)\]\s*(.+)$`)
	reNegSplit   = regexp.MustCompile(`(?:[;；。]\s*)(短板[:：]?|瑕疵[:：]?|诚实局限|诚实暴露|权衡[:：]|明确待攻克|下一代明确攻克|但裸|但(?:仍|在|受|存|短板|速度|极)|尚待|未突破|遗留|短板在)`)
)

type DashboardPayload struct {
	LiveMode      bool          `json:"liveMode"`
	GeneratedAt   string        `json:"generatedAt"`
	UpdatedAt     string        `json:"updatedAt"`
	DefaultGoalID string        `json:"defaultGoalId"`
	Goals         []GoalPayload `json:"goals"`
}

type GoalPayload struct {
	ID          string         `json:"id"`
	Slug        string         `json:"slug"`
	Title       string         `json:"title"`
	Mode        string         `json:"mode"`
	Status      string         `json:"status"`
	TotalRuns   int            `json:"totalRuns"`
	CostCounts  map[string]int `json:"costCounts"`
	Convergence ConvergenceDTO `json:"convergence"`
	Dynamics    DynamicsDTO    `json:"dynamics"`
	Milestones  []MilestoneDTO `json:"milestones"`
	Routes      []RouteDTO     `json:"routes"`
	Clues       []ClueDTO      `json:"clues"`
	Deltas      []DeltaDTO     `json:"deltas"`
	Scenes      []SceneDTO     `json:"scenes"`
}

type DynamicsDTO struct {
	Baselines         int      `json:"baselines"`
	BaselineCap       int      `json:"baselineCap"`
	StallClock        int      `json:"stallClock"`
	MaxStallClock     int      `json:"maxStallClock"`
	PhaseLocked       bool     `json:"phaseLocked"`
	PhaseLockReason   string   `json:"phaseLockReason"`
	ExhaustedFamilies []string `json:"exhaustedFamilies"`
}

type ConvergenceDTO struct {
	SpecimensSince int  `json:"specimensSince"`
	Cap            int  `json:"cap"`
	Triggered      bool `json:"triggered"`
}

type MilestoneDTO struct {
	ID            string            `json:"id"`
	Title         string            `json:"title"`
	Criterion     string            `json:"criterion"`
	Stage         string            `json:"stage"`
	ChampionID    string            `json:"championId"`
	Metric        string            `json:"metric"`
	Gap           string            `json:"gap"`
	TargetedBy    []string          `json:"targetedBy"`
	Verifications []VerificationDTO `json:"verifications"`
}

type VerificationDTO struct {
	By       string `json:"by"`
	Verdict  string `json:"verdict"`
	Action   string `json:"action"`
	Evidence string `json:"evidence"`
	Note     string `json:"note"`
	Age      string `json:"age"`
}

type RouteDTO struct {
	ID             string            `json:"id"`
	Num            int               `json:"num"`
	Short          string            `json:"short"`
	Title          string            `json:"title"`
	Family         string            `json:"family"`
	Status         string            `json:"status"`
	IsWild         bool              `json:"isWild"`
	Mix            string            `json:"mix"`
	Owner          string            `json:"owner"`
	Hybrids        []string          `json:"hybrids"`
	Clues          []string          `json:"clues"`
	Deltas         []string          `json:"deltas"`
	ProducedDeltas []string          `json:"producedDeltas"`
	Scenes         []string          `json:"scenes"`
	Targets        []string          `json:"targets"`
	SceneStatus    map[string]string `json:"sceneStatus"`
	Novelty        string            `json:"novelty"`
	Taboo          string            `json:"taboo"`
	Lesson         string            `json:"lesson"`
	PosEvidence    string            `json:"posEvidence"`
	NegEvidence    string            `json:"negEvidence"`
	StructuredEv   bool              `json:"structuredEv"`
	Runs           []RunDTO          `json:"runs"`
	Verifications  []VerificationDTO `json:"verifications"`
}

type RunDTO struct {
	Seq     int      `json:"seq"`
	By      string   `json:"by"`
	Effect  string   `json:"effect"`
	Cost    string   `json:"cost"`
	Summary string   `json:"summary"`
	Emerges []string `json:"emerges"`
	Fails   []string `json:"fails"`
}

type ClueDTO struct {
	ID        string   `json:"id"`
	Num       int      `json:"num"`
	Source    string   `json:"source"`
	Title     string   `json:"title"`
	Short     string   `json:"short"`
	Year      int      `json:"year"`
	Field     string   `json:"field"`
	Mechanism string   `json:"mechanism"`
	FromClue  string   `json:"fromClue"`
	Relation  string   `json:"relation"`
	Status    string   `json:"status"`
	Note      string   `json:"note"`
	Inspired  []string `json:"inspired"`
}

type DeltaDTO struct {
	ID            string            `json:"id"`
	Key           string            `json:"key"`
	Short         string            `json:"short"`
	Title         string            `json:"title"`
	FromID        string            `json:"fromId"`
	Status        string            `json:"status"`
	Beats         string            `json:"beats"`
	Gain          string            `json:"gain"`
	Scope         string            `json:"scope"`
	CodeRef       string            `json:"codeRef"`
	UsedBy        []string          `json:"usedBy"`
	Verifications []VerificationDTO `json:"verifications"`
}

type SceneDTO struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Observed string   `json:"observed"`
	Expected string   `json:"expected"`
	Status   string   `json:"status"`
	ProbedBy []string `json:"probedBy"`
	Emerged  []string `json:"emergedBy"`
	FailedBy []string `json:"failedBy"`
}

// BuildPayload transforms a Store into the JSON payload consumed by the embedded dashboard.
func BuildPayload(st *store.Store, focusGoalRef string, liveMode bool) DashboardPayload {
	payload := DashboardPayload{
		LiveMode:    liveMode,
		GeneratedAt: time.Now().Format("2006-01-02 15:04:05"),
		UpdatedAt:   st.UpdatedAt.UTC().Format(time.RFC3339Nano),
		Goals:       make([]GoalPayload, 0, len(st.Goals)),
	}

	var defaultID string
	if focusGoalRef != "" {
		if g := st.FindGoal(focusGoalRef); g != nil {
			defaultID = g.ID
		}
	}
	if defaultID == "" && st.ActiveGoal != "" {
		if g := st.FindGoal(st.ActiveGoal); g != nil {
			defaultID = g.ID
		}
	}

	for _, g := range st.Goals {
		if g.Status == store.GoalArchived && g.ID != defaultID {
			continue
		}
		gp := buildGoalPayload(st, g)
		payload.Goals = append(payload.Goals, gp)
		if defaultID == "" {
			defaultID = g.ID
		}
	}
	payload.DefaultGoalID = defaultID
	return payload
}

func buildGoalPayload(st *store.Store, g *store.Goal) GoalPayload {
	v := st.ViewForGoal(g)
	routesRaw := v.Routes()
	sort.Slice(routesRaw, func(i, j int) bool {
		return parseNumID(routesRaw[i].ID) < parseNumID(routesRaw[j].ID)
	})

	deltasRaw := make([]*store.Delta, 0, len(st.Deltas))
	for _, d := range st.Deltas {
		if d.Status == store.DeltaRetired {
			continue
		}
		deltasRaw = append(deltasRaw, d)
	}
	sort.Slice(deltasRaw, func(i, j int) bool {
		return parseNumID(deltasRaw[i].ID) < parseNumID(deltasRaw[j].ID)
	})

	deltasByFrom := make(map[string][]string)
	deltaOrigin := make(map[string]string)
	for _, d := range deltasRaw {
		fid := strings.ToUpper(strings.TrimSpace(d.FromID))
		deltaOrigin[strings.ToUpper(d.ID)] = fid
		if fid != "" {
			deltasByFrom[fid] = append(deltasByFrom[fid], d.ID)
		}
	}

	extRouteIDs := make(map[string]bool)
	for _, r := range routesRaw {
		if len(r.Clues) > 0 || len(r.UsesDeltas) > 0 {
			extRouteIDs[strings.ToUpper(r.ID)] = true
		}
	}

	costCounts := map[string]int{"S": 0, "M": 0, "L": 0}
	routes := make([]RouteDTO, 0, len(routesRaw))
	for _, r := range routesRaw {
		rid := r.ID
		rnum := parseNumID(rid)
		isWild := r.Novelty != "" || r.Taboo != "" || r.Hybrid != ""
		hybrids := reRouteToken.FindAllString(strings.ToUpper(r.Hybrid), -1)
		if hybrids == nil {
			hybrids = []string{}
		}
		clues := nonNilSlice(r.Clues)
		deltas := nonNilSlice(r.UsesDeltas)
		scenes := nonNilSlice(r.Scenes)
		produced := nonNilSlice(deltasByFrom[strings.ToUpper(rid)])

		hasExt := len(clues) > 0
		hasSelfParent := false
		for _, h := range hybrids {
			if !extRouteIDs[strings.ToUpper(h)] {
				hasSelfParent = true
				break
			}
		}
		hasSelfDelta := false
		for _, did := range deltas {
			orig := deltaOrigin[strings.ToUpper(did)]
			if orig != "" && !extRouteIDs[orig] {
				hasSelfDelta = true
				break
			}
		}
		mix := "self_new"
		switch {
		case hasExt && (hasSelfParent || hasSelfDelta):
			mix = "blended"
		case hasExt && len(deltas) > 0:
			mix = "ext_delta"
		case hasExt:
			mix = "ext_only"
		case len(hybrids) > 0:
			mix = "self_hybrid"
		}

		sceneStatus := make(map[string]string)
		for _, sid := range scenes {
			sceneStatus[sid] = "probed"
		}
		runs := make([]RunDTO, 0, len(r.Runs))
		for _, rn := range r.Runs {
			c := rn.EffectiveCost()
			if _, ok := costCounts[c]; ok {
				costCounts[c]++
			}
			for _, sid := range rn.Scenes {
				if _, exists := sceneStatus[sid]; !exists {
					sceneStatus[sid] = "probed"
				}
			}
			for _, sid := range rn.Emerges {
				sceneStatus[sid] = "emerged"
			}
			for _, sid := range rn.Fails {
				sceneStatus[sid] = "failed"
			}
			runs = append(runs, RunDTO{
				Seq:     rn.Seq,
				By:      rn.By,
				Effect:  rn.Effect,
				Cost:    c,
				Summary: rn.Summary,
				Emerges: nonNilSlice(rn.Emerges),
				Fails:   nonNilSlice(rn.Fails),
			})
		}

		// Merge any run-only scenes into Scenes slice for accurate filtering
		mergedScenes := make([]string, 0, len(sceneStatus))
		for sid := range sceneStatus {
			mergedScenes = append(mergedScenes, sid)
		}
		sort.Slice(mergedScenes, func(i, j int) bool {
			return parseNumID(mergedScenes[i]) < parseNumID(mergedScenes[j])
		})

		posEv, negEv, structured := resolvePosNeg(r)

		routes = append(routes, RouteDTO{
			ID:             rid,
			Num:            rnum,
			Short:          shortRouteName(r.Title, rid),
			Title:          cleanTitle(r.Title),
			Family:         r.Family,
			Status:         r.Status,
			IsWild:         isWild,
			Mix:            mix,
			Owner:          r.Owner,
			Hybrids:        hybrids,
			Clues:          clues,
			Deltas:         deltas,
			ProducedDeltas: produced,
			Scenes:         mergedScenes,
			Targets:        nonNilSlice(r.Targets),
			SceneStatus:    sceneStatus,
			Novelty:        r.Novelty,
			Taboo:          r.Taboo,
			Lesson:         r.Lesson,
			PosEvidence:    posEv,
			NegEvidence:    negEv,
			StructuredEv:   structured,
			Runs:           runs,
			Verifications:  mapVerifications(r.Verifications),
		})
	}

	// Clues linked to this goal or unassigned global clues
	cluesRaw := make([]*store.Clue, 0, len(st.Clues))
	for _, c := range st.Clues {
		if len(c.GoalIDs) == 0 || hasID(c.GoalIDs, g.ID) {
			cluesRaw = append(cluesRaw, c)
		}
	}
	sort.Slice(cluesRaw, func(i, j int) bool {
		return parseNumID(cluesRaw[i].ID) < parseNumID(cluesRaw[j].ID)
	})
	clues := make([]ClueDTO, 0, len(cluesRaw))
	for _, c := range cluesRaw {
		inspired := make([]string, 0)
		for _, r := range routes {
			if hasID(r.Clues, c.ID) {
				inspired = append(inspired, r.ID)
			}
		}
		clues = append(clues, ClueDTO{
			ID:        c.ID,
			Num:       parseNumID(c.ID),
			Source:    c.Source,
			Title:     c.Title,
			Short:     truncateRunes(c.Title, 30),
			Year:      c.Year,
			Field:     c.Field,
			Mechanism: c.Mechanism,
			FromClue:  c.FromClue,
			Relation:  c.Relation,
			Status:    c.Status,
			Note:      c.Note,
			Inspired:  inspired,
		})
	}

	deltas := make([]DeltaDTO, 0, len(deltasRaw))
	for _, d := range deltasRaw {
		usedBy := make([]string, 0)
		for _, r := range routes {
			if hasID(r.Deltas, d.ID) {
				usedBy = append(usedBy, r.ID)
			}
		}
		deltas = append(deltas, DeltaDTO{
			ID:            d.ID,
			Key:           d.Key,
			Short:         shortDeltaName(d.Title, d.ID),
			Title:         d.Title,
			FromID:        d.FromID,
			Status:        d.Status,
			Beats:         d.BeatsBaseline,
			Gain:          d.Gain,
			Scope:         d.Scope,
			CodeRef:       d.CodeRef,
			UsedBy:        usedBy,
			Verifications: mapVerifications(d.Verifications),
		})
	}

	scenesRaw := make([]*store.Scene, 0, len(st.Scenes))
	for _, sc := range st.Scenes {
		if sc.Status == store.SceneRetired {
			continue
		}
		if len(sc.GoalIDs) == 0 || hasID(sc.GoalIDs, g.ID) {
			scenesRaw = append(scenesRaw, sc)
		}
	}
	sort.Slice(scenesRaw, func(i, j int) bool {
		return parseNumID(scenesRaw[i].ID) < parseNumID(scenesRaw[j].ID)
	})
	scenes := make([]SceneDTO, 0, len(scenesRaw))
	for _, sc := range scenesRaw {
		probedBy := make([]string, 0)
		emergedBy := make([]string, 0)
		failedBy := make([]string, 0)
		for _, r := range routes {
			if stVal, ok := r.SceneStatus[sc.ID]; ok {
				probedBy = append(probedBy, r.ID)
				if stVal == "emerged" {
					emergedBy = append(emergedBy, r.ID)
				} else if stVal == "failed" {
					failedBy = append(failedBy, r.ID)
				}
			}
		}
		scenes = append(scenes, SceneDTO{
			ID:       sc.ID,
			Title:    sc.Title,
			Observed: sc.Observed,
			Expected: sc.Expected,
			Status:   sc.Status,
			ProbedBy: probedBy,
			Emerged:  emergedBy,
			FailedBy: failedBy,
		})
	}

	specSince, convCap, convTrig := v.WildConvergenceStatus()
	msRaw := st.MilestonesForGoal(g.ID)
	milestones := make([]MilestoneDTO, 0, len(msRaw))
	for _, m := range msRaw {
		targetedBy := make([]string, 0)
		for _, r := range routes {
			if hasID(r.Targets, m.ID) || strings.EqualFold(m.ChampionID, r.ID) {
				targetedBy = append(targetedBy, r.ID)
			}
		}
		milestones = append(milestones, MilestoneDTO{
			ID:            m.ID,
			Title:         m.Title,
			Criterion:     m.Criterion,
			Stage:         m.Stage,
			ChampionID:    m.ChampionID,
			Metric:        m.Metric,
			Gap:           m.Gap,
			TargetedBy:    targetedBy,
			Verifications: mapVerifications(m.Verifications),
		})
	}

	exhausted := v.ExhaustedBasins()
	exhaustedNames := make([]string, 0, len(exhausted))
	for _, ef := range exhausted {
		exhaustedNames = append(exhaustedNames, ef.Family)
	}

	return GoalPayload{
		ID:         g.ID,
		Slug:       g.Slug,
		Title:      g.Title,
		Mode:       v.EffectiveMode(),
		Status:     g.Status,
		TotalRuns:  g.TotalRuns,
		CostCounts: costCounts,
		Convergence: ConvergenceDTO{
			SpecimensSince: specSince,
			Cap:            convCap,
			Triggered:      convTrig,
		},
		Dynamics: DynamicsDTO{
			Baselines:         len(v.ActiveBaselines()),
			BaselineCap:       v.EffectiveMaxBaselines(),
			StallClock:        g.StallClock,
			MaxStallClock:     v.EffectiveMaxStallClock(),
			PhaseLocked:       g.PhaseLocked,
			PhaseLockReason:   g.PhaseLockReason,
			ExhaustedFamilies: exhaustedNames,
		},
		Milestones: milestones,
		Routes:     routes,
		Clues:      clues,
		Deltas:     deltas,
		Scenes:     scenes,
	}
}

func mapVerifications(list []store.Verification) []VerificationDTO {
	out := make([]VerificationDTO, 0, len(list))
	for _, v := range list {
		out = append(out, VerificationDTO{
			By:       v.By,
			Verdict:  v.Verdict,
			Action:   v.Action,
			Evidence: v.Evidence,
			Note:     v.Note,
			Age:      store.FormatRelativeAge(v.CreatedAt),
		})
	}
	return out
}

func resolvePosNeg(r *store.Item) (pos, neg string, structured bool) {
	if strings.TrimSpace(r.Positive) != "" || strings.TrimSpace(r.Negative) != "" {
		return strings.TrimSpace(r.Positive), strings.TrimSpace(r.Negative), true
	}
	text := strings.TrimSpace(r.Lesson)
	if r.Status == store.StatusAbandoned {
		for _, rn := range r.Runs {
			if rn.Effect == store.EffectSupport {
				pos = rn.Summary
				break
			}
		}
		return pos, text, false
	}
	if text == "" {
		var sups, refs []string
		for _, rn := range r.Runs {
			if rn.Effect == store.EffectSupport {
				sups = append(sups, rn.Summary)
			} else if rn.Effect == store.EffectRefute {
				refs = append(refs, rn.Summary)
			}
		}
		return strings.Join(sups, "；"), strings.Join(refs, "；"), false
	}
	if loc := reNegSplit.FindStringSubmatchIndex(text); loc != nil && len(loc) >= 4 {
		p := strings.TrimRight(strings.TrimSpace(text[:loc[0]]), "；;。")
		n := strings.TrimSpace(text[loc[2]:])
		return p, n, false
	}
	return text, "", false
}

// RenderHTML returns a self-contained single-file HTML document for the given store.
func RenderHTML(st *store.Store, focusGoalRef string, liveMode bool) ([]byte, error) {
	payload := BuildPayload(st, focusGoalRef, liveMode)
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("序列化仪表盘数据失败: %w", err)
	}
	// Safely escape </script> inside embedded JSON.
	safeJSON := bytes.ReplaceAll(raw, []byte("</"), []byte("<\\/"))
	out := bytes.Replace(dashboardHTML, []byte("__EXPNOTE_PAYLOAD__"), safeJSON, 1)
	return out, nil
}

// NewHandler builds a lightweight read-only HTTP handler serving the live dashboard and /api/store.
func NewHandler(storePath, defaultGoalRef string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/store", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		st, err := store.LoadOrNew(storePath)
		if err != nil {
			http.Error(w, fmt.Sprintf("load store failed: %v", err), http.StatusInternalServerError)
			return
		}
		goalRef := r.URL.Query().Get("goal")
		if goalRef == "" {
			goalRef = defaultGoalRef
		}
		payload := BuildPayload(st, goalRef, true)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(payload)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		st, err := store.LoadOrNew(storePath)
		if err != nil {
			http.Error(w, fmt.Sprintf("load store failed: %v", err), http.StatusInternalServerError)
			return
		}
		goalRef := r.URL.Query().Get("goal")
		if goalRef == "" {
			goalRef = defaultGoalRef
		}
		htmlBytes, err := RenderHTML(st, goalRef, true)
		if err != nil {
			http.Error(w, fmt.Sprintf("render dashboard failed: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(htmlBytes)
	})
	return mux
}

func parseNumID(s string) int {
	m := reNumID.FindString(s)
	if m == "" {
		return 0
	}
	n, _ := strconv.Atoi(m)
	return n
}

func cleanTitle(title string) string {
	t := strings.TrimSpace(title)
	if idx := reCLIFlag.FindStringIndex(t); idx != nil {
		t = strings.TrimSpace(t[:idx[0]])
	}
	return t
}

func shortRouteName(title, rid string) string {
	t := cleanTitle(title)
	if strings.HasPrefix(t, rid+" ") {
		t = strings.TrimSpace(strings.TrimPrefix(t, rid+" "))
	}
	if m := rePrefix.FindStringSubmatch(t); len(m) == 2 {
		return strings.TrimSpace(m[1])
	}
	if m := reBracket.FindStringSubmatch(t); len(m) == 3 {
		return truncateRunes(strings.TrimSpace(m[2]), 20)
	}
	return truncateRunes(t, 20)
}

func shortDeltaName(title, did string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		return did
	}
	for _, sep := range []string{"（", "(", "：", ":"} {
		if i := strings.Index(t, sep); i > 0 {
			t = strings.TrimSpace(t[:i])
		}
	}
	return truncateRunes(t, 19)
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func hasID(list []string, target string) bool {
	for _, x := range list {
		if strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func nonNilSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
