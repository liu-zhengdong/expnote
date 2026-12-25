package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnknownFlagsRejectedInsteadOfSwallowedIntoTitle(t *testing.T) {
	storeFile := filepath.Join(t.TempDir(), "store.json")
	run := func(args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		full := append([]string{"-f", storeFile}, args...)
		code := Run(full, &out, &errBuf)
		return code, out.String(), errBuf.String()
	}

	if code, _, errStr := run("goal", "add", "测试目标", "--slug", "demo", "--use"); code != ExitOK {
		t.Fatalf("goal add failed (%d): %s", code, errStr)
	}

	// Unknown flag --bypasses after positional title must fail with ExitError, not pollute title.
	if code, _, errStr := run("route", "某路线", "--bypasses", "一次性直击痛点"); code != ExitError || !strings.Contains(errStr, "bypasses") {
		t.Fatalf("expected ExitError rejecting --bypasses, got code=%d err=%s", code, errStr)
	}

	// Unknown flag on delta command must also fail cleanly.
	if code, _, errStr := run("delta", "某小武器", "--bogus-flag", "斑斑"); code != ExitError || !strings.Contains(errStr, "bogus-flag") {
		t.Fatalf("expected ExitError rejecting delta --bogus-flag, got code=%d err=%s", code, errStr)
	}

	// Negative numbers and content after `--` must still work as normal positional args.
	if code, outStr, errStr := run("route", "探索", "-1", "到 0 跃迁"); code != ExitOK || !strings.Contains(outStr, "-1 到 0 跃迁") {
		t.Fatalf("expected negative number token allowed, got code=%d out=%s err=%s", code, outStr, errStr)
	}
	if code, outStr, errStr := run("route", "--", "允许保留字面 --flag 文本"); code != ExitOK || !strings.Contains(outStr, "--flag") {
		t.Fatalf("expected post-`--` literal allowed, got code=%d out=%s err=%s", code, outStr, errStr)
	}

	// Deprecated board/post commands must be removed.
	if code, _, _ := run("post", "hi"); code != ExitError {
		t.Fatalf("expected removed command `post` to return ExitError, got %d", code)
	}
	if code, _, _ := run("board"); code != ExitError {
		t.Fatalf("expected removed command `board` to return ExitError, got %d", code)
	}
}

func TestCLIDynamicsEndToEnd(t *testing.T) {
	storeFile := filepath.Join(t.TempDir(), "store.json")
	run := func(args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		full := append([]string{"-f", storeFile}, args...)
		code := Run(full, &out, &errBuf)
		return code, out.String(), errBuf.String()
	}

	if code, _, errStr := run("goal", "add", "原生神经动力学", "--slug", "lm", "--mode", "wild", "--use"); code != ExitOK {
		t.Fatalf("goal add failed (%d): %s", code, errStr)
	}

	// 1. Add R1 with --family and freeze it.
	if code, outStr, errStr := run("route", "Spine v1", "--family", "pooled-spine", "--novelty", "低秩功能脊", "--taboo", "禁全参覆盖", "--by", "banban", "--quiet"); code != ExitOK || !strings.Contains(outStr, "盆地:pooled-spine") {
		t.Fatalf("route R1 failed (%d): out=%s err=%s", code, outStr, errStr)
	}
	if code, _, errStr := run("decide", "R1", "freeze", "--lesson", "保旧强但U2慢"); code != ExitOK {
		t.Fatalf("freeze R1 failed (%d): %s", code, errStr)
	}

	// 2. Add R2 claiming a new family name; skeptic uses verify --kill --same-family R1 to reclassify & lock basin!
	if code, _, errStr := run("route", "Spine v2", "--family", "disguised-name", "--novelty", "换皮脊", "--taboo", "破教条", "--by", "banban", "--quiet"); code != ExitOK {
		t.Fatalf("route R2 failed (%d): %s", code, errStr)
	}
	if code, outStr, errStr := run("verify", "R2", "--kill", "--same-family", "R1", "--by", "codex", "--note", "与R1同骨架换皮", "--quiet"); code != ExitOK || !strings.Contains(outStr, "盆地已排斥锁定: [pooled-spine]") {
		t.Fatalf("verify --kill --same-family failed (%d): out=%s err=%s", code, outStr, errStr)
	}

	// 3. Offline goal-level diagnostic logs advance stall clock until PHASE_LOCKED (stall_clock=1 after R1 freeze -> 3 more offline logs hit 4/4).
	for i := 1; i <= 2; i++ {
		if code, _, errStr := run("log", "G1", "离线拆因诊断", "--by", "banban", "--quiet"); code != ExitOK {
			t.Fatalf("offline log #%d failed (%d): %s", i, code, errStr)
		}
	}
	if code, outStr, _ := run("log", "G1", "第3次离线拆因触顶", "--by", "banban", "--quiet"); code != ExitGate || !strings.Contains(outStr, "PHASE_LOCKED") {
		t.Fatalf("expected PHASE_LOCKED ExitGate on 4th stall step, got code=%d out=%s", code, outStr)
	}

	// 4. Further offline log is rejected while PHASE_LOCKED.
	if code, _, errStr := run("log", "G1", "继续空转", "--by", "banban", "--quiet"); code != ExitGate || !strings.Contains(errStr, "PHASE_LOCKED") {
		t.Fatalf("expected PHASE_LOCKED rejection, got code=%d err=%s", code, errStr)
	}

	// 5. Human unlock via `expnote decide G1 resume --reason ...` releases lock cleanly.
	if code, outStr, errStr := run("decide", "G1", "resume", "--reason", "人类拍板放宽冷启前提", "--by", "human"); code != ExitOK || !strings.Contains(outStr, "G1 -> resume") {
		t.Fatalf("decide G1 resume failed (%d): out=%s err=%s", code, outStr, errStr)
	}
}
