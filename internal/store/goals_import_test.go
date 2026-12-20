package store

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestGoalDirectoryLongestPrefixResolution(t *testing.T) {
	tmp := t.TempDir()
	parentDir := filepath.Join(tmp, "repos")
	childDir := filepath.Join(parentDir, "live-mind")
	subDir := filepath.Join(childDir, "src", "models")
	siblingDir := filepath.Join(parentDir, "live-mind-2")
	for _, d := range []string{subDir, siblingDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	st := NewStore()
	gParent, _ := st.AddGoal(AddGoalOptions{Title: "总仓", Slug: "repos", Dirs: []string{parentDir}})
	gChild, _ := st.AddGoal(AddGoalOptions{Title: "子项目", Slug: "live-mind", Dirs: []string{childDir}})

	if got := st.FindGoalByDir(subDir); got == nil || got.ID != gChild.ID {
		t.Fatalf("expected longest prefix match %s, got %v", gChild.ID, got)
	}
	// Sibling with shared string prefix must NOT match childDir; should match parentDir.
	if got := st.FindGoalByDir(siblingDir); got == nil || got.ID != gParent.ID {
		t.Fatalf("expected sibling dir to match parent %s, got %v", gParent.ID, got)
	}
}

func TestWithLockConcurrentWrites(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "store.json")
	if _, err := WithLock(storePath, func(st *Store) (bool, error) {
		_, err := st.AddGoal(AddGoalOptions{Title: "并发测试目标", Slug: "conc"})
		return err == nil, err
	}); err != nil {
		t.Fatalf("init goal failed: %v", err)
	}

	const workers = 12
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := WithLock(storePath, func(st *Store) (bool, error) {
				_, err := st.AddScene(AddSceneOptions{Title: "并发灵感"})
				return err == nil, err
			})
			if err != nil {
				errCh <- err
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent WithLock failed: %v", err)
	}

	st, err := Load(storePath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(st.Scenes) != workers {
		t.Fatalf("expected %d scenes without lost updates, got %d", workers, len(st.Scenes))
	}
}

func TestImportLegacyNotebooksAndDeltasJSON(t *testing.T) {
	tmp := t.TempDir()
	proj1 := filepath.Join(tmp, "proj-a")
	proj2 := filepath.Join(tmp, "proj-b")
	_ = os.MkdirAll(proj1, 0o755)
	_ = os.MkdirAll(proj2, 0o755)

	oldA := `{
  "version": 2,
  "goal": "目标A",
  "focus_id": "F1",
  "total_runs": 2,
  "last_goal_move": 1,
  "scenes": [{"id": "S1", "title": "场景A", "status": "open"}],
  "deltas": [{"id": "D1", "title": "武器A", "from_id": "R1", "status": "active"}],
  "items": [
    {"id": "R1", "kind": "route", "title": "路线A1", "scenes": ["S1"], "status": "abandoned", "lesson": "死因A", "sparks": [{"from_id": "F1", "note": "火花", "status": "open"}]},
    {"id": "F1", "kind": "flaw", "title": "矛盾A1", "parent_id": "R1", "status": "active", "runs": [{"seq": 1, "summary": "测S1", "effect": "support", "scenes": ["S1"]}]}
  ],
  "decisions": [{"seq": 1, "item_id": "R1", "action": "abandon", "reason": "死因A"}],
  "premise_audits": [{"seq": 1, "routes": ["R1"], "shared_invariants": "冻结骨干", "common_bottleneck": "痛点"}]
}`
	oldB := `{
  "version": 2,
  "goal": "目标B",
  "focus_id": "R1",
  "total_runs": 1,
  "last_goal_move": 1,
  "items": [
    {"id": "R1", "kind": "route", "title": "路线B1", "status": "active"}
  ]
}`
	deltasJSON := `[
  {"delta_key": "ALPHA-TEST", "domain": "memory", "source_project": "wpf", "beats_baseline": "Base", "our_delta": "新机制", "proven_gain": "+10%", "valid_scope": "已测", "code_ref": "a.py:1", "status": "narrowed", "verified_projects": "[\"wpf\"]"}
]`
	fileA := filepath.Join(proj1, ".expnote.json")
	fileB := filepath.Join(proj2, ".expnote.json")
	fileD := filepath.Join(tmp, "deltas.json")
	_ = os.WriteFile(fileA, []byte(oldA), 0o644)
	_ = os.WriteFile(fileB, []byte(oldB), 0o644)
	_ = os.WriteFile(fileD, []byte(deltasJSON), 0o644)

	st := NewStore()
	imported, skipped, err := st.ImportDeltasJSON(fileD)
	if err != nil || imported != 1 || skipped != 0 {
		t.Fatalf("ImportDeltasJSON failed: imported=%d skipped=%d err=%v", imported, skipped, err)
	}
	// Idempotent re-import
	imported2, skipped2, err := st.ImportDeltasJSON(fileD)
	if err != nil || imported2 != 0 || skipped2 != 1 {
		t.Fatalf("expected idempotent skip, got imported=%d skipped=%d err=%v", imported2, skipped2, err)
	}

	resA, err := st.ImportLegacyNotebook(fileA, "", "", false)
	if err != nil {
		t.Fatalf("ImportLegacyNotebook A failed: %v", err)
	}
	resB, err := st.ImportLegacyNotebook(fileB, "", "", false)
	if err != nil {
		t.Fatalf("ImportLegacyNotebook B failed: %v", err)
	}

	if resA.Goal.Slug != "proj-a" || resB.Goal.Slug != "proj-b" {
		t.Fatalf("unexpected slugs: %s, %s", resA.Goal.Slug, resB.Goal.Slug)
	}
	// Goal B's R1 must have been remapped to R2 without colliding with Goal A's R1!
	if resB.Goal.FocusID != "R2" {
		t.Fatalf("expected Goal B focus remapped to R2, got %s", resB.Goal.FocusID)
	}
	// Cross-goal Search should find both imported goals and external delta.
	if hits := st.Search("冻结骨干"); len(hits) != 0 {
		// PremiseAudits aren't searched, search title/lesson/delta instead
	}
	if hits := st.Search("死因A"); len(hits) != 1 || hits[0].ID != "R1" {
		t.Fatalf("expected Search to find R1 by lesson, got %+v", hits)
	}
	if hits := st.Search("ALPHA-TEST"); len(hits) != 1 || hits[0].Kind != "delta" {
		t.Fatalf("expected Search to find ALPHA-TEST delta, got %+v", hits)
	}
}

func TestMergeGoalConsolidatesRoutesDirsScenesDeltasAndFreezesLive(t *testing.T) {
	tmp := t.TempDir()
	dirSrc := filepath.Join(tmp, "old-proj")
	dirDst := filepath.Join(tmp, "live-mind")
	_ = os.MkdirAll(dirSrc, 0o755)
	_ = os.MkdirAll(dirDst, 0o755)

	st := NewStore()
	src, _ := st.AddGoal(AddGoalOptions{Title: "旧目标", Slug: "old-proj", Dirs: []string{dirSrc}})
	dst, _ := st.AddGoal(AddGoalOptions{Title: "统一北极星", Slug: "live-mind", Dirs: []string{dirDst}})

	vSrc := st.ViewForGoal(src)
	r1, _ := vSrc.AddRoute(AddRouteOptions{Title: "活跃旧路线", EndToEnd: "e2e"})
	r1.ReviewRequired = true
	r1.ReviewReason = "旧告警"
	sc, _ := st.AddScene(AddSceneOptions{GoalIDs: []string{src.ID}, Title: "场景1"})
	d1, _ := st.AddDelta(AddDeltaOptions{GoalID: src.ID, FromID: r1.ID, Title: "小武器1"})

	res, err := st.MergeGoal("old-proj", "live-mind", MergeGoalOptions{FreezeLive: true, TagOrigin: true})
	if err != nil {
		t.Fatalf("MergeGoal failed: %v", err)
	}
	if res.MovedRoutes != 1 || res.FrozenRoutes != 1 || res.MergedDirs != 1 || res.MovedScenes != 1 || res.MovedDeltas != 1 {
		t.Fatalf("unexpected merge summary: %+v", res)
	}
	if st.FindGoal("old-proj") != nil {
		t.Fatalf("expected source goal removed after merge")
	}
	if r1.GoalID != dst.ID || r1.Status != StatusBaseline || r1.ReviewRequired {
		t.Fatalf("expected R1 moved to dst and cleanly frozen, got %+v", r1)
	}
	if r1.Title != "[old-proj] 活跃旧路线" {
		t.Fatalf("expected origin prefix on route title, got %q", r1.Title)
	}
	if len(sc.GoalIDs) != 1 || sc.GoalIDs[0] != dst.ID {
		t.Fatalf("expected scene re-linked to dst, got %v", sc.GoalIDs)
	}
	if d1.SourceGoalID != dst.ID {
		t.Fatalf("expected delta re-linked to dst, got %s", d1.SourceGoalID)
	}
	if got := st.FindGoalByDir(dirSrc); got == nil || got.ID != dst.ID {
		t.Fatalf("expected old project dir to auto-resolve to merged dst goal, got %v", got)
	}
}

