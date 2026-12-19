package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var ErrNotFound = errors.New("未找到实验笔记本 (.expnote.json)，请先运行 expnote init \"总目标\"")

// ResolvePath finds the notebook file path.
// If explicitPath is non-empty, it returns explicitPath directly.
// Otherwise it checks EXPNOTE_FILE, then walks upward from startDir looking for DefaultFileName.
func ResolvePath(explicitPath, startDir string) (string, error) {
	if explicitPath != "" {
		return explicitPath, nil
	}
	if envPath := os.Getenv("EXPNOTE_FILE"); envPath != "" {
		return envPath, nil
	}
	dir := startDir
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("获取当前目录失败: %w", err)
		}
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(absDir, DefaultFileName)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(absDir)
		if parent == absDir {
			return "", ErrNotFound
		}
		absDir = parent
	}
}

// InitTargetPath returns the file path where `expnote init` should write.
func InitTargetPath(explicitPath, startDir string) (string, error) {
	if explicitPath != "" {
		return explicitPath, nil
	}
	if envPath := os.Getenv("EXPNOTE_FILE"); envPath != "" {
		return envPath, nil
	}
	dir := startDir
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("获取当前目录失败: %w", err)
		}
	}
	return filepath.Join(dir, DefaultFileName), nil
}

// Load reads and parses a notebook file.
func Load(path string) (*Notebook, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("读取笔记本失败: %w", err)
	}
	var nb Notebook
	if err := json.Unmarshal(data, &nb); err != nil {
		return nil, fmt.Errorf("解析笔记本 JSON 失败 (%s): %w", path, err)
	}
	normalizeNotebook(&nb)
	return &nb, nil
}

func normalizeNotebook(nb *Notebook) {
	if nb.Version == 0 {
		nb.Version = CurrentVersion
	}
	if nb.Config.MaxDepth <= 0 {
		nb.Config.MaxDepth = DefaultMaxDepth
	}
	if nb.Config.MaxStall <= 0 {
		nb.Config.MaxStall = DefaultMaxStall
	}
	if nb.Config.MaxRouteRuns <= 0 {
		nb.Config.MaxRouteRuns = DefaultMaxRouteRuns
	}
	if nb.Config.MaxParadigmRoutes <= 0 {
		nb.Config.MaxParadigmRoutes = DefaultMaxParadigmRoutes
	}
	if nb.Config.StalePotential <= 0 {
		nb.Config.StalePotential = DefaultStalePotential
	}
	if nb.Items == nil {
		nb.Items = []*Item{}
	}
	if nb.NextSSeq < len(nb.Scenes) {
		nb.NextSSeq = len(nb.Scenes)
	}
	if nb.NextDSeq < len(nb.Deltas) {
		nb.NextDSeq = len(nb.Deltas)
	}
}

// Save atomically writes the notebook JSON to disk.
func Save(path string, nb *Notebook) error {
	nb.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(nb, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化笔记本失败: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".expnote-*.tmp")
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
