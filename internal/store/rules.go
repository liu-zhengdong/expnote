package store

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
)

func NormalizeMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "normal", "standard", "std":
		return ModeNormal, nil
	case "wild", "crazy", "mad", "explore":
		return ModeWild, nil
	default:
		return "", fmt.Errorf("无效模式 %q，可选值: normal | wild", raw)
	}
}

// EffectiveMode returns the normalized active exploration mode ("normal" or "wild").
func (v *GoalView) EffectiveMode() string {
	if strings.ToLower(strings.TrimSpace(v.Goal.Mode)) == ModeWild {
		return ModeWild
	}
	return ModeNormal
}

// IsWild reports whether the goal is currently in wild cross-disciplinary ideation mode.
func (v *GoalView) IsWild() bool {
	return v.EffectiveMode() == ModeWild
}

// EffectiveMaxRouteRuns returns the active per-route run cap (2 in wild mode, MaxRouteRuns in normal mode).
func (v *GoalView) EffectiveMaxRouteRuns() int {
	if v.IsWild() {
		if v.Goal.Config.WildRouteRuns > 0 {
			return v.Goal.Config.WildRouteRuns
		}
		return DefaultWildRouteRuns
	}
	return v.Goal.Config.MaxRouteRuns
}

// SetMode switches the goal between "normal" and "wild" exploration modes.
// Switching modes is a sanctioned phase transition that resets the stall clock.
func (v *GoalView) SetMode(raw string) (string, error) {
	mode, err := NormalizeMode(raw)
	if err != nil {
		return "", err
	}
	v.Goal.Mode = mode
	if mode == ModeWild && v.Goal.Config.WildRouteRuns <= 0 {
		v.Goal.Config.WildRouteRuns = DefaultWildRouteRuns
	}
	v.ResetStallClock()
	now := time.Now().UTC()
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return mode, nil
}

var wildProvocations = []string{
	"[统计物理 · 能量平衡] 彻底抛弃单向逐层前向与全局反传，把推理与学习统一为局部自由能/势能函数的松弛动力学（预测误差即局部势能梯度），会怎样？",
	"[波动物理 · 复数振子与干涉] 记忆不再是静态实数矩阵，而是带固有频率与阻尼的复数耦合振子场：信息编码在相位差与共振同步中，不同领域自然落入不同频段，会怎样？",
	"[发育生物学 · 形态发生与凋亡] 网络不再是固定宽度张量，而是像胚胎发育一样：局部高惊喜区有丝分裂增殖新通路，长期沉默或冗余单元自发凋亡剪枝，会怎样？",
	"[计算神经科学 · 局部预测编码与零扰动守恒] 禁用全局反传盲拽整网：每层只预测下一刻激活，已看懂的子电路天然误差为零、物理零扰动（天然抗遗忘），仅惊喜残差驱动局部重塑，会怎样？",
	"[计算本质 · 自指权重与内生学习律] 彻底删除外层手写优化器（AdamW/SGD），让权重自己参与计算下一刻权重该如何更新（自指权重 / 嵌套可微更新算子），会怎样？",
	"[反应-扩散化学 · 图灵斑图与局部竞争] 神经元/通道间通过短程激活 + 长程抑制的反应-扩散动力学自发形成局部功能斑图，彻底消灭中心化路由器与人工分桶，会怎样？",
	"[控制论 · 连续谱多时间尺度结晶] 打破「快状态 S_t」与「慢权重 W」的二元割裂，用同一条多时间常数反馈控制方程让持续残差自发从快态积分结晶进慢结构，会怎样？",
	"[博弈论与生态学 · 稀疏生态位竞争] 把每个计算单元当作争夺有限“预测信用”与“能量预算”的物种，靠局部零和博弈与生态位分化自发分工，无需任何全局门控，会怎样？",
	"[非平衡热力学 · 耗散压缩结构] 把记忆写入建模为耗散结构形成过程：高熵瞬态噪声被热耗散冲走，仅跨步可压缩的因果秩序沉淀为低熵慢吸引子，会怎样？",
	"[动力系统 · 混沌边缘与吸引子分岔] 让系统主动维持在 Lyapunov 指数接近 0 的混沌边缘，靠输入驱动的分岔在记忆吸引子盆地间切换，而非显式擦除门，会怎样？",
	"[代数与几何 · 李群/流形保体积旋转] 权重与状态演化不再是欧氏空间里互相冲毁的加法覆写，而是正交群/辛群流形上的保体积旋转与平行移动，会怎样？",
	"[异端暴力杂交 · 跨物种嫁接] 从已有奇异标本或完全不同的两门学科里强挑两个怪异机制（--hybrid \"R?+R?\"），把它们的动力学方程硬拧进同一个计算单元，看是否爆发意外化学反应！",
}

// WildProvocation returns a stateless randomized cross-disciplinary provocation for wild mode
// so concurrent ideation sessions naturally receive distinct disciplinary angles.
func (v *GoalView) WildProvocation() string {
	return wildProvocations[rand.Intn(len(wildProvocations))]
}

// Items returns all items belonging to this goal in creation order.
func (v *GoalView) Items() []*Item {
	var out []*Item
	for _, it := range v.Store.Items {
		if it.GoalID == v.Goal.ID {
			out = append(out, it)
		}
	}
	return out
}

// FindItem looks up a route or flaw belonging to this goal by ID (case-insensitive).
func (v *GoalView) FindItem(id string) *Item {
	it := v.Store.FindItem(id)
	if it != nil && it.GoalID == v.Goal.ID {
		return it
	}
	return nil
}

// Routes returns all top-level routes of this goal in creation order.
func (v *GoalView) Routes() []*Item {
	var out []*Item
	for _, it := range v.Store.Items {
		if it.GoalID == v.Goal.ID && it.Kind == KindRoute {
			out = append(out, it)
		}
	}
	return out
}

// ChildrenOf returns direct child flaws of parentID within this goal in creation order.
func (v *GoalView) ChildrenOf(parentID string) []*Item {
	var out []*Item
	for _, it := range v.Store.Items {
		if it.GoalID == v.Goal.ID && it.ParentID == parentID && it.Kind == KindFlaw {
			out = append(out, it)
		}
	}
	return out
}

// PathToRoot returns the chain from root Route down to itemID.
func (v *GoalView) PathToRoot(itemID string) []*Item {
	var rev []*Item
	visited := make(map[string]bool)
	cur := v.FindItem(itemID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		rev = append(rev, cur)
		if cur.ParentID == "" {
			break
		}
		cur = v.FindItem(cur.ParentID)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// RootRouteOf returns the enclosing Route for any item (or itself if it is a Route).
func (v *GoalView) RootRouteOf(itemID string) *Item {
	chain := v.PathToRoot(itemID)
	if len(chain) == 0 {
		return nil
	}
	return chain[0]
}

// UnresolvedFlawDepth counts unresolved flaws along the path from itemID up to its Route.
func (v *GoalView) UnresolvedFlawDepth(itemID string) int {
	depth := 0
	visited := make(map[string]bool)
	cur := v.FindItem(itemID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.Kind == KindFlaw && cur.Status != StatusResolved && cur.Status != StatusAbandoned {
			depth++
		}
		if cur.ParentID == "" {
			break
		}
		cur = v.FindItem(cur.ParentID)
	}
	return depth
}

// SubtreeRunCount returns the total number of runs on itemID and all its descendants.
func (v *GoalView) SubtreeRunCount(itemID string) int {
	it := v.FindItem(itemID)
	if it == nil {
		return 0
	}
	total := len(it.Runs)
	for _, ch := range v.ChildrenOf(it.ID) {
		total += v.SubtreeRunCount(ch.ID)
	}
	return total
}

// SubtreeDescendantCount returns the total number of descendant flaws under itemID.
func (v *GoalView) SubtreeDescendantCount(itemID string) int {
	it := v.FindItem(itemID)
	if it == nil {
		return 0
	}
	total := 0
	for _, ch := range v.ChildrenOf(it.ID) {
		total += 1 + v.SubtreeDescendantCount(ch.ID)
	}
	return total
}

// SubtreeMaxUnresolvedDepth returns the maximum unresolved flaw depth among live descendants.
func (v *GoalView) SubtreeMaxUnresolvedDepth(itemID string) int {
	it := v.FindItem(itemID)
	if it == nil {
		return 0
	}
	best := 0
	if it.Status == StatusActive || it.Status == StatusPaused || it.Status == StatusCandidate {
		best = v.UnresolvedFlawDepth(it.ID)
	}
	for _, ch := range v.ChildrenOf(it.ID) {
		if d := v.SubtreeMaxUnresolvedDepth(ch.ID); d > best {
			best = d
		}
	}
	return best
}

// IsAncestor reports whether candidateAncestorID is a strict ancestor of itemID.
func (v *GoalView) IsAncestor(candidateAncestorID, itemID string) bool {
	target := v.Store.FindItem(candidateAncestorID)
	cur := v.Store.FindItem(itemID)
	if target == nil || cur == nil || target.GoalID != cur.GoalID {
		return false
	}
	visited := make(map[string]bool)
	for cur != nil && cur.ParentID != "" && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.ParentID == target.ID {
			return true
		}
		cur = v.Store.FindItem(cur.ParentID)
	}
	return false
}

// IsEffectivelyAbandoned reports whether itemID itself or any of its ancestors is abandoned.
func (v *GoalView) IsEffectivelyAbandoned(itemID string) bool {
	visited := make(map[string]bool)
	cur := v.FindItem(itemID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.Status == StatusAbandoned {
			return true
		}
		if cur.ParentID == "" {
			break
		}
		cur = v.FindItem(cur.ParentID)
	}
	return false
}

// IsEffectivelyClosed reports whether itemID or any ancestor is abandoned or frozen as a baseline.
func (v *GoalView) IsEffectivelyClosed(itemID string) bool {
	visited := make(map[string]bool)
	cur := v.FindItem(itemID)
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		if cur.Status == StatusAbandoned || cur.Status == StatusBaseline {
			return true
		}
		if cur.ParentID == "" {
			break
		}
		cur = v.FindItem(cur.ParentID)
	}
	return false
}

// RouteCapExceeded checks whether itemID's enclosing route has hit the active run cap
// without achieving a genuine 1->10 breakthrough (and is not in revive probation).
func (v *GoalView) RouteCapExceeded(itemID string) (*Item, int, int, bool) {
	capRuns := v.EffectiveMaxRouteRuns()
	if capRuns <= 0 {
		return nil, 0, 0, false
	}
	root := v.RootRouteOf(itemID)
	if root == nil || root.Status == StatusAbandoned || root.Status == StatusBaseline || root.Status == StatusResolved || root.Probation {
		return nil, 0, 0, false
	}
	if v.IsBreakthroughRoute(root.ID) {
		return root, v.SubtreeRunCount(root.ID), capRuns, false
	}
	used := v.SubtreeRunCount(root.ID)
	return root, used, capRuns, used >= capRuns
}

// ClosedRoutesSinceLastBreak returns routes that ended as baseline/abandoned
// starting from the most recent paradigm-shift route (one carrying Breaks != "")
// or milestone champion breakthrough.
func (v *GoalView) ClosedRoutesSinceLastBreak() []*Item {
	routes := v.Routes()
	startIdx := 0
	for i, r := range routes {
		if strings.TrimSpace(r.Breaks) != "" {
			startIdx = i
		} else if r.Status == StatusResolved || v.isMilestoneChampion(r.ID) {
			startIdx = i + 1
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

// ParadigmShiftNeeded reports whether this goal has accumulated >= MaxParadigmRoutes
// consecutive closed (baseline/abandoned) routes without a genuine breakthrough.
// Applies uniformly to both NORMAL and WILD modes so WILD cannot bypass premise audits.
func (v *GoalView) ParadigmShiftNeeded() ([]*Item, bool) {
	if v.Goal.Config.MaxParadigmRoutes <= 0 || len(v.BreakthroughRoutes()) > 0 {
		return nil, false
	}
	closed := v.ClosedRoutesSinceLastBreak()
	if len(closed) < v.Goal.Config.MaxParadigmRoutes {
		return closed, false
	}
	return closed, true
}

// LatestCoveringAudit returns the most recent PremiseAudit that covers all given closed route IDs.
func (v *GoalView) LatestCoveringAudit(closed []*Item) *PremiseAudit {
	if len(v.Goal.PremiseAudits) == 0 || len(closed) == 0 {
		return nil
	}
	last := v.Goal.PremiseAudits[len(v.Goal.PremiseAudits)-1]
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
func (v *GoalView) AddPremiseAudit(opts PremiseAuditOptions) (*PremiseAudit, error) {
	inv := strings.TrimSpace(opts.SharedInvariants)
	if inv == "" {
		return nil, fmt.Errorf("必须通过 --invariants 写明从源码/权重中提取的物理共享不变件（例如都冻结了同一骨干或复用同一外挂接口）")
	}
	bn := strings.TrimSpace(opts.CommonBottleneck)
	if bn == "" {
		return nil, fmt.Errorf("必须通过 --bottleneck 写明前几条路线共同未打穿的核心硬指标或痛点")
	}
	closed := v.ClosedRoutesSinceLastBreak()
	if len(closed) == 0 {
		return nil, fmt.Errorf("当前尚无已封存或已排除路线可供抽取共享不变件")
	}
	ids := make([]string, 0, len(closed))
	for _, r := range closed {
		ids = append(ids, r.ID)
	}
	now := time.Now().UTC()
	audit := &PremiseAudit{
		Seq:              len(v.Goal.PremiseAudits) + 1,
		Routes:           ids,
		SharedInvariants: inv,
		CommonBottleneck: bn,
		Auditor:          strings.TrimSpace(opts.Auditor),
		CreatedAt:        now,
	}
	v.Goal.PremiseAudits = append(v.Goal.PremiseAudits, audit)
	v.ResetStallClock()
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return audit, nil
}

// BlockedItems returns all live items in this goal currently requiring an explicit decision.
func (v *GoalView) BlockedItems() []*Item {
	var out []*Item
	for _, it := range v.Items() {
		if it.ReviewRequired && !v.IsEffectivelyClosed(it.ID) {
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
	Family    string
	Solves    string
	EndToEnd  string
	Ceiling   string
	Breaks    string
	Novelty   string
	Taboo     string
	Hybrid    string
	Scenes    string
	Targets   string
	Deltas    string
	Clues     string
	Tag       string
	TagWhy    string
	By        string
	ClaimNote string
	Candidate bool
}

func (v *GoalView) AddRoute(opts AddRouteOptions) (*Item, error) {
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

	family := NormalizeFamily(opts.Family)
	solves := strings.TrimSpace(opts.Solves)
	e2e := strings.TrimSpace(opts.EndToEnd)
	ceiling := strings.TrimSpace(opts.Ceiling)
	breaks := strings.TrimSpace(opts.Breaks)
	novelty := strings.TrimSpace(opts.Novelty)
	taboo := strings.TrimSpace(opts.Taboo)
	hybrid := strings.TrimSpace(opts.Hybrid)
	by := strings.TrimSpace(opts.By)
	claimNote := strings.TrimSpace(opts.ClaimNote)

	scenes, err := v.Store.ParseSceneIDs(opts.Scenes)
	if err != nil {
		return nil, err
	}
	targets, err := v.Store.ParseMilestoneIDs(opts.Targets)
	if err != nil {
		return nil, err
	}
	usesDeltas, err := v.Store.ParseDeltaIDs(opts.Deltas)
	if err != nil {
		return nil, err
	}
	clues, err := v.Store.ParseClueIDs(opts.Clues)
	if err != nil {
		return nil, err
	}

	if !opts.Candidate {
		if err := v.checkPhaseLockGate(); err != nil {
			return nil, err
		}
	}

	// In WILD mode, enforce family coordinate + novelty + taboo gates for both active routes
	// and idea-pool candidates so concurrent ideation cannot rebrand the same dead skeleton.
	if v.IsWild() {
		if family == "" {
			return nil, &GateError{
				Code:    "WILD_FAMILY_REQUIRED",
				ItemID:  v.Goal.FocusID,
				Message: "癫狂探索门禁拦截（WILD）：立新物种/提点子必须通过 --family <机制盆地> 声明底层架构族坐标（如 oscillator-field / local-eqprop / dynamic-growth）",
				Hint:    "示例：expnote route \"复数相位共振记忆场\" --family oscillator-field --novelty \"...\" --taboo \"...\"",
			}
		}
		if novelty == "" {
			return nil, &GateError{
				Code:    "WILD_NOVELTY_REQUIRED",
				ItemID:  v.Goal.FocusID,
				Message: "癫狂探索门禁拦截（WILD）：禁止安全乐高拼装，立新物种/提点子必须通过 --novelty 写明剥掉 Attention/DeltaNet/AdamW 老名词后真正新造了什么动力学/计算机制",
				Hint:    "示例：expnote idea \"复数相位共振记忆场\" --family oscillator-field --novelty \"以阻尼耦合复数振子的相位差编码长期记忆\" --taboo \"禁用静态实数权重与外层AdamW\"",
			}
		}
		if taboo == "" {
			return nil, &GateError{
				Code:    "WILD_TABOO_REQUIRED",
				ItemID:  v.Goal.FocusID,
				Message: "癫狂探索门禁拦截（WILD）：立新物种/提点子必须通过 --taboo 明确声明本次故意踩碎了哪条主流教条（如禁全局反传、禁外层优化器、禁softmax、禁固定宽度张量等）",
				Hint:    "示例：expnote idea \"...\" --family local-eqprop --novelty \"...\" --taboo \"彻底禁用外层AdamW优化器，由网络自指动力学直接改写权重\"",
			}
		}
	}

	if err := v.checkFamilyRepulsionGate(family, breaks); err != nil {
		return nil, err
	}

	if !opts.Candidate {
		if err := v.checkParadigmShiftGate(breaks); err != nil {
			return nil, err
		}
	}

	v.Store.NextRSeq++
	status := StatusActive
	if opts.Candidate {
		status = StatusCandidate
	}
	now := time.Now().UTC()
	it := &Item{
		ID:             fmt.Sprintf("R%d", v.Store.NextRSeq),
		GoalID:         v.Goal.ID,
		Kind:           KindRoute,
		Title:          title,
		Family:         family,
		OriginID:       v.Goal.FocusID,
		Solves:         solves,
		EndToEnd:       e2e,
		Ceiling:        ceiling,
		Breaks:         breaks,
		Novelty:        novelty,
		Taboo:          taboo,
		Hybrid:         hybrid,
		Scenes:         scenes,
		Targets:        targets,
		UsesDeltas:     usesDeltas,
		Clues:          clues,
		ProposedBy:     by,
		Status:         status,
		Tag:            tag,
		TagWhy:         strings.TrimSpace(opts.TagWhy),
		LastTouchedRun: v.Goal.TotalRuns,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if !opts.Candidate && by != "" {
		claimedAt := now
		it.Owner = by
		it.ClaimedAt = &claimedAt
		it.ClaimNote = claimNote
	}
	v.Store.Items = append(v.Store.Items, it)

	// Automatically attach referenced global scenes to this goal if not yet linked.
	for _, sid := range scenes {
		if sc := v.Store.FindScene(sid); sc != nil && !containsID(sc.GoalIDs, v.Goal.ID) {
			sc.GoalIDs = append(sc.GoalIDs, v.Goal.ID)
			sc.UpdatedAt = now
		}
	}

	// Automatically attach referenced external clues to this goal and mark open clues as used.
	for _, cid := range clues {
		if c := v.Store.FindClue(cid); c != nil {
			changed := false
			if !containsID(c.GoalIDs, v.Goal.ID) {
				c.GoalIDs = append(c.GoalIDs, v.Goal.ID)
				changed = true
			}
			if c.Status == ClueOpen {
				c.Status = ClueUsed
				changed = true
			}
			if changed {
				c.UpdatedAt = now
			}
		}
	}

	if !opts.Candidate {
		v.Goal.FocusID = it.ID
	} else if v.Goal.FocusID == "" {
		v.Goal.FocusID = it.ID
	}
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return it, nil
}

func (v *GoalView) checkParadigmShiftGate(breaks string) error {
	closed, needed := v.ParadigmShiftNeeded()
	if !needed {
		return nil
	}
	ids := make([]string, 0, len(closed))
	for _, r := range closed {
		ids = append(ids, r.ID)
	}
	audit := v.LatestCoveringAudit(closed)
	if audit == nil {
		return &GateError{
			Code:    "PREMISE_AUDIT_REQUIRED",
			ItemID:  ids[len(ids)-1],
			Message: fmt.Sprintf("三阶破框门禁拦截：已连续封存/排除 %d 条路线（%s）仍未突破 0->1，怀疑被共同隐藏大前提锁死；启动新路线前必须先做物理不变件交集审计", len(closed), strings.Join(ids, ", ")),
			Hint:    "建议由冷面证伪官从源码/checkpoint 抽不变件并执行：expnote audit --invariants \"前几条路线共同未动的代码/权重/接口\" --bottleneck \"共同未破的核心指标\" --by codex",
		}
	}
	if strings.TrimSpace(breaks) == "" {
		return &GateError{
			Code:    "PARADIGM_SHIFT_REQUIRED",
			ItemID:  ids[len(ids)-1],
			Message: fmt.Sprintf("三阶破框门禁拦截：已审计共享不变件（%s），启动新活跃路线必须通过 --breaks 明确声明物理打破其中哪一项（允许抛弃旧权重与旧接口，只锁数据流与端到端外边界）", audit.SharedInvariants),
			Hint:    "示例：expnote route \"端到端新范式\" --breaks \"打破冻结 base.pt 与末层外挂接口，改为多层内嵌可塑性从零共训\" --solves \"...\" --e2e \"...\" --ceiling \"...\"",
		}
	}
	return nil
}

type ClaimOptions struct {
	ItemID string
	By     string
	Note   string
	Breaks string
	Force  bool
}

// ClaimItem atomically claims a candidate or active item for an experiment worker.
// Concurrent workers attempting to claim the same item without --force receive ALREADY_CLAIMED.
func (v *GoalView) ClaimItem(opts ClaimOptions) (*Item, error) {
	by := strings.TrimSpace(opts.By)
	if by == "" {
		return nil, fmt.Errorf("认领路线必须指定执行者（传 --by <名称> 或设置环境变量 EXPNOTE_ACTOR）")
	}
	it := v.FindItem(opts.ItemID)
	if it == nil {
		return nil, fmt.Errorf("未找到路线或矛盾 %q", opts.ItemID)
	}
	if v.IsEffectivelyClosed(it.ID) {
		return nil, fmt.Errorf("%s 所属路线或节点已排除或封存为基线，无法认领（如需复活请先 expnote decide %s revive）", it.ID, it.ID)
	}
	if it.Status == StatusResolved {
		return nil, fmt.Errorf("%s 已标记为解决/跑通，无需再认领", it.ID)
	}
	if it.Owner != "" && !strings.EqualFold(it.Owner, by) && !opts.Force {
		since := "刚刚"
		if it.ClaimedAt != nil {
			since = FormatRelativeAge(*it.ClaimedAt)
		}
		notePart := ""
		if it.ClaimNote != "" {
			notePart = fmt.Sprintf("，备注：%s", it.ClaimNote)
		}
		return nil, &GateError{
			Code:    "ALREADY_CLAIMED",
			ItemID:  it.ID,
			Message: fmt.Sprintf("并发认领冲突：%s 已被 %s 于 %s 认领%s", it.ID, it.Owner, since, notePart),
			Hint:    fmt.Sprintf("请换领 [IDEA POOL] 中其他未认领路线避免撞车；若确认对方已停止，可加 --force 接管：expnote claim %s --by %s --force", it.ID, by),
		}
	}

	if it.Kind == KindRoute && it.Status == StatusCandidate {
		if err := v.checkPhaseLockGate(); err != nil {
			return nil, err
		}
		effectiveBreaks := strings.TrimSpace(opts.Breaks)
		if effectiveBreaks == "" {
			effectiveBreaks = strings.TrimSpace(it.Breaks)
		}
		if err := v.checkFamilyRepulsionGate(it.Family, effectiveBreaks); err != nil {
			return nil, err
		}
		if err := v.checkParadigmShiftGate(effectiveBreaks); err != nil {
			return nil, err
		}
		if strings.TrimSpace(opts.Breaks) != "" {
			it.Breaks = strings.TrimSpace(opts.Breaks)
		}
	}

	now := time.Now().UTC()
	claimedAt := now
	sameOwner := strings.EqualFold(it.Owner, by)
	it.Owner = by
	it.ClaimedAt = &claimedAt
	if note := strings.TrimSpace(opts.Note); note != "" || !sameOwner {
		it.ClaimNote = note
	}
	if it.Status == StatusCandidate || it.Status == StatusPaused {
		it.Status = StatusActive
	}
	it.UpdatedAt = now
	v.Goal.FocusID = it.ID
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return it, nil
}

// UnclaimItem releases the active owner on an item. If an unclaimed route has 0 runs
// and 0 child flaws, it returns to StatusCandidate ([IDEA POOL]) for other workers.
func (v *GoalView) UnclaimItem(itemID, by string, force bool) (*Item, bool, error) {
	it := v.FindItem(itemID)
	if it == nil {
		return nil, false, fmt.Errorf("未找到路线或矛盾 %q", itemID)
	}
	by = strings.TrimSpace(by)
	if it.Owner == "" {
		return it, false, nil
	}
	if by != "" && !strings.EqualFold(it.Owner, by) && !force {
		return nil, false, &GateError{
			Code:    "CLAIM_OWNER_MISMATCH",
			ItemID:  it.ID,
			Message: fmt.Sprintf("%s 当前认领人为 %s（非 %s），默认不代为释放", it.ID, it.Owner, by),
			Hint:    fmt.Sprintf("如需强制释放请加 --force：expnote unclaim %s --force", it.ID),
		}
	}

	now := time.Now().UTC()
	it.Owner = ""
	it.ClaimedAt = nil
	it.ClaimNote = ""
	returnedToPool := false
	if it.Kind == KindRoute && it.Status == StatusActive && v.SubtreeRunCount(it.ID) == 0 && len(v.ChildrenOf(it.ID)) == 0 {
		it.Status = StatusCandidate
		returnedToPool = true
		if v.Goal.FocusID == it.ID {
			v.Goal.FocusID = ""
		}
	}
	it.UpdatedAt = now
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return it, returnedToPool, nil
}

func (v *GoalView) clearSubtreeOwnership(itemID string) {
	it := v.FindItem(itemID)
	if it == nil {
		return
	}
	it.Owner = ""
	it.ClaimedAt = nil
	it.ClaimNote = ""
	for _, ch := range v.ChildrenOf(it.ID) {
		v.clearSubtreeOwnership(ch.ID)
	}
}

// FormatRelativeAge formats a past UTC timestamp as a compact human-readable duration.
func FormatRelativeAge(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	if d < time.Minute {
		return "刚刚"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm前", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh前", int(d.Hours()))
	}
	return fmt.Sprintf("%dd前", int(d.Hours()/24))
}

type AddFlawOptions struct {
	Title   string
	UnderID string
	Tag     string
	TagWhy  string
	By      string
	NoFocus bool
}

func (v *GoalView) AddFlaw(opts AddFlawOptions) (*Item, error) {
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

	parent := v.FindItem(opts.UnderID)
	if parent == nil {
		return nil, fmt.Errorf("未找到所属路线或上层矛盾 %q（请通过 --under R#|F# 指定）", opts.UnderID)
	}
	if v.IsEffectivelyClosed(parent.ID) {
		return nil, fmt.Errorf("%s 所属路线或节点已排除或封存为基线，不能继续在其下派生子矛盾", parent.ID)
	}
	if root, used, capRuns, capped := v.RouteCapExceeded(parent.ID); capped {
		msg := fmt.Sprintf("门禁拦截：路线 %s 已达 0->1 探索预算硬上限（%d/%d 轮），禁止继续向下派生补丁雕花", root.ID, used, capRuns)
		hint := fmt.Sprintf("请先封存为赛马基线或排除：expnote decide %s freeze --lesson \"成绩与架构天花板\"，然后提出结构机制根本不同的新路线同台赛马", root.ID)
		if v.IsWild() {
			msg = fmt.Sprintf("癫狂闪电门禁拦截（WILD）：新物种 %s 已达 %d/%d 轮极速试错上限，禁止陷入局部打补丁", root.ID, used, capRuns)
			hint = fmt.Sprintf("活了且有反常识奇异信号请 freeze 收进奇异标本库（expnote decide %s freeze --lesson \"生命体征与奇异信号\"），否则立刻 abandon 换更疯的新物种或做跨物种杂交", root.ID)
		}
		return nil, &GateError{
			Code:    "ROUTE_CAP_REACHED",
			ItemID:  root.ID,
			Message: msg,
			Hint:    hint,
		}
	}
	if root := v.RootRouteOf(parent.ID); (root != nil && root.Probation) || parent.Probation {
		probID := parent.ID
		if root != nil && root.Probation {
			probID = root.ID
		}
		return nil, &GateError{
			Code:    "PROBATION_NO_FLAW",
			ItemID:  probID,
			Message: fmt.Sprintf("门禁拦截：%s 当前处于复活试用期（凭 %s 复活），禁止在验证解药真假前向下派生新补丁", probID, v.FindItem(probID).RevivedFrom),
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

	projectedDepth := v.UnresolvedFlawDepth(parent.ID) + 1
	if projectedDepth > v.Goal.Config.MaxDepth {
		route := v.RootRouteOf(parent.ID)
		routeID := parent.ID
		if route != nil {
			routeID = route.ID
		}
		return nil, &GateError{
			Code:    "DEPTH_EXCEEDED",
			ItemID:  parent.ID,
			Message: fmt.Sprintf("门禁拦截：在 %s 下新增子矛盾将使路线 %s 的补丁/矛盾深度达到 %d（上限 %d），禁止继续向下打补丁", parent.ID, routeID, projectedDepth, v.Goal.Config.MaxDepth),
			Hint:    fmt.Sprintf("请抬头判断该矛盾是否属于 %s 的本质死结：expnote decide %s abandon --lesson \"...\" 换路线，或 expnote decide %s backtrack --to ... 退回上层", routeID, routeID, parent.ID),
		}
	}

	v.Store.NextFSeq++
	now := time.Now().UTC()
	it := &Item{
		ID:             fmt.Sprintf("F%d", v.Store.NextFSeq),
		GoalID:         v.Goal.ID,
		Kind:           KindFlaw,
		Title:          title,
		ParentID:       parent.ID,
		OriginID:       v.Goal.FocusID,
		ProposedBy:     strings.TrimSpace(opts.By),
		Status:         StatusActive,
		Tag:            tag,
		TagWhy:         strings.TrimSpace(opts.TagWhy),
		LastTouchedRun: v.Goal.TotalRuns,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	v.Store.Items = append(v.Store.Items, it)
	if !opts.NoFocus || v.Goal.FocusID == "" {
		v.Goal.FocusID = it.ID
	}
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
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
func (v *GoalView) SubtreeCostCounts(itemID string) CostCounts {
	it := v.FindItem(itemID)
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
	for _, ch := range v.ChildrenOf(it.ID) {
		sub := v.SubtreeCostCounts(ch.ID)
		c.S += sub.S
		c.M += sub.M
		c.L += sub.L
	}
	return c
}

// GoalCostCounts aggregates total S/M/L run counts across all routes in this goal.
func (v *GoalView) GoalCostCounts() CostCounts {
	var total CostCounts
	for _, it := range v.Items() {
		sub := v.ItemCostCounts(it.ID)
		total.S += sub.S
		total.M += sub.M
		total.L += sub.L
	}
	return total
}

// ItemCostCounts aggregates S/M/L run counts for itemID alone.
func (v *GoalView) ItemCostCounts(itemID string) CostCounts {
	it := v.FindItem(itemID)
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

func (v *GoalView) hasUnresolvedStalledFlaw(routeID string) bool {
	for _, ch := range v.ChildrenOf(routeID) {
		if v.isSubtreeStalledFlaw(ch.ID) {
			return true
		}
	}
	return false
}

func (v *GoalView) isSubtreeStalledFlaw(itemID string) bool {
	it := v.FindItem(itemID)
	if it == nil || it.Status == StatusAbandoned || it.Status == StatusResolved {
		return false
	}
	if it.ReviewRequired || it.StallCount >= 2 || v.UnresolvedFlawDepth(it.ID) >= 2 {
		return true
	}
	for _, ch := range v.ChildrenOf(it.ID) {
		if v.isSubtreeStalledFlaw(ch.ID) {
			return true
		}
	}
	return false
}

// IsBreakthroughRoute reports whether routeID qualifies for 1->10 exploit status.
// Requires either StatusResolved or a latest M/L-tier support run backed by an
// unchallenged independent peer verification pass (so executors cannot self-unlock the route cap).
func (v *GoalView) IsBreakthroughRoute(routeID string) bool {
	if v.IsWild() {
		return false
	}
	r := v.FindItem(routeID)
	if r == nil || r.Kind != KindRoute {
		return false
	}
	if r.Status == StatusAbandoned || r.Status == StatusBaseline || r.ReviewRequired || r.Probation {
		return false
	}
	if v.hasUnresolvedStalledFlaw(r.ID) {
		return false
	}
	if r.Status == StatusResolved {
		return true
	}
	if len(r.Runs) == 0 {
		return false
	}
	latest := r.Runs[len(r.Runs)-1]
	if latest.Effect != EffectSupport || (latest.EffectiveCost() != CostM && latest.EffectiveCost() != CostL) {
		return false
	}
	return HasVerifiedMLBreakthrough(r)
}

// BreakthroughRoutes returns live routes that genuinely earned 1->10 exploit status.
func (v *GoalView) BreakthroughRoutes() []*Item {
	var out []*Item
	for _, r := range v.Routes() {
		if v.IsBreakthroughRoute(r.ID) {
			out = append(out, r)
		}
	}
	return out
}

// isRouteStalledOrBlocked reports whether an active route is currently blocked or strained.
func (v *GoalView) isRouteStalledOrBlocked(r *Item) bool {
	if r == nil || v.IsEffectivelyClosed(r.ID) || r.Status == StatusResolved {
		return false
	}
	if r.ReviewRequired || r.StallCount >= 2 {
		return true
	}
	if _, _, _, capped := v.RouteCapExceeded(r.ID); capped {
		return true
	}
	if v.hasUnresolvedStalledFlaw(r.ID) {
		return true
	}
	return false
}

// ResearchPhase objectively infers the current budget allocation phase for this goal.
// In concurrent multi-route workflows, one stalled route does not flip the entire Goal
// into ReviewStall while other live routes are actively progressing (or while in WILD mode).
func (v *GoalView) ResearchPhase() string {
	if v.IsWild() {
		return PhaseWild
	}
	if len(v.BreakthroughRoutes()) > 0 {
		return PhaseExploit
	}
	var activeRoutes []*Item
	for _, r := range v.Routes() {
		if r.Status == StatusActive {
			activeRoutes = append(activeRoutes, r)
		}
	}
	if len(activeRoutes) > 0 {
		allStrained := true
		for _, r := range activeRoutes {
			if !v.isRouteStalledOrBlocked(r) {
				allStrained = false
				break
			}
		}
		if allStrained {
			return PhaseReviewStall
		}
	} else if len(v.BlockedItems()) > 0 {
		return PhaseReviewStall
	}
	return PhaseExplore
}

// AddSpark attaches a cross-route (or cross-goal!) insight from sourceID to targetID.
func (v *GoalView) AddSpark(targetID, fromID, note string) (*Item, *Spark, error) {
	target := v.FindItem(targetID)
	if target == nil {
		return nil, nil, fmt.Errorf("未找到目标路线或矛盾 %q", targetID)
	}
	// Allow source to come from any goal in the global store!
	from := v.Store.FindItem(fromID)
	if from == nil {
		return nil, nil, fmt.Errorf("未找到火花来源节点 %q", fromID)
	}
	if target.ID == from.ID {
		return nil, nil, fmt.Errorf("跨路火花的来源与目标不能是同一个节点")
	}
	if v.IsAncestor(target.ID, from.ID) {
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
				v.Goal.UpdatedAt = now
				v.Store.UpdatedAt = now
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
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return target, &target.Sparks[len(target.Sparks)-1], nil
}

// DismissSpark marks an open cross-route spark as disproved so it no longer lights up.
func (v *GoalView) DismissSpark(targetID, fromID, outcome string) (*Item, error) {
	target := v.FindItem(targetID)
	if target == nil {
		return nil, fmt.Errorf("未找到目标路线或矛盾 %q", targetID)
	}
	from := v.Store.FindItem(fromID)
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
			v.Goal.UpdatedAt = now
			v.Store.UpdatedAt = now
			return target, nil
		}
	}
	return nil, fmt.Errorf("%s 上未找到来自 %s 的待验火花", target.ID, from.ID)
}

func (v *GoalView) hasDisprovedSpark(target *Item, fromID string) (Spark, bool) {
	for _, sp := range target.Sparks {
		if sp.FromID == fromID && sp.Status == SparkDisproved {
			return sp, true
		}
	}
	return Spark{}, false
}

func (v *GoalView) markSparkStatus(target *Item, fromID, status, outcome string) {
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

// BudgetHints produces concrete, objective Meta Method budget allocation hints.
func (v *GoalView) BudgetHints() []string {
	var hints []string
	phase := v.ResearchPhase()
	breakthroughs := v.BreakthroughRoutes()

	for _, r := range v.Routes() {
		if v.IsEffectivelyClosed(r.ID) || r.Status == StatusResolved {
			continue
		}
		if r.Probation && r.Status == StatusActive {
			hints = append(hints, fmt.Sprintf("复活试用期：%s 凭 %s 复活（剩 %d 轮），请直接用 S 档验证是否打破原死因，试用期内禁止下钻打补丁。",
				r.ID, r.RevivedFrom, r.ApprovedBudget))
		}
		if r.Status == StatusActive && strings.TrimSpace(r.Breaks) != "" && v.SubtreeRunCount(r.ID) < 2 {
			bn := "前几条路线共同卡死的核心痛点"
			if len(v.Goal.PremiseAudits) > 0 {
				bn = v.Goal.PremiseAudits[len(v.Goal.PremiseAudits)-1].CommonBottleneck
			}
			hints = append(hints, fmt.Sprintf("破框首轮痛点撬动尺：%s 打破了旧大框（%s），前 1-2 轮优先检验能否撬动共同痛点「%s」，不要求首轮就在全套综合分上胜过满级旧基线；跨范式赛马只锁数据流+总预算+端到端考题外边界。",
				r.ID, r.Breaks, bn))
		}
	}

	var ideaCount int
	for _, r := range v.Routes() {
		if r.Status == StatusCandidate {
			ideaCount++
		}
	}

	switch phase {
	case PhaseWild:
		hints = append(hints, fmt.Sprintf("癫狂求新期 (WILD)：单物种 %d 轮 S 档验活，生态位限额 %d/%d（满额须 --evict 换代），同机制盆地连败 %d 条自动排斥锁定；停滞熵时钟 %d/%d（满额强制相变停车）。",
			v.EffectiveMaxRouteRuns(), len(v.ActiveBaselines()), v.EffectiveMaxBaselines(), v.EffectiveMaxFamilyRoutes(), v.Goal.StallClock, v.EffectiveMaxStallClock()))
		if ideaCount > 0 {
			hints = append(hints, fmt.Sprintf("多话题并发协作：当前点子池有 %d 个待验新物种——发散会话用 expnote idea 持续投喂，实验会话先 expnote claim <R#> --by <名> 认领再开跑，避免撞车。", ideaCount))
		}
		if streak := v.WildInternalStreak(); streak >= DefaultMaxInternalStreak {
			openCount := len(v.Store.OpenCluesForGoal(v.Goal.ID))
			if openCount > 0 {
				hints = append(hints, fmt.Sprintf("外部熵源提醒：最近连续 %d 个新物种均未挂外部论文线索（全靠内部脑内发散），谨防近亲繁殖！当前线索池有 %d 条待消化线索，建议参考下方 [EXTERNAL CLUES] 或用 expnote scout --refs/--cited 顺藤摸瓜后再立新物种（idea --clues C#）。", streak, openCount))
			} else {
				hints = append(hints, fmt.Sprintf("外部熵源提醒：最近连续 %d 个新物种均未挂外部论文线索（全靠内部脑内发散），谨防近亲繁殖！建议先用 expnote scout \"关键词\" --cat q-bio.NC,cond-mat.dis-nn 扫一轮跨学科前沿论文并沿 --refs/--cited 挖“论文的论文”。", streak))
			}
		}
		if specimensSince, convCap, convTriggered := v.WildConvergenceStatus(); convTriggered {
			hints = append(hints, fmt.Sprintf("⚠ 收敛熔断触发（已连续积累 %d/%d 个奇异标本未推进北极星支柱）：请停止横向发散，将现有 Top %d 标本拉上真考场对决并用 expnote milestone M# 更新支柱进度，或 expnote mode normal 切回严审打榜！", specimensSince, convCap, v.EffectiveMaxBaselines()))
		}
		hints = append(hints, "冷面证伪官(codex)职责：用 verify --challenge --kill 一刀判死同骨架换皮并锁定盆地（可附 --same-family R# 纠偏归族）；对已封存标本离线尸检限 1 轮，禁止多轮离线拉锯。")
	case PhaseExplore:
		hints = append(hints, fmt.Sprintf("0->1 找范式期（尚无路线通过无卡顿 M/L 端到端验证）：单路线封顶 %d 轮，优先同台赛马比较结构本质不同的路线，到期 freeze 成基线换范式，禁止局部抠小数点雕花。", v.Goal.Config.MaxRouteRuns))
	case PhaseExploit:
		ids := make([]string, 0, len(breakthroughs))
		for _, r := range breakthroughs {
			ids = append(ids, r.ID)
		}
		hints = append(hints, fmt.Sprintf("1->10 突破放大期（端到端 M/L 级无卡顿过线：%s）：集中 70-80%% 预算打穿主路线，仅留小额 S 档防近视探针。", strings.Join(ids, "/")))
	case PhaseReviewStall:
		hints = append(hints, "撞墙复审期：严禁靠小补丁继续雕花旧架构；若路线已达预算封顶或天花板见底，请直接 freeze 为赛马基线或 abandon，拉出结构本质不同的新路线（优先参考下方全局武器库）同台赛马。")
	}

	var strained *Item
	for _, r := range v.Routes() {
		if r.Status == StatusActive && v.isRouteStalledOrBlocked(r) {
			strained = r
			break
		}
	}
	if strained != nil {
		for _, it := range v.Items() {
			if v.IsEffectivelyClosed(it.ID) || it.Status == StatusResolved || it.ID == strained.ID {
				continue
			}
			if it.Tag == TagPotential && v.SubtreeRunCount(it.ID) == 0 && it.Owner == "" {
				hints = append(hints, fmt.Sprintf("机会成本提示：%s 已投入 %s 且收益递减，旁边高潜力 %s「%s」尚为 0 投入——建议先拨 1 次 S 档预算给 %s 验货。",
					strained.ID, v.SubtreeCostCounts(strained.ID).String(), it.ID, it.Title, it.ID))
				break
			}
		}
	}

	for _, r := range v.Routes() {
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

	for _, r := range v.Routes() {
		if r.Status == StatusAbandoned || r.Status == StatusResolved {
			continue
		}
		if r.EndToEnd == "" {
			costs := v.SubtreeCostCounts(r.ID)
			if costs.L > 0 {
				hints = append(hints, fmt.Sprintf("越级投入警示：%s 仍为「雏形·未接端到端」，但已消耗 %d 次 L 档重预算；请先补齐接回总目标路径再投重算力。", r.ID, costs.L))
			} else if !v.IsWild() && (r.Tag == TagPotential || r.Status == StatusActive) {
				hints = append(hints, fmt.Sprintf("雏形约束：%s 尚未明确端到端接回方式，现阶段只批 S 档原理探针，勿直接砸 L 档重预算。", r.ID))
			}
			break
		}
	}

	if len(v.Routes()) > 0 {
		if untouched := v.UntouchedOpenScenes(); len(untouched) > 0 {
			maxShow := 3
			labels := make([]string, 0, maxShow)
			for i, sc := range untouched {
				if i >= maxShow {
					break
				}
				labels = append(labels, fmt.Sprintf("%s「%s」", sc.ID, sc.Title))
			}
			listing := strings.Join(labels, "、")
			if len(untouched) > maxShow {
				listing += fmt.Sprintf(" 等 %d 项", len(untouched))
			}
			if phase == PhaseExploit {
				hints = append(hints, fmt.Sprintf("场景盲区提醒：主路线已过线，但具体场景 %s 尚未被任何在研路线触及，谨防只刷通用指标漏掉真场景（可用 --scenes / --emerges 追踪）。", listing))
			} else {
				hints = append(hints, fmt.Sprintf("场景盲区提醒：具体场景 %s 目前 0 在研路线触及；立新路线或跑探针时可对照现象构思机制（route/log 可附 --scenes）。", listing))
			}
		}
	}

	if phase != PhaseExploit {
		if unreused := v.UnreusedActiveDeltas(); len(unreused) > 0 {
			maxShow := 3
			labels := make([]string, 0, maxShow)
			for i, d := range unreused {
				if i >= maxShow {
					break
				}
				labels = append(labels, fmt.Sprintf("%s「%s」", d.ID, d.Title))
			}
			listing := strings.Join(labels, "、")
			if len(unreused) > maxShow {
				listing += fmt.Sprintf(" 等 %d 项", len(unreused))
			}
			hints = append(hints, fmt.Sprintf("正向武器待复用：本目标已沉淀 %s，当前尚无在研路线复用；立新路线时可借用该机制避免浪费（route 可附 --deltas）。", listing))
		}
	}

	return hints
}

type LogOptions struct {
	ItemID   string
	Summary  string
	Effect   string
	Cost     string
	Scenes   string
	Emerges  string
	Fails    string
	Advances string
	Positive string
	Negative string
	By       string
	Resolve  bool
}

type LogResult struct {
	Item               *Item
	Run                Run
	TriggeredReview    bool
	BudgetWarning      string
	ClaimNotice        string
	EmergedScenes      []string
	FailedScenes       []string
	AdvancedMilestones []string
}

func (v *GoalView) LogRun(opts LogOptions) (*LogResult, error) {
	it := v.FindItem(opts.ItemID)
	if it == nil {
		return nil, fmt.Errorf("未找到路线或矛盾 %q", opts.ItemID)
	}
	if v.IsEffectivelyClosed(it.ID) {
		return nil, fmt.Errorf("%s 所属路线或节点已排除或封存为基线，不能继续记录实验", it.ID)
	}
	if root := v.RootRouteOf(it.ID); root != nil && root.Status == StatusResolved {
		return nil, fmt.Errorf("路线 %s 已收口为 resolved，不能继续记录实验", root.ID)
	}
	if root, used, capRuns, capped := v.RouteCapExceeded(it.ID); capped {
		msg := fmt.Sprintf("门禁拦截：路线 %s 已达 0->1 探索预算硬上限（%d/%d 轮），禁止继续在此路线上追加微调实验", root.ID, used, capRuns)
		hint := fmt.Sprintf("已剥夺自批 continue 权；请先 expnote decide %s freeze --lesson \"成绩与架构天花板\" 封存为赛马基线（或 abandon），再立结构不同的新路线赛马", root.ID)
		if v.IsWild() {
			msg = fmt.Sprintf("癫狂闪电门禁拦截（WILD）：新物种 %s 已达 %d/%d 轮极速试错上限，禁止继续微调", root.ID, used, capRuns)
			hint = fmt.Sprintf("有反常识奇异信号请 expnote decide %s freeze --lesson \"生命体征与奇异信号\" 收进奇异标本库，否则立刻 abandon 换新物种或做 --hybrid 跨物种杂交", root.ID)
		}
		return nil, &GateError{
			Code:    "ROUTE_CAP_REACHED",
			ItemID:  root.ID,
			Message: msg,
			Hint:    hint,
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
	if opts.Resolve && it.Kind == KindRoute && !HasIndependentPass(it) {
		return nil, &GateError{
			Code:    "VERIFY_REQUIRED",
			ItemID:  it.ID,
			Message: fmt.Sprintf("背靠背复核拦截：路线级 %s --resolve 须先经他人独立复核通过（禁止自判突破/解除轮次上限）", it.ID),
			Hint:    fmt.Sprintf("请先去掉 --resolve 记录本次实验，由独立成员执行 expnote verify %s --pass --by <他人> --evidence \"...\" 后再 --resolve 收口（子矛盾 F# 的 --resolve 不受此限）", it.ID),
		}
	}
	probedScenes, err := v.Store.ParseSceneIDs(opts.Scenes)
	if err != nil {
		return nil, err
	}
	emergedScenes, err := v.Store.ParseSceneIDs(opts.Emerges)
	if err != nil {
		return nil, err
	}
	failedScenes, err := v.Store.ParseSceneIDs(opts.Fails)
	if err != nil {
		return nil, err
	}
	advancedMilestones, err := v.Store.ParseMilestoneIDs(opts.Advances)
	if err != nil {
		return nil, err
	}
	if len(emergedScenes) > 0 && effect != EffectSupport {
		return nil, fmt.Errorf("--emerges 只能与 --effect support 搭配使用（只有正向实验证据才能确认场景已涌现）")
	}
	if len(advancedMilestones) > 0 && effect != EffectSupport {
		return nil, fmt.Errorf("--advances 只能与 --effect support 搭配使用（只有正向实验证据才能推进北极星支柱）")
	}
	for _, eid := range emergedScenes {
		if containsID(failedScenes, eid) {
			return nil, fmt.Errorf("场景 %s 不能在同一次记录中同时标为 --emerges 与 --fails", eid)
		}
	}
	allRunScenes := mergeSceneIDs(mergeSceneIDs(probedScenes, emergedScenes), failedScenes)

	var budgetWarning string
	if v.IsWild() && (cost == CostM || cost == CostL) {
		budgetWarning = fmt.Sprintf("WILD 算力提醒：癫狂求新模式提倡用 S 档 2 轮闪电验活与奇异信号，暂不必砸 %s 档重算力；孵出真标本后再切 expnote mode normal 跑多种子 M/L 正式对决", cost)
	} else if cost == CostL {
		root := v.RootRouteOf(it.ID)
		if it.Probation || (root != nil && root.Probation) {
			budgetWarning = fmt.Sprintf("越级预算提醒：%s 处于复活试用期，建议先用 S 档验证跨路火花是否打破原死因，勿直接投入 L 档重预算", it.ID)
		} else if root != nil && root.EndToEnd == "" {
			budgetWarning = fmt.Sprintf("越级预算提醒：%s 所属路线 %s 仍为「雏形·未接端到端」，建议先过 S/M 档并明确端到端路径后再投 L 档重预算", it.ID, root.ID)
		} else if root != nil && v.SubtreeCostCounts(root.ID).Total() == 0 {
			budgetWarning = fmt.Sprintf("越级预算提醒：路线 %s 尚未跑过任何 S/M 档廉价探针就直接投入 L 档重预算", root.ID)
		}
	}

	now := time.Now().UTC()
	by := strings.TrimSpace(opts.By)
	v.Goal.TotalRuns++
	run := Run{
		Seq:       v.Goal.TotalRuns,
		By:        by,
		Summary:   summary,
		Effect:    effect,
		Cost:      cost,
		Resolved:  opts.Resolve,
		Scenes:    allRunScenes,
		Emerges:   emergedScenes,
		Fails:     failedScenes,
		Advances:  advancedMilestones,
		CreatedAt: now,
	}
	it.Runs = append(it.Runs, run)
	milestoneProgress := false
	for _, mid := range advancedMilestones {
		if m := v.Store.FindMilestone(mid); m != nil {
			m.UpdatedRun = v.Goal.TotalRuns
			if m.Stage == MilestoneOpen {
				m.Stage = MilestonePrimitive
				milestoneProgress = true
			}
			if m.ChampionID == "" {
				m.ChampionID = it.ID
				milestoneProgress = true
			}
			m.UpdatedAt = now
		}
	}
	if milestoneProgress || (it.Kind == KindRoute && opts.Resolve) {
		v.ResetStallClock()
	}
	if posText := strings.TrimSpace(opts.Positive); posText != "" {
		it.Positive = posText
	}
	if negText := strings.TrimSpace(opts.Negative); negText != "" {
		it.Negative = negText
	}

	var claimNotice string
	ownerTarget := it
	if root := v.RootRouteOf(it.ID); root != nil {
		ownerTarget = root
	}
	if by != "" {
		if ownerTarget.Owner == "" {
			claimedAt := now
			ownerTarget.Owner = by
			ownerTarget.ClaimedAt = &claimedAt
		} else if !strings.EqualFold(ownerTarget.Owner, by) {
			claimNotice = fmt.Sprintf("提示：%s 当前认领人为 %s（本次由 %s 记账已正常落盘，未变更认领人）", ownerTarget.ID, ownerTarget.Owner, by)
		}
	}

	for _, sid := range allRunScenes {
		if sc := v.Store.FindScene(sid); sc != nil && !containsID(sc.GoalIDs, v.Goal.ID) {
			sc.GoalIDs = append(sc.GoalIDs, v.Goal.ID)
			sc.UpdatedAt = now
		}
	}
	for _, sid := range emergedScenes {
		if sc := v.Store.FindScene(sid); sc != nil {
			sc.Status = SceneEmerged
			sc.VerifiedBy = it.ID
			sc.Evidence = summary
			sc.UpdatedAt = now
		}
	}
	it.LastTouchedRun = v.Goal.TotalRuns
	it.UpdatedAt = now
	if it.Status == StatusPaused || it.Status == StatusCandidate {
		it.Status = StatusActive
	}
	v.Goal.FocusID = it.ID

	if it.Kind == KindRoute && (effect != EffectInconclusive || opts.Resolve) {
		v.Goal.LastGoalMove = v.Goal.TotalRuns
	}

	triggered := false
	switch effect {
	case EffectSupport:
		it.StallCount = 0
		if it.Probation {
			it.Probation = false
			it.ApprovedBudget = 0
			it.StopIf = ""
			it.ReviewRequired = false
			it.ReviewReason = ""
			v.markSparkStatus(it, it.RevivedFrom, SparkVerified, summary)
			if opts.Resolve {
				it.Status = StatusResolved
				v.clearSubtreeOwnership(it.ID)
			}
		} else if opts.Resolve {
			it.Status = StatusResolved
			v.clearSubtreeOwnership(it.ID)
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
		} else if it.StallCount >= v.Goal.Config.MaxStall {
			it.ReviewRequired = true
			it.ReviewReason = fmt.Sprintf("连续 %d 次实验无正向推进（阈值 %d）", it.StallCount, v.Goal.Config.MaxStall)
			triggered = true
		}
	}

	if root, used, capRuns, capped := v.RouteCapExceeded(it.ID); capped {
		if !it.ReviewRequired {
			it.ReviewRequired = true
			if v.IsWild() {
				it.ReviewReason = fmt.Sprintf("WILD 闪电试错已达上限（%d/%d 轮）：活且有奇异信号请 freeze 收进奇异标本库，否则立刻 abandon 换更疯的新物种或做 --hybrid 杂交", used, capRuns)
			} else {
				it.ReviewReason = fmt.Sprintf("路线 %s 已达 0->1 探索预算硬上限（%d/%d 轮），禁止继续雕花与自批 continue，请 freeze 封存为基线或切换新架构路线", root.ID, used, capRuns)
			}
		}
		triggered = true
	}

	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return &LogResult{
		Item:               it,
		Run:                run,
		TriggeredReview:    triggered,
		BudgetWarning:      budgetWarning,
		ClaimNotice:        claimNotice,
		EmergedScenes:      emergedScenes,
		FailedScenes:       failedScenes,
		AdvancedMilestones: advancedMilestones,
	}, nil
}

func (v *GoalView) TagItem(itemID, rawTag, why string) (*Item, error) {
	it := v.FindItem(itemID)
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
	now := time.Now().UTC()
	it.UpdatedAt = now
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return it, nil
}

type DecideOptions struct {
	ItemID   string
	Action   string
	TargetID string
	FromID   string
	EvictID  string
	Budget   int
	StopIf   string
	Reason   string
	Lesson   string
	Positive string
	Negative string
	By       string
}

func (v *GoalView) Decide(opts DecideOptions) (*Decision, error) {
	it := v.FindItem(opts.ItemID)
	if it == nil {
		return nil, fmt.Errorf("未找到路线或矛盾 %q", opts.ItemID)
	}
	action := normalizeDecisionAction(opts.Action)
	reason := strings.TrimSpace(opts.Reason)
	lesson := strings.TrimSpace(opts.Lesson)
	posText := strings.TrimSpace(opts.Positive)
	negText := strings.TrimSpace(opts.Negative)
	if action == DecisionAbandon || action == DecisionFreeze {
		if lesson == "" {
			var parts []string
			if posText != "" {
				parts = append(parts, "正向: "+posText)
			}
			if negText != "" {
				parts = append(parts, "反向/短板: "+negText)
			}
			if len(parts) > 0 {
				lesson = strings.Join(parts, "；")
			}
		}
		if lesson == "" {
			lesson = reason
		}
		if lesson == "" {
			if action == DecisionFreeze {
				return nil, fmt.Errorf("封存路线为赛马基线/奇异标本必须通过 --lesson（或 --pos / --neg）写明实测战绩与短板天花板")
			}
			return nil, fmt.Errorf("排除路线/放弃攻关必须通过 --lesson（或 --neg）写明死因教训（避免日后重复踩坑）")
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
		if v.IsEffectivelyClosed(it.ID) {
			return nil, fmt.Errorf("%s 已排除或封存为基线，不能选择 continue", it.ID)
		}
		if root, used, capRuns, capped := v.RouteCapExceeded(it.ID); capped {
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
		v.Goal.FocusID = it.ID

	case DecisionSwitch:
		target := v.FindItem(opts.TargetID)
		if target == nil {
			return nil, fmt.Errorf("switch 必须通过 --to 指定本目标下有效的目标路线或矛盾 ID")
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
		by := strings.TrimSpace(opts.By)
		if by == "" || strings.EqualFold(it.Owner, by) {
			it.Owner = ""
			it.ClaimedAt = nil
			it.ClaimNote = ""
		}
		if target.Status == StatusPaused || target.Status == StatusCandidate {
			target.Status = StatusActive
		}
		if by != "" && target.Owner == "" {
			nowClaim := time.Now().UTC()
			target.Owner = by
			target.ClaimedAt = &nowClaim
		}
		v.Goal.FocusID = target.ID

	case DecisionBacktrack:
		target := v.FindItem(opts.TargetID)
		if target == nil {
			return nil, fmt.Errorf("backtrack 必须通过 --to 指定有效的上层路线或矛盾 ID")
		}
		if !v.IsAncestor(target.ID, it.ID) {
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
		v.Goal.FocusID = target.ID

	case DecisionFreeze:
		if it.Kind != KindRoute {
			return nil, fmt.Errorf("freeze 仅用于封存整条技术路线 (R#) 为赛马基线；放弃局部矛盾请用 abandon")
		}
		if it.Status == StatusAbandoned || it.Status == StatusBaseline {
			return nil, fmt.Errorf("%s 当前状态为 %s，无需再次 freeze", it.ID, it.Status)
		}
		// Enforce finite ecological niche (carrying capacity) on baseline specimens.
		baselines := v.ActiveBaselines()
		capVal := v.EffectiveMaxBaselines()
		evictedChampion := false
		if capVal > 0 && len(baselines) >= capVal {
			evictRef := strings.TrimSpace(opts.EvictID)
			if evictRef == "" {
				ids := make([]string, 0, len(baselines))
				for _, b := range baselines {
					ids = append(ids, b.ID)
				}
				if len(ids) > 6 {
					ids = append(ids[:6], fmt.Sprintf("...共%d个", len(baselines)))
				}
				return nil, &GateError{
					Code:    "BASELINE_CAP_REACHED",
					ItemID:  it.ID,
					Message: fmt.Sprintf("生态位守恒拦截：当前活标本/基线已达上限 %d/%d（%s），禁止无代价无限冻存", len(baselines), capVal, strings.Join(ids, ", ")),
					Hint:    fmt.Sprintf("请横向对比后指定被淘汰旧标本：expnote decide %s freeze --evict <旧R#> --lesson \"胜过旧标本的依据\"；若打不赢现有标本请直接 abandon", it.ID),
				}
			}
			victim := v.FindItem(evictRef)
			if victim == nil || victim.Kind != KindRoute || victim.Status != StatusBaseline {
				return nil, fmt.Errorf("--evict 必须指定本目标下处于 baseline 状态的旧标本路线 ID（收到 %q）", evictRef)
			}
			if victim.ID == it.ID {
				return nil, fmt.Errorf("--evict 不能指向正在封存的路线自身 %s", it.ID)
			}
			evictedChampion = v.isMilestoneChampion(victim.ID)
			victim.Status = StatusAbandoned
			victim.EvictedBy = it.ID
			evictNote := fmt.Sprintf("[被 %s 生态位淘汰换代] %s", it.ID, lesson)
			if strings.TrimSpace(victim.Lesson) != "" {
				victim.Lesson = victim.Lesson + " | " + evictNote
			} else {
				victim.Lesson = evictNote
			}
			victim.UpdatedAt = time.Now().UTC()
			targetID = victim.ID
		} else if evictRef := strings.TrimSpace(opts.EvictID); evictRef != "" {
			victim := v.FindItem(evictRef)
			if victim == nil || victim.Kind != KindRoute || victim.Status != StatusBaseline {
				return nil, fmt.Errorf("--evict 必须指定本目标下处于 baseline 状态的旧标本路线 ID（收到 %q）", evictRef)
			}
			if victim.ID == it.ID {
				return nil, fmt.Errorf("--evict 不能指向正在封存的路线自身 %s", it.ID)
			}
			evictedChampion = v.isMilestoneChampion(victim.ID)
			victim.Status = StatusAbandoned
			victim.EvictedBy = it.ID
			evictNote := fmt.Sprintf("[被 %s 生态位淘汰换代] %s", it.ID, lesson)
			if strings.TrimSpace(victim.Lesson) != "" {
				victim.Lesson = victim.Lesson + " | " + evictNote
			} else {
				victim.Lesson = evictNote
			}
			victim.UpdatedAt = time.Now().UTC()
			targetID = victim.ID
		}
		it.Status = StatusBaseline
		it.Lesson = lesson
		if posText != "" {
			it.Positive = posText
		}
		if negText != "" {
			it.Negative = negText
		}
		it.Probation = false
		it.ReviewRequired = false
		it.ReviewReason = ""
		it.ApprovedBudget = 0
		it.StopIf = ""
		v.clearSubtreeOwnership(it.ID)
		if v.Goal.FocusID == it.ID || v.IsAncestor(it.ID, v.Goal.FocusID) {
			v.Goal.FocusID = ""
		}
		if evictedChampion {
			v.ResetStallClock()
		} else {
			v.BumpStallClock(fmt.Sprintf("封存 %s（未替换支柱 Champion）", it.ID))
		}

	case DecisionAbandon:
		if it.RevivedFrom != "" {
			v.markSparkStatus(it, it.RevivedFrom, SparkDisproved, lesson)
		}
		wasRoute := it.Kind == KindRoute && it.Status != StatusAbandoned
		it.Status = StatusAbandoned
		it.Lesson = lesson
		if posText != "" {
			it.Positive = posText
		}
		if negText != "" {
			it.Negative = negText
		} else if it.Negative == "" {
			it.Negative = lesson
		}
		it.Probation = false
		it.ReviewRequired = false
		it.ReviewReason = ""
		it.ApprovedBudget = 0
		it.StopIf = ""
		v.clearSubtreeOwnership(it.ID)
		if v.Goal.FocusID == it.ID || v.IsAncestor(it.ID, v.Goal.FocusID) {
			v.Goal.FocusID = ""
			parent := v.FindItem(it.ParentID)
			for parent != nil {
				if parent.Status != StatusAbandoned {
					v.Goal.FocusID = parent.ID
					break
				}
				parent = v.FindItem(parent.ParentID)
			}
		}
		if wasRoute {
			v.BumpStallClock(fmt.Sprintf("淘汰路线 %s", it.ID))
		}

	case DecisionRevive:
		if it.Status != StatusAbandoned && it.Status != StatusBaseline {
			return nil, fmt.Errorf("%s 当前状态为 %s，只有已排除或已封存基线的路线/节点需要 revive", it.ID, it.Status)
		}
		if it.ParentID != "" && v.IsEffectivelyAbandoned(it.ParentID) {
			return nil, fmt.Errorf("%s 所属上层路线 %s 仍处于已排除状态，请先复活上层路线", it.ID, it.ParentID)
		}
		// Allow cross-goal revive evidence too!
		src := v.Store.FindItem(opts.FromID)
		if src == nil {
			return nil, fmt.Errorf("revive 必须通过 --from 指定提供新证据的来源节点 ID（禁止无新证据原地复活）")
		}
		if src.ID == it.ID || v.IsAncestor(it.ID, src.ID) {
			return nil, fmt.Errorf("不能用 %s 自身或下属节点作为复活证据来源", src.ID)
		}
		if disproved, ok := v.hasDisprovedSpark(it, src.ID); ok {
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
		v.Goal.FocusID = it.ID

	default:
		return nil, fmt.Errorf("无效决策动作 %q，可选值: continue | switch | backtrack | freeze | abandon | revive", opts.Action)
	}

	now := time.Now().UTC()
	it.UpdatedAt = now
	dec := &Decision{
		Seq:       len(v.Goal.Decisions) + 1,
		By:        strings.TrimSpace(opts.By),
		ItemID:    it.ID,
		Action:    action,
		TargetID:  targetID,
		Budget:    budget,
		StopIf:    stopIf,
		Reason:    reason,
		CreatedAt: now,
	}
	v.Goal.Decisions = append(v.Goal.Decisions, dec)
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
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
	case "resume", "unlock":
		return DecisionResume
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// Alerts inspects this goal and returns active structural warnings.
func (v *GoalView) Alerts() []Alert {
	var alerts []Alert
	hasSevere := false

	if v.Goal.PhaseLocked {
		hasSevere = true
		reason := strings.TrimSpace(v.Goal.PhaseLockReason)
		if reason == "" {
			reason = fmt.Sprintf("停滞熵时钟 %d/%d", v.Goal.StallClock, v.EffectiveMaxStallClock())
		}
		alerts = append(alerts, Alert{
			Code:    "PHASE_LOCKED",
			ItemID:  v.Goal.ID,
			Message: fmt.Sprintf("强制相变锁死（%s）：禁止继续原地试错或离线拆因；请 ① expnote audit 破除物理大前提、② expnote mode normal 切档收敛，或 ③ 立即停车交人类拍板（人工改前提后 expnote decide %s resume --reason \"...\"）", reason, v.Goal.ID),
		})
	}

	if baselines := v.ActiveBaselines(); len(baselines) > v.EffectiveMaxBaselines() {
		alerts = append(alerts, Alert{
			Code:    "BASELINE_OVERCAPACITY",
			ItemID:  v.Goal.ID,
			Message: fmt.Sprintf("生态位超载：当前保留了 %d 个封存基线/标本（上限 %d），后续 freeze 必须 --evict <旧R#> 淘汰换代（或批量 abandon 历史弱标本）", len(baselines), v.EffectiveMaxBaselines()),
		})
	}

	if exhausted := v.ExhaustedBasins(); len(exhausted) > 0 {
		names := make([]string, 0, len(exhausted))
		for _, ef := range exhausted {
			names = append(names, ef.Family)
		}
		alerts = append(alerts, Alert{
			Code:    "FAMILY_EXHAUSTED",
			ItemID:  v.Goal.ID,
			Message: fmt.Sprintf("已枯竭排斥盆地（%d）：%s——立新路线须切换不同 --family，或先经 expnote audit 抽不变件后再 --breaks 破框", len(names), strings.Join(names, ", ")),
		})
	}

	for _, it := range v.Items() {
		if v.IsEffectivelyClosed(it.ID) {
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

	for _, r := range v.Routes() {
		if r.Status == StatusAbandoned || r.Status == StatusBaseline || r.Status == StatusResolved {
			continue
		}
		if _, used, capRuns, capped := v.RouteCapExceeded(r.ID); capped {
			hasSevere = true
			msg := fmt.Sprintf("路线 %s 已达 0->1 探索上限 %d/%d 轮且未通过无卡顿 M/L 突破，禁止继续雕花与 continue，请 freeze 封存为赛马基线或 abandon 换架构", r.ID, used, capRuns)
			if v.IsWild() {
				msg = fmt.Sprintf("新物种 %s 已达 WILD 闪电试错上限 %d/%d 轮，请立即 freeze 收进奇异标本库或 abandon 换更疯的新物种/杂交", r.ID, used, capRuns)
			}
			alerts = append(alerts, Alert{
				Code:    "ROUTE_CAP_REACHED",
				ItemID:  r.ID,
				Message: msg,
			})
		}
	}

	if closed, needed := v.ParadigmShiftNeeded(); needed {
		hasSevere = true
		ids := make([]string, 0, len(closed))
		for _, r := range closed {
			ids = append(ids, r.ID)
		}
		if audit := v.LatestCoveringAudit(closed); audit == nil {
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

	// Scan all live active items for depth limit instead of only a single FocusID.
	reportedDepthRoutes := make(map[string]bool)
	for _, it := range v.Items() {
		if v.IsEffectivelyClosed(it.ID) || it.Status != StatusActive {
			continue
		}
		depth := v.UnresolvedFlawDepth(it.ID)
		if depth >= v.Goal.Config.MaxDepth {
			route := v.RootRouteOf(it.ID)
			routeID := it.ID
			if route != nil {
				routeID = route.ID
			}
			if reportedDepthRoutes[routeID] {
				continue
			}
			reportedDepthRoutes[routeID] = true
			hasSevere = true
			alerts = append(alerts, Alert{
				Code:    "DEPTH_LIMIT",
				ItemID:  it.ID,
				Message: fmt.Sprintf("路线 %s 的未解决矛盾深度已达上限 %d/%d（节点 %s），禁止继续打下层补丁，请判断该矛盾能否收口或换路线", routeID, depth, v.Goal.Config.MaxDepth, it.ID),
			})
		}
	}

	if specimensSince, convCap, convTriggered := v.WildConvergenceStatus(); convTriggered {
		hasSevere = true
		alerts = append(alerts, Alert{
			Code:    "CONVERGENCE_REQUIRED",
			ItemID:  v.Goal.ID,
			Message: fmt.Sprintf("WILD 收敛熔断：自上次推进北极星支柱以来已积累 %d/%d 个奇异标本，禁止无限横向组合——请筛选 Top 3 标本上真考场对决并用 expnote milestone M# 更新支柱进度，或 expnote mode normal 切回严审打榜", specimensSince, convCap),
		})
	}

	if v.Goal.TotalRuns > 0 {
		sinceGoal := v.Goal.TotalRuns - v.Goal.LastGoalMove
		if sinceGoal >= v.Goal.Config.MaxStall*2 {
			alerts = append(alerts, Alert{
				Code:    "GOAL_DRIFT",
				ItemID:  v.Goal.FocusID,
				Message: fmt.Sprintf("已连续 %d 轮实验未在路线端到端层更新主目标证据，请核对当前局部攻关是否仍服务总目标", sinceGoal),
			})
		}
	}

	for _, it := range v.Items() {
		if v.IsEffectivelyClosed(it.ID) || it.Status == StatusResolved {
			continue
		}
		if it.Tag != TagPotential {
			continue
		}
		// Skip routes that are currently actively claimed/running.
		if it.Status == StatusActive && (it.Owner != "" || it.ID == v.Goal.FocusID) {
			continue
		}
		idle := v.Goal.TotalRuns - it.LastTouchedRun
		if idle >= v.Goal.Config.StalePotential || (hasSevere && idle >= 1) {
			alerts = append(alerts, Alert{
				Code:    "STALE_POTENTIAL",
				ItemID:  it.ID,
				Message: fmt.Sprintf("高潜力方向 %s「%s」已搁置 %d 轮（理由：%s）", it.ID, it.Title, idle, it.TagWhy),
			})
		}
	}

	return alerts
}

// HasSevereAlert reports whether any severe guardrail alert is active on this goal.
func (v *GoalView) HasSevereAlert() bool {
	for _, a := range v.Alerts() {
		switch a.Code {
		case "PHASE_LOCKED", "REVIEW_REQUIRED", "DEPTH_LIMIT", "ROUTE_CAP_REACHED", "PREMISE_AUDIT_REQUIRED", "PARADIGM_SHIFT_REQUIRED", "CONVERGENCE_REQUIRED":
			return true
		}
	}
	return false
}
