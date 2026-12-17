package store

import (
	"fmt"
	"strings"
	"time"
)

type InitOptions struct {
	Goal           string
	MaxDepth       int
	MaxStall       int
	StalePotential int
}

func NewNotebook(opts InitOptions) (*Notebook, error) {
	goal := strings.TrimSpace(opts.Goal)
	if goal == "" {
		return nil, fmt.Errorf("总目标不能为空")
	}
	maxDepth := opts.MaxDepth
	if maxDepth <= 0 {
		maxDepth = DefaultMaxDepth
	}
	maxStall := opts.MaxStall
	if maxStall <= 0 {
		maxStall = DefaultMaxStall
	}
	stalePotential := opts.StalePotential
	if stalePotential <= 0 {
		stalePotential = DefaultStalePotential
	}
	now := time.Now().UTC()
	return &Notebook{
		Version: CurrentVersion,
		Goal:    goal,
		Config: Config{
			MaxDepth:       maxDepth,
			MaxStall:       maxStall,
			StalePotential: stalePotential,
		},
		Nodes:     []*Node{},
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// FindNode looks up a node by ID (case-insensitive).
func (nb *Notebook) FindNode(id string) *Node {
	needle := strings.ToUpper(strings.TrimSpace(id))
	if needle == "" {
		return nil
	}
	for _, n := range nb.Nodes {
		if strings.ToUpper(n.ID) == needle {
			return n
		}
	}
	return nil
}

// ChildrenOf returns direct child nodes of parentID in creation order.
// Pass "" for top-level hypotheses.
func (nb *Notebook) ChildrenOf(parentID string) []*Node {
	var out []*Node
	for _, n := range nb.Nodes {
		if n.ParentID == parentID {
			out = append(out, n)
		}
	}
	return out
}

// PathToRoot returns the chain from root hypothesis down to nodeID.
func (nb *Notebook) PathToRoot(nodeID string) []*Node {
	var rev []*Node
	visited := make(map[string]bool)
	cur := nb.FindNode(nodeID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		rev = append(rev, cur)
		if cur.ParentID == "" {
			break
		}
		cur = nb.FindNode(cur.ParentID)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// UnresolvedDepth counts unresolved `requires` prerequisite nodes on the path
// from nodeID up to its top-level hypothesis.
// Top-level hypotheses have depth 0.
func (nb *Notebook) UnresolvedDepth(nodeID string) int {
	depth := 0
	visited := make(map[string]bool)
	cur := nb.FindNode(nodeID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.Relation == RelationRequires && cur.Status != StatusVerified && cur.Status != StatusClosed {
			depth++
		}
		if cur.ParentID == "" {
			break
		}
		cur = nb.FindNode(cur.ParentID)
	}
	return depth
}

// SubtreeRunCount returns the total number of runs on nodeID and all its descendants.
func (nb *Notebook) SubtreeRunCount(nodeID string) int {
	n := nb.FindNode(nodeID)
	if n == nil {
		return 0
	}
	total := len(n.Runs)
	for _, ch := range nb.ChildrenOf(n.ID) {
		total += nb.SubtreeRunCount(ch.ID)
	}
	return total
}

// SubtreeDescendantCount returns the total number of descendants under nodeID.
func (nb *Notebook) SubtreeDescendantCount(nodeID string) int {
	n := nb.FindNode(nodeID)
	if n == nil {
		return 0
	}
	total := 0
	for _, ch := range nb.ChildrenOf(n.ID) {
		total += 1 + nb.SubtreeDescendantCount(ch.ID)
	}
	return total
}

// SubtreeMaxUnresolvedDepth returns the maximum unresolved prerequisite depth
// among active/paused descendants of nodeID.
func (nb *Notebook) SubtreeMaxUnresolvedDepth(nodeID string) int {
	n := nb.FindNode(nodeID)
	if n == nil {
		return 0
	}
	best := 0
	if n.Status == StatusActive || n.Status == StatusPaused {
		best = nb.UnresolvedDepth(n.ID)
	}
	for _, ch := range nb.ChildrenOf(n.ID) {
		if d := nb.SubtreeMaxUnresolvedDepth(ch.ID); d > best {
			best = d
		}
	}
	return best
}

// IsAncestor reports whether candidateAncestorID is a strict ancestor of nodeID.
func (nb *Notebook) IsAncestor(candidateAncestorID, nodeID string) bool {
	target := nb.FindNode(candidateAncestorID)
	cur := nb.FindNode(nodeID)
	if target == nil || cur == nil {
		return false
	}
	visited := make(map[string]bool)
	for cur != nil && cur.ParentID != "" && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.ParentID == target.ID {
			return true
		}
		cur = nb.FindNode(cur.ParentID)
	}
	return false
}

// BlockedNodes returns all non-closed nodes currently requiring an explicit decision.
func (nb *Notebook) BlockedNodes() []*Node {
	var out []*Node
	for _, n := range nb.Nodes {
		if n.ReviewRequired && n.Status != StatusClosed {
			out = append(out, n)
		}
	}
	return out
}

// NormalizeTag normalizes user-provided tag aliases.
func NormalizeTag(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "none", "clear":
		return TagNone, nil
	case "potential", "high", "high-potential", "high_potential":
		return TagPotential, nil
	case "interesting", "fun", "curious":
		return TagInteresting, nil
	default:
		return "", fmt.Errorf("无效标签 %q，可选值: potential | interesting | none", raw)
	}
}

// NormalizeEffect normalizes evidence effect strings.
func NormalizeEffect(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case EffectSupport:
		return EffectSupport, nil
	case EffectRefute:
		return EffectRefute, nil
	case EffectInconclusive:
		return EffectInconclusive, nil
	default:
		return "", fmt.Errorf("无效证据效应 %q，可选值: support | refute | inconclusive", raw)
	}
}

type AddOptions struct {
	Title     string
	UnderID   string
	RevisesID string
	Tag       string
	TagWhy    string
	Impact    string
	NoFocus   bool // when true, keep current focus instead of switching to the new node
}

func (nb *Notebook) AddNode(opts AddOptions) (*Node, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("假设内容不能为空")
	}
	tag, err := NormalizeTag(opts.Tag)
	if err != nil {
		return nil, err
	}
	if tag != TagNone && strings.TrimSpace(opts.TagWhy) == "" {
		return nil, fmt.Errorf("标注 %s 时请通过 --why 说明一句理由，避免后期变成过时标签", tag)
	}

	var revisesID string
	if strings.TrimSpace(opts.RevisesID) != "" {
		rev := nb.FindNode(opts.RevisesID)
		if rev == nil {
			return nil, fmt.Errorf("未找到要修订的节点 %q", opts.RevisesID)
		}
		revisesID = rev.ID
	}

	relation := RelationTests
	parentID := ""

	if strings.TrimSpace(opts.UnderID) != "" {
		parent := nb.FindNode(opts.UnderID)
		if parent == nil {
			return nil, fmt.Errorf("未找到父节点 %q", opts.UnderID)
		}
		if parent.Status == StatusClosed {
			return nil, fmt.Errorf("父节点 %s 已关闭，无法在其下继续派生前提", parent.ID)
		}
		if parent.ReviewRequired {
			return nil, &GateError{
				Code:    "REVIEW_REQUIRED",
				NodeID:  parent.ID,
				Message: fmt.Sprintf("门禁拦截：%s 当前处于待表态状态（%s），禁止继续向下派生前提", parent.ID, parent.ReviewReason),
				Hint:    fmt.Sprintf("请先显式决策：expnote decide %s <continue|pivot|backtrack|close> --reason \"...\"", parent.ID),
			}
		}
		projectedDepth := nb.UnresolvedDepth(parent.ID) + 1
		if projectedDepth > nb.Config.MaxDepth {
			return nil, &GateError{
				Code:    "DEPTH_EXCEEDED",
				NodeID:  parent.ID,
				Message: fmt.Sprintf("门禁拦截：在 %s 下新增前提将使未解决前提深度达到 %d（上限 %d），禁止继续向下派生", parent.ID, projectedDepth, nb.Config.MaxDepth),
				Hint:    fmt.Sprintf("请先返回上层重审或切换方向：expnote decide %s <backtrack|pivot|close> --reason \"...\"，或先验证上层某个前提", parent.ID),
			}
		}
		relation = RelationRequires
		parentID = parent.ID
	} else {
		// Adding directly under the root goal: if a branch is currently blocked or at max depth,
		// require an explicit --impact statement to prevent renaming/re-rooting evasion.
		blocked := nb.BlockedNodes()
		focusAtMaxDepth := false
		if focus := nb.FindNode(nb.FocusID); focus != nil && focus.Status == StatusActive {
			if nb.UnresolvedDepth(focus.ID) >= nb.Config.MaxDepth {
				focusAtMaxDepth = true
			}
		}
		if (len(blocked) > 0 || focusAtMaxDepth) && strings.TrimSpace(opts.Impact) == "" {
			trigger := nb.FocusID
			if len(blocked) > 0 {
				trigger = blocked[0].ID
			}
			return nil, &GateError{
				Code:    "IMPACT_REQUIRED",
				NodeID:  trigger,
				Message: fmt.Sprintf("门禁拦截：当前存在待表态/已满深度分支（%s），直接往主目标下新增假设必须通过 --impact 说明不同结果将如何改变对主目标的判断", trigger),
				Hint:    "示例：expnote add \"...\" --impact \"若失败则排除初始化因素，直接切去验证数据配比\"",
			}
		}
	}

	var id string
	if relation == RelationTests {
		nb.NextHSeq++
		id = fmt.Sprintf("H%d", nb.NextHSeq)
	} else {
		nb.NextPSeq++
		id = fmt.Sprintf("P%d", nb.NextPSeq)
	}

	now := time.Now().UTC()
	node := &Node{
		ID:             id,
		Title:          title,
		ParentID:       parentID,
		Relation:       relation,
		RevisesID:      revisesID,
		OriginID:       nb.FocusID,
		Impact:         strings.TrimSpace(opts.Impact),
		Status:         StatusActive,
		Tag:            tag,
		TagWhy:         strings.TrimSpace(opts.TagWhy),
		LastTouchedRun: nb.TotalRuns,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	nb.Nodes = append(nb.Nodes, node)
	if !opts.NoFocus || nb.FocusID == "" {
		nb.FocusID = node.ID
	}
	return node, nil
}

type LogOptions struct {
	NodeID  string
	Summary string
	Effect  string
	Verify  bool
}

type LogResult struct {
	Node            *Node
	Run             Run
	TriggeredReview bool
}

func (nb *Notebook) LogRun(opts LogOptions) (*LogResult, error) {
	node := nb.FindNode(opts.NodeID)
	if node == nil {
		return nil, fmt.Errorf("未找到节点 %q", opts.NodeID)
	}
	if node.Status == StatusClosed {
		return nil, fmt.Errorf("节点 %s 已关闭，不能继续记录实验", node.ID)
	}
	if node.ReviewRequired {
		return nil, &GateError{
			Code:    "REVIEW_REQUIRED",
			NodeID:  node.ID,
			Message: fmt.Sprintf("门禁拦截：%s 当前处于待表态状态（%s），请先显式决策后再继续记录", node.ID, node.ReviewReason),
			Hint:    fmt.Sprintf("可执行：expnote decide %s <continue|pivot|backtrack|close> --reason \"...\"", node.ID),
		}
	}
	summary := strings.TrimSpace(opts.Summary)
	if summary == "" {
		return nil, fmt.Errorf("实验记录内容不能为空")
	}
	effect, err := NormalizeEffect(opts.Effect)
	if err != nil {
		return nil, err
	}
	if opts.Verify && effect != EffectSupport {
		return nil, fmt.Errorf("--verify 只能与 --effect support 搭配使用（不能把未支持或反驳的实验标为已验证）")
	}

	now := time.Now().UTC()
	nb.TotalRuns++
	run := Run{
		Seq:       nb.TotalRuns,
		Summary:   summary,
		Effect:    effect,
		Verified:  opts.Verify,
		CreatedAt: now,
	}
	node.Runs = append(node.Runs, run)
	node.LastTouchedRun = nb.TotalRuns
	node.UpdatedAt = now
	if node.Status == StatusPaused {
		node.Status = StatusActive
	}
	nb.FocusID = node.ID

	if node.ParentID == "" && (effect != EffectInconclusive || opts.Verify) {
		nb.LastGoalMove = nb.TotalRuns
	}

	triggered := false
	switch effect {
	case EffectSupport:
		node.StallCount = 0
		if opts.Verify {
			node.Status = StatusVerified
			node.ApprovedBudget = 0
			node.StopIf = ""
			node.ReviewRequired = false
			node.ReviewReason = ""
		} else if node.ApprovedBudget > 0 {
			node.ApprovedBudget--
			if node.ApprovedBudget == 0 {
				node.ReviewRequired = true
				node.ReviewReason = fmt.Sprintf("续期预算已用尽且仍未验证收口（原定止损条件：%s）", node.StopIf)
				triggered = true
			}
		}
	case EffectRefute, EffectInconclusive:
		node.StallCount++
		if node.ApprovedBudget > 0 {
			node.ApprovedBudget--
			if node.ApprovedBudget == 0 {
				node.ReviewRequired = true
				node.ReviewReason = fmt.Sprintf("续期预算已用尽（原定止损条件：%s）", node.StopIf)
				triggered = true
			}
		} else if node.StallCount >= nb.Config.MaxStall {
			node.ReviewRequired = true
			node.ReviewReason = fmt.Sprintf("连续 %d 次实验无正向推进（阈值 %d）", node.StallCount, nb.Config.MaxStall)
			triggered = true
		}
	}

	return &LogResult{
		Node:            node,
		Run:             run,
		TriggeredReview: triggered,
	}, nil
}

func (nb *Notebook) TagNode(nodeID, rawTag, why string) (*Node, error) {
	node := nb.FindNode(nodeID)
	if node == nil {
		return nil, fmt.Errorf("未找到节点 %q", nodeID)
	}
	tag, err := NormalizeTag(rawTag)
	if err != nil {
		return nil, err
	}
	trimmedWhy := strings.TrimSpace(why)
	if tag != TagNone && trimmedWhy == "" {
		return nil, fmt.Errorf("标注 %s 时必须通过 --why 写明一句理由", tag)
	}
	node.Tag = tag
	if tag == TagNone {
		node.TagWhy = ""
	} else {
		node.TagWhy = trimmedWhy
	}
	node.UpdatedAt = time.Now().UTC()
	return node, nil
}

type DecideOptions struct {
	NodeID   string
	Action   string
	TargetID string
	Budget   int
	StopIf   string
	Reason   string
}

func (nb *Notebook) Decide(opts DecideOptions) (*Decision, error) {
	node := nb.FindNode(opts.NodeID)
	if node == nil {
		return nil, fmt.Errorf("未找到节点 %q", opts.NodeID)
	}
	action := strings.ToLower(strings.TrimSpace(opts.Action))
	reason := strings.TrimSpace(opts.Reason)
	if reason == "" {
		return nil, fmt.Errorf("显式决策必须通过 --reason 说明理由")
	}

	var targetID string
	var budget int
	var stopIf string

	switch action {
	case DecisionContinue:
		if node.Status == StatusClosed {
			return nil, fmt.Errorf("节点 %s 已关闭，不能选择 continue", node.ID)
		}
		if opts.Budget < 1 || opts.Budget > MaxContinueBudget {
			return nil, fmt.Errorf("continue 必须指定 --budget 1..%d（小步续期，到期复审）", MaxContinueBudget)
		}
		stopIf = strings.TrimSpace(opts.StopIf)
		if stopIf == "" {
			return nil, fmt.Errorf("continue 必须通过 --stop-if 写明可证伪止损条件")
		}
		budget = opts.Budget
		node.Status = StatusActive
		node.ReviewRequired = false
		node.ReviewReason = ""
		node.ApprovedBudget = budget
		node.StopIf = stopIf
		nb.FocusID = node.ID

	case DecisionPivot:
		target := nb.FindNode(opts.TargetID)
		if target == nil {
			return nil, fmt.Errorf("pivot 必须通过 --to 指定有效的目标节点 ID")
		}
		if target.ID == node.ID {
			return nil, fmt.Errorf("pivot 目标不能是当前节点本身")
		}
		if target.Status == StatusClosed {
			return nil, fmt.Errorf("目标节点 %s 已关闭，无法切换过去", target.ID)
		}
		targetID = target.ID
		node.ReviewRequired = false
		node.ReviewReason = ""
		node.ApprovedBudget = 0
		if node.Status == StatusActive {
			node.Status = StatusPaused
		}
		if target.Status == StatusPaused {
			target.Status = StatusActive
		}
		nb.FocusID = target.ID

	case DecisionBacktrack:
		target := nb.FindNode(opts.TargetID)
		if target == nil {
			return nil, fmt.Errorf("backtrack 必须通过 --to 指定有效的上层节点 ID")
		}
		if !nb.IsAncestor(target.ID, node.ID) {
			return nil, fmt.Errorf("节点 %s 不是 %s 的上层祖先；若想切到其他分支请使用 pivot", target.ID, node.ID)
		}
		if target.Status == StatusClosed {
			return nil, fmt.Errorf("目标祖先节点 %s 已关闭", target.ID)
		}
		targetID = target.ID
		node.ReviewRequired = false
		node.ReviewReason = ""
		node.ApprovedBudget = 0
		if node.Status == StatusActive {
			node.Status = StatusPaused
		}
		if target.Status == StatusPaused {
			target.Status = StatusActive
		}
		nb.FocusID = target.ID

	case DecisionClose:
		node.Status = StatusClosed
		node.ReviewRequired = false
		node.ReviewReason = ""
		node.ApprovedBudget = 0
		node.StopIf = ""
		if nb.FocusID == node.ID {
			// Move focus to nearest non-closed ancestor, or empty.
			nb.FocusID = ""
			parent := nb.FindNode(node.ParentID)
			for parent != nil {
				if parent.Status != StatusClosed {
					nb.FocusID = parent.ID
					break
				}
				parent = nb.FindNode(parent.ParentID)
			}
		}

	default:
		return nil, fmt.Errorf("无效决策动作 %q，可选值: continue | pivot | backtrack | close", opts.Action)
	}

	now := time.Now().UTC()
	node.UpdatedAt = now
	dec := &Decision{
		Seq:       len(nb.Decisions) + 1,
		NodeID:    node.ID,
		Action:    action,
		TargetID:  targetID,
		Budget:    budget,
		StopIf:    stopIf,
		Reason:    reason,
		CreatedAt: now,
	}
	nb.Decisions = append(nb.Decisions, dec)
	return dec, nil
}

// Alerts inspects the notebook and returns active structural warnings.
func (nb *Notebook) Alerts() []Alert {
	var alerts []Alert
	hasSevere := false

	for _, n := range nb.Nodes {
		if n.Status == StatusClosed {
			continue
		}
		if n.ReviewRequired {
			hasSevere = true
			alerts = append(alerts, Alert{
				Code:    "REVIEW_REQUIRED",
				NodeID:  n.ID,
				Message: fmt.Sprintf("%s 触发审查门禁：%s（请先 expnote decide %s ...）", n.ID, n.ReviewReason, n.ID),
			})
		}
	}

	if focus := nb.FindNode(nb.FocusID); focus != nil && focus.Status == StatusActive {
		depth := nb.UnresolvedDepth(focus.ID)
		if depth >= nb.Config.MaxDepth {
			hasSevere = true
			alerts = append(alerts, Alert{
				Code:    "DEPTH_LIMIT",
				NodeID:  focus.ID,
				Message: fmt.Sprintf("当前焦点 %s 未解决前提深度已达上限 %d/%d，禁止继续向下派生新前提", focus.ID, depth, nb.Config.MaxDepth),
			})
		}
	}

	if nb.TotalRuns > 0 {
		sinceGoal := nb.TotalRuns - nb.LastGoalMove
		if sinceGoal >= nb.Config.MaxStall*2 {
			alerts = append(alerts, Alert{
				Code:    "GOAL_DRIFT",
				NodeID:  nb.FocusID,
				Message: fmt.Sprintf("已连续 %d 轮实验未改变任何主假设证据，建议抬头重新审视主目标", sinceGoal),
			})
		}
	}

	for _, n := range nb.Nodes {
		if n.Status == StatusClosed || n.Status == StatusVerified {
			continue
		}
		if n.Tag != TagPotential || n.ID == nb.FocusID {
			continue
		}
		idle := nb.TotalRuns - n.LastTouchedRun
		if idle >= nb.Config.StalePotential || (hasSevere && idle >= 1) {
			alerts = append(alerts, Alert{
				Code:    "STALE_POTENTIAL",
				NodeID:  n.ID,
				Message: fmt.Sprintf("高潜力方向 %s「%s」已搁置 %d 轮（理由：%s）", n.ID, n.Title, idle, n.TagWhy),
			})
		}
	}

	return alerts
}
