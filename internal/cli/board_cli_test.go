package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liuzhengdong/expnote/internal/store"
	"github.com/liuzhengdong/expnote/internal/web"
)

func TestBoardExpectAndVerifyCLIFlow(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "store.json")
	run := func(args ...string) (int, string, string) {
		t.Helper()
		var out, errBuf bytes.Buffer
		full := append([]string{"-f", storePath}, args...)
		code := Run(full, &out, &errBuf)
		return code, out.String(), errBuf.String()
	}

	if code, _, errOut := run("goal", "add", "探索流式持续学习", "--slug", "lm", "--use"); code != ExitOK {
		t.Fatalf("goal add failed (%d): %s", code, errOut)
	}
	if code, _, errOut := run("idea", "无预分配动态生长", "--by", "banban", "--quiet"); code != ExitOK {
		t.Fatalf("idea failed (%d): %s", code, errOut)
	}

	// 1. Publish directive & warning posts.
	code, out, errOut := run("post", "禁用固定8支预分配，强迫纯局部生长", "--kind", "directive", "--ref", "R1", "--by", "human", "--quiet")
	if code != ExitOK || !strings.Contains(out, "B1") || !strings.Contains(out, "已置顶") {
		t.Fatalf("post directive failed (%d): out=%q err=%q", code, out, errOut)
	}
	if code, _, errOut := run("post", "S5 128B 切块存在冷启动陷阱，别用单切块下结论", "--kind", "warn", "--by", "codex", "--quiet"); code != ExitOK {
		t.Fatalf("post warn failed (%d): %s", code, errOut)
	}

	// 2. Claim with --expect and --worktree.
	code, out, errOut = run("claim", "R1", "--by", "banban", "--expect", "遗忘下降>=30%且纯噪0出生", "--worktree", "wt-r1")
	if code != ExitOK {
		t.Fatalf("claim failed (%d): %s", code, errOut)
	}
	if !strings.Contains(out, "[BOARD (实时公告板") || !strings.Contains(out, "B1") || !strings.Contains(out, "wt:wt-r1") || !strings.Contains(out, "跑前预期: 遗忘下降>=30%且纯噪0出生") {
		t.Fatalf("overview missing board/worktree/expect:\n%s", out)
	}

	// 3. Log run and verify expectation reconciliation output.
	code, out, errOut = run("log", "R1", "实测遗忘降45%，64KiB纯噪0出生", "--effect", "support", "--cost", "S", "--by", "banban", "--quiet")
	if code != ExitOK || !strings.Contains(out, "预期对账") || !strings.Contains(out, "遗忘下降>=30%且纯噪0出生") {
		t.Fatalf("log failed (%d): out=%q err=%q", code, out, errOut)
	}

	// 4. Self-verify pass must be blocked with ExitGate (2).
	code, _, errOut = run("verify", "R1", "--pass", "--by", "banban", "--note", "自检通过")
	if code != ExitGate || !strings.Contains(errOut, "背靠背复核拦截") {
		t.Fatalf("expected ExitGate with 背靠背复核拦截, got code=%d err=%q", code, errOut)
	}

	// 5. Independent verify pass by codex succeeds.
	code, out, errOut = run("verify", "R1", "--pass", "--by", "codex", "--evidence", "results/skeptic_r1/audit.md", "--note", "3种子复现吻合")
	if code != ExitOK || !strings.Contains(out, "独立复核通过") || !strings.Contains(out, "✓codex复核") {
		t.Fatalf("independent verify failed (%d): out=%q err=%q", code, out, errOut)
	}

	// 6. Show B1 and R1 detail.
	code, out, errOut = run("show", "B1")
	if code != ExitOK || !strings.Contains(out, "禁用固定8支预分配") {
		t.Fatalf("show B1 failed (%d): out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = run("show", "R1")
	if code != ExitOK || !strings.Contains(out, "🎯 跑前预期") || !strings.Contains(out, "[VERIFICATIONS") || !strings.Contains(out, "results/skeptic_r1/audit.md") {
		t.Fatalf("show R1 missing expect/verifications:\n%s", out)
	}

	// 7. Resolve B1 and check board --all.
	if code, _, errOut := run("post", "B1", "--resolve", "--note", "已切入新范式"); code != ExitOK {
		t.Fatalf("post resolve failed (%d): %s", code, errOut)
	}
	code, out, errOut = run("board", "--all")
	if code != ExitOK || !strings.Contains(out, "已切入新范式") {
		t.Fatalf("board --all failed (%d): out=%q err=%q", code, out, errOut)
	}

	// 8. Verify web dashboard payload carries Posts, Expected, and Verifications.
	st, err := store.Load(storePath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	payload := web.BuildPayload(st, "lm", false)
	if len(payload.Goals) != 1 {
		t.Fatalf("expected 1 goal in payload")
	}
	gp := payload.Goals[0]
	if len(gp.Posts) != 1 || gp.Posts[0].ID != "B2" {
		t.Fatalf("expected only open post B2 in dashboard payload, got %+v", gp.Posts)
	}
	if len(gp.Routes) != 1 || len(gp.Routes[0].Runs) != 1 || gp.Routes[0].Runs[0].Expected == "" {
		t.Fatalf("expected Run.Expected in dashboard payload, got %+v", gp.Routes)
	}
	if len(gp.Routes[0].Verifications) != 1 || gp.Routes[0].Verifications[0].By != "codex" {
		t.Fatalf("expected verification in dashboard payload, got %+v", gp.Routes[0].Verifications)
	}
}
