package store

import (
	"errors"
	"strings"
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

func TestPreventRouteRenameEvasionWithoutSolves(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 3, MaxStall: 2, MaxRouteRuns: 10})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "路线A"})
	f1, _ := v.AddFlaw(AddFlawOptions{Title: "死结", UnderID: r1.ID})
	_, _ = v.LogRun(LogOptions{ItemID: f1.ID, Summary: "败1", Effect: EffectRefute})
	_, _ = v.LogRun(LogOptions{ItemID: f1.ID, Summary: "败2", Effect: EffectRefute})

	_, err := v.AddRoute(AddRouteOptions{Title: "换皮路线B"})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "SOLVES_REQUIRED" {
		t.Fatalf("expected SOLVES_REQUIRED, got: %v", err)
	}

	r2, err := v.AddRoute(AddRouteOptions{Title: "本质不同的路线B", Solves: "绕开 R1 静态权重死结", EndToEnd: "端到端评测"})
	if err != nil {
		t.Fatalf("AddRoute with --solves failed: %v", err)
	}
	if r2.ID != "R2" {
		t.Fatalf("expected R2, got %s", r2.ID)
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
	_, v := mustNewGoalView(t, AddGoalOptions{MaxDepth: 3, MaxStall: 3, MaxRouteRuns: 6})
	r1, _ := v.AddRoute(AddRouteOptions{Title: "原型路线"})
	r2, _ := v.AddRoute(AddRouteOptions{Title: "高潜力路线", EndToEnd: "端到端", Tag: TagPotential, TagWhy: "理论极简", Candidate: true})
	_ = r2

	if v.ResearchPhase() != PhaseExplore {
		t.Fatalf("expected PhaseExplore, got %s", v.ResearchPhase())
	}
	res, err := v.LogRun(LogOptions{ItemID: r1.ID, Summary: "直接跑大模型", Effect: EffectSupport, Cost: CostL})
	if err != nil {
		t.Fatalf("LogRun L failed: %v", err)
	}
	if res.BudgetWarning == "" {
		t.Fatalf("expected prototype L-tier budget warning")
	}
	if v.ResearchPhase() != PhaseExploit {
		t.Fatalf("expected PhaseExploit after direct M/L support, got %s", v.ResearchPhase())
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
	if !errors.As(err, &gateErr) || gateErr.Code != "WILD_NOVELTY_REQUIRED" {
		t.Fatalf("expected WILD_NOVELTY_REQUIRED, got: %v", err)
	}
	_, err = v.AddRoute(AddRouteOptions{Title: "半套", Novelty: "相位耦合"})
	if !errors.As(err, &gateErr) || gateErr.Code != "WILD_TABOO_REQUIRED" {
		t.Fatalf("expected WILD_TABOO_REQUIRED, got: %v", err)
	}
	r1, err := v.AddRoute(AddRouteOptions{Title: "复数振子", Novelty: "相位共振记忆", Taboo: "禁用外层AdamW"})
	if err != nil {
		t.Fatalf("wild AddRoute failed: %v", err)
	}
	_, _ = v.LogRun(LogOptions{ItemID: r1.ID, Summary: "活了", Effect: EffectSupport, Cost: CostS})
	res, err := v.LogRun(LogOptions{ItemID: r1.ID, Summary: "2轮到顶", Effect: EffectSupport, Cost: CostS})
	if err != nil || !res.TriggeredReview {
		t.Fatalf("expected 2-run wild lightning cap review trigger, err=%v", err)
	}
}
