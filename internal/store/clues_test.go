package store

import (
	"strings"
	"testing"
)

func TestNormalizeClueSource(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"2501.00663", "arxiv:2501.00663"},
		{"2501.00663v2", "arxiv:2501.00663"},
		{"arXiv:2501.00663v1", "arxiv:2501.00663"},
		{"https://arxiv.org/abs/2501.00663v3", "arxiv:2501.00663"},
		{"https://arxiv.org/pdf/2501.00663v1.pdf", "arxiv:2501.00663"},
		{"https://doi.org/10.48550/arXiv.2501.00663", "arxiv:2501.00663"},
		{"10.48550/arXiv.2612.16764", "arxiv:2612.16764"},
		{"hep-th/9901001v2", "arxiv:hep-th/9901001"},
		{"https://doi.org/10.1038/s41586-024-00001-1", "doi:10.1038/s41586-024-00001-1"},
		{"DOI:10.1103/PhysRevE.99.012345", "doi:10.1103/physreve.99.012345"},
		{"10.1007/s11704-025-1234", "doi:10.1007/s11704-025-1234"},
		{"https://openalex.org/W4406032263", "openalex:W4406032263"},
		{"w4406032263", "openalex:W4406032263"},
		{"https://github.com/example/wild-net/", "https://github.com/example/wild-net"},
		{"   ", ""},
	}
	for _, tc := range cases {
		got := NormalizeClueSource(tc.in)
		if got != tc.want {
			t.Errorf("NormalizeClueSource(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestClueLifecycleDedupAndWildStreak(t *testing.T) {
	st := NewStore()
	g, err := st.AddGoal(AddGoalOptions{
		Title: "原生神经动力学",
		Slug:  "live-mind",
		Mode:  ModeWild,
	})
	if err != nil {
		t.Fatalf("AddGoal: %v", err)
	}
	v := st.ViewForGoal(g)

	// 1. Mechanism required for non-dead clue
	if _, err := st.AddClue(AddClueOptions{
		GoalIDs: []string{g.ID},
		Source:  "https://arxiv.org/abs/2612.16764v1",
		Title:   "Memory Formation in Adaptive Mechanical Networks",
	}); err == nil {
		t.Fatal("expected error when adding open clue without mechanism")
	}

	// 2. Add seed clue
	c1, err := st.AddClue(AddClueOptions{
		GoalIDs:   []string{g.ID},
		Source:    "https://arxiv.org/abs/2612.16764v1",
		Title:     "Memory Formation in Adaptive Mechanical Networks",
		Year:      2026,
		Field:     "q-bio.NC",
		Mechanism: "非线性双稳态机械神经元通过忆阻突触多稳态势能面自发形成正交记忆流形",
		By:        "scout-cat",
	})
	if err != nil {
		t.Fatalf("AddClue c1: %v", err)
	}
	if c1.ID != "C1" || c1.Source != "arxiv:2612.16764" || c1.Status != ClueOpen {
		t.Fatalf("unexpected c1: %+v", c1)
	}

	// 3. Deduplication across different representations of the same arXiv paper
	if _, err := st.AddClue(AddClueOptions{
		Source:    "10.48550/arXiv.2612.16764",
		Title:     "Duplicate paper",
		Mechanism: "dup",
	}); err == nil || !strings.Contains(err.Error(), "C1") {
		t.Fatalf("expected duplicate error mentioning C1, got %v", err)
	}

	// 4. Citation walk child clue ("paper of a paper")
	c2, err := st.AddClue(AddClueOptions{
		GoalIDs:   []string{g.ID},
		Source:    "10.1038/nn.1234",
		Title:     "Synaptic Consolidation Cascade",
		Year:      2005,
		Field:     "Neuroscience",
		Mechanism: "级联隐藏状态实现幂律慢遗忘而无需显式任务边界",
		FromClue:  c1.ID,
		Relation:  "refs",
	})
	if err != nil {
		t.Fatalf("AddClue c2: %v", err)
	}
	if c2.FromClue != "C1" || c2.Relation != ClueRelRef {
		t.Fatalf("unexpected c2 lineage: %+v", c2)
	}
	if kids := st.ChildCluesOf("C1"); len(kids) != 1 || kids[0].ID != "C2" {
		t.Fatalf("ChildCluesOf(C1) = %+v", kids)
	}

	// 5. Dead clue for dedup (no mechanism needed, reason required)
	c3, err := st.AddClue(AddClueOptions{
		Source: "2501.99999",
		Title:  "Yet Another Attention Wrapper",
		Dead:   true,
		Note:   "纯调参换皮，无新动力学",
	})
	if err != nil {
		t.Fatalf("AddClue dead c3: %v", err)
	}
	if c3.Status != ClueDead {
		t.Fatalf("expected dead status, got %s", c3.Status)
	}

	// Reject referencing dead clue in route
	if _, err := v.AddRoute(AddRouteOptions{
		Title:     "Bad Route",
		Novelty:   "new dyn",
		Taboo:     "no adam",
		Clues:     "C3",
		Candidate: true,
	}); err == nil {
		t.Fatal("expected error referencing dead clue C3")
	}

	// 6. Add 3 consecutive internal wild routes without clues -> triggers external-entropy hint
	for i := 1; i <= DefaultMaxInternalStreak; i++ {
		if _, err := v.AddRoute(AddRouteOptions{
			Title:     "Internal Species",
			Family:    "internal-fam-" + string(rune('0'+i)),
			Novelty:   "pure internal idea",
			Taboo:     "no backprop",
			Candidate: true,
		}); err != nil {
			t.Fatalf("AddRoute internal #%d: %v", i, err)
		}
	}
	if got := v.WildInternalStreak(); got != DefaultMaxInternalStreak {
		t.Fatalf("WildInternalStreak = %d, want %d", got, DefaultMaxInternalStreak)
	}
	hints := strings.Join(v.BudgetHints(), "\n")
	if !strings.Contains(hints, "外部熵源提醒") {
		t.Fatalf("expected 外部熵源提醒 in wild hints, got:\n%s", hints)
	}

	// 7. Add a wild route anchored on C2 -> resets streak & marks C2 as used
	r4, err := v.AddRoute(AddRouteOptions{
		Title:     "Cascade Mechanical Synapse",
		Family:    "mech-cascade",
		Novelty:   "双稳态势能面耦合幂律级联突触",
		Taboo:     "禁用外层优化器",
		Clues:     "C2",
		Candidate: true,
	})
	if err != nil {
		t.Fatalf("AddRoute with clue C2: %v", err)
	}
	if len(r4.Clues) != 1 || r4.Clues[0] != "C2" {
		t.Fatalf("unexpected r4.Clues: %+v", r4.Clues)
	}
	if c2.Status != ClueUsed {
		t.Fatalf("expected C2 to auto-transition to used, got %s", c2.Status)
	}
	if got := v.WildInternalStreak(); got != 0 {
		t.Fatalf("WildInternalStreak after clue-backed route = %d, want 0", got)
	}

	// PickWildClue should now pick only remaining open clue C1
	picked := v.PickWildClue()
	if picked == nil || picked.ID != "C1" {
		t.Fatalf("PickWildClue = %+v, want C1", picked)
	}

	// Search should match Clue by mechanism/source
	hits := st.Search("忆阻突触")
	foundC1 := false
	for _, h := range hits {
		if h.Kind == "clue" && h.ID == "C1" {
			foundC1 = true
		}
	}
	if !foundC1 {
		t.Fatalf("expected Search to find clue C1, got %+v", hits)
	}
}

func TestMergeGoalMigratesClues(t *testing.T) {
	st := NewStore()
	g1, _ := st.AddGoal(AddGoalOptions{Title: "Old Goal", Slug: "old"})
	g2, _ := st.AddGoal(AddGoalOptions{Title: "Main Goal", Slug: "main"})

	c1, err := st.AddClue(AddClueOptions{
		GoalIDs:   []string{g1.ID},
		Source:    "arxiv:2501.00663",
		Title:     "Titans",
		Mechanism: "test-time memory",
	})
	if err != nil {
		t.Fatalf("AddClue: %v", err)
	}
	res, err := st.MergeGoal(g1.ID, g2.ID, MergeGoalOptions{})
	if err != nil {
		t.Fatalf("MergeGoal: %v", err)
	}
	if res.MovedClues != 1 {
		t.Fatalf("MovedClues = %d, want 1", res.MovedClues)
	}
	if len(c1.GoalIDs) != 1 || c1.GoalIDs[0] != g2.ID {
		t.Fatalf("c1.GoalIDs after merge = %+v, want [%s]", c1.GoalIDs, g2.ID)
	}
}
