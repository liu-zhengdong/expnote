package cli

import (
	"bytes"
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
