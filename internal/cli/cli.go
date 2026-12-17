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
	case "add":
		return cmdAdd(filePath, subArgs, stdout, stderr)
	case "log":
		return cmdLog(filePath, subArgs, stdout, stderr)
	case "tag":
		return cmdTag(filePath, subArgs, stdout, stderr)
	case "decide":
		return cmdDecide(filePath, subArgs, stdout, stderr)
	case "show":
		return cmdShow(filePath, subArgs, stdout, stderr)
	default:
		if strings.HasPrefix(sub, "-") {
			// Allow `expnote --check` shorthand for `expnote status --check`.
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
// accepts flags written after positional args (e.g. `expnote add "foo" --under H1`).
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
	maxDepth := fs.Int("max-depth", store.DefaultMaxDepth, "未解决前提链最大深度")
	maxStall := fs.Int("max-stall", store.DefaultMaxStall, "同分支连续无进展告警阈值")
	stalePotential := fs.Int("stale-potential", store.DefaultStalePotential, "高潜力方向搁置提醒轮数")
	force := fs.Bool("force", false, "若已存在笔记本则覆盖重建")

	ordered := reorderArgs(args,
		map[string]bool{"force": true, "h": true, "help": true},
		map[string]bool{"max-depth": true, "max-stall": true, "stale-potential": true},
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
		Goal:           goal,
		MaxDepth:       *maxDepth,
		MaxStall:       *maxStall,
		StalePotential: *stalePotential,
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
	RenderOverview(stdout, nb)
	return ExitOK
}

func cmdStatus(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "存在严重门禁告警时返回退出码 2")
	all := fs.Bool("all", false, "展开已关闭分支的子前提")

	ordered := reorderArgs(args, map[string]bool{"check": true, "all": true, "h": true, "help": true}, nil)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	_ = path
	RenderOverviewWithOptions(stdout, nb, RenderOptions{ExpandClosed: *all})
	if *check {
		for _, a := range nb.Alerts() {
			if a.Code == "REVIEW_REQUIRED" || a.Code == "DEPTH_LIMIT" {
				return ExitGate
			}
		}
	}
	return ExitOK
}

func cmdAdd(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	under := fs.String("under", "", "挂载到某节点下作为必要前提 (requires)")
	revises := fs.String("revises", "", "标注修订自哪个旧假设")
	tag := fs.String("tag", "", "标签: potential | interesting")
	why := fs.String("why", "", "标注高潜力/有趣的理由")
	impact := fs.String("impact", "", "不同结果如何改变对主目标的判断")
	noFocus := fs.Bool("no-focus", false, "仅记录不切换当前焦点")

	ordered := reorderArgs(args,
		map[string]bool{"no-focus": true, "h": true, "help": true},
		map[string]bool{"under": true, "revises": true, "tag": true, "why": true, "impact": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if title == "" {
		fmt.Fprintln(stderr, "用法: expnote add \"假设内容\" [--under H1] [--tag potential|interesting --why \"...\"] [--impact \"...\"]")
		return ExitError
	}

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	node, err := nb.AddNode(store.AddOptions{
		Title:     title,
		UnderID:   *under,
		RevisesID: *revises,
		Tag:       *tag,
		TagWhy:    *why,
		Impact:    *impact,
		NoFocus:   *noFocus,
	})
	if err != nil {
		return handleRuleError(err, nb, stdout, stderr)
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已添加 %s: %s\n\n", node.ID, node.Title)
	RenderOverview(stdout, nb)
	return ExitOK
}

func cmdLog(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("log", flag.ContinueOnError)
	fs.SetOutput(stderr)
	effect := fs.String("effect", "", "对假设的证据效应: support | refute | inconclusive")
	verify := fs.Bool("verify", false, "本次证据已足够验证该假设/前提（仅配合 support）")
	quiet := fs.Bool("quiet", false, "不自动附带打印全局总览")

	ordered := reorderArgs(args,
		map[string]bool{"verify": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"effect": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 2 || strings.TrimSpace(*effect) == "" {
		fmt.Fprintln(stderr, "用法: expnote log <ID> \"做了什么与结果\" --effect support|refute|inconclusive [--verify]")
		return ExitError
	}
	nodeID := pos[0]
	summary := strings.TrimSpace(strings.Join(pos[1:], " "))

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	res, err := nb.LogRun(store.LogOptions{
		NodeID:  nodeID,
		Summary: summary,
		Effect:  *effect,
		Verify:  *verify,
	})
	if err != nil {
		return handleRuleError(err, nb, stdout, stderr)
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	verifiedText := ""
	if res.Run.Verified {
		verifiedText = " (已标记为 verified)"
	}
	fmt.Fprintf(stdout, "已记录 Run #%d -> %s [%s]%s: %s\n", res.Run.Seq, res.Node.ID, res.Run.Effect, verifiedText, res.Run.Summary)
	if res.TriggeredReview {
		fmt.Fprintf(stdout, "⚠ %s 已触发审查红灯：%s\n", res.Node.ID, res.Node.ReviewReason)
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
		fmt.Fprintln(stderr, "用法: expnote tag <ID> <potential|interesting|none> [--why \"理由\"]")
		return ExitError
	}

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	node, err := nb.TagNode(pos[0], pos[1], *why)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if node.Tag == store.TagNone {
		fmt.Fprintf(stdout, "已清除 %s 的标签\n\n", node.ID)
	} else {
		fmt.Fprintf(stdout, "已将 %s 标记为 %s（%s）\n\n", node.ID, node.Tag, node.TagWhy)
	}
	RenderOverview(stdout, nb)
	return ExitOK
}

func cmdDecide(filePath string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("decide", flag.ContinueOnError)
	fs.SetOutput(stderr)
	to := fs.String("to", "", "pivot 或 backtrack 的目标节点 ID")
	budget := fs.Int("budget", 0, "continue 允许追加的实验轮数 (1..5)")
	stopIf := fs.String("stop-if", "", "continue 承诺的可证伪止损条件")
	reason := fs.String("reason", "", "本次决策理由")

	ordered := reorderArgs(args,
		map[string]bool{"h": true, "help": true},
		map[string]bool{"to": true, "budget": true, "stop-if": true, "reason": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	pos := fs.Args()
	if len(pos) < 2 {
		fmt.Fprintln(stderr, "用法: expnote decide <ID> <continue|pivot|backtrack|close> [--to <ID>] [--budget N --stop-if \"...\"] --reason \"...\"")
		return ExitError
	}

	path, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	dec, err := nb.Decide(store.DecideOptions{
		NodeID:   pos[0],
		Action:   pos[1],
		TargetID: *to,
		Budget:   *budget,
		StopIf:   *stopIf,
		Reason:   *reason,
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	if err := store.Save(path, nb); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	fmt.Fprintf(stdout, "已记录决策 #%d: %s -> %s", dec.Seq, dec.NodeID, dec.Action)
	if dec.TargetID != "" {
		fmt.Fprintf(stdout, " (目标 %s)", dec.TargetID)
	}
	if dec.Budget > 0 {
		fmt.Fprintf(stdout, " (续期 %d 轮, 止损: %s)", dec.Budget, dec.StopIf)
	}
	fmt.Fprintf(stdout, "\n\n")
	RenderOverview(stdout, nb)
	return ExitOK
}

func cmdShow(filePath string, args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "用法: expnote show <ID>")
		return ExitError
	}
	_, nb, err := loadNotebook(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	node := nb.FindNode(args[0])
	if node == nil {
		fmt.Fprintf(stderr, "错误: 未找到节点 %q\n", args[0])
		return ExitError
	}
	RenderNodeDetail(stdout, nb, node)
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
		RenderOverview(stdout, nb)
		return ExitGate
	}
	fmt.Fprintf(stderr, "错误: %v\n", err)
	return ExitError
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `expnote - 放在实验旁边的科研总览笔记本 CLI

用法:
  expnote [--file path]                     查看全局实验总览（等价于 status）
  expnote init "研究总目标"                 在当前目录初始化 .expnote.json
          [--max-depth 3] [--max-stall 3] [--stale-potential 5] [--force]
  expnote status [--check] [--all]          查看一屏总览（默认折叠已关闭分支；--all 展开，--check 遇严重告警返回退出码 2）
  expnote add "假设内容"                    添加顶层假设或下层必要前提
          [--under <ID>] [--revises <ID>]
          [--tag potential|interesting --why "..."] [--impact "..."] [--no-focus]
  expnote log <ID> "做了什么与结果"         记录实验证据（自动附带输出全局总览）
          --effect support|refute|inconclusive [--verify] [--quiet]
  expnote tag <ID> <potential|interesting|none> [--why "..."]
                                            更新高潜力/有趣标记
  expnote decide <ID> <continue|pivot|backtrack|close> --reason "..."
          [--to <ID>] [--budget 1..5 --stop-if "..."]
                                            红灯/深挖时的显式决策出口
  expnote show <ID>                         查看单节点完整实验与决策历史

退出码:
  0  正常
  1  参数或读写错误
  2  触发轻门禁（前提过深 / 连续无进展待表态 / 红灯期新增主假设未写影响）
`)
}
