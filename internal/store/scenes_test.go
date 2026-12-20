package store

import (
	"strings"
	"testing"
)

func TestSceneGlobalUnassignedMultiGoalCoverageAndHints(t *testing.T) {
	st := NewStore()
	g1, _ := st.AddGoal(AddGoalOptions{Title: "目标1", Slug: "g1"})
	g2, _ := st.AddGoal(AddGoalOptions{Title: "目标2", Slug: "g2"})
	v1 := st.ViewForGoal(g1)
	v2 := st.ViewForGoal(g2)

	// 1. Add a stray global inspiration with no goal attached.
	s1, err := st.AddScene(AddSceneOptions{
		Title:    "记忆模糊触发动态重查",
		Observed: "人靠遗忘变模糊触发重查，模型不会自查",
		Expected: "旧事实自然降置信并主动核验",
	})
	if err != nil {
		t.Fatalf("AddScene global failed: %v", err)
	}
	if len(s1.GoalIDs) != 0 {
		t.Fatalf("expected unassigned scene, got %v", s1.GoalIDs)
	}
	if len(st.UnassignedScenes(false)) != 1 {
		t.Fatalf("expected 1 unassigned scene")
	}

	// 2. Referencing S1 from a route in Goal 1 auto-attaches S1 to Goal 1!
	r1, err := v1.AddRoute(AddRouteOptions{Title: "时间衰减门路线", Scenes: "S1", EndToEnd: "流式评测"})
	if err != nil {
		t.Fatalf("AddRoute with global scene failed: %v", err)
	}
	if len(s1.GoalIDs) != 1 || s1.GoalIDs[0] != g1.ID {
		t.Fatalf("expected S1 auto-attached to G1, got %v", s1.GoalIDs)
	}

	// 3. Attach S1 to Goal 2 as well (shared scene across goals!).
	if _, _, err := st.AttachScene(s1.ID, g2.Slug); err != nil {
		t.Fatalf("AttachScene to g2 failed: %v", err)
	}
	if len(s1.GoalIDs) != 2 {
		t.Fatalf("expected S1 attached to 2 goals, got %v", s1.GoalIDs)
	}

	// Goal 2 has a route that does NOT touch S1 -> blind spot hint should mention S1.
	_, _ = v2.AddRoute(AddRouteOptions{Title: "无关路线", EndToEnd: "e2e"})
	hints := strings.Join(v2.BudgetHints(), "\n")
	if !strings.Contains(hints, "S1") {
		t.Fatalf("expected Goal 2 blind-spot hint to mention S1, got: %s", hints)
	}

	// 4. Emerge S1 via Goal 1 run.
	if _, err := v1.LogRun(LogOptions{
		ItemID:  r1.ID,
		Summary: "时间漂移后重查召回 +34%",
		Effect:  EffectSupport,
		Emerges: "S1",
	}); err != nil {
		t.Fatalf("LogRun emerges failed: %v", err)
	}
	if s1.Status != SceneEmerged || s1.VerifiedBy != r1.ID {
		t.Fatalf("expected S1 emerged by R1, got status=%s by=%s", s1.Status, s1.VerifiedBy)
	}
	if len(st.RunsForScene("S1")) != 1 {
		t.Fatalf("expected 1 linked run for S1")
	}
}
