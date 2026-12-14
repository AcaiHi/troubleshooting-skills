package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// userConfig models the optional local user configuration JSON file.
type userConfig struct {
	WorkspaceRoot string `json:"workspace_root"`
	Owner         string `json:"owner"`
}

type resolvedSettings struct {
	WorkspaceRoot string
	Owner         string
}

// resolveSettings resolves workspace root and owner filter following precedence:
// Workspace: --root -> SKILL_TS_WORKSPACE -> SKILL_TS_CONFIG / UserConfigDir/skill-ts/config.json -> cwd / git root parent.
// Owner:     --owner -> SKILL_TS_OWNER -> config owner -> (inferred later from remotes / gh api user).
func resolveSettings(rootFlag, ownerFlag string) (resolvedSettings, error) {
	cfg, err := loadUserConfig()
	if err != nil {
		return resolvedSettings{}, err
	}

	root := strings.TrimSpace(rootFlag)
	if root == "" {
		root = strings.TrimSpace(os.Getenv("SKILL_TS_WORKSPACE"))
	}
	if root == "" {
		root = strings.TrimSpace(cfg.WorkspaceRoot)
	}
	if root == "" {
		root, err = inferFallbackRoot()
		if err != nil {
			return resolvedSettings{}, err
		}
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return resolvedSettings{}, fmt.Errorf("resolve workspace root %q: %w", root, err)
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return resolvedSettings{}, fmt.Errorf("workspace root %q: %w", absRoot, err)
	}
	if !info.IsDir() {
		return resolvedSettings{}, fmt.Errorf("workspace root %q is not a directory", absRoot)
	}

	owner := strings.TrimSpace(ownerFlag)
	if owner == "" {
		owner = strings.TrimSpace(os.Getenv("SKILL_TS_OWNER"))
	}
	if owner == "" {
		owner = strings.TrimSpace(cfg.Owner)
	}

	return resolvedSettings{
		WorkspaceRoot: absRoot,
		Owner:         owner,
	}, nil
}

func loadUserConfig() (userConfig, error) {
	explicitPath := strings.TrimSpace(os.Getenv("SKILL_TS_CONFIG"))
	if explicitPath != "" {
		return readConfigFile(explicitPath, true)
	}

	cfgDir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(cfgDir) == "" {
		return userConfig{}, nil
	}
	defaultPath := filepath.Join(cfgDir, "skill-ts", "config.json")
	return readConfigFile(defaultPath, false)
}

func readConfigFile(path string, required bool) (userConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !required {
			return userConfig{}, nil
		}
		return userConfig{}, fmt.Errorf("read config %q: %w", path, err)
	}
	// Strip optional UTF-8 BOM.
	data = stripUTF8BOM(data)
	var cfg userConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return userConfig{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	return cfg, nil
}

// inferFallbackRoot returns the parent directory if cwd is inside a git repo,
// otherwise cwd itself. It inspects .git markers directly in Go without running
// git on a parent workspace directory.
func inferFallbackRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	dir := cwd
	for {
		gitMarker := filepath.Join(dir, ".git")
		if _, err := os.Stat(gitMarker); err == nil {
			parent := filepath.Dir(dir)
			if parent != "" && parent != dir {
				return parent, nil
			}
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return cwd, nil
}
