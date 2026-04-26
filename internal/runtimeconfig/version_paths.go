package runtimeconfig

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"
)

func isRuntimeVersionPath(path string) bool {
	return strings.HasPrefix(strings.TrimSpace(path), "runtime://")
}

func resolveVersionAnchorPath(anchorConfigPath string) (string, error) {
	trimmed := strings.TrimSpace(anchorConfigPath)
	if trimmed == "" {
		return "", errors.New("anchor config path is empty")
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed), nil
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absPath), nil
}

func ResolveVersionPath(path, anchorConfigPath string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", errors.New("path is empty")
	}
	if isRuntimeVersionPath(trimmed) {
		return trimmed, nil
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed), nil
	}
	if strings.TrimSpace(anchorConfigPath) != "" {
		anchorPath, err := resolveVersionAnchorPath(anchorConfigPath)
		if err != nil {
			return "", err
		}
		return filepath.Clean(filepath.Join(filepath.Dir(anchorPath), trimmed)), nil
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absPath), nil
}

func NormalizeVersionStoragePath(path, anchorConfigPath string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", errors.New("path is empty")
	}
	if isRuntimeVersionPath(trimmed) {
		return trimmed, nil
	}
	resolved, err := ResolveVersionPath(trimmed, anchorConfigPath)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(anchorConfigPath) == "" {
		return filepath.Clean(resolved), nil
	}
	anchorPath, err := resolveVersionAnchorPath(anchorConfigPath)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(filepath.Dir(anchorPath), resolved)
	if err != nil {
		return filepath.Clean(resolved), nil
	}
	return filepath.Clean(relative), nil
}

func DisplayVersionPath(path, anchorConfigPath string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return ""
	}
	if isRuntimeVersionPath(trimmed) {
		return trimmed
	}
	if !filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed)
	}
	normalized, err := NormalizeVersionStoragePath(trimmed, anchorConfigPath)
	if err != nil {
		return filepath.Clean(trimmed)
	}
	return normalized
}

func VersionPathCandidates(path, anchorConfigPath string) []string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, 3)
	add := func(candidate string) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			return
		}
		if _, ok := seen[candidate]; ok {
			return
		}
		seen[candidate] = struct{}{}
		out = append(out, candidate)
	}
	add(trimmed)
	if normalized, err := NormalizeVersionStoragePath(trimmed, anchorConfigPath); err == nil {
		add(normalized)
	}
	if resolved, err := ResolveVersionPath(trimmed, anchorConfigPath); err == nil {
		add(resolved)
	}
	return out
}

func VersionWithDisplayPath(item Version, anchorConfigPath string) Version {
	item.DisplayPath = DisplayVersionPath(item.Path, anchorConfigPath)
	return item
}

func VersionsWithDisplayPath(items []Version, anchorConfigPath string) []Version {
	if len(items) == 0 {
		return []Version{}
	}
	out := make([]Version, 0, len(items))
	for _, item := range items {
		out = append(out, VersionWithDisplayPath(item, anchorConfigPath))
	}
	return out
}

func (s *Store) ListVersionsByPaths(scope string, limit int, paths ...string) ([]Version, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is not initialized")
	}
	if len(paths) == 0 {
		return s.ListVersions(VersionFilter{Scope: scope, Limit: limit})
	}
	seenPaths := map[string]struct{}{}
	merged := make(map[int64]Version)
	for _, path := range paths {
		trimmed := strings.TrimSpace(path)
		if trimmed == "" {
			continue
		}
		if _, ok := seenPaths[trimmed]; ok {
			continue
		}
		seenPaths[trimmed] = struct{}{}
		items, err := s.ListVersions(VersionFilter{Scope: scope, Path: trimmed, Limit: limit})
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			merged[item.ID] = item
		}
	}
	out := make([]Version, 0, len(merged))
	for _, item := range merged {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID == out[j].ID {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) LatestVersionByPaths(scope string, paths ...string) (Version, error) {
	items, err := s.ListVersionsByPaths(scope, 1, paths...)
	if err != nil {
		return Version{}, err
	}
	if len(items) == 0 {
		return Version{}, nil
	}
	return items[0], nil
}
