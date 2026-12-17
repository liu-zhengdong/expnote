package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func mustNotebook(t *testing.T) *Notebook {
	t.Helper()
	nb, err := NewNotebook(InitOptions{Goal: "具备自主生长、知识压缩、结构复用与持续学习的世界模型"})
	if err != nil {
		t.Fatalf("NewNotebook failed: %v", err)
	}
	return nb
}

func TestFlawDepthGateAndResolveRelease(t *testing.T) {
	nb := mustNotebook(t)

	r1, err := nb.AddRoute(AddRouteOptions{Title: "Transformer + 上下文学习", EndToEnd: "直接测多世界交互步数"})
	if err != nil {
		t.Fatalf("add R1: %v", err)
	}
	if d := nb.UnresolvedFlawDepth(r1.ID); d != 0 {
		t.Fatalf("expected R1 depth 0, got %d", d)
	}

	f1, err := nb.AddFlaw(AddFlawOptions{Title: "推理期权重不可变", UnderID: r1.ID})
	if err != nil {
		t.Fatalf("add F1: %v", err)
	}
	f2, err := nb.AddFlaw(AddFlawOptions{Title: "外挂检索干扰严重", UnderID: f1.ID})
	if err != nil {
		t.Fatalf("add F2: %v", err)
	}
	f3, err := nb.AddFlaw(AddFlawOptions{Title: "索引量化损失精度", UnderID: f2.ID})
	if err != nil {
		t.Fatalf("add F3 (depth 3): %v", err)
	}
	if d := nb.UnresolvedFlawDepth(f3.ID); d != 3 {
		t.Fatalf("expected F3 depth 3, got %d", d)
	}

	// 4th level patch must be blocked by DEPTH_EXCEEDED.
	_, err = nb.AddFlaw(AddFlawOptions{Title: "重写自定义量化核", UnderID: f3.ID})
	var gateErr *GateError
	if !errors.As(err, &gateErr) || gateErr.Code != "DEPTH_EXCEEDED" {
		t.Fatalf("expected DEPTH_EXCEEDED gate error, got: %v", err)
	}

	// Plain support without --resolve must NOT reduce unresolved depth.
	if _, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "初步缓解但仍不稳定", Effect: EffectSupport}); err != nil {
		t.Fatalf("log support without resolve: %v", err)
	}
	if d := nb.UnresolvedFlawDepth(f3.ID); d != 3 {
		t.Fatalf("support without resolve must keep depth 3, got %d", d)
	}

	// Invalid: --resolve with refute must fail.
	if _, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "失败", Effect: EffectRefute, Resolve: true}); err == nil {
		t.Fatalf("expected error combining --resolve with refute")
	}

	// Resolving F1 drops F3 depth from 3 to 2, allowing a new child F4.
	if _, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "在线快权重彻底打通", Effect: EffectSupport, Resolve: true}); err != nil {
		t.Fatalf("log resolved support: %v", err)
	}
	if d := nb.UnresolvedFlawDepth(f3.ID); d != 2 {
		t.Fatalf("expected F3 depth 2 after F1 resolved, got %d", d)
	}
	f4, err := nb.AddFlaw(AddFlawOptions{Title: "校准检索温度", UnderID: f3.ID})
	if err != nil {
		t.Fatalf("expected F4 to succeed after F1 resolved, got: %v", err)
	}
	if d := nb.UnresolvedFlawDepth(f4.ID); d != 3 {
		t.Fatalf("expected F4 depth 3, got %d", d)
	}
}

func TestDirectRouteRunsDoNotIncreaseDepth(t *testing.T) {
	nb, err := NewNotebook(InitOptions{Goal: "验证并列跑数不加深深度", MaxRouteRuns: 20})
	if err != nil {
		t.Fatal(err)
	}
	r1, _ := nb.AddRoute(AddRouteOptions{Title: "端到端在线学习器", EndToEnd: "直接跑 1->100 世界迁移曲线"})

	for i := 0; i < 10; i++ {
		if _, err := nb.LogRun(LogOptions{
			ItemID:  r1.ID,
			Summary: "直接验证端到端曲线",
			Effect:  EffectSupport,
		}); err != nil {
			t.Fatalf("run %d failed: %v", i, err)
		}
	}
	if d := nb.UnresolvedFlawDepth(r1.ID); d != 0 {
		t.Fatalf("direct route runs must not increase depth, got %d", d)
	}
	if len(r1.Runs) != 10 {
		t.Fatalf("expected 10 runs, got %d", len(r1.Runs))
	}
}

func TestStallGateAndContinueBudgetLifecycle(t *testing.T) {
	nb, err := NewNotebook(InitOptions{Goal: "验证连败门禁与续期预算", MaxRouteRuns: 10})
	if err != nil {
		t.Fatal(err)
	}
	r1, _ := nb.AddRoute(AddRouteOptions{Title: "固定二阶统计路线", EndToEnd: "跨族迁移曲线"})
	f1, _ := nb.AddFlaw(AddFlawOptions{Title: "撤掉人工分块后跨族零提速", UnderID: r1.ID})

	for i := 1; i <= 2; i++ {
		res, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "调岭回归无效", Effect: EffectInconclusive})
		if err != nil || res.TriggeredReview {
			t.Fatalf("run %d unexpected: err=%v triggered=%v", i, err, res.TriggeredReview)
		}
	}

	// 3rd stall run triggers review gate.
	res, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "去中心化仍失败", Effect: EffectRefute})
	if err != nil || !res.TriggeredReview || !f1.ReviewRequired {
		t.Fatalf("expected 3rd stall run to trigger review, err=%v triggered=%v", err, res.TriggeredReview)
	}

	// Further log and child flaw are both blocked.
	var gateErr *GateError
	if _, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "硬跑", Effect: EffectInconclusive}); !errors.As(err, &gateErr) || gateErr.Code != "REVIEW_REQUIRED" {
		t.Fatalf("expected REVIEW_REQUIRED on log, got %v", err)
	}
	if _, err := nb.AddFlaw(AddFlawOptions{Title: "再打一层补丁", UnderID: f1.ID}); !errors.As(err, &gateErr) || gateErr.Code != "REVIEW_REQUIRED" {
		t.Fatalf("expected REVIEW_REQUIRED on flaw, got %v", err)
	}

	// Invalid continue options fail.
	if _, err := nb.Decide(DecideOptions{ItemID: f1.ID, Action: DecisionContinue, Budget: 8, StopIf: "stop", Reason: "r"}); err == nil {
		t.Fatalf("expected error for budget > MaxContinueBudget")
	}
	if _, err := nb.Decide(DecideOptions{ItemID: f1.ID, Action: DecisionContinue, Budget: 2, Reason: "r"}); err == nil {
		t.Fatalf("expected error for missing stop-if")
	}

	// Valid continue preserves history and enforces 2-run budget.
	if _, err := nb.Decide(DecideOptions{
		ItemID: f1.ID,
		Action: DecisionContinue,
		Budget: 2,
		StopIf: "两轮无净提速就排除整条路线",
		Reason: "再验证对称对合扩展",
	}); err != nil {
		t.Fatalf("decide continue failed: %v", err)
	}
	if len(f1.Runs) != 3 {
		t.Fatalf("continue must keep historical runs, got %d", len(f1.Runs))
	}

	// Run 1 of budget (even unverified support) consumes 1 budget.
	r4, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "单族略好但未跨族", Effect: EffectSupport})
	if err != nil || r4.TriggeredReview || f1.ApprovedBudget != 1 {
		t.Fatalf("expected 1 budget left, err=%v triggered=%v budget=%d", err, r4.TriggeredReview, f1.ApprovedBudget)
	}
	// Run 2 exhausts budget and re-triggers review.
	r5, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "两族扩展失败", Effect: EffectRefute})
	if err != nil || !r5.TriggeredReview || !f1.ReviewRequired {
		t.Fatalf("expected budget exhaustion to trigger review, err=%v triggered=%v", err, r5.TriggeredReview)
	}
}

func TestPreventRouteRenameEvasionWithoutSolves(t *testing.T) {
	nb := mustNotebook(t)
	r1, _ := nb.AddRoute(AddRouteOptions{Title: "路线1"})
	f1, _ := nb.AddFlaw(AddFlawOptions{Title: "矛盾1", UnderID: r1.ID})
	f2, _ := nb.AddFlaw(AddFlawOptions{Title: "矛盾2", UnderID: f1.ID})
	f3, _ := nb.AddFlaw(AddFlawOptions{Title: "矛盾3", UnderID: f2.ID})

	// Opening an active route without --solves while at max depth must be blocked.
	var gateErr *GateError
	if _, err := nb.AddRoute(AddRouteOptions{Title: "换个马甲继续搞稳定性"}); !errors.As(err, &gateErr) || gateErr.Code != "SOLVES_REQUIRED" {
		t.Fatalf("expected SOLVES_REQUIRED gate error, got %v", err)
	}

	// Registering a parked candidate idea does not steal focus and is allowed.
	cand, err := nb.AddRoute(AddRouteOptions{Title: "未来备选灵感", Candidate: true})
	if err != nil || nb.FocusID != f3.ID || cand.Status != StatusCandidate {
		t.Fatalf("expected candidate route allowed without stealing focus, err=%v focus=%s status=%s", err, nb.FocusID, cand.Status)
	}

	// Opening an active route with --solves succeeds and preserves OriginID.
	r3, err := nb.AddRoute(AddRouteOptions{
		Title:    "端到端可生长压缩路线",
		Solves:   "绕开 R1 固定统计吃不下未知结构的死结",
		EndToEnd: "接回 1->100 陌生任务交互曲线",
	})
	if err != nil {
		t.Fatalf("expected route with --solves to succeed: %v", err)
	}
	if r3.OriginID != f3.ID {
		t.Fatalf("expected OriginID=%s, got %q", f3.ID, r3.OriginID)
	}
}

func TestAbandonRequiresLessonAndSwitchBacktrack(t *testing.T) {
	nb := mustNotebook(t)
	r1, _ := nb.AddRoute(AddRouteOptions{Title: "路线1", EndToEnd: "总考题"})
	r2, _ := nb.AddRoute(AddRouteOptions{
		Title:     "高潜力备选路线2",
		Tag:       "potential",
		TagWhy:    "精确理论下界清晰",
		Candidate: true,
	})
	f1, _ := nb.AddFlaw(AddFlawOptions{Title: "核心死结", UnderID: r1.ID})

	// Abandon without lesson/reason fails.
	if _, err := nb.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionAbandon}); err == nil {
		t.Fatalf("expected abandon without lesson to fail")
	}

	// Backtrack from F1 to non-ancestor R2 fails.
	if _, err := nb.Decide(DecideOptions{ItemID: f1.ID, Action: DecisionBacktrack, TargetID: r2.ID, Reason: "错用"}); err == nil {
		t.Fatalf("expected backtrack to non-ancestor to fail")
	}

	// Switch from F1 to R2 works and activates R2.
	if _, err := nb.Decide(DecideOptions{ItemID: f1.ID, Action: "pivot", TargetID: r2.ID, Reason: "先验高潜力路线"}); err != nil {
		t.Fatalf("switch/pivot failed: %v", err)
	}
	if nb.FocusID != r2.ID || r2.Status != StatusActive || f1.Status != StatusPaused {
		t.Fatalf("unexpected state after switch: focus=%s r2=%s f1=%s", nb.FocusID, r2.Status, f1.Status)
	}

	// Backtrack from F1 to R1 works, then abandon R1 clears focus even when focus is on descendant F1.
	nb.FocusID = f1.ID
	if _, err := nb.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionAbandon, Lesson: "固定二阶统计无跨族提速"}); err != nil {
		t.Fatalf("abandon R1 failed: %v", err)
	}
	if r1.Status != StatusAbandoned || r1.Lesson != "固定二阶统计无跨族提速" || nb.FocusID != "" {
		t.Fatalf("unexpected state after abandoning R1: status=%s lesson=%q focus=%q", r1.Status, r1.Lesson, nb.FocusID)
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
		t.Fatalf("ResolvePath failed: %v", err)
	}
	wantReal, _ := filepath.EvalSymlinks(file)
	gotReal, _ := filepath.EvalSymlinks(found)
	if wantReal != gotReal {
		t.Fatalf("expected %s, got %s", wantReal, gotReal)
	}
}

func TestBudgetPhaseCostAggregationAndHints(t *testing.T) {
	nb, err := NewNotebook(InitOptions{Goal: "验证预算阶段切换", MaxRouteRuns: 10})
	if err != nil {
		t.Fatal(err)
	}
	if p := nb.ResearchPhase(); p != PhaseExplore {
		t.Fatalf("expected initial phase %q, got %q", PhaseExplore, p)
	}

	r1, _ := nb.AddRoute(AddRouteOptions{Title: "端到端路线1", EndToEnd: "测陌生任务交互步数"})
	r2, _ := nb.AddRoute(AddRouteOptions{
		Title:     "高潜力雏形路线2",
		Tag:       "potential",
		TagWhy:    "理论切口精准",
		Candidate: true,
	})
	f1, _ := nb.AddFlaw(AddFlawOptions{Title: "局部矛盾", UnderID: r1.ID})

	// 2 consecutive stalls on F1 -> enters PhaseReviewStall and emits opportunity-cost hint for R2.
	_, _ = nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "探针1", Effect: EffectInconclusive, Cost: "S"})
	_, _ = nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "开发验证2", Effect: EffectRefute, Cost: "M"})
	if p := nb.ResearchPhase(); p != PhaseReviewStall {
		t.Fatalf("expected phase %q after 2 stalls, got %q", PhaseReviewStall, p)
	}
	if got := nb.SubtreeCostCounts(r1.ID).String(); got != "1S+1M" {
		t.Fatalf("expected R1 subtree cost 1S+1M, got %q", got)
	}
	hints := nb.BudgetHints()
	var sawOpportunity, sawProto bool
	for _, h := range hints {
		if containsAll(h, "机会成本提示", r2.ID, "S 档") {
			sawOpportunity = true
		}
		if containsAll(h, "雏形约束", r2.ID) {
			sawProto = true
		}
	}
	if !sawOpportunity || !sawProto {
		t.Fatalf("expected opportunity-cost and prototype hints, got: %v", hints)
	}

	// Logging L-tier on a prototype route emits BudgetWarning without dropping the record.
	res, err := nb.LogRun(LogOptions{ItemID: r2.ID, Summary: "强行跑重算力", Effect: EffectInconclusive, Cost: "L"})
	if err != nil {
		t.Fatalf("log L on prototype failed: %v", err)
	}
	if res.BudgetWarning == "" {
		t.Fatalf("expected BudgetWarning when logging L on prototype route")
	}

	// Even an M-tier support on R1 must NOT unlock PhaseExploit while stalled flaw F1 remains unresolved underneath.
	if _, err := nb.LogRun(LogOptions{ItemID: r1.ID, Summary: "端到端局部见效但 F1 未解", Effect: EffectSupport, Cost: "M"}); err != nil {
		t.Fatalf("log M on R1 failed: %v", err)
	}
	if p := nb.ResearchPhase(); p != PhaseReviewStall {
		t.Fatalf("expected phase %q while unresolved stalled flaw F1 remains, got %q", PhaseReviewStall, p)
	}

	// Resolving F1 clears the stalled flaw; now an S-tier support alone still stays in PhaseExplore if latest is S,
	// whereas M-tier support on R1 transitions cleanly to PhaseExploit.
	if _, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "矛盾已彻底解决", Effect: EffectSupport, Cost: "S", Resolve: true}); err != nil {
		t.Fatalf("resolve F1 failed: %v", err)
	}
	if _, err := nb.LogRun(LogOptions{ItemID: r1.ID, Summary: "仅 S 档单种子冒烟", Effect: EffectSupport, Cost: "S"}); err != nil {
		t.Fatalf("log S on R1 failed: %v", err)
	}
	if p := nb.ResearchPhase(); p != PhaseExplore {
		t.Fatalf("S-tier support alone must NOT enter PhaseExploit, got %q", p)
	}
	if _, err := nb.LogRun(LogOptions{ItemID: r1.ID, Summary: "M 档多序多种子端到端过线", Effect: EffectSupport, Cost: "M"}); err != nil {
		t.Fatalf("log M breakthrough on R1 failed: %v", err)
	}
	if p := nb.ResearchPhase(); p != PhaseExploit {
		t.Fatalf("expected phase %q after clean M-tier breakthrough, got %q", PhaseExploit, p)
	}
	if got := nb.SubtreeCostCounts(r1.ID).String(); got != "3S+3M" {
		t.Fatalf("expected R1 subtree cost 3S+3M, got %q", got)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func TestSparkProbationReviveFalseAndTrueFlows(t *testing.T) {
	nb := mustNotebook(t)

	// R1 abandoned with a clear lesson.
	r1, _ := nb.AddRoute(AddRouteOptions{Title: "旧路线R1", EndToEnd: "端到端曲线"})
	f1, _ := nb.AddFlaw(AddFlawOptions{Title: "空间折叠", UnderID: r1.ID})
	_, _ = nb.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionAbandon, Lesson: "池化丢失空间区分"})

	// R2 and its sub-flaws F2, F3 represent a newer route generating insights.
	r2, _ := nb.AddRoute(AddRouteOptions{Title: "新路线R2", Solves: "绕开池化", EndToEnd: "端到端曲线"})
	f2, _ := nb.AddFlaw(AddFlawOptions{Title: "无池化局部注意力", UnderID: r2.ID})
	f3, _ := nb.AddFlaw(AddFlawOptions{Title: "显式坐标编码", UnderID: r2.ID})

	// Reject self-spark or descendant-spark (cannot revive R1 using R1's own old child F1).
	if _, _, err := nb.AddSpark(r1.ID, f1.ID, "自举"); err == nil {
		t.Fatalf("expected error sparking R1 from its own descendant F1")
	}

	// Attach spark F2 -> R1 without changing focus away from F3.
	nb.FocusID = f3.ID
	if _, sp, err := nb.AddSpark(r1.ID, f2.ID, "F2 可能消除 R1 空间折叠"); err != nil || sp.Status != SparkOpen {
		t.Fatalf("AddSpark failed: err=%v sp=%+v", err, sp)
	}
	if nb.FocusID != f3.ID {
		t.Fatalf("AddSpark must not steal focus, got %s", nb.FocusID)
	}

	// Revive R1 using F2 -> enters 1-run probation; adding new flaw during probation is blocked.
	if _, err := nb.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionRevive, FromID: f2.ID, Reason: "验证 F2 能否破 R1 死因"}); err != nil {
		t.Fatalf("revive R1 failed: %v", err)
	}
	if !r1.Probation || r1.ApprovedBudget != 1 || r1.RevivedFrom != f2.ID || nb.FocusID != r1.ID {
		t.Fatalf("unexpected probation state: prob=%v budget=%d from=%s focus=%s", r1.Probation, r1.ApprovedBudget, r1.RevivedFrom, nb.FocusID)
	}

	var gateErr *GateError
	if _, err := nb.AddFlaw(AddFlawOptions{Title: "顺手打个新补丁", UnderID: r1.ID}); !errors.As(err, &gateErr) || gateErr.Code != "PROBATION_NO_FLAW" {
		t.Fatalf("expected PROBATION_NO_FLAW gate error, got: %v", err)
	}

	// False spark: 1 probation run fails (refute) -> immediately triggers review gate.
	res, err := nb.LogRun(LogOptions{ItemID: r1.ID, Summary: "多图上依然折叠", Effect: EffectRefute, Cost: "S"})
	if err != nil || !res.TriggeredReview || !r1.ReviewRequired {
		t.Fatalf("expected probation failure to immediately trigger review, err=%v triggered=%v", err, res.TriggeredReview)
	}

	// Re-abandon R1 -> spark F2 -> R1 automatically flips to SparkDisproved.
	if _, err := nb.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionAbandon, Lesson: "F2 未能解决多图空间折叠"}); err != nil {
		t.Fatalf("re-abandon R1 failed: %v", err)
	}
	if r1.Sparks[0].Status != SparkDisproved || r1.Sparks[0].Outcome != "F2 未能解决多图空间折叠" {
		t.Fatalf("expected spark marked disproved with outcome, got: %+v", r1.Sparks[0])
	}

	// Re-sparking or re-reviving R1 from the same disproved source F2 must be blocked!
	if _, _, err := nb.AddSpark(r1.ID, f2.ID, "再试一次"); !errors.As(err, &gateErr) || gateErr.Code != "SPARK_DISPROVED" {
		t.Fatalf("expected SPARK_DISPROVED on duplicate AddSpark, got: %v", err)
	}
	if _, err := nb.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionRevive, FromID: f2.ID, Reason: "再活一次"}); !errors.As(err, &gateErr) || gateErr.Code != "SPARK_DISPROVED" {
		t.Fatalf("expected SPARK_DISPROVED on same-source revive, got: %v", err)
	}

	// True spark: reviving from a genuinely different source F3 succeeds, and support run graduates probation!
	if _, err := nb.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionRevive, FromID: f3.ID, Reason: "改用显式坐标编码"}); err != nil {
		t.Fatalf("revive R1 from new source F3 failed: %v", err)
	}
	if _, err := nb.LogRun(LogOptions{ItemID: r1.ID, Summary: "多图空间折叠彻底消除", Effect: EffectSupport, Cost: "S"}); err != nil {
		t.Fatalf("probation support run failed: %v", err)
	}
	if r1.Probation || r1.ReviewRequired {
		t.Fatalf("expected R1 to graduate from probation after support run")
	}
	var f3SparkVerified bool
	for _, sp := range r1.Sparks {
		if sp.FromID == f3.ID && sp.Status == SparkVerified {
			f3SparkVerified = true
		}
	}
	if !f3SparkVerified {
		t.Fatalf("expected F3 spark marked verified, sparks=%+v", r1.Sparks)
	}
	// After graduation, adding a new flaw under R1 is allowed again.
	if _, err := nb.AddFlaw(AddFlawOptions{Title: "后续收敛速度优化", UnderID: r1.ID}); err != nil {
		t.Fatalf("expected AddFlaw allowed after graduating probation, got: %v", err)
	}
}

func TestRouteCapBlocksContinueAndAllowsFreezeToBaseline(t *testing.T) {
	nb := mustNotebook(t) // default MaxRouteRuns = 4
	r1, _ := nb.AddRoute(AddRouteOptions{
		Title:    "冻结主干 + 聚类 LoRA 专家库",
		EndToEnd: "12域真实代码流",
		Ceiling:  "隔离防遗忘很强，但无跨领域表示压缩",
	})
	f1, _ := nb.AddFlaw(AddFlawOptions{Title: "陌生非代码域路由串扰", UnderID: r1.ID})

	// Run 3 S-tier runs on F1/R1 (under cap 4).
	for i := 1; i <= 3; i++ {
		res, err := nb.LogRun(LogOptions{ItemID: r1.ID, Summary: "微调路由器", Effect: EffectSupport, Cost: "S"})
		if err != nil || res.TriggeredReview {
			t.Fatalf("run %d unexpected: err=%v triggered=%v", i, err, res.TriggeredReview)
		}
	}

	// 4th run hits MaxRouteRuns=4 -> triggers review immediately even on S-tier support!
	res4, err := nb.LogRun(LogOptions{ItemID: f1.ID, Summary: "第4轮微调", Effect: EffectSupport, Cost: "S"})
	if err != nil || !res4.TriggeredReview {
		t.Fatalf("expected 4th run to hit route cap and trigger review, err=%v triggered=%v", err, res4.TriggeredReview)
	}

	// Self-approving continue is stripped once route cap is reached!
	var gateErr *GateError
	if _, err := nb.Decide(DecideOptions{
		ItemID: f1.ID,
		Action: DecisionContinue,
		Budget: 2,
		StopIf: "再修0.005 nats",
		Reason: "只差一点点",
	}); !errors.As(err, &gateErr) || gateErr.Code != "ROUTE_CAP_NO_CONTINUE" {
		t.Fatalf("expected ROUTE_CAP_NO_CONTINUE gate error, got: %v", err)
	}

	// Further log or flaw on R1 is also blocked by ROUTE_CAP_REACHED.
	if _, err := nb.LogRun(LogOptions{ItemID: r1.ID, Summary: "第5轮雕花", Effect: EffectSupport, Cost: "S"}); !errors.As(err, &gateErr) || gateErr.Code != "ROUTE_CAP_REACHED" {
		t.Fatalf("expected ROUTE_CAP_REACHED on log, got: %v", err)
	}
	if _, err := nb.AddFlaw(AddFlawOptions{Title: "新补丁", UnderID: r1.ID}); !errors.As(err, &gateErr) || gateErr.Code != "ROUTE_CAP_REACHED" {
		t.Fatalf("expected ROUTE_CAP_REACHED on flaw, got: %v", err)
	}

	// Freezing R1 as showdown baseline succeeds and clears focus/alerts.
	if _, err := nb.Decide(DecideOptions{
		ItemID: r1.ID,
		Action: DecisionFreeze,
		Lesson: "已见12域记忆+0.29/遗忘0.06，但本质是隔离LoRA文件夹，陌生非代码域退化，封存为赛马基线",
	}); err != nil {
		t.Fatalf("freeze R1 failed: %v", err)
	}
	if r1.Status != StatusBaseline || nb.FocusID != "" {
		t.Fatalf("expected R1 status=baseline and cleared focus, got status=%s focus=%q", r1.Status, nb.FocusID)
	}
	for _, a := range nb.Alerts() {
		if a.Code == "ROUTE_CAP_REACHED" || a.Code == "REVIEW_REQUIRED" {
			t.Fatalf("frozen baseline should not trigger severe alerts, got: %+v", a)
		}
	}
}

func TestTier3ParadigmShiftAuditAndBreaksGate(t *testing.T) {
	nb := mustNotebook(t) // default MaxParadigmRoutes = 3
	for _, title := range []string{"R1聚类外挂", "R2贝叶斯外挂", "R3双记忆外挂"} {
		r, err := nb.AddRoute(AddRouteOptions{Title: title, EndToEnd: "12域流"})
		if err != nil {
			t.Fatalf("add %s failed: %v", title, err)
		}
		if _, err := nb.Decide(DecideOptions{ItemID: r.ID, Action: DecisionFreeze, Lesson: "冻结骨干外挂天花板"}); err != nil {
			t.Fatalf("freeze %s failed: %v", r.ID, err)
		}
	}

	closed, needed := nb.ParadigmShiftNeeded()
	if !needed || len(closed) != 3 {
		t.Fatalf("expected ParadigmShiftNeeded with 3 closed routes, got needed=%v len=%d", needed, len(closed))
	}

	// 1. Opening a 4th active route before PremiseAudit must be blocked with PREMISE_AUDIT_REQUIRED.
	var gateErr *GateError
	if _, err := nb.AddRoute(AddRouteOptions{Title: "R4继续外挂", Solves: "小修"}); !errors.As(err, &gateErr) || gateErr.Code != "PREMISE_AUDIT_REQUIRED" {
		t.Fatalf("expected PREMISE_AUDIT_REQUIRED, got: %v", err)
	}

	// 2. Record physical shared-invariant audit.
	audit, err := nb.AddPremiseAudit(PremiseAuditOptions{
		SharedInvariants: "三条路线全部冻结 base.pt 且只在末层外挂 1M 记忆槽，未做端到端骨干共训",
		CommonBottleneck: "指标3：陌生域适应提速均未胜冷启动 Oracle",
		Auditor:          "codex",
	})
	if err != nil || len(audit.Routes) != 3 {
		t.Fatalf("AddPremiseAudit failed: err=%v audit=%+v", err, audit)
	}

	// 3. Opening a new active route after audit without --breaks must be blocked with PARADIGM_SHIFT_REQUIRED.
	if _, err := nb.AddRoute(AddRouteOptions{Title: "R4未写破框", Solves: "小修"}); !errors.As(err, &gateErr) || gateErr.Code != "PARADIGM_SHIFT_REQUIRED" {
		t.Fatalf("expected PARADIGM_SHIFT_REQUIRED, got: %v", err)
	}

	// 4. Opening R4 with explicit --breaks succeeds, resets the paradigm counter, and activates bottleneck lever hint.
	r4, err := nb.AddRoute(AddRouteOptions{
		Title:    "多层内嵌可塑骨干端到端共训",
		Breaks:   "抛弃冻结 base.pt 与末层外挂接口，改为多层内嵌弹性记忆端到端联合训练",
		Solves:   "打破外挂槽无法压缩共享深层表征的瓶颈",
		EndToEnd: "同12域原始数据流 + 公开 TTT/Titans 同总参外边界赛马",
	})
	if err != nil {
		t.Fatalf("AddRoute with --breaks failed: %v", err)
	}
	if _, stillNeeded := nb.ParadigmShiftNeeded(); stillNeeded {
		t.Fatalf("expected ParadigmShiftNeeded reset after launching paradigm-shift route %s", r4.ID)
	}
	var sawLeverHint bool
	for _, h := range nb.BudgetHints() {
		if containsAll(h, "破框首轮痛点撬动尺", "陌生域适应提速") {
			sawLeverHint = true
		}
	}
	if !sawLeverHint {
		t.Fatalf("expected paradigm-shift bottleneck lever hint, got: %v", nb.BudgetHints())
	}
}

func TestWildModeGatesAndTwoRunLightningCap(t *testing.T) {
	nb, err := NewNotebook(InitOptions{Goal: "探索本质统一的神经学习动力学"})
	if err != nil {
		t.Fatalf("NewNotebook failed: %v", err)
	}
	if nb.IsWild() || nb.EffectiveMaxRouteRuns() != DefaultMaxRouteRuns {
		t.Fatalf("expected default normal mode with cap %d", DefaultMaxRouteRuns)
	}

	if _, err := nb.SetMode("bogus"); err == nil {
		t.Fatalf("expected invalid mode error")
	}
	mode, err := nb.SetMode("wild")
	if err != nil || mode != ModeWild || !nb.IsWild() {
		t.Fatalf("SetMode wild failed: mode=%q err=%v", mode, err)
	}
	if nb.EffectiveMaxRouteRuns() != DefaultWildRouteRuns {
		t.Fatalf("expected wild cap %d, got %d", DefaultWildRouteRuns, nb.EffectiveMaxRouteRuns())
	}
	if nb.ResearchPhase() != PhaseWild {
		t.Fatalf("expected PhaseWild, got %q", nb.ResearchPhase())
	}

	// Anti-Lego gate: missing --novelty blocked.
	var gateErr *GateError
	if _, err := nb.AddRoute(AddRouteOptions{Title: "滑窗+DeltaNet拼装"}); !errors.As(err, &gateErr) || gateErr.Code != "WILD_NOVELTY_REQUIRED" {
		t.Fatalf("expected WILD_NOVELTY_REQUIRED, got %v", err)
	}
	// Missing --taboo blocked.
	if _, err := nb.AddRoute(AddRouteOptions{Title: "怪异动力学", Novelty: "复数耦合振子相位编码"}); !errors.As(err, &gateErr) || gateErr.Code != "WILD_TABOO_REQUIRED" {
		t.Fatalf("expected WILD_TABOO_REQUIRED, got %v", err)
	}
	// Candidate allowed without novelty/taboo.
	if _, err := nb.AddRoute(AddRouteOptions{Title: "灵感草稿", Candidate: true}); err != nil {
		t.Fatalf("candidate route in wild mode should be allowed, got %v", err)
	}

	// Active wild route with novelty + taboo succeeds.
	r, err := nb.AddRoute(AddRouteOptions{
		Title:   "复数相位共振记忆场",
		Novelty: "阻尼耦合复数振子相位差编码长期记忆，频段自然隔离",
		Taboo:   "禁用静态实数权重与外层AdamW优化器",
		Hybrid:  "波动物理+控制论",
	})
	if err != nil {
		t.Fatalf("wild AddRoute failed: %v", err)
	}
	p1 := nb.WildProvocation()
	if p1 == "" {
		t.Fatalf("expected non-empty wild provocation")
	}

	// Logging M-tier in wild mode triggers soft budget warning, does not unlock 1->10 exploit.
	res1, err := nb.LogRun(LogOptions{ItemID: r.ID, Summary: "S/M验证真活了且零AdamW能学", Effect: EffectSupport, Cost: CostM})
	if err != nil {
		t.Fatalf("LogRun 1 failed: %v", err)
	}
	if res1.BudgetWarning == "" {
		t.Fatalf("expected wild M-tier budget warning")
	}
	if nb.IsBreakthroughRoute(r.ID) {
		t.Fatalf("wild mode must not lock into 1->10 exploit")
	}

	// Second run hits wild 2-run lightning cap immediately.
	res2, err := nb.LogRun(LogOptions{ItemID: r.ID, Summary: "第2轮验证相位频段分离", Effect: EffectSupport, Cost: CostS})
	if err != nil {
		t.Fatalf("LogRun 2 failed: %v", err)
	}
	if !res2.TriggeredReview {
		t.Fatalf("expected wild 2-run cap to trigger review")
	}
	if _, err := nb.LogRun(LogOptions{ItemID: r.ID, Summary: "第3轮试图偷跑", Effect: EffectSupport, Cost: CostS}); !errors.As(err, &gateErr) || gateErr.Code != "ROUTE_CAP_REACHED" {
		t.Fatalf("expected ROUTE_CAP_REACHED on 3rd wild run, got %v", err)
	}
	if _, err := nb.Decide(DecideOptions{ItemID: r.ID, Action: DecisionContinue, Budget: 1, StopIf: "x", Reason: "再试试"}); !errors.As(err, &gateErr) || gateErr.Code != "ROUTE_CAP_NO_CONTINUE" {
		t.Fatalf("expected ROUTE_CAP_NO_CONTINUE in wild mode, got %v", err)
	}

	// Freeze into specimen library works cleanly.
	if _, err := nb.Decide(DecideOptions{ItemID: r.ID, Action: DecisionFreeze, Lesson: "真活了且零AdamW无遗忘，但总分暂落后0.2"}); err != nil {
		t.Fatalf("freeze specimen failed: %v", err)
	}

	// Switching back to normal restores 4-run cap.
	if _, err := nb.SetMode("normal"); err != nil {
		t.Fatalf("SetMode normal failed: %v", err)
	}
	if nb.IsWild() || nb.EffectiveMaxRouteRuns() != DefaultMaxRouteRuns {
		t.Fatalf("expected normal mode restored with cap %d, got %d", DefaultMaxRouteRuns, nb.EffectiveMaxRouteRuns())
	}
}
