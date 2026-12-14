package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type worktreeOpenResult struct {
	Skill        string `json:"skill"`
	RepoPath     string `json:"repo_path"`
	WorktreePath string `json:"worktree_path"`
	Branch       string `json:"branch"`
	Base         string `json:"base"`
}

type worktreeCloseResult struct {
	Skill         string `json:"skill"`
	RepoPath      string `json:"repo_path"`
	WorktreePath  string `json:"worktree_path"`
	DeletedBranch string `json:"deleted_branch,omitempty"`
}

func openWorktree(runner commandRunner, repo SkillRepo, branchName string) (worktreeOpenResult, error) {
	branch := strings.TrimSpace(branchName)
	if branch == "" {
		branch = fmt.Sprintf("ts/%s-%s", sanitizeBranchSegment(repo.Name), time.Now().Format("20060102-150405"))
	}

	baseRef := "main"
	if _, err := runner.Run(repo.Path, "git", "rev-parse", "--verify", "main"); err != nil {
		baseRef = "HEAD"
	}

	wtDir, err := os.MkdirTemp("", fmt.Sprintf("skill-ts-%s-*", sanitizeBranchSegment(repo.Name)))
	if err != nil {
		return worktreeOpenResult{}, fmt.Errorf("create temp worktree dir: %w", err)
	}

	if _, err := runner.Run(repo.Path, "git", "worktree", "add", "-b", branch, wtDir, baseRef); err != nil {
		_ = os.RemoveAll(wtDir)
		return worktreeOpenResult{}, fmt.Errorf("git worktree add: %w", err)
	}

	return worktreeOpenResult{
		Skill:        repo.Name,
		RepoPath:     repo.Path,
		WorktreePath: wtDir,
		Branch:       branch,
		Base:         baseRef,
	}, nil
}

func closeWorktree(runner commandRunner, repo SkillRepo, wtPath string, deleteBranch bool) (worktreeCloseResult, error) {
	wtPath = strings.TrimSpace(wtPath)
	if wtPath == "" {
		return worktreeCloseResult{}, fmt.Errorf("--path is required")
	}

	var branchToDelete string
	if deleteBranch {
		if res, err := runner.Run(wtPath, "git", "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
			b := strings.TrimSpace(res.Stdout)
			if b != "" && b != "HEAD" && b != "main" && b != "master" {
				branchToDelete = b
			}
		}
	}

	if _, err := runner.Run(repo.Path, "git", "worktree", "remove", "--force", wtPath); err != nil {
		return worktreeCloseResult{}, fmt.Errorf("git worktree remove: %w", err)
	}
	_, _ = runner.Run(repo.Path, "git", "worktree", "prune")

	deletedBranch := ""
	if deleteBranch && branchToDelete != "" {
		if _, err := runner.Run(repo.Path, "git", "branch", "-D", branchToDelete); err != nil {
			return worktreeCloseResult{}, fmt.Errorf("delete branch %q: %w", branchToDelete, err)
		}
		deletedBranch = branchToDelete
	}

	return worktreeCloseResult{
		Skill:         repo.Name,
		RepoPath:      repo.Path,
		WorktreePath:  wtPath,
		DeletedBranch: deletedBranch,
	}, nil
}

func sanitizeBranchSegment(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "skill"
	}
	return out
}
