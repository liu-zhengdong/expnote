package store

import (
	"errors"
	"testing"
)

func TestBoardPostLifecycleAndSummary(t *testing.T) {
	st := NewStore()
	g, err := st.AddGoal(AddGoalOptions{Title: "测试北极星", Slug: "demo"})
	if err != nil {
		t.Fatalf("AddGoal: %v", err)
	}
	v := st.ViewForGoal(g)
	r, err := v.AddRoute(AddRouteOptions{Title: "路线A", By: "alice"})
	if err != nil {
		t.Fatalf("AddRoute: %v", err)
	}

	// Directive defaults to pinned.
	p1, err := st.AddPost(AddPostOptions{
		GoalID:  g.ID,
		Kind:    PostDirective,
		Message: "Group B 约束：禁用 D8 偏置",
		Refs:    r.ID,
		By:      "lead",
	})
	if err != nil {
		t.Fatalf("AddPost directive: %v", err)
	}
	if !p1.Pinned || p1.Kind != PostDirective || len(p1.Refs) != 1 || p1.Refs[0] != r.ID {
		t.Fatalf("unexpected directive post: %+v", p1)
	}

	// Directive with NoPin stays unpinned.
	p2, err := st.AddPost(AddPostOptions{
		GoalID:  g.ID,
		Kind:    PostDirective,
		Message: "非置顶指令",
		NoPin:   true,
	})
	if err != nil {
		t.Fatalf("AddPost no-pin directive: %v", err)
	}
	if p2.Pinned {
		t.Fatalf("expected p2 unpinned")
	}

	// Invalid ref fails cleanly.
	if _, err := st.AddPost(AddPostOptions{GoalID: g.ID, Kind: PostWarn, Message: "bad ref", Refs: "R999"}); err == nil {
		t.Fatalf("expected error for missing ref")
	}

	// Add 3 more unpinned tips to test recent limit.
	for i := 0; i < 3; i++ {
		if _, err := st.AddPost(AddPostOptions{GoalID: g.ID, Kind: PostTip, Message: "tip"}); err != nil {
			t.Fatalf("AddPost tip %d: %v", i, err)
		}
	}

	pinned, recent, extra := st.OpenBoardSummary(g.ID, 2)
	if len(pinned) != 1 || pinned[0].ID != p1.ID {
		t.Fatalf("expected 1 pinned post B1, got %+v", pinned)
	}
	if len(recent) != 2 || extra != 2 {
		t.Fatalf("expected 2 recent + 2 extra, got %d recent, %d extra", len(recent), extra)
	}

	// Resolving unpins and removes from open summary.
	updated, err := st.UpdatePost(UpdatePostOptions{ID: p1.ID, Resolve: true, Resolution: "已破僵局"})
	if err != nil {
		t.Fatalf("UpdatePost resolve: %v", err)
	}
	if updated.Status != PostResolved || updated.Pinned || updated.Resolution != "已破僵局" {
		t.Fatalf("unexpected resolved post: %+v", updated)
	}
	pinnedAfter, _, _ := st.OpenBoardSummary(g.ID, 5)
	if len(pinnedAfter) != 0 {
		t.Fatalf("expected 0 pinned after resolve, got %d", len(pinnedAfter))
	}

	// Search hits posts.
	hits := st.Search("禁用 D8")
	found := false
	for _, h := range hits {
		if h.Kind == "post" && h.ID == p1.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected Search to find post %s", p1.ID)
	}
}

func TestClaimExpectationSnapshotAndClear(t *testing.T) {
	st := NewStore()
	g, err := st.AddGoal(AddGoalOptions{Title: "测试预期", Slug: "exp"})
	if err != nil {
		t.Fatalf("AddGoal: %v", err)
	}
	v := st.ViewForGoal(g)
	r, err := v.AddRoute(AddRouteOptions{Title: "候选路线", Candidate: true})
	if err != nil {
		t.Fatalf("AddRoute: %v", err)
	}

	it, err := v.ClaimItem(ClaimOptions{
		ItemID:   r.ID,
		By:       "banban",
		Expect:   "64B 遗忘降 >30%",
		Worktree: "wt-r1",
		Note:     "S档验活",
	})
	if err != nil {
		t.Fatalf("ClaimItem: %v", err)
	}
	if it.ClaimExpect != "64B 遗忘降 >30%" || it.ClaimWorktree != "wt-r1" {
		t.Fatalf("unexpected claim fields: %+v", it)
	}

	// First log inherits ClaimExpect and clears it afterwards.
	res1, err := v.LogRun(LogOptions{
		ItemID:  r.ID,
		Summary: "实测遗忘降 42%",
		Effect:  EffectSupport,
		Cost:    CostS,
		By:      "banban",
	})
	if err != nil {
		t.Fatalf("LogRun 1: %v", err)
	}
	if res1.Run.Expected != "64B 遗忘降 >30%" {
		t.Fatalf("expected Run.Expected inherited, got %q", res1.Run.Expected)
	}
	if it.ClaimExpect != "" {
		t.Fatalf("expected ClaimExpect cleared after log, got %q", it.ClaimExpect)
	}

	// Second log does NOT inherit stale expectation unless provided.
	res2, err := v.LogRun(LogOptions{
		ItemID:  r.ID,
		Summary: "第二轮无预期",
		Effect:  EffectSupport,
		Cost:    CostS,
		By:      "banban",
	})
	if err != nil {
		t.Fatalf("LogRun 2: %v", err)
	}
	if res2.Run.Expected != "" {
		t.Fatalf("expected empty Expected on second run, got %q", res2.Run.Expected)
	}

	// Unclaim clears worktree and expectation.
	if _, err := v.ClaimItem(ClaimOptions{ItemID: r.ID, By: "banban", Expect: "第三轮预期"}); err != nil {
		t.Fatalf("re-claim: %v", err)
	}
	if _, _, err := v.UnclaimItem(r.ID, "banban", false); err != nil {
		t.Fatalf("UnclaimItem: %v", err)
	}
	if it.ClaimExpect != "" || it.ClaimWorktree != "" {
		t.Fatalf("expected claim expect/worktree cleared on unclaim, got %q / %q", it.ClaimExpect, it.ClaimWorktree)
	}
}

func TestIndependentPeerVerification(t *testing.T) {
	st := NewStore()
	g, err := st.AddGoal(AddGoalOptions{Title: "测试背靠背复核", Slug: "ver"})
	if err != nil {
		t.Fatalf("AddGoal: %v", err)
	}
	v := st.ViewForGoal(g)
	r, err := v.AddRoute(AddRouteOptions{Title: "新物种", By: "banban"})
	if err != nil {
		t.Fatalf("AddRoute: %v", err)
	}
	if _, err := v.LogRun(LogOptions{ItemID: r.ID, Summary: "单种子跑通", Effect: EffectSupport, Cost: CostS, By: "banban"}); err != nil {
		t.Fatalf("LogRun: %v", err)
	}
	d, err := st.AddDelta(AddDeltaOptions{Title: "小武器", FromID: r.ID, Gain: "+0.1", Scope: "S1"})
	if err != nil {
		t.Fatalf("AddDelta: %v", err)
	}
	m, err := st.AddMilestone(AddMilestoneOptions{GoalID: g.ID, Title: "支柱M1", ChampionID: r.ID, Stage: MilestonePrimitive})
	if err != nil {
		t.Fatalf("AddMilestone: %v", err)
	}

	// Self-pass must be blocked on R#, D#, and M# (case-insensitive).
	for _, id := range []string{r.ID, d.ID, m.ID} {
		_, err := st.VerifyTarget(VerifyOptions{TargetID: id, By: "BanBan", Verdict: VerdictPass, Note: "自夸通过"})
		var ge *GateError
		if !errors.As(err, &ge) || ge.Code != "SELF_VERIFY_BLOCKED" {
			t.Fatalf("expected SELF_VERIFY_BLOCKED on %s, got %v", id, err)
		}
	}

	// Challenge without note/evidence must fail.
	if _, err := st.VerifyTarget(VerifyOptions{TargetID: r.ID, By: "codex", Verdict: VerdictChallenge}); err == nil {
		t.Fatalf("expected challenge without note/evidence to fail")
	}

	// Independent pass succeeds on R#, D#, M#.
	for _, id := range []string{r.ID, d.ID, m.ID} {
		res, err := st.VerifyTarget(VerifyOptions{
			TargetID: id,
			By:       "codex",
			Verdict:  VerdictPass,
			Evidence: "results/audit.md",
			Note:     "3种子独立复现一致",
		})
		if err != nil {
			t.Fatalf("VerifyTarget pass on %s: %v", id, err)
		}
		if res.Verification.Verdict != VerdictPass || res.Verification.By != "codex" {
			t.Fatalf("unexpected verify result: %+v", res)
		}
	}

	// Self-challenge is permitted (honest self-falsification).
	if _, err := st.VerifyTarget(VerifyOptions{
		TargetID: r.ID,
		By:       "banban",
		Verdict:  VerdictChallenge,
		Note:     "发现128B切块下翻车",
	}); err != nil {
		t.Fatalf("self challenge should be allowed, got: %v", err)
	}
	latest := LatestVerification(r.Verifications)
	if latest == nil || latest.Verdict != VerdictChallenge || latest.By != "banban" {
		t.Fatalf("unexpected latest verification: %+v", latest)
	}
}
