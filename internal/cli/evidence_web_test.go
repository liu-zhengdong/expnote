package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStructuredEvidenceFailsAndExportHTML(t *testing.T) {
	dir := t.TempDir()
	storeFile := filepath.Join(dir, "store.json")
	outHTML := filepath.Join(dir, "out", "dashboard.html")

	run := func(args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		full := append([]string{"-f", storeFile}, args...)
		code := Run(full, &out, &errBuf)
		return code, out.String(), errBuf.String()
	}

	if code, _, errStr := run("goal", "add", "全局闭环测试目标", "--slug", "demo", "--mode", "wild", "--use"); code != ExitOK {
		t.Fatalf("goal add failed (%d): %s", code, errStr)
	}
	if code, _, errStr := run("scene", "抗噪场景"); code != ExitOK {
		t.Fatalf("scene 1 failed: %s", errStr)
	}
	if code, _, errStr := run("scene", "翻车场景"); code != ExitOK {
		t.Fatalf("scene 2 failed: %s", errStr)
	}
	if code, _, errStr := run("route", "物种一号", "--family", "local-energy", "--novelty", "局部能量流", "--taboo", "禁全局反传", "--scenes", "S1,S2"); code != ExitOK {
		t.Fatalf("route failed: %s", errStr)
	}

	// Conflicting emerges + fails on same scene must fail clearly.
	if code, _, errStr := run("log", "R1", "测试冲突", "--effect", "support", "--emerges", "S1", "--fails", "S1"); code != ExitError || !strings.Contains(errStr, "不能在同一次记录中同时标为") {
		t.Fatalf("expected conflict error, got code=%d err=%s", code, errStr)
	}

	// Valid log with --emerges, --fails, --pos, --neg.
	code, outStr, errStr := run("log", "R1", "首轮验活", "--effect", "support", "--emerges", "S1", "--fails", "S2", "--pos", "S1稳定存活", "--neg", "S2仍漂移")
	if code != ExitOK {
		t.Fatalf("log failed (%d): %s", code, errStr)
	}
	if !strings.Contains(outStr, "已证实具体场景涌现: S1") || !strings.Contains(outStr, "已记录反向翻车场景: S2") {
		t.Fatalf("expected emerges/fails output, got:\n%s", outStr)
	}

	// Freeze using only --pos/--neg (no --lesson required) should succeed cleanly without active-delta nag.
	code, outStr, errStr = run("decide", "R1", "freeze", "--pos", "抗噪极佳", "--neg", "长序列受限")
	if code != ExitOK {
		t.Fatalf("decide freeze failed (%d): %s", code, errStr)
	}
	if strings.Contains(outStr, "武器回流提醒") {
		t.Fatalf("unexpected active-delta nag on wild freeze:\n%s", outStr)
	}

	// Show R1 should display structured positive/negative and -fails.
	code, outStr, errStr = run("show", "R1")
	if code != ExitOK {
		t.Fatalf("show failed (%d): %s", code, errStr)
	}
	if !strings.Contains(outStr, "正向实证: 抗噪极佳") || !strings.Contains(outStr, "反向短板/边界: 长序列受限") || !strings.Contains(outStr, "-fails:S2") {
		t.Fatalf("show missing structured evidence:\n%s", outStr)
	}

	// Export HTML static dashboard.
	code, outStr, errStr = run("export", "--html", outHTML)
	if code != ExitOK {
		t.Fatalf("export --html failed (%d): %s", code, errStr)
	}
	raw, err := os.ReadFile(outHTML)
	if err != nil {
		t.Fatalf("read exported html: %v", err)
	}
	htmlStr := string(raw)
	if !strings.Contains(htmlStr, "抗噪极佳") || !strings.Contains(htmlStr, "长序列受限") || !strings.Contains(htmlStr, `"S2":"failed"`) {
		t.Fatalf("exported HTML missing structured evidence payload")
	}
}

func TestMilestoneProgressAndWildConvergenceFuse(t *testing.T) {
	dir := t.TempDir()
	storeFile := filepath.Join(dir, "store.json")

	run := func(args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		full := append([]string{"-f", storeFile}, args...)
		code := Run(full, &out, &errBuf)
		return code, out.String(), errBuf.String()
	}

	if code, _, errStr := run("goal", "add", "北极星收敛测试", "--slug", "conv", "--mode", "wild", "--use"); code != ExitOK {
		t.Fatalf("goal add failed (%d): %s", code, errStr)
	}
	if code, _, errStr := run("milestone", "无损按需长大", "--bar", "零休克+纯噪零膨胀"); code != ExitOK {
		t.Fatalf("milestone add failed (%d): %s", code, errStr)
	}

	// Under new dynamics: 3 baselines fill the WILD niche cap (3/3), and 3 closed routes without
	// milestone progress trigger premise audit + PHASE_LOCKED after 4 stalls; verify milestone advance clears alerts.
	for i := 1; i <= 3; i++ {
		fam := "fam-" + string(rune('0'+i))
		if code, _, errStr := run("route", "物种", "--family", fam, "--novelty", "新机制", "--taboo", "破教条", "--targets", "M1", "--by", "banban", "--quiet"); code != ExitOK {
			t.Fatalf("route %d failed: %s", i, errStr)
		}
		rid := "R" + string(rune('0'+i))
		if code, _, errStr := run("decide", rid, "freeze", "--pos", "体征正常", "--neg", "未测长流"); code != ExitOK {
			t.Fatalf("freeze %s failed (%d): %s", rid, code, errStr)
		}
	}

	// 3 closed routes trigger PREMISE_AUDIT_REQUIRED even in WILD mode!
	code, outStr, _ := run("status", "--check")
	if code != ExitGate || !strings.Contains(outStr, "PREMISE_AUDIT_REQUIRED") {
		t.Fatalf("expected PREMISE_AUDIT_REQUIRED after 3 closed wild routes, got code=%d out=%s", code, outStr)
	}

	// Unverified milestone promotion must be blocked by VERIFY_REQUIRED (ExitGate).
	if code, _, _ := run("milestone", "M1", "--stage", "primitive", "--champion", "R3"); code != ExitGate {
		t.Fatalf("expected ExitGate for unverified milestone update, got %d", code)
	}
	// Independent verify --pass on R3 unlocks milestone promotion, resetting stall clock.
	if code, _, errStr := run("verify", "R3", "--pass", "--by", "codex", "--evidence", "results/r3.json", "--quiet"); code != ExitOK {
		t.Fatalf("verify R3 failed (%d): %s", code, errStr)
	}
	if code, _, errStr := run("milestone", "M1", "--stage", "primitive", "--champion", "R3", "--metric", "0休克+0噪声膨胀", "--gap", "待验长流复利"); code != ExitOK {
		t.Fatalf("milestone update failed (%d): %s", code, errStr)
	}
	code, outStr, _ = run("status", "--check")
	if code != ExitOK {
		t.Fatalf("expected clean status after milestone advance, got code=%d out=%s", code, outStr)
	}
	if !strings.Contains(outStr, "NORTH STAR PROGRESS") || !strings.Contains(outStr, "Champion:R3") {
		t.Fatalf("expected milestone progress in overview:\n%s", outStr)
	}
}
