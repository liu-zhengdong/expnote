package store

import (
	"fmt"
	"strings"
	"time"
)

// NormalizeVerdict normalizes independent peer verification verdicts.
func NormalizeVerdict(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pass", "ok", "verified", "confirm", "confirmed":
		return VerdictPass, nil
	case "challenge", "fail", "refute", "reject", "dispute":
		return VerdictChallenge, nil
	default:
		return "", fmt.Errorf("无效复核结论 %q，可选值: pass | challenge", raw)
	}
}

// NormalizeVerifyAction normalizes challenge damping actions (fix | kill).
func NormalizeVerifyAction(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "fix", "patch":
		return VerifyActionFix, nil
	case "kill", "terminate", "dead", "exhaust":
		return VerifyActionKill, nil
	default:
		return "", fmt.Errorf("无效审校处置动作 %q，可选值: fix | kill", raw)
	}
}

type VerifyOptions struct {
	TargetID     string
	By           string
	Verdict      string
	Action       string // For challenge: "fix" (default) | "kill"
	Family       string // Optional skeptic override of mechanism family
	SameFamilyOf string // Optional route ID to coalesce family with (anti-rebranding)
	Evidence     string
	Note         string
}

type VerifyResult struct {
	TargetKind      string // "route" | "flaw" | "delta" | "milestone"
	TargetID        string
	TargetTitle     string
	GoalID          string
	AssignedFamily  string
	ExhaustedFamily string
	PhaseLocked     bool
	Verification    Verification
}

// VerifyTarget records an independent peer verification (pass) or counterexample challenge
// on a Route, Flaw, Delta, or Milestone.
//   - Self-passing one's own work is blocked with SELF_VERIFY_BLOCKED.
//   - Frozen baseline specimens allow at most MaxBaselinePostmortems (1) offline challenge
//     to cut Architect x Skeptic postmortem limit cycles (POSTMORTEM_CAP_REACHED).
//   - A challenge may reclassify the route's mechanism family (--family / --same-family)
//     and with --action kill immediately exhaust that family basin and raise ReviewRequired.
func (st *Store) VerifyTarget(opts VerifyOptions) (*VerifyResult, error) {
	by := strings.TrimSpace(opts.By)
	if by == "" {
		return nil, fmt.Errorf("独立复核必须指定复核者（传 --by <名称> 或设置环境变量 EXPNOTE_ACTOR）")
	}
	verdict, err := NormalizeVerdict(opts.Verdict)
	if err != nil {
		return nil, err
	}
	action := ""
	if verdict == VerdictChallenge {
		action, err = NormalizeVerifyAction(opts.Action)
		if err != nil {
			return nil, err
		}
	}
	ev := strings.TrimSpace(opts.Evidence)
	note := strings.TrimSpace(opts.Note)
	if ev == "" && note == "" {
		return nil, fmt.Errorf("独立复核 (--verdict %s) 须提供 --evidence 或 --note 说明核验依据", verdict)
	}

	now := time.Now().UTC()
	ver := Verification{
		By:        by,
		Verdict:   verdict,
		Action:    action,
		Evidence:  ev,
		Note:      note,
		CreatedAt: now,
	}

	target := strings.TrimSpace(opts.TargetID)
	if it := st.FindItem(target); it != nil {
		if verdict == VerdictPass {
			if err := checkIndependentAuthor(it.ID, by, itemAuthor(it)); err != nil {
				return nil, err
			}
		}
		if len(it.Runs) > 0 {
			ver.RunSeq = it.Runs[len(it.Runs)-1].Seq
		}
		var assignedFam, exhaustedFam string
		phaseLocked := false
		if verdict == VerdictChallenge {
			// Enforce baseline postmortem damping cap (at most 1 offline challenge on a frozen baseline).
			if it.Kind == KindRoute && it.Status == StatusBaseline {
				existing := countChallenges(it.Verifications)
				if existing >= MaxBaselinePostmortems {
					return nil, &GateError{
						Code:    "POSTMORTEM_CAP_REACHED",
						ItemID:  it.ID,
						Message: fmt.Sprintf("审校阻尼拦截：已封存标本 %s 的离线尸检已达上限 %d/%d 轮，禁止继续多轮离线拆因拉锯", it.ID, existing, MaxBaselinePostmortems),
						Hint:    "请将共享物理瓶颈沉淀为一次 expnote audit --invariants \"...\" --bottleneck \"...\" --by codex，然后跳出盆地或停机交由人类拍板",
					}
				}
			}

			// Optional skeptic family reclassification (blocks renaming the same skeleton to bypass basin exhaustion).
			if fam, err := st.resolveVerifyFamily(it, opts.Family, opts.SameFamilyOf); err != nil {
				return nil, err
			} else if fam != "" {
				it.Family = fam
				assignedFam = fam
				ver.AssignedFamily = fam
			}

			if g := st.FindGoal(it.GoalID); g != nil {
				v := st.ViewForGoal(g)
				// Kill action immediately triggers review on live items and exhausts the family basin.
				if action == VerifyActionKill {
					if !v.IsEffectivelyClosed(it.ID) {
						it.ReviewRequired = true
						it.ReviewReason = fmt.Sprintf("独立审校判死 (kill by %s)：%s，请立即 abandon 换盆地或 freeze --evict 换代", by, firstNonEmpty(note, ev))
					}
					root := v.RootRouteOf(it.ID)
					if root != nil && root.Family != "" {
						v.MarkFamilyExhausted(root.Family, firstNonEmpty(note, ev), by, []string{root.ID})
						exhaustedFam = root.Family
					}
				}
				// Offline postmortem on a frozen baseline consumes stall entropy clock.
				if it.Kind == KindRoute && it.Status == StatusBaseline {
					phaseLocked = v.BumpStallClock(fmt.Sprintf("已封存标本 %s 离线尸检 (by %s)", it.ID, by))
				}
			}
		}

		it.Verifications = append(it.Verifications, ver)
		it.UpdatedAt = now
		st.UpdatedAt = now
		return &VerifyResult{
			TargetKind:      it.Kind,
			TargetID:        it.ID,
			TargetTitle:     it.Title,
			GoalID:          it.GoalID,
			AssignedFamily:  assignedFam,
			ExhaustedFamily: exhaustedFam,
			PhaseLocked:     phaseLocked,
			Verification:    ver,
		}, nil
	}
	if d := st.FindDelta(target); d != nil {
		if verdict == VerdictPass && d.FromID != "" {
			if src := st.FindItem(d.FromID); src != nil {
				if err := checkIndependentAuthor(d.ID, by, itemAuthor(src)); err != nil {
					return nil, err
				}
			}
		}
		d.Verifications = append(d.Verifications, ver)
		d.UpdatedAt = now
		st.UpdatedAt = now
		return &VerifyResult{
			TargetKind:   "delta",
			TargetID:     d.ID,
			TargetTitle:  d.Title,
			GoalID:       d.SourceGoalID,
			Verification: ver,
		}, nil
	}
	if m := st.FindMilestone(target); m != nil {
		if verdict == VerdictPass && m.ChampionID != "" {
			if champ := st.FindItem(m.ChampionID); champ != nil {
				if err := checkIndependentAuthor(m.ID, by, itemAuthor(champ)); err != nil {
					return nil, err
				}
			}
		}
		m.Verifications = append(m.Verifications, ver)
		m.UpdatedAt = now
		st.UpdatedAt = now
		return &VerifyResult{
			TargetKind:   "milestone",
			TargetID:     m.ID,
			TargetTitle:  m.Title,
			GoalID:       m.GoalID,
			Verification: ver,
		}, nil
	}
	return nil, fmt.Errorf("未找到可复核的对象 %q（支持 R# / F# / D# / M#）", target)
}

func (st *Store) resolveVerifyFamily(target *Item, rawFamily, sameFamilyOf string) (string, error) {
	explicit := NormalizeFamily(rawFamily)
	sameRef := strings.TrimSpace(sameFamilyOf)
	if explicit != "" && sameRef != "" {
		return "", fmt.Errorf("--family 与 --same-family 不能同时指定")
	}
	if explicit != "" {
		return explicit, nil
	}
	if sameRef == "" {
		return "", nil
	}
	peer := st.FindItem(sameRef)
	if peer == nil || peer.Kind != KindRoute {
		return "", fmt.Errorf("--same-family 未找到有效对照路线 %q", sameRef)
	}
	if peer.ID == target.ID {
		return "", fmt.Errorf("--same-family 不能指向目标路线自身 %s", target.ID)
	}
	fam := NormalizeFamily(peer.Family)
	if fam == "" {
		fam = strings.ToLower(peer.ID) + "-family"
		peer.Family = fam
		peer.UpdatedAt = time.Now().UTC()
	}
	return fam, nil
}

func countChallenges(list []Verification) int {
	n := 0
	for _, v := range list {
		if v.Verdict == VerdictChallenge {
			n++
		}
	}
	return n
}

func firstNonEmpty(vals ...string) string {
	for _, s := range vals {
		if t := strings.TrimSpace(s); t != "" {
			return t
		}
	}
	return ""
}

func itemAuthor(it *Item) string {
	for i := len(it.Runs) - 1; i >= 0; i-- {
		if a := strings.TrimSpace(it.Runs[i].By); a != "" {
			return a
		}
	}
	if a := strings.TrimSpace(it.Owner); a != "" {
		return a
	}
	return strings.TrimSpace(it.ProposedBy)
}

func checkIndependentAuthor(targetID, verifier, author string) error {
	if strings.TrimSpace(author) == "" {
		return &GateError{
			Code:    "AUTHOR_REQUIRED",
			ItemID:  targetID,
			Message: fmt.Sprintf("背靠背复核拦截：%s 尚无署名作者（未 claim 且实验记录未带 --by），无法验证复核者 %s 是否独立", targetID, verifier),
			Hint:    fmt.Sprintf("请先由执行方署名（expnote claim %s --by <执行者> 或 log 时带 --by / 设置 EXPNOTE_ACTOR），再由他人独立签 pass", targetID),
		}
	}
	if strings.EqualFold(author, verifier) {
		return &GateError{
			Code:    "SELF_VERIFY_BLOCKED",
			ItemID:  targetID,
			Message: fmt.Sprintf("背靠背复核拦截：%s 的最新产物执行者正是 %s，禁止自签 pass", targetID, author),
			Hint:    fmt.Sprintf("请由其他独立成员/审计员核对原始产物后执行 expnote verify %s --verdict pass --by <他人名称>（若要自查翻车反例，可使用 --verdict challenge）", targetID),
		}
	}
	return nil
}

// IsHumanActor reports whether actor represents an explicit human decision/sign-off.
func IsHumanActor(actor string) bool {
	return strings.EqualFold(strings.TrimSpace(actor), "human")
}

// HasVerifiedPass reports whether list holds an unchallenged independent peer pass.
func HasVerifiedPass(list []Verification) bool {
	lv := LatestVerification(list)
	return lv != nil && lv.Verdict == VerdictPass
}

// HasIndependentPass reports whether it holds an unchallenged independent peer pass.
func HasIndependentPass(it *Item) bool {
	return it != nil && HasVerifiedPass(it.Verifications)
}

// RequireVerified enforces the unified upstream Claim vs Verified Truth boundary:
// privileged transitions (resolving a route, advancing/crowning a milestone, evicting
// a champion to reset stall clock, or promoting a delta to proven) require either an
// unchallenged independent peer pass or explicit human sign-off (--by human).
func RequireVerified(targetID, actionLabel, by string, verified bool, hintTarget string) error {
	if verified || IsHumanActor(by) {
		return nil
	}
	if strings.TrimSpace(hintTarget) == "" {
		hintTarget = targetID
	}
	return &GateError{
		Code:    "VERIFY_REQUIRED",
		ItemID:  targetID,
		Message: fmt.Sprintf("背书门禁拦截：%s 属于特权状态跃迁，须先经他人独立复核通过（禁止执行者自报解锁/封王/升格）", actionLabel),
		Hint:    fmt.Sprintf("请先由独立成员核对原始产物后执行 expnote verify %s --pass --by <他人> --evidence \"...\"；单人模式或人工拍板可显式加 --by human", hintTarget),
	}
}

// RequireHuman enforces that human-only phase transitions (such as unlocking PHASE_LOCKED)
// cannot be self-approved by an agent.
func RequireHuman(targetID, actionLabel, by string) error {
	if IsHumanActor(by) {
		return nil
	}
	return &GateError{
		Code:    "HUMAN_REQUIRED",
		ItemID:  targetID,
		Message: fmt.Sprintf("人类裁决门禁拦截：%s 仅允许人类拍板执行（收到 --by %q）", actionLabel, strings.TrimSpace(by)),
		Hint:    fmt.Sprintf("请由人类确认调整前提后显式传 --by human 执行"),
	}
}

// HasVerifiedMLBreakthrough reports whether it holds an unchallenged independent
// pass covering at least one M/L-tier support run.
func HasVerifiedMLBreakthrough(it *Item) bool {
	if !HasIndependentPass(it) {
		return false
	}
	lv := LatestVerification(it.Verifications)
	for i := len(it.Runs) - 1; i >= 0; i-- {
		run := it.Runs[i]
		if run.Effect != EffectSupport || (run.EffectiveCost() != CostM && run.EffectiveCost() != CostL) {
			continue
		}
		if lv.RunSeq > 0 {
			if run.Seq <= lv.RunSeq {
				return true
			}
		} else if !lv.CreatedAt.Before(run.CreatedAt) {
			return true
		}
	}
	return false
}

// LatestVerification returns the most recent verification entry if any.
func LatestVerification(list []Verification) *Verification {
	if len(list) == 0 {
		return nil
	}
	v := list[len(list)-1]
	return &v
}
