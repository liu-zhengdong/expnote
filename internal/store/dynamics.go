package store

import (
	"fmt"
	"strings"
	"time"
)

// NormalizeFamily canonicalizes a mechanism family / basin coordinate string.
func NormalizeFamily(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	var b strings.Builder
	prevSep := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r >= 0x4e00:
			b.WriteRune(r)
			prevSep = false
		case r == '-' || r == '_' || r == '/' || r == ' ' || r == '\t':
			if b.Len() > 0 && !prevSep {
				b.WriteByte('-')
				prevSep = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// EffectiveMaxBaselines returns the carrying capacity for active baseline specimens.
func (v *GoalView) EffectiveMaxBaselines() int {
	if v.IsWild() {
		if v.Goal.Config.WildMaxBaselines > 0 {
			return v.Goal.Config.WildMaxBaselines
		}
		return DefaultWildMaxBaselines
	}
	if v.Goal.Config.MaxBaselines > 0 {
		return v.Goal.Config.MaxBaselines
	}
	return DefaultMaxBaselines
}

// ActiveBaselines returns all currently frozen baseline routes in this goal.
func (v *GoalView) ActiveBaselines() []*Item {
	var out []*Item
	for _, r := range v.Routes() {
		if r.Status == StatusBaseline {
			out = append(out, r)
		}
	}
	return out
}

// EffectiveMaxFamilyRoutes returns how many consecutive non-breakthrough closed routes
// in the same mechanism family trigger automatic basin exhaustion.
func (v *GoalView) EffectiveMaxFamilyRoutes() int {
	if v.IsWild() {
		if v.Goal.Config.WildMaxFamilyRoutes > 0 {
			return v.Goal.Config.WildMaxFamilyRoutes
		}
		return DefaultWildMaxFamilyRoutes
	}
	if v.Goal.Config.MaxFamilyRoutes > 0 {
		return v.Goal.Config.MaxFamilyRoutes
	}
	return DefaultMaxFamilyRoutes
}

// EffectiveMaxStallClock returns the stall entropy threshold that triggers PHASE_LOCKED.
func (v *GoalView) EffectiveMaxStallClock() int {
	if v.Goal.Config.MaxStallClock > 0 {
		return v.Goal.Config.MaxStallClock
	}
	return DefaultMaxStallClock
}

// ResetStallClock clears the stall entropy clock and unlocks PHASE_LOCKED after genuine progress
// or a sanctioned phase transition (milestone advance, champion eviction, premise audit, mode switch, human resume).
func (v *GoalView) ResetStallClock() {
	v.Goal.StallClock = 0
	v.Goal.PhaseLocked = false
	v.Goal.PhaseLockReason = ""
}

// BumpStallClock increments the stall entropy clock on non-progress dissipation (route close without
// champion win, offline diagnostic log, or baseline postmortem). Returns true if PHASE_LOCKED triggered.
func (v *GoalView) BumpStallClock(reason string) bool {
	v.Goal.StallClock++
	capVal := v.EffectiveMaxStallClock()
	if capVal > 0 && v.Goal.StallClock >= capVal {
		v.Goal.PhaseLocked = true
		if strings.TrimSpace(reason) != "" {
			v.Goal.PhaseLockReason = fmt.Sprintf("连续 %d/%d 步无支柱推进或守擂换代（最近：%s）", v.Goal.StallClock, capVal, strings.TrimSpace(reason))
		} else {
			v.Goal.PhaseLockReason = fmt.Sprintf("连续 %d/%d 步无支柱推进或守擂换代", v.Goal.StallClock, capVal)
		}
		return true
	}
	return false
}

// checkPhaseLockGate rejects new active exploration or offline diagnostics while PHASE_LOCKED.
func (v *GoalView) checkPhaseLockGate() error {
	if !v.Goal.PhaseLocked {
		return nil
	}
	reason := strings.TrimSpace(v.Goal.PhaseLockReason)
	if reason == "" {
		reason = fmt.Sprintf("停滞熵时钟已满 %d/%d，未产生实质位移", v.Goal.StallClock, v.EffectiveMaxStallClock())
	}
	return &GateError{
		Code:    "PHASE_LOCKED",
		ItemID:  v.Goal.ID,
		Message: fmt.Sprintf("强制相变锁死（PHASE_LOCKED）：%s——禁止继续原地试错或离线拆因空转", reason),
		Hint: "仅开放三条合法出口：\n" +
			"  1) 物理破前提：expnote audit --invariants \"共同未动前提\" --bottleneck \"共同痛点\" --by codex\n" +
			"  2) 切档收敛：expnote mode normal\n" +
			"  3) 立即停车交人类拍板（人工改前提后执行 expnote decide " + v.Goal.ID + " resume --reason \"新前提\" --by human 解锁）",
	}
}

// UnlockGoal explicitly releases PHASE_LOCKED after human premise review or deliberate reset.
func (v *GoalView) UnlockGoal(by, reason string) (*Decision, error) {
	if err := RequireHuman(v.Goal.ID, fmt.Sprintf("解除 %s 相变锁死 (resume)", v.Goal.ID), by); err != nil {
		return nil, err
	}
	r := strings.TrimSpace(reason)
	if r == "" {
		return nil, fmt.Errorf("解除相变锁死 (resume) 必须通过 --reason 写明人类拍板或调整后的前提")
	}
	now := time.Now().UTC()
	v.ResetStallClock()
	dec := &Decision{
		Seq:       len(v.Goal.Decisions) + 1,
		By:        strings.TrimSpace(by),
		ItemID:    v.Goal.ID,
		Action:    DecisionResume,
		Reason:    r,
		CreatedAt: now,
	}
	v.Goal.Decisions = append(v.Goal.Decisions, dec)
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return dec, nil
}

// MarkFamilyExhausted explicitly marks a mechanism family basin as exhausted (repulsive lock).
func (v *GoalView) MarkFamilyExhausted(rawFamily, reason, by string, routes []string) {
	fam := NormalizeFamily(rawFamily)
	if fam == "" {
		return
	}
	now := time.Now().UTC()
	for i := range v.Goal.ExhaustedFamilies {
		if v.Goal.ExhaustedFamilies[i].Family == fam {
			if strings.TrimSpace(reason) != "" {
				v.Goal.ExhaustedFamilies[i].Reason = strings.TrimSpace(reason)
			}
			if strings.TrimSpace(by) != "" {
				v.Goal.ExhaustedFamilies[i].By = strings.TrimSpace(by)
			}
			for _, rid := range routes {
				if !containsID(v.Goal.ExhaustedFamilies[i].Routes, rid) {
					v.Goal.ExhaustedFamilies[i].Routes = append(v.Goal.ExhaustedFamilies[i].Routes, rid)
				}
			}
			v.Goal.ExhaustedFamilies[i].CreatedAt = now
			return
		}
	}
	v.Goal.ExhaustedFamilies = append(v.Goal.ExhaustedFamilies, ExhaustedFamily{
		Family:    fam,
		Reason:    strings.TrimSpace(reason),
		By:        strings.TrimSpace(by),
		Routes:    append([]string{}, routes...),
		CreatedAt: now,
	})
}

// latestAuditTimeCovering returns the CreatedAt of the latest PremiseAudit that covers
// all given route IDs (or zero time if none).
func (v *GoalView) latestAuditTimeCovering(routeIDs []string) time.Time {
	if len(v.Goal.PremiseAudits) == 0 {
		return time.Time{}
	}
	last := v.Goal.PremiseAudits[len(v.Goal.PremiseAudits)-1]
	if len(routeIDs) == 0 {
		return last.CreatedAt
	}
	covered := make(map[string]bool, len(last.Routes))
	for _, id := range last.Routes {
		covered[strings.ToUpper(strings.TrimSpace(id))] = true
	}
	for _, id := range routeIDs {
		if !covered[strings.ToUpper(strings.TrimSpace(id))] {
			return time.Time{}
		}
	}
	return last.CreatedAt
}

// isMilestoneChampion reports whether routeID is currently Champion of any Milestone in this goal.
func (v *GoalView) isMilestoneChampion(routeID string) bool {
	for _, m := range v.Store.MilestonesForGoal(v.Goal.ID) {
		if strings.EqualFold(m.ChampionID, routeID) {
			return true
		}
	}
	return false
}

// FamilyExhaustion reports whether a mechanism family basin is currently in repulsive exhaustion lock.
// A basin is exhausted if:
//  1. It was explicitly killed/exhausted (and no newer PremiseAudit covers its routes), OR
//  2. It has accumulated >= EffectiveMaxFamilyRoutes consecutive closed non-breakthrough routes
//     since the last covering PremiseAudit or breakthrough within that family.
func (v *GoalView) FamilyExhaustion(rawFamily string) (exhausted bool, routes []string, reason string) {
	fam := NormalizeFamily(rawFamily)
	if fam == "" {
		return false, nil, ""
	}
	// Collect closed non-champion routes in this family since last breakthrough/break in this family.
	var closedIDs []string
	for _, r := range v.Routes() {
		if NormalizeFamily(r.Family) != fam {
			continue
		}
		if r.Status == StatusResolved || v.isMilestoneChampion(r.ID) {
			closedIDs = nil
			continue
		}
		if strings.TrimSpace(r.Breaks) != "" && r.Status == StatusActive {
			closedIDs = nil
			continue
		}
		if r.Status == StatusBaseline || r.Status == StatusAbandoned {
			closedIDs = append(closedIDs, r.ID)
		}
	}

	// Check explicit exhaustion record (e.g. skeptic --kill).
	for _, ef := range v.Goal.ExhaustedFamilies {
		if ef.Family != fam {
			continue
		}
		auditAt := v.latestAuditTimeCovering(ef.Routes)
		if auditAt.IsZero() || !auditAt.After(ef.CreatedAt) {
			merged := append([]string{}, ef.Routes...)
			for _, id := range closedIDs {
				if !containsID(merged, id) {
					merged = append(merged, id)
				}
			}
			why := ef.Reason
			if why == "" {
				why = "被独立审校判死 (kill)"
			}
			return true, merged, why
		}
	}

	capVal := v.EffectiveMaxFamilyRoutes()
	if capVal > 0 && len(closedIDs) >= capVal {
		// If a PremiseAudit already covers all these routes, a new route WITH --breaks may re-enter.
		if v.latestAuditTimeCovering(closedIDs).IsZero() {
			return true, closedIDs, fmt.Sprintf("同机制盆地已连续 %d/%d 条路线未破局（%s）", len(closedIDs), capVal, strings.Join(closedIDs, ", "))
		}
	}
	return false, closedIDs, ""
}

// ExhaustedBasins summarizes all mechanism families currently in repulsive lock for this goal.
func (v *GoalView) ExhaustedBasins() []ExhaustedFamily {
	seen := make(map[string]bool)
	var out []ExhaustedFamily
	check := func(fam string) {
		fam = NormalizeFamily(fam)
		if fam == "" || seen[fam] {
			return
		}
		seen[fam] = true
		if ex, rids, why := v.FamilyExhaustion(fam); ex {
			out = append(out, ExhaustedFamily{
				Family: fam,
				Routes: rids,
				Reason: why,
			})
		}
	}
	for _, ef := range v.Goal.ExhaustedFamilies {
		check(ef.Family)
	}
	for _, r := range v.Routes() {
		check(r.Family)
	}
	return out
}

// checkFamilyRepulsionGate blocks launching a route in an exhausted mechanism family
// unless a covering PremiseAudit exists AND the caller declares a physical --breaks.
func (v *GoalView) checkFamilyRepulsionGate(rawFamily, breaks string) error {
	fam := NormalizeFamily(rawFamily)
	if fam == "" {
		return nil
	}
	ex, rids, why := v.FamilyExhaustion(fam)
	if !ex {
		return nil
	}
	// If explicitly exhausted, require switching family (or fresh audit + --breaks after exhaustion).
	if strings.TrimSpace(breaks) != "" && !v.latestAuditTimeCovering(rids).IsZero() {
		return nil
	}
	return &GateError{
		Code:    "FAMILY_EXHAUSTED",
		ItemID:  v.Goal.ID,
		Message: fmt.Sprintf("机制盆地排斥拦截（FAMILY_EXHAUSTED）：盆地 [%s] 已枯竭锁定（%s）——禁止在同一架构骨架上换皮续命", fam, why),
		Hint:    "请切换本质不同的机制盆地（换一个全新的 --family），或先由冷面审校执行 expnote audit 抽出该盆地物理共享不变件后再用 --breaks 破框",
	}
}

type OfflineLogResult struct {
	Log         OfflineLog
	PhaseLocked bool
}

// LogOffline records a goal-level offline diagnostic / pre-audit step directly under the Goal
// so off-route analysis stays on-book and advances the stall entropy clock.
func (v *GoalView) LogOffline(summary, rawCost, by string) (*OfflineLogResult, error) {
	if err := v.checkPhaseLockGate(); err != nil {
		return nil, err
	}
	s := strings.TrimSpace(summary)
	if s == "" {
		return nil, fmt.Errorf("离线诊断记录内容不能为空")
	}
	cost, err := NormalizeCost(rawCost)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	v.Goal.TotalRuns++
	entry := OfflineLog{
		Seq:       v.Goal.TotalRuns,
		By:        strings.TrimSpace(by),
		Cost:      cost,
		Summary:   s,
		CreatedAt: now,
	}
	v.Goal.OfflineLogs = append(v.Goal.OfflineLogs, entry)
	locked := v.BumpStallClock("目标级离线诊断/预审")
	v.Goal.UpdatedAt = now
	v.Store.UpdatedAt = now
	return &OfflineLogResult{
		Log:         entry,
		PhaseLocked: locked,
	}, nil
}
