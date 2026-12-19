package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/liuzhengdong/expnote/internal/store"
)

// RenderOptions controls overview rendering behavior.
type RenderOptions struct {
	ExpandClosed bool                // when false (default), descendants of abandoned routes/flaws are collapsed
	ForceAlpha   bool                // when true (e.g. init/route/gate), always display [TEAM ALPHA] if available
	Deltas       []store.ProvenDelta // optional preloaded team alpha list; nil => auto-load when displayed
	SkipAlpha    bool                // explicitly suppress [TEAM ALPHA]
}

// RenderOverview writes a compact, single-screen route-and-flaw overview.
func RenderOverview(w io.Writer, nb *store.Notebook) {
	RenderOverviewWithOptions(w, nb, RenderOptions{})
}

// RenderOverviewWithOptions writes the overview with explicit display options.
func RenderOverviewWithOptions(w io.Writer, nb *store.Notebook, opts RenderOptions) {
	fmt.Fprintf(w, "[GOAL] %s\n", nb.Goal)
	modeText := ""
	if nb.IsWild() {
		modeText = "mode=WILD  "
	}
	fmt.Fprintf(w, "  %sphase=%s  runs=%d  since_goal_move=%d  max_depth=%d  max_stall=%d  max_route_runs=%d\n",
		modeText, nb.ResearchPhase(), nb.TotalRuns, nb.TotalRuns-nb.LastGoalMove, nb.Config.MaxDepth, nb.Config.MaxStall, nb.EffectiveMaxRouteRuns())

	// 0. Concrete Scenes / Phenomena anchoring the Goal
	renderScenesSection(w, nb, opts)

	// 1. You Are Here
	if focus := nb.FindItem(nb.FocusID); focus != nil {
		chain := nb.PathToRoot(focus.ID)
		parts := make([]string, 0, len(chain))
		for _, it := range chain {
			parts = append(parts, fmt.Sprintf("%s %s", it.ID, truncate(it.Title, 28)))
		}
		depth := nb.UnresolvedFlawDepth(focus.ID)
		depthMark := fmt.Sprintf("未解矛盾深度 %d/%d", depth, nb.Config.MaxDepth)
		if depth >= nb.Config.MaxDepth {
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

	// Split routes into excluded (abandoned), frozen baselines, vs live (active/candidate/paused/resolved).
	var excluded, baselines, live []*store.Item
	for _, r := range nb.Routes() {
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
			desc := nb.SubtreeDescendantCount(r.ID)
			subCosts := nb.SubtreeCostCounts(r.ID)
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
					fmt.Fprintf(w, "      💡 跨路火花 (来自 %s): %s\n", sp.FromID, sp.Note)
				}
			}
			if !collapsed {
				children := nb.ChildrenOf(r.ID)
				for i, ch := range children {
					renderFlawTree(w, nb, ch, "    ", i == len(children)-1, opts)
				}
			}
		}
	}

	// 2b. Frozen Showdown Baselines / Wild Specimens
	if len(baselines) > 0 {
		if nb.IsWild() {
			fmt.Fprintf(w, "\n[SPECIMENS & BASELINES (奇异标本与对照基线)]\n")
		} else {
			fmt.Fprintf(w, "\n[BASELINES (赛马对照基线)]\n")
		}
		for _, r := range baselines {
			desc := nb.SubtreeDescendantCount(r.ID)
			subCosts := nb.SubtreeCostCounts(r.ID)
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
					fmt.Fprintf(w, "      💡 跨路火花 (来自 %s): %s\n", sp.FromID, sp.Note)
				}
			}
			if !collapsed {
				children := nb.ChildrenOf(r.ID)
				for i, ch := range children {
					renderFlawTree(w, nb, ch, "    ", i == len(children)-1, opts)
				}
			}
		}
	}

	// 2c. Project-Local Positive Deltas (reusable weapons salvaged from routes/runs)
	renderDeltasSection(w, nb, opts)

	// 3. Active & Candidate Routes
	fmt.Fprintf(w, "\n[ROUTES]\n")
	if len(live) == 0 {
		if nb.IsWild() {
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
			renderLiveRoute(w, nb, r, opts)
		}
	}

	// 4. Highlights (High Potential / Interesting)
	var potentials, interestings []*store.Item
	for _, it := range nb.Items {
		if nb.IsEffectivelyClosed(it.ID) || it.Status == store.StatusResolved {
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
			idle := nb.TotalRuns - it.LastTouchedRun
			fmt.Fprintf(w, "  ★ 高潜力  %s %s  (%s | 搁置:%d轮)  理由: %s\n",
				it.ID, it.Title, nb.SubtreeCostCounts(it.ID).String(), idle, it.TagWhy)
		}
		for _, it := range interestings {
			idle := nb.TotalRuns - it.LastTouchedRun
			fmt.Fprintf(w, "  ✦ 有趣    %s %s  (%s | 搁置:%d轮)  理由: %s\n",
				it.ID, it.Title, nb.SubtreeCostCounts(it.ID).String(), idle, it.TagWhy)
		}
	}

	// 5. Structural Alerts
	alerts := nb.Alerts()
	if len(alerts) > 0 {
		fmt.Fprintf(w, "\n[ALERTS]\n")
		for _, a := range alerts {
			fmt.Fprintf(w, "  ! [%s] %s\n", a.Code, a.Message)
		}
	}

	// 6. Meta Method Budget Hints
	hints := nb.BudgetHints()
	if len(hints) > 0 {
		if nb.IsWild() {
			fmt.Fprintf(w, "\n[WILD MODE]\n")
		} else {
			fmt.Fprintf(w, "\n[BUDGET HINT]\n")
		}
		for _, h := range hints {
			fmt.Fprintf(w, "  -> %s\n", h)
		}
	}

	// 6b. Cross-disciplinary provocation in wild mode
	if nb.IsWild() {
		fmt.Fprintf(w, "\n[WILD PROVOCATION (跨学科放飞挑衅)]\n")
		fmt.Fprintf(w, "  ⚡ %s\n", nb.WildProvocation())
	}

	// 7. Team Alpha (beats-SOTA proven increments from shared commons DB)
	// Shown on init/route/gate, or whenever the project is in 0->1 explore / review-stall phase.
	shouldShowAlpha := !opts.SkipAlpha && (opts.ForceAlpha || nb.ResearchPhase() != store.PhaseExploit)
	if shouldShowAlpha {
		deltas := opts.Deltas
		if deltas == nil {
			deltas = store.LoadProvenDeltas("")
		}
		if len(deltas) > 0 {
			fmt.Fprintf(w, "\n[TEAM ALPHA (proven_deltas)]  (立路线/攻矛盾前优先对照团队已超越公开基线的实证增量)\n")
			for _, d := range deltas {
				statusTag := ""
				if d.Status == "narrowed" {
					statusTag = " [边界已收缩]"
				}
				fmt.Fprintf(w, "  ◆ %s [%s]%s: 胜过 %s -> %s\n",
					d.DeltaKey, d.Domain, statusTag, truncate(d.BeatsBaseline, 32), truncate(d.OurDelta, 54))
			}
			fmt.Fprintf(w, "  (查看完整实证增益、适用边界与源码入口: expnote alpha)\n")
		}
	}
}

func renderLiveRoute(w io.Writer, nb *store.Notebook, r *store.Item, opts RenderOptions) {
	tagMark := tagBadge(r.Tag)
	focusMark := ""
	if nb.FocusID == r.ID {
		focusMark = " <- 当前"
	}

	var meta []string
	meta = append(meta, statusLabel(r))
	if !nb.IsWild() && r.EndToEnd == "" && (r.Status == store.StatusActive || r.Status == store.StatusCandidate) {
		meta = append(meta, "雏形·未接端到端")
	}
	subCosts := nb.SubtreeCostCounts(r.ID)
	if subCosts.Total() != len(r.Runs) {
		meta = append(meta, fmt.Sprintf("%d runs(总计%s)", len(r.Runs), subCosts.String()))
	} else {
		meta = append(meta, subCosts.String())
	}
	if capRuns := nb.EffectiveMaxRouteRuns(); capRuns > 0 && !nb.IsBreakthroughRoute(r.ID) && r.Status != store.StatusResolved {
		quotaLabel := "探索配额"
		if nb.IsWild() {
			quotaLabel = "闪电配额"
		}
		quota := fmt.Sprintf("%s%d/%d", quotaLabel, subCosts.Total(), capRuns)
		if subCosts.Total() >= capRuns {
			quota += "!"
		}
		meta = append(meta, quota)
	}
	if d := nb.SubtreeMaxUnresolvedDepth(r.ID); d > 0 {
		meta = append(meta, fmt.Sprintf("矛盾深度%d", d))
	}
	if r.StallCount > 0 && r.Status != store.StatusResolved {
		meta = append(meta, fmt.Sprintf("连续无进展%d", r.StallCount))
	}

	fmt.Fprintf(w, "  %s %s%s  [%s]%s\n",
		r.ID, r.Title, tagMark, strings.Join(meta, " | "), focusMark)

	if r.RevivedFrom != "" {
		if r.Lesson != "" {
			fmt.Fprintf(w, "     ↳ 凭 %s 复活 (原死因: %s)\n", r.RevivedFrom, r.Lesson)
		} else {
			fmt.Fprintf(w, "     ↳ 凭 %s 复活\n", r.RevivedFrom)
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
			fmt.Fprintf(w, "     💡 跨路火花 (来自 %s): %s\n", sp.FromID, sp.Note)
		}
	}

	children := nb.ChildrenOf(r.ID)
	for i, ch := range children {
		renderFlawTree(w, nb, ch, "  ", i == len(children)-1, opts)
	}
}

func renderFlawTree(w io.Writer, nb *store.Notebook, it *store.Item, prefix string, isLast bool, opts RenderOptions) {
	branch := prefix + "├─ "
	childPrefix := prefix + "│  "
	if isLast {
		branch = prefix + "└─ "
		childPrefix = prefix + "   "
	}

	tagMark := tagBadge(it.Tag)
	focusMark := ""
	if nb.FocusID == it.ID {
		focusMark = " <- 当前"
	}

	desc := nb.SubtreeDescendantCount(it.ID)
	collapsed := it.Status == store.StatusAbandoned && !opts.ExpandClosed && desc > 0

	var meta []string
	meta = append(meta, statusLabel(it))
	meta = append(meta, nb.ItemCostCounts(it.ID).String())
	if it.Status == store.StatusActive || it.Status == store.StatusPaused {
		meta = append(meta, fmt.Sprintf("深度%d", nb.UnresolvedFlawDepth(it.ID)))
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
	children := nb.ChildrenOf(it.ID)
	for i, ch := range children {
		renderFlawTree(w, nb, ch, childPrefix, i == len(children)-1, opts)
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

// RenderItemDetail prints full history for a single route or flaw (`expnote show <ID>`).
func RenderItemDetail(w io.Writer, nb *store.Notebook, it *store.Item) {
	kindLabel := "技术路线"
	if it.Kind == store.KindFlaw {
		kindLabel = "核心矛盾/攻关"
	}
	fmt.Fprintf(w, "%s [%s]: %s\n", it.ID, kindLabel, it.Title)
	fmt.Fprintf(w, "  状态: %s", statusLabel(it))
	if it.ParentID != "" {
		fmt.Fprintf(w, " | 所属: %s | 未解矛盾深度: %d/%d", it.ParentID, nb.UnresolvedFlawDepth(it.ID), nb.Config.MaxDepth)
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
		fmt.Fprintf(w, "  复用本仓武器: %s\n", strings.Join(it.UsesDeltas, ", "))
	}
	if it.Lesson != "" {
		fmt.Fprintf(w, "  死因/教训: %s\n", it.Lesson)
	}
	if it.RevivedFrom != "" {
		probText := ""
		if it.Probation {
			probText = fmt.Sprintf("（试用期剩余 %d 轮）", it.ApprovedBudget)
		}
		fmt.Fprintf(w, "  复活来源: %s%s\n", it.RevivedFrom, probText)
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

	children := nb.ChildrenOf(it.ID)
	if len(children) > 0 {
		fmt.Fprintf(w, "\n[FLAWS (%d)]\n", len(children))
		for i, ch := range children {
			renderFlawTree(w, nb, ch, "  ", i == len(children)-1, RenderOptions{ExpandClosed: true})
		}
	}

	fmt.Fprintf(w, "\n[RUNS (%d)]\n", len(it.Runs))
	if len(it.Runs) == 0 {
		fmt.Fprintf(w, "  (暂无实验记录)\n")
	}
	for _, r := range it.Runs {
		v := ""
		if r.Resolved {
			v += " +resolved"
		}
		if len(r.Scenes) > 0 {
			v += " scenes:" + strings.Join(r.Scenes, ",")
		}
		if len(r.Emerges) > 0 {
			v += " +emerges:" + strings.Join(r.Emerges, ",")
		}
		fmt.Fprintf(w, "  #%d [%s | %s%s] %s\n", r.Seq, r.Effect, r.EffectiveCost(), v, r.Summary)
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
			line := fmt.Sprintf("  [%s] 来自 %s: %s", label, sp.FromID, sp.Note)
			if sp.Outcome != "" {
				line += fmt.Sprintf(" | 结果: %s", sp.Outcome)
			}
			fmt.Fprintln(w, line)
		}
	}

	var decs []*store.Decision
	for _, d := range nb.Decisions {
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

func renderScenesSection(w io.Writer, nb *store.Notebook, opts RenderOptions) {
	var visible []*store.Scene
	for _, sc := range nb.Scenes {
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
		glyph, badge := sceneStatusDisplay(nb, sc)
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

func sceneStatusDisplay(nb *store.Notebook, sc *store.Scene) (string, string) {
	switch sc.Status {
	case store.SceneEmerged:
		if sc.VerifiedBy != "" {
			return "✓", fmt.Sprintf("已涌现: %s", sc.VerifiedBy)
		}
		return "✓", "已涌现"
	case store.SceneRetired:
		return "×", "已归档"
	default:
		cov := nb.CoverageForScene(sc.ID)
		if len(cov.LiveRoutes) > 0 {
			return "◐", fmt.Sprintf("探索中: %s", strings.Join(cov.LiveRoutes, ","))
		}
		if len(cov.ClosedRoutes) > 0 {
			return "○", fmt.Sprintf("未触及 | 曾试: %s", strings.Join(cov.ClosedRoutes, ","))
		}
		return "○", "未触及"
	}
}

// RenderSceneList prints all concrete scenes (used by `expnote scene`).
func RenderSceneList(w io.Writer, nb *store.Notebook, includeRetired bool) {
	var list []*store.Scene
	for _, sc := range nb.Scenes {
		if sc.Status == store.SceneRetired && !includeRetired {
			continue
		}
		list = append(list, sc)
	}
	if len(list) == 0 {
		fmt.Fprintln(w, "(暂无具体场景记录；可用 expnote scene \"场景标题\" --obs \"观察到的现象\" --expect \"期望涌现的行为\" 添加)")
		return
	}
	fmt.Fprintf(w, "[SCENES (具体场景与现象锚点 | %d)]\n", len(list))
	for _, sc := range list {
		glyph, badge := sceneStatusDisplay(nb, sc)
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

// RenderSceneDetail prints full details and route/run linkage for a single Scene (`expnote show S1`).
func RenderSceneDetail(w io.Writer, nb *store.Notebook, sc *store.Scene) {
	_, badge := sceneStatusDisplay(nb, sc)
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

	cov := nb.CoverageForScene(sc.ID)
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

	refs := nb.RunsForScene(sc.ID)
	fmt.Fprintf(w, "\n[LINKED RUNS (%d)]\n", len(refs))
	if len(refs) == 0 {
		fmt.Fprintf(w, "  (暂无关联实验记录)\n")
	}
	for _, ref := range refs {
		em := ""
		if ref.Emerged {
			em = " +emerged"
		}
		fmt.Fprintf(w, "  #%d %s [%s | %s%s] %s\n", ref.Run.Seq, ref.ItemID, ref.Run.Effect, ref.Run.EffectiveCost(), em, ref.Run.Summary)
	}
}

func renderDeltasSection(w io.Writer, nb *store.Notebook, opts RenderOptions) {
	var visible []*store.Delta
	for _, d := range nb.Deltas {
		if d.Status == store.DeltaRetired && !opts.ExpandClosed {
			continue
		}
		visible = append(visible, d)
	}
	if len(visible) == 0 {
		return
	}
	fmt.Fprintf(w, "\n[DELTAS (本仓正向小武器)]\n")
	for _, d := range visible {
		glyph, badge := deltaStatusDisplay(nb, d)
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

func deltaStatusDisplay(nb *store.Notebook, d *store.Delta) (string, string) {
	var parts []string
	if d.FromID != "" {
		parts = append(parts, "来自 "+d.FromID)
	}
	switch d.Status {
	case store.DeltaPromoted:
		if d.PromotedKey != "" {
			parts = append(parts, "已晋升: "+d.PromotedKey)
		} else {
			parts = append(parts, "已晋升公共库")
		}
		return "◆", strings.Join(parts, " | ")
	case store.DeltaRetired:
		parts = append(parts, "已归档")
		return "×", strings.Join(parts, " | ")
	default:
		usage := nb.UsageForDelta(d.ID)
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

// RenderDeltaList prints all project-local positive deltas (`expnote delta`).
func RenderDeltaList(w io.Writer, nb *store.Notebook, includeRetired bool) {
	var list []*store.Delta
	for _, d := range nb.Deltas {
		if d.Status == store.DeltaRetired && !includeRetired {
			continue
		}
		list = append(list, d)
	}
	if len(list) == 0 {
		fmt.Fprintln(w, "(本仓暂无正向小武器；可用 expnote delta \"小武器名\" --from R1 --gain \"实测收益\" --scope \"边界\" --code \"路径\" 沉淀)")
		return
	}
	fmt.Fprintf(w, "[DELTAS (本仓正向小武器 | %d)]\n", len(list))
	for _, d := range list {
		glyph, badge := deltaStatusDisplay(nb, d)
		fmt.Fprintf(w, "  %s %s %s  [%s]\n", glyph, d.ID, d.Title, badge)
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

// RenderDeltaDetail prints full info and reuse history for a single local Delta (`expnote show D1`).
func RenderDeltaDetail(w io.Writer, nb *store.Notebook, d *store.Delta) {
	_, badge := deltaStatusDisplay(nb, d)
	fmt.Fprintf(w, "%s [本仓正向小武器]: %s\n", d.ID, d.Title)
	fmt.Fprintf(w, "  状态: %s\n", badge)
	if d.FromID != "" {
		fmt.Fprintf(w, "  来源节点: %s\n", d.FromID)
	}
	if d.Gain != "" {
		fmt.Fprintf(w, "  实测收益: %s\n", d.Gain)
	}
	if d.Scope != "" {
		fmt.Fprintf(w, "  适用边界: %s\n", d.Scope)
	}
	if d.CodeRef != "" {
		fmt.Fprintf(w, "  源码入口: %s\n", d.CodeRef)
	}
	if d.PromotedKey != "" {
		fmt.Fprintf(w, "  公共库键: %s (proven_deltas)\n", d.PromotedKey)
	}
	if d.RetireNote != "" {
		fmt.Fprintf(w, "  归档原因: %s\n", d.RetireNote)
	}

	usage := nb.UsageForDelta(d.ID)
	fmt.Fprintf(w, "\n[REUSE]\n")
	if len(usage.LiveRoutes) == 0 && len(usage.ClosedRoutes) == 0 {
		fmt.Fprintf(w, "  (暂无后续路线声明复用；立新路线时可附 --deltas %s)\n", d.ID)
	} else {
		if len(usage.LiveRoutes) > 0 {
			fmt.Fprintf(w, "  在研复用路线: %s\n", strings.Join(usage.LiveRoutes, ", "))
		}
		if len(usage.ClosedRoutes) > 0 {
			fmt.Fprintf(w, "  历史复用路线: %s\n", strings.Join(usage.ClosedRoutes, ", "))
		}
	}
}

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-1]) + "…"
}

// RenderAlphaList prints full details of vetted proven deltas from the shared commons DB.
func RenderAlphaList(w io.Writer, deltas []store.ProvenDelta, filterKey string) {
	needle := strings.ToUpper(strings.TrimSpace(filterKey))
	var shown int
	for _, d := range deltas {
		if needle != "" && strings.ToUpper(d.DeltaKey) != needle {
			continue
		}
		if shown > 0 {
			fmt.Fprintln(w)
		}
		shown++
		fmt.Fprintf(w, "◆ %s  [%s | %s | 来源:%s]\n", d.DeltaKey, d.Domain, d.Status, d.SourceProject)
		fmt.Fprintf(w, "  胜过公开基线: %s\n", d.BeatsBaseline)
		fmt.Fprintf(w, "  我们的增量:   %s\n", d.OurDelta)
		fmt.Fprintf(w, "  受控实证增益: %s\n", d.ProvenGain)
		fmt.Fprintf(w, "  诚实适用边界: %s\n", d.ValidScope)
		fmt.Fprintf(w, "  已验证项目:   %s\n", d.VerifiedProjects)
		fmt.Fprintf(w, "  源码复用入口: %s\n", d.CodeRef)
	}
	if shown == 0 {
		if needle != "" {
			fmt.Fprintf(w, "(未找到私有增量 %q)\n", filterKey)
		} else {
			fmt.Fprintln(w, "(公共库 proven_deltas 暂无活跃私有增量)")
		}
	}
}
