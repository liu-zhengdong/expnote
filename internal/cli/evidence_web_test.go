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
	if code, _, errStr := run("route", "物种一号", "--novelty", "局部能量流", "--taboo", "禁全局反传", "--scenes", "S1,S2"); code != ExitOK {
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

	// Freeze using only --pos/--neg (no --lesson required) should succeed and emit weapon extraction reminder.
	code, outStr, errStr = run("decide", "R1", "freeze", "--pos", "抗噪极佳", "--neg", "长序列受限")
	if code != ExitOK {
		t.Fatalf("decide freeze failed (%d): %s", code, errStr)
	}
	if !strings.Contains(outStr, "武器回流提醒") {
		t.Fatalf("expected weapon extraction hint on wild freeze, got:\n%s", outStr)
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
