package store

import (
	"strings"
	"testing"
)

func TestDeltaUnifiedSingleTrackCrossGoalReuseAndProve(t *testing.T) {
	st := NewStore()
	g1, _ := st.AddGoal(AddGoalOptions{Title: "目标1", Slug: "wpf"})
	g2, _ := st.AddGoal(AddGoalOptions{Title: "目标2", Slug: "live-mind"})
	v1 := st.ViewForGoal(g1)
	v2 := st.ViewForGoal(g2)

	r1, _ := v1.AddRoute(AddRouteOptions{Title: "路线1"})
	_, _ = v1.Decide(DecideOptions{ItemID: r1.ID, Action: DecisionAbandon, Lesson: "整体路线太慢"})

	// Salvage D1 from abandoned R1 in Goal 1.
	d1, err := st.AddDelta(AddDeltaOptions{
		FromID:  r1.ID,
		Title:   "弹性对角用量保护",
		Gain:    "长流漂移 -80%",
		Scope:   "单流已测",
		CodeRef: "src/elastic.py:42",
	})
	if err != nil {
		t.Fatalf("AddDelta failed: %v", err)
	}
	if d1.SourceGoalID != g1.ID || d1.Status != DeltaActive {
		t.Fatalf("unexpected delta state: %+v", d1)
	}

	// Goal 1 hints remind about unreused salvaged D1.
	if !strings.Contains(strings.Join(v1.BudgetHints(), "\n"), "D1") {
		t.Fatalf("expected unreused delta hint in Goal 1")
	}

	// Goal 2 directly reuses D1 without needing any promotion first!
	r2, err := v2.AddRoute(AddRouteOptions{Title: "跨目标复用路线", Deltas: "D1", EndToEnd: "端到端"})
	if err != nil {
		t.Fatalf("cross-goal AddRoute with --deltas D1 failed: %v", err)
	}
	usage := st.UsageForDelta("D1", "")
	if len(usage.LiveRoutes) != 1 || !strings.Contains(usage.LiveRoutes[0], r2.ID) {
		t.Fatalf("expected cross-goal usage to include %s, got %+v", r2.ID, usage)
	}

	// Prove D1 enforces required beats-SOTA bar AND independent verification (or --by human).
	if _, err := st.ProveDelta(ProveDeltaOptions{DeltaRef: "D1", Domain: "streaming-memory"}); err == nil {
		t.Fatalf("expected ProveDelta without --beats to fail")
	}
	if _, err := st.ProveDelta(ProveDeltaOptions{
		DeltaRef:      "D1",
		Key:           "ALPHA-ELASTIC",
		Domain:        "streaming-memory",
		BeatsBaseline: "Titans / Fast-Weight MLP",
		Gain:          "3种子全100%",
		Scope:         "合成流已证",
		CodeRef:       "src/elastic.py:42",
	}); err == nil {
		t.Fatalf("expected unverified ProveDelta without --by human to fail")
	}
	if _, err := st.ProveDelta(ProveDeltaOptions{
		DeltaRef:      "D1",
		Key:           "ALPHA-ELASTIC",
		Domain:        "streaming-memory",
		BeatsBaseline: "Titans / Fast-Weight MLP",
		Gain:          "3种子全100%",
		Scope:         "合成流已证",
		CodeRef:       "src/elastic.py:42",
		By:            "human",
	}); err != nil {
		t.Fatalf("ProveDelta failed: %v", err)
	}
	if d1.Status != DeltaProven || st.FindDelta("ALPHA-ELASTIC") != d1 {
		t.Fatalf("expected D1 proven and findable by Key")
	}

	// Narrowing updates status and scope.
	if _, err := st.NarrowDelta("ALPHA-ELASTIC", "仅混合流有效，纯代码转Markdown负迁移"); err != nil {
		t.Fatalf("NarrowDelta failed: %v", err)
	}
	if d1.Status != DeltaNarrowed {
		t.Fatalf("expected narrowed status, got %s", d1.Status)
	}
	if len(st.ProvenDeltas()) != 1 {
		t.Fatalf("expected ProvenDeltas to include narrowed delta")
	}

	// Retire -> route reuse blocked -> Reopen restores proven status.
	if _, err := st.RetireDelta("D1", "被新方案替代"); err != nil {
		t.Fatalf("RetireDelta failed: %v", err)
	}
	if _, err := v2.AddRoute(AddRouteOptions{Title: "复用已归档", Deltas: "D1"}); err == nil {
		t.Fatalf("expected reusing retired delta to fail")
	}
	if _, err := st.ReopenDelta("D1"); err != nil {
		t.Fatalf("ReopenDelta failed: %v", err)
	}
	if d1.Status != DeltaProven {
		t.Fatalf("expected reopened proven delta to restore DeltaProven, got %s", d1.Status)
	}
}
