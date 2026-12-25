package store

import (
	"errors"
	"strings"
	"testing"
)

func TestCarryingCapacityAndEvictionDynamics(t *testing.T) {
	st, v := mustNewGoalView(t, AddGoalOptions{Mode: ModeWild})
	m1, err := st.AddMilestone(AddMilestoneOptions{GoalID: v.Goal.ID, Title: "M1"})
	if err != nil {
		t.Fatalf("AddMilestone: %v", err)
	}

	// Fill WILD baseline carrying capacity (3/3) across distinct families.
	// Note: 3 closed routes without progress also triggers PREMISE_AUDIT_REQUIRED,
	// so after R2 we advance M1 Champion to R2 to isolate carrying-capacity eviction.
	for i, fam := range []string{"fam-a", "fam-b", "fam-c"} {
		r, err := v.AddRoute(AddRouteOptions{
			Title:   "Species " + fam,
			Family:  fam,
			Novelty: "dyn-" + fam,
			Taboo:   "taboo-" + fam,
			By:      "banban",
		})
		if err != nil {
			t.Fatalf("AddRoute %s: %v", fam, err)
		}
		if _, err := v.Decide(DecideOptions{ItemID: r.ID, Action: DecisionFreeze, Lesson: "ok"}); err != nil {
			t.Fatalf("Freeze %s: %v", r.ID, err)
		}
		if i == 1 {
			if _, err := st.VerifyTarget(VerifyOptions{TargetID: r.ID, By: "codex", Verdict: VerdictPass, Evidence: "results/r2.json"}); err != nil {
				t.Fatalf("Verify R2: %v", err)
			}
			if _, err := st.UpdateMilestone(UpdateMilestoneOptions{
				ID: m1.ID, ChampionID: r.ID, SetChampion: true,
			}); err != nil {
				t.Fatalf("UpdateMilestone: %v", err)
			}
		}
	}
	if got := len(v.ActiveBaselines()); got != 3 {
		t.Fatalf("expected 3 active baselines, got %d", got)
	}

	// Launch R4 in a new family; freezing without --evict must be blocked by BASELINE_CAP_REACHED.
	r4, err := v.AddRoute(AddRouteOptions{
		Title: "Species D", Family: "fam-d", Novelty: "dyn-d", Taboo: "taboo-d", By: "banban",
	})
	if err != nil {
		t.Fatalf("AddRoute R4: %v", err)
	}
	_, err = v.Decide(DecideOptions{ItemID: r4.ID, Action: DecisionFreeze, Lesson: "beats R2"})
	var ge *GateError
	if !errors.As(err, &ge) || ge.Code != "BASELINE_CAP_REACHED" {
		t.Fatalf("expected BASELINE_CAP_REACHED, got: %v", err)
	}

	// Evicting current Champion R2 without independent verification on R4 is blocked by VERIFY_REQUIRED.
	v.Goal.StallClock = 2
	if _, err := v.Decide(DecideOptions{ItemID: r4.ID, Action: DecisionFreeze, EvictID: "R2", Lesson: "自称胜过 R2"}); !errors.As(err, &ge) || ge.Code != "VERIFY_REQUIRED" {
		t.Fatalf("expected VERIFY_REQUIRED when evicting champion without verify, got: %v", err)
	}
	// Once R4 is independently verified, evicting Champion R2 succeeds and resets StallClock!
	if _, err := st.VerifyTarget(VerifyOptions{TargetID: r4.ID, By: "codex", Verdict: VerdictPass, Evidence: "results/r4.json"}); err != nil {
		t.Fatalf("Verify R4: %v", err)
	}
	if _, err := v.Decide(DecideOptions{ItemID: r4.ID, Action: DecisionFreeze, EvictID: "R2", Lesson: "胜过 R2 长流表现"}); err != nil {
		t.Fatalf("Freeze with --evict R2 failed: %v", err)
	}
	if got := len(v.ActiveBaselines()); got != 3 {
		t.Fatalf("expected carrying capacity preserved at 3, got %d", got)
	}
	r2 := v.FindItem("R2")
	if r2.Status != StatusAbandoned || r2.EvictedBy != r4.ID {
		t.Fatalf("expected R2 evicted -> abandoned by R4, got status=%s evicted_by=%s", r2.Status, r2.EvictedBy)
	}
	if v.Goal.StallClock != 0 {
		t.Fatalf("expected evicting Milestone Champion to reset StallClock to 0, got %d", v.Goal.StallClock)
	}
}

func TestFamilyRepulsionAndWildTier3Audit(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{Mode: ModeWild})

	// Two consecutive non-breakthrough routes in the same family exhaust that basin (WILD cap=2).
	for i := 1; i <= 2; i++ {
		r, err := v.AddRoute(AddRouteOptions{
			Title: "Pooled Spine v" + string(rune('0'+i)), Family: "pooled-spine-gate",
			Novelty: "门控变体", Taboo: "破教条",
		})
		if err != nil {
			t.Fatalf("AddRoute #%d failed: %v", i, err)
		}
		if _, err := v.Decide(DecideOptions{ItemID: r.ID, Action: DecisionAbandon, Lesson: "U2 全败"}); err != nil {
			t.Fatalf("Abandon #%d failed: %v", i, err)
		}
	}

	// 3rd attempt in the same family must be blocked by FAMILY_EXHAUSTED.
	_, err := v.AddRoute(AddRouteOptions{
		Title: "Pooled Spine v3", Family: "pooled-spine-gate",
		Novelty: "再换个名字", Taboo: "破教条",
	})
	var ge *GateError
	if !errors.As(err, &ge) || ge.Code != "FAMILY_EXHAUSTED" {
		t.Fatalf("expected FAMILY_EXHAUSTED, got: %v", err)
	}

	// Switching to a genuinely different family succeeds.
	r3, err := v.AddRoute(AddRouteOptions{
		Title: "Oscillator Field", Family: "oscillator-field",
		Novelty: "复数相位振子", Taboo: "禁静态实数权重",
	})
	if err != nil {
		t.Fatalf("expected different family to pass, got: %v", err)
	}
	if _, err := v.Decide(DecideOptions{ItemID: r3.ID, Action: DecisionAbandon, Lesson: "相变不稳"}); err != nil {
		t.Fatalf("Abandon R3 failed: %v", err)
	}

	// 3 consecutive closed routes in WILD now also trigger Tier-3 PREMISE_AUDIT_REQUIRED!
	_, err = v.AddRoute(AddRouteOptions{
		Title: "Local EqProp", Family: "local-eqprop",
		Novelty: "双向平衡弛豫", Taboo: "禁全局反传",
	})
	if !errors.As(err, &ge) || ge.Code != "PREMISE_AUDIT_REQUIRED" {
		t.Fatalf("expected PREMISE_AUDIT_REQUIRED in WILD after 3 closed routes, got: %v", err)
	}

	// Self-audit by latest route author or anonymous audit must be rejected.
	if _, err := v.AddPremiseAudit(PremiseAuditOptions{
		SharedInvariants: "x", CommonBottleneck: "y",
	}); !errors.As(err, &ge) || ge.Code != "AUTHOR_REQUIRED" {
		t.Fatalf("expected AUTHOR_REQUIRED on anonymous audit, got: %v", err)
	}
	// Audit + --breaks unlocks even a new route (and resets stall clock).
	if _, err := v.AddPremiseAudit(PremiseAuditOptions{
		SharedInvariants: "542K 纯冷启单遍字节流",
		CommonBottleneck: "U2 盲域 0/9 落后 GRU",
		Auditor:          "codex",
	}); err != nil {
		t.Fatalf("AddPremiseAudit failed: %v", err)
	}
	if _, err := v.AddRoute(AddRouteOptions{
		Title: "Local EqProp Break", Family: "local-eqprop",
		Novelty: "双向平衡弛豫", Taboo: "禁全局反传",
		Breaks: "打破纯单遍标量门控，引入跨步多尺度结构",
	}); err != nil {
		t.Fatalf("route with --breaks after audit failed: %v", err)
	}
}

func TestStallClockOfflineLogAndPhaseLockExits(t *testing.T) {
	_, v := mustNewGoalView(t, AddGoalOptions{Mode: ModeWild})
	// 4 consecutive offline diagnostics hit MaxStallClock (4) and trigger PHASE_LOCKED.
	for i := 1; i <= 4; i++ {
		res, err := v.LogOffline("离线快照拆因 #"+string(rune('0'+i)), CostS, "banban")
		if err != nil {
			t.Fatalf("LogOffline #%d failed: %v", i, err)
		}
		if i < 4 && res.PhaseLocked {
			t.Fatalf("unexpected early PhaseLocked at step %d", i)
		}
		if i == 4 && !res.PhaseLocked {
			t.Fatalf("expected PhaseLocked on step 4")
		}
	}

	// While PHASE_LOCKED, both new active routes and further offline diagnostics are blocked.
	var ge *GateError
	if _, err := v.LogOffline("第5轮继续原地拆因", CostS, "banban"); !errors.As(err, &ge) || ge.Code != "PHASE_LOCKED" {
		t.Fatalf("expected PHASE_LOCKED on 5th offline log, got: %v", err)
	}
	if _, err := v.AddRoute(AddRouteOptions{
		Title: "新物种", Family: "new-fam", Novelty: "x", Taboo: "y",
	}); !errors.As(err, &ge) || ge.Code != "PHASE_LOCKED" {
		t.Fatalf("expected PHASE_LOCKED on active route, got: %v", err)
	}

	// No-op `mode wild` while already in WILD must NOT clear PHASE_LOCKED or StallClock!
	if _, err := v.SetMode(ModeWild); err != nil {
		t.Fatalf("SetMode wild: %v", err)
	}
	if !v.Goal.PhaseLocked || v.Goal.StallClock != 4 {
		t.Fatalf("expected no-op mode wild to keep PhaseLocked & StallClock=4, got locked=%v clock=%d", v.Goal.PhaseLocked, v.Goal.StallClock)
	}
	// Non-human cannot self-unlock PHASE_LOCKED via resume.
	if _, err := v.UnlockGoal("banban", "自批解锁"); !errors.As(err, &ge) || ge.Code != "HUMAN_REQUIRED" {
		t.Fatalf("expected HUMAN_REQUIRED on agent resume, got: %v", err)
	}

	// Sanctioned exit #3: human resume unlocks PHASE_LOCKED and resets StallClock.
	if _, err := v.UnlockGoal("human", "放宽冷启前提，聚焦单支柱 M3"); err != nil {
		t.Fatalf("UnlockGoal failed: %v", err)
	}
	if v.Goal.PhaseLocked || v.Goal.StallClock != 0 {
		t.Fatalf("expected unlocked and StallClock=0, got locked=%v clock=%d", v.Goal.PhaseLocked, v.Goal.StallClock)
	}
	if _, err := v.AddRoute(AddRouteOptions{
		Title: "M3 聚焦新路线", Family: "m3-growth", Novelty: "局部有丝分裂", Taboo: "禁固定宽度",
	}); err != nil {
		t.Fatalf("expected route allowed after human resume, got: %v", err)
	}
}

func TestSkepticDampingKillSameFamilyAndPostmortemCap(t *testing.T) {
	st, v := mustNewGoalView(t, AddGoalOptions{Mode: ModeWild})
	r1, err := v.AddRoute(AddRouteOptions{
		Title: "SpineAdapter", Family: "spine-adapter", Novelty: "低秩脊", Taboo: "禁全参更新", By: "banban",
	})
	if err != nil {
		t.Fatalf("AddRoute R1: %v", err)
	}
	// Pass without evidence or note must be rejected.
	if _, err := st.VerifyTarget(VerifyOptions{TargetID: r1.ID, By: "codex", Verdict: VerdictPass}); err == nil {
		t.Fatalf("expected pass without evidence/note to fail")
	}
	// Self-verify pass must remain blocked.
	var ge *GateError
	if _, err := st.VerifyTarget(VerifyOptions{TargetID: r1.ID, By: "banban", Verdict: VerdictPass, Note: "自查通过"}); !errors.As(err, &ge) || ge.Code != "SELF_VERIFY_BLOCKED" {
		t.Fatalf("expected SELF_VERIFY_BLOCKED, got: %v", err)
	}
	// Anonymous route (no author on route/claim/runs) cannot bypass self-verify check.
	rAnon, err := v.AddRoute(AddRouteOptions{
		Title: "AnonRoute", Family: "anon-family", Novelty: "匿名探索", Taboo: "破教条",
	})
	if err != nil {
		t.Fatalf("AddRoute anon: %v", err)
	}
	if _, err := st.VerifyTarget(VerifyOptions{TargetID: rAnon.ID, By: "codex", Verdict: VerdictPass, Note: "复核"}); !errors.As(err, &ge) || ge.Code != "AUTHOR_REQUIRED" {
		t.Fatalf("expected AUTHOR_REQUIRED on anonymous route, got: %v", err)
	}
	// A stale S-tier pass must not unlock a later unverified M-tier support run.
	stNorm, vNorm := mustNewGoalView(t, AddGoalOptions{Mode: ModeNormal, MaxRouteRuns: 4})
	rn, _ := vNorm.AddRoute(AddRouteOptions{Title: "NormalRoute", By: "banban"})
	_, _ = vNorm.LogRun(LogOptions{ItemID: rn.ID, Summary: "S探针通过", Effect: EffectSupport, Cost: CostS, By: "banban"})
	if _, err := stNorm.VerifyTarget(VerifyOptions{TargetID: rn.ID, By: "codex", Verdict: VerdictPass, Evidence: "results/s.json"}); err != nil {
		t.Fatalf("S-tier pass failed: %v", err)
	}
	_, _ = vNorm.LogRun(LogOptions{ItemID: rn.ID, Summary: "自报M档通过", Effect: EffectSupport, Cost: CostM, By: "banban"})
	if vNorm.IsBreakthroughRoute(rn.ID) {
		t.Fatalf("expected stale S-tier pass NOT to unlock later unverified M-tier run")
	}
	// Route-level --resolve without an unchallenged independent pass must be blocked (cannot self-unlock 4-run cap).
	stRes, vRes := mustNewGoalView(t, AddGoalOptions{Mode: ModeNormal, MaxRouteRuns: 4})
	rr, _ := vRes.AddRoute(AddRouteOptions{Title: "ResolveBypassTest", By: "banban"})
	vRes.BumpStallClock("已有停滞")
	if _, err := vRes.LogRun(LogOptions{ItemID: rr.ID, Summary: "自判S档已解决", Effect: EffectSupport, Cost: CostS, Resolve: true, By: "banban"}); !errors.As(err, &ge) || ge.Code != "VERIFY_REQUIRED" {
		t.Fatalf("expected VERIFY_REQUIRED on unverified route --resolve, got: %v", err)
	}
	if rr.Status == StatusResolved || vRes.Goal.StallClock == 0 {
		t.Fatalf("expected route still active and stall clock preserved, got status=%s clock=%d", rr.Status, vRes.Goal.StallClock)
	}
	// Flaw-level --resolve remains lightweight without verify.
	ff, _ := vRes.AddFlaw(AddFlawOptions{Title: "局部小矛盾", UnderID: rr.ID, By: "banban"})
	if _, err := vRes.LogRun(LogOptions{ItemID: ff.ID, Summary: "局部已修好", Effect: EffectSupport, Cost: CostS, Resolve: true, By: "banban"}); err != nil {
		t.Fatalf("flaw --resolve should stay allowed without verify, got: %v", err)
	}
	// Claim-layer `log --advances M#` must NOT mutate Milestone stage/champion or reset stall clock.
	m1, err := stRes.AddMilestone(AddMilestoneOptions{GoalID: vRes.Goal.ID, Title: "支柱1"})
	if err != nil {
		t.Fatalf("AddMilestone open: %v", err)
	}
	vRes.BumpStallClock("再记一次停滞")
	clockBefore := vRes.Goal.StallClock
	if _, err := vRes.LogRun(LogOptions{ItemID: rr.ID, Summary: "自报advances", Effect: EffectSupport, Cost: CostS, Advances: m1.ID, By: "banban"}); err != nil {
		t.Fatalf("LogRun with advances failed: %v", err)
	}
	if vRes.Goal.StallClock != clockBefore || m1.Stage != MilestoneOpen || m1.ChampionID != "" {
		t.Fatalf("expected log --advances to stay claim-only, got clock=%d stage=%s champ=%s", vRes.Goal.StallClock, m1.Stage, m1.ChampionID)
	}
	// Self-audit by the latest closed route's author is blocked by SELF_VERIFY_BLOCKED.
	stAudit, vAudit := mustNewGoalView(t, AddGoalOptions{Mode: ModeNormal})
	_ = stAudit
	ra, _ := vAudit.AddRoute(AddRouteOptions{Title: "ClosedByBanban", By: "banban"})
	_, _ = vAudit.Decide(DecideOptions{ItemID: ra.ID, Action: DecisionAbandon, Lesson: "失败"})
	if _, err := vAudit.AddPremiseAudit(PremiseAuditOptions{SharedInvariants: "inv", CommonBottleneck: "bn", Auditor: "banban"}); !errors.As(err, &ge) || ge.Code != "SELF_VERIFY_BLOCKED" {
		t.Fatalf("expected SELF_VERIFY_BLOCKED on self-audit, got: %v", err)
	}
	// After independent verify --pass, route --resolve succeeds and closes route to further runs.
	if _, err := stRes.VerifyTarget(VerifyOptions{TargetID: rr.ID, By: "codex", Verdict: VerdictPass, Evidence: "results/final.json"}); err != nil {
		t.Fatalf("verify pass failed: %v", err)
	}
	if _, err := vRes.LogRun(LogOptions{ItemID: rr.ID, Summary: "收口完成", Effect: EffectSupport, Cost: CostM, Resolve: true, By: "banban"}); err != nil {
		t.Fatalf("verified route --resolve failed: %v", err)
	}
	if rr.Status != StatusResolved || vRes.Goal.StallClock != 0 {
		t.Fatalf("expected route resolved and stall clock reset, got status=%s clock=%d", rr.Status, vRes.Goal.StallClock)
	}
	if _, err := vRes.LogRun(LogOptions{ItemID: rr.ID, Summary: "收口后继续偷跑", Effect: EffectSupport, Cost: CostS, By: "banban"}); err == nil {
		t.Fatalf("expected LogRun on already-resolved route to be rejected")
	}
	if _, err := v.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionFreeze, Lesson: "保旧强但U2弱"}); err != nil {
		t.Fatalf("Freeze R1: %v", err)
	}

	// Frozen baseline allows at most 1 offline challenge (postmortem).
	if _, err := st.VerifyTarget(VerifyOptions{
		TargetID: r1.ID, By: "codex", Verdict: VerdictChallenge, Action: VerifyActionFix,
		Note: "首轮离线拆因确认U2落后",
	}); err != nil {
		t.Fatalf("1st baseline postmortem failed: %v", err)
	}
	if _, err := st.VerifyTarget(VerifyOptions{
		TargetID: r1.ID, By: "codex", Verdict: VerdictChallenge, Action: VerifyActionFix,
		Note: "第2轮继续离线解剖",
	}); !errors.As(err, &ge) || ge.Code != "POSTMORTEM_CAP_REACHED" {
		t.Fatalf("expected POSTMORTEM_CAP_REACHED on 2nd baseline challenge, got: %v", err)
	}

	// Agent tries to rebrand the same skeleton under a brand-new family name.
	r2, err := v.AddRoute(AddRouteOptions{
		Title: "TypicalHarmonic", Family: "brand-new-label", Novelty: "换皮门控", Taboo: "破教条", By: "banban",
	})
	if err != nil {
		t.Fatalf("AddRoute R2: %v", err)
	}
	// Skeptic catches the rebrand, forces --same-family R1, and issues --kill!
	vr, err := st.VerifyTarget(VerifyOptions{
		TargetID: r2.ID, By: "codex", Verdict: VerdictChallenge, Action: VerifyActionKill,
		SameFamilyOf: r1.ID, Note: "与R1同属一套池隔离脊骨架，U2依然0/9",
	})
	if err != nil {
		t.Fatalf("Verify kill+same-family failed: %v", err)
	}
	if vr.AssignedFamily != "spine-adapter" || vr.ExhaustedFamily != "spine-adapter" {
		t.Fatalf("expected family reassigned & exhausted as spine-adapter, got %+v", vr)
	}
	if !r2.ReviewRequired || !strings.Contains(r2.ReviewReason, "判死") {
		t.Fatalf("expected R2 ReviewRequired raised on kill, got %+v", r2)
	}

	// Subsequent attempt in spine-adapter is immediately blocked by FAMILY_EXHAUSTED.
	if _, err := v.AddRoute(AddRouteOptions{
		Title: "Spine v3", Family: "spine-adapter", Novelty: "再调参", Taboo: "破教条",
	}); !errors.As(err, &ge) || ge.Code != "FAMILY_EXHAUSTED" {
		t.Fatalf("expected FAMILY_EXHAUSTED after skeptic kill, got: %v", err)
	}
}
