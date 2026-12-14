package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// version is injected at build time via -ldflags "-X main.version=v1.0.0".
var version = "dev"

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr, osRunner{}))
}

func runCLI(args []string, stdout, stderr io.Writer, runner commandRunner) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}

	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "skill-ts %s\n", version)
		return 0
	case "help", "--help", "-h":
		printUsage(stdout)
		return 0
	case "repos":
		return runReposCommand(args[1:], stdout, stderr, runner)
	case "worktree":
		return runWorktreeCommand(args[1:], stdout, stderr, runner)
	case "issue":
		return runIssueCommand(args[1:], stdout, stderr, runner)
	case "pr":
		return runPRCommand(args[1:], stdout, stderr, runner)
	default:
		fmt.Fprintf(stderr, "skill-ts: unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func runReposCommand(args []string, stdout, stderr io.Writer, runner commandRunner) int {
	var rootFlag, ownerFlag string
	var offline, asJSON bool

	pos, err := parseFlags(args, func(flag string, next func() (string, error)) (bool, error) {
		switch flag {
		case "-h", "--help":
			printUsage(stdout)
			return true, errHelpRequested
		case "--root":
			v, err := next()
			rootFlag = v
			return true, err
		case "--owner":
			v, err := next()
			ownerFlag = v
			return true, err
		case "--offline":
			offline = true
			return true, nil
		case "--json":
			asJSON = true
			return true, nil
		default:
			return false, nil
		}
	})
	if errors.Is(err, errHelpRequested) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintf(stderr, "skill-ts: unexpected argument %q\n", pos[0])
		return 2
	}

	settings, err := resolveSettings(rootFlag, ownerFlag)
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return 2
	}

	repos, err := discoverRepos(runner, settings.WorkspaceRoot, settings.Owner, offline)
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		if errors.Is(err, errMissingDependency) {
			return 2
		}
		return 1
	}

	if asJSON {
		if repos == nil {
			repos = []SkillRepo{}
		}
		if err := writeJSON(stdout, repos); err != nil {
			fmt.Fprintf(stderr, "skill-ts: encode json: %v\n", err)
			return 1
		}
		return 0
	}

	if len(repos) == 0 {
		fmt.Fprintf(stdout, "[skill-ts] 0 public repos found in %s\n", settings.WorkspaceRoot)
		return 0
	}
	for _, r := range repos {
		fmt.Fprintf(stdout, "%-24s %s\t%s\n", r.Name, r.FullName, r.Path)
	}
	return 0
}

func runWorktreeCommand(args []string, stdout, stderr io.Writer, runner commandRunner) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "skill-ts: worktree requires subcommand (open|close)")
		return 2
	}
	sub := args[0]
	if sub == "-h" || sub == "--help" {
		printUsage(stdout)
		return 0
	}

	switch sub {
	case "open":
		var rootFlag, ownerFlag, branchFlag string
		var offline, asJSON bool
		pos, err := parseFlags(args[1:], func(flag string, next func() (string, error)) (bool, error) {
			switch flag {
			case "-h", "--help":
				printUsage(stdout)
				return true, errHelpRequested
			case "--root":
				v, err := next()
				rootFlag = v
				return true, err
			case "--owner":
				v, err := next()
				ownerFlag = v
				return true, err
			case "--branch":
				v, err := next()
				branchFlag = v
				return true, err
			case "--offline":
				offline = true
				return true, nil
			case "--json":
				asJSON = true
				return true, nil
			default:
				return false, nil
			}
		})
		if errors.Is(err, errHelpRequested) {
			return 0
		}
		if err != nil {
			fmt.Fprintf(stderr, "skill-ts: %v\n", err)
			return 2
		}
		if len(pos) != 1 {
			fmt.Fprintln(stderr, "skill-ts: usage: skill-ts worktree open <skill> [--root <dir>] [--branch <name>] [--json]")
			return 2
		}

		settings, err := resolveSettings(rootFlag, ownerFlag)
		if err != nil {
			fmt.Fprintf(stderr, "skill-ts: %v\n", err)
			return 2
		}
		repo, err := resolveSkillRepo(runner, settings.WorkspaceRoot, settings.Owner, pos[0], offline)
		if err != nil {
			fmt.Fprintf(stderr, "skill-ts: %v\n", err)
			return 2
		}
		res, err := openWorktree(runner, repo, branchFlag)
		if err != nil {
			fmt.Fprintf(stderr, "skill-ts: %v\n", err)
			return 1
		}
		if asJSON {
			if err := writeJSON(stdout, res); err != nil {
				fmt.Fprintf(stderr, "skill-ts: encode json: %v\n", err)
				return 1
			}
			return 0
		}
		fmt.Fprintf(stdout, "[skill-ts] worktree opened: %s (branch %s)\n", res.WorktreePath, res.Branch)
		return 0

	case "close":
		var rootFlag, ownerFlag, pathFlag string
		var deleteBranch, offline, asJSON bool
		pos, err := parseFlags(args[1:], func(flag string, next func() (string, error)) (bool, error) {
			switch flag {
			case "-h", "--help":
				printUsage(stdout)
				return true, errHelpRequested
			case "--root":
				v, err := next()
				rootFlag = v
				return true, err
			case "--owner":
				v, err := next()
				ownerFlag = v
				return true, err
			case "--path":
				v, err := next()
				pathFlag = v
				return true, err
			case "--delete-branch":
				deleteBranch = true
				return true, nil
			case "--offline":
				offline = true
				return true, nil
			case "--json":
				asJSON = true
				return true, nil
			default:
				return false, nil
			}
		})
		if errors.Is(err, errHelpRequested) {
			return 0
		}
		if err != nil {
			fmt.Fprintf(stderr, "skill-ts: %v\n", err)
			return 2
		}
		if len(pos) != 1 || strings.TrimSpace(pathFlag) == "" {
			fmt.Fprintln(stderr, "skill-ts: usage: skill-ts worktree close <skill> --path <wt-dir> [--root <dir>] [--delete-branch]")
			return 2
		}

		settings, err := resolveSettings(rootFlag, ownerFlag)
		if err != nil {
			fmt.Fprintf(stderr, "skill-ts: %v\n", err)
			return 2
		}
		repo, err := resolveSkillRepo(runner, settings.WorkspaceRoot, settings.Owner, pos[0], offline)
		if err != nil {
			fmt.Fprintf(stderr, "skill-ts: %v\n", err)
			return 2
		}
		res, err := closeWorktree(runner, repo, pathFlag, deleteBranch)
		if err != nil {
			fmt.Fprintf(stderr, "skill-ts: %v\n", err)
			return 1
		}
		if asJSON {
			if err := writeJSON(stdout, res); err != nil {
				fmt.Fprintf(stderr, "skill-ts: encode json: %v\n", err)
				return 1
			}
			return 0
		}
		fmt.Fprintf(stdout, "[skill-ts] worktree closed: %s\n", res.WorktreePath)
		return 0

	default:
		fmt.Fprintf(stderr, "skill-ts: unknown worktree subcommand %q (expected open|close)\n", sub)
		return 2
	}
}

func runIssueCommand(args []string, stdout, stderr io.Writer, runner commandRunner) int {
	var rootFlag, ownerFlag, titleFlag, bodyFileFlag, piiConfigFlag string
	var labels []string
	var dryRun, asJSON, offline bool

	pos, err := parseFlags(args, func(flag string, next func() (string, error)) (bool, error) {
		switch flag {
		case "-h", "--help":
			printUsage(stdout)
			return true, errHelpRequested
		case "--root":
			v, err := next()
			rootFlag = v
			return true, err
		case "--owner":
			v, err := next()
			ownerFlag = v
			return true, err
		case "--title":
			v, err := next()
			titleFlag = v
			return true, err
		case "--body-file":
			v, err := next()
			bodyFileFlag = v
			return true, err
		case "--label":
			v, err := next()
			if err != nil {
				return true, err
			}
			labels = appendLabels(labels, v)
			return true, nil
		case "--pii-config":
			v, err := next()
			piiConfigFlag = v
			return true, err
		case "--dry-run":
			dryRun = true
			return true, nil
		case "--offline":
			offline = true
			return true, nil
		case "--json":
			asJSON = true
			return true, nil
		default:
			return false, nil
		}
	})
	if errors.Is(err, errHelpRequested) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(titleFlag) == "" || strings.TrimSpace(bodyFileFlag) == "" {
		fmt.Fprintln(stderr, "skill-ts: usage: skill-ts issue <skill> --title <title> --body-file <path> [--label <lbl>] [--root <dir>] [--pii-config <path>] [--dry-run] [--json]")
		return 2
	}

	settings, err := resolveSettings(rootFlag, ownerFlag)
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return 2
	}
	repo, err := resolveSkillRepo(runner, settings.WorkspaceRoot, settings.Owner, pos[0], offline)
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return 2
	}

	out, code, err := submitIssue(runner, repo, titleFlag, bodyFileFlag, labels, piiConfigFlag, dryRun)
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return code
	}

	if asJSON {
		if err := writeJSON(stdout, out); err != nil {
			fmt.Fprintf(stderr, "skill-ts: encode json: %v\n", err)
			return 1
		}
		return 0
	}

	if out.DryRun {
		fmt.Fprintf(stdout, "[skill-ts] dry-run passed (Issue ready): %s\n", out.Repo)
		return 0
	}
	fmt.Fprintf(stdout, "[skill-ts] Issue created: %s\n", out.URL)
	return 0
}

func runPRCommand(args []string, stdout, stderr io.Writer, runner commandRunner) int {
	var rootFlag, ownerFlag, titleFlag, bodyFileFlag, headFlag, baseFlag, worktreeFlag, piiConfigFlag string
	baseFlag = "main"
	var labels []string
	var ready, dryRun, asJSON, offline bool

	pos, err := parseFlags(args, func(flag string, next func() (string, error)) (bool, error) {
		switch flag {
		case "-h", "--help":
			printUsage(stdout)
			return true, errHelpRequested
		case "--root":
			v, err := next()
			rootFlag = v
			return true, err
		case "--owner":
			v, err := next()
			ownerFlag = v
			return true, err
		case "--title":
			v, err := next()
			titleFlag = v
			return true, err
		case "--body-file":
			v, err := next()
			bodyFileFlag = v
			return true, err
		case "--head":
			v, err := next()
			headFlag = v
			return true, err
		case "--base":
			v, err := next()
			baseFlag = v
			return true, err
		case "--label":
			v, err := next()
			if err != nil {
				return true, err
			}
			labels = appendLabels(labels, v)
			return true, nil
		case "--ready":
			ready = true
			return true, nil
		case "--worktree":
			v, err := next()
			worktreeFlag = v
			return true, err
		case "--pii-config":
			v, err := next()
			piiConfigFlag = v
			return true, err
		case "--dry-run":
			dryRun = true
			return true, nil
		case "--offline":
			offline = true
			return true, nil
		case "--json":
			asJSON = true
			return true, nil
		default:
			return false, nil
		}
	})
	if errors.Is(err, errHelpRequested) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(titleFlag) == "" || strings.TrimSpace(bodyFileFlag) == "" || strings.TrimSpace(headFlag) == "" {
		fmt.Fprintln(stderr, "skill-ts: usage: skill-ts pr <skill> --title <title> --body-file <path> --head <branch> [--base main] [--label <lbl>] [--ready] [--worktree <dir>] [--root <dir>] [--pii-config <path>] [--dry-run] [--json]")
		return 2
	}

	settings, err := resolveSettings(rootFlag, ownerFlag)
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return 2
	}
	repo, err := resolveSkillRepo(runner, settings.WorkspaceRoot, settings.Owner, pos[0], offline)
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return 2
	}

	out, code, err := submitPR(runner, repo, titleFlag, bodyFileFlag, headFlag, baseFlag, labels, ready, worktreeFlag, piiConfigFlag, dryRun)
	if err != nil {
		fmt.Fprintf(stderr, "skill-ts: %v\n", err)
		return code
	}

	if asJSON {
		if err := writeJSON(stdout, out); err != nil {
			fmt.Fprintf(stderr, "skill-ts: encode json: %v\n", err)
			return 1
		}
		return 0
	}

	mode := "draft"
	if ready {
		mode = "ready"
	}
	if out.DryRun {
		fmt.Fprintf(stdout, "[skill-ts] dry-run passed (PR %s): %s (%s -> %s)\n", mode, out.Repo, out.Head, out.Base)
		return 0
	}
	fmt.Fprintf(stdout, "[skill-ts] PR created (%s): %s\n", mode, out.URL)
	return 0
}

var errHelpRequested = errors.New("help requested")

// parseFlags parses flags regardless of whether they appear before or after positional arguments.
func parseFlags(args []string, handle func(flag string, next func() (string, error)) (bool, error)) ([]string, error) {
	var pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			pos = append(pos, arg)
			continue
		}
		flagName := arg
		hasEq := false
		eqVal := ""
		if idx := strings.IndexByte(arg, '='); idx >= 0 {
			flagName = arg[:idx]
			eqVal = arg[idx+1:]
			hasEq = true
		}

		nextFn := func() (string, error) {
			if hasEq {
				return eqVal, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", flagName)
			}
			i++
			return args[i], nil
		}

		matched, err := handle(flagName, nextFn)
		if err != nil {
			return nil, err
		}
		if !matched {
			return nil, fmt.Errorf("unknown flag %q", flagName)
		}
	}
	return pos, nil
}

func appendLabels(dst []string, raw string) []string {
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			dst = append(dst, part)
		}
	}
	return dst
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `skill-ts - Front-line skill troubleshooting emitter with worktree isolation and PII hard gate

Usage:
  skill-ts repos [--root <dir>] [--owner <gh-owner>] [--offline] [--json]
  skill-ts worktree open <skill> [--root <dir>] [--branch <name>] [--json]
  skill-ts worktree close <skill> --path <wt-dir> [--root <dir>] [--delete-branch]
  skill-ts issue <skill> --title <title> --body-file <path> [--label <lbl>] [--root <dir>] [--pii-config <path>] [--dry-run] [--json]
  skill-ts pr <skill> --title <title> --body-file <path> --head <branch> [--base main] [--label <lbl>] [--ready] [--worktree <dir>] [--root <dir>] [--pii-config <path>] [--dry-run] [--json]
  skill-ts version | --version | -v
  skill-ts help | --help | -h

Exit codes:
  0  Success
  1  Hard PII gate rejection, git/gh operational failure
  2  Usage error, invalid UTF-8, unknown skill, or missing skill-lint/git/gh dependency`)
}
