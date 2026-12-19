package cli

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, file string, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	fullArgs := append([]string{"--file", file}, args...)
	code := Run(fullArgs, &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func TestCLIEndToEndRouteFlawLessonWorkflow(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".expnote.json")

	// 1. init
	code, out, errOut := runCLI(t, file, "init", "具备自主生长与持续学习的世界模型")
	if code != ExitOK {
		t.Fatalf("init failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "[GOAL] 具备自主生长与持续学习的世界模型") {
		t.Fatalf("unexpected init output:\n%s", out)
	}

	// 2. add active route R1 and candidate high-potential route R2 (without --e2e -> prototype badge)
	code, _, errOut = runCLI(t, file, "route", "Transformer + 上下文学习", "--e2e", "直接测陌生任务交互步数")
	if code != ExitOK {
		t.Fatalf("route R1 failed: %s", errOut)
	}
	code, out, errOut = runCLI(t, file, "route", "面向未知查询的可生长压缩架构", "--solves", "绕开权重固化与频率遗忘", "--tag", "potential", "--why", "有精确理论下界", "--candidate")
	if code != ExitOK {
		t.Fatalf("route R2 failed: %s", errOut)
	}
	if !strings.Contains(out, "雏形·未接端到端") {
		t.Fatalf("expected prototype badge when --e2e omitted:\n%s", out)
	}

	// 3. dig 3 levels of flaws under R1
	for _, tc := range []struct{ title, under string }{
		{"推理期权重不可变", "R1"},
		{"外挂检索长程干扰", "F1"},
		{"索引量化损失精度", "F2"},
	} {
		code, _, errOut = runCLI(t, file, "flaw", tc.title, "--under", tc.under)
		if code != ExitOK {
			t.Fatalf("flaw %s failed: %s", tc.title, errOut)
		}
	}

	// 4. 4th level patch blocked with ExitGate (2) + overview
	code, out, errOut = runCLI(t, file, "flaw", "手写量化算子", "--under", "F3")
	if code != ExitGate {
		t.Fatalf("expected ExitGate(2) on depth 4, got %d (stderr=%s)", code, errOut)
	}
	if !strings.Contains(errOut, "门禁拦截") || !strings.Contains(out, "[HIGHLIGHTS]") || !strings.Contains(out, "面向未知查询的可生长压缩架构") {
		t.Fatalf("expected gate error + overview, stdout:\n%s\nstderr:\n%s", out, errOut)
	}

	// 5. 3 stall logs on F3 trigger REVIEW_REQUIRED and STALE_POTENTIAL
	for i := 1; i <= 2; i++ {
		code, _, errOut = runCLI(t, file, "log", "f3", "调参无效", "--effect", "inconclusive")
		if code != ExitOK {
			t.Fatalf("log #%d expected ExitOK, got %d (%s)", i, code, errOut)
		}
	}
	code, out, _ = runCLI(t, file, "log", "F3", "量化仍掉点", "--effect", "refute")
	if code != ExitGate {
		t.Fatalf("3rd stall log expected ExitGate(2), got %d", code)
	}
	if !strings.Contains(out, "REVIEW_REQUIRED") || !strings.Contains(out, "STALE_POTENTIAL") {
		t.Fatalf("expected REVIEW_REQUIRED and STALE_POTENTIAL alerts:\n%s", out)
	}

	// 6. abandon R1 with --lesson -> R1 moves to [EXCLUDED ROUTES & LESSONS] with 3 collapsed flaws
	code, out, errOut = runCLI(t, file, "decide", "R1", "abandon", "--lesson", "推理期权重固化，外挂检索越补越重")
	if code != ExitOK {
		t.Fatalf("abandon R1 failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "[EXCLUDED ROUTES & LESSONS]") || !strings.Contains(out, "含3个矛盾已折叠") || !strings.Contains(out, "推理期权重固化") {
		t.Fatalf("expected collapsed excluded route with lesson:\n%s", out)
	}
	if strings.Contains(out, "外挂检索长程干扰") {
		t.Fatalf("expected collapsed descendants hidden by default:\n%s", out)
	}

	// 7. status --all expands excluded route flaws
	code, out, errOut = runCLI(t, file, "status", "--all")
	if code != ExitOK {
		t.Fatalf("status --all failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "外挂检索长程干扰") || !strings.Contains(out, "索引量化损失精度") {
		t.Fatalf("expected --all to expand collapsed flaws:\n%s", out)
	}

	// 8. show R1 prints full detail
	code, out, errOut = runCLI(t, file, "show", "R1")
	if code != ExitOK {
		t.Fatalf("show R1 failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "死因/教训: 推理期权重固化") || !strings.Contains(out, "[FLAWS (1)]") {
		t.Fatalf("unexpected show R1 output:\n%s", out)
	}

	// 9. tag clear works & status --check is now ExitOK
	code, _, errOut = runCLI(t, file, "tag", "R2", "none")
	if code != ExitOK {
		t.Fatalf("clear tag failed: %s", errOut)
	}
	code, out, errOut = runCLI(t, file, "--check")
	if code != ExitOK {
		t.Fatalf("expected --check ExitOK after abandoning blocked R1, got %d (out=%s err=%s)", code, out, errOut)
	}
	if !strings.Contains(out, "[BUDGET HINT]") || !strings.Contains(out, "phase=") {
		t.Fatalf("expected phase and [BUDGET HINT] in overview:\n%s", out)
	}
}

func TestCLILogCostAndPrototypeWarning(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".expnote.json")
	runCLI(t, file, "init", "预算分层测试")
	runCLI(t, file, "route", "雏形路线")

	code, out, errOut := runCLI(t, file, "log", "R1", "直接跑大实验", "--effect", "inconclusive", "--cost", "L")
	if code != ExitOK {
		t.Fatalf("log --cost L failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "越级预算提醒") || !strings.Contains(out, "1L") {
		t.Fatalf("expected L-tier warning and 1L cost summary:\n%s", out)
	}
}

func TestCLISparkAndFalseSparkDefenseEndToEnd(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".expnote.json")
	runCLI(t, file, "init", "验证跨路火花与假火花防线")
	runCLI(t, file, "route", "旧路线R1", "--e2e", "端到端考题")
	runCLI(t, file, "decide", "R1", "abandon", "--lesson", "空间池化折叠")
	runCLI(t, file, "route", "新路线R2", "--solves", "绕开池化", "--e2e", "端到端考题")
	runCLI(t, file, "flaw", "局部注意力机制", "--under", "R2")

	// 1. Attach spark via `log --sparks R1`
	code, out, errOut := runCLI(t, file, "log", "F1", "局部注意力保住了相对坐标", "--effect", "support", "--sparks", "R1")
	if code != ExitOK {
		t.Fatalf("log --sparks failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "💡 跨路火花 (来自 F1)") || !strings.Contains(out, "跨路火花待验") {
		t.Fatalf("expected open spark and budget hint in overview:\n%s", out)
	}

	// 2. Revive R1 into probation -> flaw under R1 must be blocked with ExitGate (2)
	code, out, errOut = runCLI(t, file, "decide", "R1", "revive", "--from", "F1", "--reason", "测 F1 能否破 R1 空间折叠")
	if code != ExitOK {
		t.Fatalf("revive R1 failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "试用期(剩1轮)") || !strings.Contains(out, "凭 F1 复活") {
		t.Fatalf("expected probation badge and revive provenance:\n%s", out)
	}
	code, _, errOut = runCLI(t, file, "flaw", "先加个正则补丁", "--under", "R1")
	if code != ExitGate || !strings.Contains(errOut, "复活试用期") {
		t.Fatalf("expected ExitGate on flaw during probation, got %d (%s)", code, errOut)
	}

	// 3. Probation run fails (refute) -> ExitGate(2), then abandon dims the spark and blocks re-revive
	code, _, _ = runCLI(t, file, "log", "R1", "换上 F1 后仍折叠", "--effect", "refute", "--cost", "S")
	if code != ExitGate {
		t.Fatalf("expected ExitGate(2) when probation run fails, got %d", code)
	}
	code, out, errOut = runCLI(t, file, "decide", "R1", "abandon", "--lesson", "F1 未解决多图折叠")
	if code != ExitOK {
		t.Fatalf("re-abandon R1 failed (%d): %s", code, errOut)
	}
	if strings.Contains(out, "💡 跨路火花 (来自 F1)") {
		t.Fatalf("expected disproved spark dimmed in overview:\n%s", out)
	}
	// Show R1 preserves disproved scar.
	code, showOut, _ := runCLI(t, file, "show", "R1")
	if code != ExitOK || !strings.Contains(showOut, "[已证伪] 来自 F1") {
		t.Fatalf("expected disproved spark scar in show R1:\n%s", showOut)
	}
	// Re-reviving R1 from F1 is blocked with ExitGate(2).
	code, _, errOut = runCLI(t, file, "decide", "R1", "revive", "--from", "F1", "--reason", "再试一次")
	if code != ExitGate || !strings.Contains(errOut, "禁止用同一来源二次复活") {
		t.Fatalf("expected ExitGate(2) blocking same-source re-revive, got %d (%s)", code, errOut)
	}
}

func TestCLITeamAlphaPushAndAlphaCommand(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not installed")
	}
	dbFile := filepath.Join(t.TempDir(), "commons.db")
	setupSQL := `
CREATE TABLE proven_deltas (
  delta_key TEXT PRIMARY KEY NOT NULL,
  domain TEXT NOT NULL,
  source_project TEXT NOT NULL,
  beats_baseline TEXT NOT NULL,
  our_delta TEXT NOT NULL,
  proven_gain TEXT NOT NULL,
  valid_scope TEXT NOT NULL,
  code_ref TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'active',
  verified_projects TEXT NOT NULL DEFAULT '[]',
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
INSERT INTO proven_deltas (delta_key, domain, source_project, beats_baseline, our_delta, proven_gain, valid_scope, code_ref, status, verified_projects)
VALUES
  ('ALPHA-ELASTIC', 'streaming-memory', 'wpf', '裸 Fast-Weight MLP', 'ElasticMemoryLayer 惊喜写门+对角用量保护', '3 种子 100%', '合成流已证，真实代码流待验', '/tmp/wpf/elastic.py', 'active', '["wpf"]'),
  ('ALPHA-OLD', 'legacy', 'old', '基线', '已淘汰方案', '失效', '已淘汰', '/tmp/old.py', 'retired', '[]');
`
	if out, err := exec.Command("sqlite3", dbFile, setupSQL).CombinedOutput(); err != nil {
		t.Fatalf("setup temp sqlite failed: %v (%s)", err, string(out))
	}
	t.Setenv("EXPNOTE_COMMONS_DB", dbFile)

	file := filepath.Join(t.TempDir(), ".expnote.json")
	// 1. init automatically shows [TEAM ALPHA] (active only, not retired)
	code, out, errOut := runCLI(t, file, "init", "新流式神经网络项目")
	if code != ExitOK {
		t.Fatalf("init failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "[TEAM ALPHA (proven_deltas)]") || !strings.Contains(out, "ALPHA-ELASTIC") || strings.Contains(out, "ALPHA-OLD") {
		t.Fatalf("unexpected TEAM ALPHA output on init:\n%s", out)
	}

	// 2. `expnote alpha` prints full details including code_ref and valid_scope
	code, alphaOut, errOut := runCLI(t, file, "alpha")
	if code != ExitOK {
		t.Fatalf("alpha failed (%d): %s", code, errOut)
	}
	if !strings.Contains(alphaOut, "源码复用入口: /tmp/wpf/elastic.py") || !strings.Contains(alphaOut, "诚实适用边界: 合成流已证") {
		t.Fatalf("unexpected alpha output:\n%s", alphaOut)
	}

	// 3. Once a route reaches 1->10 breakthrough, plain `status` hides [TEAM ALPHA] to stay focused.
	runCLI(t, file, "route", "主攻突破路线", "--e2e", "端到端考题")
	runCLI(t, file, "log", "R1", "端到端首现显著正向增益", "--effect", "support", "--cost", "M")
	code, stOut, _ := runCLI(t, file)
	if code != ExitOK {
		t.Fatalf("status failed: %d", code)
	}
	if strings.Contains(stOut, "[TEAM ALPHA") {
		t.Fatalf("expected [TEAM ALPHA] hidden during 1->10 exploit phase, got:\n%s", stOut)
	}
}

func TestCLIRouteCapFreezeBaselineShowdown(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".expnote.json")
	t.Setenv("EXPNOTE_COMMONS_DB", "off")

	runCLI(t, file, "init", "验证单路线硬封顶与赛马基线", "--max-route-runs", "2")
	runCLI(t, file, "route", "隔离LoRA路由路线", "--e2e", "12域代码流", "--ceiling", "隔离防遗忘但无跨领域表示压缩")
	runCLI(t, file, "flaw", "非代码域串扰", "--under", "R1")

	// Run 1 OK, Run 2 hits cap 2/2 -> ExitGate(2)
	code, _, _ := runCLI(t, file, "log", "R1", "首轮验货", "--effect", "support", "--cost", "S")
	if code != ExitOK {
		t.Fatalf("run 1 expected ExitOK, got %d", code)
	}
	code, _, _ = runCLI(t, file, "log", "F1", "微调0.005 nats", "--effect", "support", "--cost", "S")
	if code != ExitGate {
		t.Fatalf("run 2 hitting max-route-runs=2 expected ExitGate(2), got %d", code)
	}

	// Self-continue blocked with ExitGate(2)
	code, _, errOut := runCLI(t, file, "decide", "R1", "continue", "--budget", "2", "--stop-if", "s", "--reason", "再抠一下小数点")
	if code != ExitGate || !strings.Contains(errOut, "已剥夺自批 continue 续命权") {
		t.Fatalf("expected ROUTE_CAP_NO_CONTINUE ExitGate(2), got %d (%s)", code, errOut)
	}

	// Freeze R1 -> moves to [BASELINES (赛马对照基线)] with collapsed flaw
	code, out, errOut := runCLI(t, file, "decide", "R1", "freeze", "--lesson", "12域记忆+0.29但属隔离LoRA天花板，封存为赛马基线")
	if code != ExitOK {
		t.Fatalf("freeze R1 failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "[BASELINES (赛马对照基线)]") || !strings.Contains(out, "含1个矛盾已折叠") || !strings.Contains(out, "战绩/天花板:") {
		t.Fatalf("expected frozen baseline section in overview:\n%s", out)
	}
}

func TestCLITier3ParadigmShiftAuditAndBreaks(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".expnote.json")
	t.Setenv("EXPNOTE_COMMONS_DB", "off")

	runCLI(t, file, "init", "验证三阶破框审计", "--max-paradigm-routes", "2")
	runCLI(t, file, "route", "旧框路线1", "--e2e", "端到端")
	runCLI(t, file, "decide", "R1", "freeze", "--lesson", "外挂1天花板")
	runCLI(t, file, "route", "旧框路线2", "--e2e", "端到端")
	runCLI(t, file, "decide", "R2", "freeze", "--lesson", "外挂2天花板")

	// Status --check returns ExitGate(2) with PREMISE_AUDIT_REQUIRED.
	code, stOut, _ := runCLI(t, file, "status", "--check")
	if code != ExitGate || !strings.Contains(stOut, "PREMISE_AUDIT_REQUIRED") {
		t.Fatalf("expected PREMISE_AUDIT_REQUIRED ExitGate(2), got %d:\n%s", code, stOut)
	}

	// Route before audit fails with ExitGate(2).
	code, _, errOut := runCLI(t, file, "route", "伪换路R3", "--solves", "小改")
	if code != ExitGate || !strings.Contains(errOut, "物理不变件交集审计") {
		t.Fatalf("expected audit block on route, got %d (%s)", code, errOut)
	}

	// Run audit, then route without --breaks still blocked.
	code, _, errOut = runCLI(t, file, "audit", "--invariants", "全部冻结 base.pt 并外挂末层槽", "--bottleneck", "陌生域加速0/4", "--by", "codex")
	if code != ExitOK {
		t.Fatalf("audit failed (%d): %s", code, errOut)
	}
	code, _, errOut = runCLI(t, file, "route", "伪换路R3", "--solves", "小改")
	if code != ExitGate || !strings.Contains(errOut, "--breaks") {
		t.Fatalf("expected --breaks block after audit, got %d (%s)", code, errOut)
	}

	// Route with --breaks succeeds and renders 破框打破 + 破框首轮痛点撬动尺.
	code, out, errOut := runCLI(t, file, "route", "端到端多层可塑骨干", "--breaks", "抛弃冻结base.pt改为多层内嵌共训", "--solves", "突破外挂天花板", "--e2e", "同数据流同总参外边界赛马")
	if code != ExitOK {
		t.Fatalf("route with --breaks failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "破框打破:") || !strings.Contains(out, "破框首轮痛点撬动尺") {
		t.Fatalf("expected breaks line and bottleneck lever hint:\n%s", out)
	}
}

func TestCLIWildModeWorkflow(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".expnote.json")

	if code, _, errOut := runCLI(t, file, "init", "纯跨学科神经学习动力学探索", "--mode", "wild"); code != ExitOK {
		t.Fatalf("init wild failed (%d): %s", code, errOut)
	}

	// Plain Lego route blocked in wild mode.
	code, _, errOut := runCLI(t, file, "route", "滑窗+DeltaNet+AdamW微调")
	if code != ExitGate || !strings.Contains(errOut, "--novelty") {
		t.Fatalf("expected wild novelty gate, got %d (%s)", code, errOut)
	}

	// Wild route with novelty + taboo + hybrid succeeds and renders wild markers.
	code, out, errOut := runCLI(t, file, "route", "自指反应扩散神经场",
		"--novelty", "短程激活+长程抑制反应扩散自发形成功能斑图，权重自指更新",
		"--taboo", "彻底禁用外层AdamW与softmax注意力",
		"--hybrid", "反应扩散化学+自指计算",
	)
	if code != ExitOK {
		t.Fatalf("wild route failed (%d): %s", code, errOut)
	}
	for _, want := range []string{"mode=WILD", "新物种机制:", "踩碎教条:", "跨物种杂交:", "闪电配额0/2", "WILD PROVOCATION"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in wild output:\n%s", want, out)
		}
	}

	// 2 runs hit lightning cap, freeze renders as specimen with DNA badge.
	if code, _, errOut := runCLI(t, file, "log", "R1", "首轮S档确认真活了，零AdamW不爆炸", "--effect", "support", "--cost", "S", "--quiet"); code != ExitOK {
		t.Fatalf("log 1 failed (%d): %s", code, errOut)
	}
	if code, _, _ := runCLI(t, file, "log", "R1", "次轮确认零优化器抗遗忘奇异信号", "--effect", "support", "--cost", "S", "--quiet"); code != ExitGate {
		t.Fatalf("expected ExitGate on 2nd wild run cap, got %d", code)
	}
	code, out, errOut = runCLI(t, file, "decide", "R1", "freeze", "--lesson", "真活了+零AdamW奇异信号，暂输总分0.18")
	if code != ExitOK {
		t.Fatalf("freeze wild specimen failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "SPECIMENS & BASELINES") || !strings.Contains(out, "🧬 R1") {
		t.Fatalf("expected specimen section and DNA badge:\n%s", out)
	}

	// Switch back to normal via `expnote mode normal`.
	code, out, errOut = runCLI(t, file, "mode", "normal")
	if code != ExitOK {
		t.Fatalf("mode normal failed (%d): %s", code, errOut)
	}
	if strings.Contains(out, "mode=WILD") || !strings.Contains(out, "max_route_runs=4") {
		t.Fatalf("expected normal mode restored:\n%s", out)
	}
}

func TestCLISceneAnchorAndLightTrackingWorkflow(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, ".expnote.json")

	if code, _, errOut := runCLI(t, file, "init", "持续学习与动态世界感知模型"); code != ExitOK {
		t.Fatalf("init failed (%d): %s", code, errOut)
	}

	// 1. Add structured scene S1 and one-liner scene S2.
	code, out, errOut := runCLI(t, file, "scene", "记忆模糊触发动态重查",
		"--obs", "记忆静态而现实动态；人靠遗忘变模糊触发重查，大模型高置信且无时间感不会自查",
		"--expect", "旧事实随时间自然降置信，不确定时主动核验更新",
	)
	if code != ExitOK {
		t.Fatalf("scene add S1 failed (%d): %s", code, errOut)
	}
	for _, want := range []string{"[SCENES (具体场景与现象锚点)]", "○ S1 记忆模糊触发动态重查  [未触及]", "现象:", "期望:"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}

	if code, _, errOut := runCLI(t, file, "scene", "随手记一条观察：同类陌生任务越学越快", "--quiet"); code != ExitOK {
		t.Fatalf("scene add S2 failed (%d): %s", code, errOut)
	}

	// Updating nonexistent S99 must error instead of creating a scene titled "S99".
	if code, _, errOut := runCLI(t, file, "scene", "S99", "--obs", "x"); code != ExitError || !strings.Contains(errOut, "未找到") {
		t.Fatalf("expected ExitError for nonexistent S99, got %d (%s)", code, errOut)
	}

	// Enrich S2 with --expect.
	if code, out, errOut := runCLI(t, file, "scene", "S2", "--expect", "第10个陌生任务步数较第1个下降50%"); code != ExitOK || !strings.Contains(out, "下降50%") {
		t.Fatalf("scene edit S2 failed (%d): %s\n%s", code, errOut, out)
	}

	// 2. Link S1 in route -> S1 shows 探索中: R1, S2 triggers gentle blind-spot hint (and status --check stays ExitOK!).
	code, out, errOut = runCLI(t, file, "route", "时间熵衰减记忆场", "--scenes", "S1", "--e2e", "动态事实漂移自动重查率")
	if code != ExitOK {
		t.Fatalf("route with --scenes failed (%d): %s", code, errOut)
	}
	for _, want := range []string{"◐ S1 记忆模糊触发动态重查  [探索中: R1]", "目标场景: S1", "场景盲区提醒", "S2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in route output:\n%s", want, out)
		}
	}
	if code, _, errOut := runCLI(t, file, "status", "--check"); code != ExitOK {
		t.Fatalf("scene blind spot must not trigger hard gate exit 2, got %d (%s)", code, errOut)
	}

	// 3. Log support with --emerges S1 -> S1 turns into ✓ 已涌现: R1.
	code, out, errOut = runCLI(t, file, "log", "R1", "时间间隔拉长后旧事实自动降置信并触发重查", "--effect", "support", "--cost", "M", "--emerges", "S1")
	if code != ExitOK {
		t.Fatalf("log with --emerges failed (%d): %s", code, errOut)
	}
	for _, want := range []string{"✓ 已证实具体场景涌现: S1", "✓ S1 记忆模糊触发动态重查  [已涌现: R1]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in log output:\n%s", want, out)
		}
	}

	// 4. `expnote show S1` displays full observation, evidence, coverage, and linked runs.
	code, out, errOut = runCLI(t, file, "show", "S1")
	if code != ExitOK {
		t.Fatalf("show S1 failed (%d): %s", code, errOut)
	}
	for _, want := range []string{"S1 [具体场景/现象锚点]", "观察现象:", "验证节点: R1", "[COVERAGE]", "在研/活跃路线: R1", "[LINKED RUNS (1)]", "+emerged"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in show S1 output:\n%s", want, out)
		}
	}

	// 5. Retire S2 hides it from default overview, visible with `--all` and `scene --all`.
	code, _, errOut = runCLI(t, file, "scene", "S2", "--retire", "暂移至二期验证")
	if code != ExitOK {
		t.Fatalf("retire S2 failed (%d): %s", code, errOut)
	}
	code, out, errOut = runCLI(t, file, "status")
	if code != ExitOK {
		t.Fatalf("status after retire failed (%d): %s", code, errOut)
	}
	if strings.Contains(out, "S2") {
		t.Fatalf("expected retired S2 hidden in default overview:\n%s", out)
	}
	code, out, errOut = runCLI(t, file, "status", "--all")
	if code != ExitOK || !strings.Contains(out, "× S2") || !strings.Contains(out, "暂移至二期验证") {
		t.Fatalf("expected retired S2 in `status --all`, got (%d): %s\n%s", code, errOut, out)
	}
	code, out, errOut = runCLI(t, file, "scene", "--all")
	if code != ExitOK || !strings.Contains(out, "× S2") || !strings.Contains(out, "暂移至二期验证") {
		t.Fatalf("expected retired S2 in `scene --all`, got (%d): %s\n%s", code, errOut, out)
	}
}

func TestCLIDeltaSalvageReuseAndPromoteWorkflow(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, ".expnote.json")
	dbPath := filepath.Join(dir, "workspace.db")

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
		t.Fatalf("init sqlite db failed: %v (%s)", err, string(out))
	}
	t.Setenv("EXPNOTE_COMMONS_DB", dbPath)

	if code, _, errOut := runCLI(t, file, "init", "持续学习动态记忆架构"); code != ExitOK {
		t.Fatalf("init failed (%d): %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, file, "route", "旧路线：外挂检索+衰减门", "--e2e", "事实重查率"); code != ExitOK {
		t.Fatalf("route R1 failed (%d): %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, file, "decide", "R1", "abandon", "--lesson", "外挂检索整体太重"); code != ExitOK {
		t.Fatalf("abandon R1 failed (%d): %s", code, errOut)
	}

	// 1. Salvage positive weapon D1 from abandoned R1.
	code, out, errOut := runCLI(t, file, "delta", "时间熵不确定性衰减门",
		"--from", "R1",
		"--gain", "动态事实漂移重查召回 +34%，过时幻觉 -72%",
		"--scope", "单流事实更新已测，多跳待验",
		"--code", "src/mem/decay.py:18",
	)
	if code != ExitOK {
		t.Fatalf("delta add D1 failed (%d): %s", code, errOut)
	}
	for _, want := range []string{"[DELTAS (本仓正向小武器)]", "◈ D1 时间熵不确定性衰减门  [来自 R1 | 待复用]", "正向武器待复用"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in delta output:\n%s", want, out)
		}
	}

	// Editing nonexistent D99 errors cleanly.
	if code, _, errOut := runCLI(t, file, "delta", "D99", "--gain", "x"); code != ExitError || !strings.Contains(errOut, "未找到") {
		t.Fatalf("expected ExitError for D99, got %d (%s)", code, errOut)
	}

	// 2. New route R2 reuses D1 via `--deltas D1`.
	code, out, errOut = runCLI(t, file, "route", "端到端神经记忆场", "--solves", "摆脱 R1 外挂检索", "--deltas", "D1", "--e2e", "端到端重查与无损更新")
	if code != ExitOK {
		t.Fatalf("route R2 with --deltas failed (%d): %s", code, errOut)
	}
	for _, want := range []string{"◈ D1 时间熵不确定性衰减门  [来自 R1 | 被 R2 复用]", "复用武器: D1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in R2 output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "正向武器待复用") {
		t.Fatalf("expected unreused delta hint cleared once R2 reuses D1:\n%s", out)
	}

	// 3. `expnote show D1` prints full details and reuse list.
	code, out, errOut = runCLI(t, file, "show", "D1")
	if code != ExitOK {
		t.Fatalf("show D1 failed (%d): %s", code, errOut)
	}
	for _, want := range []string{"D1 [本仓正向小武器]", "来源节点: R1", "[REUSE]", "在研复用路线: R2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in show D1 output:\n%s", want, out)
		}
	}

	// 4. Promote D1 to commons DB proven_deltas -> shows up in `[TEAM ALPHA]` and `expnote alpha`.
	code, out, errOut = runCLI(t, file, "delta", "D1", "--promote",
		"--key", "ALPHA-ENTROPY-DECAY",
		"--domain", "streaming-memory",
		"--beats", "静态置信度 RAG 基线",
	)
	if code != ExitOK {
		t.Fatalf("promote D1 failed (%d): %s", code, errOut)
	}
	for _, want := range []string{"◆ 已将 D1 晋升并回读核验写入公共库 proven_deltas: ALPHA-ENTROPY-DECAY", "◆ D1 时间熵不确定性衰减门  [来自 R1 | 已晋升: ALPHA-ENTROPY-DECAY]", "[TEAM ALPHA (proven_deltas)]", "ALPHA-ENTROPY-DECAY"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in promote output:\n%s", want, out)
		}
	}

	code, out, errOut = runCLI(t, file, "alpha", "ALPHA-ENTROPY-DECAY")
	if code != ExitOK || !strings.Contains(out, "静态置信度 RAG 基线") || !strings.Contains(out, "src/mem/decay.py:18") {
		t.Fatalf("expected promoted delta in `expnote alpha`, got (%d): %s\n%s", code, errOut, out)
	}
}
