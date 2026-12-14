package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestParseGitHubRemote(t *testing.T) {
	cases := []struct {
		url   string
		owner string
		repo  string
		ok    bool
	}{
		{"git@github.com:AcaiHi/parsing-sessions.git", "AcaiHi", "parsing-sessions", true},
		{"git@github.com:AcaiHi/designing-skills", "AcaiHi", "designing-skills", true},
		{"ssh://git@github.com/AcaiHi/troubleshooting-skills.git", "AcaiHi", "troubleshooting-skills", true},
		{"https://github.com/AcaiHi/dreaming-skills.git", "AcaiHi", "dreaming-skills", true},
		{"https://github.com/AcaiHi/writing-thesis", "AcaiHi", "writing-thesis", true},
		{"git@gitlab.com:AcaiHi/other.git", "", "", false},
		{"/tmp/local-bare-repo.git", "", "", false},
		{"", "", "", false},
	}

	for _, tc := range cases {
		owner, repo, ok := parseGitHubRemote(tc.url)
		if ok != tc.ok || owner != tc.owner || repo != tc.repo {
			t.Errorf("parseGitHubRemote(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.url, owner, repo, ok, tc.owner, tc.repo, tc.ok)
		}
	}
}

func TestDiscoverReposExcludesPrivateAndNonOwner(t *testing.T) {
	installTestStubs(t, true, true)
	t.Setenv("SKILL_TS_TEST_GH_USER", "AcaiHi")
	t.Setenv("SKILL_TS_TEST_PRIVATE_REPOS", "AcaiHi/secret-skill")

	ws := t.TempDir()
	createTestSkillRepo(t, ws, "alpha-skill", "git@github.com:AcaiHi/alpha-skill.git", "alpha-skill")
	createTestSkillRepo(t, ws, "secret-skill", "git@github.com:AcaiHi/secret-skill.git", "secret-skill")
	createTestSkillRepo(t, ws, "third-party", "https://github.com/someone-else/third-party.git", "third-party")
	createTestSkillRepo(t, ws, "gitlab-repo", "git@gitlab.com:AcaiHi/gitlab-repo.git", "gitlab-repo")
	// Plain non-git directory should be ignored.
	if err := os.MkdirAll(filepath.Join(ws, "plain-notes"), 0o755); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"repos", "--root", ws, "--json"}, &stdout, &stderr, osRunner{})
	if code != 0 {
		t.Fatalf("repos failed (code %d): %s", code, stderr.String())
	}

	var repos []SkillRepo
	if err := json.Unmarshal(stdout.Bytes(), &repos); err != nil {
		t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
	}
	if len(repos) != 1 || repos[0].Name != "alpha-skill" || repos[0].FullName != "AcaiHi/alpha-skill" {
		t.Fatalf("unexpected repos: %+v", repos)
	}
}

func TestDiscoverReposOfflineAndSkillNameFallback(t *testing.T) {
	ws := t.TempDir()
	createTestSkillRepo(t, ws, "my-folder", "git@github.com:AcaiHi/custom-repo.git", "custom-skill-name")

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"repos", "--root", ws, "--offline", "--json"}, &stdout, &stderr, osRunner{})
	if code != 0 {
		t.Fatalf("repos --offline failed (code %d): %s", code, stderr.String())
	}

	var repos []SkillRepo
	if err := json.Unmarshal(stdout.Bytes(), &repos); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if len(repos) != 1 || repos[0].SkillName != "custom-skill-name" {
		t.Fatalf("unexpected offline repos: %+v", repos)
	}

	resolved, err := resolveSkillRepo(osRunner{}, ws, "", "custom-skill-name", true)
	if err != nil || resolved.Repo != "custom-repo" {
		t.Fatalf("resolveSkillRepo by SKILL.md name failed: %+v, err=%v", resolved, err)
	}
}

func TestConfigPrecedenceAndInferFallbackRoot(t *testing.T) {
	ws := t.TempDir()
	repoDir := createTestSkillRepo(t, ws, "demo-skill", "git@github.com:AcaiHi/demo-skill.git", "demo-skill")

	cfgWS := t.TempDir()
	cfgPath := filepath.Join(t.TempDir(), "cfg.json")
	cfgJSON := `{"workspace_root": "` + filepath.ToSlash(cfgWS) + `", "owner": "CfgOwner"}`
	if err := os.WriteFile(cfgPath, []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SKILL_TS_CONFIG", cfgPath)
	t.Setenv("SKILL_TS_WORKSPACE", "")
	t.Setenv("SKILL_TS_OWNER", "")

	// Config used when flag & env are unset.
	s, err := resolveSettings("", "")
	if err != nil {
		t.Fatalf("resolveSettings config: %v", err)
	}
	if s.WorkspaceRoot != cfgWS || s.Owner != "CfgOwner" {
		t.Fatalf("got %+v, want ws=%s owner=CfgOwner", s, cfgWS)
	}

	// Env overrides config.
	envWS := t.TempDir()
	t.Setenv("SKILL_TS_WORKSPACE", envWS)
	t.Setenv("SKILL_TS_OWNER", "EnvOwner")
	s, err = resolveSettings("", "")
	if err != nil {
		t.Fatalf("resolveSettings env: %v", err)
	}
	if s.WorkspaceRoot != envWS || s.Owner != "EnvOwner" {
		t.Fatalf("got %+v, want ws=%s owner=EnvOwner", s, envWS)
	}

	// Flag overrides env.
	s, err = resolveSettings(ws, "FlagOwner")
	if err != nil {
		t.Fatalf("resolveSettings flag: %v", err)
	}
	if s.WorkspaceRoot != ws || s.Owner != "FlagOwner" {
		t.Fatalf("got %+v, want ws=%s owner=FlagOwner", s, ws)
	}

	// Fallback when inside a git repo resolves to parent workspace directory.
	t.Setenv("SKILL_TS_WORKSPACE", "")
	t.Setenv("SKILL_TS_CONFIG", filepath.Join(t.TempDir(), "missing.json"))
	// Unset SKILL_TS_CONFIG so missing default config is tolerated and fallback triggers.
	t.Setenv("SKILL_TS_CONFIG", "")
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Chdir(repoDir)

	s, err = resolveSettings("", "")
	if err != nil {
		t.Fatalf("resolveSettings fallback: %v", err)
	}
	if s.WorkspaceRoot != ws {
		t.Fatalf("fallback root = %q, want parent %q", s.WorkspaceRoot, ws)
	}
}
