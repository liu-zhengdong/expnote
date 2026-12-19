package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSceneLifecycleCoverageAndHints(t *testing.T) {
	nb, err := NewNotebook(InitOptions{Goal: "持续学习世界模型"})
	if err != nil {
		t.Fatalf("NewNotebook failed: %v", err)
	}

	// 1. Add structured scene and casual one-liner scene.
	s1, err := nb.AddScene(AddSceneOptions{
		Title:    "记忆模糊触发动态重查",
		Observed: "记忆静态而现实动态；人靠遗忘变模糊触发重查，大模型高置信且无时间感不会自查",
		Expected: "旧事实随时间自然降置信，不确定时主动核验更新",
	})
	if err != nil {
		t.Fatalf("AddScene s1 failed: %v", err)
	}
	if s1.ID != "S1" || s1.Status != SceneOpen {
		t.Fatalf("unexpected s1: %+v", s1)
	}

	s2, err := nb.AddScene(AddSceneOptions{
		Title: "连续陌生任务交互步数自然下降",
	})
	if err != nil {
		t.Fatalf("AddScene s2 failed: %v", err)
	}
	if s2.ID != "S2" {
		t.Fatalf("expected S2, got %s", s2.ID)
	}

	// With 0 routes, BudgetHints should not nag about untouched scenes.
	for _, h := range nb.BudgetHints() {
		if strings.Contains(h, "场景盲区提醒") {
			t.Fatalf("did not expect scene blind-spot hint before any route exists: %s", h)
		}
	}

	// 2. Add R1 without covering any scenes -> blind-spot hint surfaces S1 & S2, no hard gate.
	r1, err := nb.AddRoute(AddRouteOptions{
		Title:    "静态外部检索增强",
		EndToEnd: "在线问答准确率",
	})
	if err != nil {
		t.Fatalf("AddRoute r1 failed: %v", err)
	}
	if len(nb.UntouchedOpenScenes()) != 2 {
		t.Fatalf("expected 2 untouched scenes, got %d", len(nb.UntouchedOpenScenes()))
	}
	foundHint := false
	for _, h := range nb.BudgetHints() {
		if strings.Contains(h, "场景盲区提醒") && strings.Contains(h, "S1") && strings.Contains(h, "S2") {
			foundHint = true
		}
	}
	if !foundHint {
		t.Fatalf("expected blind-spot hint listing S1 and S2, got: %v", nb.BudgetHints())
	}

	// 3. Probing S1 via child Flaw run links root route R1 as covering S1.
	f1, err := nb.AddFlaw(AddFlawOptions{Title: "高置信过时事实不触发检索", UnderID: r1.ID})
	if err != nil {
		t.Fatalf("AddFlaw failed: %v", err)
	}
	if _, err := nb.LogRun(LogOptions{
		ItemID:  f1.ID,
		Summary: "加时间衰减探测 S1 仍有残留幻觉",
		Effect:  EffectRefute,
		Cost:    CostS,
		Scenes:  "s1, S1", // case-insensitive + dedup
	}); err != nil {
		t.Fatalf("LogRun with --scenes failed: %v", err)
	}
	cov1 := nb.CoverageForScene("S1")
	if len(cov1.LiveRoutes) != 1 || cov1.LiveRoutes[0] != "R1" {
		t.Fatalf("expected R1 in LiveRoutes for S1, got %+v", cov1)
	}
	if len(nb.UntouchedOpenScenes()) != 1 || nb.UntouchedOpenScenes()[0].ID != "S2" {
		t.Fatalf("expected only S2 untouched, got %+v", nb.UntouchedOpenScenes())
	}

	// 4. --emerges with non-support effect must fail cleanly.
	if _, err := nb.LogRun(LogOptions{
		ItemID:  r1.ID,
		Summary: "未复现",
		Effect:  EffectRefute,
		Emerges: "S1",
	}); err == nil {
		t.Fatalf("expected error when --emerges used with refute")
	}

	// 5. Abandon R1 -> S1 falls back to untouched with ClosedRoutes=[R1].
	if _, err := nb.Decide(DecideOptions{
		ItemID: r1.ID,
		Action: DecisionAbandon,
		Lesson: "外挂检索无法提供内生不确定性信号",
	}); err != nil {
		t.Fatalf("abandon R1 failed: %v", err)
	}
	cov1 = nb.CoverageForScene("S1")
	if len(cov1.LiveRoutes) != 0 || len(cov1.ClosedRoutes) != 1 || cov1.ClosedRoutes[0] != "R1" {
		t.Fatalf("expected R1 in ClosedRoutes after abandon, got %+v", cov1)
	}

	// 6. Add R2 explicitly targeting S1, log M-tier support with --emerges S1 -> S1 becomes emerged and phase becomes exploit.
	r2, err := nb.AddRoute(AddRouteOptions{
		Title:    "带时间熵增的衰减记忆场",
		Solves:   "绕开 R1 静态置信死结",
		EndToEnd: "动态事实流自动重查与更新率",
		Scenes:   "S1",
	})
	if err != nil {
		t.Fatalf("AddRoute r2 failed: %v", err)
	}
	res, err := nb.LogRun(LogOptions{
		ItemID:  r2.ID,
		Summary: "间隔拉长后旧事实置信度自然衰减并主动触发重查，过时幻觉降 78%",
		Effect:  EffectSupport,
		Cost:    CostM,
		Emerges: "S1",
	})
	if err != nil {
		t.Fatalf("LogRun with --emerges failed: %v", err)
	}
	if len(res.EmergedScenes) != 1 || res.EmergedScenes[0] != "S1" {
		t.Fatalf("expected EmergedScenes=[S1], got %v", res.EmergedScenes)
	}
	if s1.Status != SceneEmerged || s1.VerifiedBy != "R2" || !strings.Contains(s1.Evidence, "78%") {
		t.Fatalf("unexpected emerged scene state: %+v", s1)
	}
	// Exploit phase should still gently warn about untouched S2!
	if nb.ResearchPhase() != PhaseExploit {
		t.Fatalf("expected PhaseExploit, got %s", nb.ResearchPhase())
	}
	exploitBlindSpot := false
	for _, h := range nb.BudgetHints() {
		if strings.Contains(h, "主路线已过线") && strings.Contains(h, "S2") && !strings.Contains(h, "S1") {
			exploitBlindSpot = true
		}
	}
	if !exploitBlindSpot {
		t.Fatalf("expected exploit-phase blind-spot hint for S2 only, got: %v", nb.BudgetHints())
	}

	// 7. Retire S2 -> cannot link retired scene to new routes; reopen restores it.
	if _, err := nb.RetireScene("S2", "拆到下阶段"); err != nil {
		t.Fatalf("RetireScene failed: %v", err)
	}
	if _, err := nb.ParseSceneIDs("S2"); err == nil {
		t.Fatalf("expected error parsing retired scene S2")
	}
	if _, err := nb.ReopenScene("S2"); err != nil {
		t.Fatalf("ReopenScene failed: %v", err)
	}
	if s2.Status != SceneOpen || s2.Evidence != "" {
		t.Fatalf("unexpected reopened s2: %+v", s2)
	}

	// 8. Save & Load round-trip preserves scenes and NextSSeq.
	path := filepath.Join(t.TempDir(), DefaultFileName)
	if err := Save(path, nb); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.NextSSeq != 2 || len(loaded.Scenes) != 2 || loaded.FindScene("S1").Status != SceneEmerged {
		t.Fatalf("round-trip scene state mismatch: %+v", loaded.Scenes)
	}
	if refs := loaded.RunsForScene("S1"); len(refs) != 2 {
		t.Fatalf("expected 2 linked runs for S1, got %d", len(refs))
	}
}
