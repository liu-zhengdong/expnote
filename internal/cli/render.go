package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/liuzhengdong/expnote/internal/store"
)

// RenderOptions controls overview rendering behavior.
type RenderOptions struct {
	ExpandClosed bool // when false (default), descendants of abandoned routes/flaws are collapsed
	ForceAlpha   bool // when true (e.g. init/route/gate), always display [PROVEN DELTAS] if available
	SkipAlpha    bool // explicitly suppress [PROVEN DELTAS]
}

// RenderGlobalOverview renders the multi-goal global dashboard (when cwd is unbound or --global/--all-goals).
func RenderGlobalOverview(w io.Writer, st *store.Store, includeArchived bool) {
	activeGoals := st.ActiveGoals()
	unassigned := st.UnassignedScenes(false)
	proven := st.ProvenDeltas()
	activeDeltas := 0
	for _, d := range st.Deltas {
		if d.Status == store.DeltaActive {
			activeDeltas++
		}
	}

	fmt.Fprintf(w, "[EXPNOTE GLOBAL]  goals=%d  unassigned_scenes=%d  proven_deltas=%d  active_deltas=%d\n",
		len(activeGoals), len(unassigned), len(proven), activeDeltas)
	if st.ActiveGoal != "" {
		fmt.Fprintf(w, "  默认目标: %s（在未绑定目录自动作为目标命令兜底；可用 expnote goal use none 清除）\n", st.GoalLabel(st.ActiveGoal))
	}

	// 1. Goals table
	var goals []*store.Goal
	for _, g := range st.Goals {
		if g.Status == store.GoalArchived && !includeArchived {
			continue
		}
		goals = append(goals, g)
	}
	fmt.Fprintf(w, "\n[GOALS (%d)]\n", len(goals))
	if len(goals) == 0 {
		fmt.Fprintf(w, "  (暂无科研目标；可用 expnote goal add \"研究总目标\" [--slug name] [--dir .] 创建，或 expnote import <.expnote.json> 导入旧笔记本)\n")
	} else {
		for _, g := range goals {
			v := st.ViewForGoal(g)
			liveRoutes, closedRoutes := 0, 0
			for _, r := range v.Routes() {
				if r.Status == store.StatusAbandoned || r.Status == store.StatusBaseline {
					closedRoutes++
				} else {
					liveRoutes++
				}
			}
			var meta []string
			if g.Status != store.GoalActive {
				meta = append(meta, goalStatusLabel(g.Status))
			}
			if v.IsWild() {
				meta = append(meta, "WILD")
			}
			meta = append(meta, v.ResearchPhase())
			meta = append(meta, fmt.Sprintf("路线:%d活/%d闭", liveRoutes, closedRoutes))
			meta = append(meta, fmt.Sprintf("投入:%s", v.GoalCostCounts().String()))
			if v.HasSevereAlert() {
				meta = append(meta, "!有告警")
			}
			defaultMark := ""
			if st.ActiveGoal == g.ID {
				defaultMark = " <- 默认"
			}
			fmt.Fprintf(w, "  %s [%s]  [%s]%s\n", g.ID, g.Slug, strings.Join(meta, " | "), defaultMark)
			fmt.Fprintf(w, "      %s\n", g.Title)
			if len(g.Dirs) > 0 {
				shortDirs := make([]string, 0, len(g.Dirs))
				for _, d := range g.Dirs {
					shortDirs = append(shortDirs, compactHomePath(d))
				}
				fmt.Fprintf(w, "      目录: %s\n", strings.Join(shortDirs, ", "))
			}
		}
	}

	// 2. Unassigned global scenes / stray inspirations
	if len(unassigned) > 0 {
		fmt.Fprintf(w, "\n[UNASSIGNED SCENES (全局未归属灵感 | %d)]\n", len(unassigned))
		for _, sc := range unassigned {
			fmt.Fprintf(w, "  ○ %s %s\n", sc.ID, sc.Title)
			if sc.Observed != "" {
				fmt.Fprintf(w, "      现象: %s\n", sc.Observed)
			}
			if sc.Expected != "" {
				fmt.Fprintf(w, "      期望: %s\n", sc.Expected)
			}
		}
		fmt.Fprintf(w, "  (认领到目标: expnote scene <S#> --attach <G#|slug>，或直接在新路线中 --scenes <S#> 自动关联)\n")
	}

	// 3. Proven deltas
	if len(proven) > 0 {
		fmt.Fprintf(w, "\n[PROVEN DELTAS (跨目标实证武器 | %d)]\n", len(proven))
		for _, d := range proven {
			statusTag := ""
			if d.Status == store.DeltaNarrowed {
				statusTag = " [边界已收缩]"
			}
			keyPart := d.ID
			if d.Key != "" {
				keyPart = fmt.Sprintf("%s/%s", d.ID, d.Key)
			}
			fmt.Fprintf(w, "  ◆ %s [%s]%s: 胜过 %s -> %s\n",
				keyPart, d.Domain, statusTag, truncate(d.BeatsBaseline, 30), truncate(d.Title, 50))
		}
		fmt.Fprintf(w, "  (完整实证增益、适用边界与源码入口: expnote alpha)\n")
	}

	// 4. Recent active deltas available for cross-goal reuse
	var actives []*store.Delta
	for _, d := range st.Deltas {
		if d.Status == store.DeltaActive {
			actives = append(actives, d)
		}
	}
	if len(actives) > 0 {
		fmt.Fprintf(w, "\n[ACTIVE DELTAS (跨目标可用小武器 | %d)]\n", len(actives))
		limit := len(actives)
		if limit > 5 {
			limit = 5
		}
		for _, d := range actives[:limit] {
			src := deltaSourceLabel(st, d)
			fmt.Fprintf(w, "  ◈ %s %s  [%s]\n", d.ID, d.Title, src)
		}
		if len(actives) > limit {
			fmt.Fprintf(w, "  ... 其余 %d 条见 expnote delta\n", len(actives)-limit)
		}
	}
}

func goalStatusLabel(status string) string {
	switch status {
	case store.GoalPaused:
		return "暂搁"
	case store.GoalArchived:
		return "已归档"
	default:
		return "活跃"
	}
}

// RenderOverview writes a compact, single-screen route-and-flaw overview for a GoalView.
func RenderOverview(w io.Writer, v *store.GoalView) {
	RenderOverviewWithOptions(w, v, RenderOptions{})
}

// RenderOverviewWithOptions writes the single-goal overview with explicit display options.
func RenderOverviewWithOptions(w io.Writer, v *store.GoalView, opts RenderOptions) {
	g := v.Goal
	fmt.Fprintf(w, "[GOAL %s] %s\n", v.Store.GoalLabel(g.ID), g.Title)
	modeText := ""
	if v.IsWild() {
		modeText = "mode=WILD  "
	}
	statusText := ""
	if g.Status != store.GoalActive {
		statusText = fmt.Sprintf("status=%s  ", goalStatusLabel(g.Status))
	}
	fmt.Fprintf(w, "  %s%sphase=%s  runs=%d  since_goal_move=%d  max_depth=%d  max_stall=%d  max_route_runs=%d\n",
		statusText, modeText, v.ResearchPhase(), g.TotalRuns, g.TotalRuns-g.LastGoalMove, g.Config.MaxDepth, g.Config.MaxStall, v.EffectiveMaxRouteRuns())
	if len(g.Dirs) > 0 {
		shortDirs := make([]string, 0, len(g.Dirs))
		for _, d := range g.Dirs {
			shortDirs = append(shortDirs, compactHomePath(d))
		}
		fmt.Fprintf(w, "  dirs=%s\n", strings.Join(shortDirs, ", "))
	}

	// 0. Concrete Scenes / Phenomena anchoring this Goal
	renderScenesSection(w, v, opts)

	// 1. You Are Here
	if focus := v.FindItem(g.FocusID); focus != nil {
		chain := v.PathToRoot(focus.ID)
		parts := make([]string, 0, len(chain))
		for _, it := range chain {
			parts = append(parts, fmt.Sprintf("%s %s", it.ID, truncate(it.Title, 28)))
		}
		depth := v.UnresolvedFlawDepth(focus.ID)
		depthMark := fmt.Sprintf("未解矛盾深度 %d/%d", depth, g.Config.MaxDepth)
		if depth >= g.Config.MaxDepth {
			depthMark += " !"
		}
		fmt.Fprintf(w, "\n[YOU ARE HERE]\n")
		fmt.Fprintf(w, "  %s  [%s]\n", strings.Join(parts, " -> "), depthMark)
		if focus.StopIf != "" && focus.ApprovedBudget > 0 {
			if focus.Probation {
				fmt.Fprintf(w, "  复活试用剩余: %d 轮 (来源 %s) | 止损条件: %s\n", focus.ApprovedBudget, focus.RevivedFrom, focus.StopIf)
			} else {
				fmt.Fprintf(w, "  续期剩余: %d 轮 | 止损条件: %s\n", focus.ApprovedBudget, focus.StopIf)
			}
		}
	}

	var excluded, baselines, live []*store.Item
	for _, r := range v.Routes() {
		switch r.Status {
		case store.StatusAbandoned:
			excluded = append(excluded, r)
		case store.StatusBaseline:
			baselines = append(baselines, r)
		default:
			live = append(live, r)
		}
	}

	// 2. Excluded Routes & Lessons
	if len(excluded) > 0 {
		fmt.Fprintf(w, "\n[EXCLUDED ROUTES & LESSONS]\n")
		for _, r := range excluded {
			desc := v.SubtreeDescendantCount(r.ID)
			subCosts := v.SubtreeCostCounts(r.ID)
			var meta []string
			meta = append(meta, fmt.Sprintf("%d runs/%s", subCosts.Total(), subCosts.String()))
			collapsed := !opts.ExpandClosed && desc > 0
			if collapsed {
				meta = append(meta, fmt.Sprintf("含%d个矛盾已折叠", desc))
			}
			fmt.Fprintf(w, "  ✗ %s %s  [%s]\n", r.ID, r.Title, strings.Join(meta, " | "))
			if r.Lesson != "" {
				fmt.Fprintf(w, "      死因: %s\n", r.Lesson)
			}
			for _, sp := range r.Sparks {
				if sp.Status == store.SparkOpen {
					fmt.Fprintf(w, "      💡 跨路火花 (来自 %s): %s\n", sparkSourceLabel(v, sp.FromID), sp.Note)
				}
			}
			if !collapsed {
				children := v.ChildrenOf(r.ID)
				for i, ch := range children {
					renderFlawTree(w, v, ch, "    ", i == len(children)-1, opts)
				}
			}
		}
	}

	// 2b. Frozen Showdown Baselines / Wild Specimens
	if len(baselines) > 0 {
		if v.IsWild() {
			fmt.Fprintf(w, "\n[SPECIMENS & BASELINES (奇异标本与对照基线)]\n")
		} else {
			fmt.Fprintf(w, "\n[BASELINES (赛马对照基线)]\n")
		}
		for _, r := range baselines {
			desc := v.SubtreeDescendantCount(r.ID)
			subCosts := v.SubtreeCostCounts(r.ID)
			var meta []string
			badge := "⛨"
			label := "已封存基线"
			if r.Novelty != "" {
				badge = "🧬"
				label = "奇异标本"
			}
			meta = append(meta, label, fmt.Sprintf("%d runs/%s", subCosts.Total(), subCosts.String()))
			collapsed := !opts.ExpandClosed && desc > 0
			if collapsed {
				meta = append(meta, fmt.Sprintf("含%d个矛盾已折叠", desc))
			}
			fmt.Fprintf(w, "  %s %s %s  [%s]\n", badge, r.ID, r.Title, strings.Join(meta, " | "))
			if r.Novelty != "" {
				fmt.Fprintf(w, "      新机制: %s\n", r.Novelty)
			}
			if r.Lesson != "" {
				if r.Novelty != "" {
					fmt.Fprintf(w, "      体征/奇异信号: %s\n", r.Lesson)
				} else {
					fmt.Fprintf(w, "      战绩/天花板: %s\n", r.Lesson)
				}
			}
			for _, sp := range r.Sparks {
				if sp.Status == store.SparkOpen {
					fmt.Fprintf(w, "      💡 跨路火花 (来自 %s): %s\n", sparkSourceLabel(v, sp.FromID), sp.Note)
				}
			}
			if !collapsed {
				children := v.ChildrenOf(r.ID)
				for i, ch := range children {
					renderFlawTree(w, v, ch, "    ", i == len(children)-1, opts)
				}
			}
		}
	}

	// 2c. Positive Deltas originated from this goal
	renderGoalDeltasSection(w, v, opts)

	// 3. Active & Candidate Routes
	fmt.Fprintf(w, "\n[ROUTES]\n")
	if len(live) == 0 {
		if v.IsWild() {
			fmt.Fprintf(w, "  (当前无在研新物种，请抛开旧积木放飞立项: expnote route \"新物种\" --novelty \"新动力学\" --taboo \"踩碎哪条主流教条\" [--hybrid \"R?+R?\"])\n")
		} else if len(excluded) == 0 && len(baselines) == 0 {
			fmt.Fprintf(w, "  (暂无技术路线，可用 expnote route \"路线构想\" --e2e \"如何验证目标\" --ceiling \"结构上限\" 添加)\n")
		} else {
			fmt.Fprintf(w, "  (当前无推进中路线，请提出与已有基线/死路结构本质不同的新路线同台赛马: expnote route \"...\" --solves \"...\" --ceiling \"...\")\n")
		}
	} else {
		for idx, r := range live {
			if idx > 0 {
				fmt.Fprintln(w)
			}
			renderLiveRoute(w, v, r, opts)
		}
	}

	// 4. Highlights (High Potential / Interesting)
	var potentials, interestings []*store.Item
	for _, it := range v.Items() {
		if v.IsEffectivelyClosed(it.ID) || it.Status == store.StatusResolved {
			continue
		}
		switch it.Tag {
		case store.TagPotential:
			potentials = append(potentials, it)
		case store.TagInteresting:
			interestings = append(interestings, it)
		}
	}
	if len(potentials) > 0 || len(interestings) > 0 {
		fmt.Fprintf(w, "\n[HIGHLIGHTS]\n")
		for _, it := range potentials {
			idle := g.TotalRuns - it.LastTouchedRun
			fmt.Fprintf(w, "  ★ 高潜力  %s %s  (%s | 搁置:%d轮)  理由: %s\n",
				it.ID, it.Title, v.SubtreeCostCounts(it.ID).String(), idle, it.TagWhy)
		}
		for _, it := range interestings {
			idle := g.TotalRuns - it.LastTouchedRun
			fmt.Fprintf(w, "  ✦ 有趣    %s %s  (%s | 搁置:%d轮)  理由: %s\n",
				it.ID, it.Title, v.SubtreeCostCounts(it.ID).String(), idle, it.TagWhy)
		}
	}

	// 5. Structural Alerts
	alerts := v.Alerts()
	if len(alerts) > 0 {
		fmt.Fprintf(w, "\n[ALERTS]\n")
		for _, a := range alerts {
			fmt.Fprintf(w, "  ! [%s] %s\n", a.Code, a.Message)
		}
	}

	// 6. Meta Method Budget Hints
	hints := v.BudgetHints()
	if len(hints) > 0 {
		if v.IsWild() {
			fmt.Fprintf(w, "\n[WILD MODE]\n")
		} else {
			fmt.Fprintf(w, "\n[BUDGET HINT]\n")
		}
		for _, h := range hints {
			fmt.Fprintf(w, "  -> %s\n", h)
		}
	}

	// 6b. Cross-disciplinary provocation in wild mode
	if v.IsWild() {
		fmt.Fprintf(w, "\n[WILD PROVOCATION (跨学科放飞挑衅)]\n")
		fmt.Fprintf(w, "  ⚡ %s\n", v.WildProvocation())
	}

	// 7. Global Proven Deltas (unified local store, zero external DB!)
	shouldShowAlpha := !opts.SkipAlpha && (opts.ForceAlpha || v.ResearchPhase() != store.PhaseExploit)
	if shouldShowAlpha {
		proven := v.Store.ProvenDeltas()
		if len(proven) > 0 {
			fmt.Fprintf(w, "\n[PROVEN DELTAS (全局实证武器库)]  (立路线/攻矛盾前优先对照已超越公开强基线的实证增量)\n")
			for _, d := range proven {
				statusTag := ""
				if d.Status == store.DeltaNarrowed {
					statusTag = " [边界已收缩]"
				}
				keyPart := d.ID
				if d.Key != "" {
					keyPart = fmt.Sprintf("%s/%s", d.ID, d.Key)
				}
				fmt.Fprintf(w, "  ◆ %s [%s]%s: 胜过 %s -> %s\n",
					keyPart, d.Domain, statusTag, truncate(d.BeatsBaseline, 32), truncate(d.Title, 54))
			}
			fmt.Fprintf(w, "  (查看完整实证增益、适用边界与源码入口: expnote alpha；直接复用: route --deltas <D#>)\n")
		}
	}
}

func sparkSourceLabel(v *store.GoalView, fromID string) string {
	src := v.Store.FindItem(fromID)
	if src != nil && src.GoalID != "" && src.GoalID != v.Goal.ID {
		return fmt.Sprintf("%s@%s", src.ID, v.Store.GoalLabel(src.GoalID))
	}
	return fromID
}

func renderLiveRoute(w io.Writer, v *store.GoalView, r *store.Item, opts RenderOptions) {
	tagMark := tagBadge(r.Tag)
	focusMark := ""
	if v.Goal.FocusID == r.ID {
		focusMark = " <- 当前"
	}

	var meta []string
	meta = append(meta, statusLabel(r))
	if !v.IsWild() && r.EndToEnd == "" && (r.Status == store.StatusActive || r.Status == store.StatusCandidate) {
		meta = append(meta, "雏形·未接端到端")
	}
	subCosts := v.SubtreeCostCounts(r.ID)
	if subCosts.Total() != len(r.Runs) {
		meta = append(meta, fmt.Sprintf("%d runs(总计%s)", len(r.Runs), subCosts.String()))
	} else {
		meta = append(meta, subCosts.String())
	}
	if capRuns := v.EffectiveMaxRouteRuns(); capRuns > 0 && !v.IsBreakthroughRoute(r.ID) && r.Status != store.StatusResolved {
		quotaLabel := "探索配额"
		if v.IsWild() {
			quotaLabel = "闪电配额"
		}
		quota := fmt.Sprintf("%s%d/%d", quotaLabel, subCosts.Total(), capRuns)
		if subCosts.Total() >= capRuns {
			quota += "!"
		}
		meta = append(meta, quota)
	}
	if d := v.SubtreeMaxUnresolvedDepth(r.ID); d > 0 {
		meta = append(meta, fmt.Sprintf("矛盾深度%d", d))
	}
	if r.StallCount > 0 && r.Status != store.StatusResolved {
		meta = append(meta, fmt.Sprintf("连续无进展%d", r.StallCount))
	}

	fmt.Fprintf(w, "  %s %s%s  [%s]%s\n",
		r.ID, r.Title, tagMark, strings.Join(meta, " | "), focusMark)

	if r.RevivedFrom != "" {
		if r.Lesson != "" {
			fmt.Fprintf(w, "     ↳ 凭 %s 复活 (原死因: %s)\n", sparkSourceLabel(v, r.RevivedFrom), r.Lesson)
		} else {
			fmt.Fprintf(w, "     ↳ 凭 %s 复活\n", sparkSourceLabel(v, r.RevivedFrom))
		}
	}
	if r.Novelty != "" {
		fmt.Fprintf(w, "     ↳ 新物种机制: %s\n", r.Novelty)
	}
	if r.Taboo != "" {
		fmt.Fprintf(w, "     ↳ 踩碎教条: %s\n", r.Taboo)
	}
	if r.Hybrid != "" {
		fmt.Fprintf(w, "     ↳ 跨物种杂交: %s\n", r.Hybrid)
	}
	if r.Breaks != "" {
		fmt.Fprintf(w, "     ↳ 破框打破: %s\n", r.Breaks)
	}
	if r.Solves != "" {
		fmt.Fprintf(w, "     ↳ 绕开: %s\n", r.Solves)
	}
	if r.EndToEnd != "" {
		fmt.Fprintf(w, "     ↳ 接回目标: %s\n", r.EndToEnd)
	}
	if r.Ceiling != "" {
		fmt.Fprintf(w, "     ↳ 架构天花板: %s\n", r.Ceiling)
	}
	if len(r.Scenes) > 0 {
		fmt.Fprintf(w, "     ↳ 目标场景: %s\n", strings.Join(r.Scenes, ", "))
	}
	if len(r.UsesDeltas) > 0 {
		fmt.Fprintf(w, "     ↳ 复用武器: %s\n", strings.Join(r.UsesDeltas, ", "))
	}
	for _, sp := range r.Sparks {
		if sp.Status == store.SparkOpen && sp.FromID != r.RevivedFrom {
			fmt.Fprintf(w, "     💡 跨路火花 (来自 %s): %s\n", sparkSourceLabel(v, sp.FromID), sp.Note)
		}
	}

	children := v.ChildrenOf(r.ID)
	for i, ch := range children {
		renderFlawTree(w, v, ch, "  ", i == len(children)-1, opts)
	}
}

func renderFlawTree(w io.Writer, v *store.GoalView, it *store.Item, prefix string, isLast bool, opts RenderOptions) {
	branch := prefix + "├─ "
	childPrefix := prefix + "│  "
	if isLast {
		branch = prefix + "└─ "
		childPrefix = prefix + "   "
	}

	tagMark := tagBadge(it.Tag)
	focusMark := ""
	if v.Goal.FocusID == it.ID {
		focusMark = " <- 当前"
	}

	desc := v.SubtreeDescendantCount(it.ID)
	collapsed := it.Status == store.StatusAbandoned && !opts.ExpandClosed && desc > 0

	var meta []string
	meta = append(meta, statusLabel(it))
	meta = append(meta, v.ItemCostCounts(it.ID).String())
	if it.Status == store.StatusActive || it.Status == store.StatusPaused {
		meta = append(meta, fmt.Sprintf("深度%d", v.UnresolvedFlawDepth(it.ID)))
	}
	if collapsed {
		meta = append(meta, fmt.Sprintf("含%d个子矛盾已折叠", desc))
	}
	if it.StallCount > 0 && it.Status != store.StatusAbandoned && it.Status != store.StatusResolved {
		meta = append(meta, fmt.Sprintf("连续无进展%d", it.StallCount))
	}

	fmt.Fprintf(w, "%s%s %s%s  [%s]%s\n",
		branch, it.ID, it.Title, tagMark, strings.Join(meta, " | "), focusMark)
	if it.Status == store.StatusAbandoned && it.Lesson != "" {
		fmt.Fprintf(w, "%s   死因: %s\n", childPrefix, it.Lesson)
	}

	if collapsed {
		return
	}
	children := v.ChildrenOf(it.ID)
	for i, ch := range children {
		renderFlawTree(w, v, ch, childPrefix, i == len(children)-1, opts)
	}
}

func tagBadge(tag string) string {
	switch tag {
	case store.TagPotential:
		return " ★高潜力"
	case store.TagInteresting:
		return " ✦有趣"
	default:
		return ""
	}
}

func statusLabel(it *store.Item) string {
	if it.ReviewRequired && it.Status != store.StatusAbandoned {
		return "需表态!"
	}
	if it.Probation && it.Status == store.StatusActive {
		return fmt.Sprintf("试用期(剩%d轮)", it.ApprovedBudget)
	}
	switch it.Status {
	case store.StatusActive:
		if it.Kind == store.KindFlaw {
			return "攻关中"
		}
		return "推进中"
	case store.StatusCandidate:
		return "备选"
	case store.StatusPaused:
		return "暂搁"
	case store.StatusBaseline:
		return "已封存基线"
	case store.StatusResolved:
		if it.Kind == store.KindRoute {
			return "已跑通"
		}
		return "已解决"
	case store.StatusAbandoned:
		if it.Kind == store.KindRoute {
			return "已排除"
		}
		return "已放弃"
	default:
		return it.Status
	}
}

// RenderItemDetail prints full history for a single route or flaw (`expnote show <R#|F#>`).
func RenderItemDetail(w io.Writer, v *store.GoalView, it *store.Item) {
	kindLabel := "技术路线"
	if it.Kind == store.KindFlaw {
		kindLabel = "核心矛盾/攻关"
	}
	fmt.Fprintf(w, "%s [%s | %s]: %s\n", it.ID, kindLabel, v.Store.GoalLabel(v.Goal.ID), it.Title)
	fmt.Fprintf(w, "  状态: %s", statusLabel(it))
	if it.ParentID != "" {
		fmt.Fprintf(w, " | 所属: %s | 未解矛盾深度: %d/%d", it.ParentID, v.UnresolvedFlawDepth(it.ID), v.Goal.Config.MaxDepth)
	}
	fmt.Fprintln(w)
	if it.Novelty != "" {
		fmt.Fprintf(w, "  新物种机制: %s\n", it.Novelty)
	}
	if it.Taboo != "" {
		fmt.Fprintf(w, "  踩碎主流教条: %s\n", it.Taboo)
	}
	if it.Hybrid != "" {
		fmt.Fprintf(w, "  跨物种杂交: %s\n", it.Hybrid)
	}
	if it.Breaks != "" {
		fmt.Fprintf(w, "  破框打破大前提: %s\n", it.Breaks)
	}
	if it.Solves != "" {
		fmt.Fprintf(w, "  绕开旧死结: %s\n", it.Solves)
	}
	if it.EndToEnd != "" {
		fmt.Fprintf(w, "  接回目标方式: %s\n", it.EndToEnd)
	}
	if it.Ceiling != "" {
		fmt.Fprintf(w, "  架构天花板自检: %s\n", it.Ceiling)
	}
	if len(it.Scenes) > 0 {
		fmt.Fprintf(w, "  目标场景: %s\n", strings.Join(it.Scenes, ", "))
	}
	if len(it.UsesDeltas) > 0 {
		fmt.Fprintf(w, "  复用武器: %s\n", strings.Join(it.UsesDeltas, ", "))
	}
	if it.Lesson != "" {
		fmt.Fprintf(w, "  死因/教训: %s\n", it.Lesson)
	}
	if it.RevivedFrom != "" {
		probText := ""
		if it.Probation {
			probText = fmt.Sprintf("（试用期剩余 %d 轮）", it.ApprovedBudget)
		}
		fmt.Fprintf(w, "  复活来源: %s%s\n", sparkSourceLabel(v, it.RevivedFrom), probText)
	}
	if it.Tag != "" {
		fmt.Fprintf(w, "  标签: %s (%s)\n", it.Tag, it.TagWhy)
	}
	if it.OriginID != "" {
		fmt.Fprintf(w, "  创建时上下文焦点: %s\n", it.OriginID)
	}
	if it.ReviewRequired {
		fmt.Fprintf(w, "  门禁阻塞: %s\n", it.ReviewReason)
	}
	if it.StopIf != "" {
		fmt.Fprintf(w, "  续期止损条件: %s (剩余预算: %d 轮)\n", it.StopIf, it.ApprovedBudget)
	}

	children := v.ChildrenOf(it.ID)
	if len(children) > 0 {
		fmt.Fprintf(w, "\n[FLAWS (%d)]\n", len(children))
		for i, ch := range children {
			renderFlawTree(w, v, ch, "  ", i == len(children)-1, RenderOptions{ExpandClosed: true})
		}
	}

	fmt.Fprintf(w, "\n[RUNS (%d)]\n", len(it.Runs))
	if len(it.Runs) == 0 {
		fmt.Fprintf(w, "  (暂无实验记录)\n")
	}
	for _, r := range it.Runs {
		vStr := ""
		if r.Resolved {
			vStr += " +resolved"
		}
		if len(r.Scenes) > 0 {
			vStr += " scenes:" + strings.Join(r.Scenes, ",")
		}
		if len(r.Emerges) > 0 {
			vStr += " +emerges:" + strings.Join(r.Emerges, ",")
		}
		fmt.Fprintf(w, "  #%d [%s | %s%s] %s\n", r.Seq, r.Effect, r.EffectiveCost(), vStr, r.Summary)
	}

	if len(it.Sparks) > 0 {
		fmt.Fprintf(w, "\n[SPARKS (%d)]\n", len(it.Sparks))
		for _, sp := range it.Sparks {
			label := "待验"
			switch sp.Status {
			case store.SparkVerified:
				label = "已证实"
			case store.SparkDisproved:
				label = "已证伪"
			}
			line := fmt.Sprintf("  [%s] 来自 %s: %s", label, sparkSourceLabel(v, sp.FromID), sp.Note)
			if sp.Outcome != "" {
				line += fmt.Sprintf(" | 结果: %s", sp.Outcome)
			}
			fmt.Fprintln(w, line)
		}
	}

	var decs []*store.Decision
	for _, d := range v.Goal.Decisions {
		if d.ItemID == it.ID || d.TargetID == it.ID {
			decs = append(decs, d)
		}
	}
	if len(decs) > 0 {
		fmt.Fprintf(w, "\n[DECISIONS (%d)]\n", len(decs))
		for _, d := range decs {
			extra := ""
			if d.TargetID != "" {
				extra += " -> " + d.TargetID
			}
			if d.Budget > 0 {
				extra += fmt.Sprintf(" (budget=%d, stop_if=%q)", d.Budget, d.StopIf)
			}
			fmt.Fprintf(w, "  #%d %s %s%s | 理由: %s\n", d.Seq, d.ItemID, d.Action, extra, d.Reason)
		}
	}
}

func renderScenesSection(w io.Writer, v *store.GoalView, opts RenderOptions) {
	var visible []*store.Scene
	for _, sc := range v.Store.ScenesForGoal(v.Goal.ID) {
		if sc.Status == store.SceneRetired && !opts.ExpandClosed {
			continue
		}
		visible = append(visible, sc)
	}
	if len(visible) == 0 {
		return
	}
	fmt.Fprintf(w, "\n[SCENES (具体场景与现象锚点)]\n")
	for _, sc := range visible {
		glyph, badge := sceneStatusDisplay(v.Store, sc, v.Goal.ID)
		fmt.Fprintf(w, "  %s %s %s  [%s]\n", glyph, sc.ID, sc.Title, badge)
		showBody := sc.Status == store.SceneOpen || opts.ExpandClosed
		if showBody {
			if sc.Observed != "" {
				fmt.Fprintf(w, "      现象: %s\n", sc.Observed)
			}
			if sc.Expected != "" {
				fmt.Fprintf(w, "      期望: %s\n", sc.Expected)
			}
		}
		if opts.ExpandClosed && sc.Evidence != "" {
			label := "证据"
			if sc.Status == store.SceneRetired {
				label = "归档原因"
			}
			fmt.Fprintf(w, "      %s: %s\n", label, sc.Evidence)
		}
	}
}

func sceneStatusDisplay(st *store.Store, sc *store.Scene, scopedGoalID string) (string, string) {
	var extra []string
	if scopedGoalID == "" {
		if len(sc.GoalIDs) == 0 {
			extra = append(extra, "未归属")
		} else {
			labels := make([]string, 0, len(sc.GoalIDs))
			for _, gid := range sc.GoalIDs {
				labels = append(labels, st.GoalLabel(gid))
			}
			extra = append(extra, strings.Join(labels, ","))
		}
	} else if len(sc.GoalIDs) > 1 {
		var others []string
		for _, gid := range sc.GoalIDs {
			if !strings.EqualFold(gid, scopedGoalID) {
				others = append(others, st.GoalLabel(gid))
			}
		}
		if len(others) > 0 {
			extra = append(extra, "共享:"+strings.Join(others, ","))
		}
	}

	var glyph, status string
	switch sc.Status {
	case store.SceneEmerged:
		glyph = "✓"
		if sc.VerifiedBy != "" {
			status = fmt.Sprintf("已涌现: %s", sc.VerifiedBy)
		} else {
			status = "已涌现"
		}
	case store.SceneRetired:
		glyph = "×"
		status = "已归档"
	default:
		cov := st.CoverageForScene(sc.ID, scopedGoalID)
		if len(cov.LiveRoutes) > 0 {
			glyph = "◐"
			status = fmt.Sprintf("探索中: %s", strings.Join(cov.LiveRoutes, ","))
		} else if len(cov.ClosedRoutes) > 0 {
			glyph = "○"
			status = fmt.Sprintf("未触及 | 曾试: %s", strings.Join(cov.ClosedRoutes, ","))
		} else {
			glyph = "○"
			status = "未触及"
		}
	}
	if len(extra) > 0 {
		return glyph, strings.Join(append([]string{status}, extra...), " | ")
	}
	return glyph, status
}

// RenderSceneList prints scenes globally or scoped to goalID.
func RenderSceneList(w io.Writer, st *store.Store, scopedGoalID string, includeRetired bool) {
	source := st.Scenes
	header := "SCENES (全局具体场景与灵感"
	if scopedGoalID != "" {
		source = st.ScenesForGoal(scopedGoalID)
		header = fmt.Sprintf("SCENES (%s 具体场景与现象锚点", st.GoalLabel(scopedGoalID))
	}
	var list []*store.Scene
	for _, sc := range source {
		if sc.Status == store.SceneRetired && !includeRetired {
			continue
		}
		list = append(list, sc)
	}
	if len(list) == 0 {
		fmt.Fprintln(w, "(暂无具体场景记录；可用 expnote scene \"场景标题或灵感\" [--obs \"观察到的现象\"] [--expect \"期望涌现的行为\"] 添加)")
		return
	}
	fmt.Fprintf(w, "[%s | %d)]\n", header, len(list))
	for _, sc := range list {
		glyph, badge := sceneStatusDisplay(st, sc, scopedGoalID)
		fmt.Fprintf(w, "  %s %s %s  [%s]\n", glyph, sc.ID, sc.Title, badge)
		if sc.Observed != "" {
			fmt.Fprintf(w, "      现象: %s\n", sc.Observed)
		}
		if sc.Expected != "" {
			fmt.Fprintf(w, "      期望: %s\n", sc.Expected)
		}
		if sc.Evidence != "" {
			label := "实测证据"
			if sc.Status == store.SceneRetired {
				label = "归档原因"
			}
			fmt.Fprintf(w, "      %s: %s\n", label, sc.Evidence)
		}
	}
}

// RenderSceneDetail prints full details and cross-goal route/run linkage for a single Scene.
func RenderSceneDetail(w io.Writer, st *store.Store, sc *store.Scene) {
	_, badge := sceneStatusDisplay(st, sc, "")
	fmt.Fprintf(w, "%s [具体场景/现象锚点]: %s\n", sc.ID, sc.Title)
	fmt.Fprintf(w, "  状态: %s\n", badge)
	if sc.Observed != "" {
		fmt.Fprintf(w, "  观察现象: %s\n", sc.Observed)
	}
	if sc.Expected != "" {
		fmt.Fprintf(w, "  期望行为: %s\n", sc.Expected)
	}
	if sc.VerifiedBy != "" {
		fmt.Fprintf(w, "  验证节点: %s\n", sc.VerifiedBy)
	}
	if sc.Evidence != "" {
		label := "实测证据"
		if sc.Status == store.SceneRetired {
			label = "归档原因"
		}
		fmt.Fprintf(w, "  %s: %s\n", label, sc.Evidence)
	}

	cov := st.CoverageForScene(sc.ID, "")
	fmt.Fprintf(w, "\n[COVERAGE]\n")
	if len(cov.LiveRoutes) == 0 && len(cov.ClosedRoutes) == 0 {
		fmt.Fprintf(w, "  (暂无路线触及该场景)\n")
	} else {
		if len(cov.LiveRoutes) > 0 {
			fmt.Fprintf(w, "  在研/活跃路线: %s\n", strings.Join(cov.LiveRoutes, ", "))
		}
		if len(cov.ClosedRoutes) > 0 {
			fmt.Fprintf(w, "  历史已闭路线:  %s\n", strings.Join(cov.ClosedRoutes, ", "))
		}
	}

	refs := st.RunsForScene(sc.ID)
	fmt.Fprintf(w, "\n[LINKED RUNS (%d)]\n", len(refs))
	if len(refs) == 0 {
		fmt.Fprintf(w, "  (暂无关联实验记录)\n")
	}
	for _, ref := range refs {
		em := ""
		if ref.Emerged {
			em = " +emerged"
		}
		fmt.Fprintf(w, "  #%d %s(%s) [%s | %s%s] %s\n",
			ref.Run.Seq, ref.ItemID, st.GoalLabel(ref.GoalID), ref.Run.Effect, ref.Run.EffectiveCost(), em, ref.Run.Summary)
	}
}

func renderGoalDeltasSection(w io.Writer, v *store.GoalView, opts RenderOptions) {
	var visible []*store.Delta
	for _, d := range v.Store.DeltasForGoal(v.Goal.ID) {
		if d.Status == store.DeltaRetired && !opts.ExpandClosed {
			continue
		}
		visible = append(visible, d)
	}
	if len(visible) == 0 {
		return
	}
	fmt.Fprintf(w, "\n[DELTAS (本目标正向小武器)]\n")
	for _, d := range visible {
		glyph, badge := deltaStatusDisplay(v.Store, d, v.Goal.ID)
		fmt.Fprintf(w, "  %s %s %s  [%s]\n", glyph, d.ID, d.Title, badge)
		showBody := d.Status == store.DeltaActive || opts.ExpandClosed
		if showBody {
			if d.Gain != "" {
				fmt.Fprintf(w, "      收益: %s\n", d.Gain)
			}
			var sub []string
			if d.Scope != "" {
				sub = append(sub, "边界: "+d.Scope)
			}
			if d.CodeRef != "" {
				sub = append(sub, "代码: "+d.CodeRef)
			}
			if len(sub) > 0 {
				fmt.Fprintf(w, "      %s\n", strings.Join(sub, " | "))
			}
		}
		if opts.ExpandClosed && d.Status == store.DeltaRetired && d.RetireNote != "" {
			fmt.Fprintf(w, "      归档原因: %s\n", d.RetireNote)
		}
	}
}

func deltaSourceLabel(st *store.Store, d *store.Delta) string {
	var parts []string
	if d.SourceGoalID != "" {
		parts = append(parts, st.GoalLabel(d.SourceGoalID))
	} else if d.SourceProject != "" {
		parts = append(parts, d.SourceProject)
	}
	if d.FromID != "" {
		parts = append(parts, "来自 "+d.FromID)
	}
	if len(parts) == 0 {
		return "全局"
	}
	return strings.Join(parts, " · ")
}

func deltaStatusDisplay(st *store.Store, d *store.Delta, scopedGoalID string) (string, string) {
	var parts []string
	if scopedGoalID == "" {
		if src := deltaSourceLabel(st, d); src != "全局" {
			parts = append(parts, src)
		}
	} else if d.FromID != "" {
		parts = append(parts, "来自 "+d.FromID)
	}
	if d.Key != "" {
		parts = append(parts, d.Key)
	}
	switch d.Status {
	case store.DeltaProven:
		parts = append(parts, "实证胜SOTA")
		return "◆", strings.Join(parts, " | ")
	case store.DeltaNarrowed:
		parts = append(parts, "实证·边界已收缩")
		return "◆", strings.Join(parts, " | ")
	case store.DeltaRetired:
		parts = append(parts, "已归档")
		return "×", strings.Join(parts, " | ")
	default:
		usage := st.UsageForDelta(d.ID, scopedGoalID)
		if len(usage.LiveRoutes) > 0 {
			parts = append(parts, "被 "+strings.Join(usage.LiveRoutes, ",")+" 复用")
		} else if len(usage.ClosedRoutes) > 0 {
			parts = append(parts, "待复用 | 曾被 "+strings.Join(usage.ClosedRoutes, ",")+" 复用")
		} else {
			parts = append(parts, "待复用")
		}
		return "◈", strings.Join(parts, " | ")
	}
}

// RenderDeltaList prints global positive deltas (`expnote delta`).
func RenderDeltaList(w io.Writer, st *store.Store, provenOnly, includeRetired bool) {
	var list []*store.Delta
	if provenOnly {
		list = st.ProvenDeltas()
	} else {
		for _, d := range st.Deltas {
			if d.Status == store.DeltaRetired && !includeRetired {
				continue
			}
			list = append(list, d)
		}
	}
	if len(list) == 0 {
		if provenOnly {
			fmt.Fprintln(w, "(全局武器库中暂无已通过 proven 门禁的实证增量；用 expnote delta <D#> --prove 升级)")
		} else {
			fmt.Fprintln(w, "(全局暂无正向小武器；可用 expnote delta \"小武器名\" [--from R#] --gain \"实测收益\" --scope \"边界\" --code \"路径\" 沉淀)")
		}
		return
	}
	title := "DELTAS (全局正向武器库"
	if provenOnly {
		title = "PROVEN DELTAS (全局实证武器库"
	}
	fmt.Fprintf(w, "[%s | %d)]\n", title, len(list))
	for _, d := range list {
		glyph, badge := deltaStatusDisplay(st, d, "")
		fmt.Fprintf(w, "  %s %s %s  [%s]\n", glyph, d.ID, d.Title, badge)
		if d.Domain != "" || d.BeatsBaseline != "" {
			var head []string
			if d.Domain != "" {
				head = append(head, "领域: "+d.Domain)
			}
			if d.BeatsBaseline != "" {
				head = append(head, "胜过: "+d.BeatsBaseline)
			}
			fmt.Fprintf(w, "      %s\n", strings.Join(head, " | "))
		}
		if d.Gain != "" {
			fmt.Fprintf(w, "      收益: %s\n", d.Gain)
		}
		if d.Scope != "" {
			fmt.Fprintf(w, "      边界: %s\n", d.Scope)
		}
		if d.CodeRef != "" {
			fmt.Fprintf(w, "      代码: %s\n", d.CodeRef)
		}
		if d.Status == store.DeltaRetired && d.RetireNote != "" {
			fmt.Fprintf(w, "      归档原因: %s\n", d.RetireNote)
		}
	}
}

// RenderDeltaDetail prints full info and cross-goal reuse history for a single Delta.
func RenderDeltaDetail(w io.Writer, st *store.Store, d *store.Delta) {
	_, badge := deltaStatusDisplay(st, d, "")
	fmt.Fprintf(w, "%s [正向武器]: %s\n", d.ID, d.Title)
	fmt.Fprintf(w, "  状态: %s\n", badge)
	if d.Key != "" {
		fmt.Fprintf(w, "  代号: %s\n", d.Key)
	}
	if d.Domain != "" {
		fmt.Fprintf(w, "  领域: %s\n", d.Domain)
	}
	if src := deltaSourceLabel(st, d); src != "全局" {
		fmt.Fprintf(w, "  来源: %s\n", src)
	}
	if d.BeatsBaseline != "" {
		fmt.Fprintf(w, "  胜过基线: %s\n", d.BeatsBaseline)
	}
	if d.Gain != "" {
		fmt.Fprintf(w, "  实测收益: %s\n", d.Gain)
	}
	if d.Scope != "" {
		fmt.Fprintf(w, "  适用边界: %s\n", d.Scope)
	}
	if d.CodeRef != "" {
		fmt.Fprintf(w, "  代码入口: %s\n", d.CodeRef)
	}
	if len(d.VerifiedIn) > 0 {
		fmt.Fprintf(w, "  历史实证项目: %s\n", strings.Join(d.VerifiedIn, ", "))
	}
	if d.Status == store.DeltaRetired && d.RetireNote != "" {
		fmt.Fprintf(w, "  归档原因: %s\n", d.RetireNote)
	}

	usage := st.UsageForDelta(d.ID, "")
	fmt.Fprintf(w, "\n[REUSE]\n")
	if len(usage.LiveRoutes) == 0 && len(usage.ClosedRoutes) == 0 {
		fmt.Fprintf(w, "  (暂无路线声明复用该小武器；立新路线时可附 --deltas %s)\n", d.ID)
	} else {
		if len(usage.LiveRoutes) > 0 {
			fmt.Fprintf(w, "  当前复用路线: %s\n", strings.Join(usage.LiveRoutes, ", "))
		}
		if len(usage.ClosedRoutes) > 0 {
			fmt.Fprintf(w, "  历史复用路线: %s\n", strings.Join(usage.ClosedRoutes, ", "))
		}
	}
}

// RenderAlphaList prints full details of proven/narrowed deltas (`expnote alpha [D#|key]`).
func RenderAlphaList(w io.Writer, st *store.Store, filter string) {
	proven := st.ProvenDeltas()
	if len(proven) == 0 {
		fmt.Fprintln(w, "(全局武器库中暂无 proven 实证增量；用 expnote delta <D#> --prove 升级，或 expnote import --deltas-json 导入)")
		return
	}
	needle := strings.ToUpper(strings.TrimSpace(filter))
	var matched []*store.Delta
	for _, d := range proven {
		if needle == "" ||
			strings.ToUpper(d.ID) == needle ||
			strings.Contains(strings.ToUpper(d.Key), needle) ||
			strings.Contains(strings.ToUpper(d.Domain), needle) ||
			strings.Contains(strings.ToUpper(d.Title), needle) {
			matched = append(matched, d)
		}
	}
	if len(matched) == 0 {
		fmt.Fprintf(w, "(未找到匹配 %q 的 proven 实证增量)\n", filter)
		return
	}
	fmt.Fprintf(w, "[PROVEN DELTAS (跨目标实证武器库 | %d)]\n", len(matched))
	for i, d := range matched {
		if i > 0 {
			fmt.Fprintln(w)
		}
		statusLabel := "active/proven"
		if d.Status == store.DeltaNarrowed {
			statusLabel = "narrowed(边界已收缩)"
		}
		keyHeader := d.ID
		if d.Key != "" {
			keyHeader = fmt.Sprintf("%s / %s", d.ID, d.Key)
		}
		fmt.Fprintf(w, "  ◆ %s  [%s | %s | 来源: %s]\n", keyHeader, d.Domain, statusLabel, deltaSourceLabel(st, d))
		fmt.Fprintf(w, "    胜过基线: %s\n", d.BeatsBaseline)
		fmt.Fprintf(w, "    核心机制: %s\n", d.Title)
		fmt.Fprintf(w, "    实证增益: %s\n", d.Gain)
		fmt.Fprintf(w, "    诚实边界: %s\n", d.Scope)
		fmt.Fprintf(w, "    源码入口: %s\n", d.CodeRef)
		usage := st.UsageForDelta(d.ID, "")
		var verified []string
		verified = append(verified, d.VerifiedIn...)
		for _, gl := range usage.Goals {
			if !containsText(verified, gl) {
				verified = append(verified, gl)
			}
		}
		if len(verified) > 0 {
			fmt.Fprintf(w, "    关联/实证范围: %s\n", strings.Join(verified, ", "))
		}
	}
}

// RenderSearchHits renders cross-goal search results.
func RenderSearchHits(w io.Writer, query string, hits []store.SearchHit) {
	if len(hits) == 0 {
		fmt.Fprintf(w, "(全局库中未找到包含 %q 的目标、路线、矛盾、场景或武器)\n", query)
		return
	}
	fmt.Fprintf(w, "[SEARCH %q | %d 条匹配]\n", query, len(hits))
	for _, h := range hits {
		fmt.Fprintf(w, "  [%s] %s (%s | %s) %s\n", h.Kind, h.ID, h.GoalRef, h.Status, truncate(h.Title, 64))
		if h.Snippet != "" && h.Snippet != h.Title && h.Snippet != h.ID {
			fmt.Fprintf(w, "      命中: %s\n", truncate(h.Snippet, 90))
		}
	}
}

func containsText(list []string, target string) bool {
	for _, s := range list {
		if strings.EqualFold(s, target) {
			return true
		}
	}
	return false
}

func compactHomePath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	cleanHome := filepath.Clean(home)
	if p == cleanHome {
		return "~"
	}
	if strings.HasPrefix(p, cleanHome+string(filepath.Separator)) {
		return "~" + p[len(cleanHome):]
	}
	return p
}

func truncate(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 1 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-1]) + "…"
}
