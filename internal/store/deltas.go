package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// IsDeltaIDFormat reports whether raw looks like a Delta ID (e.g. "D1", "d12").
func IsDeltaIDFormat(raw string) bool {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) < 2 || s[0] != 'D' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// FindDelta looks up a project-local delta by ID (case-insensitive).
func (nb *Notebook) FindDelta(id string) *Delta {
	needle := strings.ToUpper(strings.TrimSpace(id))
	if needle == "" {
		return nil
	}
	for _, d := range nb.Deltas {
		if strings.ToUpper(d.ID) == needle {
			return d
		}
	}
	return nil
}

// ParseDeltaIDs parses comma/space-separated local delta IDs, validates existence and non-retired status,
// and returns deduplicated uppercase IDs in order.
func (nb *Notebook) ParseDeltaIDs(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == ' ' || r == '\t'
	})
	var out []string
	seen := make(map[string]bool)
	for _, tok := range tokens {
		id := strings.ToUpper(strings.TrimSpace(tok))
		if id == "" {
			continue
		}
		d := nb.FindDelta(id)
		if d == nil {
			return nil, fmt.Errorf("未找到本仓正向增量 %q（请先运行 expnote delta 添加或查看）", tok)
		}
		if d.Status == DeltaRetired {
			return nil, fmt.Errorf("正向增量 %s「%s」已归档，如需复用请先 expnote delta %s --reopen", d.ID, d.Title, d.ID)
		}
		if !seen[d.ID] {
			seen[d.ID] = true
			out = append(out, d.ID)
		}
	}
	return out, nil
}

type AddDeltaOptions struct {
	Title   string
	FromID  string
	Gain    string
	Scope   string
	CodeRef string
}

// AddDelta records a reusable positive mechanism extracted from exploration in this project.
func (nb *Notebook) AddDelta(opts AddDeltaOptions) (*Delta, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("正向增量/小武器名称不能为空")
	}
	fromID := ""
	if trimmedFrom := strings.TrimSpace(opts.FromID); trimmedFrom != "" {
		it := nb.FindItem(trimmedFrom)
		if it == nil {
			return nil, fmt.Errorf("未找到来源路线或矛盾 %q", trimmedFrom)
		}
		fromID = it.ID
	}
	nb.NextDSeq++
	now := time.Now().UTC()
	d := &Delta{
		ID:        fmt.Sprintf("D%d", nb.NextDSeq),
		Title:     title,
		FromID:    fromID,
		Gain:      strings.TrimSpace(opts.Gain),
		Scope:     strings.TrimSpace(opts.Scope),
		CodeRef:   strings.TrimSpace(opts.CodeRef),
		Status:    DeltaActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	nb.Deltas = append(nb.Deltas, d)
	nb.UpdatedAt = now
	return d, nil
}

type UpdateDeltaOptions struct {
	ID         string
	Title      string
	FromID     string
	Gain       string
	Scope      string
	CodeRef    string
	SetTitle   bool
	SetFromID  bool
	SetGain    bool
	SetScope   bool
	SetCodeRef bool
}

// UpdateDelta edits fields on an existing project-local delta.
func (nb *Notebook) UpdateDelta(opts UpdateDeltaOptions) (*Delta, error) {
	d := nb.FindDelta(opts.ID)
	if d == nil {
		return nil, fmt.Errorf("未找到本仓正向增量 %q", opts.ID)
	}
	if !opts.SetTitle && !opts.SetFromID && !opts.SetGain && !opts.SetScope && !opts.SetCodeRef {
		return nil, fmt.Errorf("请至少指定 --title、--from、--gain、--scope 或 --code 之一进行更新")
	}
	if opts.SetTitle {
		t := strings.TrimSpace(opts.Title)
		if t == "" {
			return nil, fmt.Errorf("正向增量名称不能为空")
		}
		d.Title = t
	}
	if opts.SetFromID {
		trimmed := strings.TrimSpace(opts.FromID)
		if trimmed == "" {
			d.FromID = ""
		} else {
			it := nb.FindItem(trimmed)
			if it == nil {
				return nil, fmt.Errorf("未找到来源路线或矛盾 %q", trimmed)
			}
			d.FromID = it.ID
		}
	}
	if opts.SetGain {
		d.Gain = strings.TrimSpace(opts.Gain)
	}
	if opts.SetScope {
		d.Scope = strings.TrimSpace(opts.Scope)
	}
	if opts.SetCodeRef {
		d.CodeRef = strings.TrimSpace(opts.CodeRef)
	}
	now := time.Now().UTC()
	d.UpdatedAt = now
	nb.UpdatedAt = now
	return d, nil
}

// RetireDelta archives a local delta when superseded or disproved under stricter tests.
func (nb *Notebook) RetireDelta(deltaID, reason string) (*Delta, error) {
	d := nb.FindDelta(deltaID)
	if d == nil {
		return nil, fmt.Errorf("未找到本仓正向增量 %q", deltaID)
	}
	now := time.Now().UTC()
	d.Status = DeltaRetired
	if r := strings.TrimSpace(reason); r != "" {
		d.RetireNote = r
	}
	d.UpdatedAt = now
	nb.UpdatedAt = now
	return d, nil
}

// ReopenDelta restores a retired local delta back to active status.
func (nb *Notebook) ReopenDelta(deltaID string) (*Delta, error) {
	d := nb.FindDelta(deltaID)
	if d == nil {
		return nil, fmt.Errorf("未找到本仓正向增量 %q", deltaID)
	}
	if d.Status == DeltaPromoted {
		return nil, fmt.Errorf("%s 已晋升至公共库 proven_deltas (%s)，无需 reopen", d.ID, d.PromotedKey)
	}
	now := time.Now().UTC()
	d.Status = DeltaActive
	d.RetireNote = ""
	d.UpdatedAt = now
	nb.UpdatedAt = now
	return d, nil
}

// DeltaUsage summarizes which routes currently reuse a local delta vs closed ones that reused it.
type DeltaUsage struct {
	LiveRoutes   []string
	ClosedRoutes []string
}

// UsageForDelta computes which routes declared `--deltas <D#>`.
func (nb *Notebook) UsageForDelta(deltaID string) DeltaUsage {
	needle := strings.ToUpper(strings.TrimSpace(deltaID))
	var usage DeltaUsage
	for _, r := range nb.Routes() {
		if !containsID(r.UsesDeltas, needle) {
			continue
		}
		if r.Status == StatusAbandoned || r.Status == StatusBaseline {
			usage.ClosedRoutes = append(usage.ClosedRoutes, r.ID)
		} else {
			usage.LiveRoutes = append(usage.LiveRoutes, r.ID)
		}
	}
	return usage
}

// UnreusedActiveDeltas returns active local deltas whose source route is closed (or unspecified)
// and that currently have zero live routes reusing them.
func (nb *Notebook) UnreusedActiveDeltas() []*Delta {
	var out []*Delta
	for _, d := range nb.Deltas {
		if d.Status != DeltaActive {
			continue
		}
		// If the delta came from a currently live route, that route is already using it!
		if d.FromID != "" {
			if root := nb.RootRouteOf(d.FromID); root != nil && root.Status != StatusAbandoned && root.Status != StatusBaseline {
				continue
			}
		}
		if len(nb.UsageForDelta(d.ID).LiveRoutes) == 0 {
			out = append(out, d)
		}
	}
	return out
}

type PromoteDeltaOptions struct {
	DeltaID       string
	DeltaKey      string
	Domain        string
	SourceProject string
	BeatsBaseline string
	OurDelta      string
	ProvenGain    string
	ValidScope    string
	CodeRef       string
	NotebookPath  string // Used to infer SourceProject basename if SourceProject is empty
	DBPath        string // Optional override for testing; empty resolves commons DB
}

// PromoteDelta inserts a vetted local delta into the shared commons SQLite DB `proven_deltas`,
// verifies persistence by reading the row back, and marks the local delta as `promoted`.
func (nb *Notebook) PromoteDelta(opts PromoteDeltaOptions) (*Delta, *ProvenDelta, error) {
	d := nb.FindDelta(opts.DeltaID)
	if d == nil {
		return nil, nil, fmt.Errorf("未找到本仓正向增量 %q", opts.DeltaID)
	}
	if d.Status == DeltaRetired {
		return nil, nil, fmt.Errorf("%s 已归档，不能晋升至公共库", d.ID)
	}
	if d.Status == DeltaPromoted {
		return nil, nil, fmt.Errorf("%s 已晋升至公共库 proven_deltas（%s），请勿重复晋升", d.ID, d.PromotedKey)
	}

	key := strings.ToUpper(strings.TrimSpace(opts.DeltaKey))
	domain := strings.TrimSpace(opts.Domain)
	beats := strings.TrimSpace(opts.BeatsBaseline)
	ourDelta := strings.TrimSpace(opts.OurDelta)
	if ourDelta == "" {
		ourDelta = d.Title
	}
	gain := strings.TrimSpace(opts.ProvenGain)
	if gain == "" {
		gain = d.Gain
	}
	scope := strings.TrimSpace(opts.ValidScope)
	if scope == "" {
		scope = d.Scope
	}
	codeRef := strings.TrimSpace(opts.CodeRef)
	if codeRef == "" {
		codeRef = d.CodeRef
	}
	project := strings.TrimSpace(opts.SourceProject)
	if project == "" && strings.TrimSpace(opts.NotebookPath) != "" {
		if abs, err := filepath.Abs(opts.NotebookPath); err == nil {
			project = filepath.Base(filepath.Dir(abs))
		}
	}
	if project == "" || project == "." || project == string(filepath.Separator) {
		project = "unknown-project"
	}

	// Enforce proven_deltas high-purity bar before writing to shared commons DB.
	var missing []string
	if key == "" {
		missing = append(missing, "--key（如 ALPHA-XXX）")
	}
	if domain == "" {
		missing = append(missing, "--domain（如 streaming-memory）")
	}
	if beats == "" {
		missing = append(missing, "--beats（明确打赢的公开强基线）")
	}
	if gain == "" {
		missing = append(missing, "--gain（受控实证增益）")
	}
	if scope == "" {
		missing = append(missing, "--scope（诚实适用边界）")
	}
	if codeRef == "" {
		missing = append(missing, "--code（源码复用入口）")
	}
	if len(missing) > 0 {
		return nil, nil, fmt.Errorf("晋升公共库 proven_deltas 门禁拦截，缺少必填项：%s", strings.Join(missing, "、"))
	}

	dbPath := strings.TrimSpace(opts.DBPath)
	if dbPath == "" {
		dbPath = ResolveCommonsDBPath()
	}
	if dbPath == "" {
		return nil, nil, fmt.Errorf("未找到猫咖公共库 workspace.db（可设置 EXPNOTE_COMMONS_DB 指定路径）")
	}
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, nil, fmt.Errorf("未找到 sqlite3 命令，无法写入公共库: %w", err)
	}

	verifiedJSONBytes, err := json.Marshal([]string{project})
	if err != nil {
		return nil, nil, fmt.Errorf("序列化 verified_projects 失败: %w", err)
	}
	verifiedJSON := string(verifiedJSONBytes)

	insertSQL := fmt.Sprintf(`INSERT INTO proven_deltas (
  delta_key, domain, source_project, beats_baseline, our_delta, proven_gain, valid_scope, code_ref, status, verified_projects, updated_at
) VALUES (
  %s, %s, %s, %s, %s, %s, %s, %s, 'active', %s, datetime('now','localtime')
);`,
		sqlQuote(key),
		sqlQuote(domain),
		sqlQuote(project),
		sqlQuote(beats),
		sqlQuote(ourDelta),
		sqlQuote(gain),
		sqlQuote(scope),
		sqlQuote(codeRef),
		sqlQuote(verifiedJSON),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, sqliteBin, dbPath)
	cmd.Stdin = strings.NewReader(insertSQL)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "UNIQUE constraint failed") {
			return nil, nil, fmt.Errorf("公共库 proven_deltas 中已存在 %s，请更换 --key 或在公共库直接更新", key)
		}
		if msg != "" {
			return nil, nil, fmt.Errorf("写入公共库 proven_deltas 失败: %s", msg)
		}
		return nil, nil, fmt.Errorf("写入公共库 proven_deltas 失败: %w", err)
	}

	// Read-back assertion to confirm the row landed in SQLite.
	verifyQuery := fmt.Sprintf(`SELECT delta_key, domain, source_project, beats_baseline, our_delta, proven_gain, valid_scope, code_ref, status, verified_projects
FROM proven_deltas WHERE delta_key = %s;`, sqlQuote(key))
	readCmd := exec.CommandContext(ctx, sqliteBin, "-json", "-readonly", dbPath, verifyQuery)
	readOut, err := readCmd.Output()
	if err != nil {
		return nil, nil, fmt.Errorf("写入后回读公共库 proven_deltas 校验失败: %w", err)
	}
	var rows []ProvenDelta
	if err := json.Unmarshal(readOut, &rows); err != nil || len(rows) != 1 || rows[0].DeltaKey != key {
		return nil, nil, fmt.Errorf("写入后回读校验未找到 %s，请检查公共库状态", key)
	}

	// Sync enriched fields back to local delta and mark as promoted.
	now := time.Now().UTC()
	d.Gain = gain
	d.Scope = scope
	d.CodeRef = codeRef
	d.Status = DeltaPromoted
	d.PromotedKey = key
	d.UpdatedAt = now
	nb.UpdatedAt = now
	return d, &rows[0], nil
}

func sqlQuote(s string) string {
	cleaned := strings.ReplaceAll(s, "\x00", "")
	return "'" + strings.ReplaceAll(cleaned, "'", "''") + "'"
}
