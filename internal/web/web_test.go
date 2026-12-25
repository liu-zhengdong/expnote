package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liu-zhengdong/expnote/internal/store"
)

func TestBuildPayloadAndRenderHTML(t *testing.T) {
	st := store.NewStore()
	g, err := st.AddGoal(store.AddGoalOptions{
		Title: "测试闭环目标 </script><img onerror=1>",
		Slug:  "demo-wild",
		Mode:  store.ModeWild,
	})
	if err != nil {
		t.Fatalf("AddGoal: %v", err)
	}
	v := st.ViewForGoal(g)

	sc1, err := st.AddScene(store.AddSceneOptions{GoalIDs: []string{g.ID}, Title: "场景1"})
	if err != nil {
		t.Fatalf("AddScene 1: %v", err)
	}
	sc2, err := st.AddScene(store.AddSceneOptions{GoalIDs: []string{g.ID}, Title: "场景2"})
	if err != nil {
		t.Fatalf("AddScene 2: %v", err)
	}
	c1, err := st.AddClue(store.AddClueOptions{
		GoalIDs:   []string{g.ID},
		Title:     "Dendritic Gating",
		Source:    "arxiv:2601.00001",
		Mechanism: "树突局部去抑制",
	})
	if err != nil {
		t.Fatalf("AddClue: %v", err)
	}

	// Self-evolved route -> extract delta -> blended route
	r1, err := v.AddRoute(store.AddRouteOptions{
		Title:   "SelfSpec: 纯自研原型",
		Family:  "self-proto",
		Novelty: "纯自研动力学",
		Taboo:   "无外挂",
		Scenes:  sc1.ID,
	})
	if err != nil {
		t.Fatalf("AddRoute r1: %v", err)
	}
	if _, err := v.LogRun(store.LogOptions{
		ItemID:   r1.ID,
		Summary:  "打通S1但S2翻车",
		Effect:   store.EffectSupport,
		Cost:     store.CostS,
		Emerges:  sc1.ID,
		Fails:    sc2.ID,
		Positive: "S1零损伤",
		Negative: "S2切块漂移",
	}); err != nil {
		t.Fatalf("LogRun r1: %v", err)
	}
	if _, err := v.Decide(store.DecideOptions{
		ItemID:   r1.ID,
		Action:   store.DecisionFreeze,
		Positive: "S1零损伤稳定",
		Negative: "S2待解",
	}); err != nil {
		t.Fatalf("Freeze r1: %v", err)
	}
	d1, err := st.AddDelta(store.AddDeltaOptions{
		GoalID: g.ID,
		Title:  "自研核心原语",
		FromID: r1.ID,
		Gain:   "显著抗噪",
	})
	if err != nil {
		t.Fatalf("AddDelta: %v", err)
	}

	// Cross-blended route: uses external clue C1 + self-extracted delta D1
	r2, err := v.AddRoute(store.AddRouteOptions{
		Title:   "BlendedSpec: 跨界融合物种",
		Family:  "blended-spec",
		Novelty: "论文×自研融合",
		Taboo:   "打破孤岛",
		Clues:   c1.ID,
		Deltas:  d1.ID,
		Scenes:  sc1.ID + "," + sc2.ID,
	})
	if err != nil {
		t.Fatalf("AddRoute r2: %v", err)
	}

	payload := BuildPayload(st, g.ID, false)
	if len(payload.Goals) != 1 {
		t.Fatalf("expected 1 goal, got %d", len(payload.Goals))
	}
	gp := payload.Goals[0]
	if len(gp.Routes) != 2 {
		t.Fatalf("expected 2 routes, got %d", len(gp.Routes))
	}
	if gp.Routes[0].PosEvidence != "S1零损伤稳定" || gp.Routes[0].NegEvidence != "S2待解" || !gp.Routes[0].StructuredEv {
		t.Fatalf("expected structured pos/neg on R1, got %+v", gp.Routes[0])
	}
	if gp.Routes[0].SceneStatus[sc1.ID] != "emerged" || gp.Routes[0].SceneStatus[sc2.ID] != "failed" {
		t.Fatalf("expected emerged/failed scene statuses, got %+v", gp.Routes[0].SceneStatus)
	}
	if gp.Routes[1].ID != r2.ID || gp.Routes[1].Mix != "blended" {
		t.Fatalf("expected R2 mix=blended, got %s", gp.Routes[1].Mix)
	}

	htmlBytes, err := RenderHTML(st, g.ID, false)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	htmlStr := string(htmlBytes)
	if strings.Contains(htmlStr, "__EXPNOTE_PAYLOAD__") {
		t.Fatal("placeholder __EXPNOTE_PAYLOAD__ was not replaced")
	}
	if strings.Contains(htmlStr, "测试闭环目标 </script>") {
		t.Fatal("unescaped </script> leaked into inline script payload")
	}
	if !strings.Contains(htmlStr, `\u003c/script\u003e`) {
		t.Fatal("expected JSON-escaped \\u003c/script\\u003e in HTML payload")
	}
}

func TestLiveHandlerAndEmptyStore(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "store.json")
	h := NewHandler(storePath, "")

	// 1. Empty store should still render cleanly without crashing.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "expnote") {
		t.Fatalf("GET / on empty store failed: code=%d", rec.Code)
	}

	// 2. /api/store returns valid JSON payload with liveMode=true.
	recAPI := httptest.NewRecorder()
	h.ServeHTTP(recAPI, httptest.NewRequest(http.MethodGet, "/api/store", nil))
	if recAPI.Code != http.StatusOK {
		t.Fatalf("GET /api/store failed: code=%d", recAPI.Code)
	}
	var got DashboardPayload
	if err := json.Unmarshal(recAPI.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON from /api/store: %v", err)
	}
	if !got.LiveMode {
		t.Fatal("expected liveMode=true from /api/store")
	}
}
