package store

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func createTestProvenDeltasDB(t *testing.T) string {
	t.Helper()
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}
	dbPath := filepath.Join(t.TempDir(), "workspace.db")
	schema := `CREATE TABLE proven_deltas (
  delta_key TEXT PRIMARY KEY NOT NULL,
  domain TEXT NOT NULL,
  source_project TEXT NOT NULL,
  beats_baseline TEXT NOT NULL,
  our_delta TEXT NOT NULL,
  proven_gain TEXT NOT NULL,
  valid_scope TEXT NOT NULL,
  code_ref TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','narrowed','retired')),
  verified_projects TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(verified_projects)),
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);`
	cmd := exec.Command(sqliteBin, dbPath)
	cmd.Stdin = strings.NewReader(schema)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to create test sqlite db: %v (%s)", err, string(out))
	}
	return dbPath
}

func TestDeltaSalvageReuseHintsAndPromote(t *testing.T) {
	nb, err := NewNotebook(InitOptions{Goal: "动态现实感知与持续学习模型"})
	if err != nil {
		t.Fatalf("NewNotebook failed: %v", err)
	}

	r1, err := nb.AddRoute(AddRouteOptions{
		Title:    "外挂检索 + 衰减置信度原型",
		EndToEnd: "动态事实漂移重查率",
	})
	if err != nil {
		t.Fatalf("AddRoute R1 failed: %v", err)
	}

	// Salvage a positive weapon D1 from R1, then abandon R1.
	d1, err := nb.AddDelta(AddDeltaOptions{
		Title:   "熵驱动不确定性衰减门",
		FromID:  r1.ID,
		Gain:    "在动态事实流上自动触发重查，过时幻觉降 72%",
		Scope:   "单流事实验证已测，多跳推理待验",
		CodeRef: "src/memory/decay_gate.py:42",
	})
	if err != nil {
		t.Fatalf("AddDelta D1 failed: %v", err)
	}
	if d1.ID != "D1" || d1.Status != DeltaActive {
		t.Fatalf("unexpected D1: %+v", d1)
	}

	// While R1 is still live, D1 comes from live R1 so no "unreused" nag yet.
	if len(nb.UnreusedActiveDeltas()) != 0 {
		t.Fatalf("expected 0 unreused deltas while source route R1 is live")
	}

	// Abandon R1 -> D1 stays alive as salvaged positive weapon and triggers gentle reuse hint!
	if _, err := nb.Decide(DecideOptions{
		ItemID: r1.ID,
		Action: DecisionAbandon,
		Lesson: "外挂检索整体架构太重，无法端到端泛化",
	}); err != nil {
		t.Fatalf("abandon R1 failed: %v", err)
	}
	if len(nb.UnreusedActiveDeltas()) != 1 || nb.UnreusedActiveDeltas()[0].ID != "D1" {
		t.Fatalf("expected D1 in UnreusedActiveDeltas after R1 abandoned, got %+v", nb.UnreusedActiveDeltas())
	}
	foundReuseHint := false
	for _, h := range nb.BudgetHints() {
		if strings.Contains(h, "正向武器待复用") && strings.Contains(h, "D1") {
			foundReuseHint = true
		}
	}
	if !foundReuseHint {
		t.Fatalf("expected unreused delta hint, got: %v", nb.BudgetHints())
	}

	// R2 reuses D1 via `--deltas D1` -> usage tracks R2 and unreused hint clears.
	r2, err := nb.AddRoute(AddRouteOptions{
		Title:    "端到端可塑神经记忆场",
		Solves:   "去掉 R1 外挂检索依赖",
		EndToEnd: "动态现实流长程重查与无损更新",
		Deltas:   "d1, D1",
	})
	if err != nil {
		t.Fatalf("AddRoute R2 with --deltas failed: %v", err)
	}
	if len(r2.UsesDeltas) != 1 || r2.UsesDeltas[0] != "D1" {
		t.Fatalf("expected R2.UsesDeltas=[D1], got %v", r2.UsesDeltas)
	}
	usage := nb.UsageForDelta("D1")
	if len(usage.LiveRoutes) != 1 || usage.LiveRoutes[0] != "R2" {
		t.Fatalf("expected LiveRoutes=[R2], got %+v", usage)
	}
	if len(nb.UnreusedActiveDeltas()) != 0 {
		t.Fatalf("expected 0 unreused deltas once R2 reuses D1")
	}

	// Retire & reopen D2.
	d2, err := nb.AddDelta(AddDeltaOptions{Title: "临时梯度裁剪技巧"})
	if err != nil {
		t.Fatalf("AddDelta D2 failed: %v", err)
	}
	if _, err := nb.RetireDelta(d2.ID, "被 RMSNorm 替代"); err != nil {
		t.Fatalf("RetireDelta failed: %v", err)
	}
	if _, err := nb.ParseDeltaIDs("D2"); err == nil {
		t.Fatalf("expected error linking retired delta D2")
	}
	if _, err := nb.ReopenDelta(d2.ID); err != nil {
		t.Fatalf("ReopenDelta failed: %v", err)
	}

	// Promote D1 to test SQLite proven_deltas DB.
	dbPath := createTestProvenDeltasDB(t)

	// Missing --beats must fail cleanly.
	if _, _, err := nb.PromoteDelta(PromoteDeltaOptions{
		DeltaID:  "D1",
		DeltaKey: "ALPHA-ENTROPY-DECAY",
		Domain:   "streaming-memory",
		DBPath:   dbPath,
	}); err == nil || !strings.Contains(err.Error(), "--beats") {
		t.Fatalf("expected missing --beats error, got: %v", err)
	}

	// Full promote succeeds, handles SQL quotes safely, and passes read-back verification.
	promoted, pd, err := nb.PromoteDelta(PromoteDeltaOptions{
		DeltaID:       "D1",
		DeltaKey:      "ALPHA-ENTROPY-DECAY",
		Domain:        "streaming-memory",
		SourceProject: "live-mind",
		BeatsBaseline: "Standard RAG + Static EMA (don't decay)",
		DBPath:        dbPath,
	})
	if err != nil {
		t.Fatalf("PromoteDelta failed: %v", err)
	}
	if promoted.Status != DeltaPromoted || promoted.PromotedKey != "ALPHA-ENTROPY-DECAY" {
		t.Fatalf("unexpected promoted local delta: %+v", promoted)
	}
	if pd.DeltaKey != "ALPHA-ENTROPY-DECAY" || !strings.Contains(pd.BeatsBaseline, "don't decay") {
		t.Fatalf("unexpected read-back ProvenDelta: %+v", pd)
	}

	// LoadProvenDeltas immediately sees the newly promoted delta!
	loadedDeltas := LoadProvenDeltas(dbPath)
	if len(loadedDeltas) != 1 || loadedDeltas[0].DeltaKey != "ALPHA-ENTROPY-DECAY" {
		t.Fatalf("expected LoadProvenDeltas to return promoted delta, got: %+v", loadedDeltas)
	}

	// Duplicate promote on same local delta is rejected.
	if _, _, err := nb.PromoteDelta(PromoteDeltaOptions{
		DeltaID:       "D1",
		DeltaKey:      "ALPHA-ENTROPY-DECAY-2",
		Domain:        "streaming-memory",
		BeatsBaseline: "foo",
		DBPath:        dbPath,
	}); err == nil {
		t.Fatalf("expected error re-promoting already promoted delta")
	}

	// Save & load round-trip preserves Deltas and NextDSeq.
	nbPath := filepath.Join(t.TempDir(), DefaultFileName)
	if err := Save(nbPath, nb); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	reloaded, err := Load(nbPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if reloaded.NextDSeq != 2 || len(reloaded.Deltas) != 2 || reloaded.FindDelta("D1").Status != DeltaPromoted {
		t.Fatalf("round-trip delta mismatch: %+v", reloaded.Deltas)
	}
}
