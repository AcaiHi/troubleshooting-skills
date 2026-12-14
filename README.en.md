# troubleshooting-skills: Fix Skills Live, Report Back Safely

[![CI](https://github.com/AcaiHi/troubleshooting-skills/actions/workflows/ci.yml/badge.svg)](https://github.com/AcaiHi/troubleshooting-skills/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AcaiHi/troubleshooting-skills)](https://github.com/AcaiHi/troubleshooting-skills/releases)
[![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)](src/go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

[繁體中文](README.md) | **English**

When a self-developed Agent Skill hits a bug mid-task, two things usually go wrong: either you spend half an hour hacking `main` and risk derailing your actual work, or you improvise a workaround, move on, and hit the same trap next week—or worse, accidentally leak local paths, emails, or internal terms into a public GitHub issue.

`troubleshooting-skills` pairs a **front-line troubleshooting manual** with a **zero-dependency Go emitter CLI (`skill-ts`, ~2.32 MB static binary)**. It enforces a practical dual-path rule: **finish the user's primary task first**, then either fix the skill in an isolated temporary `git worktree` and submit a sanitized Draft PR (`agent-patch`), or deliver a proven, reproducible workaround via a sanitized Issue (`agent-feedback`). Every submission is blocked locally by `skill-lint --pii` before anything touches GitHub.

**Contents**: [What It Solves](#what-it-solves) · [Dual-Path Architecture](#dual-path-architecture) · [Benchmarks & Verification](#benchmarks--verification) · [CLI Quick Reference](#cli-quick-reference) · [Project Layout](#project-layout) · [Installation & Config](#installation--config) · [Changelog](CHANGELOG.md)

---

## What It Solves

| Field Scenario | How `troubleshooting-skills` Handles It |
|---|---|
| A public self-developed skill has a clear, quick-to-fix bug | Opens an isolated temp `git worktree` in `os.TempDir()`, compiles a temporary build, finishes your real task with it, and opens an `agent-patch` Draft PR with Real Case, Solution, and Reflections |
| Fixing on the spot is too risky or lacks build tools | Finishes your real task safely via a workaround first, then submits an `agent-feedback` Issue containing verified, copy-pasteable workaround steps/commands |
| Multi-line CJK text or accidental PII in Issue/PR drafts | Enforces UTF-8 validation (strips BOM, normalizes CRLF to LF) via `--body-file` and runs `skill-lint --pii` across title + body before pushing or calling `gh` |
| Mixed workspace with private repos and third-party clones | `skill-ts repos` inspects `origin` remotes and GitHub `isPrivate` visibility, automatically excluding private or non-owner repos |

---

## Dual-Path Architecture

Within the three-skill convergence lifecycle (`designing-skills` -> `troubleshooting-skills` -> `dreaming-skills`), `troubleshooting-skills` owns **daytime front-line triage and safe submission**:

![troubleshooting-skills Front-Line Triage and Sanitized Submission Flow](docs/diagrams/architecture-en.png)

> Diagram compiled from declarative YAML using `actflow` ([Vector SVG](docs/diagrams/architecture-en.svg) · [YAML Spec](docs/diagrams/architecture-en.yaml)).

### Why Use `skill-ts` Instead of Raw `gh`

- **Strict isolation**: `worktree open` creates `skill-ts-<skill>-*` inside the OS temp directory (`ts/<skill>-<timestamp>` branch), never touching `main` or production binaries on `PATH`.
- **Pre-push guards**: `skill-ts pr` checks worktree hygiene via `skill-lint`, verifies `rev-list --count <base>..<head> > 0`, and only pushes and creates the Draft PR when every check passes.
- **UTF-8 & dual-file gate**: strips optional UTF-8 BOM, rejects invalid UTF-8 bytes with exit code `2`, scans `title + body` via `skill-lint check --file ... --pii`, and sends body-only clean LF text to `gh`.
- **Zero-prompt 1-line summary**: executes deterministically once sanitized and prints a single concise footer line without interrupting the user for confirmation.

---

## Benchmarks & Verification

All core behaviors are locked behind `-race` integration tests using real `git worktree` setups and isolated `skill-lint`/`gh` subprocess stubs, plus fresh-context evals across multiple models ([evals/eval-record.json](evals/eval-record.json)).

### Go Micro-Benchmarks

Measured on Intel Core i7-14700F (Windows amd64, Go 1.24). Reproduce via `cd src && go test -run=NONE -bench=Benchmark -benchmem -count=3 .`:

| Benchmark | Workload | Latency | Allocations |
|---|---|---|---|
| `BenchmarkParseGitHubRemote` | SSH / HTTPS / non-GitHub remote URL parsing | **~30.3 ns/op** | 24 B/op (0 allocs/op) |
| `BenchmarkValidateAndNormalizeBody` | UTF-8 BOM strip + UTF-8 check + CRLF->LF (~6.4 KB CJK text) | **~30.5 us/op** (~209 MB/s) | 20.5 KB/op (7 allocs/op) |
| `BenchmarkDiscoverReposOffline` | Offline scan of 5 workspace repos + `SKILL.md` name parsing | **~460 us/op** | 18.2 KB/op (120 allocs/op) |
| Stripped binary size (`-ldflags "-s -w"`) | Windows amd64 single static binary | **2.32 MB** | — |

---

## CLI Quick Reference

Flags work before or after positional arguments, with `--json` and `--dry-run` support:

```bash
# 1. Discover trackable public OSS skill repositories
skill-ts repos --json
skill-ts repos --root /path/to/workspace --offline --json

# 2. Path A: open and close an isolated temporary worktree
skill-ts worktree open parsing-sessions --json
skill-ts worktree close parsing-sessions --path /tmp/skill-ts-parsing-sessions-xxx --delete-branch

# 3. Path A: submit a sanitized Draft PR (default label: agent-patch)
skill-ts pr parsing-sessions \
  --title "fix: handle trailing flags after positional args" \
  --body-file pr-draft.md \
  --head ts/parsing-sessions-20261214 \
  --worktree /tmp/skill-ts-parsing-sessions-xxx

# 4. Path B: submit a sanitized Issue with verified workaround (default label: agent-feedback)
skill-ts issue parsing-sessions \
  --title "feedback: workaround for long CJK snippets" \
  --body-file issue-draft.md

# Local dry-run (validates UTF-8, PII gate, and commit checks without pushing or calling gh)
skill-ts issue parsing-sessions --title "test" --body-file issue-draft.md --dry-run

# Version
skill-ts --version
```

See [SKILL.md](SKILL.md) for the complete dual-path protocol, 4-part Draft PR structure, and exit code contract (`0`/`1`/`2`).

---

## Project Layout

```text
troubleshooting-skills/
├── AGENTS.md              Scope, non-goals, and engineering red lines
├── README.md              Traditional Chinese documentation
├── README.en.md           English documentation (this file)
├── CHANGELOG.md           Release history
├── LICENSE                MIT License
├── SKILL.md               Dual-path troubleshooting manual & skill-ts CLI contract
├── .github/workflows/     Ubuntu + Windows CI, 4-platform cross-compile, skill-hygiene, Release
├── docs/diagrams/         Bilingual vector diagrams compiled via actflow (YAML / SVG / 2x PNG)
├── src/                   Zero-dependency Go CLI (skill-ts), -race tests, and benchmarks
└── evals/                 Eval scenarios (evals.json) and multi-model fresh eval log (eval-record.json)
```

---

## Installation & Config

### Option 1: Prebuilt Binary from GitHub Releases (No Go Required)

1. Download the binary for your OS/arch from [GitHub Releases](https://github.com/AcaiHi/troubleshooting-skills/releases), rename it to `skill-ts` (`skill-ts.exe` on Windows), place it on your `PATH`, and ensure `skill-lint` and `gh` are also available on `PATH`.
2. Clone the skill into your agent skills directory:
   ```bash
   git clone https://github.com/AcaiHi/troubleshooting-skills.git ~/.claude/skills/troubleshooting-skills
   ```

### Option 2: Build from Source (Go 1.24+)

```bash
git clone https://github.com/AcaiHi/troubleshooting-skills.git ~/.claude/skills/troubleshooting-skills
cd ~/.claude/skills/troubleshooting-skills/src
go build -ldflags "-s -w -X main.version=v1.0.0" -o "$(go env GOPATH)/bin/skill-ts" .
```

### Optional User Config

When running `skill-ts` outside your workspace directory, set `SKILL_TS_WORKSPACE` / `SKILL_TS_OWNER` or create `skill-ts/config.json` inside your OS user config directory (or set `SKILL_TS_CONFIG`):

```json
{
  "workspace_root": "/path/to/your/workspace",
  "owner": "YourGitHubUsername"
}
```
