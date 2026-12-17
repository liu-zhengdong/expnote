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
		return nil, fmt.Errorf("研究总目标不能为空")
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
		Items:     []*Item{},
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// FindItem looks up a route or flaw by ID (case-insensitive).
func (nb *Notebook) FindItem(id string) *Item {
	needle := strings.ToUpper(strings.TrimSpace(id))
	if needle == "" {
		return nil
	}
	for _, it := range nb.Items {
		if strings.ToUpper(it.ID) == needle {
			return it
		}
	}
	return nil
}

// Routes returns all top-level routes in creation order.
func (nb *Notebook) Routes() []*Item {
	var out []*Item
	for _, it := range nb.Items {
		if it.Kind == KindRoute {
			out = append(out, it)
		}
	}
	return out
}

// ChildrenOf returns direct child flaws of parentID in creation order.
func (nb *Notebook) ChildrenOf(parentID string) []*Item {
	var out []*Item
	for _, it := range nb.Items {
		if it.ParentID == parentID && it.Kind == KindFlaw {
			out = append(out, it)
		}
	}
	return out
}

// PathToRoot returns the chain from root Route down to itemID.
func (nb *Notebook) PathToRoot(itemID string) []*Item {
	var rev []*Item
	visited := make(map[string]bool)
	cur := nb.FindItem(itemID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		rev = append(rev, cur)
		if cur.ParentID == "" {
			break
		}
		cur = nb.FindItem(cur.ParentID)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// RootRouteOf returns the enclosing Route for any item (or itself if it is a Route).
func (nb *Notebook) RootRouteOf(itemID string) *Item {
	chain := nb.PathToRoot(itemID)
	if len(chain) == 0 {
		return nil
	}
	return chain[0]
}

// UnresolvedFlawDepth counts unresolved flaws along the path from itemID up to its Route.
// A Route itself has depth 0. Resolved or abandoned flaws do not count toward unresolved depth.
func (nb *Notebook) UnresolvedFlawDepth(itemID string) int {
	depth := 0
	visited := make(map[string]bool)
	cur := nb.FindItem(itemID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.Kind == KindFlaw && cur.Status != StatusResolved && cur.Status != StatusAbandoned {
			depth++
		}
		if cur.ParentID == "" {
			break
		}
		cur = nb.FindItem(cur.ParentID)
	}
	return depth
}

// SubtreeRunCount returns the total number of runs on itemID and all its descendants.
func (nb *Notebook) SubtreeRunCount(itemID string) int {
	it := nb.FindItem(itemID)
	if it == nil {
		return 0
	}
	total := len(it.Runs)
	for _, ch := range nb.ChildrenOf(it.ID) {
		total += nb.SubtreeRunCount(ch.ID)
	}
	return total
}

// SubtreeDescendantCount returns the total number of descendant flaws under itemID.
func (nb *Notebook) SubtreeDescendantCount(itemID string) int {
	it := nb.FindItem(itemID)
	if it == nil {
		return 0
	}
	total := 0
	for _, ch := range nb.ChildrenOf(it.ID) {
		total += 1 + nb.SubtreeDescendantCount(ch.ID)
	}
	return total
}

// SubtreeMaxUnresolvedDepth returns the maximum unresolved flaw depth among live descendants.
func (nb *Notebook) SubtreeMaxUnresolvedDepth(itemID string) int {
	it := nb.FindItem(itemID)
	if it == nil {
		return 0
	}
	best := 0
	if it.Status == StatusActive || it.Status == StatusPaused || it.Status == StatusCandidate {
		best = nb.UnresolvedFlawDepth(it.ID)
	}
	for _, ch := range nb.ChildrenOf(it.ID) {
		if d := nb.SubtreeMaxUnresolvedDepth(ch.ID); d > best {
			best = d
		}
	}
	return best
}

// IsAncestor reports whether candidateAncestorID is a strict ancestor of itemID.
func (nb *Notebook) IsAncestor(candidateAncestorID, itemID string) bool {
	target := nb.FindItem(candidateAncestorID)
	cur := nb.FindItem(itemID)
	if target == nil || cur == nil {
		return false
	}
	visited := make(map[string]bool)
	for cur != nil && cur.ParentID != "" && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.ParentID == target.ID {
			return true
		}
		cur = nb.FindItem(cur.ParentID)
	}
	return false
}

// IsEffectivelyAbandoned reports whether itemID itself or any of its ancestors is abandoned.
func (nb *Notebook) IsEffectivelyAbandoned(itemID string) bool {
	visited := make(map[string]bool)
	cur := nb.FindItem(itemID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.Status == StatusAbandoned {
			return true
		}
		if cur.ParentID == "" {
			break
		}
		cur = nb.FindItem(cur.ParentID)
	}
	return false
}

// BlockedItems returns all live items currently requiring an explicit decision.
func (nb *Notebook) BlockedItems() []*Item {
	var out []*Item
	for _, it := range nb.Items {
		if it.ReviewRequired && !nb.IsEffectivelyAbandoned(it.ID) {
			out = append(out, it)
		}
	}
	return out
}

// NormalizeTag normalizes tag aliases.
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

type AddRouteOptions struct {
	Title     string
	Solves    string // What flaw/dead-end of prior routes this route aims to avoid
	EndToEnd  string // How this route connects back to the Goal (optional; empty marks it as prototype)
	Tag       string
	TagWhy    string
	Candidate bool // When true, register as candidate route without taking focus
}

func (nb *Notebook) AddRoute(opts AddRouteOptions) (*Item, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("技术路线名称不能为空")
	}
	tag, err := NormalizeTag(opts.Tag)
	if err != nil {
		return nil, err
	}
	if tag != TagNone && strings.TrimSpace(opts.TagWhy) == "" {
		return nil, fmt.Errorf("标注 %s 时请通过 --why 说明一句理由，避免后期变成过时标签", tag)
	}

	solves := strings.TrimSpace(opts.Solves)
	e2e := strings.TrimSpace(opts.EndToEnd)

	// Guardrail against escaping a blocked/max-depth flaw chain by simply renaming a new route:
	// when a branch is blocked or at max depth, opening a new active route requires stating what flaw it solves.
	blocked := nb.BlockedItems()
	focusAtMaxDepth := false
	if focus := nb.FindItem(nb.FocusID); focus != nil && focus.Status == StatusActive {
		if nb.UnresolvedFlawDepth(focus.ID) >= nb.Config.MaxDepth {
			focusAtMaxDepth = true
		}
	}
	if !opts.Candidate && (len(blocked) > 0 || focusAtMaxDepth) && solves == "" {
		trigger := nb.FocusID
		if len(blocked) > 0 {
			trigger = blocked[0].ID
		}
		return nil, &GateError{
			Code:    "SOLVES_REQUIRED",
			ItemID:  trigger,
			Message: fmt.Sprintf("门禁拦截：当前存在待表态/满深度攻关分支（%s），直接另开新路线必须通过 --solves 说明它如何绕开当前矛盾", trigger),
			Hint:    "示例：expnote route \"新路线\" --solves \"绕开 R2 固定二阶统计吃不下未知结构的死结\" --e2e \"...\"",
		}
	}

	nb.NextRSeq++
	status := StatusActive
	if opts.Candidate {
		status = StatusCandidate
	}
	now := time.Now().UTC()
	it := &Item{
		ID:             fmt.Sprintf("R%d", nb.NextRSeq),
		Kind:           KindRoute,
		Title:          title,
		OriginID:       nb.FocusID,
		Solves:         solves,
		EndToEnd:       e2e,
		Status:         status,
		Tag:            tag,
		TagWhy:         strings.TrimSpace(opts.TagWhy),
		LastTouchedRun: nb.TotalRuns,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	nb.Items = append(nb.Items, it)
	if !opts.Candidate || nb.FocusID == "" {
		nb.FocusID = it.ID
	}
	return it, nil
}

type AddFlawOptions struct {
	Title   string
	UnderID string
	Tag     string
	TagWhy  string
	NoFocus bool
}

func (nb *Notebook) AddFlaw(opts AddFlawOptions) (*Item, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("核心矛盾/攻关内容不能为空")
	}
	tag, err := NormalizeTag(opts.Tag)
	if err != nil {
		return nil, err
	}
	if tag != TagNone && strings.TrimSpace(opts.TagWhy) == "" {
		return nil, fmt.Errorf("标注 %s 时请通过 --why 说明一句理由", tag)
	}

	parent := nb.FindItem(opts.UnderID)
	if parent == nil {
		return nil, fmt.Errorf("未找到所属路线或上层矛盾 %q（请通过 --under R#|F# 指定）", opts.UnderID)
	}
	if nb.IsEffectivelyAbandoned(parent.ID) {
		return nil, fmt.Errorf("%s 所属路线或节点已排除/放弃，不能继续在其下派生子矛盾", parent.ID)
	}
	if parent.ReviewRequired {
		return nil, &GateError{
			Code:    "REVIEW_REQUIRED",
			ItemID:  parent.ID,
			Message: fmt.Sprintf("门禁拦截：%s 当前处于待表态状态（%s），禁止继续向下派生子矛盾", parent.ID, parent.ReviewReason),
			Hint:    fmt.Sprintf("请先显式决策：expnote decide %s <continue|switch|backtrack|abandon> ...", parent.ID),
		}
	}

	projectedDepth := nb.UnresolvedFlawDepth(parent.ID) + 1
	if projectedDepth > nb.Config.MaxDepth {
		route := nb.RootRouteOf(parent.ID)
		routeID := parent.ID
		if route != nil {
			routeID = route.ID
		}
		return nil, &GateError{
			Code:    "DEPTH_EXCEEDED",
			ItemID:  parent.ID,
			Message: fmt.Sprintf("门禁拦截：在 %s 下新增子矛盾将使路线 %s 的补丁/矛盾深度达到 %d（上限 %d），禁止继续向下打补丁", parent.ID, routeID, projectedDepth, nb.Config.MaxDepth),
			Hint:    fmt.Sprintf("请抬头判断该矛盾是否属于 %s 的本质死结：expnote decide %s abandon --lesson \"...\" 换路线，或 expnote decide %s backtrack --to ... 退回上层", routeID, routeID, parent.ID),
		}
	}

	nb.NextFSeq++
	now := time.Now().UTC()
	it := &Item{
		ID:             fmt.Sprintf("F%d", nb.NextFSeq),
		Kind:           KindFlaw,
		Title:          title,
		ParentID:       parent.ID,
		OriginID:       nb.FocusID,
		Status:         StatusActive,
		Tag:            tag,
		TagWhy:         strings.TrimSpace(opts.TagWhy),
		LastTouchedRun: nb.TotalRuns,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	nb.Items = append(nb.Items, it)
	if !opts.NoFocus || nb.FocusID == "" {
		nb.FocusID = it.ID
	}
	return it, nil
}

// NormalizeCost normalizes cost tiers (empty defaults to CostS).
func NormalizeCost(raw string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "S", "SMALL":
		return CostS, nil
	case "M", "MEDIUM":
		return CostM, nil
	case "L", "LARGE":
		return CostL, nil
	default:
		return "", fmt.Errorf("无效成本档位 %q，可选值: S | M | L", raw)
	}
}

// EffectiveCost returns the normalized cost tier for a Run (backward compatible with empty Cost).
func (r Run) EffectiveCost() string {
	switch strings.ToUpper(strings.TrimSpace(r.Cost)) {
	case CostM:
		return CostM
	case CostL:
		return CostL
	default:
		return CostS
	}
}

// CostCounts tracks run counts across S/M/L tiers.
type CostCounts struct {
	S int
	M int
	L int
}

func (c CostCounts) Total() int {
	return c.S + c.M + c.L
}

func (c CostCounts) String() string {
	var parts []string
	if c.S > 0 {
		parts = append(parts, fmt.Sprintf("%dS", c.S))
	}
	if c.M > 0 {
		parts = append(parts, fmt.Sprintf("%dM", c.M))
	}
	if c.L > 0 {
		parts = append(parts, fmt.Sprintf("%dL", c.L))
	}
	if len(parts) == 0 {
		return "0投入"
	}
	return strings.Join(parts, "+")
}

// SubtreeCostCounts aggregates S/M/L run counts for itemID and all descendants.
func (nb *Notebook) SubtreeCostCounts(itemID string) CostCounts {
	it := nb.FindItem(itemID)
	if it == nil {
		return CostCounts{}
	}
	var c CostCounts
	for _, r := range it.Runs {
		switch r.EffectiveCost() {
		case CostM:
			c.M++
		case CostL:
			c.L++
		default:
			c.S++
		}
	}
	for _, ch := range nb.ChildrenOf(it.ID) {
		sub := nb.SubtreeCostCounts(ch.ID)
		c.S += sub.S
		c.M += sub.M
		c.L += sub.L
	}
	return c
}

// ItemCostCounts aggregates S/M/L run counts for itemID alone.
func (nb *Notebook) ItemCostCounts(itemID string) CostCounts {
	it := nb.FindItem(itemID)
	if it == nil {
		return CostCounts{}
	}
	var c CostCounts
	for _, r := range it.Runs {
		switch r.EffectiveCost() {
		case CostM:
			c.M++
		case CostL:
			c.L++
		default:
			c.S++
		}
	}
	return c
}

// BreakthroughRoutes returns live routes that have already achieved positive end-to-end support.
func (nb *Notebook) BreakthroughRoutes() []*Item {
	var out []*Item
	for _, r := range nb.Routes() {
		if r.Status == StatusAbandoned || r.ReviewRequired {
			continue
		}
		if r.Status == StatusResolved {
			out = append(out, r)
			continue
		}
		for _, run := range r.Runs {
			if run.Effect == EffectSupport {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// ResearchPhase objectively infers the current budget allocation phase.
func (nb *Notebook) ResearchPhase() string {
	if len(nb.BlockedItems()) > 0 {
		return PhaseReviewStall
	}
	if focus := nb.FindItem(nb.FocusID); focus != nil && !nb.IsEffectivelyAbandoned(focus.ID) {
		if nb.UnresolvedFlawDepth(focus.ID) >= 2 || focus.StallCount >= 2 {
			return PhaseReviewStall
		}
	}
	if len(nb.BreakthroughRoutes()) > 0 {
		return PhaseExploit
	}
	return PhaseExplore
}

// BudgetHints produces 1-3 concrete, objective Meta Method budget allocation hints.
func (nb *Notebook) BudgetHints() []string {
	var hints []string
	phase := nb.ResearchPhase()
	breakthroughs := nb.BreakthroughRoutes()

	// 1. Phase-level allocation posture.
	switch phase {
	case PhaseExplore:
		hints = append(hints, "0->1 找范式期（尚无路线在端到端见效）：优先把 ~80% 预算用于 S 档廉价杀手测试快速证伪，未过探针前慎投 M/L 重预算。")
	case PhaseExploit:
		ids := make([]string, 0, len(breakthroughs))
		for _, r := range breakthroughs {
			ids = append(ids, r.ID)
		}
		hints = append(hints, fmt.Sprintf("1->10 突破放大期（端到端已有正信号：%s）：集中 70-80%% 预算打穿主路线，仅留小额 S 档防近视探针。", strings.Join(ids, "/")))
	case PhaseReviewStall:
		hints = append(hints, "撞墙复审期：冻结当前分支的 M/L 重预算，先用 S 档做决定性检验或给高潜力备选验货，再决定继续还是换路。")
	}

	// 2. Opportunity-cost contrast: current focus is stalling/deep while an untested ★高潜力 route sits at 0 runs.
	focus := nb.FindItem(nb.FocusID)
	focusStruggling := focus != nil && !nb.IsEffectivelyAbandoned(focus.ID) &&
		(focus.ReviewRequired || focus.StallCount >= 2 || nb.UnresolvedFlawDepth(focus.ID) >= 2)
	if focusStruggling {
		for _, it := range nb.Items {
			if nb.IsEffectivelyAbandoned(it.ID) || it.Status == StatusResolved || it.ID == nb.FocusID {
				continue
			}
			if it.Tag == TagPotential && nb.SubtreeRunCount(it.ID) == 0 {
				hints = append(hints, fmt.Sprintf("机会成本提示：%s 已投入 %s 且收益递减，旁边高潜力 %s「%s」尚为 0 投入——建议先拨 1 次 S 档预算给 %s 验货。",
					focus.ID, nb.ItemCostCounts(focus.ID).String(), it.ID, it.Title, it.ID))
				break
			}
		}
	}

	// 3. Warn against heavy L-tier spending on prototype routes lacking an end-to-end link to Goal.
	for _, r := range nb.Routes() {
		if r.Status == StatusAbandoned || r.Status == StatusResolved {
			continue
		}
		if r.EndToEnd == "" {
			costs := nb.SubtreeCostCounts(r.ID)
			if costs.L > 0 {
				hints = append(hints, fmt.Sprintf("越级投入警示：%s 仍为「雏形·未接端到端」，但已消耗 %d 次 L 档重预算；请先补齐接回总目标路径再投重算力。", r.ID, costs.L))
			} else if r.Tag == TagPotential || r.Status == StatusActive {
				hints = append(hints, fmt.Sprintf("雏形约束：%s 尚未明确端到端接回方式，现阶段只批 S 档原理探针，勿直接砸 L 档重预算。", r.ID))
			}
			break
		}
	}

	return hints
}

type LogOptions struct {
	ItemID  string
	Summary string
	Effect  string
	Cost    string // "S" | "M" | "L" (defaults to "S")
	Resolve bool
}

type LogResult struct {
	Item            *Item
	Run             Run
	TriggeredReview bool
	BudgetWarning   string
}

func (nb *Notebook) LogRun(opts LogOptions) (*LogResult, error) {
	it := nb.FindItem(opts.ItemID)
	if it == nil {
		return nil, fmt.Errorf("未找到路线或矛盾 %q", opts.ItemID)
	}
	if nb.IsEffectivelyAbandoned(it.ID) {
		return nil, fmt.Errorf("%s 所属路线或节点已排除/放弃，不能继续记录实验", it.ID)
	}
	if it.ReviewRequired {
		return nil, &GateError{
			Code:    "REVIEW_REQUIRED",
			ItemID:  it.ID,
			Message: fmt.Sprintf("门禁拦截：%s 当前处于待表态状态（%s），请先显式决策后再继续记录", it.ID, it.ReviewReason),
			Hint:    fmt.Sprintf("可执行：expnote decide %s <continue|switch|backtrack|abandon> ...", it.ID),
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
	cost, err := NormalizeCost(opts.Cost)
	if err != nil {
		return nil, err
	}
	if opts.Resolve && effect != EffectSupport {
		return nil, fmt.Errorf("--resolve 只能与 --effect support 搭配使用（不能把未支持或反驳的结果标为已解决）")
	}

	var budgetWarning string
	if cost == CostL {
		root := nb.RootRouteOf(it.ID)
		if root != nil && root.EndToEnd == "" {
			budgetWarning = fmt.Sprintf("越级预算提醒：%s 所属路线 %s 仍为「雏形·未接端到端」，建议先过 S/M 档并明确端到端路径后再投 L 档重预算", it.ID, root.ID)
		} else if root != nil && nb.SubtreeCostCounts(root.ID).Total() == 0 {
			budgetWarning = fmt.Sprintf("越级预算提醒：路线 %s 尚未跑过任何 S/M 档廉价探针就直接投入 L 档重预算", root.ID)
		}
	}

	now := time.Now().UTC()
	nb.TotalRuns++
	run := Run{
		Seq:       nb.TotalRuns,
		Summary:   summary,
		Effect:    effect,
		Cost:      cost,
		Resolved:  opts.Resolve,
		CreatedAt: now,
	}
	it.Runs = append(it.Runs, run)
	it.LastTouchedRun = nb.TotalRuns
	it.UpdatedAt = now
	if it.Status == StatusPaused || it.Status == StatusCandidate {
		it.Status = StatusActive
	}
	nb.FocusID = it.ID

	// Direct runs on a Route (end-to-end toward Goal) advance Goal evidence when decisive.
	if it.Kind == KindRoute && (effect != EffectInconclusive || opts.Resolve) {
		nb.LastGoalMove = nb.TotalRuns
	}

	triggered := false
	switch effect {
	case EffectSupport:
		it.StallCount = 0
		if opts.Resolve {
			it.Status = StatusResolved
			it.ApprovedBudget = 0
			it.StopIf = ""
			it.ReviewRequired = false
			it.ReviewReason = ""
		} else if it.ApprovedBudget > 0 {
			it.ApprovedBudget--
			if it.ApprovedBudget == 0 {
				it.ReviewRequired = true
				it.ReviewReason = fmt.Sprintf("续期预算已用尽仍未解决收口（原定止损条件：%s）", it.StopIf)
				triggered = true
			}
		}
	case EffectRefute, EffectInconclusive:
		it.StallCount++
		if it.ApprovedBudget > 0 {
			it.ApprovedBudget--
			if it.ApprovedBudget == 0 {
				it.ReviewRequired = true
				it.ReviewReason = fmt.Sprintf("续期预算已用尽（原定止损条件：%s）", it.StopIf)
				triggered = true
			}
		} else if it.StallCount >= nb.Config.MaxStall {
			it.ReviewRequired = true
			it.ReviewReason = fmt.Sprintf("连续 %d 次实验无正向推进（阈值 %d）", it.StallCount, nb.Config.MaxStall)
			triggered = true
		}
	}

	return &LogResult{
		Item:            it,
		Run:             run,
		TriggeredReview: triggered,
		BudgetWarning:   budgetWarning,
	}, nil
}

func (nb *Notebook) TagItem(itemID, rawTag, why string) (*Item, error) {
	it := nb.FindItem(itemID)
	if it == nil {
		return nil, fmt.Errorf("未找到路线或矛盾 %q", itemID)
	}
	tag, err := NormalizeTag(rawTag)
	if err != nil {
		return nil, err
	}
	trimmedWhy := strings.TrimSpace(why)
	if tag != TagNone && trimmedWhy == "" {
		return nil, fmt.Errorf("标注 %s 时必须通过 --why 写明一句理由", tag)
	}
	it.Tag = tag
	if tag == TagNone {
		it.TagWhy = ""
	} else {
		it.TagWhy = trimmedWhy
	}
	it.UpdatedAt = time.Now().UTC()
	return it, nil
}

type DecideOptions struct {
	ItemID   string
	Action   string
	TargetID string
	Budget   int
	StopIf   string
	Reason   string
	Lesson   string
}

func (nb *Notebook) Decide(opts DecideOptions) (*Decision, error) {
	it := nb.FindItem(opts.ItemID)
	if it == nil {
		return nil, fmt.Errorf("未找到路线或矛盾 %q", opts.ItemID)
	}
	action := normalizeDecisionAction(opts.Action)
	reason := strings.TrimSpace(opts.Reason)
	lesson := strings.TrimSpace(opts.Lesson)
	if action == DecisionAbandon {
		// For abandon, --lesson is required; --reason defaults to --lesson if omitted.
		if lesson == "" {
			lesson = reason
		}
		if lesson == "" {
			return nil, fmt.Errorf("排除路线/放弃攻关必须通过 --lesson 写明死因教训（避免日后重复踩坑）")
		}
		if reason == "" {
			reason = lesson
		}
	} else if reason == "" {
		return nil, fmt.Errorf("显式决策必须通过 --reason 说明理由")
	}

	var targetID string
	var budget int
	var stopIf string

	switch action {
	case DecisionContinue:
		if it.Status == StatusAbandoned {
			return nil, fmt.Errorf("%s 已排除/放弃，不能选择 continue", it.ID)
		}
		if opts.Budget < 1 || opts.Budget > MaxContinueBudget {
			return nil, fmt.Errorf("continue 必须指定 --budget 1..%d（小步续期，到期复审）", MaxContinueBudget)
		}
		stopIf = strings.TrimSpace(opts.StopIf)
		if stopIf == "" {
			return nil, fmt.Errorf("continue 必须通过 --stop-if 写明可证伪止损条件")
		}
		budget = opts.Budget
		it.Status = StatusActive
		it.ReviewRequired = false
		it.ReviewReason = ""
		it.ApprovedBudget = budget
		it.StopIf = stopIf
		nb.FocusID = it.ID

	case DecisionSwitch:
		target := nb.FindItem(opts.TargetID)
		if target == nil {
			return nil, fmt.Errorf("switch 必须通过 --to 指定有效的目标路线或矛盾 ID")
		}
		if target.ID == it.ID {
			return nil, fmt.Errorf("switch 目标不能是当前节点本身")
		}
		if target.Status == StatusAbandoned {
			return nil, fmt.Errorf("目标 %s 已排除/放弃，无法切换过去", target.ID)
		}
		targetID = target.ID
		it.ReviewRequired = false
		it.ReviewReason = ""
		it.ApprovedBudget = 0
		if it.Status == StatusActive {
			it.Status = StatusPaused
		}
		if target.Status == StatusPaused || target.Status == StatusCandidate {
			target.Status = StatusActive
		}
		nb.FocusID = target.ID

	case DecisionBacktrack:
		target := nb.FindItem(opts.TargetID)
		if target == nil {
			return nil, fmt.Errorf("backtrack 必须通过 --to 指定有效的上层路线或矛盾 ID")
		}
		if !nb.IsAncestor(target.ID, it.ID) {
			return nil, fmt.Errorf("%s 不是 %s 的上层祖先；若想切到其他路线请使用 switch", target.ID, it.ID)
		}
		if target.Status == StatusAbandoned {
			return nil, fmt.Errorf("上层节点 %s 已排除/放弃", target.ID)
		}
		targetID = target.ID
		it.ReviewRequired = false
		it.ReviewReason = ""
		it.ApprovedBudget = 0
		if it.Status == StatusActive {
			it.Status = StatusPaused
		}
		if target.Status == StatusPaused || target.Status == StatusCandidate {
			target.Status = StatusActive
		}
		nb.FocusID = target.ID

	case DecisionAbandon:
		it.Status = StatusAbandoned
		it.Lesson = lesson
		it.ReviewRequired = false
		it.ReviewReason = ""
		it.ApprovedBudget = 0
		it.StopIf = ""
		// Clear focus if focus was on this item or any descendant of it.
		if nb.FocusID == it.ID || nb.IsAncestor(it.ID, nb.FocusID) {
			nb.FocusID = ""
			parent := nb.FindItem(it.ParentID)
			for parent != nil {
				if parent.Status != StatusAbandoned {
					nb.FocusID = parent.ID
					break
				}
				parent = nb.FindItem(parent.ParentID)
			}
		}

	default:
		return nil, fmt.Errorf("无效决策动作 %q，可选值: continue | switch | backtrack | abandon", opts.Action)
	}

	now := time.Now().UTC()
	it.UpdatedAt = now
	dec := &Decision{
		Seq:       len(nb.Decisions) + 1,
		ItemID:    it.ID,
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

func normalizeDecisionAction(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "continue":
		return DecisionContinue
	case "switch", "pivot":
		return DecisionSwitch
	case "backtrack":
		return DecisionBacktrack
	case "abandon", "close", "deadend":
		return DecisionAbandon
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// Alerts inspects the notebook and returns active structural warnings.
func (nb *Notebook) Alerts() []Alert {
	var alerts []Alert
	hasSevere := false

	for _, it := range nb.Items {
		if nb.IsEffectivelyAbandoned(it.ID) {
			continue
		}
		if it.ReviewRequired {
			hasSevere = true
			alerts = append(alerts, Alert{
				Code:    "REVIEW_REQUIRED",
				ItemID:  it.ID,
				Message: fmt.Sprintf("%s 触发审查红灯：%s（请先 expnote decide %s ...）", it.ID, it.ReviewReason, it.ID),
			})
		}
	}

	if focus := nb.FindItem(nb.FocusID); focus != nil && focus.Status == StatusActive {
		depth := nb.UnresolvedFlawDepth(focus.ID)
		if depth >= nb.Config.MaxDepth {
			hasSevere = true
			route := nb.RootRouteOf(focus.ID)
			routeID := focus.ID
			if route != nil {
				routeID = route.ID
			}
			alerts = append(alerts, Alert{
				Code:    "DEPTH_LIMIT",
				ItemID:  focus.ID,
				Message: fmt.Sprintf("路线 %s 的未解决矛盾深度已达上限 %d/%d（当前 %s），禁止继续打下层补丁，请判断该矛盾能否收口或换路线", routeID, depth, nb.Config.MaxDepth, focus.ID),
			})
		}
	}

	if nb.TotalRuns > 0 {
		sinceGoal := nb.TotalRuns - nb.LastGoalMove
		if sinceGoal >= nb.Config.MaxStall*2 {
			alerts = append(alerts, Alert{
				Code:    "GOAL_DRIFT",
				ItemID:  nb.FocusID,
				Message: fmt.Sprintf("已连续 %d 轮实验未在路线端到端层更新主目标证据，请核对当前局部攻关是否仍服务总目标", sinceGoal),
			})
		}
	}

	for _, it := range nb.Items {
		if nb.IsEffectivelyAbandoned(it.ID) || it.Status == StatusResolved {
			continue
		}
		if it.Tag != TagPotential || it.ID == nb.FocusID {
			continue
		}
		idle := nb.TotalRuns - it.LastTouchedRun
		if idle >= nb.Config.StalePotential || (hasSevere && idle >= 1) {
			alerts = append(alerts, Alert{
				Code:    "STALE_POTENTIAL",
				ItemID:  it.ID,
				Message: fmt.Sprintf("高潜力方向 %s「%s」已搁置 %d 轮（理由：%s）", it.ID, it.Title, idle, it.TagWhy),
			})
		}
	}

	return alerts
}
