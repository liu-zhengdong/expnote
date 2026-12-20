package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, storePath string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	fullArgs := append([]string{"-f", storePath}, args...)
	code := Run(fullArgs, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestCLIGlobalMultiGoalWorkflowAndAnyDirAccess(t *testing.T) {
	tmp := t.TempDir()
	storePath := filepath.Join(tmp, "store.json")
	projA := filepath.Join(tmp, "proj-a")
	projB := filepath.Join(tmp, "proj-b")
	strayDir := filepath.Join(tmp, "desktop-chat")
	for _, d := range []string{projA, projB, strayDir} {
		_ = os.MkdirAll(d, 0o755)
	}

	origWD, _ := os.Getwd()
	defer func() { _ = os.Chdir(origWD) }()

	// 1. Create Goal 1 bound to projA via `init` inside projA.
	_ = os.Chdir(projA)
	if code, out, errOut := runCLI(t, storePath, "init", "持续学习内核", "--slug", "live-mind"); code != ExitOK {
		t.Fatalf("init failed (%d): %s %s", code, out, errOut)
	}

	// 2. Create Goal 2 (pure ideation, no dir) from anywhere.
	_ = os.Chdir(strayDir)
	if code, out, errOut := runCLI(t, storePath, "goal", "add", "跨模态世界模型", "--slug", "world-model"); code != ExitOK {
		t.Fatalf("goal add failed (%d): %s %s", code, out, errOut)
	}

	// 3. In unbound strayDir: bare `expnote` shows Global Dashboard with both goals.
	code, out, errOut := runCLI(t, storePath)
	if code != ExitOK || !strings.Contains(out, "[EXPNOTE GLOBAL]") || !strings.Contains(out, "live-mind") || !strings.Contains(out, "world-model") {
		t.Fatalf("expected global dashboard in strayDir, got code=%d out=%s err=%s", code, out, errOut)
	}

	// 4. Stray inspiration recorded in strayDir without -g -> unassigned global Scene S1!
	code, out, errOut = runCLI(t, storePath, "scene", "遗忘模糊触发重查", "--obs", "人靠模糊自查", "--expect", "旧事实降置信")
	if code != ExitOK || !strings.Contains(out, "全局未归属场景/灵感 S1") {
		t.Fatalf("expected unassigned scene S1, got code=%d out=%s err=%s", code, out, errOut)
	}

	// 5. Add route to Goal 1 from strayDir using -g and referencing S1 (auto-attaches S1 to G1!).
	code, out, errOut = runCLI(t, storePath, "-g", "live-mind", "route", "弹性慢快权重", "--scenes", "S1", "--e2e", "流式交互评测")
	if code != ExitOK || !strings.Contains(out, "已立路线 R1") {
		t.Fatalf("route via -g failed (%d): %s %s", code, out, errOut)
	}

	// 6. From strayDir WITHOUT -g, `flaw --under R1` and `log F1` resolve Goal 1 automatically via global ID!
	code, out, errOut = runCLI(t, storePath, "flaw", "长流漂移", "--under", "R1")
	if code != ExitOK || !strings.Contains(out, "已记录矛盾 F1") {
		t.Fatalf("flaw by global ID failed (%d): %s %s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, storePath, "log", "F1", "引入正交保护后漂移归零", "--effect", "support", "--emerges", "S1", "--resolve")
	if code != ExitOK || !strings.Contains(out, "已证实具体场景涌现: S1") {
		t.Fatalf("log by global ID failed (%d): %s %s", code, out, errOut)
	}

	// 7. Inside projA, bare `expnote` auto-detects live-mind!
	_ = os.Chdir(projA)
	code, out, errOut = runCLI(t, storePath)
	if code != ExitOK || !strings.Contains(out, "[GOAL G1·live-mind]") {
		t.Fatalf("expected auto-resolved Goal G1 inside projA, got code=%d out=%s err=%s", code, out, errOut)
	}
	// Inside projA, `--global` overrides to global dashboard.
	code, out, _ = runCLI(t, storePath, "--global")
	if code != ExitOK || !strings.Contains(out, "[EXPNOTE GLOBAL]") {
		t.Fatalf("expected --global override to show global dashboard, got %s", out)
	}
}

func TestCLIDeltaSingleTrackCrossGoalReuseProveAndAlpha(t *testing.T) {
	tmp := t.TempDir()
	storePath := filepath.Join(tmp, "store.json")

	_, _, _ = runCLI(t, storePath, "goal", "add", "目标1", "--slug", "wpf")
	_, _, _ = runCLI(t, storePath, "goal", "add", "目标2", "--slug", "live-mind")
	_, _, _ = runCLI(t, storePath, "-g", "wpf", "route", "R1旧路线", "--e2e", "e2e")
	_, _, _ = runCLI(t, storePath, "decide", "R1", "abandon", "--lesson", "太慢")

	// Salvage D1 from R1 in wpf.
	code, out, errOut := runCLI(t, storePath, "delta", "旋转相移门", "--from", "R1", "--gain", "loss -0.08", "--scope", "从零训练", "--code", "wpf/rot.py:12")
	if code != ExitOK || !strings.Contains(out, "D1") {
		t.Fatalf("delta add failed (%d): %s %s", code, out, errOut)
	}

	// Directly reuse D1 in Goal 2!
	code, out, errOut = runCLI(t, storePath, "-g", "live-mind", "route", "跨目标新路线", "--deltas", "D1", "--e2e", "端到端")
	if code != ExitOK || !strings.Contains(out, "复用武器: D1") {
		t.Fatalf("cross-goal delta reuse failed (%d): %s %s", code, out, errOut)
	}

	// Prove D1 in place (no external DB needed!).
	code, out, errOut = runCLI(t, storePath, "delta", "D1", "--prove", "--key", "ALPHA-ROT", "--domain", "backbone", "--beats", "Gated DeltaNet")
	if code != ExitOK || !strings.Contains(out, "ALPHA-ROT") {
		t.Fatalf("delta --prove failed (%d): %s %s", code, out, errOut)
	}

	// `expnote alpha` reads directly from the unified local store.
	code, out, errOut = runCLI(t, storePath, "alpha", "ALPHA-ROT")
	if code != ExitOK || !strings.Contains(out, "Gated DeltaNet") || !strings.Contains(out, "live-mind") {
		t.Fatalf("alpha failed (%d): %s %s", code, out, errOut)
	}

	// `expnote search` finds across goals, lessons, and deltas.
	code, out, errOut = runCLI(t, storePath, "search", "旋转相移")
	if code != ExitOK || !strings.Contains(out, "[delta] D1") {
		t.Fatalf("search failed (%d): %s %s", code, out, errOut)
	}
}

func TestCLISparkTier3AuditWildAndImport(t *testing.T) {
	tmp := t.TempDir()
	storePath := filepath.Join(tmp, "store.json")

	// 1. Tier-3 paradigm shift + audit + breaks
	_, _, _ = runCLI(t, storePath, "goal", "add", "破框测试", "--slug", "p3", "--max-paradigm-routes", "2")
	_, _, _ = runCLI(t, storePath, "-g", "p3", "route", "路线1", "--e2e", "e2e")
	_, _, _ = runCLI(t, storePath, "decide", "R1", "freeze", "--lesson", "基线1")
	_, _, _ = runCLI(t, storePath, "-g", "p3", "route", "路线2", "--e2e", "e2e")
	_, _, _ = runCLI(t, storePath, "decide", "R2", "abandon", "--lesson", "死路2")

	if code, _, _ := runCLI(t, storePath, "-g", "p3", "route", "路线3"); code != ExitGate {
		t.Fatalf("expected ExitGate before premise audit, got %d", code)
	}
	if code, _, errOut := runCLI(t, storePath, "-g", "p3", "audit", "--invariants", "冻结骨干", "--bottleneck", "迁移负增益", "--by", "codex"); code != ExitOK {
		t.Fatalf("audit failed (%d): %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, storePath, "-g", "p3", "route", "端到端共训", "--breaks", "解冻骨干", "--e2e", "e2e"); code != ExitOK {
		t.Fatalf("paradigm-shift route failed (%d): %s", code, errOut)
	}

	// 2. Wild mode toggle & anti-Lego gate
	if code, _, errOut := runCLI(t, storePath, "-g", "p3", "mode", "wild"); code != ExitOK {
		t.Fatalf("mode wild failed (%d): %s", code, errOut)
	}
	if code, _, _ := runCLI(t, storePath, "-g", "p3", "route", "普通乐高"); code != ExitGate {
		t.Fatalf("expected wild anti-Lego gate, got %d", code)
	}
	if code, _, errOut := runCLI(t, storePath, "-g", "p3", "route", "复数振子场", "--novelty", "阻尼振子相位编码", "--taboo", "禁用外层AdamW"); code != ExitOK {
		t.Fatalf("wild route failed (%d): %s", code, errOut)
	}

	// 3. Import legacy .expnote.json and external deltas JSON
	legacyDir := filepath.Join(tmp, "old-repo")
	_ = os.MkdirAll(legacyDir, 0o755)
	legacyFile := filepath.Join(legacyDir, ".expnote.json")
	_ = os.WriteFile(legacyFile, []byte(`{"version":2,"goal":"历史目标","items":[{"id":"R1","kind":"route","title":"老路线","status":"active"}],"focus_id":"R1"}`), 0o644)
	deltasFile := filepath.Join(tmp, "old-deltas.json")
	_ = os.WriteFile(deltasFile, []byte(`[{"delta_key":"ALPHA-OLD","domain":"mem","source_project":"wpf","beats_baseline":"MLP","our_delta":"旧武器","proven_gain":"+5%","valid_scope":"已测","code_ref":"x.py","status":"narrowed","verified_projects":"[\"wpf\"]"}]`), 0o644)

	if code, out, errOut := runCLI(t, storePath, "import", legacyFile); code != ExitOK || !strings.Contains(out, "old-repo") {
		t.Fatalf("import legacy notebook failed (%d): %s %s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, storePath, "import", "--deltas-json", deltasFile); code != ExitOK || !strings.Contains(out, "已导入实证武器 1 条") {
		t.Fatalf("import deltas json failed (%d): %s %s", code, out, errOut)
	}
	if code, out, _ := runCLI(t, storePath, "show", "ALPHA-OLD"); code != ExitOK || !strings.Contains(out, "旧武器") {
		t.Fatalf("show imported delta failed (%d): %s", code, out)
	}
}
