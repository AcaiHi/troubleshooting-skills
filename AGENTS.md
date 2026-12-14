# AGENTS.md — troubleshooting-skills

## Mission & Scope
- Single responsibility: guide daytime front-line skill troubleshooting and safely submit sanitized patches or workarounds via `skill-ts`.
- Core deliverables: `skill-ts` Go CLI (`src/`), dual-path `SKILL.md`, bilingual docs, `evals/`, and `actflow` vector diagrams.
- Source of truth: enforce worktree isolation, UTF-8 validation, and `skill-lint --pii` gates in `src/` alongside `SKILL.md`.

## Non-Goals (Out of Scope)
- Do not duplicate skill authoring/CI rules (`designing-skills`) or nightly multi-repo evolution and PR merges (`dreaming-skills`).
- Never modify `main` or production binaries directly during daytime fixes, and never bypass `skill-lint --pii`.
- Move extended examples or templates to `examples/` or `reference/` instead of bloating `SKILL.md`.

## Engineering & Hygiene Red Lines
- Run `go vet ./...` and `go test -race -count=1 ./...` in `src/` before pushing.
- Run `skill-lint check . --profile oss-skill --git-log --strict` (zero Emoji, zero PII, zero `Co-Authored-By`).
- Never hardcode machine-local paths, private skill lists, or personal banned terms; invoke `skill-ts` via `PATH`.
