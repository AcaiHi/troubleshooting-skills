package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorktreeOpenAndCloseIsolation(t *testing.T) {
	installTestStubs(t, true, true)
	ws := t.TempDir()
	repoDir := createTestSkillRepo(t, ws, "fixable-skill", "git@github.com:AcaiHi/fixable-skill.git", "fixable-skill")

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"worktree", "open", "fixable-skill", "--root", ws, "--branch", "ts/test-fix", "--json"}, &stdout, &stderr, osRunner{})
	if code != 0 {
		t.Fatalf("worktree open failed (%d): %s", code, stderr.String())
	}

	var openRes worktreeOpenResult
	if err := json.Unmarshal(stdout.Bytes(), &openRes); err != nil {
		t.Fatalf("decode open result: %v", err)
	}
	if openRes.Branch != "ts/test-fix" {
		t.Fatalf("unexpected branch: %q", openRes.Branch)
	}
	if _, err := os.Stat(filepath.Join(openRes.WorktreePath, "SKILL.md")); err != nil {
		t.Fatalf("expected SKILL.md inside worktree %s: %v", openRes.WorktreePath, err)
	}

	// Modify file inside worktree and verify main repo stays clean.
	if err := os.WriteFile(filepath.Join(openRes.WorktreePath, "fix.txt"), []byte("patched\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repoDir, "fix.txt")); !os.IsNotExist(err) {
		t.Fatalf("main repo must remain untouched when editing worktree")
	}

	// Verify main repo is still on branch main.
	runner := osRunner{}
	res, err := runner.Run(repoDir, "git", "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || strings.TrimSpace(res.Stdout) != "main" {
		t.Fatalf("expected main repo on main, got %q (%v)", res.Stdout, err)
	}

	// Close worktree and delete temp branch.
	stdout.Reset()
	stderr.Reset()
	code = runCLI([]string{"worktree", "close", "fixable-skill", "--root", ws, "--path", openRes.WorktreePath, "--delete-branch"}, &stdout, &stderr, osRunner{})
	if code != 0 {
		t.Fatalf("worktree close failed (%d): %s", code, stderr.String())
	}
	if _, err := os.Stat(openRes.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("worktree dir %s still exists after close", openRes.WorktreePath)
	}

	// Confirm branch ts/test-fix was deleted.
	if _, err := runner.Run(repoDir, "git", "rev-parse", "--verify", "ts/test-fix"); err == nil {
		t.Fatalf("expected branch ts/test-fix to be deleted")
	}
}
