package store

import (
	"fmt"
	"strings"
	"time"
)

type InitOptions struct {
	Goal              string
	MaxDepth          int
	MaxStall          int
	MaxRouteRuns      int
	MaxParadigmRoutes int
	StalePotential    int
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
	maxRouteRuns := opts.MaxRouteRuns
	if maxRouteRuns <= 0 {
		maxRouteRuns = DefaultMaxRouteRuns
	}
	maxParadigmRoutes := opts.MaxParadigmRoutes
	if maxParadigmRoutes <= 0 {
		maxParadigmRoutes = DefaultMaxParadigmRoutes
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
			MaxDepth:          maxDepth,
			MaxStall:          maxStall,
			MaxRouteRuns:      maxRouteRuns,
			MaxParadigmRoutes: maxParadigmRoutes,
			StalePotential:    stalePotential,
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

// IsEffectivelyClosed reports whether itemID or any ancestor is abandoned or frozen as a baseline.
func (nb *Notebook) IsEffectivelyClosed(itemID string) bool {
	visited := make(map[string]bool)
	cur := nb.FindItem(itemID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.Status == StatusAbandoned || cur.Status == StatusBaseline {
			return true
		}
		if cur.ParentID == "" {
			break
		}
		cur = nb.FindItem(cur.ParentID)
	}
	return false
}

// RouteCapExceeded checks whether itemID's enclosing route has hit the 0->1 run cap
// without achieving a genuine 1->10 breakthrough (and is not in revive probation).
func (nb *Notebook) RouteCapExceeded(itemID string) (*Item, int, int, bool) {
	if nb.Config.MaxRouteRuns <= 0 {
		return nil, 0, 0, false
	}
	root := nb.RootRouteOf(itemID)
	if root == nil || root.Status == StatusAbandoned || root.Status == StatusBaseline || root.Status == StatusResolved || root.Probation {
		return nil, 0, 0, false
	}
	if nb.IsBreakthroughRoute(root.ID) {
		return root, nb.SubtreeRunCount(root.ID), nb.Config.MaxRouteRuns, false
	}
	used := nb.SubtreeRunCount(root.ID)
	return root, used, nb.Config.MaxRouteRuns, used >= nb.Config.MaxRouteRuns
}

// ClosedRoutesSinceLastBreak returns routes that ended as baseline/abandoned
// starting from the most recent paradigm-shift route (one carrying Breaks != "").
func (nb *Notebook) ClosedRoutesSinceLastBreak() []*Item {
	routes := nb.Routes()
	startIdx := 0
	for i, r := range routes {
		if strings.TrimSpace(r.Breaks) != "" {
			startIdx = i
		}
	}
	var closed []*Item
	for i := startIdx; i < len(routes); i++ {
		r := routes[i]
		if r.Status == StatusBaseline || r.Status == StatusAbandoned {
			closed = append(closed, r)
		}
	}
	return closed
}

// ParadigmShiftNeeded reports whether the notebook has accumulated >= MaxParadigmRoutes
// consecutive closed (baseline/abandoned) routes without a genuine 1->10 breakthrough.
func (nb *Notebook) ParadigmShiftNeeded() ([]*Item, bool) {
	if nb.Config.MaxParadigmRoutes <= 0 || len(nb.BreakthroughRoutes()) > 0 {
		return nil, false
	}
	closed := nb.ClosedRoutesSinceLastBreak()
	if len(closed) < nb.Config.MaxParadigmRoutes {
		return closed, false
	}
	return closed, true
}

// LatestCoveringAudit returns the most recent PremiseAudit that covers all given closed route IDs.
func (nb *Notebook) LatestCoveringAudit(closed []*Item) *PremiseAudit {
	if len(nb.PremiseAudits) == 0 || len(closed) == 0 {
		return nil
	}
	last := nb.PremiseAudits[len(nb.PremiseAudits)-1]
	covered := make(map[string]bool, len(last.Routes))
	for _, id := range last.Routes {
		covered[strings.ToUpper(strings.TrimSpace(id))] = true
	}
	for _, r := range closed {
		if !covered[strings.ToUpper(r.ID)] {
			return nil
		}
	}
	return last
}

type PremiseAuditOptions struct {
	SharedInvariants string
	CommonBottleneck string
	Auditor          string
}

// AddPremiseAudit records a physical shared-invariant audit across currently closed routes.
func (nb *Notebook) AddPremiseAudit(opts PremiseAuditOptions) (*PremiseAudit, error) {
	inv := strings.TrimSpace(opts.SharedInvariants)
	if inv == "" {
		return nil, fmt.Errorf("必须通过 --invariants 写明从源码/权重中提取的物理共享不变件（例如都冻结了同一骨干或复用同一外挂接口）")
	}
	bn := strings.TrimSpace(opts.CommonBottleneck)
	if bn == "" {
		return nil, fmt.Errorf("必须通过 --bottleneck 写明前几条路线共同未打穿的核心硬指标或痛点")
	}
	closed := nb.ClosedRoutesSinceLastBreak()
	if len(closed) == 0 {
		return nil, fmt.Errorf("当前尚无已封存或已排除路线可供抽取共享不变件")
	}
	ids := make([]string, 0, len(closed))
	for _, r := range closed {
		ids = append(ids, r.ID)
	}
	audit := &PremiseAudit{
		Seq:              len(nb.PremiseAudits) + 1,
		Routes:           ids,
		SharedInvariants: inv,
		CommonBottleneck: bn,
		Auditor:          strings.TrimSpace(opts.Auditor),
		CreatedAt:        time.Now().UTC(),
	}
	nb.PremiseAudits = append(nb.PremiseAudits, audit)
	return audit, nil
}

// BlockedItems returns all live items currently requiring an explicit decision.
func (nb *Notebook) BlockedItems() []*Item {
	var out []*Item
	for _, it := range nb.Items {
		if it.ReviewRequired && !nb.IsEffectivelyClosed(it.ID) {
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
	Ceiling   string // Architectural ceiling check: what it achieves even if polished to 100%
	Breaks    string // Which physical shared invariant from PremiseAudit this paradigm-shift route breaks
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
	ceiling := strings.TrimSpace(opts.Ceiling)
	breaks := strings.TrimSpace(opts.Breaks)

	// Tier-3 Guardrail: Paradigm-Shift Gate when >= MaxParadigmRoutes consecutive routes
	// closed without achieving a genuine 1->10 breakthrough.
	if !opts.Candidate {
		if closed, needed := nb.ParadigmShiftNeeded(); needed {
			ids := make([]string, 0, len(closed))
			for _, r := range closed {
				ids = append(ids, r.ID)
			}
			audit := nb.LatestCoveringAudit(closed)
			if audit == nil {
				return nil, &GateError{
					Code:    "PREMISE_AUDIT_REQUIRED",
					ItemID:  ids[len(ids)-1],
					Message: fmt.Sprintf("三阶破框门禁拦截：已连续封存/排除 %d 条路线（%s）仍未突破 0->1，怀疑被共同隐藏大前提锁死；立新路线前必须先做物理不变件交集审计", len(closed), strings.Join(ids, ", ")),
					Hint:    "建议由冷面证伪官从源码/checkpoint 抽不变件并执行：expnote audit --invariants \"前几条路线共同未动的代码/权重/接口\" --bottleneck \"共同未破的核心指标\" --by codex",
				}
			}
			if breaks == "" {
				return nil, &GateError{
					Code:    "PARADIGM_SHIFT_REQUIRED",
					ItemID:  ids[len(ids)-1],
					Message: fmt.Sprintf("三阶破框门禁拦截：已审计共享不变件（%s），新活跃路线必须通过 --breaks 明确声明物理打破其中哪一项（允许抛弃旧权重与旧接口，只锁数据流与端到端外边界）", audit.SharedInvariants),
					Hint:    "示例：expnote route \"端到端新范式\" --breaks \"打破冻结 base.pt 与末层外挂接口，改为多层内嵌可塑性从零共训\" --solves \"...\" --e2e \"...\" --ceiling \"...\"",
				}
			}
		}
	}

	// Guardrail against escaping a blocked/max-depth/capped route by simply renaming a new route:
	// when a branch is blocked, at max depth, or hit its route run cap, opening a new active route
	// requires stating via --solves what structural flaw/ceiling it bypasses.
	blocked := nb.BlockedItems()
	focusStrained := false
	if focus := nb.FindItem(nb.FocusID); focus != nil && focus.Status == StatusActive {
		_, _, _, capped := nb.RouteCapExceeded(focus.ID)
		if nb.UnresolvedFlawDepth(focus.ID) >= nb.Config.MaxDepth || capped {
			focusStrained = true
		}
	}
	if !opts.Candidate && (len(blocked) > 0 || focusStrained) && solves == "" {
		trigger := nb.FocusID
		if len(blocked) > 0 {
			trigger = blocked[0].ID
		}
		return nil, &GateError{
			Code:    "SOLVES_REQUIRED",
			ItemID:  trigger,
			Message: fmt.Sprintf("门禁拦截：当前存在待表态/满深度/触顶路线（%s），另开新活跃路线必须通过 --solves 说明它在结构机制上如何绕开旧路线死结或天花板", trigger),
			Hint:    "示例：expnote route \"新架构范式\" --solves \"绕开旧路线孤立LoRA槽无跨领域表示压缩的天花板\" --e2e \"...\" --ceiling \"...\"",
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
		Ceiling:        ceiling,
		Breaks:         breaks,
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
	if nb.IsEffectivelyClosed(parent.ID) {
		return nil, fmt.Errorf("%s 所属路线或节点已排除或封存为基线，不能继续在其下派生子矛盾", parent.ID)
	}
	if root, used, capRuns, capped := nb.RouteCapExceeded(parent.ID); capped {
		return nil, &GateError{
			Code:    "ROUTE_CAP_REACHED",
			ItemID:  root.ID,
			Message: fmt.Sprintf("门禁拦截：路线 %s 已达 0->1 探索预算硬上限（%d/%d 轮），禁止继续向下派生补丁雕花", root.ID, used, capRuns),
			Hint:    fmt.Sprintf("请先封存为赛马基线或排除：expnote decide %s freeze --lesson \"成绩与架构天花板\"，然后提出结构机制根本不同的新路线同台赛马", root.ID),
		}
	}
	if root := nb.RootRouteOf(parent.ID); (root != nil && root.Probation) || parent.Probation {
		probID := parent.ID
		if root != nil && root.Probation {
			probID = root.ID
		}
		return nil, &GateError{
			Code:    "PROBATION_NO_FLAW",
			ItemID:  probID,
			Message: fmt.Sprintf("门禁拦截：%s 当前处于复活试用期（凭 %s 复活），禁止在验证解药真假前向下派生新补丁", probID, nb.FindItem(probID).RevivedFrom),
			Hint:    fmt.Sprintf("请先直接对 %s 跑 1 轮 S 档验证：expnote log %s \"验证是否打破原死因\" --effect support|refute --cost S", probID, probID),
		}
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

// hasUnresolvedStalledFlaw reports whether routeID still carries any live (active/paused)
// descendant flaw that is stalling (StallCount >= 2), blocked, or at depth >= 2.
func (nb *Notebook) hasUnresolvedStalledFlaw(routeID string) bool {
	for _, ch := range nb.ChildrenOf(routeID) {
		if nb.isSubtreeStalledFlaw(ch.ID) {
			return true
		}
	}
	return false
}

func (nb *Notebook) isSubtreeStalledFlaw(itemID string) bool {
	it := nb.FindItem(itemID)
	if it == nil || it.Status == StatusAbandoned || it.Status == StatusResolved {
		return false
	}
	if it.ReviewRequired || it.StallCount >= 2 || nb.UnresolvedFlawDepth(it.ID) >= 2 {
		return true
	}
	for _, ch := range nb.ChildrenOf(it.ID) {
		if nb.isSubtreeStalledFlaw(ch.ID) {
			return true
		}
	}
	return false
}

// IsBreakthroughRoute reports whether routeID qualifies for 1->10 exploit status.
func (nb *Notebook) IsBreakthroughRoute(routeID string) bool {
	r := nb.FindItem(routeID)
	if r == nil || r.Kind != KindRoute {
		return false
	}
	if r.Status == StatusAbandoned || r.Status == StatusBaseline || r.ReviewRequired || r.Probation {
		return false
	}
	if nb.hasUnresolvedStalledFlaw(r.ID) {
		return false
	}
	if r.Status == StatusResolved {
		return true
	}
	if len(r.Runs) == 0 {
		return false
	}
	latest := r.Runs[len(r.Runs)-1]
	return latest.Effect == EffectSupport && (latest.EffectiveCost() == CostM || latest.EffectiveCost() == CostL)
}

// BreakthroughRoutes returns live routes that genuinely earned 1->10 exploit status:
//  1. Resolved directly, OR latest direct end-to-end run is EffectSupport at M/L tier
//     (an S-tier probe alone does not unlock 1->10 exploit);
//  2. No unresolved stalled or deep descendant flaws hanging underneath.
func (nb *Notebook) BreakthroughRoutes() []*Item {
	var out []*Item
	for _, r := range nb.Routes() {
		if nb.IsBreakthroughRoute(r.ID) {
			out = append(out, r)
		}
	}
	return out
}

// ResearchPhase objectively infers the current budget allocation phase.
func (nb *Notebook) ResearchPhase() string {
	if len(nb.BlockedItems()) > 0 {
		return PhaseReviewStall
	}
	if focus := nb.FindItem(nb.FocusID); focus != nil && !nb.IsEffectivelyClosed(focus.ID) {
		if _, _, _, capped := nb.RouteCapExceeded(focus.ID); capped {
			return PhaseReviewStall
		}
		if nb.UnresolvedFlawDepth(focus.ID) >= 2 || focus.StallCount >= 2 {
			return PhaseReviewStall
		}
		if focus.Kind == KindRoute && nb.hasUnresolvedStalledFlaw(focus.ID) {
			return PhaseReviewStall
		}
	}
	if len(nb.BreakthroughRoutes()) > 0 {
		return PhaseExploit
	}
	return PhaseExplore
}

// AddSpark attaches a cross-route insight from sourceID to targetID (e.g., an abandoned route).
func (nb *Notebook) AddSpark(targetID, fromID, note string) (*Item, *Spark, error) {
	target := nb.FindItem(targetID)
	if target == nil {
		return nil, nil, fmt.Errorf("未找到目标路线或矛盾 %q", targetID)
	}
	from := nb.FindItem(fromID)
	if from == nil {
		return nil, nil, fmt.Errorf("未找到火花来源节点 %q", fromID)
	}
	if target.ID == from.ID {
		return nil, nil, fmt.Errorf("跨路火花的来源与目标不能是同一个节点")
	}
	if nb.IsAncestor(target.ID, from.ID) {
		return nil, nil, fmt.Errorf("%s 是 %s 自身的下属子节点，不能作为跨路线火花来源", from.ID, target.ID)
	}
	trimmed := strings.TrimSpace(note)
	if trimmed == "" {
		return nil, nil, fmt.Errorf("请用一句话说明 %s 为什么可能解决 %s 的矛盾", from.ID, target.ID)
	}

	now := time.Now().UTC()
	for i := range target.Sparks {
		if target.Sparks[i].FromID == from.ID {
			if target.Sparks[i].Status == SparkDisproved {
				return nil, nil, &GateError{
					Code:    "SPARK_DISPROVED",
					ItemID:  target.ID,
					Message: fmt.Sprintf("门禁拦截：来自 %s 的火花此前已被证伪（%s），禁止重复挂同一来源的假火花", from.ID, target.Sparks[i].Outcome),
					Hint:    "请提供来自不同实验/机制的新证据来源",
				}
			}
			if target.Sparks[i].Status == SparkOpen {
				target.Sparks[i].Note = trimmed
				target.Sparks[i].UpdatedAt = now
				target.UpdatedAt = now
				return target, &target.Sparks[i], nil
			}
		}
	}

	sp := Spark{
		FromID:    from.ID,
		Note:      trimmed,
		Status:    SparkOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}
	target.Sparks = append(target.Sparks, sp)
	target.UpdatedAt = now
	return target, &target.Sparks[len(target.Sparks)-1], nil
}

// DismissSpark marks an open cross-route spark as disproved so it no longer lights up.
func (nb *Notebook) DismissSpark(targetID, fromID, outcome string) (*Item, error) {
	target := nb.FindItem(targetID)
	if target == nil {
		return nil, fmt.Errorf("未找到目标路线或矛盾 %q", targetID)
	}
	from := nb.FindItem(fromID)
	if from == nil {
		return nil, fmt.Errorf("未找到火花来源节点 %q", fromID)
	}
	reason := strings.TrimSpace(outcome)
	if reason == "" {
		return nil, fmt.Errorf("熄灭/证伪火花必须写明原因")
	}
	now := time.Now().UTC()
	for i := range target.Sparks {
		if target.Sparks[i].FromID == from.ID && target.Sparks[i].Status == SparkOpen {
			target.Sparks[i].Status = SparkDisproved
			target.Sparks[i].Outcome = reason
			target.Sparks[i].UpdatedAt = now
			target.UpdatedAt = now
			return target, nil
		}
	}
	return nil, fmt.Errorf("%s 上未找到来自 %s 的待验火花", target.ID, from.ID)
}

func (nb *Notebook) hasDisprovedSpark(target *Item, fromID string) (Spark, bool) {
	for _, sp := range target.Sparks {
		if sp.FromID == fromID && sp.Status == SparkDisproved {
			return sp, true
		}
	}
	return Spark{}, false
}

func (nb *Notebook) markSparkStatus(target *Item, fromID, status, outcome string) {
	if fromID == "" {
		return
	}
	now := time.Now().UTC()
	for i := range target.Sparks {
		if target.Sparks[i].FromID == fromID && target.Sparks[i].Status == SparkOpen {
			target.Sparks[i].Status = status
			target.Sparks[i].Outcome = strings.TrimSpace(outcome)
			target.Sparks[i].UpdatedAt = now
			return
		}
	}
}

// BudgetHints produces 1-3 concrete, objective Meta Method budget allocation hints.
func (nb *Notebook) BudgetHints() []string {
	var hints []string
	phase := nb.ResearchPhase()
	breakthroughs := nb.BreakthroughRoutes()

	// 0. If currently in revive probation, prioritize verifying the spark cleanly.
	focus := nb.FindItem(nb.FocusID)
	if focus != nil && focus.Probation && !nb.IsEffectivelyAbandoned(focus.ID) {
		hints = append(hints, fmt.Sprintf("复活试用期：%s 凭 %s 复活（剩 %d 轮），请直接用 S 档验证是否打破原死因，试用期内禁止下钻打补丁。",
			focus.ID, focus.RevivedFrom, focus.ApprovedBudget))
	}

	// 0b. If current focus is an early-stage paradigm-shift route (with Breaks != ""),
	// remind evaluator to use the "common bottleneck lever" instead of premature full-gate killing.
	if focus != nil && !nb.IsEffectivelyClosed(focus.ID) {
		if root := nb.RootRouteOf(focus.ID); root != nil && strings.TrimSpace(root.Breaks) != "" && nb.SubtreeRunCount(root.ID) < 2 {
			bn := "前几条路线共同卡死的核心痛点"
			if len(nb.PremiseAudits) > 0 {
				bn = nb.PremiseAudits[len(nb.PremiseAudits)-1].CommonBottleneck
			}
			hints = append(hints, fmt.Sprintf("破框首轮痛点撬动尺：%s 打破了旧大框（%s），前 1-2 轮优先检验能否撬动共同痛点「%s」，不要求首轮就在全套综合分上胜过满级旧基线；跨范式赛马只锁数据流+总预算+端到端考题外边界。",
				root.ID, root.Breaks, bn))
		}
	}

	// 1. Phase-level allocation posture.
	switch phase {
	case PhaseExplore:
		hints = append(hints, fmt.Sprintf("0->1 找范式期（尚无路线通过无卡顿 M/L 端到端验证）：单路线封顶 %d 轮，优先同台赛马比较结构本质不同的路线，到期 freeze 成基线换范式，禁止局部抠小数点雕花。", nb.Config.MaxRouteRuns))
	case PhaseExploit:
		ids := make([]string, 0, len(breakthroughs))
		for _, r := range breakthroughs {
			ids = append(ids, r.ID)
		}
		hints = append(hints, fmt.Sprintf("1->10 突破放大期（端到端 M/L 级无卡顿过线：%s）：集中 70-80%% 预算打穿主路线，仅留小额 S 档防近视探针。", strings.Join(ids, "/")))
	case PhaseReviewStall:
		hints = append(hints, "撞墙复审期：严禁靠小补丁继续雕花旧架构；若路线已达预算封顶或天花板见底，请直接 freeze 为赛马基线或 abandon，拉出结构本质不同的新路线（优先参考下方 TEAM ALPHA）同台赛马。")
	}

	// 2. Opportunity-cost contrast: current focus is stalling/deep while an untested ★高潜力 route sits at 0 runs.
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

	// 3. Surface open cross-route sparks on abandoned routes for cheap 1-run S-tier probation verification.
	for _, r := range nb.Routes() {
		if r.Status != StatusAbandoned {
			continue
		}
		for _, sp := range r.Sparks {
			if sp.Status == SparkOpen {
				hints = append(hints, fmt.Sprintf("跨路火花待验：%s 有来自 %s 的潜在解药，可在合适节点用 1 轮 S 档试用复活验证（expnote decide %s revive --from %s --reason \"...\"）。",
					r.ID, sp.FromID, r.ID, sp.FromID))
				goto afterSparkHint
			}
		}
	}
afterSparkHint:

	// 4. Warn against heavy L-tier spending on prototype routes lacking an end-to-end link to Goal.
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
	if nb.IsEffectivelyClosed(it.ID) {
		return nil, fmt.Errorf("%s 所属路线或节点已排除或封存为基线，不能继续记录实验", it.ID)
	}
	if root, used, capRuns, capped := nb.RouteCapExceeded(it.ID); capped {
		return nil, &GateError{
			Code:    "ROUTE_CAP_REACHED",
			ItemID:  root.ID,
			Message: fmt.Sprintf("门禁拦截：路线 %s 已达 0->1 探索预算硬上限（%d/%d 轮），禁止继续在此路线上追加微调实验", root.ID, used, capRuns),
			Hint:    fmt.Sprintf("已剥夺自批 continue 权；请先 expnote decide %s freeze --lesson \"成绩与架构天花板\" 封存为赛马基线（或 abandon），再立结构不同的新路线赛马", root.ID),
		}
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
		if it.Probation || (root != nil && root.Probation) {
			budgetWarning = fmt.Sprintf("越级预算提醒：%s 处于复活试用期，建议先用 S 档验证跨路火花是否打破原死因，勿直接投入 L 档重预算", it.ID)
		} else if root != nil && root.EndToEnd == "" {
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
		if it.Probation {
			// Cross-route spark confirmed! Graduate from probation.
			it.Probation = false
			it.ApprovedBudget = 0
			it.StopIf = ""
			it.ReviewRequired = false
			it.ReviewReason = ""
			nb.markSparkStatus(it, it.RevivedFrom, SparkVerified, summary)
			if opts.Resolve {
				it.Status = StatusResolved
			}
		} else if opts.Resolve {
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
				if it.Probation {
					it.ReviewReason = fmt.Sprintf("复活试用失败（来源 %s 未打破原死因，请立即 abandon 并熄灭假火花）", it.RevivedFrom)
				} else {
					it.ReviewReason = fmt.Sprintf("续期预算已用尽（原定止损条件：%s）", it.StopIf)
				}
				triggered = true
			}
		} else if it.StallCount >= nb.Config.MaxStall {
			it.ReviewRequired = true
			it.ReviewReason = fmt.Sprintf("连续 %d 次实验无正向推进（阈值 %d）", it.StallCount, nb.Config.MaxStall)
			triggered = true
		}
	}

	// Enforce hard 0->1 route run cap immediately upon reaching MaxRouteRuns without a genuine breakthrough.
	if root, used, capRuns, capped := nb.RouteCapExceeded(it.ID); capped {
		if !it.ReviewRequired {
			it.ReviewRequired = true
			it.ReviewReason = fmt.Sprintf("路线 %s 已达 0->1 探索预算硬上限（%d/%d 轮），禁止继续雕花与自批 continue，请 freeze 封存为基线或切换新架构路线", root.ID, used, capRuns)
		}
		triggered = true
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
	FromID   string // For revive: source item ID providing the new evidence/spark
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
	if action == DecisionAbandon || action == DecisionFreeze {
		// For abandon/freeze, --lesson is required; --reason defaults to --lesson if omitted.
		if lesson == "" {
			lesson = reason
		}
		if lesson == "" {
			if action == DecisionFreeze {
				return nil, fmt.Errorf("封存路线为赛马基线必须通过 --lesson 写明当前实测战绩与架构天花板")
			}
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
		if nb.IsEffectivelyClosed(it.ID) {
			return nil, fmt.Errorf("%s 已排除或封存为基线，不能选择 continue", it.ID)
		}
		if root, used, capRuns, capped := nb.RouteCapExceeded(it.ID); capped {
			return nil, &GateError{
				Code:    "ROUTE_CAP_NO_CONTINUE",
				ItemID:  root.ID,
				Message: fmt.Sprintf("门禁拦截：路线 %s 已达 0->1 探索预算硬上限（%d/%d 轮），已剥夺自批 continue 续命权", root.ID, used, capRuns),
				Hint:    fmt.Sprintf("禁止在同一低天花板架构上继续雕花；请执行 expnote decide %s freeze --lesson \"成绩与天花板\" 封存为赛马基线，或 abandon 后提出结构不同的新路线", root.ID),
			}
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

	case DecisionFreeze:
		if it.Kind != KindRoute {
			return nil, fmt.Errorf("freeze 仅用于封存整条技术路线 (R#) 为赛马基线；放弃局部矛盾请用 abandon")
		}
		if it.Status == StatusAbandoned || it.Status == StatusBaseline {
			return nil, fmt.Errorf("%s 当前状态为 %s，无需再次 freeze", it.ID, it.Status)
		}
		it.Status = StatusBaseline
		it.Lesson = lesson
		it.Probation = false
		it.ReviewRequired = false
		it.ReviewReason = ""
		it.ApprovedBudget = 0
		it.StopIf = ""
		if nb.FocusID == it.ID || nb.IsAncestor(it.ID, nb.FocusID) {
			nb.FocusID = ""
		}

	case DecisionAbandon:
		if it.RevivedFrom != "" {
			// Dim and record the failed spark as disproved so the same source cannot re-revive.
			nb.markSparkStatus(it, it.RevivedFrom, SparkDisproved, lesson)
		}
		it.Status = StatusAbandoned
		it.Lesson = lesson
		it.Probation = false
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

	case DecisionRevive:
		if it.Status != StatusAbandoned && it.Status != StatusBaseline {
			return nil, fmt.Errorf("%s 当前状态为 %s，只有已排除或已封存基线的路线/节点需要 revive", it.ID, it.Status)
		}
		if it.ParentID != "" && nb.IsEffectivelyAbandoned(it.ParentID) {
			return nil, fmt.Errorf("%s 所属上层路线 %s 仍处于已排除状态，请先复活上层路线", it.ID, it.ParentID)
		}
		src := nb.FindItem(opts.FromID)
		if src == nil {
			return nil, fmt.Errorf("revive 必须通过 --from 指定提供新证据的来源节点 ID（禁止无新证据原地复活）")
		}
		if src.ID == it.ID || nb.IsAncestor(it.ID, src.ID) {
			return nil, fmt.Errorf("不能用 %s 自身或下属节点作为复活证据来源", src.ID)
		}
		if disproved, ok := nb.hasDisprovedSpark(it, src.ID); ok {
			return nil, &GateError{
				Code:    "SPARK_DISPROVED",
				ItemID:  it.ID,
				Message: fmt.Sprintf("门禁拦截：此前已证伪 %s 无法解决 %s（%s），禁止用同一来源二次复活", src.ID, it.ID, disproved.Outcome),
				Hint:    "必须提供来自不同机制/实验的新证据来源才允许再次复活",
			}
		}
		budget = opts.Budget
		if budget == 0 {
			budget = DefaultReviveBudget
		}
		if budget < 1 || budget > MaxReviveBudget {
			return nil, fmt.Errorf("revive 试用预算 --budget 必须为 1..%d（默认 1 轮 S 档快速验证）", MaxReviveBudget)
		}
		stopIf = strings.TrimSpace(opts.StopIf)
		if stopIf == "" {
			if it.Lesson != "" {
				stopIf = fmt.Sprintf("试用 %d 轮内未能打破原死因（%s）则立刻重新排除", budget, it.Lesson)
			} else {
				stopIf = fmt.Sprintf("试用 %d 轮内未见正向验证结果则立刻重新排除", budget)
			}
		}

		// Ensure there is an open spark linking src -> it for full audit trail.
		hasOpen := false
		for i := range it.Sparks {
			if it.Sparks[i].FromID == src.ID && it.Sparks[i].Status == SparkOpen {
				hasOpen = true
				break
			}
		}
		if !hasOpen {
			now := time.Now().UTC()
			it.Sparks = append(it.Sparks, Spark{
				FromID:    src.ID,
				Note:      reason,
				Status:    SparkOpen,
				CreatedAt: now,
				UpdatedAt: now,
			})
		}

		targetID = src.ID
		it.Status = StatusActive
		it.Probation = true
		it.RevivedFrom = src.ID
		it.StallCount = 0
		it.ReviewRequired = false
		it.ReviewReason = ""
		it.ApprovedBudget = budget
		it.StopIf = stopIf
		nb.FocusID = it.ID

	default:
		return nil, fmt.Errorf("无效决策动作 %q，可选值: continue | switch | backtrack | abandon | revive", opts.Action)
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
	case "freeze", "baseline":
		return DecisionFreeze
	case "abandon", "close", "deadend":
		return DecisionAbandon
	case "revive", "reopen":
		return DecisionRevive
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// Alerts inspects the notebook and returns active structural warnings.
func (nb *Notebook) Alerts() []Alert {
	var alerts []Alert
	hasSevere := false

	for _, it := range nb.Items {
		if nb.IsEffectivelyClosed(it.ID) {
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

	for _, r := range nb.Routes() {
		if r.Status == StatusAbandoned || r.Status == StatusBaseline || r.Status == StatusResolved {
			continue
		}
		if _, used, capRuns, capped := nb.RouteCapExceeded(r.ID); capped {
			hasSevere = true
			alerts = append(alerts, Alert{
				Code:    "ROUTE_CAP_REACHED",
				ItemID:  r.ID,
				Message: fmt.Sprintf("路线 %s 已达 0->1 探索上限 %d/%d 轮且未通过无卡顿 M/L 突破，禁止继续雕花与 continue，请 freeze 封存为赛马基线或 abandon 换架构", r.ID, used, capRuns),
			})
		}
	}

	if closed, needed := nb.ParadigmShiftNeeded(); needed {
		hasSevere = true
		ids := make([]string, 0, len(closed))
		for _, r := range closed {
			ids = append(ids, r.ID)
		}
		if audit := nb.LatestCoveringAudit(closed); audit == nil {
			alerts = append(alerts, Alert{
				Code:    "PREMISE_AUDIT_REQUIRED",
				ItemID:  ids[len(ids)-1],
				Message: fmt.Sprintf("三阶破框触发：已连续封存/排除 %d 条路线（%s）仍未破 0->1，立新路线前须先由冷面证伪官从源码/权重抽共享不变件（expnote audit --invariants ... --bottleneck ...）", len(closed), strings.Join(ids, ", ")),
			})
		} else {
			alerts = append(alerts, Alert{
				Code:    "PARADIGM_SHIFT_REQUIRED",
				ItemID:  ids[len(ids)-1],
				Message: fmt.Sprintf("三阶破框就绪（审计 #%d）：共享不变件「%s」，共同痛点「%s」——立新路线必须通过 --breaks 物理打破至少一项不变件（只锁数据流与端到端外边界，允许抛弃旧权重与旧接口）", audit.Seq, audit.SharedInvariants, audit.CommonBottleneck),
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
		if nb.IsEffectivelyClosed(it.ID) || it.Status == StatusResolved {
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
