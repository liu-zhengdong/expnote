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

	// Prove D1 without verification is blocked (ExitGate), then passes after --by human sign-off.
	code, _, _ = runCLI(t, storePath, "delta", "D1", "--prove", "--key", "ALPHA-ROT", "--domain", "backbone", "--beats", "Gated DeltaNet")
	if code != ExitGate {
		t.Fatalf("expected ExitGate for unverified delta --prove, got %d", code)
	}
	code, out, errOut = runCLI(t, storePath, "delta", "D1", "--prove", "--key", "ALPHA-ROT", "--domain", "backbone", "--beats", "Gated DeltaNet", "--by", "human")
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
	if code, _, errOut := runCLI(t, storePath, "-g", "p3", "route", "复数振子场", "--family", "oscillator-field", "--novelty", "阻尼振子相位编码", "--taboo", "禁用外层AdamW"); code != ExitOK {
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

func TestCLIMultiTopicConcurrentWildWorkflow(t *testing.T) {
	tmp := t.TempDir()
	storePath := filepath.Join(tmp, "store.json")

	if code, _, errOut := runCLI(t, storePath, "goal", "add", "原生神经计算", "--slug", "live-mind"); code != ExitOK {
		t.Fatalf("goal add failed (%d): %s", code, errOut)
	}
	// Seed one conventional historical baseline before switching to wild mode.
	if code, _, errOut := runCLI(t, storePath, "-g", "live-mind", "route", "常规历史基线", "--e2e", "e2e"); code != ExitOK {
		t.Fatalf("conventional baseline route failed (%d): %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, storePath, "decide", "R1", "freeze", "--lesson", "CONVENTIONAL_BASELINE_LESSON_SHOULD_FOLD_IN_WILD"); code != ExitOK {
		t.Fatalf("freeze conventional baseline failed (%d): %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, storePath, "-g", "live-mind", "mode", "wild"); code != ExitOK {
		t.Fatalf("mode wild failed (%d): %s", code, errOut)
	}

	// 1. Ideation session: `idea` in WILD mode must still satisfy --novelty and --taboo.
	if code, _, _ := runCLI(t, storePath, "-g", "live-mind", "idea", "廉价乐高", "--by", "宪宪"); code != ExitGate {
		t.Fatalf("expected ExitGate for Lego idea in wild mode, got %d", code)
	}

	// Valid ideas via EXPNOTE_ACTOR and --by land in [IDEA POOL].
	t.Setenv("EXPNOTE_ACTOR", "宪宪")
	code, out, errOut := runCLI(t, storePath, "-g", "live-mind", "idea", "耗散晶格场",
		"--family", "dissipative-lattice", "--novelty", "局部负自由能耗散晶格沉淀慢吸引子", "--taboo", "禁用外层AdamW优化器")
	if code != ExitOK || !strings.Contains(out, "[IDEA POOL (待验点子池 | 1)]") || !strings.Contains(out, "提出:宪宪") {
		t.Fatalf("idea R2 failed (%d): out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, storePath, "-g", "live-mind", "idea", "相位干涉谐波网",
		"--family", "harmonic-wave", "--novelty", "复数振子谐波干涉编码记忆", "--taboo", "禁用实数静态权重矩阵", "--by", "斑斑")
	if code != ExitOK || !strings.Contains(out, "[IDEA POOL (待验点子池 | 2)]") || !strings.Contains(out, "提出:斑斑") {
		t.Fatalf("idea R3 failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 2. Experiment worker 1 claims R2 -> moves to [IN FLIGHT].
	code, out, errOut = runCLI(t, storePath, "claim", "R2", "--by", "斑斑-exp1", "--note", "S档2轮验活")
	if code != ExitOK || !strings.Contains(out, "[IN FLIGHT (并行推进中 | 1)]") || !strings.Contains(out, "👷 斑斑-exp1") {
		t.Fatalf("claim R2 failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 3. Experiment worker 2 tries to claim R2 -> blocked with ExitGate (ALREADY_CLAIMED), then claims R3.
	if code, _, errOut := runCLI(t, storePath, "claim", "R2", "--by", "砚砚-exp2"); code != ExitGate || !strings.Contains(errOut, "并发认领冲突") {
		t.Fatalf("expected ALREADY_CLAIMED conflict for R2, got code=%d err=%s", code, errOut)
	}
	if code, out, errOut := runCLI(t, storePath, "claim", "R3", "--by", "砚砚-exp2", "--note", "并行跑R3"); code != ExitOK || !strings.Contains(out, "[IN FLIGHT (并行推进中 | 2)]") {
		t.Fatalf("claim R3 failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 4. Skeptic (codex) logs a run on R2 without being blocked, receiving a soft claim notice.
	code, out, errOut = runCLI(t, storePath, "log", "R2", "首轮S档验活无泄漏", "--effect", "support", "--cost", "S", "--by", "codex")
	if code != ExitOK || !strings.Contains(out, "当前认领人为 斑斑-exp1") {
		t.Fatalf("skeptic log on R2 failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 5. R2 hits 2-run wild cap (ExitGate), but R3 and new ideas remain unblocked!
	if code, _, _ := runCLI(t, storePath, "log", "R2", "第2轮S档见反常识相变", "--effect", "support", "--cost", "S", "--by", "斑斑-exp1"); code != ExitGate {
		t.Fatalf("expected R2 2nd run to trigger wild cap ExitGate, got %d", code)
	}
	if code, _, errOut := runCLI(t, storePath, "log", "R3", "R3并行首轮活学成功", "--effect", "support", "--cost", "S", "--by", "砚砚-exp2"); code != ExitOK {
		t.Fatalf("R3 log should not be blocked by R2 cap (%d): %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, storePath, "-g", "live-mind", "idea", "第三物种", "--family", "niche-game", "--novelty", "生态位竞争", "--taboo", "禁用全局softmax", "--by", "宪宪"); code != ExitOK {
		t.Fatalf("new idea should not be blocked by R2 cap (%d): %s", code, errOut)
	}

	// 6. Freeze R2 with a long lesson -> verify overview puts IN FLIGHT & IDEA POOL above specimens,
	// wild specimens (🧬 R2) appear before conventional baselines (⛨ R1) whose lesson folds to single line,
	// while `--all` and `show R2` preserve full text.
	longTail := "UNIQUE_FULL_LESSON_TAIL_MARKER_2026"
	longLesson := strings.Repeat("奇异信号实测细节记录与物理相变分析说明，", 10) + longTail
	if code, _, errOut := runCLI(t, storePath, "decide", "R2", "freeze", "--lesson", longLesson, "--by", "斑斑-exp1"); code != ExitOK {
		t.Fatalf("freeze R2 failed (%d): %s", code, errOut)
	}

	code, overview, errOut := runCLI(t, storePath, "-g", "live-mind", "status")
	if code != ExitOK {
		t.Fatalf("status failed (%d): %s", code, errOut)
	}
	idxInFlight := strings.Index(overview, "[IN FLIGHT")
	idxIdeaPool := strings.Index(overview, "[IDEA POOL")
	idxSpecimens := strings.Index(overview, "[SPECIMENS & BASELINES")
	idxWildSpecimen := strings.Index(overview, "🧬 R2")
	idxConventional := strings.Index(overview, "⛨ R1")
	if idxInFlight < 0 || idxIdeaPool < 0 || idxSpecimens < 0 || !(idxInFlight < idxIdeaPool && idxIdeaPool < idxSpecimens) {
		t.Fatalf("expected [IN FLIGHT] < [IDEA POOL] < [SPECIMENS & BASELINES], got:\n%s", overview)
	}
	if idxWildSpecimen < 0 || idxConventional < 0 || !(idxWildSpecimen < idxConventional) {
		t.Fatalf("expected wild specimen 🧬 R2 before conventional baseline ⛨ R1, got:\n%s", overview)
	}
	if strings.Contains(overview, "CONVENTIONAL_BASELINE_LESSON_SHOULD_FOLD_IN_WILD") {
		t.Fatalf("expected conventional baseline lesson to fold to single line in WILD default view, got:\n%s", overview)
	}
	if strings.Contains(overview, longTail) {
		t.Fatalf("expected default overview to truncate very long historical lesson, got:\n%s", overview)
	}

	code, fullOverview, _ := runCLI(t, storePath, "-g", "live-mind", "status", "--all")
	if code != ExitOK || !strings.Contains(fullOverview, longTail) || !strings.Contains(fullOverview, "CONVENTIONAL_BASELINE_LESSON_SHOULD_FOLD_IN_WILD") {
		t.Fatalf("expected status --all to show full lessons for both specimens and baselines, got:\n%s", fullOverview)
	}
	code, detail, _ := runCLI(t, storePath, "show", "R2")
	if code != ExitOK || !strings.Contains(detail, longTail) || !strings.Contains(detail, "by:codex") {
		t.Fatalf("expected show R2 to preserve full lesson and run actor, got:\n%s", detail)
	}
}
