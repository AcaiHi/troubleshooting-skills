package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("SKILL_TS_TEST_STUB") == "1" {
		os.Exit(runStubExecutable(os.Args))
	}
	os.Exit(m.Run())
}

func runStubExecutable(args []string) int {
	base := strings.ToLower(filepath.Base(args[0]))
	base = strings.TrimSuffix(base, ".exe")

	switch base {
	case "skill-lint":
		return runStubSkillLint(args[1:])
	case "gh":
		return runStubGH(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "unknown stub executable: %s\n", base)
		return 2
	}
}

func runStubSkillLint(args []string) int {
	if logPath := os.Getenv("SKILL_TS_TEST_LINT_LOG"); logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err == nil {
			_, _ = fmt.Fprintln(f, strings.Join(args, " "))
			_ = f.Close()
		}
	}

	if len(args) == 0 || args[0] != "check" {
		return 2
	}

	var filePath, configPath, dirPath string
	pii := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--file":
			if i+1 >= len(args) {
				return 2
			}
			i++
			filePath = args[i]
		case "--config":
			if i+1 >= len(args) {
				return 2
			}
			i++
			configPath = args[i]
		case "--pii":
			pii = true
		case "--profile", "--no-git-log", "--strict":
			if args[i] == "--profile" && i+1 < len(args) {
				i++
			}
		default:
			if !strings.HasPrefix(args[i], "-") && dirPath == "" {
				dirPath = args[i]
			}
		}
	}

	if configPath != "" {
		if _, err := os.Stat(configPath); err != nil {
			fmt.Fprintf(os.Stderr, "skill-lint: cannot read config %s: %v\n", configPath, err)
			return 2
		}
	}
	if globalCfg := os.Getenv("SKILL_LINT_CONFIG"); globalCfg != "" && configPath == "" {
		if _, err := os.Stat(globalCfg); err != nil {
			fmt.Fprintf(os.Stderr, "skill-lint: cannot read SKILL_LINT_CONFIG %s: %v\n", globalCfg, err)
			return 2
		}
	}

	if dirPath != "" {
		// Worktree check mode: fail if marker file BAD_WORKTREE.txt exists.
		if _, err := os.Stat(filepath.Join(dirPath, "BAD_WORKTREE.txt")); err == nil {
			fmt.Fprintln(os.Stderr, "G1/no-local-abs-path BAD_WORKTREE.txt:1: simulated lint failure")
			return 1
		}
		fmt.Println("PASS")
		return 0
	}

	if filePath == "" {
		return 2
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "skill-lint: read %s: %v\n", filePath, err)
		return 2
	}
	text := string(data)

	if pii {
		reEmail := regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
		for _, m := range reEmail.FindAllString(text, -1) {
			low := strings.ToLower(m)
			if strings.HasSuffix(low, "@example.com") || strings.HasSuffix(low, "@example.org") {
				continue
			}
			fmt.Fprintf(os.Stderr, "%s:1: [G1/no-pii-email] email address found\n", filePath)
			return 1
		}
		rePhone := regexp.MustCompile(`(?:^|[^\dA-Za-z])09\d{2}[-\s]?\d{3}[-\s]?\d{3}(?:$|[^\dA-Za-z])`)
		if rePhone.MatchString(text) {
			fmt.Fprintf(os.Stderr, "%s:1: [G1/no-pii-phone] phone number found\n", filePath)
			return 1
		}
		if terms := os.Getenv("SKILL_TS_TEST_BANNED"); terms != "" {
			for _, term := range strings.Split(terms, ",") {
				term = strings.TrimSpace(term)
				if term != "" && strings.Contains(strings.ToLower(text), strings.ToLower(term)) {
					fmt.Fprintf(os.Stderr, "%s:1: [G1/no-private-skill-ref] banned term %q found\n", filePath, term)
					return 1
				}
			}
		}
	}

	fmt.Println("PASS")
	return 0
}

func runStubGH(args []string) int {
	if logPath := os.Getenv("SKILL_TS_TEST_GH_LOG"); logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err == nil {
			_, _ = fmt.Fprintln(f, strings.Join(args, " "))
			_ = f.Close()
		}
	}

	if len(args) >= 2 && args[0] == "api" && args[1] == "user" {
		login := os.Getenv("SKILL_TS_TEST_GH_USER")
		if login == "" {
			login = "AcaiHi"
		}
		fmt.Println(login)
		return 0
	}

	if len(args) >= 3 && args[0] == "repo" && args[1] == "view" {
		repoName := args[2]
		privSet := strings.Split(os.Getenv("SKILL_TS_TEST_PRIVATE_REPOS"), ",")
		isPriv := false
		for _, p := range privSet {
			if strings.EqualFold(strings.TrimSpace(p), repoName) {
				isPriv = true
				break
			}
		}
		_ = json.NewEncoder(os.Stdout).Encode(map[string]bool{"isPrivate": isPriv})
		return 0
	}

	if len(args) >= 2 && args[0] == "issue" && args[1] == "create" {
		if copyPath := os.Getenv("SKILL_TS_TEST_CAPTURED_BODY"); copyPath != "" {
			for i := 0; i < len(args)-1; i++ {
				if args[i] == "--body-file" {
					if b, err := os.ReadFile(args[i+1]); err == nil {
						_ = os.WriteFile(copyPath, b, 0o600)
					}
				}
			}
		}
		fmt.Println("https://github.com/AcaiHi/sample-skill/issues/42")
		return 0
	}

	if len(args) >= 2 && args[0] == "pr" && args[1] == "create" {
		if copyPath := os.Getenv("SKILL_TS_TEST_CAPTURED_BODY"); copyPath != "" {
			for i := 0; i < len(args)-1; i++ {
				if args[i] == "--body-file" {
					if b, err := os.ReadFile(args[i+1]); err == nil {
						_ = os.WriteFile(copyPath, b, 0o600)
					}
				}
			}
		}
		fmt.Println("https://github.com/AcaiHi/sample-skill/pull/99")
		return 0
	}

	return 1
}

// installTestStubs copies the current test binary as skill-lint and gh into a
// dedicated bin directory and updates PATH + SKILL_TS_TEST_STUB=1 for the test.
func installTestStubs(t *testing.T, includeLint, includeGH bool) string {
	t.Helper()
	exePath, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	binDir := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	copyStub := func(name string) {
		dst := filepath.Join(binDir, name+ext)
		src, err := os.Open(exePath)
		if err != nil {
			t.Fatalf("open test exe: %v", err)
		}
		defer src.Close()
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			t.Fatalf("create stub %s: %v", dst, err)
		}
		if _, err := io.Copy(out, src); err != nil {
			_ = out.Close()
			t.Fatalf("copy stub %s: %v", dst, err)
		}
		if err := out.Close(); err != nil {
			t.Fatalf("close stub %s: %v", dst, err)
		}
	}
	if includeLint {
		copyStub("skill-lint")
	}
	if includeGH {
		copyStub("gh")
	}

	t.Setenv("SKILL_TS_TEST_STUB", "1")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return binDir
}

// createTestSkillRepo creates a real git repository inside wsDir/name with an origin remote
// and an initial commit on branch main.
func createTestSkillRepo(t *testing.T, wsDir, dirName, remoteURL, skillMDName string) string {
	t.Helper()
	repoDir := filepath.Join(wsDir, dirName)
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runner := osRunner{}
	mustGit := func(args ...string) {
		t.Helper()
		if _, err := runner.Run(repoDir, "git", args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	mustGit("init", "-b", "main")
	mustGit("config", "user.name", "Tester")
	mustGit("config", "user.email", "tester@example.com")
	if remoteURL != "" {
		mustGit("remote", "add", "origin", remoteURL)
	}
	content := "# Sample\n"
	if skillMDName != "" {
		content = fmt.Sprintf("---\nname: %s\ndescription: Sample skill for tests.\n---\n\n# Sample\n", skillMDName)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "SKILL.md"), []byte(content), 0o600); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}
	mustGit("add", "SKILL.md")
	mustGit("commit", "-m", "init")
	return repoDir
}
