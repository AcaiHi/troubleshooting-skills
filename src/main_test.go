package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

type mockRunner struct {
	missing map[string]bool
	outputs map[string]cmdResult
	errs    map[string]error
	calls   []string
}

func (m *mockRunner) LookPath(file string) (string, error) {
	if m.missing[file] {
		return "", fmt.Errorf("%s not found", file)
	}
	return "/usr/bin/" + file, nil
}

func (m *mockRunner) Run(dir string, name string, args ...string) (cmdResult, error) {
	full := name + " " + strings.Join(args, " ")
	m.calls = append(m.calls, full)
	for prefix, err := range m.errs {
		if strings.HasPrefix(full, prefix) {
			return m.outputs[prefix], err
		}
	}
	for prefix, res := range m.outputs {
		if strings.HasPrefix(full, prefix) {
			return res, nil
		}
	}
	return cmdResult{}, nil
}

func TestVersionAndHelp(t *testing.T) {
	for _, flag := range []string{"version", "--version", "-v"} {
		var out, errBuf bytes.Buffer
		code := runCLI([]string{flag}, &out, &errBuf, osRunner{})
		if code != 0 || !strings.HasPrefix(out.String(), "skill-ts ") {
			t.Fatalf("%s -> code=%d out=%q err=%q", flag, code, out.String(), errBuf.String())
		}
	}

	for _, flag := range []string{"help", "--help", "-h"} {
		var out, errBuf bytes.Buffer
		code := runCLI([]string{flag}, &out, &errBuf, osRunner{})
		if code != 0 || !strings.Contains(out.String(), "Usage:") {
			t.Fatalf("%s -> code=%d out=%q err=%q", flag, code, out.String(), errBuf.String())
		}
	}

	var out, errBuf bytes.Buffer
	if code := runCLI(nil, &out, &errBuf, osRunner{}); code != 2 {
		t.Fatalf("empty args -> code=%d, want 2", code)
	}
	if code := runCLI([]string{"unknown-cmd"}, &out, &errBuf, osRunner{}); code != 2 {
		t.Fatalf("unknown cmd -> code=%d, want 2", code)
	}
}

func TestFlagsBeforeAndAfterPositionalArgs(t *testing.T) {
	installTestStubs(t, true, true)
	ws := t.TempDir()
	createTestSkillRepo(t, ws, "demo", "git@github.com:AcaiHi/demo.git", "demo")

	var out, errBuf bytes.Buffer
	code := runCLI([]string{"worktree", "open", "--root", ws, "demo", "--dry-run"}, &out, &errBuf, osRunner{})
	// --dry-run is not a worktree flag, verify unknown flag returns 2 cleanly.
	if code != 2 {
		t.Fatalf("expected exit 2 for unknown flag on worktree open, got %d", code)
	}

	out.Reset()
	errBuf.Reset()
	// Flags both before and after positional <skill> on issue --dry-run.
	body := t.TempDir() + "/b.md"
	_ = writeTestFile(body, "Clean workaround steps.\n")
	code = runCLI([]string{
		"issue", "--root", ws, "demo", "--title", "Test order", "--body-file", body, "--dry-run", "--label", "agent-feedback,needs-maintainer",
	}, &out, &errBuf, osRunner{})
	if code != 0 || !strings.Contains(out.String(), "dry-run passed") {
		t.Fatalf("issue flags-around-positional failed (%d): out=%q err=%q", code, out.String(), errBuf.String())
	}
}

func writeTestFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o600)
}
