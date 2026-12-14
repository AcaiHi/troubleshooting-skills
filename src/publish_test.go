package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIssueRejectsPIIAndNeverCallsGH(t *testing.T) {
	installTestStubs(t, true, true)
	ghLog := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("SKILL_TS_TEST_GH_LOG", ghLog)
	t.Setenv("SKILL_TS_TEST_BANNED", "internal-secret-codename")

	ws := t.TempDir()
	createTestSkillRepo(t, ws, "sample-skill", "git@github.com:AcaiHi/sample-skill.git", "sample-skill")

	cases := []struct {
		name  string
		title string
		body  string
	}{
		{
			name:  "real email in body",
			title: "Workaround for sample-skill",
			body:  "Contact researcher@real-domain.org for logs.\n",
		},
		{
			name:  "taiwan mobile in body",
			title: "Workaround for sample-skill",
			body:  "Call 0912-345-678 for help.\n",
		},
		{
			name:  "pii in title",
			title: "Bug reported by alice.real@corp.example.tw",
			body:  "Clean body text.\n",
		},
		{
			name:  "banned term in body",
			title: "Workaround",
			body:  "Failed inside internal-secret-codename pipeline.\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(ghLog)
			bodyPath := filepath.Join(t.TempDir(), "body.md")
			if err := os.WriteFile(bodyPath, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer
			code := runCLI([]string{
				"issue", "sample-skill",
				"--root", ws,
				"--title", tc.title,
				"--body-file", bodyPath,
			}, &stdout, &stderr, osRunner{})

			if code != 1 {
				t.Fatalf("expected exit code 1 on PII rejection, got %d (stderr=%s)", code, stderr.String())
			}

			// Verify gh issue create was NEVER invoked (only repo view during discovery).
			logData, _ := os.ReadFile(ghLog)
			if strings.Contains(string(logData), "issue create") {
				t.Fatalf("gh issue create was called despite PII rejection! log:\n%s", string(logData))
			}
		})
	}
}

func TestIssueUTF8BOMAndCRLFNormalization(t *testing.T) {
	installTestStubs(t, true, true)
	capturedBody := filepath.Join(t.TempDir(), "captured.md")
	lintLog := filepath.Join(t.TempDir(), "lint.log")
	ghLog := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("SKILL_TS_TEST_CAPTURED_BODY", capturedBody)
	t.Setenv("SKILL_TS_TEST_LINT_LOG", lintLog)
	t.Setenv("SKILL_TS_TEST_GH_LOG", ghLog)

	ws := t.TempDir()
	createTestSkillRepo(t, ws, "sample-skill", "git@github.com:AcaiHi/sample-skill.git", "sample-skill")

	// Write UTF-8 BOM + Traditional Chinese + CRLF.
	bodyPath := filepath.Join(t.TempDir(), "body.md")
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte("實測繞路步驟：\r\n1. 先執行 `--help` 確認參數。\r\n")...)
	if err := os.WriteFile(bodyPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"issue", "sample-skill",
		"--root", ws,
		"--title", "繁體中文測試標題",
		"--body-file", bodyPath,
	}, &stdout, &stderr, osRunner{})

	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr=%s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "[skill-ts] Issue created: https://github.com/AcaiHi/sample-skill/issues/42") {
		t.Fatalf("unexpected 1-line footer: %q", stdout.String())
	}

	gotBody, err := os.ReadFile(capturedBody)
	if err != nil {
		t.Fatalf("read captured body: %v", err)
	}
	if bytes.HasPrefix(gotBody, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("BOM was not stripped from gh body file")
	}
	if bytes.Contains(gotBody, []byte("\r\n")) {
		t.Fatalf("CRLF was not normalized to LF in gh body file")
	}
	if strings.Contains(string(gotBody), "繁體中文測試標題") {
		t.Fatalf("gh body file must contain body only, not title")
	}

	// Ensure --config was NOT passed when --pii-config was omitted.
	lintLogBytes, _ := os.ReadFile(lintLog)
	if strings.Contains(string(lintLogBytes), "--config") {
		t.Fatalf("unexpected --config flag when --pii-config was omitted: %s", string(lintLogBytes))
	}

	// Ensure default label agent-feedback was passed.
	ghLogBytes, _ := os.ReadFile(ghLog)
	if !strings.Contains(string(ghLogBytes), "--label agent-feedback") {
		t.Fatalf("expected default label agent-feedback in gh args: %s", string(ghLogBytes))
	}
}

func TestIssueInvalidUTF8Rejected(t *testing.T) {
	installTestStubs(t, true, true)
	ws := t.TempDir()
	createTestSkillRepo(t, ws, "sample-skill", "git@github.com:AcaiHi/sample-skill.git", "sample-skill")

	badPath := filepath.Join(t.TempDir(), "bad-utf8.md")
	if err := os.WriteFile(badPath, []byte{0xFF, 0xFE, 0x00, 0x61}, 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"issue", "sample-skill",
		"--root", ws,
		"--title", "Bad encoding",
		"--body-file", badPath,
	}, &stdout, &stderr, osRunner{})
	if code != 2 {
		t.Fatalf("expected exit 2 for invalid UTF-8, got %d (stderr=%s)", code, stderr.String())
	}
}

func TestIssueMissingSkillLintAbortsExit2(t *testing.T) {
	// Install only gh, NOT skill-lint. Set isolated PATH containing only stub gh + system git.
	binDir := installTestStubs(t, false, true)
	// Restrict PATH strictly to binDir so any global skill-lint is invisible.
	t.Setenv("PATH", binDir)

	// Build a minimal runner that delegates git via full lookPath while testing missing skill-lint.
	fake := &mockRunner{
		missing: map[string]bool{"skill-lint": true},
		outputs: map[string]cmdResult{
			"git remote get-url origin": {Stdout: "git@github.com:AcaiHi/sample-skill.git\n"},
			"gh repo view":              {Stdout: `{"isPrivate":false}`},
		},
	}

	ws := t.TempDir()
	repoDir := filepath.Join(ws, "sample-skill")
	if err := os.MkdirAll(filepath.Join(repoDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	bodyPath := filepath.Join(t.TempDir(), "body.md")
	if err := os.WriteFile(bodyPath, []byte("Clean workaround body.\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"issue", "sample-skill",
		"--root", ws,
		"--title", "Workaround",
		"--body-file", bodyPath,
	}, &stdout, &stderr, fake)
	if code != 2 {
		t.Fatalf("expected exit 2 when skill-lint is missing, got %d (stderr=%s)", code, stderr.String())
	}
	for _, call := range fake.calls {
		if strings.HasPrefix(call, "gh issue create") {
			t.Fatalf("gh issue create must not run when skill-lint is missing")
		}
	}
}

func TestPRChecksAheadCommitsWorktreeLintAndPushes(t *testing.T) {
	installTestStubs(t, true, true)
	ghLog := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("SKILL_TS_TEST_GH_LOG", ghLog)

	// Create bare remote repo so git push -u origin <branch> works offline for real!
	bareRemote := filepath.Join(t.TempDir(), "remote.git")
	runner := osRunner{}
	if _, err := runner.Run("", "git", "init", "--bare", bareRemote); err != nil {
		t.Fatalf("git init --bare: %v", err)
	}

	ws := t.TempDir()
	repoDir := createTestSkillRepo(t, ws, "sample-skill", "git@github.com:AcaiHi/sample-skill.git", "sample-skill")
	// Add bareRemote as a second pushurl or temporarily test via mockRunner for git push + real worktree!
	// Wait: discoverRepos checks origin URL is GitHub, so we configure origin url = GitHub AND origin pushurl = bareRemote!
	if _, err := runner.Run(repoDir, "git", "remote", "set-url", "--push", "origin", bareRemote); err != nil {
		t.Fatalf("set pushurl: %v", err)
	}

	// Open real worktree.
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"worktree", "open", "sample-skill", "--root", ws, "--branch", "ts/sample-fix", "--json"}, &stdout, &stderr, runner)
	if code != 0 {
		t.Fatalf("worktree open failed: %s", stderr.String())
	}
	var wtRes worktreeOpenResult
	if err := json.Unmarshal(stdout.Bytes(), &wtRes); err != nil {
		t.Fatal(err)
	}

	bodyPath := filepath.Join(t.TempDir(), "pr-body.md")
	if err := os.WriteFile(bodyPath, []byte("Real Case\nSolution\nReal-World Effect\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Zero commits ahead of main must fail with exit 1!
	stdout.Reset()
	stderr.Reset()
	code = runCLI([]string{
		"pr", "sample-skill",
		"--root", ws,
		"--title", "fix: zero commits check",
		"--body-file", bodyPath,
		"--head", "ts/sample-fix",
		"--worktree", wtRes.WorktreePath,
	}, &stdout, &stderr, runner)
	if code != 1 {
		t.Fatalf("expected exit 1 on 0 commits ahead, got %d (stderr=%s)", code, stderr.String())
	}

	// 2. Worktree lint failure (BAD_WORKTREE.txt) must abort before push.
	if err := os.WriteFile(filepath.Join(wtRes.WorktreePath, "BAD_WORKTREE.txt"), []byte("bad\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(wtRes.WorktreePath, "git", "add", "BAD_WORKTREE.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(wtRes.WorktreePath, "git", "commit", "-m", "fix: bad"); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = runCLI([]string{
		"pr", "sample-skill",
		"--root", ws,
		"--title", "fix: bad worktree lint",
		"--body-file", bodyPath,
		"--head", "ts/sample-fix",
		"--worktree", wtRes.WorktreePath,
	}, &stdout, &stderr, runner)
	if code != 1 {
		t.Fatalf("expected exit 1 on worktree lint failure, got %d (stderr=%s)", code, stderr.String())
	}

	// 3. Clean commit succeeds, pushes to bareRemote, and calls gh pr create --draft --label agent-patch.
	_ = os.Remove(filepath.Join(wtRes.WorktreePath, "BAD_WORKTREE.txt"))
	if err := os.WriteFile(filepath.Join(wtRes.WorktreePath, "clean.txt"), []byte("good\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(wtRes.WorktreePath, "git", "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(wtRes.WorktreePath, "git", "commit", "-m", "fix: clean patch"); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	code = runCLI([]string{
		"pr", "sample-skill",
		"--root", ws,
		"--title", "fix: clean patch",
		"--body-file", bodyPath,
		"--head", "ts/sample-fix",
		"--worktree", wtRes.WorktreePath,
	}, &stdout, &stderr, runner)
	if code != 0 {
		t.Fatalf("expected exit 0 on valid PR, got %d (stderr=%s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "[skill-ts] PR created (draft): https://github.com/AcaiHi/sample-skill/pull/99") {
		t.Fatalf("unexpected PR output: %q", stdout.String())
	}

	ghLogBytes, _ := os.ReadFile(ghLog)
	logStr := string(ghLogBytes)
	if !strings.Contains(logStr, "--draft") || !strings.Contains(logStr, "--label agent-patch") {
		t.Fatalf("expected --draft and --label agent-patch in gh log: %s", logStr)
	}

	// Verify branch actually arrived in bareRemote!
	if _, err := runner.Run("", "git", "--git-dir", bareRemote, "rev-parse", "--verify", "refs/heads/ts/sample-fix"); err != nil {
		t.Fatalf("expected pushed branch in bare remote: %v", err)
	}
}
