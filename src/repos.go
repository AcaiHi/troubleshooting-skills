package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SkillRepo describes a discovered public OSS skill repository under the workspace root.
type SkillRepo struct {
	Name      string `json:"name"`
	SkillName string `json:"skill_name,omitempty"`
	Owner     string `json:"owner"`
	Repo      string `json:"repo"`
	FullName  string `json:"full_name"`
	Path      string `json:"path"`
	RemoteURL string `json:"remote_url"`
	HasSkill  bool   `json:"has_skill_md"`
	Private   bool   `json:"private"`
}

type rawCandidateRepo struct {
	dirName   string
	skillName string
	path      string
	owner     string
	repo      string
	remoteURL string
	hasSkill  bool
}

var errMissingDependency = errors.New("missing dependency")

func discoverRepos(runner commandRunner, root, ownerFilter string, offline bool) ([]SkillRepo, error) {
	if _, err := runner.LookPath("git"); err != nil {
		return nil, fmt.Errorf("%w: git not found on PATH", errMissingDependency)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("read workspace %q: %w", root, err)
	}

	var candidates []rawCandidateRepo
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		subPath := filepath.Join(root, entry.Name())
		// Verify this subdirectory is a git repository before running git inside it.
		if _, err := os.Stat(filepath.Join(subPath, ".git")); err != nil {
			continue
		}
		res, err := runner.Run(subPath, "git", "remote", "get-url", "origin")
		if err != nil {
			continue
		}
		remoteURL := strings.TrimSpace(res.Stdout)
		owner, repo, ok := parseGitHubRemote(remoteURL)
		if !ok {
			continue
		}
		skillName, hasSkill := readSkillName(filepath.Join(subPath, "SKILL.md"))
		candidates = append(candidates, rawCandidateRepo{
			dirName:   entry.Name(),
			skillName: skillName,
			path:      subPath,
			owner:     owner,
			repo:      repo,
			remoteURL: remoteURL,
			hasSkill:  hasSkill,
		})
	}

	targetOwner := strings.TrimSpace(ownerFilter)
	if targetOwner == "" && len(candidates) > 0 {
		distinct := distinctOwners(candidates)
		if len(distinct) == 1 {
			targetOwner = distinct[0]
		} else if len(distinct) > 1 && !offline {
			if _, err := runner.LookPath("gh"); err != nil {
				return nil, fmt.Errorf("%w: multiple GitHub owners found and gh is not on PATH; specify --owner", errMissingDependency)
			}
			res, err := runner.Run("", "gh", "api", "user", "--jq", ".login")
			if err != nil {
				return nil, fmt.Errorf("disambiguate owner via gh api user: %w", err)
			}
			targetOwner = strings.TrimSpace(res.Stdout)
		}
	}

	if !offline {
		if _, err := runner.LookPath("gh"); err != nil {
			return nil, fmt.Errorf("%w: gh not found on PATH (pass --offline to skip GitHub visibility checks)", errMissingDependency)
		}
	}

	var repos []SkillRepo
	for _, c := range candidates {
		if targetOwner != "" && !strings.EqualFold(c.owner, targetOwner) {
			continue
		}
		isPrivate := false
		if !offline {
			fullName := c.owner + "/" + c.repo
			res, err := runner.Run("", "gh", "repo", "view", fullName, "--json", "isPrivate")
			if err != nil {
				// Skip inaccessible or non-existent remotes cleanly unless gh fails unexpectedly.
				continue
			}
			var viewResp struct {
				IsPrivate bool `json:"isPrivate"`
			}
			if err := json.Unmarshal([]byte(res.Stdout), &viewResp); err != nil {
				continue
			}
			isPrivate = viewResp.IsPrivate
			if isPrivate {
				continue
			}
		}

		repos = append(repos, SkillRepo{
			Name:      c.dirName,
			SkillName: c.skillName,
			Owner:     c.owner,
			Repo:      c.repo,
			FullName:  c.owner + "/" + c.repo,
			Path:      c.path,
			RemoteURL: c.remoteURL,
			HasSkill:  c.hasSkill,
			Private:   isPrivate,
		})
	}

	sort.Slice(repos, func(i, j int) bool {
		return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
	})
	return repos, nil
}

func distinctOwners(candidates []rawCandidateRepo) []string {
	seen := make(map[string]string)
	for _, c := range candidates {
		low := strings.ToLower(c.owner)
		if _, ok := seen[low]; !ok {
			seen[low] = c.owner
		}
	}
	out := make([]string, 0, len(seen))
	for _, v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// parseGitHubRemote extracts (owner, repo) from SSH or HTTPS GitHub remote URLs.
func parseGitHubRemote(remoteURL string) (string, string, bool) {
	u := strings.TrimSpace(remoteURL)
	if u == "" {
		return "", "", false
	}

	var pathPart string
	switch {
	case strings.HasPrefix(u, "git@github.com:"):
		pathPart = strings.TrimPrefix(u, "git@github.com:")
	case strings.HasPrefix(u, "ssh://git@github.com/"):
		pathPart = strings.TrimPrefix(u, "ssh://git@github.com/")
	case strings.HasPrefix(u, "https://github.com/"):
		pathPart = strings.TrimPrefix(u, "https://github.com/")
	case strings.HasPrefix(u, "http://github.com/"):
		pathPart = strings.TrimPrefix(u, "http://github.com/")
	default:
		return "", "", false
	}

	pathPart = strings.TrimSuffix(pathPart, ".git")
	pathPart = strings.Trim(pathPart, "/")
	parts := strings.Split(pathPart, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func readSkillName(skillMDPath string) (string, bool) {
	data, err := os.ReadFile(skillMDPath)
	if err != nil {
		return "", false
	}
	text := normalizeLF(string(stripUTF8BOM(data)))
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", true
	}
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" {
			break
		}
		if strings.HasPrefix(trimmed, "name:") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "name:"))
			val = strings.Trim(val, `"'`)
			return val, true
		}
	}
	return "", true
}

func resolveSkillRepo(runner commandRunner, root, owner, skill string, offline bool) (SkillRepo, error) {
	target := strings.TrimSpace(skill)
	if target == "" {
		return SkillRepo{}, fmt.Errorf("skill name is required")
	}
	repos, err := discoverRepos(runner, root, owner, offline)
	if err != nil {
		return SkillRepo{}, err
	}
	for _, r := range repos {
		if strings.EqualFold(r.Name, target) ||
			strings.EqualFold(r.Repo, target) ||
			strings.EqualFold(r.FullName, target) ||
			(r.SkillName != "" && strings.EqualFold(r.SkillName, target)) {
			return r, nil
		}
	}
	return SkillRepo{}, fmt.Errorf("unknown or private skill %q in %s", target, root)
}
