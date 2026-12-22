package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var ErrNotFound = errors.New("未找到全局实验库 (~/.expnote/store.json)")

// ResolveStorePath returns the global expnote store JSON file path.
// Priority: explicitPath (-f/--file) -> EXPNOTE_FILE -> $EXPNOTE_HOME/store.json -> ~/.expnote/store.json.
func ResolveStorePath(explicitPath string) (string, error) {
	if p := strings.TrimSpace(explicitPath); p != "" {
		return cleanAbsPath(p)
	}
	if envFile := strings.TrimSpace(os.Getenv("EXPNOTE_FILE")); envFile != "" {
		return cleanAbsPath(envFile)
	}
	if envHome := strings.TrimSpace(os.Getenv("EXPNOTE_HOME")); envHome != "" {
		absHome, err := cleanAbsPath(envHome)
		if err != nil {
			return "", err
		}
		return filepath.Join(absHome, DefaultStoreFileName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("无法确定用户主目录: %w", err)
	}
	return filepath.Join(home, DefaultDirName, DefaultStoreFileName), nil
}

func cleanAbsPath(p string) (string, error) {
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			p = filepath.Join(home, p[2:])
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved), nil
	}
	return filepath.Clean(abs), nil
}

// NewStore creates an empty v3 global store.
func NewStore() *Store {
	now := time.Now().UTC()
	return &Store{
		Version:    CurrentVersion,
		Goals:      []*Goal{},
		Milestones: []*Milestone{},
		Scenes:     []*Scene{},
		Deltas:     []*Delta{},
		Clues:      []*Clue{},
		Items:      []*Item{},
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

// Load reads and parses the global store JSON. Returns ErrNotFound if absent.
func Load(path string) (*Store, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("读取全局实验库失败: %w", err)
	}

	var probe struct {
		Version int    `json:"version"`
		Goal    string `json:"goal"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("解析全局实验库 JSON 失败 (%s): %w", path, err)
	}
	if probe.Version > 0 && probe.Version < CurrentVersion && probe.Goal != "" {
		return nil, fmt.Errorf("%s 是旧版单项目格式 (v%d)，请先运行 expnote import %s 导入全局库", path, probe.Version, path)
	}

	var st Store
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("解析全局实验库 JSON 失败 (%s): %w", path, err)
	}
	normalizeStore(&st)
	return &st, nil
}

// LoadOrNew loads an existing store or returns a fresh empty Store if the file does not exist yet.
func LoadOrNew(path string) (*Store, error) {
	st, err := Load(path)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return NewStore(), nil
		}
		return nil, err
	}
	return st, nil
}

func normalizeStore(st *Store) {
	if st.Version == 0 {
		st.Version = CurrentVersion
	}
	if st.Goals == nil {
		st.Goals = []*Goal{}
	}
	if st.Milestones == nil {
		st.Milestones = []*Milestone{}
	}
	if st.Scenes == nil {
		st.Scenes = []*Scene{}
	}
	if st.Deltas == nil {
		st.Deltas = []*Delta{}
	}
	if st.Clues == nil {
		st.Clues = []*Clue{}
	}
	if st.Items == nil {
		st.Items = []*Item{}
	}

	for _, g := range st.Goals {
		if g.Status == "" {
			g.Status = GoalActive
		}
		normalizeConfig(&g.Config)
		if n := parseIDSeq(g.ID, 'G'); n > st.NextGSeq {
			st.NextGSeq = n
		}
	}
	for _, it := range st.Items {
		if it.Kind == KindRoute {
			if n := parseIDSeq(it.ID, 'R'); n > st.NextRSeq {
				st.NextRSeq = n
			}
		} else if it.Kind == KindFlaw {
			if n := parseIDSeq(it.ID, 'F'); n > st.NextFSeq {
				st.NextFSeq = n
			}
		}
	}
	for _, sc := range st.Scenes {
		if sc.Status == "" {
			sc.Status = SceneOpen
		}
		if n := parseIDSeq(sc.ID, 'S'); n > st.NextSSeq {
			st.NextSSeq = n
		}
	}
	for _, d := range st.Deltas {
		if d.Status == "" {
			d.Status = DeltaActive
		}
		if n := parseIDSeq(d.ID, 'D'); n > st.NextDSeq {
			st.NextDSeq = n
		}
	}
	for _, c := range st.Clues {
		if c.Status == "" {
			c.Status = ClueOpen
		}
		if n := parseIDSeq(c.ID, 'C'); n > st.NextCSeq {
			st.NextCSeq = n
		}
	}
	for _, m := range st.Milestones {
		if m.Stage == "" {
			m.Stage = MilestoneOpen
		}
		if n := parseIDSeq(m.ID, 'M'); n > st.NextMSeq {
			st.NextMSeq = n
		}
	}
}

func normalizeConfig(cfg *Config) {
	if cfg.MaxDepth <= 0 {
		cfg.MaxDepth = DefaultMaxDepth
	}
	if cfg.MaxStall <= 0 {
		cfg.MaxStall = DefaultMaxStall
	}
	if cfg.MaxRouteRuns <= 0 {
		cfg.MaxRouteRuns = DefaultMaxRouteRuns
	}
	if cfg.WildRouteRuns <= 0 {
		cfg.WildRouteRuns = DefaultWildRouteRuns
	}
	if cfg.WildConvergenceCap <= 0 {
		cfg.WildConvergenceCap = DefaultWildConvergenceCap
	}
	if cfg.MaxParadigmRoutes <= 0 {
		cfg.MaxParadigmRoutes = DefaultMaxParadigmRoutes
	}
	if cfg.MaxBaselines <= 0 {
		cfg.MaxBaselines = DefaultMaxBaselines
	}
	if cfg.WildMaxBaselines <= 0 {
		cfg.WildMaxBaselines = DefaultWildMaxBaselines
	}
	if cfg.MaxFamilyRoutes <= 0 {
		cfg.MaxFamilyRoutes = DefaultMaxFamilyRoutes
	}
	if cfg.WildMaxFamilyRoutes <= 0 {
		cfg.WildMaxFamilyRoutes = DefaultWildMaxFamilyRoutes
	}
	if cfg.MaxStallClock <= 0 {
		cfg.MaxStallClock = DefaultMaxStallClock
	}
	if cfg.StalePotential <= 0 {
		cfg.StalePotential = DefaultStalePotential
	}
}

func parseIDSeq(id string, prefix byte) int {
	u := strings.ToUpper(strings.TrimSpace(id))
	if len(u) < 2 || u[0] != prefix {
		return 0
	}
	n, err := strconv.Atoi(u[1:])
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// Save atomically writes the global store JSON to disk.
func Save(path string, st *Store) error {
	st.Version = CurrentVersion
	st.UpdatedAt = time.Now().UTC()
	if st.CreatedAt.IsZero() {
		st.CreatedAt = st.UpdatedAt
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化全局实验库失败: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".store-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("刷盘失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return fmt.Errorf("原子替换文件失败: %w", err)
	}
	return nil
}

// WithLock acquires an exclusive advisory flock next to path, loads the latest store,
// executes fn, and atomically persists the store if fn returns save=true and err=nil.
// This guarantees safe concurrent writes when multiple agents update different goals.
func WithLock(path string, fn func(st *Store) (save bool, err error)) (*Store, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建目录失败: %w", err)
	}
	lockPath := filepath.Join(dir, "."+filepath.Base(path)+".lock")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开并发锁文件失败: %w", err)
	}
	defer lockFile.Close()

	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return nil, fmt.Errorf("获取并发锁失败: %w", err)
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
	}()

	st, err := LoadOrNew(path)
	if err != nil {
		return nil, err
	}
	shouldSave, fnErr := fn(st)
	if fnErr != nil {
		return st, fnErr
	}
	if shouldSave {
		if err := Save(path, st); err != nil {
			return st, err
		}
	}
	return st, nil
}
