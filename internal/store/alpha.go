package store

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ProvenDelta represents a vetted, beats-SOTA reusable increment stored in the shared commons DB.
type ProvenDelta struct {
	DeltaKey         string `json:"delta_key"`
	Domain           string `json:"domain"`
	SourceProject    string `json:"source_project"`
	BeatsBaseline    string `json:"beats_baseline"`
	OurDelta         string `json:"our_delta"`
	ProvenGain       string `json:"proven_gain"`
	ValidScope       string `json:"valid_scope"`
	CodeRef          string `json:"code_ref"`
	Status           string `json:"status"`
	VerifiedProjects string `json:"verified_projects"`
}

// ResolveCommonsDBPath locates the shared commons SQLite DB if present.
// Set EXPNOTE_COMMONS_DB=none|off to disable loading.
func ResolveCommonsDBPath() string {
	if env := strings.TrimSpace(os.Getenv("EXPNOTE_COMMONS_DB")); env != "" {
		switch strings.ToLower(env) {
		case "none", "off", "0", "false":
			return ""
		default:
			if info, err := os.Stat(env); err == nil && !info.IsDir() {
				return env
			}
			return ""
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	candidate := filepath.Join(home, ".clowder-l", "clowder.db.commons", "workspace.db")
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return ""
}

// LoadProvenDeltas reads active/narrowed proven deltas from the shared commons SQLite DB.
// It fails open (returns nil, nil) if the DB, table, or sqlite3 binary is unavailable,
// so expnote always remains usable standalone.
func LoadProvenDeltas(dbPath string) []ProvenDelta {
	if dbPath == "" {
		dbPath = ResolveCommonsDBPath()
	}
	if dbPath == "" {
		return nil
	}
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	query := `SELECT delta_key, domain, source_project, beats_baseline, our_delta, proven_gain, valid_scope, code_ref, status, verified_projects
FROM proven_deltas
WHERE status IN ('active', 'narrowed')
ORDER BY CASE status WHEN 'active' THEN 0 ELSE 1 END, delta_key ASC;`

	cmd := exec.CommandContext(ctx, sqliteBin, "-json", "-readonly", dbPath, query)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" || trimmed == "[]" {
		return nil
	}
	var deltas []ProvenDelta
	if err := json.Unmarshal([]byte(trimmed), &deltas); err != nil {
		return nil
	}
	return deltas
}
