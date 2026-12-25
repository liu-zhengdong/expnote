package store

import "time"

const (
	CurrentVersion             = 3
	DefaultDirName             = ".expnote"
	DefaultStoreFileName       = "store.json"
	DefaultMaxDepth            = 3
	DefaultMaxStall            = 3
	DefaultMaxRouteRuns        = 4
	DefaultWildRouteRuns       = 2
	DefaultWildConvergenceCap  = 6
	DefaultMaxParadigmRoutes   = 3
	DefaultMaxBaselines        = 5
	DefaultWildMaxBaselines    = 3
	DefaultMaxFamilyRoutes     = 3
	DefaultWildMaxFamilyRoutes = 2
	DefaultMaxStallClock       = 4
	MaxBaselinePostmortems     = 1
	DefaultStalePotential      = 5
	DefaultMaxInternalStreak   = 3
	MaxContinueBudget          = 5
	DefaultReviveBudget        = 1
	MaxReviveBudget            = 2
)

// Goal statuses.
const (
	GoalActive   = "active"
	GoalPaused   = "paused"
	GoalArchived = "archived"
)

// Item kinds.
const (
	KindRoute = "route" // End-to-end or candidate technical route toward a Goal (R1, R2...)
	KindFlaw  = "flaw"  // Exposed flaw / bottleneck / sub-problem under a Route or parent Flaw (F1, F2...)
)

// Item statuses.
const (
	StatusActive    = "active"    // Currently being pursued / investigated
	StatusCandidate = "candidate" // Parked candidate route / early idea not yet active focus
	StatusPaused    = "paused"    // Temporarily set aside via switch/backtrack
	StatusBaseline  = "baseline"  // Frozen as a showdown benchmark baseline (no further polishing)
	StatusResolved  = "resolved"  // Route achieved Goal, or Flaw verified as resolved
	StatusAbandoned = "abandoned" // Route excluded (with Lesson), or Flaw confirmed dead-end/unsolvable
)

// Tags for surfacing promising or curious directions.
const (
	TagNone        = ""
	TagPotential   = "potential"
	TagInteresting = "interesting"
)

// Run evidence effects.
const (
	EffectSupport      = "support"
	EffectRefute       = "refute"
	EffectInconclusive = "inconclusive"
)

// Run cost tiers.
const (
	CostS = "S" // Fast / cheap probe or falsification test (default)
	CostM = "M" // Medium controlled dev verification
	CostL = "L" // Heavy / long-running / formal frozen evaluation
)

// Exploration modes.
const (
	ModeNormal = "normal" // Standard disciplined showdown & SOTA verification
	ModeWild   = "wild"   // Cross-disciplinary wild ideation: novelty + taboo gate, 2-run S-tier vital signs
)

// Research phases inferred objectively from goal state.
const (
	PhaseExplore     = "0->1 找范式期"
	PhaseWild        = "癫狂求新期 (WILD)"
	PhaseExploit     = "1->10 突破放大期"
	PhaseReviewStall = "撞墙复审期"
)

// Spark statuses (cross-route / cross-goal insight links).
const (
	SparkOpen      = "open"      // Unverified insight
	SparkVerified  = "verified"  // Confirmed to break the target's prior deadlock
	SparkDisproved = "disproved" // Tested and disproved; dimmed and blocked from re-revive
)

// Scene statuses (concrete observed phenomena / target behavioral scenes / unassigned inspirations).
const (
	SceneOpen    = "open"    // Recorded concrete scene not yet proven to emerge
	SceneEmerged = "emerged" // Verified in actual runs to emerge (with route/run evidence)
	SceneRetired = "retired" // Retired / archived from active focus
)

// Delta statuses (unified single-track positive mechanisms & beats-SOTA proven increments).
const (
	DeltaActive   = "active"   // Valid positive mechanism discovered in exploration, ready for cross-goal reuse
	DeltaProven   = "proven"   // Beats public strong baseline under controlled experiments (high-purity bar)
	DeltaNarrowed = "narrowed" // Previously proven, with valid scope narrowed under stricter tests
	DeltaRetired  = "retired"  // Superseded or disproved under stricter tests
)

// Clue statuses (external paper / citation-walk research sparks).
const (
	ClueOpen = "open" // Distilled external mechanism waiting to inspire a route/species
	ClueUsed = "used" // Already linked/used by at least one route
	ClueDead = "dead" // Inspected and ruled out as hype/irrelevant/dead-end (dedup guard)
)

// Clue discovery relations (tracking "paper of a paper" citation lineage).
const (
	ClueRelSearch  = "search"
	ClueRelRef     = "ref"
	ClueRelCitedBy = "cited_by"
	ClueRelRelated = "related"
)

// Milestone stages (North Star progress pillars).
const (
	MilestoneOpen      = "open"      // Not yet verified
	MilestonePrimitive = "primitive" // Local/S-tier primitive verified
	MilestoneEndToEnd  = "e2e"       // End-to-end complex flow verified
	MilestoneBeaten    = "beaten"    // Beats public strong baseline under controlled budget
)

// Peer verification verdicts & damping actions.
const (
	VerdictPass      = "pass"
	VerdictChallenge = "challenge"

	VerifyActionFix  = "fix"  // Allow bounded in-place fix within route run cap
	VerifyActionKill = "kill" // Kill route immediately and mark its family basin exhausted
)

// Decision actions.
const (
	DecisionContinue  = "continue"
	DecisionSwitch    = "switch"
	DecisionBacktrack = "backtrack"
	DecisionFreeze    = "freeze"
	DecisionAbandon   = "abandon"
	DecisionRevive    = "revive"
	DecisionResume    = "resume" // Explicitly unlock PHASE_LOCKED after human premise review
)

type Config struct {
	MaxDepth            int `json:"max_depth"`
	MaxStall            int `json:"max_stall"`
	MaxRouteRuns        int `json:"max_route_runs"`
	WildRouteRuns       int `json:"wild_route_runs,omitempty"`
	WildConvergenceCap  int `json:"wild_convergence_cap,omitempty"`
	MaxParadigmRoutes   int `json:"max_paradigm_routes"`
	MaxBaselines        int `json:"max_baselines,omitempty"`
	WildMaxBaselines    int `json:"wild_max_baselines,omitempty"`
	MaxFamilyRoutes     int `json:"max_family_routes,omitempty"`
	WildMaxFamilyRoutes int `json:"wild_max_family_routes,omitempty"`
	MaxStallClock       int `json:"max_stall_clock,omitempty"`
	StalePotential      int `json:"stale_potential"`
}

// Store is the single unified global expnote repository (`~/.expnote/store.json`).
// Goals, Scenes, Deltas, and Items (Routes/Flaws) are all first-class objects with
// globally unique IDs (G#, S#, D#, R#, F#) so any directory or session can reference
// and reuse across goals without friction.
type Store struct {
	Version    int          `json:"version"`
	NextGSeq   int          `json:"next_g_seq"`
	NextRSeq   int          `json:"next_r_seq"`
	NextFSeq   int          `json:"next_f_seq"`
	NextSSeq   int          `json:"next_s_seq"`
	NextDSeq   int          `json:"next_d_seq"`
	NextCSeq   int          `json:"next_c_seq,omitempty"`
	NextMSeq   int          `json:"next_m_seq,omitempty"`
	ActiveGoal string       `json:"active_goal,omitempty"` // Optional default goal ID when cwd is unbound
	Goals      []*Goal      `json:"goals"`
	Milestones []*Milestone `json:"milestones,omitempty"`
	Scenes     []*Scene     `json:"scenes,omitempty"`
	Deltas     []*Delta     `json:"deltas,omitempty"`
	Clues      []*Clue      `json:"clues,omitempty"`
	Items      []*Item      `json:"items"`
	CreatedAt  time.Time    `json:"created_at"`
	UpdatedAt  time.Time    `json:"updated_at"`
}

// Goal represents a research North Star objective. It can bind 0..N local directories
// (0 dirs = pure ideation goal; 1+ dirs = auto-resolved when running expnote inside them).
type Goal struct {
	ID                string            `json:"id"` // G1, G2...
	Slug              string            `json:"slug"`
	Title             string            `json:"title"`
	Dirs              []string          `json:"dirs,omitempty"`
	Mode              string            `json:"mode,omitempty"`
	Status            string            `json:"status"` // "active" | "paused" | "archived"
	Config            Config            `json:"config"`
	FocusID           string            `json:"focus_id,omitempty"`
	TotalRuns         int               `json:"total_runs"`
	LastGoalMove      int               `json:"last_goal_move"`
	StallClock        int               `json:"stall_clock,omitempty"`
	PhaseLocked       bool              `json:"phase_locked,omitempty"`
	PhaseLockReason   string            `json:"phase_lock_reason,omitempty"`
	ExhaustedFamilies []ExhaustedFamily `json:"exhausted_families,omitempty"`
	OfflineLogs       []OfflineLog      `json:"offline_logs,omitempty"`
	Decisions         []*Decision       `json:"decisions,omitempty"`
	PremiseAudits     []*PremiseAudit   `json:"premise_audits,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

// ExhaustedFamily records a mechanism family explicitly locked by a kill-verdict
// or repeated dead-end exhaustion (repulsive potential in phase space).
type ExhaustedFamily struct {
	Family    string    `json:"family"`
	Reason    string    `json:"reason,omitempty"`
	By        string    `json:"by,omitempty"`
	Routes    []string  `json:"routes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// OfflineLog records goal-level offline diagnostics / pre-audits so they stay
// visible in the ledger and advance the stall entropy clock instead of running off-book.
type OfflineLog struct {
	Seq       int       `json:"seq"`
	By        string    `json:"by,omitempty"`
	Cost      string    `json:"cost,omitempty"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"created_at"`
}

// Milestone tracks an explicit North Star capability pillar for a Goal so
// exploration progress toward the final objective stays visible separately from raw run counts.
type Milestone struct {
	ID         string    `json:"id"`                    // M1, M2...
	GoalID     string    `json:"goal_id"`               // Owning Goal ID (G#)
	Title      string    `json:"title"`                 // Short pillar name
	Criterion  string    `json:"criterion,omitempty"`   // Objective pass bar / evaluation standard
	Stage      string    `json:"stage"`                 // "open" | "primitive" | "e2e" | "beaten"
	ChampionID string    `json:"champion_id,omitempty"` // Current best specimen/route ID (R#)
	Metric     string    `json:"metric,omitempty"`      // Key measured metric summary of Champion
	Gap           string         `json:"gap,omitempty"`           // Main remaining blocker to next stage
	UpdatedRun    int            `json:"updated_run,omitempty"`   // Goal.TotalRuns when stage or champion last advanced
	Verifications []Verification `json:"verifications,omitempty"` // Independent peer verifications / challenges
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// Verification records an independent peer review (pass) or counterexample challenge.
type Verification struct {
	By             string    `json:"by"`
	Verdict        string    `json:"verdict"`                   // "pass" | "challenge"
	Action         string    `json:"action,omitempty"`          // "fix" | "kill" (for challenge)
	AssignedFamily string    `json:"assigned_family,omitempty"` // Optional skeptic family reclassification
	RunSeq         int       `json:"run_seq,omitempty"`         // Latest Item run seq covered by this verification
	Evidence       string    `json:"evidence,omitempty"`        // Audit file path / reproduction trace
	Note           string    `json:"note,omitempty"`            // Concise summary or counterexample
	CreatedAt      time.Time `json:"created_at"`
}

// Scene records a concrete real-world phenomenon, target emergent behavior, or stray
// research inspiration. GoalIDs can be empty (unassigned global inspiration), single, or multiple.
type Scene struct {
	ID         string    `json:"id"`                    // S1, S2...
	GoalIDs    []string  `json:"goal_ids,omitempty"`    // Empty => unassigned global scene/inspiration
	Title      string    `json:"title"`                 // Short scene title / core phenomenon
	Observed   string    `json:"observed,omitempty"`    // Observed reality / human vs current-model gap
	Expected   string    `json:"expected,omitempty"`    // Target emergent behavior expected from our system
	Status     string    `json:"status"`                // "open" | "emerged" | "retired"
	VerifiedBy string    `json:"verified_by,omitempty"` // Item ID (R#/F#) that verified emergence
	Evidence   string    `json:"evidence,omitempty"`    // Verification evidence summary or retire reason
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Delta is a unified global positive mechanism / reusable building block.
// It lives on a single track: active -> proven (beats public strong baseline) -> narrowed | retired.
type Delta struct {
	ID            string    `json:"id"`                       // D1, D2...
	Key           string    `json:"key,omitempty"`            // Optional stable key (e.g. ALPHA-BETA2-2DROT)
	Title         string    `json:"title"`                    // Short mechanism / weapon name
	Domain        string    `json:"domain,omitempty"`         // Domain tag (e.g. streaming-memory)
	SourceGoalID  string    `json:"source_goal_id,omitempty"` // Originating Goal ID (G#) if any
	SourceProject string    `json:"source_project,omitempty"` // Optional external/historical project name
	FromID        string    `json:"from_id,omitempty"`        // Source route/flaw ID (R#/F#) if any
	BeatsBaseline string    `json:"beats_baseline,omitempty"` // Public strong baseline beaten (required for proven)
	Gain          string    `json:"gain,omitempty"`           // Observed empirical benefit / why it is strong
	Scope         string    `json:"scope,omitempty"`          // Honest applicability scope / caveats
	CodeRef       string    `json:"code_ref,omitempty"`       // Source code / file / commit entry point
	Status        string    `json:"status"`                   // "active" | "proven" | "narrowed" | "retired"
	VerifiedIn    []string       `json:"verified_in,omitempty"`   // Historical/external projects where verified
	Verifications []Verification `json:"verifications,omitempty"` // Independent peer verifications / challenges
	RetireNote    string         `json:"retire_note,omitempty"`   // Reason for retiring
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Clue records a distilled external research clue (arXiv paper, citation-walk discovery,
// repo, classic paper, etc.) with canonical source deduplication and "paper of a paper" lineage.
type Clue struct {
	ID        string    `json:"id"`                  // C1, C2...
	GoalIDs   []string  `json:"goal_ids,omitempty"`  // Empty => unassigned global clue
	Source    string    `json:"source"`              // Canonical source key: arxiv:2501.00663, doi:10.xxxx, openalex:W..., or URL
	Title     string    `json:"title"`               // Paper / reference title
	Year      int       `json:"year,omitempty"`      // Publication year
	Field     string    `json:"field,omitempty"`     // Discipline / arXiv category / OpenAlex topic
	Mechanism string    `json:"mechanism,omitempty"` // Distilled core mechanism stripped of hype
	FromClue  string    `json:"from_clue,omitempty"` // Parent Clue ID (C#) when discovered via citation walk
	Relation  string    `json:"relation,omitempty"`  // "search" | "ref" | "cited_by" | "related"
	Status    string    `json:"status"`              // "open" | "used" | "dead"
	Note      string    `json:"note,omitempty"`      // Extra note or dead reason
	By        string    `json:"by,omitempty"`        // Actor who scouted/added this clue
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PremiseAudit records the physical code/weight invariants shared across consecutive
// closed routes of a Goal.
type PremiseAudit struct {
	Seq              int       `json:"seq"`
	Routes           []string  `json:"routes"`
	SharedInvariants string    `json:"shared_invariants"`
	CommonBottleneck string    `json:"common_bottleneck"`
	Auditor          string    `json:"auditor,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

type Item struct {
	ID             string    `json:"id"`
	GoalID         string    `json:"goal_id"`
	Kind           string    `json:"kind"` // "route" | "flaw"
	Title          string    `json:"title"`
	ParentID       string    `json:"parent_id,omitempty"`  // Empty for Route; R# or F# for Flaw
	OriginID       string    `json:"origin_id,omitempty"`  // Runtime-captured FocusID when created
	Solves         string    `json:"solves,omitempty"`     // For Route: which prior flaw/dead-end this route avoids
	EndToEnd       string    `json:"end_to_end,omitempty"` // For Route: how it connects back to the Goal (empty => prototype/incomplete)
	Ceiling        string    `json:"ceiling,omitempty"`    // For Route: architectural ceiling check
	Breaks        string         `json:"breaks,omitempty"`      // For paradigm-shift Route: shared physical invariant broken
	Family        string         `json:"family,omitempty"`      // Coarse mechanism family / basin coordinate (repulsive potential)
	EvictedBy     string         `json:"evicted_by,omitempty"`  // Replacement route ID when evicted from baseline niche
	Novelty       string         `json:"novelty,omitempty"`     // For wild Route: genuinely new dynamics/mechanism invented
	Taboo         string         `json:"taboo,omitempty"`       // For wild Route: mainstream dogma intentionally broken
	Hybrid        string         `json:"hybrid,omitempty"`      // Optional: cross-species hybrid sources (e.g. "R1+R3")
	Scenes        []string       `json:"scenes,omitempty"`      // Optional: Scene IDs (S1, S2...) this route targets
	Targets       []string       `json:"targets,omitempty"`     // Optional: North Star Milestone IDs (M1, M2...) this route aims to advance
	UsesDeltas    []string       `json:"uses_deltas,omitempty"` // Optional: global Delta IDs (D1, D2...) reused by this route
	Clues         []string       `json:"clues,omitempty"`       // Optional: external Clue IDs (C1, C2...) inspiring this route
	Lesson        string         `json:"lesson,omitempty"`      // Required on abandon/freeze
	Positive      string         `json:"positive,omitempty"`    // Structured positive empirical evidence / vital signs
	Negative      string         `json:"negative,omitempty"`    // Structured negative evidence / limits / dead-end boundary
	ProposedBy    string         `json:"proposed_by,omitempty"` // Optional actor who proposed this route/flaw
	Owner         string         `json:"owner,omitempty"`       // Active claimant/owner running this route/flaw
	ClaimedAt     *time.Time     `json:"claimed_at,omitempty"`  // Timestamp when Owner claimed this item
	ClaimNote     string         `json:"claim_note,omitempty"`  // Optional short note for the active claim
	Status        string         `json:"status"`
	Tag            string         `json:"tag,omitempty"`
	TagWhy         string         `json:"tag_why,omitempty"`
	Runs           []Run          `json:"runs,omitempty"`
	Verifications  []Verification `json:"verifications,omitempty"` // Independent peer verifications / challenges
	StallCount     int       `json:"stall_count"`
	LastTouchedRun int       `json:"last_touched_run"`
	ReviewRequired bool      `json:"review_required,omitempty"`
	ReviewReason   string    `json:"review_reason,omitempty"`
	ApprovedBudget int       `json:"approved_budget,omitempty"`
	StopIf         string    `json:"stop_if,omitempty"`
	Sparks         []Spark   `json:"sparks,omitempty"`
	RevivedFrom    string    `json:"revived_from,omitempty"`
	Probation      bool      `json:"probation,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Spark struct {
	FromID    string    `json:"from_id"`
	Note      string    `json:"note"`
	Status    string    `json:"status"` // "open" | "verified" | "disproved"
	Outcome   string    `json:"outcome,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Run struct {
	Seq       int       `json:"seq"`
	By        string    `json:"by,omitempty"`
	Summary   string    `json:"summary"`
	Effect    string    `json:"effect"`
	Cost      string    `json:"cost,omitempty"` // "S" | "M" | "L" (empty treated as "S")
	Resolved  bool      `json:"resolved,omitempty"`
	Scenes    []string  `json:"scenes,omitempty"`  // Optional scene IDs probed in this run
	Emerges   []string  `json:"emerges,omitempty"` // Optional scene IDs verified as emerged in this run
	Fails     []string  `json:"fails,omitempty"`   // Optional scene IDs verified as failed/falsified in this run
	Advances  []string  `json:"advances,omitempty"` // Optional North Star Milestone IDs advanced in this run
	CreatedAt time.Time `json:"created_at"`
}

type Decision struct {
	Seq       int       `json:"seq"`
	By        string    `json:"by,omitempty"`
	ItemID    string    `json:"item_id"`
	Action    string    `json:"action"`
	TargetID  string    `json:"target_id,omitempty"`
	Budget    int       `json:"budget,omitempty"`
	StopIf    string    `json:"stop_if,omitempty"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

type Alert struct {
	Code    string
	ItemID  string
	Message string
}

// GateError indicates a lightweight notebook guardrail blocked the operation.
type GateError struct {
	Code    string
	ItemID  string
	Message string
	Hint    string
}

func (e *GateError) Error() string {
	if e.Hint != "" {
		return e.Message + "\n" + e.Hint
	}
	return e.Message
}
