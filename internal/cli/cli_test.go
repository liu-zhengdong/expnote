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

func TestCLIEndToEndWorkflowAndGates(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".expnote.json")

	// 1. init
	code, out, errOut := runCLI(t, file, "init", "验证新架构在同等算力下是否优于基线")
	if code != ExitOK {
		t.Fatalf("init failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "[GOAL] 验证新架构在同等算力下是否优于基线") {
		t.Fatalf("unexpected init output:\n%s", out)
	}

	// 2. add hypotheses with flags AFTER positional text
	code, _, errOut = runCLI(t, file, "add", "新结构有效")
	if code != ExitOK {
		t.Fatalf("add H1 failed: %s", errOut)
	}
	code, _, errOut = runCLI(t, file, "add", "数据配比比结构更关键", "--tag", "potential", "--why", "便宜对照可先证伪", "--no-focus")
	if code != ExitOK {
		t.Fatalf("add H2 failed: %s", errOut)
	}
	code, _, errOut = runCLI(t, file, "add", "残差缩放引发梯度尖峰", "--tag", "interesting", "--why", "loss 双峰现象", "--no-focus")
	if code != ExitOK {
		t.Fatalf("add H3 failed: %s", errOut)
	}

	// 3. build 3 levels of prerequisites under H1
	for _, tc := range []struct{ title, under string }{
		{"先解决训练不稳定", "H1"},
		{"修改初始化方案", "P1"},
		{"排查算子数值误差", "P2"},
	} {
		code, _, errOut = runCLI(t, file, "add", tc.title, "--under", tc.under)
		if code != ExitOK {
			t.Fatalf("add %s failed: %s", tc.title, errOut)
		}
	}

	// 4. 4th level prerequisite must fail with ExitGate (2) and print overview
	code, out, errOut = runCLI(t, file, "add", "重写底层算子", "--under", "P3")
	if code != ExitGate {
		t.Fatalf("expected ExitGate(2) on depth 4, got %d (stderr=%s)", code, errOut)
	}
	if !strings.Contains(errOut, "门禁拦截") || !strings.Contains(out, "[HIGHLIGHTS]") || !strings.Contains(out, "数据配比比结构更关键") {
		t.Fatalf("expected gate error + overview with highlights, stdout:\n%s\nstderr:\n%s", out, errOut)
	}

	// 5. status --check returns ExitGate when at max depth
	code, out, _ = runCLI(t, file, "status", "--check")
	if code != ExitGate {
		t.Fatalf("expected status --check ExitGate(2), got %d", code)
	}
	if !strings.Contains(out, "[ALERTS]") || !strings.Contains(out, "DEPTH_LIMIT") {
		t.Fatalf("expected DEPTH_LIMIT alert in status:\n%s", out)
	}

	// 6. 3 inconclusive logs on P3 trigger stall review on 3rd log
	for i := 1; i <= 2; i++ {
		code, _, errOut = runCLI(t, file, "log", "p3", "调参无效", "--effect", "inconclusive")
		if code != ExitOK {
			t.Fatalf("log #%d expected ExitOK, got %d (%s)", i, code, errOut)
		}
	}
	code, out, _ = runCLI(t, file, "log", "P3", "切 fp32 仍炸", "--effect", "inconclusive")
	if code != ExitGate {
		t.Fatalf("3rd stall log expected ExitGate(2), got %d", code)
	}
	if !strings.Contains(out, "REVIEW_REQUIRED") || !strings.Contains(out, "STALE_POTENTIAL") {
		t.Fatalf("expected REVIEW_REQUIRED and STALE_POTENTIAL after 3rd stall:\n%s", out)
	}

	// 7. pivot from P3 to H2 clears block and updates focus
	code, out, errOut = runCLI(t, file, "decide", "P3", "pivot", "--to", "H2", "--reason", "先跑廉价数据配比对照")
	if code != ExitOK {
		t.Fatalf("decide pivot failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "H2 数据配比比结构更关键") || !strings.Contains(out, "<- 当前") {
		t.Fatalf("unexpected overview after pivot:\n%s", out)
	}

	// 8. show P3 displays full run and decision history
	code, out, errOut = runCLI(t, file, "show", "P3")
	if code != ExitOK {
		t.Fatalf("show P3 failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "[RUNS (3)]") || !strings.Contains(out, "[DECISIONS (1)]") {
		t.Fatalf("unexpected show output:\n%s", out)
	}

	// 9. tag update & clear
	code, _, errOut = runCLI(t, file, "tag", "H3", "none")
	if code != ExitOK {
		t.Fatalf("clear tag failed: %s", errOut)
	}

	// 10. default no-subcommand call works and returns 0 now that focus is H2 (depth 0)
	code, out, errOut = runCLI(t, file, "--check")
	if code != ExitOK {
		t.Fatalf("expected --check ExitOK after pivoting to H2, got %d (out=%s err=%s)", code, out, errOut)
	}
}

func TestClosedBranchCollapsedByDefaultAndExpandedWithAll(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".expnote.json")

	runCLI(t, file, "init", "验证折叠逻辑")
	runCLI(t, file, "add", "主线A")
	runCLI(t, file, "add", "子前提A1", "--under", "H1")
	runCLI(t, file, "add", "子前提A2", "--under", "P1")
	runCLI(t, file, "add", "主线B(无子前提)")
	runCLI(t, file, "decide", "H1", "close", "--reason", "已证伪收口")
	runCLI(t, file, "decide", "H2", "close", "--reason", "直接关闭")

	// Default overview collapses H1's 2 descendants and omits redundant count on H2.
	code, out, errOut := runCLI(t, file)
	if code != ExitOK {
		t.Fatalf("default status failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "含2个子前提已折叠") {
		t.Fatalf("expected collapsed summary for H1, got:\n%s", out)
	}
	if strings.Contains(out, "子前提A1") || strings.Contains(out, "子前提A2") {
		t.Fatalf("expected closed descendants to be hidden by default, got:\n%s", out)
	}
	if strings.Contains(out, "含0个子前提") {
		t.Fatalf("unexpected zero-descendant collapse text, got:\n%s", out)
	}

	// `--all` expands closed descendants.
	code, out, errOut = runCLI(t, file, "status", "--all")
	if code != ExitOK {
		t.Fatalf("status --all failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "子前提A1") || !strings.Contains(out, "子前提A2") {
		t.Fatalf("expected --all to expand closed descendants, got:\n%s", out)
	}
	if strings.Contains(out, "已折叠") {
		t.Fatalf("expected no collapsed marker under --all, got:\n%s", out)
	}
}
