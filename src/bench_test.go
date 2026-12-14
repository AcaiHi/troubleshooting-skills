package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkParseGitHubRemote(b *testing.B) {
	urls := []string{
		"git@github.com:AcaiHi/troubleshooting-skills.git",
		"ssh://git@github.com/AcaiHi/designing-skills.git",
		"https://github.com/AcaiHi/parsing-sessions.git",
		"git@gitlab.com:org/other.git",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = parseGitHubRemote(urls[i%len(urls)])
	}
}

func BenchmarkValidateAndNormalizeBody(b *testing.B) {
	tmp := filepath.Join(b.TempDir(), "draft.md")
	payload := append([]byte{0xEF, 0xBB, 0xBF}, []byte(strings.Repeat("實測繞路方法：先確認設定與參數。\r\n", 128))...)
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, err := loadAndValidateBody(tmp)
		if err != nil || len(s) == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkDiscoverReposOffline(b *testing.B) {
	ws := b.TempDir()
	fake := &mockRunner{
		outputs: map[string]cmdResult{
			"git remote get-url origin": {Stdout: "git@github.com:AcaiHi/sample.git\n"},
		},
	}
	for _, name := range []string{"skill-a", "skill-b", "skill-c", "skill-d", "skill-e"} {
		dir := filepath.Join(ws, name)
		_ = os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: bench\n---\n"), 0o600)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		repos, err := discoverRepos(fake, ws, "AcaiHi", true)
		if err != nil || len(repos) != 5 {
			b.Fatalf("unexpected result: len=%d err=%v", len(repos), err)
		}
	}
}
