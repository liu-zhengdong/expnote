package store

import "time"

const (
	CurrentVersion        = 1
	DefaultFileName       = ".expnote.json"
	DefaultMaxDepth       = 3
	DefaultMaxStall       = 3
	DefaultStalePotential = 5
	MaxContinueBudget     = 5
)

// Node statuses.
const (
	StatusActive   = "active"
	StatusPaused   = "paused"
	StatusVerified = "verified"
	StatusClosed   = "closed"
)

// Node relations.
const (
	RelationTests    = "tests"
	RelationRequires = "requires"
)

// Node tags.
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

// Decision actions.
const (
	DecisionContinue  = "continue"
	DecisionPivot     = "pivot"
	DecisionBacktrack = "backtrack"
	DecisionClose     = "close"
)

type Config struct {
	MaxDepth       int `json:"max_depth"`
	MaxStall       int `json:"max_stall"`
	StalePotential int `json:"stale_potential"`
}

type Notebook struct {
	Version      int         `json:"version"`
	Goal         string      `json:"goal"`
	Config       Config      `json:"config"`
	FocusID      string      `json:"focus_id,omitempty"`
	TotalRuns    int         `json:"total_runs"`
	LastGoalMove int         `json:"last_goal_move"`
	NextHSeq     int         `json:"next_h_seq"`
	NextPSeq     int         `json:"next_p_seq"`
	Nodes        []*Node     `json:"nodes"`
	Decisions    []*Decision `json:"decisions,omitempty"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

type Node struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	ParentID       string    `json:"parent_id,omitempty"`
	Relation       string    `json:"relation"`
	RevisesID      string    `json:"revises_id,omitempty"`
	OriginID       string    `json:"origin_id,omitempty"`
	Impact         string    `json:"impact,omitempty"`
	Status         string    `json:"status"`
	Tag            string    `json:"tag,omitempty"`
	TagWhy         string    `json:"tag_why,omitempty"`
	Runs           []Run     `json:"runs,omitempty"`
	StallCount     int       `json:"stall_count"`
	LastTouchedRun int       `json:"last_touched_run"`
	ReviewRequired bool      `json:"review_required,omitempty"`
	ReviewReason   string    `json:"review_reason,omitempty"`
	ApprovedBudget int       `json:"approved_budget,omitempty"`
	StopIf         string    `json:"stop_if,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Run struct {
	Seq       int       `json:"seq"`
	Summary   string    `json:"summary"`
	Effect    string    `json:"effect"`
	Verified  bool      `json:"verified,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Decision struct {
	Seq       int       `json:"seq"`
	NodeID    string    `json:"node_id"`
	Action    string    `json:"action"`
	TargetID  string    `json:"target_id,omitempty"`
	Budget    int       `json:"budget,omitempty"`
	StopIf    string    `json:"stop_if,omitempty"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

// Alert represents a structural warning displayed in overview.
type Alert struct {
	Code    string
	NodeID  string
	Message string
}

// GateError indicates a lightweight notebook guardrail blocked the operation.
type GateError struct {
	Code    string
	NodeID  string
	Message string
	Hint    string
}

func (e *GateError) Error() string {
	if e.Hint != "" {
		return e.Message + "\n" + e.Hint
	}
	return e.Message
}
