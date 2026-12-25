package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/liu-zhengdong/expnote/internal/store"
)

func cmdMilestone(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("milestone", flag.ContinueOnError)
	fs.SetOutput(stderr)
	bar := fs.String("bar", "", "客观过线标准/考核指标（criterion）")
	criterion := fs.String("criterion", "", "--bar 的别名")
	stage := fs.String("stage", "", "当前阶段: open(未破) | primitive(原语已验) | e2e(端到端打通) | beaten(胜公开强基线)")
	champion := fs.String("champion", "", "当前最强保持者路线/节点 ID（如 R49，传 none 清除）")
	metric := fs.String("metric", "", "保持者关键实测数字摘要")
	gap := fs.String("gap", "", "距离下一阶段的核心未破缺口")
	titleFlag := fs.String("title", "", "更新已有支柱标题")
	by := fs.String("by", "", "操作者名称（支柱升阶/封王须先独立 verify --pass，单人/人工拍板可传 --by human）")
	quiet := fs.Bool("quiet", false, "修改后不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"quiet": true, "h": true, "help": true},
		map[string]bool{"bar": true, "criterion": true, "stage": true, "champion": true, "metric": true, "gap": true, "title": true, "by": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	pos := fs.Args()

	critVal := strings.TrimSpace(*bar)
	if critVal == "" {
		critVal = strings.TrimSpace(*criterion)
	}
	setCrit := visited["bar"] || visited["criterion"]

	// List mode
	if len(pos) == 0 && !visited["title"] && !setCrit && !visited["stage"] && !visited["champion"] && !visited["metric"] && !visited["gap"] {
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
		if g == nil {
			RenderMilestoneList(stdout, st, "")
		} else {
			RenderMilestoneList(stdout, st, g.ID)
		}
		return ExitOK
	}

	// Update / Show existing M#
	if len(pos) > 0 && store.IsMilestoneIDFormat(pos[0]) {
		mid := pos[0]
		if !visited["title"] && !setCrit && !visited["stage"] && !visited["champion"] && !visited["metric"] && !visited["gap"] {
			_, st, err := loadStoreReadOnly(gf)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			m := st.FindMilestone(mid)
			if m == nil {
				fmt.Fprintf(stderr, "错误: 未找到北极星支柱 %q\n", mid)
				return ExitError
			}
			RenderMilestoneDetail(stdout, st, m)
			return ExitOK
		}

		path, err := resolveStorePath(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		var updated *store.Milestone
		var v *store.GoalView
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			if m := st.FindMilestone(mid); m != nil {
				if g := st.FindGoal(m.GoalID); g != nil {
					v = st.ViewForGoal(g)
				}
			}
			var uErr error
			updated, uErr = st.UpdateMilestone(store.UpdateMilestoneOptions{
				ID:           mid,
				Title:        *titleFlag,
				Criterion:    critVal,
				Stage:        *stage,
				ChampionID:   *champion,
				Metric:       *metric,
				Gap:          *gap,
				By:           resolveActor(*by),
				SetTitle:     visited["title"],
				SetCriterion: setCrit,
				SetStage:     visited["stage"],
				SetChampion:  visited["champion"],
				SetMetric:    visited["metric"],
				SetGap:       visited["gap"],
			})
			return uErr == nil, uErr
		})
		if err != nil {
			return handleRuleError(err, v, stdout, stderr)
		}
		fmt.Fprintf(stdout, "🎯 已更新北极星支柱 %s [%s]: %s\n", updated.ID, milestoneStageLabel(updated.Stage), updated.Title)
		if updated.ChampionID != "" {
			fmt.Fprintf(stdout, "  保持者: %s", updated.ChampionID)
			if updated.Metric != "" {
				fmt.Fprintf(stdout, " (%s)", updated.Metric)
			}
			fmt.Fprintln(stdout)
		}
		if !*quiet {
			if g := st.FindGoal(updated.GoalID); g != nil {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, st.ViewForGoal(g))
			}
		}
		return ExitOK
	}

	// Create new M#
	title := strings.TrimSpace(strings.Join(pos, " "))
	if title == "" {
		title = strings.TrimSpace(*titleFlag)
	}
	if title == "" {
		fmt.Fprintln(stderr, "用法: expnote milestone \"北极星支柱名\" [--bar \"过线标准\"] [--stage open|primitive|e2e|beaten] [--champion R#] [--metric \"...\"] [--gap \"...\"]")
		return ExitError
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}
	var created *store.Milestone
	var v *store.GoalView
	_, err = store.WithLock(path, func(st *store.Store) (bool, error) {
		var rErr error
		v, rErr = resolveRequiredGoal(st, gf)
		if rErr != nil {
			return false, rErr
		}
		created, rErr = st.AddMilestone(store.AddMilestoneOptions{
			GoalID:     v.Goal.ID,
			Title:      title,
			Criterion:  critVal,
			Stage:      *stage,
			ChampionID: *champion,
			Metric:     *metric,
			Gap:        *gap,
			By:         resolveActor(*by),
		})
		return rErr == nil, rErr
	})
	if err != nil {
		return handleRuleError(err, v, stdout, stderr)
	}
	fmt.Fprintf(stdout, "🎯 已添加北极星支柱 %s (%s | %s): %s\n", created.ID, v.Store.GoalLabel(v.Goal.ID), milestoneStageLabel(created.Stage), created.Title)
	if !*quiet {
		fmt.Fprintln(stdout)
		RenderOverview(stdout, v)
	}
	return ExitOK
}

func milestoneStageLabel(stage string) string {
	switch stage {
	case store.MilestonePrimitive:
		return "原语已验"
	case store.MilestoneEndToEnd:
		return "端到端打通"
	case store.MilestoneBeaten:
		return "胜强基线"
	default:
		return "未破"
	}
}

func milestoneStageBar(stage string) string {
	switch stage {
	case store.MilestonePrimitive:
		return "●○○"
	case store.MilestoneEndToEnd:
		return "●●○"
	case store.MilestoneBeaten:
		return "●●●"
	default:
		return "○○○"
	}
}

func RenderMilestoneList(w io.Writer, st *store.Store, goalID string) {
	var list []*store.Milestone
	for _, m := range st.Milestones {
		if goalID != "" && m.GoalID != goalID {
			continue
		}
		list = append(list, m)
	}
	if len(list) == 0 {
		fmt.Fprintln(w, "暂无北极星支柱 (M#)；可用 expnote milestone \"支柱名\" --bar \"过线标准\" 添加。")
		return
	}
	fmt.Fprintf(w, "[NORTH STAR MILESTONES (%d)]\n", len(list))
	for _, m := range list {
		champ := "暂无保持者"
		if m.ChampionID != "" {
			champ = "Champion:" + m.ChampionID
		}
		if vb := verificationBadge(m.Verifications); vb != "" {
			champ += " | " + vb
		}
		fmt.Fprintf(w, "  %s %s %s  [%s | %s]\n", milestoneStageBar(m.Stage), m.ID, m.Title, milestoneStageLabel(m.Stage), champ)
		if m.Metric != "" {
			fmt.Fprintf(w, "      实测: %s\n", m.Metric)
		}
		if m.Gap != "" {
			fmt.Fprintf(w, "      缺口: %s\n", m.Gap)
		}
	}
}

func RenderMilestoneDetail(w io.Writer, st *store.Store, m *store.Milestone) {
	fmt.Fprintf(w, "%s [北极星支柱 | %s]: %s\n", m.ID, st.GoalLabel(m.GoalID), m.Title)
	fmt.Fprintf(w, "  阶段: %s %s\n", milestoneStageBar(m.Stage), milestoneStageLabel(m.Stage))
	if m.Criterion != "" {
		fmt.Fprintf(w, "  过线标准: %s\n", m.Criterion)
	}
	if m.ChampionID != "" {
		fmt.Fprintf(w, "  当前保持者: %s\n", m.ChampionID)
	}
	if m.Metric != "" {
		fmt.Fprintf(w, "  保持者实测: %s\n", m.Metric)
	}
	if m.Gap != "" {
		fmt.Fprintf(w, "  核心缺口: %s\n", m.Gap)
	}
	renderVerificationsBlock(w, m.Verifications)
	var targeted []string
	for _, it := range st.Items {
		if it.GoalID == m.GoalID && it.Kind == store.KindRoute {
			for _, tid := range it.Targets {
				if strings.EqualFold(tid, m.ID) {
					targeted = append(targeted, it.ID)
					break
				}
			}
		}
	}
	if len(targeted) > 0 {
		fmt.Fprintf(w, "  瞄准该支柱的路线: %s\n", strings.Join(targeted, ", "))
	}
}
