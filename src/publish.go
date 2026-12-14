package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

type publishOutcome struct {
	Kind      string   `json:"kind"`
	Repo      string   `json:"repo"`
	Title     string   `json:"title"`
	Labels    []string `json:"labels"`
	URL       string   `json:"url,omitempty"`
	Head      string   `json:"head,omitempty"`
	Base      string   `json:"base,omitempty"`
	Draft     bool     `json:"draft,omitempty"`
	DryRun    bool     `json:"dry_run"`
	ScanClean bool     `json:"scan_clean"`
}

var errLintRejected = errors.New("pii or lint gate rejected")

func stripUTF8BOM(data []byte) []byte {
	return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
}

func normalizeLF(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// loadAndValidateBody reads raw bytes from bodyFile, strips an optional UTF-8 BOM,
// verifies valid UTF-8, and normalizes CRLF line endings to LF.
func loadAndValidateBody(bodyFile string) (string, error) {
	raw, err := os.ReadFile(bodyFile)
	if err != nil {
		return "", fmt.Errorf("read --body-file %q: %w", bodyFile, err)
	}
	raw = stripUTF8BOM(raw)
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("--body-file %q contains invalid UTF-8 bytes", bodyFile)
	}
	normalized := normalizeLF(string(raw))
	if strings.TrimSpace(normalized) == "" {
		return "", fmt.Errorf("--body-file %q is empty", bodyFile)
	}
	return normalized, nil
}

// prepareDraftFiles writes separate temp files for PII scanning (title + body)
// and gh submission (body only). The caller must invoke cleanup.
func prepareDraftFiles(title, body string) (scanPath string, bodyPath string, cleanup func(), err error) {
	if !utf8.ValidString(title) {
		return "", "", nil, fmt.Errorf("--title contains invalid UTF-8")
	}
	cleanTitle := strings.TrimSpace(normalizeLF(title))
	if cleanTitle == "" {
		return "", "", nil, fmt.Errorf("--title cannot be empty")
	}

	scanFile, err := os.CreateTemp("", "skill-ts-scan-*.md")
	if err != nil {
		return "", "", nil, fmt.Errorf("create temp scan file: %w", err)
	}
	scanPath = scanFile.Name()

	bodyFile, err := os.CreateTemp("", "skill-ts-body-*.md")
	if err != nil {
		_ = scanFile.Close()
		_ = os.Remove(scanPath)
		return "", "", nil, fmt.Errorf("create temp body file: %w", err)
	}
	bodyPath = bodyFile.Name()

	cleanup = func() {
		_ = os.Remove(scanPath)
		_ = os.Remove(bodyPath)
	}

	scanPayload := cleanTitle + "\n\n" + body
	if _, err := scanFile.WriteString(scanPayload); err != nil {
		_ = scanFile.Close()
		_ = bodyFile.Close()
		cleanup()
		return "", "", nil, fmt.Errorf("write temp scan file: %w", err)
	}
	if err := scanFile.Close(); err != nil {
		_ = bodyFile.Close()
		cleanup()
		return "", "", nil, fmt.Errorf("close temp scan file: %w", err)
	}

	if _, err := bodyFile.WriteString(body); err != nil {
		_ = bodyFile.Close()
		cleanup()
		return "", "", nil, fmt.Errorf("write temp body file: %w", err)
	}
	if err := bodyFile.Close(); err != nil {
		cleanup()
		return "", "", nil, fmt.Errorf("close temp body file: %w", err)
	}

	return scanPath, bodyPath, cleanup, nil
}

// runPIIGate runs skill-lint check --file <scanPath> --pii (adding --config only
// when piiConfig is explicitly provided). Returns exit code 1 on lint rejection
// or exit code 2 when skill-lint is missing or errors out.
func runPIIGate(runner commandRunner, scanPath, piiConfig string) (int, string, error) {
	if _, err := runner.LookPath("skill-lint"); err != nil {
		return 2, "", fmt.Errorf("%w: skill-lint not found on PATH", errMissingDependency)
	}

	args := []string{"check", "--file", scanPath, "--pii"}
	if strings.TrimSpace(piiConfig) != "" {
		args = append(args, "--config", strings.TrimSpace(piiConfig))
	}

	res, err := runner.Run("", "skill-lint", args...)
	if err != nil {
		msg := combineOutputs(res.Stdout, res.Stderr)
		code := res.ExitCode
		if code != 1 && code != 2 {
			code = 1
		}
		return code, msg, fmt.Errorf("%w: %s", errLintRejected, msg)
	}
	return 0, res.Stdout, nil
}

func runWorktreeLintGate(runner commandRunner, wtDir string) (int, string, error) {
	if _, err := runner.LookPath("skill-lint"); err != nil {
		return 2, "", fmt.Errorf("%w: skill-lint not found on PATH", errMissingDependency)
	}
	res, err := runner.Run("", "skill-lint", "check", wtDir, "--profile", "basic", "--no-git-log", "--strict")
	if err != nil {
		msg := combineOutputs(res.Stdout, res.Stderr)
		code := res.ExitCode
		if code != 1 && code != 2 {
			code = 1
		}
		return code, msg, fmt.Errorf("%w: worktree lint failed: %s", errLintRejected, msg)
	}
	return 0, res.Stdout, nil
}

func countCommitsAhead(runner commandRunner, gitDir, base, head string) (int, error) {
	revRange := base + ".." + head
	res, err := runner.Run(gitDir, "git", "rev-list", "--count", revRange)
	if err != nil {
		return 0, fmt.Errorf("git rev-list %s: %w", revRange, err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(res.Stdout))
	if err != nil {
		return 0, fmt.Errorf("parse commit count %q: %w", res.Stdout, err)
	}
	return n, nil
}

func submitIssue(runner commandRunner, repo SkillRepo, title, bodyFile string, labels []string, piiConfig string, dryRun bool) (publishOutcome, int, error) {
	body, err := loadAndValidateBody(bodyFile)
	if err != nil {
		return publishOutcome{}, 2, err
	}
	scanPath, tmpBodyPath, cleanup, err := prepareDraftFiles(title, body)
	if err != nil {
		return publishOutcome{}, 2, err
	}
	defer cleanup()

	if code, _, err := runPIIGate(runner, scanPath, piiConfig); err != nil {
		return publishOutcome{}, code, err
	}

	if len(labels) == 0 {
		labels = []string{"agent-feedback"}
	}

	out := publishOutcome{
		Kind:      "issue",
		Repo:      repo.FullName,
		Title:     strings.TrimSpace(normalizeLF(title)),
		Labels:    labels,
		DryRun:    dryRun,
		ScanClean: true,
	}

	if dryRun {
		return out, 0, nil
	}

	if _, err := runner.LookPath("gh"); err != nil {
		return publishOutcome{}, 2, fmt.Errorf("%w: gh not found on PATH", errMissingDependency)
	}

	args := []string{
		"issue", "create",
		"--repo", repo.FullName,
		"--title", out.Title,
		"--body-file", tmpBodyPath,
	}
	for _, lbl := range labels {
		args = append(args, "--label", lbl)
	}
	res, err := runner.Run(repo.Path, "gh", args...)
	if err != nil {
		return publishOutcome{}, 1, fmt.Errorf("gh issue create: %w", err)
	}
	out.URL = extractLastLine(res.Stdout)
	return out, 0, nil
}

func submitPR(runner commandRunner, repo SkillRepo, title, bodyFile, head, base string, labels []string, ready bool, wtDir, piiConfig string, dryRun bool) (publishOutcome, int, error) {
	if strings.TrimSpace(head) == "" {
		return publishOutcome{}, 2, fmt.Errorf("--head branch is required")
	}
	if strings.TrimSpace(base) == "" {
		base = "main"
	}

	body, err := loadAndValidateBody(bodyFile)
	if err != nil {
		return publishOutcome{}, 2, err
	}
	scanPath, tmpBodyPath, cleanup, err := prepareDraftFiles(title, body)
	if err != nil {
		return publishOutcome{}, 2, err
	}
	defer cleanup()

	if code, _, err := runPIIGate(runner, scanPath, piiConfig); err != nil {
		return publishOutcome{}, code, err
	}

	gitDir := repo.Path
	if strings.TrimSpace(wtDir) != "" {
		gitDir = strings.TrimSpace(wtDir)
		if code, _, err := runWorktreeLintGate(runner, gitDir); err != nil {
			return publishOutcome{}, code, err
		}
	}

	ahead, err := countCommitsAhead(runner, gitDir, base, head)
	if err != nil {
		return publishOutcome{}, 1, err
	}
	if ahead <= 0 {
		return publishOutcome{}, 1, fmt.Errorf("branch %q has 0 commits ahead of %q; commit fix before creating PR", head, base)
	}

	if len(labels) == 0 {
		labels = []string{"agent-patch"}
	}

	out := publishOutcome{
		Kind:      "pr",
		Repo:      repo.FullName,
		Title:     strings.TrimSpace(normalizeLF(title)),
		Labels:    labels,
		Head:      head,
		Base:      base,
		Draft:     !ready,
		DryRun:    dryRun,
		ScanClean: true,
	}

	if dryRun {
		return out, 0, nil
	}

	if _, err := runner.LookPath("gh"); err != nil {
		return publishOutcome{}, 2, fmt.Errorf("%w: gh not found on PATH", errMissingDependency)
	}

	if _, err := runner.Run(gitDir, "git", "push", "-u", "origin", head); err != nil {
		return publishOutcome{}, 1, fmt.Errorf("git push branch %q: %w", head, err)
	}

	args := []string{
		"pr", "create",
		"--repo", repo.FullName,
		"--title", out.Title,
		"--body-file", tmpBodyPath,
		"--head", head,
		"--base", base,
	}
	if !ready {
		args = append(args, "--draft")
	}
	for _, lbl := range labels {
		args = append(args, "--label", lbl)
	}
	res, err := runner.Run(gitDir, "gh", args...)
	if err != nil {
		return publishOutcome{}, 1, fmt.Errorf("gh pr create: %w", err)
	}
	out.URL = extractLastLine(res.Stdout)
	return out, 0, nil
}

func combineOutputs(a, b string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	switch {
	case a != "" && b != "":
		return a + "\n" + b
	case b != "":
		return b
	default:
		return a
	}
}

func extractLastLine(s string) string {
	s = strings.TrimSpace(normalizeLF(s))
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			return line
		}
	}
	return ""
}
