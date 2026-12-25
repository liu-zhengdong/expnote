package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/liu-zhengdong/expnote/internal/store"
)

func cmdVerify(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	verdict := fs.String("verdict", "", "复核结论: pass(独立复核通过) | challenge(独立质疑/反例)")
	passFlag := fs.Bool("pass", false, "等价 --verdict pass")
	challengeFlag := fs.Bool("challenge", false, "等价 --verdict challenge")
	action := fs.String("action", "", "质疑处置阻尼动作: fix(允许在配额内修) | kill(一刀判死并锁定盆地)")
	killFlag := fs.Bool("kill", false, "等价 --verdict challenge --action kill（一刀判死并锁定该机制盆地）")
	family := fs.String("family", "", "可选：质疑时强制纠偏该路线的机制盆地归族（防换名续命）")
	sameFamily := fs.String("same-family", "", "可选：将该路线强制归入与指定旧路线 R# 相同的机制盆地")
	by := fs.String("by", "", "独立复核者名称（省略时自动读 EXPNOTE_ACTOR，禁止作者自签 pass）")
	evidence := fs.String("evidence", "", "原始审计产物/日志/复现路径")
	note := fs.String("note", "", "复核摘要或反例说明")
	quiet := fs.Bool("quiet", false, "不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"pass": true, "challenge": true, "kill": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"verdict": true, "action": true, "family": true, "same-family": true, "by": true, "evidence": true, "note": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 1 {
		fmt.Fprintln(stderr, "用法: expnote verify <R#|F#|D#|M#> --pass|--challenge|--kill [--action fix|kill] [--family <族>|--same-family <R#>] --by <名称> [--evidence \"results/audit.md\"] [--note \"结论或反例\"]")
		return ExitError
	}
	if *passFlag && (*challengeFlag || *killFlag) {
		fmt.Fprintln(stderr, "错误: --pass 与 --challenge/--kill 不能同时使用")
		return ExitError
	}
	vStr := strings.TrimSpace(*verdict)
	actStr := strings.TrimSpace(*action)
	if *killFlag {
		vStr = store.VerdictChallenge
		actStr = store.VerifyActionKill
	} else if *passFlag {
		vStr = store.VerdictPass
	} else if *challengeFlag {
		vStr = store.VerdictChallenge
	}
	if vStr == "" {
		fmt.Fprintln(stderr, "错误: 请指定 --verdict pass|challenge（或使用 --pass / --challenge / --kill）")
		return ExitError
	}
	targetID := pos[0]
	noteText := strings.TrimSpace(*note)
	if noteText == "" && len(pos) > 1 {
		noteText = strings.TrimSpace(strings.Join(pos[1:], " "))
	}
	actor := resolveActor(*by)

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	var res *store.VerifyResult
	var goalView *store.GoalView
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		r, rErr := st.VerifyTarget(store.VerifyOptions{
			TargetID:     targetID,
			By:           actor,
			Verdict:      vStr,
			Action:       actStr,
			Family:       *family,
			SameFamilyOf: *sameFamily,
			Evidence:     *evidence,
			Note:         noteText,
		})
		if rErr != nil {
			if it := st.FindItem(targetID); it != nil {
				if g := st.FindGoal(it.GoalID); g != nil {
					goalView = st.ViewForGoal(g)
				}
			}
			return false, rErr
		}
		res = r
		if r.GoalID != "" {
			if g := st.FindGoal(r.GoalID); g != nil {
				goalView = st.ViewForGoal(g)
			}
		}
		return true, nil
	})
	if err != nil {
		return handleRuleError(err, goalView, stdout, stderr)
	}

	glyph := "✓"
	label := "独立复核通过"
	if res.Verification.Verdict == store.VerdictChallenge {
		glyph = "⚡"
		if res.Verification.Action == store.VerifyActionKill {
			label = "独立审校判死 (kill)"
		} else {
			label = "独立质疑/反例 (fix)"
		}
	}
	fmt.Fprintf(stdout, "%s 已记录 %s [%s] %s (by %s)\n", glyph, res.TargetID, res.TargetKind, label, res.Verification.By)
	if res.AssignedFamily != "" {
		fmt.Fprintf(stdout, "  机制盆地纠偏: [%s]\n", res.AssignedFamily)
	}
	if res.ExhaustedFamily != "" {
		fmt.Fprintf(stdout, "  🔒 盆地已排斥锁定: [%s]（禁止同盆地继续换皮）\n", res.ExhaustedFamily)
	}
	if res.Verification.Evidence != "" {
		fmt.Fprintf(stdout, "  证据: %s\n", res.Verification.Evidence)
	}
	if res.Verification.Note != "" {
		fmt.Fprintf(stdout, "  说明: %s\n", res.Verification.Note)
	}
	if res.PhaseLocked {
		fmt.Fprintf(stdout, "  ⛔ 停滞熵时钟触顶：目标已进入 PHASE_LOCKED 强制相变锁死态！\n")
	}
	if !*quiet && goalView != nil {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, goalView)
	}
	if res.PhaseLocked {
		return ExitGate
	}
	return ExitOK
}

func verificationBadge(list []store.Verification) string {
	latest := store.LatestVerification(list)
	if latest == nil {
		return ""
	}
	if latest.Verdict == store.VerdictChallenge {
		if latest.Action == store.VerifyActionKill {
			return fmt.Sprintf("☠判死:%s", latest.By)
		}
		return fmt.Sprintf("⚡质疑:%s", latest.By)
	}
	return fmt.Sprintf("✓复核:%s", latest.By)
}

func renderVerificationsBlock(w io.Writer, list []store.Verification) {
	if len(list) == 0 {
		return
	}
	fmt.Fprintf(w, "\n[VERIFICATIONS (独立复核记录 | %d)]\n", len(list))
	for _, v := range list {
		glyph := "✓ 通过"
		if v.Verdict == store.VerdictChallenge {
			if v.Action == store.VerifyActionKill {
				glyph = "☠ 判死 (kill)"
			} else {
				glyph = "⚡ 质疑 (fix)"
			}
		}
		extra := ""
		if v.AssignedFamily != "" {
			extra += fmt.Sprintf(" | 归族:%s", v.AssignedFamily)
		}
		if v.Evidence != "" {
			extra += fmt.Sprintf(" | 证据: %s", v.Evidence)
		}
		if age := store.FormatRelativeAge(v.CreatedAt); age != "" {
			extra += " | " + age
		}
		fmt.Fprintf(w, "  [%s | by %s%s] %s\n", glyph, v.By, extra, v.Note)
	}
}
