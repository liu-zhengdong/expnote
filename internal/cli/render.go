package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/liuzhengdong/expnote/internal/store"
)

// RenderOptions controls overview rendering behavior.
type RenderOptions struct {
	ExpandClosed bool // when false (default), descendants of closed branches are collapsed
}

// RenderOverview writes a compact, single-screen overview of the research notebook.
func RenderOverview(w io.Writer, nb *store.Notebook) {
	RenderOverviewWithOptions(w, nb, RenderOptions{})
}

// RenderOverviewWithOptions writes the overview with explicit display options.
func RenderOverviewWithOptions(w io.Writer, nb *store.Notebook, opts RenderOptions) {
	fmt.Fprintf(w, "[GOAL] %s\n", nb.Goal)
	fmt.Fprintf(w, "  runs=%d  since_goal_move=%d  max_depth=%d  max_stall=%d\n",
		nb.TotalRuns, nb.TotalRuns-nb.LastGoalMove, nb.Config.MaxDepth, nb.Config.MaxStall)

	// 1. You Are Here
	if focus := nb.FindNode(nb.FocusID); focus != nil {
		chain := nb.PathToRoot(focus.ID)
		parts := make([]string, 0, len(chain))
		for _, n := range chain {
			parts = append(parts, fmt.Sprintf("%s %s", n.ID, truncate(n.Title, 28)))
		}
		depth := nb.UnresolvedDepth(focus.ID)
		depthMark := fmt.Sprintf("未解决前提深度 %d/%d", depth, nb.Config.MaxDepth)
		if depth >= nb.Config.MaxDepth {
			depthMark += " !"
		}
		fmt.Fprintf(w, "\n[YOU ARE HERE]\n")
		fmt.Fprintf(w, "  %s  [%s]\n", strings.Join(parts, " -> "), depthMark)
		if focus.StopIf != "" && focus.ApprovedBudget > 0 {
			fmt.Fprintf(w, "  续期剩余: %d 轮 | 止损条件: %s\n", focus.ApprovedBudget, focus.StopIf)
		}
	}

	// 2. Hypothesis & Prerequisite Tree
	fmt.Fprintf(w, "\n[HYPOTHESES]\n")
	roots := nb.ChildrenOf("")
	if len(roots) == 0 {
		fmt.Fprintf(w, "  (暂无假设，可用 expnote add \"假设内容\" 添加)\n")
	} else {
		for _, root := range roots {
			renderNodeTree(w, nb, root, "", true, true, opts)
		}
	}

	// 3. Highlighted Directions (High Potential / Interesting)
	var potentials, interestings []*store.Node
	for _, n := range nb.Nodes {
		if n.Status == store.StatusClosed || n.Status == store.StatusVerified {
			continue
		}
		switch n.Tag {
		case store.TagPotential:
			potentials = append(potentials, n)
		case store.TagInteresting:
			interestings = append(interestings, n)
		}
	}
	if len(potentials) > 0 || len(interestings) > 0 {
		fmt.Fprintf(w, "\n[HIGHLIGHTS]\n")
		for _, n := range potentials {
			idle := nb.TotalRuns - n.LastTouchedRun
			fmt.Fprintf(w, "  ★ 高潜力  %s %s  (runs:%d | 搁置:%d轮)  理由: %s\n",
				n.ID, n.Title, len(n.Runs), idle, n.TagWhy)
		}
		for _, n := range interestings {
			idle := nb.TotalRuns - n.LastTouchedRun
			fmt.Fprintf(w, "  ✦ 有趣    %s %s  (runs:%d | 搁置:%d轮)  理由: %s\n",
				n.ID, n.Title, len(n.Runs), idle, n.TagWhy)
		}
	}

	// 4. Structural Alerts
	alerts := nb.Alerts()
	if len(alerts) > 0 {
		fmt.Fprintf(w, "\n[ALERTS]\n")
		for _, a := range alerts {
			fmt.Fprintf(w, "  ! [%s] %s\n", a.Code, a.Message)
		}
	}
}

func renderNodeTree(w io.Writer, nb *store.Notebook, n *store.Node, prefix string, isLast bool, isRoot bool, opts RenderOptions) {
	branch := "  "
	childPrefix := "  "
	if !isRoot {
		if isLast {
			branch = prefix + "└─ "
			childPrefix = prefix + "   "
		} else {
			branch = prefix + "├─ "
			childPrefix = prefix + "│  "
		}
	}

	tagMark := ""
	switch n.Tag {
	case store.TagPotential:
		tagMark = " ★高潜力"
	case store.TagInteresting:
		tagMark = " ✦有趣"
	}

	focusMark := ""
	if nb.FocusID == n.ID {
		focusMark = " <- 当前"
	}

	descendants := nb.SubtreeDescendantCount(n.ID)
	collapsed := n.Status == store.StatusClosed && !opts.ExpandClosed && descendants > 0

	var meta []string
	meta = append(meta, statusLabel(n))
	if isRoot {
		subRuns := nb.SubtreeRunCount(n.ID)
		if subRuns != len(n.Runs) {
			meta = append(meta, fmt.Sprintf("%d runs(含支线%d)", len(n.Runs), subRuns))
		} else {
			meta = append(meta, fmt.Sprintf("%d runs", len(n.Runs)))
		}
		if d := nb.SubtreeMaxUnresolvedDepth(n.ID); d > 0 && n.Status != store.StatusClosed {
			meta = append(meta, fmt.Sprintf("未解前提深度%d", d))
		}
	} else {
		meta = append(meta, fmt.Sprintf("%d runs", len(n.Runs)))
		if n.Status == store.StatusActive || n.Status == store.StatusPaused {
			meta = append(meta, fmt.Sprintf("深度%d", nb.UnresolvedDepth(n.ID)))
		}
	}
	if collapsed {
		meta = append(meta, fmt.Sprintf("含%d个子前提已折叠", descendants))
	}
	if n.StallCount > 0 && n.Status != store.StatusClosed && n.Status != store.StatusVerified {
		meta = append(meta, fmt.Sprintf("连续无进展%d", n.StallCount))
	}
	if n.RevisesID != "" {
		meta = append(meta, fmt.Sprintf("修订自%s", n.RevisesID))
	}

	fmt.Fprintf(w, "%s%s %s%s  [%s]%s\n",
		branch, n.ID, n.Title, tagMark, strings.Join(meta, " | "), focusMark)

	if collapsed {
		return
	}

	children := nb.ChildrenOf(n.ID)
	for i, ch := range children {
		renderNodeTree(w, nb, ch, childPrefix, i == len(children)-1, false, opts)
	}
}

func statusLabel(n *store.Node) string {
	if n.ReviewRequired && n.Status != store.StatusClosed {
		return "需表态!"
	}
	switch n.Status {
	case store.StatusActive:
		return "推进中"
	case store.StatusPaused:
		return "暂搁"
	case store.StatusVerified:
		return "已验证"
	case store.StatusClosed:
		return "已关闭"
	default:
		return n.Status
	}
}

// RenderNodeDetail prints full history for a single node (`expnote show <ID>`).
func RenderNodeDetail(w io.Writer, nb *store.Notebook, n *store.Node) {
	fmt.Fprintf(w, "%s: %s\n", n.ID, n.Title)
	fmt.Fprintf(w, "  状态: %s | 关系: %s", statusLabel(n), n.Relation)
	if n.ParentID != "" {
		fmt.Fprintf(w, " -> 父节点 %s | 未解决前提深度: %d/%d", n.ParentID, nb.UnresolvedDepth(n.ID), nb.Config.MaxDepth)
	}
	fmt.Fprintln(w)
	if n.Tag != "" {
		fmt.Fprintf(w, "  标签: %s (%s)\n", n.Tag, n.TagWhy)
	}
	if n.RevisesID != "" {
		fmt.Fprintf(w, "  修订自: %s\n", n.RevisesID)
	}
	if n.OriginID != "" {
		fmt.Fprintf(w, "  创建时上下文焦点: %s\n", n.OriginID)
	}
	if n.Impact != "" {
		fmt.Fprintf(w, "  对主目标影响: %s\n", n.Impact)
	}
	if n.ReviewRequired {
		fmt.Fprintf(w, "  门禁阻塞: %s\n", n.ReviewReason)
	}
	if n.StopIf != "" {
		fmt.Fprintf(w, "  续期止损条件: %s (剩余预算: %d 轮)\n", n.StopIf, n.ApprovedBudget)
	}

	fmt.Fprintf(w, "\n[RUNS (%d)]\n", len(n.Runs))
	if len(n.Runs) == 0 {
		fmt.Fprintf(w, "  (暂无实验记录)\n")
	}
	for _, r := range n.Runs {
		v := ""
		if r.Verified {
			v = " +verified"
		}
		fmt.Fprintf(w, "  #%d [%s%s] %s\n", r.Seq, r.Effect, v, r.Summary)
	}

	var decs []*store.Decision
	for _, d := range nb.Decisions {
		if d.NodeID == n.ID || d.TargetID == n.ID {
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
			fmt.Fprintf(w, "  #%d %s %s%s | 理由: %s\n", d.Seq, d.NodeID, d.Action, extra, d.Reason)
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
