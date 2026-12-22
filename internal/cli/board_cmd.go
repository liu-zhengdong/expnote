package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/liuzhengdong/expnote/internal/store"
)

func cmdPost(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return cmdBoard(gf, nil, stdout, stderr)
	}
	if store.IsPostIDFormat(args[0]) {
		return cmdUpdatePost(gf, args, stdout, stderr)
	}

	fs := flag.NewFlagSet("post", flag.ContinueOnError)
	fs.SetOutput(stderr)
	kind := fs.String("kind", store.PostTip, "公告类型: warn(踩坑/考场预警) | tip(发现/数值边界) | directive(异构破框约束,默认置顶) | sync(进度/资源播报)")
	refs := fs.String("ref", "", "关联对象 ID（逗号分隔，如 R63,D8,M2）")
	by := fs.String("by", "", "发布者名称（省略时自动读环境变量 EXPNOTE_ACTOR）")
	pin := fs.Bool("pin", false, "置顶到总览顶部")
	noPin := fs.Bool("no-pin", false, "不置顶（覆盖 directive 默认置顶）")
	quiet := fs.Bool("quiet", false, "不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"pin": true, "no-pin": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"kind": true, "ref": true, "refs": true, "by": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	msg := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if msg == "" {
		fmt.Fprintln(stderr, "用法: expnote post \"一句话播报\" [--kind warn|tip|directive|sync] [--ref R63,M2] [--pin] [--by 名称]")
		fmt.Fprintln(stderr, "      expnote post <B#> [--pin | --unpin | --resolve --note \"说明\" | --reopen]")
		return ExitError
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	actor := resolveActor(*by)
	var created *store.Post
	var goalView *store.GoalView
	st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
		var goalID string
		if !gf.forceGlobal {
			g, gErr := st.ResolveGoal(gf.goalRef, false, "", true)
			if gErr != nil {
				return false, gErr
			}
			if g != nil {
				goalID = g.ID
			}
		}
		p, pErr := st.AddPost(store.AddPostOptions{
			GoalID:  goalID,
			Kind:    *kind,
			Message: msg,
			Refs:    *refs,
			By:      actor,
			Pin:     *pin,
			NoPin:   *noPin,
		})
		if pErr != nil {
			return false, pErr
		}
		created = p
		if p.GoalID != "" {
			if g := st.FindGoal(p.GoalID); g != nil {
				goalView = st.ViewForGoal(g)
			}
		}
		return true, nil
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	scope := "全局"
	if created.GoalID != "" {
		scope = st.GoalLabel(created.GoalID)
	}
	pinMark := ""
	if created.Pinned {
		pinMark = " 📌已置顶"
	}
	fmt.Fprintf(stdout, "%s 已发布公告 %s (%s | %s%s): %s\n",
		postKindGlyph(created.Kind), created.ID, scope, postKindLabel(created.Kind), pinMark, created.Message)
	if !*quiet && goalView != nil {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, goalView)
	}
	return ExitOK
}

func cmdUpdatePost(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	postID := args[0]
	fs := flag.NewFlagSet("post update", flag.ContinueOnError)
	fs.SetOutput(stderr)
	pin := fs.Bool("pin", false, "置顶该公告")
	unpin := fs.Bool("unpin", false, "取消置顶")
	resolve := fs.Bool("resolve", false, "标记为已处理/关闭（自动取消置顶）")
	reopen := fs.Bool("reopen", false, "重新打开已关闭的公告")
	note := fs.String("note", "", "关闭时的简短处理说明")

	ordered := reorderArgs(args[1:],
		map[string]bool{"pin": true, "unpin": true, "resolve": true, "reopen": true, "h": true, "help": true},
		map[string]bool{"note": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	resNote := strings.TrimSpace(*note)
	if resNote == "" && len(fs.Args()) > 0 {
		resNote = strings.TrimSpace(strings.Join(fs.Args(), " "))
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	var updated *store.Post
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		p, pErr := st.UpdatePost(store.UpdatePostOptions{
			ID:         postID,
			Pin:        *pin,
			Unpin:      *unpin,
			Resolve:    *resolve,
			Reopen:     *reopen,
			Resolution: resNote,
		})
		if pErr != nil {
			return false, pErr
		}
		updated = p
		return true, nil
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已更新公告 %s [%s%s]: %s\n", updated.ID, updated.Status, boolStr(updated.Pinned, " | 📌置顶"), updated.Message)
	return ExitOK
}

func cmdBoard(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("board", flag.ContinueOnError)
	fs.SetOutput(stderr)
	all := fs.Bool("all", false, "包含已关闭的公告")
	kind := fs.String("kind", "", "按类型筛选: warn | tip | directive | sync")
	limit := fs.Int("limit", 20, "最多展示多少条非置顶公告（0 表示不限）")

	ordered := reorderArgs(args,
		map[string]bool{"all": true, "h": true, "help": true},
		map[string]bool{"kind": true, "limit": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	var filterKind string
	if strings.TrimSpace(*kind) != "" {
		var err error
		filterKind, err = store.NormalizePostKind(*kind)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
	}

	_, st, err := loadStoreReadOnly(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	var scopedGoalID string
	if !gf.forceGlobal {
		g, gErr := st.ResolveGoal(gf.goalRef, false, "", true)
		if gErr != nil {
			fmt.Fprintf(stderr, "错误: %v\n", gErr)
			return ExitError
		}
		if g != nil {
			scopedGoalID = g.ID
		}
	}
	RenderBoardList(stdout, st, scopedGoalID, filterKind, *all, *limit)
	return ExitOK
}

func cmdVerify(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	verdict := fs.String("verdict", "", "复核结论: pass(独立复核通过) | challenge(独立质疑/反例)")
	passFlag := fs.Bool("pass", false, "等价 --verdict pass")
	challengeFlag := fs.Bool("challenge", false, "等价 --verdict challenge")
	by := fs.String("by", "", "独立复核者名称（省略时自动读 EXPNOTE_ACTOR，禁止作者自签 pass）")
	evidence := fs.String("evidence", "", "原始审计产物/日志/复现路径")
	note := fs.String("note", "", "复核摘要或反例说明")
	quiet := fs.Bool("quiet", false, "不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"pass": true, "challenge": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"verdict": true, "by": true, "evidence": true, "note": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 1 {
		fmt.Fprintln(stderr, "用法: expnote verify <R#|F#|D#|M#> --verdict pass|challenge --by <名称> [--evidence \"results/audit.md\"] [--note \"结论或反例\"]")
		return ExitError
	}
	if *passFlag && *challengeFlag {
		fmt.Fprintln(stderr, "错误: --pass 与 --challenge 不能同时使用")
		return ExitError
	}
	vStr := strings.TrimSpace(*verdict)
	if *passFlag {
		vStr = store.VerdictPass
	} else if *challengeFlag {
		vStr = store.VerdictChallenge
	}
	if vStr == "" {
		fmt.Fprintln(stderr, "错误: 请指定 --verdict pass|challenge（或使用 --pass / --challenge）")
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
			TargetID: targetID,
			By:       actor,
			Verdict:  vStr,
			Evidence: *evidence,
			Note:     noteText,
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
		label = "独立质疑/反例"
	}
	fmt.Fprintf(stdout, "%s 已记录 %s [%s] %s (by %s)\n", glyph, res.TargetID, res.TargetKind, label, res.Verification.By)
	if res.Verification.Evidence != "" {
		fmt.Fprintf(stdout, "  证据: %s\n", res.Verification.Evidence)
	}
	if res.Verification.Note != "" {
		fmt.Fprintf(stdout, "  说明: %s\n", res.Verification.Note)
	}
	if !*quiet && goalView != nil {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, goalView)
	}
	return ExitOK
}

func postKindGlyph(kind string) string {
	switch kind {
	case store.PostWarn:
		return "⚠"
	case store.PostDirective:
		return "🧭"
	case store.PostSync:
		return "📡"
	default:
		return "💡"
	}
}

func postKindLabel(kind string) string {
	switch kind {
	case store.PostWarn:
		return "预警"
	case store.PostDirective:
		return "约束指令"
	case store.PostSync:
		return "同步"
	default:
		return "提示"
	}
}

func boolStr(cond bool, s string) string {
	if cond {
		return s
	}
	return ""
}

func verificationBadge(list []store.Verification) string {
	v := store.LatestVerification(list)
	if v == nil {
		return ""
	}
	if v.Verdict == store.VerdictChallenge {
		return fmt.Sprintf("⚡%s质疑", v.By)
	}
	return fmt.Sprintf("✓%s复核", v.By)
}

func renderVerificationsBlock(w io.Writer, list []store.Verification) {
	if len(list) == 0 {
		return
	}
	fmt.Fprintf(w, "\n[VERIFICATIONS (背靠背独立复核 | %d)]\n", len(list))
	for _, v := range list {
		glyph := "✓"
		label := "通过"
		if v.Verdict == store.VerdictChallenge {
			glyph = "⚡"
			label = "质疑"
		}
		age := store.FormatRelativeAge(v.CreatedAt)
		agePart := ""
		if age != "" {
			agePart = " · " + age
		}
		fmt.Fprintf(w, "  %s [%s | by %s%s]", glyph, label, v.By, agePart)
		if v.Note != "" {
			fmt.Fprintf(w, " %s", v.Note)
		}
		fmt.Fprintln(w)
		if v.Evidence != "" {
			fmt.Fprintf(w, "      证据: %s\n", v.Evidence)
		}
	}
}

func renderGoalBoardSection(w io.Writer, v *store.GoalView) {
	pinned, recent, extra := v.Store.OpenBoardSummary(v.Goal.ID, 5)
	if len(pinned) == 0 && len(recent) == 0 {
		return
	}
	fmt.Fprintf(w, "\n[BOARD (实时公告板 | 置顶:%d 近期:%d)]\n", len(pinned), len(recent)+extra)
	for _, p := range pinned {
		renderCompactPostLine(w, v.Store, p, v.Goal.ID)
	}
	for _, p := range recent {
		renderCompactPostLine(w, v.Store, p, v.Goal.ID)
	}
	if extra > 0 {
		fmt.Fprintf(w, "  ... 其余 %d 条未关闭公告见 expnote board\n", extra)
	}
}

func renderCompactPostLine(w io.Writer, st *store.Store, p *store.Post, scopedGoalID string) {
	pin := ""
	if p.Pinned {
		pin = "📌"
	}
	var meta []string
	meta = append(meta, postKindLabel(p.Kind))
	if scopedGoalID == "" && p.GoalID != "" {
		meta = append(meta, st.GoalLabel(p.GoalID))
	} else if scopedGoalID != "" && p.GoalID == "" {
		meta = append(meta, "全局")
	}
	if len(p.Refs) > 0 {
		meta = append(meta, "关联:"+strings.Join(p.Refs, ","))
	}
	if p.By != "" {
		meta = append(meta, "by:"+p.By)
	}
	if age := store.FormatRelativeAge(p.CreatedAt); age != "" {
		meta = append(meta, age)
	}
	fmt.Fprintf(w, "  %s%s %s [%s] %s\n", pin, postKindGlyph(p.Kind), p.ID, strings.Join(meta, " | "), truncate(p.Message, 120))
}

// RenderBoardList prints the filtered board messages (`expnote board`).
func RenderBoardList(w io.Writer, st *store.Store, scopedGoalID, filterKind string, includeResolved bool, limit int) {
	raw := st.PostsForGoal(scopedGoalID, true, includeResolved)
	var pinned, others []*store.Post
	for i := len(raw) - 1; i >= 0; i-- {
		p := raw[i]
		if filterKind != "" && p.Kind != filterKind {
			continue
		}
		if p.Pinned && p.Status == store.PostOpen {
			pinned = append(pinned, p)
		} else {
			others = append(others, p)
		}
	}
	if len(pinned) == 0 && len(others) == 0 {
		fmt.Fprintln(w, "(公告板暂无内容；发布短帖: expnote post \"一句话预警/约束/提示\" --kind warn|tip|directive|sync [--pin] [--by 名称])")
		return
	}
	header := "BOARD (全局实时公告板"
	if scopedGoalID != "" {
		header = fmt.Sprintf("BOARD (%s 实时公告板", st.GoalLabel(scopedGoalID))
	}
	extra := 0
	if limit > 0 && len(others) > limit {
		extra = len(others) - limit
		others = others[:limit]
	}
	fmt.Fprintf(w, "[%s | 置顶:%d 列表:%d]\n", header, len(pinned), len(others))
	for _, p := range pinned {
		renderFullPostLine(w, st, p, scopedGoalID)
	}
	for _, p := range others {
		renderFullPostLine(w, st, p, scopedGoalID)
	}
	if extra > 0 {
		fmt.Fprintf(w, "  ... 其余 %d 条更早公告可加 --limit 0 查看\n", extra)
	}
}

func renderFullPostLine(w io.Writer, st *store.Store, p *store.Post, scopedGoalID string) {
	pin := ""
	if p.Pinned {
		pin = "📌"
	}
	var meta []string
	meta = append(meta, postKindLabel(p.Kind))
	if p.Status == store.PostResolved {
		meta = append(meta, "已关闭")
	}
	if scopedGoalID == "" && p.GoalID != "" {
		meta = append(meta, st.GoalLabel(p.GoalID))
	} else if p.GoalID == "" {
		meta = append(meta, "全局")
	}
	if len(p.Refs) > 0 {
		meta = append(meta, "关联:"+strings.Join(p.Refs, ","))
	}
	if p.By != "" {
		meta = append(meta, "by:"+p.By)
	}
	if age := store.FormatRelativeAge(p.CreatedAt); age != "" {
		meta = append(meta, age)
	}
	fmt.Fprintf(w, "  %s%s %s [%s]\n", pin, postKindGlyph(p.Kind), p.ID, strings.Join(meta, " | "))
	fmt.Fprintf(w, "      %s\n", p.Message)
	if p.Resolution != "" {
		fmt.Fprintf(w, "      关闭说明: %s\n", p.Resolution)
	}
}

// RenderPostDetail prints full details for a single board post (`expnote show B#`).
func RenderPostDetail(w io.Writer, st *store.Store, p *store.Post) {
	scope := "全局"
	if p.GoalID != "" {
		scope = st.GoalLabel(p.GoalID)
	}
	fmt.Fprintf(w, "%s [公告 · %s | %s]: %s\n", p.ID, postKindLabel(p.Kind), scope, p.Message)
	fmt.Fprintf(w, "  状态: %s%s\n", p.Status, boolStr(p.Pinned, " | 📌已置顶"))
	if p.By != "" {
		fmt.Fprintf(w, "  发布者: %s\n", p.By)
	}
	if len(p.Refs) > 0 {
		fmt.Fprintf(w, "  关联对象: %s\n", strings.Join(p.Refs, ", "))
	}
	if p.Resolution != "" {
		fmt.Fprintf(w, "  关闭说明: %s\n", p.Resolution)
	}
}
