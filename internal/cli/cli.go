package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/liu-zhengdong/expnote/internal/store"
)

const (
	ExitOK    = 0
	ExitError = 1
	ExitGate  = 2
)

type globalFlags struct {
	filePath    string
	goalRef     string
	forceGlobal bool
}

// Run executes the CLI with the given args (excluding argv[0]) and returns an exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	gf, rest, err := extractGlobalFlags(args)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	if len(rest) == 0 {
		return cmdStatus(gf, nil, stdout, stderr)
	}

	sub := rest[0]
	subArgs := rest[1:]

	switch sub {
	case "help", "-h", "--help":
		printHelp(stdout)
		return ExitOK
	case "init":
		return cmdInit(gf, subArgs, stdout, stderr)
	case "goal", "goals":
		return cmdGoal(gf, subArgs, stdout, stderr)
	case "status", "st":
		return cmdStatus(gf, subArgs, stdout, stderr)
	case "scene", "scenes":
		return cmdScene(gf, subArgs, stdout, stderr)
	case "milestone", "milestones", "ms":
		return cmdMilestone(gf, subArgs, stdout, stderr)
	case "verify":
		return cmdVerify(gf, subArgs, stdout, stderr)
	case "delta", "deltas":
		return cmdDelta(gf, subArgs, stdout, stderr)
	case "clue", "clues":
		return cmdClue(gf, subArgs, stdout, stderr)
	case "scout":
		return cmdScout(gf, subArgs, stdout, stderr)
	case "route":
		return cmdRoute(gf, subArgs, stdout, stderr)
	case "idea", "ideas":
		return cmdIdea(gf, subArgs, stdout, stderr)
	case "claim":
		return cmdClaim(gf, subArgs, stdout, stderr)
	case "unclaim":
		return cmdUnclaim(gf, subArgs, stdout, stderr)
	case "flaw":
		return cmdFlaw(gf, subArgs, stdout, stderr)
	case "log":
		return cmdLog(gf, subArgs, stdout, stderr)
	case "tag":
		return cmdTag(gf, subArgs, stdout, stderr)
	case "spark":
		return cmdSpark(gf, subArgs, stdout, stderr)
	case "audit":
		return cmdAudit(gf, subArgs, stdout, stderr)
	case "mode":
		return cmdMode(gf, subArgs, stdout, stderr)
	case "decide":
		return cmdDecide(gf, subArgs, stdout, stderr)
	case "show":
		return cmdShow(gf, subArgs, stdout, stderr)
	case "alpha":
		return cmdAlpha(gf, subArgs, stdout, stderr)
	case "search":
		return cmdSearch(gf, subArgs, stdout, stderr)
	case "export":
		return cmdExport(gf, subArgs, stdout, stderr)
	case "serve", "ui":
		return cmdServe(gf, subArgs, stdout, stderr)
	case "import":
		return cmdImport(gf, subArgs, stdout, stderr)
	default:
		if strings.HasPrefix(sub, "-") {
			return cmdStatus(gf, rest, stdout, stderr)
		}
		fmt.Fprintf(stderr, "未知命令 %q，运行 expnote help 查看用法\n", sub)
		return ExitError
	}
}

func extractGlobalFlags(args []string) (globalFlags, []string, error) {
	var gf globalFlags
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
				return gf, nil, fmt.Errorf("%s 需要指定文件路径", a)
			}
			gf.filePath = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--file=") {
			gf.filePath = strings.TrimPrefix(a, "--file=")
			continue
		}
		if strings.HasPrefix(a, "-f=") {
			gf.filePath = strings.TrimPrefix(a, "-f=")
			continue
		}
		if a == "--goal" || a == "-g" {
			if i+1 >= len(args) {
				return gf, nil, fmt.Errorf("%s 需要指定目标 ID 或 slug", a)
			}
			gf.goalRef = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--goal=") {
			gf.goalRef = strings.TrimPrefix(a, "--goal=")
			continue
		}
		if strings.HasPrefix(a, "-g=") {
			gf.goalRef = strings.TrimPrefix(a, "-g=")
			continue
		}
		if a == "--global" {
			gf.forceGlobal = true
			continue
		}
		rest = append(rest, a)
	}
	return gf, rest, nil
}

// reorderArgs moves flags before positional arguments so Go's flag.FlagSet
// accepts flags written after positional args AND rejects unknown --flags
// instead of silently swallowing them into titles.
func reorderArgs(args []string, boolFlags, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if looksLikeFlag(a) {
			name := strings.TrimLeft(a, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				name = name[:eq]
				flags = append(flags, a)
				continue
			}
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
			// Unknown flag: still route into flags slice so fs.Parse rejects it explicitly.
			flags = append(flags, a)
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

func looksLikeFlag(arg string) bool {
	if len(arg) < 2 || arg[0] != '-' {
		return false
	}
	if strings.HasPrefix(arg, "--") {
		return len(arg) > 2
	}
	// Single-dash token like "-1" or "-0.5" is a negative number, not a flag.
	c := arg[1]
	if c >= '0' && c <= '9' {
		return false
	}
	return true
}

func resolveStorePath(gf globalFlags) (string, error) {
	return store.ResolveStorePath(gf.filePath)
}

func resolveActor(explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	return strings.TrimSpace(os.Getenv("EXPNOTE_ACTOR"))
}

func loadStoreReadOnly(gf globalFlags) (string, *store.Store, error) {
	path, err := resolveStorePath(gf)
	if err != nil {
		return "", nil, err
	}
	st, err := store.LoadOrNew(path)
	if err != nil {
		return "", nil, err
	}
	return path, st, nil
}

// resolveRequiredGoal resolves a goal for goal-scoped commands (route, audit, mode).
func resolveRequiredGoal(st *store.Store, gf globalFlags) (*store.GoalView, error) {
	if gf.forceGlobal {
		return nil, fmt.Errorf("该命令需要明确目标，请移除 --global 并指定 -g <G#|slug>")
	}
	g, err := st.ResolveGoal(gf.goalRef, false, "", true)
	if err != nil {
		return nil, err
	}
	if g != nil {
		return st.ViewForGoal(g), nil
	}
	active := st.ActiveGoals()
	if len(active) == 0 {
		return nil, fmt.Errorf("全局库尚无目标，请先运行 expnote goal add \"研究总目标\" [--slug name] [--dir .]")
	}
	var names []string
	for _, ag := range active {
		names = append(names, st.GoalLabel(ag.ID))
	}
	return nil, fmt.Errorf("当前目录未绑定任何目标，请通过 -g <slug> 指定目标或执行 expnote goal use <slug>（已有目标: %s）", strings.Join(names, ", "))
}

// cmdInit is a convenient alias for `expnote goal add` that binds cwd by default (unless --no-dir).
func cmdInit(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	return createGoal(gf, args, true, stdout, stderr)
}

func createGoal(gf globalFlags, args []string, defaultBindCwd bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("goal add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	slug := fs.String("slug", "", "目标短别名（如 live-mind，省略则按目录名或 G# 生成）")
	dir := fs.String("dir", "", "绑定项目目录路径（init 默认绑定当前目录，goal add 默认不绑定除非传 --dir）")
	noDir := fs.Bool("no-dir", false, "不绑定任何本地目录（纯想法/跨项目目标）")
	use := fs.Bool("use", false, "设为全局默认活跃目标（未绑定目录自动兜底）")
	maxDepth := fs.Int("max-depth", store.DefaultMaxDepth, "单条路线上未解决矛盾/补丁链最大深度")
	maxStall := fs.Int("max-stall", store.DefaultMaxStall, "同节点连续无进展告警阈值")
	maxRouteRuns := fs.Int("max-route-runs", store.DefaultMaxRouteRuns, "0->1 期单条路线累计探索轮次硬上限")
	wildRouteRuns := fs.Int("wild-route-runs", store.DefaultWildRouteRuns, "wild 癫狂模式单物种闪电试错轮次硬上限")
	mode := fs.String("mode", store.ModeNormal, "探索模式: normal | wild")
	maxParadigmRoutes := fs.Int("max-paradigm-routes", store.DefaultMaxParadigmRoutes, "连续封闭多少条路线后触发三阶破框审计")
	stalePotential := fs.Int("stale-potential", store.DefaultStalePotential, "高潜力方向搁置提醒轮数")

	ordered := reorderArgs(args,
		map[string]bool{"no-dir": true, "use": true, "h": true, "help": true},
		map[string]bool{"slug": true, "dir": true, "max-depth": true, "max-stall": true, "max-route-runs": true, "wild-route-runs": true, "mode": true, "max-paradigm-routes": true, "stale-potential": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if title == "" {
		fmt.Fprintln(stderr, "用法: expnote goal add \"研究总目标\" [--slug name] [--dir .] [--mode normal|wild] [--use]")
		return ExitError
	}

	var dirs []string
	if !*noDir {
		if strings.TrimSpace(*dir) != "" {
			dirs = append(dirs, *dir)
		} else if defaultBindCwd {
			if cwd, err := os.Getwd(); err == nil {
				dirs = append(dirs, cwd)
			}
		}
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	var created *store.Goal
	st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
		g, err := st.AddGoal(store.AddGoalOptions{
			Title:             title,
			Slug:              *slug,
			Dirs:              dirs,
			Mode:              *mode,
			MaxDepth:          *maxDepth,
			MaxStall:          *maxStall,
			MaxRouteRuns:      *maxRouteRuns,
			WildRouteRuns:     *wildRouteRuns,
			MaxParadigmRoutes: *maxParadigmRoutes,
			StalePotential:    *stalePotential,
			SetActive:         *use,
		})
		if err != nil {
			return false, err
		}
		created = g
		return true, nil
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	fmt.Fprintf(stdout, "已创建目标 %s (全局库: %s)\n\n", st.GoalLabel(created.ID), compactHomePath(path))
	RenderOverviewWithOptions(stdout, st.ViewForGoal(created), RenderOptions{ForceAlpha: true})
	return ExitOK
}

func cmdGoal(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, st, err := loadStoreReadOnly(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		RenderGlobalOverview(stdout, st, false)
		return ExitOK
	}

	sub := args[0]
	rest := args[1:]
	switch sub {
	case "ls", "list":
		fs := flag.NewFlagSet("goal list", flag.ContinueOnError)
		fs.SetOutput(stderr)
		all := fs.Bool("all", false, "包含已归档目标")
		if err := fs.Parse(reorderArgs(rest, map[string]bool{"all": true}, nil)); err != nil {
			return ExitError
		}
		_, st, err := loadStoreReadOnly(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		RenderGlobalOverview(stdout, st, *all)
		return ExitOK

	case "add", "new":
		return createGoal(gf, rest, false, stdout, stderr)

	case "use":
		if len(rest) < 1 {
			fmt.Fprintln(stderr, "用法: expnote goal use <G#|slug|none>")
			return ExitError
		}
		path, err := resolveStorePath(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		var target *store.Goal
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			g, err := st.SetActiveGoal(rest[0])
			if err != nil {
				return false, err
			}
			target = g
			return true, nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		if target == nil {
			fmt.Fprintln(stdout, "已清除全局默认目标（未绑定目录将显示全局多目标总览）")
		} else {
			fmt.Fprintf(stdout, "已将默认目标设为 %s: %s\n", st.GoalLabel(target.ID), target.Title)
		}
		return ExitOK

	case "bind":
		if len(rest) < 1 {
			fmt.Fprintln(stderr, "用法: expnote goal bind <G#|slug> [目录路径，省略默认当前目录]")
			return ExitError
		}
		dir := ""
		if len(rest) >= 2 {
			dir = rest[1]
		}
		path, err := resolveStorePath(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		var g *store.Goal
		var bound string
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			var bErr error
			g, bound, bErr = st.BindDir(rest[0], dir)
			return bErr == nil, bErr
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "已将目录 %s 绑定到目标 %s\n", compactHomePath(bound), st.GoalLabel(g.ID))
		return ExitOK

	case "unbind":
		if len(rest) < 1 {
			fmt.Fprintln(stderr, "用法: expnote goal unbind <G#|slug> [目录路径，省略默认当前目录]")
			return ExitError
		}
		dir := ""
		if len(rest) >= 2 {
			dir = rest[1]
		}
		path, err := resolveStorePath(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		var g *store.Goal
		var unbound string
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			var uErr error
			g, unbound, uErr = st.UnbindDir(rest[0], dir)
			return uErr == nil, uErr
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "已解除目录 %s 与目标 %s 的绑定\n", compactHomePath(unbound), st.GoalLabel(g.ID))
		return ExitOK

	case "archive", "pause", "reopen":
		if len(rest) < 1 {
			fmt.Fprintf(stderr, "用法: expnote goal %s <G#|slug>\n", sub)
			return ExitError
		}
		status := store.GoalActive
		if sub == "archive" {
			status = store.GoalArchived
		} else if sub == "pause" {
			status = store.GoalPaused
		}
		path, err := resolveStorePath(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		var g *store.Goal
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			var sErr error
			g, sErr = st.SetGoalStatus(rest[0], status)
			return sErr == nil, sErr
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "已将目标 %s 状态更新为 %s\n", st.GoalLabel(g.ID), goalStatusLabel(g.Status))
		return ExitOK

	case "edit", "rename":
		fs := flag.NewFlagSet("goal edit", flag.ContinueOnError)
		fs.SetOutput(stderr)
		title := fs.String("title", "", "新目标描述")
		slug := fs.String("slug", "", "新短别名")
		if err := fs.Parse(reorderArgs(rest, nil, map[string]bool{"title": true, "slug": true})); err != nil {
			return ExitError
		}
		visited := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
		pos := fs.Args()
		if len(pos) < 1 {
			fmt.Fprintln(stderr, "用法: expnote goal edit <G#|slug> [--title \"...\"] [--slug new-slug]")
			return ExitError
		}
		path, err := resolveStorePath(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		var g *store.Goal
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			var uErr error
			g, uErr = st.UpdateGoal(pos[0], *title, *slug, visited["title"], visited["slug"])
			return uErr == nil, uErr
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "已更新目标 %s: %s\n", st.GoalLabel(g.ID), g.Title)
		return ExitOK

	case "merge":
		fs := flag.NewFlagSet("goal merge", flag.ContinueOnError)
		fs.SetOutput(stderr)
		into := fs.String("into", "", "合并进入的主目标 (G#|slug)")
		freezeLive := fs.Bool("freeze-live", false, "将源目标下未关闭路线温和封存为历史对照基线，避免阻塞主目标")
		noTagOrigin := fs.Bool("no-tag-origin", false, "不给来自源目标的路线标题自动添加 [<slug>] 来源前缀")
		ordered := reorderArgs(rest,
			map[string]bool{"freeze-live": true, "no-tag-origin": true, "h": true, "help": true},
			map[string]bool{"into": true},
		)
		if err := fs.Parse(ordered); err != nil {
			return ExitError
		}
		pos := fs.Args()
		if len(pos) < 1 || strings.TrimSpace(*into) == "" {
			fmt.Fprintln(stderr, "用法: expnote goal merge <源G#|slug> --into <主G#|slug> [--freeze-live] [--no-tag-origin]")
			return ExitError
		}
		path, err := resolveStorePath(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		var res *store.MergeGoalResult
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			var mErr error
			res, mErr = st.MergeGoal(pos[0], *into, store.MergeGoalOptions{
				FreezeLive: *freezeLive,
				TagOrigin:  !*noTagOrigin,
			})
			return mErr == nil, mErr
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "已将目标 %s·%s 合并至 %s (迁移路线:%d, 封存历史活跃:%d, 矛盾:%d, 场景:%d, 武器:%d, 线索:%d, 绑定目录:+%d)\n",
			res.SourceID, res.SourceSlug, st.GoalLabel(res.Target.ID),
			res.MovedRoutes, res.FrozenRoutes, res.MovedFlaws, res.MovedScenes, res.MovedDeltas, res.MovedClues, res.MergedDirs)
		return ExitOK

	default:
		if strings.HasPrefix(sub, "-") {
			fs := flag.NewFlagSet("goal", flag.ContinueOnError)
			fs.SetOutput(stderr)
			all := fs.Bool("all", false, "包含已归档目标")
			if err := fs.Parse(args); err != nil {
				return ExitError
			}
			_, st, err := loadStoreReadOnly(gf)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			RenderGlobalOverview(stdout, st, *all)
			return ExitOK
		}
		// `expnote goal <G#|slug>` => show that goal's overview.
		_, st, err := loadStoreReadOnly(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		v, err := st.View(sub)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		RenderOverview(stdout, v)
		return ExitOK
	}
}

func cmdStatus(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "存在严重门禁告警时返回退出码 2")
	all := fs.Bool("all", false, "展开已排除路线和已放弃矛盾的历史子树（全局视图下包含已归档目标）")
	allGoals := fs.Bool("all-goals", false, "强制查看全局多目标指挥台总览")

	ordered := reorderArgs(args, map[string]bool{"check": true, "all": true, "all-goals": true, "h": true, "help": true}, nil)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	_, st, err := loadStoreReadOnly(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	forceGlobal := gf.forceGlobal || *allGoals
	// Notice: in `status`, if cwd is unbound and no -g is passed, we prefer showing the global dashboard
	// unless user explicitly pinned ActiveGoal or passed -g.
	g, err := st.ResolveGoal(gf.goalRef, forceGlobal, "", false)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if g == nil && !forceGlobal && gf.goalRef == "" && st.ActiveGoal != "" {
		if active := st.FindGoal(st.ActiveGoal); active != nil && active.Status != store.GoalArchived {
			g = active
		}
	}

	if g == nil {
		RenderGlobalOverview(stdout, st, *all)
		if *check {
			for _, ag := range st.ActiveGoals() {
				if st.ViewForGoal(ag).HasSevereAlert() {
					return ExitGate
				}
			}
		}
		return ExitOK
	}

	v := st.ViewForGoal(g)
	RenderOverviewWithOptions(stdout, v, RenderOptions{ExpandClosed: *all})
	if *check && v.HasSevereAlert() {
		return ExitGate
	}
	return ExitOK
}

func cmdRoute(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	return addRouteCommand(gf, args, false, stdout, stderr)
}

func cmdIdea(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	return addRouteCommand(gf, args, true, stdout, stderr)
}

func addRouteCommand(gf globalFlags, args []string, defaultCandidate bool, stdout, stderr io.Writer) int {
	cmdName := "route"
	if defaultCandidate {
		cmdName = "idea"
	}
	fs := flag.NewFlagSet(cmdName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	family := fs.String("family", "", "机制盆地/架构族坐标（WILD 必填，如 oscillator-field / local-eqprop；同盆地连败自动排斥锁定）")
	solves := fs.String("solves", "", "绕开哪条旧路线的什么核心矛盾或天花板")
	e2e := fs.String("e2e", "", "该路线如何端到端接回总目标（留空则标为雏形）")
	ceiling := fs.String("ceiling", "", "架构天花板自检")
	breaks := fs.String("breaks", "", "三阶破框声明：物理打破前几条封闭路线哪项共享不变件")
	novelty := fs.String("novelty", "", "WILD 模式必填：新造的数学/物理计算动力学")
	taboo := fs.String("taboo", "", "WILD 模式必填：本次故意踩碎的主流教条")
	hybrid := fs.String("hybrid", "", "跨物种暴力杂交来源（如 R1+R3）")
	scenes := fs.String("scenes", "", "瞄准的全局具体场景 ID（逗号分隔，如 S1,S2；未归属场景将自动关联本目标）")
	targets := fs.String("targets", "", "本次冲刺的北极星支柱 ID（逗号分隔，如 M3,M5）")
	deltas := fs.String("deltas", "", "复用的全局正向武器 ID 或代号（逗号分隔，如 D1,D2）")
	clues := fs.String("clues", "", "启发该路线的外部论文/资料线索 ID（逗号分隔，如 C1,C3；将自动归属本目标并标为已用）")
	tag := fs.String("tag", "", "标签: potential | interesting")
	why := fs.String("why", "", "标注高潜力/有趣的理由")
	by := fs.String("by", "", "提出者/执行者名称（省略时自动读环境变量 EXPNOTE_ACTOR）")
	note := fs.String("note", "", "立项即认领时的简短备注（仅活跃路线生效）")
	candidate := fs.Bool("candidate", defaultCandidate, "投入待验点子池 [IDEA POOL]，不占坑开跑")
	quiet := fs.Bool("quiet", false, "不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"candidate": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"family": true, "solves": true, "e2e": true, "ceiling": true, "breaks": true, "novelty": true, "taboo": true, "hybrid": true, "scenes": true, "targets": true, "deltas": true, "clues": true, "tag": true, "why": true, "by": true, "note": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if title == "" {
		if defaultCandidate {
			fmt.Fprintln(stderr, "用法: expnote [-g goal] idea \"疯狂构想/备选点子\" [--family <盆地>] [--novelty \"...\" --taboo \"...\"] [--hybrid \"R1+R3\"] [--clues C1] [--scenes S1] [--deltas D1] [--tag potential --why \"...\"] [--by 名称]")
		} else {
			fmt.Fprintln(stderr, "用法: expnote [-g goal] route \"技术路线构想\" [--family <盆地>] [--clues C1] [--scenes S1,S2] [--deltas D1,D2] [--solves \"...\"] [--e2e \"...\"] [--ceiling \"...\"] [--by 名称] [--candidate]")
		}
		return ExitError
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	actor := resolveActor(*by)
	var v *store.GoalView
	var it *store.Item
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		var rErr error
		v, rErr = resolveRequiredGoal(st, gf)
		if rErr != nil {
			return false, rErr
		}
		it, rErr = v.AddRoute(store.AddRouteOptions{
			Title:     title,
			Family:    *family,
			Solves:    *solves,
			EndToEnd:  *e2e,
			Ceiling:   *ceiling,
			Breaks:    *breaks,
			Novelty:   *novelty,
			Taboo:     *taboo,
			Hybrid:    *hybrid,
			Scenes:    *scenes,
			Targets:   *targets,
			Deltas:    *deltas,
			Clues:     *clues,
			Tag:       *tag,
			TagWhy:    *why,
			By:        actor,
			ClaimNote: *note,
			Candidate: *candidate,
		})
		return rErr == nil, rErr
	})
	if err != nil {
		return handleRuleError(err, v, stdout, stderr)
	}
	bySuffix := ""
	if it.ProposedBy != "" {
		bySuffix = fmt.Sprintf(" | by %s", it.ProposedBy)
	}
	famSuffix := ""
	if it.Family != "" {
		famSuffix = fmt.Sprintf(" | 盆地:%s", it.Family)
	}
	if it.Status == store.StatusCandidate {
		fmt.Fprintf(stdout, "💡 已投喂点子 %s (%s%s%s) -> [IDEA POOL]: %s\n", it.ID, v.Store.GoalLabel(v.Goal.ID), famSuffix, bySuffix, it.Title)
	} else {
		claimSuffix := ""
		if it.Owner != "" {
			claimSuffix = fmt.Sprintf(" | 👷 已认领: %s", it.Owner)
		}
		fmt.Fprintf(stdout, "已立路线 %s (%s%s%s): %s\n", it.ID, v.Store.GoalLabel(v.Goal.ID), famSuffix, claimSuffix, it.Title)
	}
	if !*quiet {
		fmt.Fprintln(stdout)
		RenderOverviewWithOptions(stdout, v, RenderOptions{ForceAlpha: true})
	}
	return ExitOK
}

func cmdClaim(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("claim", flag.ContinueOnError)
	fs.SetOutput(stderr)
	by := fs.String("by", "", "认领执行者名称（省略时自动读环境变量 EXPNOTE_ACTOR）")
	note := fs.String("note", "", "认领备注（如本轮验证目标）")
	breaks := fs.String("breaks", "", "若目标已触发三阶破框审计，可在领跑备选点子时补全打破的不变件声明")
	force := fs.Bool("force", false, "强制接管已被他人认领的路线（确认对方已停止时使用）")
	quiet := fs.Bool("quiet", false, "不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"force": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"by": true, "note": true, "breaks": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 1 {
		fmt.Fprintln(stderr, "用法: expnote claim <R#|F#> --by <名称> [--note \"S档2轮验活\"] [--breaks \"...\"] [--force]")
		return ExitError
	}
	itemID := pos[0]
	actor := resolveActor(*by)

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	var v *store.GoalView
	var it *store.Item
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		var rErr error
		v, _, rErr = st.ViewForItem(itemID)
		if rErr != nil {
			return false, rErr
		}
		it, rErr = v.ClaimItem(store.ClaimOptions{
			ItemID: itemID,
			By:     actor,
			Note:   *note,
			Breaks: *breaks,
			Force:  *force,
		})
		return rErr == nil, rErr
	})
	if err != nil {
		return handleRuleError(err, v, stdout, stderr)
	}
	noteSuffix := ""
	if it.ClaimNote != "" {
		noteSuffix = fmt.Sprintf("（%s）", it.ClaimNote)
	}
	fmt.Fprintf(stdout, "👷 已认领 %s (%s) -> 推进中 | 认领人: %s%s\n", it.ID, v.Store.GoalLabel(v.Goal.ID), it.Owner, noteSuffix)
	if !*quiet {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, v)
	}
	return ExitOK
}

func cmdUnclaim(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("unclaim", flag.ContinueOnError)
	fs.SetOutput(stderr)
	by := fs.String("by", "", "当前执行者名称（省略时直接释放；传入不同名称需配 --force）")
	force := fs.Bool("force", false, "强制释放他人的认领")
	quiet := fs.Bool("quiet", false, "不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"force": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"by": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 1 {
		fmt.Fprintln(stderr, "用法: expnote unclaim <R#|F#> [--by <名称>] [--force]")
		return ExitError
	}
	itemID := pos[0]

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	var v *store.GoalView
	var it *store.Item
	var returnedToPool bool
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		var rErr error
		v, _, rErr = st.ViewForItem(itemID)
		if rErr != nil {
			return false, rErr
		}
		it, returnedToPool, rErr = v.UnclaimItem(itemID, strings.TrimSpace(*by), *force)
		return rErr == nil, rErr
	})
	if err != nil {
		return handleRuleError(err, v, stdout, stderr)
	}
	if returnedToPool {
		fmt.Fprintf(stdout, "已释放 %s (%s) 认领，并退回 [IDEA POOL] 供其他会话认领\n", it.ID, v.Store.GoalLabel(v.Goal.ID))
	} else {
		fmt.Fprintf(stdout, "已释放 %s (%s) 认领\n", it.ID, v.Store.GoalLabel(v.Goal.ID))
	}
	if !*quiet {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, v)
	}
	return ExitOK
}

func cmdFlaw(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("flaw", flag.ContinueOnError)
	fs.SetOutput(stderr)
	under := fs.String("under", "", "所属路线或上层矛盾 ID (R# 或 F#，全局自动定位目标)")
	tag := fs.String("tag", "", "标签: potential | interesting")
	why := fs.String("why", "", "标注高潜力/有趣的理由")
	by := fs.String("by", "", "记录者名称（省略时自动读环境变量 EXPNOTE_ACTOR）")
	noFocus := fs.Bool("no-focus", false, "仅记录不切换当前焦点")

	ordered := reorderArgs(args,
		map[string]bool{"no-focus": true, "h": true, "help": true},
		map[string]bool{"under": true, "tag": true, "why": true, "by": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if title == "" || strings.TrimSpace(*under) == "" {
		fmt.Fprintln(stderr, "用法: expnote flaw \"核心矛盾或攻关问题\" --under <R#|F#> [--tag potential|interesting --why \"...\"] [--by 名称] [--no-focus]")
		return ExitError
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	actor := resolveActor(*by)
	var v *store.GoalView
	var it *store.Item
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		var rErr error
		v, _, rErr = st.ViewForItem(*under)
		if rErr != nil {
			return false, rErr
		}
		it, rErr = v.AddFlaw(store.AddFlawOptions{
			Title:   title,
			UnderID: *under,
			Tag:     *tag,
			TagWhy:  *why,
			By:      actor,
			NoFocus: *noFocus,
		})
		return rErr == nil, rErr
	})
	if err != nil {
		return handleRuleError(err, v, stdout, stderr)
	}
	fmt.Fprintf(stdout, "已记录矛盾 %s (under %s | %s): %s\n\n", it.ID, it.ParentID, v.Store.GoalLabel(v.Goal.ID), it.Title)
	RenderOverview(stdout, v)
	return ExitOK
}

func cmdLog(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("log", flag.ContinueOnError)
	fs.SetOutput(stderr)
	effect := fs.String("effect", "", "实验证据效应: support | refute | inconclusive（记录目标级离线诊断 log G# 时可省略）")
	cost := fs.String("cost", store.CostS, "实验成本档位: S(快探针) | M(中等验证) | L(重算力/正式卷)")
	scenes := fs.String("scenes", "", "本次实验触及/探测的具体场景 ID（逗号分隔，如 S1,S2）")
	emerges := fs.String("emerges", "", "本次正向实验证实已涌现的具体场景 ID（逗号分隔，仅配合 support）")
	fails := fs.String("fails", "", "本次实验反向翻车/证伪的具体场景 ID（逗号分隔，如 S3,S6）")
	advances := fs.String("advances", "", "本次正向实验实际推进了哪些北极星支柱 ID（逗号分隔，如 M3，仅配合 support）")
	posNote := fs.String("pos", "", "可选：结构化记录本条路线的正向实证收获/奇异体征")
	negNote := fs.String("neg", "", "可选：结构化记录本条路线的反向证据/短板/失效边界")
	sparks := fs.String("sparks", "", "顺手向另一路线/节点挂一条跨路/跨目标火花（目标 ID，如 R3）")
	sparkNote := fs.String("spark-note", "", "跨路火花说明（省略时默认复用本次实验结论）")
	by := fs.String("by", "", "执行本次实验的成员名称（省略时自动读环境变量 EXPNOTE_ACTOR）")
	resolve := fs.Bool("resolve", false, "标记该矛盾已解决或该路线已跑通目标（仅配合 support）")
	quiet := fs.Bool("quiet", false, "不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"resolve": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"effect": true, "cost": true, "scenes": true, "emerges": true, "fails": true, "advances": true, "pos": true, "neg": true, "sparks": true, "spark-note": true, "by": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 2 {
		fmt.Fprintln(stderr, "用法: expnote log <R#|F#> \"做了什么与结果\" --effect support|refute|inconclusive [--cost S|M|L] [--by 名称] [--scenes S1] [--emerges S1] [--fails S6] [--pos \"...\"] [--neg \"...\"] [--resolve]\n      expnote log <G#|slug> \"目标级离线诊断/预审摘要\" [--cost S|M|L] [--by 名称]")
		return ExitError
	}
	targetRef := pos[0]
	summary := strings.TrimSpace(strings.Join(pos[1:], " "))
	actor := resolveActor(*by)

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	var v *store.GoalView
	var res *store.LogResult
	var offRes *store.OfflineLogResult
	var sparkMsg string
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		// Goal-level offline diagnostic / pre-audit log (`expnote log G# "..."`)
		if g := st.FindGoal(targetRef); g != nil {
			v = st.ViewForGoal(g)
			var oErr error
			offRes, oErr = v.LogOffline(summary, *cost, actor)
			return oErr == nil, oErr
		}
		if strings.TrimSpace(*effect) == "" {
			return false, fmt.Errorf("路线/矛盾实验记录必须指定 --effect support|refute|inconclusive（目标级离线诊断请传目标 ID 如 G1）")
		}
		var rErr error
		v, _, rErr = st.ViewForItem(targetRef)
		if rErr != nil {
			return false, rErr
		}
		res, rErr = v.LogRun(store.LogOptions{
			ItemID:   targetRef,
			Summary:  summary,
			Effect:   *effect,
			Cost:     *cost,
			Scenes:   *scenes,
			Emerges:  *emerges,
			Fails:    *fails,
			Advances: *advances,
			Positive: *posNote,
			Negative: *negNote,
			By:       actor,
			Resolve:  *resolve,
		})
		if rErr != nil {
			return false, rErr
		}
		if strings.TrimSpace(*sparks) != "" {
			note := strings.TrimSpace(*sparkNote)
			if note == "" {
				note = summary
			}
			tv, _, tvErr := st.ViewForItem(*sparks)
			if tvErr != nil {
				return false, tvErr
			}
			target, sp, sErr := tv.AddSpark(*sparks, res.Item.ID, note)
			if sErr != nil {
				return false, sErr
			}
			sparkMsg = fmt.Sprintf("💡 已挂跨路火花: %s -> %s（%s）\n", sp.FromID, target.ID, sp.Note)
		}
		return true, nil
	})
	if err != nil {
		return handleRuleError(err, v, stdout, stderr)
	}

	if offRes != nil {
		byText := ""
		if offRes.Log.By != "" {
			byText = " | by " + offRes.Log.By
		}
		fmt.Fprintf(stdout, "已记录离线诊断 #%d -> %s [%s%s] (停滞熵时钟 %d/%d): %s\n",
			offRes.Log.Seq, v.Store.GoalLabel(v.Goal.ID), offRes.Log.Cost, byText, v.Goal.StallClock, v.EffectiveMaxStallClock(), offRes.Log.Summary)
		if offRes.PhaseLocked {
			fmt.Fprintf(stdout, "⛔ 停滞熵时钟触顶：目标已进入 PHASE_LOCKED 强制相变锁死态！请立即 audit 破前提、切 mode normal 或停车交人类拍板。\n")
		}
		if !*quiet {
			fmt.Fprintln(stdout)
			RenderOverview(stdout, v)
		}
		if offRes.PhaseLocked {
			return ExitGate
		}
		return ExitOK
	}

	resolvedText := ""
	if res.Run.Resolved {
		resolvedText = " (已标为 resolved)"
	}
	byText := ""
	if res.Run.By != "" {
		byText = " | by " + res.Run.By
	}
	fmt.Fprintf(stdout, "已记录 Run #%d -> %s (%s) [%s | %s%s]%s: %s\n",
		res.Run.Seq, res.Item.ID, v.Store.GoalLabel(v.Goal.ID), res.Run.Effect, res.Run.EffectiveCost(), byText, resolvedText, res.Run.Summary)
	if len(res.EmergedScenes) > 0 {
		fmt.Fprintf(stdout, "✓ 已证实具体场景涌现: %s\n", strings.Join(res.EmergedScenes, ", "))
	}
	if len(res.FailedScenes) > 0 {
		fmt.Fprintf(stdout, "✗ 已记录反向翻车场景: %s\n", strings.Join(res.FailedScenes, ", "))
	}
	if len(res.AdvancedMilestones) > 0 {
		fmt.Fprintf(stdout, "🎯 已推进北极星支柱: %s\n", strings.Join(res.AdvancedMilestones, ", "))
	}
	if sparkMsg != "" {
		fmt.Fprint(stdout, sparkMsg)
	}
	if res.ClaimNotice != "" {
		fmt.Fprintf(stdout, "ℹ %s\n", res.ClaimNotice)
	}
	if res.BudgetWarning != "" {
		fmt.Fprintf(stdout, "⚠ %s\n", res.BudgetWarning)
	}
	if res.TriggeredReview {
		fmt.Fprintf(stdout, "⚠ %s 已触发审查红灯：%s\n", res.Item.ID, res.Item.ReviewReason)
	}
	if !*quiet {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, v)
	}
	if res.TriggeredReview {
		return ExitGate
	}
	return ExitOK
}

func cmdTag(gf globalFlags, args []string, stdout, stderr io.Writer) int {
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

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	var v *store.GoalView
	var it *store.Item
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		var rErr error
		v, _, rErr = st.ViewForItem(pos[0])
		if rErr != nil {
			return false, rErr
		}
		it, rErr = v.TagItem(pos[0], pos[1], *why)
		return rErr == nil, rErr
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if it.Tag == store.TagNone {
		fmt.Fprintf(stdout, "已清除 %s 的标签\n\n", it.ID)
	} else {
		fmt.Fprintf(stdout, "已将 %s 标记为 %s（%s）\n\n", it.ID, it.Tag, it.TagWhy)
	}
	RenderOverview(stdout, v)
	return ExitOK
}

func cmdSpark(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("spark", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "提供灵感的来源节点 ID（支持跨目标，如 F9）")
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

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	var v *store.GoalView
	var target *store.Item
	var sp *store.Spark
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		var rErr error
		v, _, rErr = st.ViewForItem(targetID)
		if rErr != nil {
			return false, rErr
		}
		if *dismiss {
			target, rErr = v.DismissSpark(targetID, *from, note)
			return rErr == nil, rErr
		}
		target, sp, rErr = v.AddSpark(targetID, *from, note)
		return rErr == nil, rErr
	})
	if err != nil {
		return handleRuleError(err, v, stdout, stderr)
	}
	if *dismiss {
		fmt.Fprintf(stdout, "已证伪并熄灭火花 (%s -> %s): %s\n\n", strings.ToUpper(*from), target.ID, note)
	} else {
		fmt.Fprintf(stdout, "💡 已挂跨路火花: %s -> %s（%s）\n\n", sp.FromID, target.ID, sp.Note)
	}
	RenderOverview(stdout, v)
	return ExitOK
}

func cmdAudit(gf globalFlags, args []string, stdout, stderr io.Writer) int {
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

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	var v *store.GoalView
	var audit *store.PremiseAudit
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		var rErr error
		v, rErr = resolveRequiredGoal(st, gf)
		if rErr != nil {
			return false, rErr
		}
		audit, rErr = v.AddPremiseAudit(store.PremiseAuditOptions{
			SharedInvariants: *invariants,
			CommonBottleneck: *bottleneck,
			Auditor:          resolveActor(*by),
		})
		return rErr == nil, rErr
	})
	if err != nil {
		return handleRuleError(err, v, stdout, stderr)
	}
	fmt.Fprintf(stdout, "已记录三阶破框物理不变件审计 #%d（%s | 覆盖 %s）\n  共享不变件: %s\n  共同痛点:   %s\n\n",
		audit.Seq, v.Store.GoalLabel(v.Goal.ID), strings.Join(audit.Routes, ", "), audit.SharedInvariants, audit.CommonBottleneck)
	RenderOverviewWithOptions(stdout, v, RenderOptions{ForceAlpha: true})
	return ExitOK
}

func cmdMode(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, st, err := loadStoreReadOnly(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		v, err := resolveRequiredGoal(st, gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "当前模式 (%s): %s（切换命令: expnote mode wild | expnote mode normal）\n", v.Store.GoalLabel(v.Goal.ID), v.EffectiveMode())
		if v.IsWild() {
			fmt.Fprintf(stdout, "⚡ 当前跨学科挑衅: %s\n", v.WildProvocation())
			if c := v.PickWildClue(); c != nil {
				fmt.Fprintf(stdout, "🔎 外部论文火种 %s [%s]: %s -> %s\n", c.ID, c.Source, c.Title, c.Mechanism)
			}
		}
		return ExitOK
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	var v *store.GoalView
	var mode string
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		var rErr error
		v, rErr = resolveRequiredGoal(st, gf)
		if rErr != nil {
			return false, rErr
		}
		mode, rErr = v.SetMode(args[0])
		return rErr == nil, rErr
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if mode == store.ModeWild {
		fmt.Fprintf(stdout, "⚡ 已切入癫狂探索模式（WILD | %s）：强制 --novelty + --taboo 防乐高门禁，单物种 %d 轮 S 档闪电验生命体征，允许暂输 SOTA！\n\n", v.Store.GoalLabel(v.Goal.ID), v.EffectiveMaxRouteRuns())
	} else {
		fmt.Fprintf(stdout, "已切回常规严审模式（NORMAL | %s）：单路线 %d 轮赛马配额，按全指标正面撞 SOTA。\n\n", v.Store.GoalLabel(v.Goal.ID), v.EffectiveMaxRouteRuns())
	}
	RenderOverview(stdout, v)
	return ExitOK
}

func cmdDecide(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("decide", flag.ContinueOnError)
	fs.SetOutput(stderr)
	to := fs.String("to", "", "switch 或 backtrack 的目标节点 ID")
	from := fs.String("from", "", "revive 复活所依据的新证据来源节点 ID（支持跨目标）")
	evict := fs.String("evict", "", "freeze 满生态位上限时必须指定的被淘汰旧标本 ID（如 R12）")
	budget := fs.Int("budget", 0, "continue(1..5) 或 revive(默认1, 最多2) 允许的实验轮数")
	stopIf := fs.String("stop-if", "", "continue 或 revive 承诺的可证伪止损条件")
	reason := fs.String("reason", "", "本次决策理由")
	lesson := fs.String("lesson", "", "abandon 排除死因或 freeze 封存基线时的综合总结（可被 --pos / --neg 替代或补充）")
	posNote := fs.String("pos", "", "正向实证收获/奇异体征（freeze/abandon 时可与 --neg 配合替代长 --lesson）")
	negNote := fs.String("neg", "", "反向证据/短板/失效边界/死因（freeze/abandon 时可单独或与 --pos 配合）")
	by := fs.String("by", "", "做出决策的成员名称（省略时自动读环境变量 EXPNOTE_ACTOR）")

	ordered := reorderArgs(args,
		map[string]bool{"h": true, "help": true},
		map[string]bool{"to": true, "from": true, "evict": true, "budget": true, "stop-if": true, "reason": true, "lesson": true, "pos": true, "neg": true, "by": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 2 {
		fmt.Fprintln(stderr, "用法: expnote decide <R#|F#> <continue|switch|backtrack|freeze|abandon|revive> [--evict <旧R#>] [--to <ID>] [--from <ID>] [--budget N --stop-if \"...\"] [--lesson \"...\"] [--pos \"...\"] [--neg \"...\"] [--reason \"...\"] [--by 名称]\n      expnote decide <G#|slug> resume --reason \"人工调整前提说明\" [--by human]")
		return ExitError
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	actor := resolveActor(*by)
	var v *store.GoalView
	var dec *store.Decision
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		act := strings.ToLower(strings.TrimSpace(pos[1]))
		if act == store.DecisionResume || act == "unlock" {
			g := st.FindGoal(pos[0])
			if g == nil {
				return false, fmt.Errorf("未找到目标 %q（resume 仅用于解除目标 G# 的 PHASE_LOCKED 锁死）", pos[0])
			}
			v = st.ViewForGoal(g)
			var uErr error
			dec, uErr = v.UnlockGoal(actor, *reason)
			return uErr == nil, uErr
		}
		var rErr error
		v, _, rErr = st.ViewForItem(pos[0])
		if rErr != nil {
			return false, rErr
		}
		dec, rErr = v.Decide(store.DecideOptions{
			ItemID:   pos[0],
			Action:   pos[1],
			TargetID: *to,
			FromID:   *from,
			EvictID:  *evict,
			Budget:   *budget,
			StopIf:   *stopIf,
			Reason:   *reason,
			Lesson:   *lesson,
			Positive: *posNote,
			Negative: *negNote,
			By:       actor,
		})
		return rErr == nil, rErr
	})
	if err != nil {
		return handleRuleError(err, v, stdout, stderr)
	}
	fmt.Fprintf(stdout, "已记录决策 #%d (%s): %s -> %s", dec.Seq, v.Store.GoalLabel(v.Goal.ID), dec.ItemID, dec.Action)
	if dec.TargetID != "" {
		if dec.Action == store.DecisionRevive {
			fmt.Fprintf(stdout, " (凭 %s 复活试用)", dec.TargetID)
		} else if dec.Action == store.DecisionFreeze {
			fmt.Fprintf(stdout, " (淘汰换代 %s)", dec.TargetID)
		} else {
			fmt.Fprintf(stdout, " (目标 %s)", dec.TargetID)
		}
	}
	if dec.Budget > 0 {
		fmt.Fprintf(stdout, " (预算 %d 轮, 止损: %s)", dec.Budget, dec.StopIf)
	}
	fmt.Fprintf(stdout, "\n")
	if v.Goal.PhaseLocked {
		fmt.Fprintf(stdout, "⛔ 停滞熵时钟触顶 (%d/%d)：目标已进入 PHASE_LOCKED 强制相变锁死态！\n", v.Goal.StallClock, v.EffectiveMaxStallClock())
	}
	fmt.Fprintln(stdout)
	RenderOverview(stdout, v)
	if v.Goal.PhaseLocked {
		return ExitGate
	}
	return ExitOK
}

func cmdScene(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("scene", flag.ContinueOnError)
	fs.SetOutput(stderr)
	obs := fs.String("obs", "", "观察到的现实/人类现象或现有模型痛点")
	expect := fs.String("expect", "", "期望系统涌现出的目标行为")
	titleFlag := fs.String("title", "", "更新已有场景的标题（配合 S# 使用）")
	attach := fs.String("attach", "", "将指定场景关联到目标 (G#|slug)")
	detach := fs.String("detach", "", "解除指定场景与目标的关联 (G#|slug)")
	emerge := fs.Bool("emerge", false, "标记指定场景已实测涌现（配合 S# 使用）")
	by := fs.String("by", "", "标记已涌现时的验证路线或矛盾 ID（如 R3）")
	evidence := fs.String("evidence", "", "标记已涌现时的实测证据，或归档原因")
	retire := fs.Bool("retire", false, "归档指定场景（从默认总览隐藏，保留历史）")
	reopen := fs.Bool("reopen", false, "将已涌现或已归档场景恢复为待验证")
	all := fs.Bool("all", false, "查看列表时包含已归档场景")
	quiet := fs.Bool("quiet", false, "修改后不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"emerge": true, "retire": true, "reopen": true, "all": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"obs": true, "expect": true, "title": true, "attach": true, "detach": true, "by": true, "evidence": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	pos := fs.Args()

	// No positional args and no mutation flags => list scenes.
	if len(pos) == 0 && !visited["title"] && !visited["obs"] && !visited["expect"] && !visited["attach"] && !visited["detach"] && !*emerge && !*retire && !*reopen {
		_, st, err := loadStoreReadOnly(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		g, err := st.ResolveGoal(gf.goalRef, gf.forceGlobal, "", false)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		scopedID := ""
		if g != nil {
			scopedID = g.ID
		}
		RenderSceneList(stdout, st, scopedID, *all)
		return ExitOK
	}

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

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	// Branch 1: Targeting an existing scene ID (`expnote scene S1 ...`).
	if len(pos) > 0 && store.IsSceneIDFormat(pos[0]) {
		sceneID := pos[0]
		extraText := strings.TrimSpace(strings.Join(pos[1:], " "))

		// Bare `expnote scene S1` with no edit flags => show detail view.
		if !visited["title"] && !visited["obs"] && !visited["expect"] && !visited["attach"] && !visited["detach"] && !*emerge && !*retire && !*reopen && extraText == "" {
			_, st, err := loadStoreReadOnly(gf)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			sc := st.FindScene(sceneID)
			if sc == nil {
				fmt.Fprintf(stderr, "错误: 未找到具体场景 %q\n", sceneID)
				return ExitError
			}
			RenderSceneDetail(stdout, st, sc)
			return ExitOK
		}

		var msg string
		var sc *store.Scene
		var targetGoal *store.Goal
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			if visited["attach"] {
				var g *store.Goal
				var aErr error
				sc, g, aErr = st.AttachScene(sceneID, *attach)
				if aErr != nil {
					return false, aErr
				}
				targetGoal = g
				msg = fmt.Sprintf("已将场景 %s 关联到目标 %s: %s", sc.ID, st.GoalLabel(g.ID), sc.Title)
				return true, nil
			}
			if visited["detach"] {
				var g *store.Goal
				var dErr error
				sc, g, dErr = st.DetachScene(sceneID, *detach)
				if dErr != nil {
					return false, dErr
				}
				msg = fmt.Sprintf("已解除场景 %s 与目标 %s 的关联", sc.ID, st.GoalLabel(g.ID))
				return true, nil
			}
			if *emerge {
				ev := strings.TrimSpace(*evidence)
				if ev == "" {
					ev = extraText
				}
				var eErr error
				sc, eErr = st.MarkSceneEmerged(sceneID, *by, ev)
				if eErr != nil {
					return false, eErr
				}
				bySuffix := ""
				if sc.VerifiedBy != "" {
					bySuffix = fmt.Sprintf("（由 %s 验证）", sc.VerifiedBy)
				}
				msg = fmt.Sprintf("✓ 已标记场景 %s 涌现%s: %s", sc.ID, bySuffix, sc.Title)
				return true, nil
			}
			if *retire {
				reason := strings.TrimSpace(*evidence)
				if reason == "" {
					reason = extraText
				}
				var rErr error
				sc, rErr = st.RetireScene(sceneID, reason)
				if rErr != nil {
					return false, rErr
				}
				msg = fmt.Sprintf("已归档场景 %s: %s", sc.ID, sc.Title)
				return true, nil
			}
			if *reopen {
				var rErr error
				sc, rErr = st.ReopenScene(sceneID)
				if rErr != nil {
					return false, rErr
				}
				msg = fmt.Sprintf("已恢复场景 %s 为待验证: %s", sc.ID, sc.Title)
				return true, nil
			}
			var uErr error
			sc, uErr = st.UpdateScene(store.UpdateSceneOptions{
				ID:          sceneID,
				Title:       *titleFlag,
				Observed:    *obs,
				Expected:    *expect,
				SetTitle:    visited["title"],
				SetObserved: visited["obs"],
				SetExpected: visited["expect"],
			})
			if uErr != nil {
				return false, uErr
			}
			msg = fmt.Sprintf("已更新场景 %s: %s", sc.ID, sc.Title)
			return true, nil
		})
		if err != nil {
			return handleRuleError(err, nil, stdout, stderr)
		}
		fmt.Fprintln(stdout, msg)
		if !*quiet {
			if targetGoal != nil {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, st.ViewForGoal(targetGoal))
			} else if g, _ := st.ResolveGoal(gf.goalRef, gf.forceGlobal, "", false); g != nil {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, st.ViewForGoal(g))
			}
		}
		return ExitOK
	}

	// Branch 2: Creating a new scene (auto-attach to resolved goal if inside bound dir / -g; otherwise unassigned global scene!).
	if *emerge || *retire || *reopen || visited["by"] || visited["detach"] {
		fmt.Fprintln(stderr, "用法: expnote scene <S#> --attach <goal> | --emerge [--by R#] [--evidence \"...\"] | --retire [\"原因\"] | --reopen")
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(pos, " "))
	if title == "" {
		title = strings.TrimSpace(*titleFlag)
	}
	if title == "" {
		fmt.Fprintln(stderr, "用法: expnote scene \"场景标题或随手灵感\" [--obs \"观察到的现象/痛点\"] [--expect \"期望涌现的行为\"]")
		return ExitError
	}

	var sc *store.Scene
	var resolvedGoal *store.Goal
	st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
		var goalIDs []string
		if visited["attach"] {
			g := st.FindGoal(*attach)
			if g == nil {
				return false, fmt.Errorf("未找到目标 %q", *attach)
			}
			resolvedGoal = g
			goalIDs = append(goalIDs, g.ID)
		} else {
			g, rErr := st.ResolveGoal(gf.goalRef, gf.forceGlobal, "", false)
			if rErr != nil {
				return false, rErr
			}
			if g != nil {
				resolvedGoal = g
				goalIDs = append(goalIDs, g.ID)
			}
		}
		var aErr error
		sc, aErr = st.AddScene(store.AddSceneOptions{
			GoalIDs:  goalIDs,
			Title:    title,
			Observed: *obs,
			Expected: *expect,
		})
		return aErr == nil, aErr
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if resolvedGoal != nil {
		fmt.Fprintf(stdout, "已记录具体场景 %s (%s): %s\n", sc.ID, st.GoalLabel(resolvedGoal.ID), sc.Title)
		if !*quiet {
			fmt.Fprintln(stdout)
			RenderOverview(stdout, st.ViewForGoal(resolvedGoal))
		}
	} else {
		fmt.Fprintf(stdout, "已记录全局未归属场景/灵感 %s: %s\n  (后续可用 expnote scene %s --attach <slug> 认领，或直接在新路线中 --scenes %s 关联)\n",
			sc.ID, sc.Title, sc.ID, sc.ID)
	}
	return ExitOK
}

func cmdDelta(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("delta", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "拆解出来的来源路线或矛盾 ID（如 R1、F3）")
	gain := fs.String("gain", "", "实测收益/为什么这个小机制很厉害")
	scope := fs.String("scope", "", "诚实适用边界/注意事项")
	codeRef := fs.String("code", "", "源码/模块/commit 复用入口（如 src/mem.py:42）")
	titleFlag := fs.String("title", "", "更新已有小武器的名称（配合 D# 使用）")
	prove := fs.Bool("prove", false, "将已打赢公开强基线的武器原地升级为 proven 实证武器（配合 D# 使用）")
	promote := fs.Bool("promote", false, "--prove 的兼容别名")
	narrow := fs.Bool("narrow", false, "将 proven 武器标记为边界已收缩 narrowed（需配合 --scope）")
	key := fs.String("key", "", "可选稳定武器代号（如 ALPHA-XXX）")
	domain := fs.String("domain", "", "领域标签（如 streaming-memory）")
	beats := fs.String("beats", "", "明确打赢的公开强基线（--prove 必填）")
	ourDelta := fs.String("our-delta", "", "升级 proven 时的机制描述（省略则复用 D# 标题）")
	retire := fs.Bool("retire", false, "归档该小武器")
	reopen := fs.Bool("reopen", false, "将已归档的小武器恢复")
	reason := fs.String("reason", "", "归档原因")
	by := fs.String("by", "", "操作者名称（--prove 升级 proven 须先独立 verify --pass，人工拍板可传 --by human）")
	provenOnly := fs.Bool("proven", false, "列表模式只看已实证胜过公开基线的武器")
	all := fs.Bool("all", false, "查看列表时包含已归档小武器")
	quiet := fs.Bool("quiet", false, "修改后不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"prove": true, "promote": true, "narrow": true, "retire": true, "reopen": true, "proven": true, "all": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"from": true, "gain": true, "scope": true, "code": true, "title": true, "key": true, "domain": true, "beats": true, "our-delta": true, "reason": true, "by": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	pos := fs.Args()
	wantProve := *prove || *promote

	// No positional args and no mutation flags => list global deltas.
	if len(pos) == 0 && !visited["title"] && !visited["from"] && !visited["gain"] && !visited["scope"] && !visited["code"] && !visited["domain"] && !visited["beats"] && !wantProve && !*narrow && !*retire && !*reopen {
		_, st, err := loadStoreReadOnly(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		RenderDeltaList(stdout, st, *provenOnly, *all)
		return ExitOK
	}

	stateActions := 0
	if wantProve {
		stateActions++
	}
	if *narrow {
		stateActions++
	}
	if *retire {
		stateActions++
	}
	if *reopen {
		stateActions++
	}
	if stateActions > 1 {
		fmt.Fprintln(stderr, "错误: --prove、--narrow、--retire 与 --reopen 不能同时使用")
		return ExitError
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	// Branch 1: Targeting an existing Delta (by D# or existing Key).
	isExistingTarget := false
	if len(pos) > 0 {
		if store.IsDeltaIDFormat(pos[0]) {
			isExistingTarget = true
		} else if _, st, rErr := loadStoreReadOnly(gf); rErr == nil && st.FindDelta(pos[0]) != nil {
			isExistingTarget = true
		}
	}

	if isExistingTarget {
		deltaRef := pos[0]
		extraText := strings.TrimSpace(strings.Join(pos[1:], " "))

		if !visited["title"] && !visited["domain"] && !visited["from"] && !visited["beats"] && !visited["gain"] && !visited["scope"] && !visited["code"] && !wantProve && !*narrow && !*retire && !*reopen && extraText == "" {
			_, st, err := loadStoreReadOnly(gf)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			d := st.FindDelta(deltaRef)
			if d == nil {
				fmt.Fprintf(stderr, "错误: 未找到正向增量 %q\n", deltaRef)
				return ExitError
			}
			RenderDeltaDetail(stdout, st, d)
			return ExitOK
		}

		var msg string
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			if wantProve {
				d, pErr := st.ProveDelta(store.ProveDeltaOptions{
					DeltaRef:      deltaRef,
					Key:           *key,
					Domain:        *domain,
					BeatsBaseline: *beats,
					OurDelta:      *ourDelta,
					Gain:          *gain,
					Scope:         *scope,
					CodeRef:       *codeRef,
					By:            resolveActor(*by),
				})
				if pErr != nil {
					return false, pErr
				}
				keySuffix := ""
				if d.Key != "" {
					keySuffix = " / " + d.Key
				}
				msg = fmt.Sprintf("◆ 已将 %s%s 升级为全局实证武器 proven [%s]\n  胜过基线: %s", d.ID, keySuffix, d.Domain, d.BeatsBaseline)
				return true, nil
			}
			if *narrow {
				sc := strings.TrimSpace(*scope)
				if sc == "" {
					sc = extraText
				}
				d, nErr := st.NarrowDelta(deltaRef, sc)
				if nErr != nil {
					return false, nErr
				}
				msg = fmt.Sprintf("已将 %s 标记为边界收缩 narrowed: %s", d.ID, d.Scope)
				return true, nil
			}
			if *retire {
				note := strings.TrimSpace(*reason)
				if note == "" {
					note = extraText
				}
				d, rErr := st.RetireDelta(deltaRef, note)
				if rErr != nil {
					return false, rErr
				}
				msg = fmt.Sprintf("已归档正向增量 %s: %s", d.ID, d.Title)
				return true, nil
			}
			if *reopen {
				d, rErr := st.ReopenDelta(deltaRef)
				if rErr != nil {
					return false, rErr
				}
				msg = fmt.Sprintf("已恢复正向增量 %s (%s): %s", d.ID, d.Status, d.Title)
				return true, nil
			}
			d, uErr := st.UpdateDelta(store.UpdateDeltaOptions{
				ID:            deltaRef,
				Title:         *titleFlag,
				Domain:        *domain,
				FromID:        *from,
				BeatsBaseline: *beats,
				Gain:          *gain,
				Scope:         *scope,
				CodeRef:       *codeRef,
				SetTitle:      visited["title"],
				SetDomain:     visited["domain"],
				SetFromID:     visited["from"],
				SetBeats:      visited["beats"],
				SetGain:       visited["gain"],
				SetScope:      visited["scope"],
				SetCodeRef:    visited["code"],
			})
			if uErr != nil {
				return false, uErr
			}
			msg = fmt.Sprintf("已更新正向增量 %s: %s", d.ID, d.Title)
			return true, nil
		})
		if err != nil {
			return handleRuleError(err, nil, stdout, stderr)
		}
		fmt.Fprintln(stdout, msg)
		if !*quiet {
			if g, _ := st.ResolveGoal(gf.goalRef, gf.forceGlobal, "", false); g != nil {
				fmt.Fprintln(stdout)
				RenderOverviewWithOptions(stdout, st.ViewForGoal(g), RenderOptions{ForceAlpha: wantProve})
			}
		}
		return ExitOK
	}

	// Branch 2: Creating a new delta.
	if wantProve || *narrow || *retire || *reopen {
		fmt.Fprintln(stderr, "用法: expnote delta <D#> --prove --domain <领域> --beats \"打赢的公开强基线\" [--gain ... --scope ... --code ...] | --narrow --scope \"...\" | --retire [\"原因\"] | --reopen")
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(pos, " "))
	if title == "" {
		title = strings.TrimSpace(*titleFlag)
	}
	if title == "" {
		fmt.Fprintln(stderr, "用法: expnote delta \"小武器/机制名称\" [--from R#] [--domain 领域] [--gain \"实测收益\"] [--scope \"适用边界\"] [--code \"源码位置\"]")
		return ExitError
	}

	var d *store.Delta
	var resolvedGoal *store.Goal
	st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
		goalID := ""
		if strings.TrimSpace(*from) == "" {
			g, rErr := st.ResolveGoal(gf.goalRef, gf.forceGlobal, "", false)
			if rErr != nil {
				return false, rErr
			}
			if g != nil {
				resolvedGoal = g
				goalID = g.ID
			}
		}
		var aErr error
		d, aErr = st.AddDelta(store.AddDeltaOptions{
			GoalID:  goalID,
			Title:   title,
			Domain:  *domain,
			FromID:  *from,
			Gain:    *gain,
			Scope:   *scope,
			CodeRef: *codeRef,
		})
		if aErr != nil {
			return false, aErr
		}
		if resolvedGoal == nil && d.SourceGoalID != "" {
			resolvedGoal = st.FindGoal(d.SourceGoalID)
		}
		return true, nil
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "◈ 已沉淀正向小武器 %s: %s\n", d.ID, d.Title)
	if !*quiet && resolvedGoal != nil {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, st.ViewForGoal(resolvedGoal))
	}
	return ExitOK
}

func cmdShow(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "用法: expnote show <G#|slug|R#|F#|S#|D#|C#|KEY>")
		return ExitError
	}
	_, st, err := loadStoreReadOnly(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	ref := args[0]
	if g := st.FindGoal(ref); g != nil {
		RenderOverviewWithOptions(stdout, st.ViewForGoal(g), RenderOptions{ExpandClosed: true})
		return ExitOK
	}
	if sc := st.FindScene(ref); sc != nil {
		RenderSceneDetail(stdout, st, sc)
		return ExitOK
	}
	if m := st.FindMilestone(ref); m != nil {
		RenderMilestoneDetail(stdout, st, m)
		return ExitOK
	}
	if d := st.FindDelta(ref); d != nil {
		RenderDeltaDetail(stdout, st, d)
		return ExitOK
	}
	if c := st.FindClue(ref); c != nil {
		RenderClueDetail(stdout, st, c)
		return ExitOK
	}
	if v, it, iErr := st.ViewForItem(ref); iErr == nil {
		RenderItemDetail(stdout, v, it)
		return ExitOK
	}
	fmt.Fprintf(stderr, "错误: 全局库中未找到目标、路线、矛盾、场景、武器或线索 %q\n", ref)
	return ExitError
}

func cmdAlpha(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	_, st, err := loadStoreReadOnly(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	filter := ""
	if len(args) > 0 {
		filter = args[0]
	}
	RenderAlphaList(stdout, st, filter)
	return ExitOK
}

func cmdSearch(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	query := strings.TrimSpace(strings.Join(args, " "))
	if query == "" {
		fmt.Fprintln(stderr, "用法: expnote search <关键词>")
		return ExitError
	}
	_, st, err := loadStoreReadOnly(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	hits := st.Search(query)
	RenderSearchHits(stdout, query, hits)
	return ExitOK
}

func cmdImport(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	slug := fs.String("slug", "", "导入旧 .expnote.json 时指定的目标别名")
	dir := fs.String("dir", "", "导入旧 .expnote.json 时绑定的目录（默认取该文件所在目录）")
	noDir := fs.Bool("no-dir", false, "导入旧 .expnote.json 时不绑定目录")
	deltasJSON := fs.String("deltas-json", "", "导入外部 JSON 数组格式的 proven_deltas 武器列表")

	ordered := reorderArgs(args,
		map[string]bool{"no-dir": true, "h": true, "help": true},
		map[string]bool{"slug": true, "dir": true, "deltas-json": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	if strings.TrimSpace(*deltasJSON) != "" {
		var imported, skipped int
		_, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			var iErr error
			imported, skipped, iErr = st.ImportDeltasJSON(*deltasJSON)
			return imported > 0, iErr
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "已导入实证武器 %d 条（跳过已存在 %d 条）-> %s\n", imported, skipped, compactHomePath(path))
		return ExitOK
	}

	pos := fs.Args()
	if len(pos) < 1 {
		fmt.Fprintln(stderr, "用法: expnote import <old/.expnote.json> [--slug name] [--dir path] [--no-dir]\n      expnote import --deltas-json <deltas.json>")
		return ExitError
	}

	var res *store.ImportNotebookResult
	st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
		var iErr error
		res, iErr = st.ImportLegacyNotebook(pos[0], *slug, *dir, *noDir)
		return iErr == nil, iErr
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已无损导入旧笔记本 -> 目标 %s (路线:%d, 矛盾:%d, 场景:%d, 武器:%d, 决策:%d, 审计:%d, 重映射ID:%d)\n",
		st.GoalLabel(res.Goal.ID), res.RouteCount, res.FlawCount, res.SceneCount, res.DeltaCount, res.DecisionCnt, res.AuditCount, res.IDRemapCount)
	if len(res.Goal.Dirs) > 0 {
		fmt.Fprintf(stdout, "  已绑定目录: %s\n", compactHomePath(res.Goal.Dirs[0]))
	}
	return ExitOK
}

func handleRuleError(err error, v *store.GoalView, stdout, stderr io.Writer) int {
	var gateErr *store.GateError
	if errors.As(err, &gateErr) {
		fmt.Fprintf(stderr, "✗ %s\n", gateErr.Error())
		if v != nil {
			fmt.Fprintln(stdout)
			RenderOverviewWithOptions(stdout, v, RenderOptions{ForceAlpha: true})
		}
		return ExitGate
	}
	fmt.Fprintf(stderr, "错误: %v\n", err)
	return ExitError
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `expnote - 独立全局多目标科研路线总览笔记本 CLI（默认库: ~/.expnote/store.json）

模型: Global Store -> Goal(G#) + Scene(S#) + Delta(D#) + Clue(C#) -> Route(R#) -> Flaw(F#) -> Lesson

全局标志（可置于任意位置）:
  -g, --goal <G#|slug>  显式指定目标（否则按当前目录自动匹配）
  --global              强制以全局视角运行（如在项目目录内记一条未归属灵感）
  -f, --file <path>     显式指定 store.json 路径（或用 EXPNOTE_HOME / EXPNOTE_FILE）

常用命令:
  expnote [status] [--all] [--check] [--all-goals]
                        在绑定目录看本目标一屏总览；在任意未绑定目录看全局多目标指挥台
  expnote goal [ls] [--all]
                        列出全部目标与未归属灵感
  expnote goal add "总目标" [--slug name] [--dir .] [--mode normal|wild] [--use]
                        新增研究目标（不传 --dir 即纯想法目标）
  expnote init "总目标" [--slug name] [--no-dir] ...
                        快捷新增目标并默认绑定当前目录
  expnote goal use <G#|slug|none>           设置/清除未绑定目录时的默认目标
  expnote goal bind|unbind <G#|slug> [dir]  为目标增删绑定的代码目录
  expnote goal merge <源> --into <主> [--freeze-live]  合并同类目标及其历史路线、教训与目录
  expnote goal archive|pause|reopen <G#|slug>
  expnote goal edit <G#|slug> [--title "..."] [--slug name]

  expnote scene ["场景或随手灵感"] [--obs "..."] [--expect "..."] [--attach <goal>] [--all]
                        在项目目录自动挂当前目标；在任意目录直接记入全局未归属灵感！
  expnote scene <S#> [--attach <goal> | --detach <goal> | --emerge --by R# | --retire | --reopen]

  expnote milestone ["北极星支柱名"] [--bar "过线标准"] [--stage open|primitive|e2e|beaten] [--champion R#] [--metric "..."] [--gap "..."]
                        追踪目标北极星核心能力支柱进度（M#），配合 WILD 收敛熔断阀防止无尽横向组合
  expnote milestone <M#> [--stage ...] [--champion R#] [--metric "..."] [--gap "..."]

  expnote verify <R#|F#|D#|M#> --pass|--challenge|--kill [--action fix|kill] [--family <族>|--same-family <R#>] --by <名称> [--evidence "audit.md"] [--note "..."]
                        背靠背独立复核/判死与盆地纠偏（拦截作者自签 pass；已封存标本离线尸检限 1 轮）

  expnote delta ["小武器名"] [--from R#] [--domain 领域] [--gain "..."] [--scope "..."] [--code "..."] [--proven] [--all]
                        单轨全局正向武器库，所有目标可直接通过 route --deltas <D#> 复用
  expnote delta <D#|KEY> [--prove --domain ... --beats "..." --gain "..." --scope "..." --code "..."] [--narrow --scope "..."] [--retire | --reopen]
  expnote alpha [D#|KEY|领域]               查看所有已实证胜过公开强基线的 proven/narrowed 武器

  expnote scout "关键词" [--cat q-bio.NC,cond-mat.dis-nn] [--sort recent|relevance] [-n 8]
                        纯 Go 直连 arXiv 搜前沿论文，自动标注本地已收录/已排除的 C# 防重
  expnote scout --refs|--cited|--related <arxiv:...|doi:...|W...|C#> [--sort cited|recent|oldest] [-n 10]
                        顺着引文图挖“论文的论文”（往回挖原始机理 / 往前追魔改与反驳 / 横向跳相关）
  expnote scout <arxiv:...|doi:...|W...|C#> 查看单篇论文摘要与引文数
  expnote clue ["标题" --source <id> --mech "核心机制"] [--from C# --rel ref|cited_by|related] [--open|--all]
                        沉淀提炼后的外部线索池 C#（支持 --dead --reason "..." 防重、--attach/--reopen）

  expnote idea "点子构想" [--family <盆地>] [--novelty "..." --taboo "..."] [--hybrid "R1+R3"] [--clues C1] [--scenes S1] [--deltas D1] [--by 名称]
                        多话题并发发散：往待验点子池 [IDEA POOL] 投喂新物种/备选路线（等价 route --candidate）
  expnote claim <R#|F#> --by <名称> [--note "验证目标"] [--breaks "..."] [--force]
                        原子认领路线进入 [IN FLIGHT] 开跑（已被人领走时返回退出码 2 防撞车）
  expnote unclaim <R#|F#> [--by <名称>] [--force]   释放认领（0 轮路线自动退回 [IDEA POOL]）
  expnote route "构想" [--family <盆地>] [--clues C1] [--scenes S1] [--deltas D1] [--solves "..."] [--e2e "..."] [--ceiling "..."] [--breaks "..."] [--novelty "..." --taboo "..."] [--by 名称] [--candidate]
  expnote flaw "矛盾" --under <R#|F#> [--by 名称]    按全局 ID 自动定位目标，无需切目录
  expnote log <R#|F#> "结果" --effect support|refute|inconclusive [--cost S|M|L] [--by 名称] [--scenes S1] [--emerges S1] [--fails S6] [--pos "..."] [--neg "..."] [--sparks R#] [--resolve]
  expnote log <G#|slug> "目标级离线诊断/预审摘要" [--cost S|M|L] [--by 名称]
                        记录不归属单路线的离线排查/预审，纳入停滞熵时钟防账外空转
  expnote tag <R#|F#> <potential|interesting|none> --why "..."
  expnote spark <目标R#|F#> --from <来源R#|F#> "说明" [--dismiss]    支持跨目标火花！
  expnote decide <R#|F#> <continue|switch|backtrack|freeze|abandon|revive> [--evict <旧R#>] [--pos "..."] [--neg "..."] [--lesson "..."] [--by 名称] [...]
  expnote decide <G#|slug> resume --reason "人工改前提说明" [--by human]   解除 PHASE_LOCKED 锁死
  expnote audit --invariants "..." --bottleneck "..." [--by codex]
  expnote mode [normal|wild]

全局可视化观测台（零外部依赖，实时读取 ~/.expnote/store.json）:
  expnote serve [--addr 127.0.0.1:8787] [-g slug]   启动本地只读科研闭环驾驶舱（每 3s 静默同步）
  expnote export --html [output.html] [-g slug]     导出自包含单文件 HTML 全局视图（可离线/发作品卡）

环境变量:
  EXPNOTE_ACTOR         默认成员/会话名（自动填充 --by，不耦合任何宿主工具）
  EXPNOTE_HOME / EXPNOTE_FILE  覆写全局存储目录或文件路径
  OPENALEX_API_KEY      可选：OpenAlex 免费个人 Key（不设也可免 Key 直用）

  expnote show <G#|slug|R#|F#|S#|D#|C#|M#|KEY> 全局直查任意对象详情
  expnote search <关键词>                   跨全部目标搜路线、教训、场景、武器与外部线索
  expnote import <old/.expnote.json> [--slug name] [--dir path]
  expnote import --deltas-json <deltas.json>

退出码:
  0  正常
  1  参数或读写错误（含未知 --flag 拦截，严禁静默吞进标题）
  2  触发动力学门禁（生态位已满 / 机制盆地枯竭 / 停滞相变锁死 PHASE_LOCKED / 尸检上限 / 补丁过深 / 触顶 / 三阶破框 / 并发认领冲突）
`)
}
