package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func mustNotebook(t *testing.T) *Notebook {
	t.Helper()
	nb, err := NewNotebook(InitOptions{Goal: "验证新结构是否优于基线"})
	if err != nil {
		t.Fatalf("NewNotebook failed: %v", err)
	}
	return nb
}

func TestUnresolvedDepthGateAndVerifyRelease(t *testing.T) {
	nb := mustNotebook(t)

	h1, err := nb.AddNode(AddOptions{Title: "新结构有效"})
	if err != nil {
		t.Fatalf("add H1: %v", err)
	}
	if d := nb.UnresolvedDepth(h1.ID); d != 0 {
		t.Fatalf("expected H1 depth 0, got %d", d)
	}

	p1, err := nb.AddNode(AddOptions{Title: "解决训练不稳", UnderID: h1.ID})
	if err != nil {
		t.Fatalf("add P1: %v", err)
	}
	p2, err := nb.AddNode(AddOptions{Title: "修改初始化", UnderID: p1.ID})
	if err != nil {
		t.Fatalf("add P2: %v", err)
	}
	p3, err := nb.AddNode(AddOptions{Title: "排查算子精度", UnderID: p2.ID})
	if err != nil {
		t.Fatalf("add P3 (depth 3): %v", err)
	}
	if d := nb.UnresolvedDepth(p3.ID); d != 3 {
		t.Fatalf("expected P3 depth 3, got %d", d)
	}

	// Depth 4 must be blocked by gate.
	_, err = nb.AddNode(AddOptions{Title: "重写 CUDA kernel", UnderID: p3.ID})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "DEPTH_EXCEEDED" {
		t.Fatalf("expected DEPTH_EXCEEDED gate error, got: %v", err)
	}

	// A plain support run without --verify must NOT clear unresolved depth.
	if _, err := nb.LogRun(LogOptions{NodeID: p1.ID, Summary: "初步稳定了一点", Effect: EffectSupport}); err != nil {
		t.Fatalf("log support without verify: %v", err)
	}
	if d := nb.UnresolvedDepth(p3.ID); d != 3 {
		t.Fatalf("support without verify must keep depth 3, got %d", d)
	}

	// Invalid: --verify with refute must fail.
	if _, err := nb.LogRun(LogOptions{NodeID: p1.ID, Summary: "反驳", Effect: EffectRefute, Verify: true}); err == nil {
		t.Fatalf("expected error when combining --verify with refute")
	}

	// Verifying P1 reduces unresolved depth of P3 from 3 to 2, allowing a new child under P3.
	if _, err := nb.LogRun(LogOptions{NodeID: p1.ID, Summary: "3 seeds 全部收敛", Effect: EffectSupport, Verify: true}); err != nil {
		t.Fatalf("log verified support: %v", err)
	}
	if d := nb.UnresolvedDepth(p3.ID); d != 2 {
		t.Fatalf("expected P3 unresolved depth 2 after verifying P1, got %d", d)
	}
	p4, err := nb.AddNode(AddOptions{Title: "验证梯度缩放", UnderID: p3.ID})
	if err != nil {
		t.Fatalf("expected P4 to succeed after P1 verified, got: %v", err)
	}
	if d := nb.UnresolvedDepth(p4.ID); d != 3 {
		t.Fatalf("expected P4 depth 3, got %d", d)
	}
}

func TestParallelRunsDoNotIncreaseDepth(t *testing.T) {
	nb := mustNotebook(t)
	h1, _ := nb.AddNode(AddOptions{Title: "直接验证新结构"})

	for i := 0; i < 10; i++ {
		if _, err := nb.LogRun(LogOptions{
			NodeID:  h1.ID,
			Summary: "直接对比基线",
			Effect:  EffectSupport,
		}); err != nil {
			t.Fatalf("run %d failed: %v", i, err)
		}
	}
	if d := nb.UnresolvedDepth(h1.ID); d != 0 {
		t.Fatalf("parallel runs must not increase depth, got %d", d)
	}
	if len(h1.Runs) != 10 {
		t.Fatalf("expected 10 runs, got %d", len(h1.Runs))
	}
}

func TestStallGateAndDecideContinueBudgetLifecycle(t *testing.T) {
	nb := mustNotebook(t)
	h1, _ := nb.AddNode(AddOptions{Title: "新结构有效"})
	p1, _ := nb.AddNode(AddOptions{Title: "改初始化", UnderID: h1.ID})

	// 1st and 2nd inconclusive runs do not trigger review yet.
	for i := 1; i <= 2; i++ {
		res, err := nb.LogRun(LogOptions{NodeID: p1.ID, Summary: "没效果", Effect: EffectInconclusive})
		if err != nil {
			t.Fatalf("run %d unexpected err: %v", i, err)
		}
		if res.TriggeredReview {
			t.Fatalf("run %d should not trigger review yet", i)
		}
	}

	// 3rd stall run triggers review gate.
	res, err := nb.LogRun(LogOptions{NodeID: p1.ID, Summary: "还是没效果", Effect: EffectRefute})
	if err != nil {
		t.Fatalf("run 3 unexpected err: %v", err)
	}
	if !res.TriggeredReview || !p1.ReviewRequired {
		t.Fatalf("expected run 3 to trigger review gate")
	}

	// Further log on P1 is blocked.
	_, err = nb.LogRun(LogOptions{NodeID: p1.ID, Summary: "强行继续", Effect: EffectInconclusive})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "REVIEW_REQUIRED" {
		t.Fatalf("expected REVIEW_REQUIRED on log, got: %v", err)
	}

	// Further child under P1 is also blocked.
	_, err = nb.AddNode(AddOptions{Title: "下钻新前提", UnderID: p1.ID})
	if !errors.As(err, &gateErr) || gateErr.Code != "REVIEW_REQUIRED" {
		t.Fatalf("expected REVIEW_REQUIRED on add --under, got: %v", err)
	}

	// Continue validation: out-of-range budget or missing stop-if must fail.
	if _, err := nb.Decide(DecideOptions{NodeID: p1.ID, Action: DecisionContinue, Budget: 10, StopIf: "stop", Reason: "r"}); err == nil {
		t.Fatalf("expected error for budget > MaxContinueBudget")
	}
	if _, err := nb.Decide(DecideOptions{NodeID: p1.ID, Action: DecisionContinue, Budget: 2, Reason: "r"}); err == nil {
		t.Fatalf("expected error for missing stop-if")
	}

	// Valid continue unlocks with 2-run budget and keeps historical runs intact.
	if _, err := nb.Decide(DecideOptions{
		NodeID: p1.ID,
		Action: DecisionContinue,
		Budget: 2,
		StopIf: "两轮内不收敛就弃",
		Reason: "最后试一下正交初始化",
	}); err != nil {
		t.Fatalf("decide continue failed: %v", err)
	}
	if len(p1.Runs) != 3 {
		t.Fatalf("continue must preserve historical runs, got %d", len(p1.Runs))
	}

	// Budget run 1 (even unverified support) consumes 1 budget.
	r4, err := nb.LogRun(LogOptions{NodeID: p1.ID, Summary: "略有起色但未达标", Effect: EffectSupport})
	if err != nil || r4.TriggeredReview || p1.ApprovedBudget != 1 {
		t.Fatalf("expected budget=1 remaining without review, err=%v triggered=%v budget=%d", err, r4.TriggeredReview, p1.ApprovedBudget)
	}

	// Budget run 2 exhausts budget and re-triggers review gate.
	r5, err := nb.LogRun(LogOptions{NodeID: p1.ID, Summary: "仍未稳定", Effect: EffectInconclusive})
	if err != nil || !r5.TriggeredReview || !p1.ReviewRequired {
		t.Fatalf("expected budget exhaustion to re-trigger review, err=%v triggered=%v", err, r5.TriggeredReview)
	}
}

func TestPreventRenameReRootingWithoutImpact(t *testing.T) {
	nb := mustNotebook(t)
	h1, _ := nb.AddNode(AddOptions{Title: "新结构有效"})
	p1, _ := nb.AddNode(AddOptions{Title: "前提1", UnderID: h1.ID})
	p2, _ := nb.AddNode(AddOptions{Title: "前提2", UnderID: p1.ID})
	p3, _ := nb.AddNode(AddOptions{Title: "前提3", UnderID: p2.ID})
	_ = p3

	// Focus is at max depth 3; trying to re-root without --impact must be blocked.
	_, err := nb.AddNode(AddOptions{Title: "开展数值稳定性研究"})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "IMPACT_REQUIRED" {
		t.Fatalf("expected IMPACT_REQUIRED gate error, got: %v", err)
	}

	// With explicit --impact, allowed and OriginID records P3.
	h2, err := nb.AddNode(AddOptions{
		Title:  "数据配比更关键",
		Impact: "若纯改数据配比即超过新结构，则直接否决改结构路线",
	})
	if err != nil {
		t.Fatalf("expected add with --impact to succeed: %v", err)
	}
	if h2.OriginID != p3.ID {
		t.Fatalf("expected OriginID=%s, got %q", p3.ID, h2.OriginID)
	}
}

func TestPivotBacktrackCloseAndStalePotentialAlert(t *testing.T) {
	nb := mustNotebook(t)
	h1, _ := nb.AddNode(AddOptions{Title: "新结构有效"})
	h2, _ := nb.AddNode(AddOptions{
		Title:   "数据配比更关键",
		Tag:     "high_potential",
		TagWhy:  "10分钟廉价实验就能测",
		NoFocus: true,
	})
	p1, _ := nb.AddNode(AddOptions{Title: "修初始化", UnderID: h1.ID})

	// Trigger stall on P1.
	for i := 0; i < 3; i++ {
		_, _ = nb.LogRun(LogOptions{NodeID: p1.ID, Summary: "无果", Effect: EffectInconclusive})
	}

	// Alerts should flag both REVIEW_REQUIRED and STALE_POTENTIAL on H2.
	alerts := nb.Alerts()
	var sawReview, sawPotential bool
	for _, a := range alerts {
		if a.Code == "REVIEW_REQUIRED" && a.NodeID == p1.ID {
			sawReview = true
		}
		if a.Code == "STALE_POTENTIAL" && a.NodeID == h2.ID {
			sawPotential = true
		}
	}
	if !sawReview || !sawPotential {
		t.Fatalf("expected REVIEW_REQUIRED and STALE_POTENTIAL alerts, got: %+v", alerts)
	}

	// Backtrack to non-ancestor H2 must fail.
	if _, err := nb.Decide(DecideOptions{NodeID: p1.ID, Action: DecisionBacktrack, TargetID: h2.ID, Reason: "错用"}); err == nil {
		t.Fatalf("expected backtrack to non-ancestor to fail")
	}

	// Pivot to H2 succeeds and moves focus.
	if _, err := nb.Decide(DecideOptions{NodeID: p1.ID, Action: DecisionPivot, TargetID: h2.ID, Reason: "先跑廉价对照"}); err != nil {
		t.Fatalf("pivot failed: %v", err)
	}
	if nb.FocusID != h2.ID || p1.Status != StatusPaused || p1.ReviewRequired {
		t.Fatalf("unexpected state after pivot: focus=%s p1.status=%s review=%v", nb.FocusID, p1.Status, p1.ReviewRequired)
	}

	// Backtrack from P1 to H1 works, then close P1 moves focus to H1.
	if _, err := nb.Decide(DecideOptions{NodeID: p1.ID, Action: DecisionBacktrack, TargetID: h1.ID, Reason: "回上层"}); err != nil {
		t.Fatalf("backtrack failed: %v", err)
	}
	nb.FocusID = p1.ID
	if _, err := nb.Decide(DecideOptions{NodeID: p1.ID, Action: DecisionClose, Reason: "放弃初始化方向"}); err != nil {
		t.Fatalf("close failed: %v", err)
	}
	if p1.Status != StatusClosed || nb.FocusID != h1.ID {
		t.Fatalf("expected P1 closed and focus back to H1, got status=%s focus=%s", p1.Status, nb.FocusID)
	}
}

func TestResolvePathWalksUpward(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "scripts", "exp01")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	nb := mustNotebook(t)
	file := filepath.Join(root, DefaultFileName)
	if err := Save(file, nb); err != nil {
		t.Fatal(err)
	}

	found, err := ResolvePath("", nested)
	if err != nil {
		t.Fatalf("ResolvePath from nested dir failed: %v", err)
	}
	// Resolve symlinks (macOS /var -> /private/var) before comparing.
	wantReal, _ := filepath.EvalSymlinks(file)
	gotReal, _ := filepath.EvalSymlinks(found)
	if wantReal != gotReal {
		t.Fatalf("expected %s, got %s", wantReal, gotReal)
	}
}
