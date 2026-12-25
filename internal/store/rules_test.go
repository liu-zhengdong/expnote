package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func mustNewGoalView(t *testing.T, opts AddGoalOptions) (*Store, *GoalView) {
	t.Helper()
	st := NewStore()
	if opts.Title == "" {
		opts.Title = "持续学习与自主生长的世界模型"
	}
	g, err := st.AddGoal(opts)
	if err != nil {
		t.Fatalf("AddGoal failed: %v", err)
	}
	return st, st.ViewForGoal(g)
}

func TestFlawDepthGateAndResolveRelease(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 3, MaxStall: 3})

	r1, err := v.AddRoute(AddRouteOptions{Title: "外挂检索增强", EndToEnd: "多世界交互评估"})
	if err != nil {
		t.Fatalf("AddRoute failed: %v", err)
	}
	if r1.ID != "R1" {
		t.Fatalf("expected R1, got %s", r1.ID)
	}

	f1, err := v.AddFlaw(AddFlawOptions{Title: "检索碰撞", UnderID: "R1"})
	if err != nil {
		t.Fatalf("AddFlaw F1 failed: %v", err)
	}
	f2, err := v.AddFlaw(AddFlawOptions{Title: "索引压缩失真", UnderID: f1.ID})
	if err != nil {
		t.Fatalf("AddFlaw F2 failed: %v", err)
	}
	f3, err := v.AddFlaw(AddFlawOptions{Title: "哈希桶偏移", UnderID: f2.ID})
	if err != nil {
		t.Fatalf("AddFlaw F3 failed: %v", err)
	}
	if got := v.UnresolvedFlawDepth(f3.ID); got != 3 {
		t.Fatalf("expected depth 3, got %d", got)
	}

	// Depth 4 must be blocked by DEPTH_EXCEEDED gate.
	_, err = v.AddFlaw(AddFlawOptions{Title: "再打一层补丁", UnderID: f3.ID})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "DEPTH_EXCEEDED" {
		t.Fatalf("expected DEPTH_EXCEEDED gate error, got: %v", err)
	}

	// Resolving F3 releases one level of unresolved depth.
	if _, err := v.LogRun(LogOptions{ItemID: f3.ID, Summary: "正交映射消除桶偏移", Effect: EffectSupport, Resolve: true}); err != nil {
		t.Fatalf("LogRun resolve F3 failed: %v", err)
	}
	if got := v.UnresolvedFlawDepth(f3.ID); got != 2 {
		t.Fatalf("expected unresolved depth 2 after resolving F3, got %d", got)
	}
	if _, err := v.AddFlaw(AddFlawOptions{Title: "新的子矛盾", UnderID: f2.ID}); err != nil {
		t.Fatalf("expected depth 3 flaw under F2 to succeed after F3 resolved, got: %v", err)
	}
}

func TestDirectRouteRunsDoNotIncreaseDepth(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 3, MaxStall: 3, MaxRouteRuns: 10})
	r1, err := v.AddRoute(AddRouteOptions{Title: "端到端在线可塑权重", EndToEnd: "1->100交互递减"})
	if err != nil {
		t.Fatalf("AddRoute failed: %v", err)
	}
	for i := 0; i < 4; i++ {
		if _, err := v.LogRun(LogOptions{ItemID: r1.ID, Summary: "端到端支持", Effect: EffectSupport}); err != nil {
			t.Fatalf("LogRun #%d failed: %v", i+1, err)
		}
	}
	if got := v.UnresolvedFlawDepth(r1.ID); got != 0 {
		t.Fatalf("expected route depth 0, got %d", got)
	}
	if v.Goal.LastGoalMove != 4 {
		t.Fatalf("expected LastGoalMove=4, got %d", v.Goal.LastGoalMove)
	}
}

func TestStallGateAndContinueBudgetLifecycle(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 3, MaxStall: 3, MaxRouteRuns: 10})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "路线A", EndToEnd: "端到端"})
	f1, _ := v.AddFlaw(AddFlawOptions{Title: "梯度震荡", UnderID: r1.ID})

	for i := 0; i < 2; i++ {
		res, err := v.LogRun(LogOptions{ItemID: f1.ID, Summary: "尝试调参无改善", Effect: EffectRefute})
		if err != nil {
			t.Fatalf("run %d failed: %v", i+1, err)
		}
		if res.TriggeredReview {
			t.Fatalf("should not trigger review before max_stall")
		}
	}
	res, err := v.LogRun(LogOptions{ItemID: f1.ID, Summary: "第3次仍无改善", Effect: EffectInconclusive})
	if err != nil {
		t.Fatalf("3rd run failed: %v", err)
	}
	if !res.TriggeredReview || !f1.ReviewRequired {
		t.Fatalf("expected 3rd stalled run to trigger review")
	}

	// Logging while ReviewRequired must be blocked.
	_, err = v.LogRun(LogOptions{ItemID: f1.ID, Summary: "偷偷再跑一次", Effect: EffectRefute})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "REVIEW_REQUIRED" {
		t.Fatalf("expected REVIEW_REQUIRED gate, got: %v", err)
	}

	// Explicit continue with small budget=1 unlocks 1 run then re-triggers review if still unresolved.
	if _, err := v.Decide(DecideOptions{
		ItemID: f1.ID, Action: DecisionContinue, Budget: 1,
		StopIf: "若谱范数仍>10则立刻放弃", Reason: "再试一次归一化",
	}); err != nil {
		t.Fatalf("Decide continue failed: %v", err)
	}
	res2, err := v.LogRun(LogOptions{ItemID: f1.ID, Summary: "仍未收敛", Effect: EffectRefute})
	if err != nil {
		t.Fatalf("budgeted run failed: %v", err)
	}
	if !res2.TriggeredReview || !f1.ReviewRequired {
		t.Fatalf("expected exhausted continue budget to re-trigger review")
	}
}

func TestBlockedRouteDoesNotBlockConcurrentNewRoutes(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 3, MaxStall: 2, MaxRouteRuns: 10})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "路线A", By: "cat-a"})
	f1, _ := v.AddFlaw(AddFlawOptions{Title: "死结", UnderID: r1.ID, By: "cat-a"})
	_, _ = v.LogRun(LogOptions{ItemID: f1.ID, Summary: "败1", Effect: EffectRefute, By: "cat-a"})
	_, _ = v.LogRun(LogOptions{ItemID: f1.ID, Summary: "败2", Effect: EffectRefute, By: "cat-a"})

	// R1's own flaw is still blocked by REVIEW_REQUIRED.
	_, err := v.LogRun(LogOptions{ItemID: f1.ID, Summary: "硬跑第3次", Effect: EffectRefute, By: "cat-a"})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "REVIEW_REQUIRED" {
		t.Fatalf("expected REVIEW_REQUIRED on blocked F1, got: %v", err)
	}
	if v.ResearchPhase() != PhaseReviewStall {
		t.Fatalf("expected PhaseReviewStall when the only active route is blocked, got %s", v.ResearchPhase())
	}

	// Concurrent session can still add a new active route or idea without being blocked by R1.
	r2, err := v.AddRoute(AddRouteOptions{Title: "并发路线B", EndToEnd: "端到端评测", By: "cat-b"})
	if err != nil {
		t.Fatalf("concurrent AddRoute should not be blocked by unrelated R1: %v", err)
	}
	if r2.ID != "R2" || r2.Owner != "cat-b" {
		t.Fatalf("expected R2 owned by cat-b, got id=%s owner=%s", r2.ID, r2.Owner)
	}
	// With healthy R2 actively running, Goal phase returns to Explore rather than freezing the whole Goal.
	if v.ResearchPhase() != PhaseExplore {
		t.Fatalf("expected PhaseExplore while concurrent R2 is healthy, got %s", v.ResearchPhase())
	}
	if _, err := v.AddRoute(AddRouteOptions{Title: "点子C", Candidate: true, By: "cat-c"}); err != nil {
		t.Fatalf("concurrent candidate idea should succeed: %v", err)
	}
}

func TestAbandonRequiresLessonAndSwitchBacktrack(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 3, MaxStall: 3})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "R1"})
	f1, _ := v.AddFlaw(AddFlawOptions{Title: "F1", UnderID: r1.ID})
	r2, _ := v.AddRoute(AddRouteOptions{Title: "R2", Candidate: true})

	if _, err := v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionAbandon}); err == nil {
		t.Fatalf("expected abandon without lesson to fail")
	}
	if _, err := v.Decide(DecideOptions{ItemID: f1.ID, Action: DecisionBacktrack, TargetID: r1.ID, Reason: "退回顶层重新审视"}); err != nil {
		t.Fatalf("backtrack failed: %v", err)
	}
	if v.Goal.FocusID != r1.ID {
		t.Fatalf("expected focus %s after backtrack, got %s", r1.ID, v.Goal.FocusID)
	}
	if _, err := v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionSwitch, TargetID: r2.ID, Reason: "切换路线2"}); err != nil {
		t.Fatalf("switch failed: %v", err)
	}
	if v.Goal.FocusID != r2.ID || r2.Status != StatusActive {
		t.Fatalf("expected focus R2 active, got focus=%s status=%s", v.Goal.FocusID, r2.Status)
	}
}

func TestBudgetPhaseCostAggregationAndHints(t *testing.T) {
	st, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 3, MaxStall: 3, MaxRouteRuns: 4})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "原型路线", By: "banban"})
	r2, _ := v.AddRoute(AddRouteOptions{Title: "高潜力路线", EndToEnd: "端到端", Tag: TagPotential, TagWhy: "理论极简", Candidate: true})
	_ = r2

	if v.ResearchPhase() != PhaseExplore {
		t.Fatalf("expected PhaseExplore, got %s", v.ResearchPhase())
	}
	res, err := v.LogRun(LogOptions{ItemID: r1.ID, Summary: "直接跑大模型", Effect: EffectSupport, Cost: CostL, By: "banban"})
	if err != nil {
		t.Fatalf("LogRun L failed: %v", err)
	}
	if res.BudgetWarning == "" {
		t.Fatalf("expected prototype L-tier budget warning")
	}
	// Self-reported M/L support alone must NOT unlock 1->10 breakthrough or bypass the 4-run cap.
	if v.ResearchPhase() != PhaseExplore || v.IsBreakthroughRoute(r1.ID) {
		t.Fatalf("expected PhaseExplore before independent verify --pass, got phase=%s breakthrough=%v", v.ResearchPhase(), v.IsBreakthroughRoute(r1.ID))
	}
	// Once an independent peer verifies the M/L support run with evidence, 1->10 breakthrough unlocks.
	if _, err := st.VerifyTarget(VerifyOptions{TargetID: r1.ID, By: "codex", Verdict: VerdictPass, Evidence: "results/e2e.json"}); err != nil {
		t.Fatalf("independent verify pass failed: %v", err)
	}
	if v.ResearchPhase() != PhaseExploit || !v.IsBreakthroughRoute(r1.ID) {
		t.Fatalf("expected PhaseExploit after independent verify pass, got phase=%s", v.ResearchPhase())
	}
	// A subsequent challenge revokes breakthrough status.
	if _, err := st.VerifyTarget(VerifyOptions{TargetID: r1.ID, By: "codex", Verdict: VerdictChallenge, Note: "发现数据泄漏"}); err != nil {
		t.Fatalf("challenge failed: %v", err)
	}
	if v.IsBreakthroughRoute(r1.ID) {
		t.Fatalf("expected breakthrough revoked after challenge")
	}
}

func TestSparkProbationReviveFalseAndTrueFlows(t *testing.T) {
	st, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 3, MaxStall: 3})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "旧路线1"})
	_, _ = v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionAbandon, Lesson: "显存爆炸"})

	// Cross-goal spark! Create Goal 2 and spark R1 from a flaw in Goal 2.
	g2, _ := st.AddGoal(AddGoalOptions{Title: "目标2", Slug: "g2"})
	v2 := st.ViewForGoal(g2)
	r2, _ := v2.AddRoute(AddRouteOptions{Title: "目标2新路线"})
	f1, _ := v2.AddFlaw(AddFlawOptions{Title: "发现分块低秩压缩", UnderID: r2.ID})

	if _, _, err := v.AddSpark(r1.ID, f1.ID, "分块低秩可能消除显存爆炸"); err != nil {
		t.Fatalf("cross-goal AddSpark failed: %v", err)
	}
	if _, err := v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionRevive, FromID: f1.ID, Reason: "跨目标解药试跑"}); err != nil {
		t.Fatalf("cross-goal revive failed: %v", err)
	}
	if !r1.Probation || r1.ApprovedBudget != 1 {
		t.Fatalf("expected probation with budget 1")
	}

	// Probation blocks adding flaws.
	if _, err := v.AddFlaw(AddFlawOptions{Title: "试用期打补丁", UnderID: r1.ID}); err == nil {
		t.Fatalf("expected PROBATION_NO_FLAW gate")
	}

	// False spark fails probation -> abandon disproves spark -> second revive from same F1 blocked!
	if _, err := v.LogRun(LogOptions{ItemID: r1.ID, Summary: "显存还是炸了", Effect: EffectRefute, Cost: CostS}); err != nil {
		t.Fatalf("probation refute failed: %v", err)
	}
	if _, err := v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionAbandon, Lesson: "假火花，仍爆显存"}); err != nil {
		t.Fatalf("re-abandon failed: %v", err)
	}
	_, err := v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionRevive, FromID: f1.ID, Reason: "再试一次"})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "SPARK_DISPROVED" {
		t.Fatalf("expected SPARK_DISPROVED gate, got: %v", err)
	}

	// True spark from a brand-new source R2 graduates probation on support!
	if _, err := v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionRevive, FromID: r2.ID, Reason: "全新解药"}); err != nil {
		t.Fatalf("revive from new source failed: %v", err)
	}
	if _, err := v.LogRun(LogOptions{ItemID: r1.ID, Summary: "显存稳住且精度反超", Effect: EffectSupport, Cost: CostS}); err != nil {
		t.Fatalf("probation support failed: %v", err)
	}
	if r1.Probation {
		t.Fatalf("expected R1 to graduate from probation after support")
	}
}

func TestRouteCapBlocksContinueAndAllowsFreezeToBaseline(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{MaxRouteRuns: 2, MaxStall: 5})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "旧范式", EndToEnd: "端到端"})
	_, _ = v.LogRun(LogOptions{ItemID: r1.ID, Summary: "s1", Effect: EffectSupport, Cost: CostS})
	res, err := v.LogRun(LogOptions{ItemID: r1.ID, Summary: "s2", Effect: EffectSupport, Cost: CostS})
	if err != nil {
		t.Fatalf("2nd run failed: %v", err)
	}
	if !res.TriggeredReview {
		t.Fatalf("expected hitting route cap to trigger review")
	}

	_, err = v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionContinue, Budget: 1, StopIf: "x", Reason: "再调调"})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "ROUTE_CAP_NO_CONTINUE" {
		t.Fatalf("expected ROUTE_CAP_NO_CONTINUE, got: %v", err)
	}

	if _, err := v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionFreeze, Lesson: "天花板在 0.72"}); err != nil {
		t.Fatalf("freeze failed: %v", err)
	}
	if r1.Status != StatusBaseline {
		t.Fatalf("expected StatusBaseline, got %s", r1.Status)
	}
}

func TestTier3ParadigmShiftAuditAndBreaksGate(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{MaxParadigmRoutes: 2})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "R1"})
	_, _ = v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionFreeze, Lesson: "基线1"})
	r2, _ := v.AddRoute(AddRouteOptions{Title: "R2"})
	_, _ = v.Decide(DecideOptions{ItemID: r2.ID, Action: DecisionAbandon, Lesson: "死路2"})

	_, err := v.AddRoute(AddRouteOptions{Title: "R3"})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "PREMISE_AUDIT_REQUIRED" {
		t.Fatalf("expected PREMISE_AUDIT_REQUIRED, got: %v", err)
	}

	if _, err := v.AddPremiseAudit(PremiseAuditOptions{
		SharedInvariants: "全冻结 base.pt",
		CommonBottleneck: "冷迁移为负",
		Auditor:          "codex",
	}); err != nil {
		t.Fatalf("AddPremiseAudit failed: %v", err)
	}

	_, err = v.AddRoute(AddRouteOptions{Title: "R3无breaks"})
	if !errors.As(err, &gateErr) || gateErr.Code != "PARADIGM_SHIFT_REQUIRED" {
		t.Fatalf("expected PARADIGM_SHIFT_REQUIRED, got: %v", err)
	}

	r3, err := v.AddRoute(AddRouteOptions{Title: "R3破框", Breaks: "解冻骨干从零共训", EndToEnd: "端到端"})
	if err != nil {
		t.Fatalf("AddRoute with breaks failed: %v", err)
	}
	if !strings.Contains(r3.Breaks, "解冻") {
		t.Fatalf("expected Breaks persisted")
	}
}

func TestWildModeGatesAndTwoRunLightningCap(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{Mode: ModeWild})
	if !v.IsWild() || v.EffectiveMaxRouteRuns() != DefaultWildRouteRuns {
		t.Fatalf("expected wild mode with 2-run cap")
	}
	_, err := v.AddRoute(AddRouteOptions{Title: "乐高拼接"})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "WILD_FAMILY_REQUIRED" {
		t.Fatalf("expected WILD_FAMILY_REQUIRED, got: %v", err)
	}
	_, err = v.AddRoute(AddRouteOptions{Title: "无新机制", Family: "oscillator-field"})
	if !errors.As(err, &gateErr) || gateErr.Code != "WILD_NOVELTY_REQUIRED" {
		t.Fatalf("expected WILD_NOVELTY_REQUIRED, got: %v", err)
	}
	_, err = v.AddRoute(AddRouteOptions{Title: "半套", Family: "oscillator-field", Novelty: "相位耦合"})
	if !errors.As(err, &gateErr) || gateErr.Code != "WILD_TABOO_REQUIRED" {
		t.Fatalf("expected WILD_TABOO_REQUIRED, got: %v", err)
	}
	r1, err := v.AddRoute(AddRouteOptions{Title: "复数振子", Family: "oscillator-field", Novelty: "相位共振记忆", Taboo: "禁用外层AdamW"})
	if err != nil {
		t.Fatalf("wild AddRoute failed: %v", err)
	}
	_, _ = v.LogRun(LogOptions{ItemID: r1.ID, Summary: "活了", Effect: EffectSupport, Cost: CostS})
	res, err := v.LogRun(LogOptions{ItemID: r1.ID, Summary: "2轮到顶", Effect: EffectSupport, Cost: CostS})
	if err != nil || !res.TriggeredReview {
		t.Fatalf("expected 2-run wild lightning cap review trigger, err=%v", err)
	}
	// WILD mode stays in PhaseWild even when one species hits its 2-run cap so other topics keep ideating.
	if v.ResearchPhase() != PhaseWild {
		t.Fatalf("expected PhaseWild to remain active during concurrent wild exploration, got %s", v.ResearchPhase())
	}

	// WILD idea pool candidates must also pass family + novelty + taboo gates (no Lego spam in idea pool).
	_, err = v.AddRoute(AddRouteOptions{Title: "水货点子", Candidate: true})
	if !errors.As(err, &gateErr) || gateErr.Code != "WILD_FAMILY_REQUIRED" {
		t.Fatalf("expected WILD_FAMILY_REQUIRED on wild candidate idea, got: %v", err)
	}
	_, err = v.AddRoute(AddRouteOptions{Title: "无新机制点子", Family: "turing-pattern", Candidate: true})
	if !errors.As(err, &gateErr) || gateErr.Code != "WILD_NOVELTY_REQUIRED" {
		t.Fatalf("expected WILD_NOVELTY_REQUIRED on wild candidate idea, got: %v", err)
	}
	_, err = v.AddRoute(AddRouteOptions{Title: "半套点子", Family: "turing-pattern", Novelty: "局域自催化", Candidate: true})
	if !errors.As(err, &gateErr) || gateErr.Code != "WILD_TABOO_REQUIRED" {
		t.Fatalf("expected WILD_TABOO_REQUIRED on wild candidate idea, got: %v", err)
	}
	idea, err := v.AddRoute(AddRouteOptions{Title: "图灵斑图记忆", Family: "turing-pattern", Novelty: "反应扩散局部竞争记忆", Taboo: "禁用全局路由器", Candidate: true, By: "xianxian"})
	if err != nil {
		t.Fatalf("valid wild idea failed: %v", err)
	}
	if idea.Status != StatusCandidate || idea.Owner != "" || idea.ProposedBy != "xianxian" {
		t.Fatalf("unexpected wild idea state: status=%s owner=%s proposed_by=%s", idea.Status, idea.Owner, idea.ProposedBy)
	}
}

func TestClaimUnclaimForceTakeoverAndFreezeCleanup(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{Mode: ModeWild})
	r1, err := v.AddRoute(AddRouteOptions{
		Title: "耗散吸引子场", Family: "dissipative-attractor", Novelty: "热耗散低熵吸引子", Taboo: "禁用静态实数权重",
		Candidate: true, By: "xianxian",
	})
	if err != nil {
		t.Fatalf("AddRoute idea failed: %v", err)
	}

	// Worker A claims R1 from idea pool -> becomes active & owned by banban.
	if _, err := v.ClaimItem(ClaimOptions{ItemID: r1.ID, By: "banban", Note: "S档验活"}); err != nil {
		t.Fatalf("ClaimItem failed: %v", err)
	}
	if r1.Status != StatusActive || r1.Owner != "banban" || r1.ClaimedAt == nil || r1.ClaimNote != "S档验活" {
		t.Fatalf("unexpected claimed state: %+v", r1)
	}

	// Worker B trying to claim R1 without --force is blocked by ALREADY_CLAIMED.
	_, err = v.ClaimItem(ClaimOptions{ItemID: r1.ID, By: "yanyan"})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "ALREADY_CLAIMED" {
		t.Fatalf("expected ALREADY_CLAIMED, got: %v", err)
	}

	// Unclaiming a 0-run route returns it to candidate ([IDEA POOL]).
	_, returned, err := v.UnclaimItem(r1.ID, "banban", false)
	if err != nil || !returned || r1.Status != StatusCandidate || r1.Owner != "" {
		t.Fatalf("expected 0-run unclaim to return R1 to candidate, returned=%v status=%s owner=%s err=%v", returned, r1.Status, r1.Owner, err)
	}

	// Re-claim by banban, then skeptic (codex) logs a verification run without being blocked.
	if _, err := v.ClaimItem(ClaimOptions{ItemID: r1.ID, By: "banban"}); err != nil {
		t.Fatalf("re-claim failed: %v", err)
	}
	res, err := v.LogRun(LogOptions{ItemID: r1.ID, Summary: "独立复核无泄漏", Effect: EffectSupport, Cost: CostS, By: "codex"})
	if err != nil {
		t.Fatalf("non-owner skeptic log should succeed, got: %v", err)
	}
	if res.ClaimNotice == "" || r1.Owner != "banban" || res.Run.By != "codex" {
		t.Fatalf("expected soft claim notice without overwriting owner; notice=%q owner=%s run.by=%s", res.ClaimNotice, r1.Owner, res.Run.By)
	}

	// Force takeover by yanyan succeeds.
	if _, err := v.ClaimItem(ClaimOptions{ItemID: r1.ID, By: "yanyan", Note: "接棒跑第2轮", Force: true}); err != nil {
		t.Fatalf("force claim failed: %v", err)
	}
	if r1.Owner != "yanyan" || r1.ClaimNote != "接棒跑第2轮" {
		t.Fatalf("expected yanyan to own R1 after --force, got owner=%s note=%s", r1.Owner, r1.ClaimNote)
	}

	// Freezing R1 automatically releases ownership.
	if _, err := v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionFreeze, Lesson: "奇异信号成立", By: "yanyan"}); err != nil {
		t.Fatalf("freeze failed: %v", err)
	}
	if r1.Owner != "" || r1.ClaimedAt != nil {
		t.Fatalf("expected freeze to clear ownership, got owner=%q", r1.Owner)
	}
}

func TestConcurrentAlertsScanAllActiveRoutesNotJustFocus(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 2, MaxStall: 3, MaxRouteRuns: 10})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "路线1", By: "cat-1"})
	f1, _ := v.AddFlaw(AddFlawOptions{Title: "矛盾1", UnderID: r1.ID})
	f2, _ := v.AddFlaw(AddFlawOptions{Title: "矛盾2", UnderID: f1.ID})
	// Route 2 becomes the latest FocusID, moving focus away from F2.
	_, _ = v.AddRoute(AddRouteOptions{Title: "路线2", By: "cat-2"})

	foundDepthAlert := false
	for _, a := range v.Alerts() {
		if a.Code == "DEPTH_LIMIT" && a.ItemID == f2.ID {
			foundDepthAlert = true
		}
	}
	if !foundDepthAlert {
		t.Fatalf("expected DEPTH_LIMIT alert on non-focus active branch %s, got alerts: %+v", f2.ID, v.Alerts())
	}
}

func TestConcurrentFlockClaimRaceOnlyOneWins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")
	if _, err := WithLock(path, func(st *Store) (bool, error) {
		g, err := st.AddGoal(AddGoalOptions{Title: "并发竞态测试", Slug: "race", Mode: ModeWild})
		if err != nil {
			return false, err
		}
		_, err = st.ViewForGoal(g).AddRoute(AddRouteOptions{
			Title: "抢领目标", Family: "race-basin", Novelty: "新动力学", Taboo: "碎教条", Candidate: true,
		})
		return err == nil, err
	}); err != nil {
		t.Fatalf("setup store failed: %v", err)
	}

	const workers = 8
	var wins atomic.Int32
	var conflicts atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)
		workerName := fmt.Sprintf("cat-%d", i)
		go func(name string) {
			defer wg.Done()
			<-start
			_, err := WithLock(path, func(st *Store) (bool, error) {
				v, _, rErr := st.ViewForItem("R1")
				if rErr != nil {
					return false, rErr
				}
				_, cErr := v.ClaimItem(ClaimOptions{ItemID: "R1", By: name, Note: "S档"})
				return cErr == nil, cErr
			})
			if err == nil {
				wins.Add(1)
				return
			}
			var ge *GateError
			if errors.As(err, &ge) && ge.Code == "ALREADY_CLAIMED" {
				conflicts.Add(1)
				return
			}
			t.Errorf("worker %s got unexpected error: %v", name, err)
		}(workerName)
	}
	close(start)
	wg.Wait()

	if wins.Load() != 1 || conflicts.Load() != workers-1 {
		t.Fatalf("expected exactly 1 winner and %d conflicts, got wins=%d conflicts=%d", workers-1, wins.Load(), conflicts.Load())
	}
	st, err := Load(path)
	if err != nil {
		t.Fatalf("Load after concurrent race failed: %v", err)
	}
	r1 := st.FindItem("R1")
	if r1 == nil || r1.Status != StatusActive || r1.Owner == "" {
		t.Fatalf("expected R1 cleanly claimed on disk, got %+v", r1)
	}
}
