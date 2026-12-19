package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/liuzhengdong/expnote/internal/store"
)

const (
	ExitOK    = 0
	ExitError = 1
	ExitGate  = 2
)

// Run executes the CLI with the given args (excluding argv[0]) and returns an exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	filePath, rest, err := extractGlobalFileFlag(args)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	if len(rest) == 0 {
		return cmdStatus(filePath, nil, stdout, stderr)
	}

	sub := rest[0]
	subArgs := rest[1:]

	switch sub {
	case "help", "-h", "--help":
		printHelp(stdout)
		return ExitOK
	case "init":
		return cmdInit(filePath, subArgs, stdout, stderr)
	case "status", "st":
		return cmdStatus(filePath, subArgs, stdout, stderr)
	case "scene", "scenes":
		return cmdScene(filePath, subArgs, stdout, stderr)
	case "delta", "deltas":
		return cmdDelta(filePath, subArgs, stdout, stderr)
	case "route":
		return cmdRoute(filePath, subArgs, stdout, stderr)
	case "flaw":
		return cmdFlaw(filePath, subArgs, stdout, stderr)
	case "log":
		return cmdLog(filePath, subArgs, stdout, stderr)
	case "tag":
		return cmdTag(filePath, subArgs, stdout, stderr)
	case "spark":
		return cmdSpark(filePath, subArgs, stdout, stderr)
	case "audit":
		return cmdAudit(filePath, subArgs, stdout, stderr)
	case "mode":
		return cmdMode(filePath, subArgs, stdout, stderr)
	case "decide":
		return cmdDecide(filePath, subArgs, stdout, stderr)
	case "show":
		return cmdShow(filePath, subArgs, stdout, stderr)
	case "alpha":
		return cmdAlpha(subArgs, stdout, stderr)
	default:
		if strings.HasPrefix(sub, "-") {
			return cmdStatus(filePath, rest, stdout, stderr)
		}
		fmt.Fprintf(stderr, "未知命令 %q，运行 expnote help 查看用法\n", sub)
		return ExitError
	}
}

func extractGlobalFileFlag(args []string) (string, []string, error) {
	var filePath string
	var rest []string
	afterDashDash := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if afterDashDash {
			rest = append(rest, a)
			continue
		}
		if a == "--" {
			afterDashDash = true
			rest = append(rest, a)
			continue
		}
		if a == "--file" || a == "-f" {
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("%s 需要指定文件路径", a)
			}
			filePath = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--file=") {
			filePath = strings.TrimPrefix(a, "--file=")
			continue
		}
		if strings.HasPrefix(a, "-f=") {
			filePath = strings.TrimPrefix(a, "-f=")
			continue
		}
		rest = append(rest, a)
	}
	return filePath, rest, nil
}

// reorderArgs moves known flags before positional arguments so Go's flag.FlagSet
// accepts flags written after positional args.
func reorderArgs(args []string, boolFlags, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			name := strings.TrimLeft(a, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				name = name[:eq]
				if boolFlags[name] || valueFlags[name] {
					flags = append(flags, a)
					continue
				}
			} else {
				if boolFlags[name] {
					flags = append(flags, a)
					continue
				}
				if valueFlags[name] {
					flags = append(flags, a)
					if i+1 < len(args) {
						flags = append(flags, args[i+1])
						i++
					}
					continue
				}
			}
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

func cmdInit(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	maxDepth := fs.Int("max-depth", store.DefaultMaxDepth, "单条路线上未解决矛盾/补丁链最大深度")
	maxStall := fs.Int("max-stall", store.DefaultMaxStall, "同节点连续无进展告警阈值")
	maxRouteRuns := fs.Int("max-route-runs", store.DefaultMaxRouteRuns, "0->1 期单条路线累计探索轮次硬上限（到期须 freeze 成基线或 abandon，禁自批 continue）")
	wildRouteRuns := fs.Int("wild-route-runs", store.DefaultWildRouteRuns, "wild 癫狂模式单物种闪电试错轮次硬上限（默认 2 轮 S 档）")
	mode := fs.String("mode", store.ModeNormal, "探索模式: normal(常规严审) | wild(癫狂求新)")
	maxParadigmRoutes := fs.Int("max-paradigm-routes", store.DefaultMaxParadigmRoutes, "0->1 期连续封存/排除多少条路线后强制触发三阶破框物理不变件审计")
	stalePotential := fs.Int("stale-potential", store.DefaultStalePotential, "高潜力方向搁置提醒轮数")
	force := fs.Bool("force", false, "若已存在笔记本则覆盖重建")

	ordered := reorderArgs(args,
		map[string]bool{"force": true, "h": true, "help": true},
		map[string]bool{"max-depth": true, "max-stall": true, "max-route-runs": true, "wild-route-runs": true, "mode": true, "max-paradigm-routes": true, "stale-potential": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	goal := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if goal == "" {
		fmt.Fprintln(stderr, "用法: expnote init \"研究总目标\" [--max-depth 3] [--max-stall 3]")
		return ExitError
	}

	targetPath, err := store.InitTargetPath(filePath, "")
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if !*force {
		if _, err := os.Stat(targetPath); err == nil {
			fmt.Fprintf(stderr, "错误: %s 已存在（如需重建请传 --force）\n", targetPath)
			return ExitError
		}
	}

	nb, err := store.NewNotebook(store.InitOptions{
		Goal:              goal,
		Mode:              *mode,
		MaxDepth:          *maxDepth,
		MaxStall:          *maxStall,
		MaxRouteRuns:      *maxRouteRuns,
		WildRouteRuns:     *wildRouteRuns,
		MaxParadigmRoutes: *maxParadigmRoutes,
		StalePotential:    *stalePotential,
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if err := store.Save(targetPath, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已初始化实验笔记本: %s\n\n", targetPath)
	RenderOverviewWithOptions(stdout, nb, RenderOptions{ForceAlpha: true})
	return ExitOK
}

func cmdStatus(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "存在严重门禁告警时返回退出码 2")
	all := fs.Bool("all", false, "展开已排除路线和已放弃矛盾的历史子树")

	ordered := reorderArgs(args, map[string]bool{"check": true, "all": true, "h": true, "help": true}, nil)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	_, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	RenderOverviewWithOptions(stdout, nb, RenderOptions{ExpandClosed: *all})
	if *check {
		for _, a := range nb.Alerts() {
			if a.Code == "REVIEW_REQUIRED" || a.Code == "DEPTH_LIMIT" || a.Code == "ROUTE_CAP_REACHED" || a.Code == "PREMISE_AUDIT_REQUIRED" || a.Code == "PARADIGM_SHIFT_REQUIRED" {
				return ExitGate
			}
		}
	}
	return ExitOK
}

func cmdRoute(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("route", flag.ContinueOnError)
	fs.SetOutput(stderr)
	solves := fs.String("solves", "", "绕开哪条旧路线的什么核心矛盾或天花板")
	e2e := fs.String("e2e", "", "该路线如何端到端接回总目标（留空则标为雏形）")
	ceiling := fs.String("ceiling", "", "架构天花板自检：修到100分时它是否真正具备目标核心能力，而非隔离补丁路由器")
	breaks := fs.String("breaks", "", "三阶破框声明：物理打破前几条封闭路线哪项共享不变件（如抛弃冻结旧骨干/旧外挂接口）")
	novelty := fs.String("novelty", "", "WILD 模式必填：剥掉现成模块名后，真正新造了什么数学/物理计算动力学")
	taboo := fs.String("taboo", "", "WILD 模式必填：本次故意踩碎了哪条主流教条（如禁外层AdamW/禁全局反传/禁softmax）")
	hybrid := fs.String("hybrid", "", "跨物种暴力杂交来源（如 R1+R3 或 统计物理+发育生物）")
	scenes := fs.String("scenes", "", "该路线瞄准的具体场景/现象锚点 ID（逗号分隔，如 S1,S2）")
	deltas := fs.String("deltas", "", "该路线复用的本仓正向小武器 ID（逗号分隔，如 D1,D2）")
	tag := fs.String("tag", "", "标签: potential | interesting")
	why := fs.String("why", "", "标注高潜力/有趣的理由")
	candidate := fs.Bool("candidate", false, "登记为备选路线，不切换当前焦点")

	ordered := reorderArgs(args,
		map[string]bool{"candidate": true, "h": true, "help": true},
		map[string]bool{"solves": true, "e2e": true, "ceiling": true, "breaks": true, "novelty": true, "taboo": true, "hybrid": true, "scenes": true, "deltas": true, "tag": true, "why": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if title == "" {
		fmt.Fprintln(stderr, "用法: expnote route \"技术路线构想\" [--scenes S1,S2] [--deltas D1,D2] [--novelty \"新机制\"] [--taboo \"踩碎教条\"] [--hybrid \"R1+R3\"] [--breaks \"打破的物理不变件\"] [--solves \"绕开什么矛盾\"] [--e2e \"如何接回总目标\"] [--ceiling \"架构天花板自检\"] [--tag potential|interesting --why \"...\"] [--candidate]")
		return ExitError
	}

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	it, err := nb.AddRoute(store.AddRouteOptions{
		Title:     title,
		Solves:    *solves,
		EndToEnd:  *e2e,
		Ceiling:   *ceiling,
		Breaks:    *breaks,
		Novelty:   *novelty,
		Taboo:     *taboo,
		Hybrid:    *hybrid,
		Scenes:    *scenes,
		Deltas:    *deltas,
		Tag:       *tag,
		TagWhy:    *why,
		Candidate: *candidate,
	})
	if err != nil {
		return handleRuleError(err, nb, stdout, stderr)
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已立路线 %s: %s\n\n", it.ID, it.Title)
	RenderOverviewWithOptions(stdout, nb, RenderOptions{ForceAlpha: true})
	return ExitOK
}

func cmdFlaw(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("flaw", flag.ContinueOnError)
	fs.SetOutput(stderr)
	under := fs.String("under", "", "所属路线或上层矛盾 ID (R# 或 F#)")
	tag := fs.String("tag", "", "标签: potential | interesting")
	why := fs.String("why", "", "标注高潜力/有趣的理由")
	noFocus := fs.Bool("no-focus", false, "仅记录不切换当前焦点")

	ordered := reorderArgs(args,
		map[string]bool{"no-focus": true, "h": true, "help": true},
		map[string]bool{"under": true, "tag": true, "why": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if title == "" || strings.TrimSpace(*under) == "" {
		fmt.Fprintln(stderr, "用法: expnote flaw \"核心矛盾或攻关问题\" --under <R#|F#> [--tag potential|interesting --why \"...\"] [--no-focus]")
		return ExitError
	}

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	it, err := nb.AddFlaw(store.AddFlawOptions{
		Title:   title,
		UnderID: *under,
		Tag:     *tag,
		TagWhy:  *why,
		NoFocus: *noFocus,
	})
	if err != nil {
		return handleRuleError(err, nb, stdout, stderr)
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已记录矛盾 %s (under %s): %s\n\n", it.ID, it.ParentID, it.Title)
	RenderOverview(stdout, nb)
	return ExitOK
}

func cmdLog(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("log", flag.ContinueOnError)
	fs.SetOutput(stderr)
	effect := fs.String("effect", "", "实验证据效应: support | refute | inconclusive")
	cost := fs.String("cost", store.CostS, "实验成本档位: S(快探针) | M(中等验证) | L(重算力/正式卷)")
	scenes := fs.String("scenes", "", "本次实验触及/探测的具体场景 ID（逗号分隔，如 S1,S2）")
	emerges := fs.String("emerges", "", "本次正向实验证实已涌现的具体场景 ID（逗号分隔，仅配合 support）")
	sparks := fs.String("sparks", "", "顺手向另一路线/节点挂一条跨路火花（目标 ID，如 R3）")
	sparkNote := fs.String("spark-note", "", "跨路火花说明（省略时默认复用本次实验结论）")
	resolve := fs.Bool("resolve", false, "标记该矛盾已解决或该路线已跑通目标（仅配合 support）")
	quiet := fs.Bool("quiet", false, "不自动附带打印全局总览")

	ordered := reorderArgs(args,
		map[string]bool{"resolve": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"effect": true, "cost": true, "scenes": true, "emerges": true, "sparks": true, "spark-note": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 2 || strings.TrimSpace(*effect) == "" {
		fmt.Fprintln(stderr, "用法: expnote log <R#|F#> \"做了什么与结果\" --effect support|refute|inconclusive [--cost S|M|L] [--scenes S1] [--emerges S1] [--resolve]")
		return ExitError
	}
	itemID := pos[0]
	summary := strings.TrimSpace(strings.Join(pos[1:], " "))

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	res, err := nb.LogRun(store.LogOptions{
		ItemID:  itemID,
		Summary: summary,
		Effect:  *effect,
		Cost:    *cost,
		Scenes:  *scenes,
		Emerges: *emerges,
		Resolve: *resolve,
	})
	if err != nil {
		return handleRuleError(err, nb, stdout, stderr)
	}
	var sparkMsg string
	if strings.TrimSpace(*sparks) != "" {
		note := strings.TrimSpace(*sparkNote)
		if note == "" {
			note = summary
		}
		target, sp, sErr := nb.AddSpark(*sparks, res.Item.ID, note)
		if sErr != nil {
			return handleRuleError(sErr, nb, stdout, stderr)
		}
		sparkMsg = fmt.Sprintf("💡 已挂跨路火花: %s -> %s（%s）\n", sp.FromID, target.ID, sp.Note)
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	resolvedText := ""
	if res.Run.Resolved {
		resolvedText = " (已标为 resolved)"
	}
	fmt.Fprintf(stdout, "已记录 Run #%d -> %s [%s | %s]%s: %s\n", res.Run.Seq, res.Item.ID, res.Run.Effect, res.Run.EffectiveCost(), resolvedText, res.Run.Summary)
	if len(res.EmergedScenes) > 0 {
		fmt.Fprintf(stdout, "✓ 已证实具体场景涌现: %s\n", strings.Join(res.EmergedScenes, ", "))
	}
	if sparkMsg != "" {
		fmt.Fprint(stdout, sparkMsg)
	}
	if res.BudgetWarning != "" {
		fmt.Fprintf(stdout, "⚠ %s\n", res.BudgetWarning)
	}
	if res.TriggeredReview {
		fmt.Fprintf(stdout, "⚠ %s 已触发审查红灯：%s\n", res.Item.ID, res.Item.ReviewReason)
	}
	if !*quiet {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, nb)
	}
	if res.TriggeredReview {
		return ExitGate
	}
	return ExitOK
}

func cmdTag(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tag", flag.ContinueOnError)
	fs.SetOutput(stderr)
	why := fs.String("why", "", "标注高潜力/有趣的理由")

	ordered := reorderArgs(args,
		map[string]bool{"h": true, "help": true},
		map[string]bool{"why": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 2 {
		fmt.Fprintln(stderr, "用法: expnote tag <R#|F#> <potential|interesting|none> [--why \"理由\"]")
		return ExitError
	}

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	it, err := nb.TagItem(pos[0], pos[1], *why)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if it.Tag == store.TagNone {
		fmt.Fprintf(stdout, "已清除 %s 的标签\n\n", it.ID)
	} else {
		fmt.Fprintf(stdout, "已将 %s 标记为 %s（%s）\n\n", it.ID, it.Tag, it.TagWhy)
	}
	RenderOverview(stdout, nb)
	return ExitOK
}

func cmdSpark(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("spark", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "提供灵感的来源节点 ID（如 F9）")
	dismiss := fs.Bool("dismiss", false, "将该火花标记为已证伪并熄灭")

	ordered := reorderArgs(args,
		map[string]bool{"dismiss": true, "h": true, "help": true},
		map[string]bool{"from": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 2 || strings.TrimSpace(*from) == "" {
		fmt.Fprintln(stderr, "用法: expnote spark <目标R#|F#> --from <来源R#|F#> \"为什么可能解决目标矛盾\" [--dismiss]")
		return ExitError
	}
	targetID := pos[0]
	note := strings.TrimSpace(strings.Join(pos[1:], " "))

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	if *dismiss {
		target, err := nb.DismissSpark(targetID, *from, note)
		if err != nil {
			return handleRuleError(err, nb, stdout, stderr)
		}
		if err := store.Save(path, nb); err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "已证伪并熄灭火花 (%s -> %s): %s\n\n", strings.ToUpper(*from), target.ID, note)
		RenderOverview(stdout, nb)
		return ExitOK
	}

	target, sp, err := nb.AddSpark(targetID, *from, note)
	if err != nil {
		return handleRuleError(err, nb, stdout, stderr)
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "💡 已挂跨路火花: %s -> %s（%s）\n\n", sp.FromID, target.ID, sp.Note)
	RenderOverview(stdout, nb)
	return ExitOK
}

func cmdAudit(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	invariants := fs.String("invariants", "", "从源码/checkpoint 抽出的前几条封闭路线物理共享不变件")
	bottleneck := fs.String("bottleneck", "", "前几条路线共同未打穿的核心硬指标/痛点")
	by := fs.String("by", "", "审计者（推荐由冷面证伪官如 codex 执行）")

	ordered := reorderArgs(args,
		map[string]bool{"h": true, "help": true},
		map[string]bool{"invariants": true, "bottleneck": true, "by": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	audit, err := nb.AddPremiseAudit(store.PremiseAuditOptions{
		SharedInvariants: *invariants,
		CommonBottleneck: *bottleneck,
		Auditor:          *by,
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已记录三阶破框物理不变件审计 #%d（覆盖 %s）\n  共享不变件: %s\n  共同痛点:   %s\n\n",
		audit.Seq, strings.Join(audit.Routes, ", "), audit.SharedInvariants, audit.CommonBottleneck)
	RenderOverviewWithOptions(stdout, nb, RenderOptions{ForceAlpha: true})
	return ExitOK
}

func cmdMode(filePath string, args []string, stdout, stderr io.Writer) int {
	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if len(args) == 0 {
		fmt.Fprintf(stdout, "当前模式: %s（切换命令: expnote mode wild | expnote mode normal）\n", nb.EffectiveMode())
		if nb.IsWild() {
			fmt.Fprintf(stdout, "⚡ 当前跨学科挑衅: %s\n", nb.WildProvocation())
		}
		return ExitOK
	}
	mode, err := nb.SetMode(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if mode == store.ModeWild {
		fmt.Fprintf(stdout, "⚡ 已切入癫狂探索模式（WILD）：强制 --novelty + --taboo 防乐高门禁，单物种 %d 轮 S 档闪电验生命体征，允许暂输 SOTA！\n\n", nb.EffectiveMaxRouteRuns())
	} else {
		fmt.Fprintf(stdout, "已切回常规严审模式（NORMAL）：单路线 %d 轮赛马配额，按全指标正面撞 SOTA。\n\n", nb.EffectiveMaxRouteRuns())
	}
	RenderOverview(stdout, nb)
	return ExitOK
}

func cmdDecide(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("decide", flag.ContinueOnError)
	fs.SetOutput(stderr)
	to := fs.String("to", "", "switch 或 backtrack 的目标节点 ID")
	from := fs.String("from", "", "revive 复活所依据的新证据来源节点 ID")
	budget := fs.Int("budget", 0, "continue(1..5) 或 revive(默认1, 最多2) 允许的实验轮数")
	stopIf := fs.String("stop-if", "", "continue 或 revive 承诺的可证伪止损条件")
	reason := fs.String("reason", "", "本次决策理由")
	lesson := fs.String("lesson", "", "abandon 排除死因或 freeze 封存基线时的实测战绩与架构天花板")

	ordered := reorderArgs(args,
		map[string]bool{"h": true, "help": true},
		map[string]bool{"to": true, "from": true, "budget": true, "stop-if": true, "reason": true, "lesson": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 2 {
		fmt.Fprintln(stderr, "用法: expnote decide <R#|F#> <continue|switch|backtrack|freeze|abandon|revive> [--to <ID>] [--from <ID>] [--budget N --stop-if \"...\"] [--lesson \"...\"] [--reason \"...\"]")
		return ExitError
	}

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	dec, err := nb.Decide(store.DecideOptions{
		ItemID:   pos[0],
		Action:   pos[1],
		TargetID: *to,
		FromID:   *from,
		Budget:   *budget,
		StopIf:   *stopIf,
		Reason:   *reason,
		Lesson:   *lesson,
	})
	if err != nil {
		return handleRuleError(err, nb, stdout, stderr)
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已记录决策 #%d: %s -> %s", dec.Seq, dec.ItemID, dec.Action)
	if dec.TargetID != "" {
		if dec.Action == store.DecisionRevive {
			fmt.Fprintf(stdout, " (凭 %s 复活试用)", dec.TargetID)
		} else {
			fmt.Fprintf(stdout, " (目标 %s)", dec.TargetID)
		}
	}
	if dec.Budget > 0 {
		fmt.Fprintf(stdout, " (预算 %d 轮, 止损: %s)", dec.Budget, dec.StopIf)
	}
	fmt.Fprintf(stdout, "\n\n")
	RenderOverview(stdout, nb)
	return ExitOK
}

func cmdScene(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("scene", flag.ContinueOnError)
	fs.SetOutput(stderr)
	obs := fs.String("obs", "", "观察到的现实/人类现象或现有模型痛点")
	expect := fs.String("expect", "", "期望系统涌现出的目标行为")
	titleFlag := fs.String("title", "", "更新已有场景的标题（配合 S# 使用）")
	emerge := fs.Bool("emerge", false, "标记指定场景已实测涌现（配合 S# 使用）")
	by := fs.String("by", "", "标记已涌现时的验证路线或矛盾 ID（如 R3）")
	evidence := fs.String("evidence", "", "标记已涌现时的实测证据，或归档原因")
	retire := fs.Bool("retire", false, "归档指定场景（从默认总览隐藏，保留历史）")
	reopen := fs.Bool("reopen", false, "将已涌现或已归档场景恢复为待验证")
	all := fs.Bool("all", false, "查看列表时包含已归档场景")
	quiet := fs.Bool("quiet", false, "修改后不自动附带打印全局总览")

	ordered := reorderArgs(args,
		map[string]bool{"emerge": true, "retire": true, "reopen": true, "all": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"obs": true, "expect": true, "title": true, "by": true, "evidence": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

	pos := fs.Args()
	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	// No positional args and no mutation flags => list scenes.
	if len(pos) == 0 && !visited["title"] && !visited["obs"] && !visited["expect"] && !*emerge && !*retire && !*reopen {
		RenderSceneList(stdout, nb, *all)
		return ExitOK
	}

	// Check mutually exclusive state transitions.
	stateActions := 0
	if *emerge {
		stateActions++
	}
	if *retire {
		stateActions++
	}
	if *reopen {
		stateActions++
	}
	if stateActions > 1 {
		fmt.Fprintln(stderr, "错误: --emerge、--retire 与 --reopen 不能同时使用")
		return ExitError
	}

	// Branch 1: Targeting an existing scene ID (e.g. `expnote scene S1 ...`).
	if len(pos) > 0 && store.IsSceneIDFormat(pos[0]) {
		sceneID := pos[0]
		extraText := strings.TrimSpace(strings.Join(pos[1:], " "))

		if *emerge {
			ev := strings.TrimSpace(*evidence)
			if ev == "" {
				ev = extraText
			}
			sc, err := nb.MarkSceneEmerged(sceneID, *by, ev)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			if err := store.Save(path, nb); err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			bySuffix := ""
			if sc.VerifiedBy != "" {
				bySuffix = fmt.Sprintf("（由 %s 验证）", sc.VerifiedBy)
			}
			fmt.Fprintf(stdout, "✓ 已标记场景 %s 涌现%s: %s\n", sc.ID, bySuffix, sc.Title)
			if !*quiet {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, nb)
			}
			return ExitOK
		}

		if *retire {
			reason := strings.TrimSpace(*evidence)
			if reason == "" {
				reason = extraText
			}
			sc, err := nb.RetireScene(sceneID, reason)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			if err := store.Save(path, nb); err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			fmt.Fprintf(stdout, "已归档场景 %s: %s\n", sc.ID, sc.Title)
			if !*quiet {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, nb)
			}
			return ExitOK
		}

		if *reopen {
			sc, err := nb.ReopenScene(sceneID)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			if err := store.Save(path, nb); err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			fmt.Fprintf(stdout, "已恢复场景 %s 为待验证: %s\n", sc.ID, sc.Title)
			if !*quiet {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, nb)
			}
			return ExitOK
		}

		// Bare `expnote scene S1` with no edit flags => show detail view.
		if !visited["title"] && !visited["obs"] && !visited["expect"] && extraText == "" {
			sc := nb.FindScene(sceneID)
			if sc == nil {
				fmt.Fprintf(stderr, "错误: 未找到具体场景 %q\n", sceneID)
				return ExitError
			}
			RenderSceneDetail(stdout, nb, sc)
			return ExitOK
		}

		sc, err := nb.UpdateScene(store.UpdateSceneOptions{
			ID:          sceneID,
			Title:       *titleFlag,
			Observed:    *obs,
			Expected:    *expect,
			SetTitle:    visited["title"],
			SetObserved: visited["obs"],
			SetExpected: visited["expect"],
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		if err := store.Save(path, nb); err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "已更新场景 %s: %s\n", sc.ID, sc.Title)
		if !*quiet {
			fmt.Fprintln(stdout)
			RenderOverview(stdout, nb)
		}
		return ExitOK
	}

	// Branch 2: Creating a new scene.
	if *emerge || *retire || *reopen || visited["by"] {
		fmt.Fprintln(stderr, "用法: expnote scene <S#> --emerge [--by R#] [--evidence \"...\"] | --retire [\"原因\"] | --reopen")
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(pos, " "))
	if title == "" {
		title = strings.TrimSpace(*titleFlag)
	}
	if title == "" {
		fmt.Fprintln(stderr, "用法: expnote scene \"场景标题或观察\" [--obs \"观察到的现象/痛点\"] [--expect \"期望涌现的行为\"]")
		return ExitError
	}
	sc, err := nb.AddScene(store.AddSceneOptions{
		Title:    title,
		Observed: *obs,
		Expected: *expect,
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已记录具体场景 %s: %s\n", sc.ID, sc.Title)
	if !*quiet {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, nb)
	}
	return ExitOK
}

func cmdDelta(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("delta", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "拆解出来的来源路线或矛盾 ID（如 R1、F3）")
	gain := fs.String("gain", "", "实测收益/为什么这个小机制很厉害")
	scope := fs.String("scope", "", "诚实适用边界/注意事项")
	codeRef := fs.String("code", "", "源码/模块/commit 复用入口（如 src/mem.py:42）")
	titleFlag := fs.String("title", "", "更新已有小武器的名称（配合 D# 使用）")
	promote := fs.Bool("promote", false, "将已打赢公开强基线的本仓小武器一键晋升至公共库 proven_deltas（配合 D# 使用）")
	key := fs.String("key", "", "晋升至公共库时的 delta_key（如 ALPHA-XXX）")
	domain := fs.String("domain", "", "晋升至公共库时的领域标签（如 streaming-memory）")
	beats := fs.String("beats", "", "晋升至公共库时明确打赢的公开强基线")
	project := fs.String("project", "", "晋升至公共库时的来源项目名（省略则自动取笔记本目录名）")
	ourDelta := fs.String("our-delta", "", "晋升至公共库时的机制描述（省略则复用 D# 标题）")
	retire := fs.Bool("retire", false, "归档该小武器（如被更简洁方案替代或更严苛考场证伪）")
	reopen := fs.Bool("reopen", false, "将已归档的小武器恢复为活跃待复用")
	reason := fs.String("reason", "", "归档原因")
	all := fs.Bool("all", false, "查看列表时包含已归档小武器")
	quiet := fs.Bool("quiet", false, "修改后不自动附带打印全局总览")

	ordered := reorderArgs(args,
		map[string]bool{"promote": true, "retire": true, "reopen": true, "all": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"from": true, "gain": true, "scope": true, "code": true, "title": true, "key": true, "domain": true, "beats": true, "project": true, "our-delta": true, "reason": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

	pos := fs.Args()
	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	// No positional args and no mutation flags => list local deltas.
	if len(pos) == 0 && !visited["title"] && !visited["from"] && !visited["gain"] && !visited["scope"] && !visited["code"] && !*promote && !*retire && !*reopen {
		RenderDeltaList(stdout, nb, *all)
		return ExitOK
	}

	stateActions := 0
	if *promote {
		stateActions++
	}
	if *retire {
		stateActions++
	}
	if *reopen {
		stateActions++
	}
	if stateActions > 1 {
		fmt.Fprintln(stderr, "错误: --promote、--retire 与 --reopen 不能同时使用")
		return ExitError
	}

	// Branch 1: Targeting an existing Delta ID (e.g. `expnote delta D1 ...`).
	if len(pos) > 0 && store.IsDeltaIDFormat(pos[0]) {
		deltaID := pos[0]
		extraText := strings.TrimSpace(strings.Join(pos[1:], " "))

		if *promote {
			d, pd, err := nb.PromoteDelta(store.PromoteDeltaOptions{
				DeltaID:       deltaID,
				DeltaKey:      *key,
				Domain:        *domain,
				SourceProject: *project,
				BeatsBaseline: *beats,
				OurDelta:      *ourDelta,
				ProvenGain:    *gain,
				ValidScope:    *scope,
				CodeRef:       *codeRef,
				NotebookPath:  path,
			})
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			if err := store.Save(path, nb); err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			fmt.Fprintf(stdout, "◆ 已将 %s 晋升并回读核验写入公共库 proven_deltas: %s [%s]\n  胜过基线: %s\n",
				d.ID, pd.DeltaKey, pd.Domain, pd.BeatsBaseline)
			if !*quiet {
				fmt.Fprintln(stdout)
				RenderOverviewWithOptions(stdout, nb, RenderOptions{ForceAlpha: true})
			}
			return ExitOK
		}

		if *retire {
			note := strings.TrimSpace(*reason)
			if note == "" {
				note = extraText
			}
			d, err := nb.RetireDelta(deltaID, note)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			if err := store.Save(path, nb); err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			fmt.Fprintf(stdout, "已归档正向增量 %s: %s\n", d.ID, d.Title)
			if !*quiet {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, nb)
			}
			return ExitOK
		}

		if *reopen {
			d, err := nb.ReopenDelta(deltaID)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			if err := store.Save(path, nb); err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			fmt.Fprintf(stdout, "已恢复正向增量 %s 为活跃待复用: %s\n", d.ID, d.Title)
			if !*quiet {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, nb)
			}
			return ExitOK
		}

		// Bare `expnote delta D1` with no edit flags => show detail view.
		if !visited["title"] && !visited["from"] && !visited["gain"] && !visited["scope"] && !visited["code"] && extraText == "" {
			d := nb.FindDelta(deltaID)
			if d == nil {
				fmt.Fprintf(stderr, "错误: 未找到本仓正向增量 %q\n", deltaID)
				return ExitError
			}
			RenderDeltaDetail(stdout, nb, d)
			return ExitOK
		}

		d, err := nb.UpdateDelta(store.UpdateDeltaOptions{
			ID:         deltaID,
			Title:      *titleFlag,
			FromID:     *from,
			Gain:       *gain,
			Scope:      *scope,
			CodeRef:    *codeRef,
			SetTitle:   visited["title"],
			SetFromID:  visited["from"],
			SetGain:    visited["gain"],
			SetScope:   visited["scope"],
			SetCodeRef: visited["code"],
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		if err := store.Save(path, nb); err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "已更新正向增量 %s: %s\n", d.ID, d.Title)
		if !*quiet {
			fmt.Fprintln(stdout)
			RenderOverview(stdout, nb)
		}
		return ExitOK
	}

	// Branch 2: Creating a new local delta.
	if *promote || *retire || *reopen || visited["key"] || visited["domain"] || visited["beats"] {
		fmt.Fprintln(stderr, "用法: expnote delta <D#> --promote --key ALPHA-XXX --domain <领域> --beats \"打赢的公开强基线\" [--gain ... --scope ... --code ...] | --retire [\"原因\"] | --reopen")
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(pos, " "))
	if title == "" {
		title = strings.TrimSpace(*titleFlag)
	}
	if title == "" {
		fmt.Fprintln(stderr, "用法: expnote delta \"小武器/机制名称\" [--from R1] [--gain \"实测收益\"] [--scope \"适用边界\"] [--code \"源码位置\"]")
		return ExitError
	}
	d, err := nb.AddDelta(store.AddDeltaOptions{
		Title:   title,
		FromID:  *from,
		Gain:    *gain,
		Scope:   *scope,
		CodeRef: *codeRef,
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "◈ 已沉淀本仓正向小武器 %s: %s\n", d.ID, d.Title)
	if !*quiet {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, nb)
	}
	return ExitOK
}

func cmdShow(filePath string, args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "用法: expnote show <R#|F#|S#|D#>")
		return ExitError
	}
	_, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if sc := nb.FindScene(args[0]); sc != nil {
		RenderSceneDetail(stdout, nb, sc)
		return ExitOK
	}
	if d := nb.FindDelta(args[0]); d != nil {
		RenderDeltaDetail(stdout, nb, d)
		return ExitOK
	}
	it := nb.FindItem(args[0])
	if it == nil {
		fmt.Fprintf(stderr, "错误: 未找到路线、矛盾、场景或增量 %q\n", args[0])
		return ExitError
	}
	RenderItemDetail(stdout, nb, it)
	return ExitOK
}

func cmdAlpha(args []string, stdout, stderr io.Writer) int {
	filterKey := ""
	if len(args) > 0 {
		filterKey = args[0]
	}
	deltas := store.LoadProvenDeltas("")
	RenderAlphaList(stdout, deltas, filterKey)
	return ExitOK
}

func loadNotebook(filePath string) (string, *store.Notebook, error) {
	path, err := store.ResolvePath(filePath, "")
	if err != nil {
		return "", nil, err
	}
	nb, err := store.Load(path)
	if err != nil {
		return "", nil, err
	}
	return path, nb, nil
}

func handleRuleError(err error, nb *store.Notebook, stdout, stderr io.Writer) int {
	var gateErr *store.GateError
	if errors.As(err, &gateErr) {
		fmt.Fprintf(stderr, "✗ %s\n", gateErr.Error())
		fmt.Fprintln(stdout)
		RenderOverviewWithOptions(stdout, nb, RenderOptions{ForceAlpha: true})
		return ExitGate
	}
	fmt.Fprintf(stderr, "错误: %v\n", err)
	return ExitError
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `expnote - 放在实验旁边的科研路线总览笔记本 CLI

模型: Goal (+ Scenes S#) -> Route(R#) -> Flaw(F#) -> Lesson(死因) + Delta(D# 正向小武器)

用法:
  expnote [--file path]                     查看一屏科研路线总览（等价于 status）
  expnote init "研究总目标"                 在当前目录初始化 .expnote.json
          [--mode normal|wild] [--max-depth 3] [--max-stall 3] [--max-route-runs 4] [--wild-route-runs 2] [--max-paradigm-routes 3] [--stale-potential 5] [--force]
  expnote scene ["场景标题或观察"]          记录/查看锚定北极星的具体现象与目标场景 (S1, S2...)
          [--obs "观察到的现象/现有痛点"] [--expect "期望系统涌现的行为"] [--all]
  expnote scene <S#> [--title/--obs/--expect] [--emerge --by R# --evidence "..."] [--retire "原因"] [--reopen]
                                            查看、补充、标记已涌现或归档具体场景
  expnote delta ["小武器/机制名称"]         记录/查看从本仓探索中拆出的正向小武器 (D1, D2...，哪怕原路线已 abandon)
          [--from R#] [--gain "实测收益"] [--scope "适用边界"] [--code "源码入口"] [--all]
  expnote delta <D#> [--title/--from/--gain/--scope/--code] [--promote --key ALPHA-XXX --domain <领域> --beats "打赢的公开强基线"] [--retire "原因"] [--reopen]
                                            查看、补充、归档，或将打赢公开 SOTA 的本仓小武器一键晋升至公共库 proven_deltas
  expnote mode [normal|wild]                查看或切换探索模式（wild=癫狂跨学科求新模式，强制 --novelty/--taboo，2 轮 S 档闪电验活）
  expnote status [--check] [--all]          查看总览（默认折叠已排除/封存基线子树；--all 展开，--check 遇严重告警返回 2）
  expnote route "技术路线构想"              立一条冲着总目标去的路线 (R1, R2...)
          [--scenes S1,S2] [--deltas D1,D2] [--novelty "新动力学机制"] [--taboo "踩碎的主流教条"] [--hybrid "R1+R3"]
          [--breaks "打破的物理不变件"] [--solves "绕开什么旧死结"] [--e2e "如何接回总目标"] [--ceiling "架构天花板自检"]
          [--tag potential|interesting --why "..."] [--candidate]
  expnote audit --invariants "..." --bottleneck "..." [--by codex]
                                            三阶破框审计：从源码/权重抽前几条封闭路线的物理共享不变件与共同痛点
  expnote flaw "核心矛盾或攻关问题" --under <R#|F#>
          [--tag potential|interesting --why "..."] [--no-focus]
                                            在路线或上层矛盾下记录暴露的缺点/补丁攻关 (F1, F2...)
  expnote log <R#|F#> "做了什么与结果"      记录实验证据（自动附带输出全局总览与预算提示）
          --effect support|refute|inconclusive [--cost S|M|L] [--scenes S1] [--emerges S1] [--sparks <目标ID>] [--resolve] [--quiet]
  expnote tag <R#|F#> <potential|interesting|none> [--why "..."]
                                            更新高潜力/有趣标记
  expnote spark <目标ID> --from <来源ID> "说明" [--dismiss]
                                            挂跨路线灵感火花（不切焦点；--dismiss 标记假火花并熄灯）
  expnote decide <R#|F#> <continue|switch|backtrack|freeze|abandon|revive>
          [--to <ID>] [--from <ID>] [--budget N --stop-if "..."] [--lesson "..."] [--reason "..."]
                                            红灯/触顶/深挖/复活时的显式决策（freeze 封存赛马基线与 abandon 均须写 --lesson）
  expnote show <R#|F#|S#|D#>                查看单条路线、矛盾、具体场景或本仓正向小武器的完整记录与关联历史
  expnote alpha [delta_key]                 查看公共库 proven_deltas 团队超越公开基线的私有实证增量与源码入口

退出码:
  0  正常
  1  参数或读写错误
  2  触发轻门禁（补丁链过深 / 连续无进展待表态 / 红灯期换路线未写 --solves）
`)
}
