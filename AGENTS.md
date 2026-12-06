# AGENTS.md — tsk

Guide for agents with no prior context about this project.

## What it is

TUI + CLI task management, designed for developers working on 1-3 projects
simultaneously. Full AI integration via CLI: AI agents run `tsk add`, `tsk start`,
`tsk done` etc. by shell.

## Stack

- Go 1.26+, module `tsk`
- `charm.land/bubbletea/v2`, `charm.land/lipgloss/v2` (import paths `charm.land`, NOT github.com/charmbracelet)
- `modernc.org/sqlite` (pure Go, no CGO)
- `github.com/BurntSushi/toml`
- Binary name: **`tsk`** (not `taskd`)

## Commands

```bash
make build          # compiles to bin/tsk (local repo artifact)
make install        # installs to $(PREFIX)/bin/tsk (default ~/.local/bin/tsk)
make uninstall      # uninstalls from $(PREFIX)/bin/tsk
make test           # go vet + go test
make all            # test + build
make check          # fmt-check + build + lint + vuln + test + smoke (local gate = CI, never installs)
make pre-push       # the CI commit stage, on demand (the pre-push hook is opt-in)
make fmt-check      # gofmt over tracked AND untracked Go files (no network)
make vuln           # govulncheck, pinned in the Makefile (needs the network)
```

```bash
./scripts/gen-fixtures.sh   # (if exists) regenerates test data
```

## Crucial step after any code change

**Deploy the binary** (tests/smoke with `go run` do not update the installed
binary; the user runs the bin from `~/.local/bin`, not the repo):

```bash
make install
```

Without this step, any verification the user does on the TUI uses the old
version. Run it ALWAYS after finishing a code task, after verification
(`make test`).

## New feature → docs/FEATURES.md + skill

Any **new feature** — and any user-visible change to an existing one — must be
documented in `docs/FEATURES.md` **in the same change** (create the file if it does
not exist yet): add or update its entry with what it does and how it is
triggered (key, flag, CLI subcommand or config key). A feature that is not in
`docs/FEATURES.md` does not exist for the next reader. Keep it a concise inventory,
not a tutorial: the details live in `README.md`.

The same change must also update the global skill
**`~/.agents/skills/tsk/SKILL.md`** — trigger, subcommands/flags, JSON shapes
and keybinds that changed. The skill is the runtime contract agents load before
working on tsk; a feature absent from it does not exist for them.

## CI and `main` protection

One pipeline (`ci.yml`), one release workflow (`release.yml`), three required
checks: `Lint`, `Test` and `Mutation`. No `paths` filters: a skipped workflow
leaves its required checks stuck pending and blocks every PR that skips it.
`Vuln` is a fourth job that deliberately is **not** a required check: it reaches the
vulnerability database over the network, and a checker that depends on the internet
is not a gate.

### `CI` (`.github/workflows/ci.yml`) — every commit on every branch, and every PR

One file, one trigger set, no "fast" twin. A push to a branch with no PR gets the
exact signal a push to a branch with one gets; the PR event adds only the stages
too slow for a bare push. All jobs on `ubuntu-24.04`.

- **`Lint`** — `make fmt-check` **first**, then `make lint` (golangci-lint
  **latest**, resolved by the `Makefile`). Formatting runs first because it takes a
  second, needs no network and no typecheck: a formatting break is named before the
  linter can fail for an unrelated reason, and a linter, toolchain or network break
  cannot hide it. `fmt-check` is its own target, never a prerequisite of `lint`.
- **`Vuln`** — `make vuln` (`govulncheck`, version pinned in the `Makefile`).
  A separate job on purpose: the scan needs the network, so a database outage must
  not red `Lint` and hide the formatting result. For the same reason it is not a
  required check.
- **`Test`** — the whole commit stage, in this order:
  1. **`Build artifact`** → `make build` produces `bin/tsk` **first**. Everything
     downstream tests that file, so a green `Test` means the artifact works, not
     merely that the sources compile. `Build` is a step, never a check.
  2. **`Unit tests`** — `go test -race -count=1 -covermode=atomic
     -coverprofile=coverage.out ./...` (the whole suite, no `-short`).
  3. **`Acceptance smoke (built artifact)`** — `scripts/smoke.sh bin/tsk`. The
     acceptance stage: the real binary in a throwaway `XDG_*` tree, happy path
     plus the error exits (a failing command must exit non-zero). Seconds, not
     minutes: a CLI has no browser journey to walk and no infrastructure to
     provision.
  4. **`Coverage gate`** → `scripts/diff-coverage.sh`: the change's **diff at
     100%**. No project-total floor: the total is printed as information only,
     because a total is a number a single change cannot move usefully. The base is
     the explicit merge-base, hence `fetch-depth: 0`.

  5. **`Build release set`** — `linux/darwin` x `amd64/arm64` with
     `CGO_ENABLED=0` (pure-Go sqlite), plus `checksums.txt`; then
     **`Upload the tested artifact`** publishes them as `tsk-dist`. That artifact,
     not a rebuild, is what `release.yml` publishes.

  Run the same acceptance stage locally: `make build && scripts/smoke.sh bin/tsk`.

### Before you push: `make pre-push` (after `make init`)

The CI commit stage, run locally, in the CI order: `fmt-check`, build,
`go vet`, lint, vuln, the whole suite **once** with `-race` and an atomic coverage
profile, the acceptance smoke on the built binary, then the diff-coverage gate.
`make check` runs the same stages in the same order (minus the coverage gate, which
needs the profile `pre-push` produces). Same stages and same order as `ci.yml`, so a
green local run means the push should be green; a red one is cheaper here and never
reaches `main`. It deliberately skips `Mutation` (25m in CI): that gate already
looks only at the diff, so an old survivor cannot block a change and there is no
baseline to recompute.

`make init` (i.e. `scripts/init.sh`) points git at the committed `.githooks/`
directory (`git config core.hooksPath .githooks`) and checks the tools, so the
discipline is automatic instead of remembered:

- `.githooks/pre-commit` — seconds: `gofmt` on the staged Go files plus `go vet`.
- `.githooks/pre-push` — **opt-in**: it only runs `make pre-push` when this clone says
  `git config hooks.prepush true` (or `PREPUSH=1 git push`). In a single-person repo,
  duplicating the commit stage before every push doubles the wait and CI is already
  the gate, so the default is to skip it.

Both are bypassable on purpose (`git push --no-verify`, or
`TSK_SKIP_PREPUSH=1 git push`): a hook is a convenience, never the gate. CI still
refuses the merge, so nothing depends on the hook having run.

### `Release` (`.github/workflows/release.yml`) — a `v*` tag

The CD half, and it **never compiles**. Pushing a tag promotes the artifact `Test`
produced: the job proves the tag is reachable from the default branch, finds the
successful `ci.yml` run of that exact commit, downloads `tsk-dist`, verifies its
`checksums.txt`, and repackages **those bytes** under the versioned names
(`tsk_<tag>_<os>_<arch>.tar.gz`, the binary inside named `tsk`) with a fresh
`checksums.txt` before `gh release create --verify-tag --generate-notes`. It
refuses to overwrite an existing release: a published version is immutable.

A tag whose commit has no successful CI run is a **red**, never a rebuild: a
published binary the gate never executed is exactly what this job exists to
prevent. The cost of that rule is honesty in the other direction too — a run whose
artifact has expired (90-day retention, `actions: read` needed) fails instead of
silently shipping something else.

### `Mutation` — a job of `ci.yml`, non-draft PRs only

Runs on non-draft PRs. The job always reports — no `needs:`, no
`continue-on-error`, the only `if:` is the event gate — which is what makes it a
required check.

- **Where the decision lives**: `scripts/mutate.sh` measures AND decides in one
  step (`scripts/mutate.sh --diff --ci --summary …`); the workflow only brings
  paths, refs and budget. *"Could not measure"* is a red, never a green, and a
  red says how to fix it in the step summary.
- **Budget** (mandatory under `--ci`, asserted at startup):
  `2*CAP < STALL < CEILING`, `CEILING + SETUP_RESERVE < JOB_CEILING` →
  `180s · 4 workers · 8m · 13m · +600s · 25m`.
- **Where it runs**: the gate is CI (the `Mutation` job above). Locally it is
  never automatic: run it manually, only when needed, with `make mutate`
  (whole module) and `make mutate-diff` (the diff against `MUTATE_BASE`), same
  wiring as CI. `make coverage-check` is the local equivalent of the coverage
  gate. The coefficient is derived from `ceil(cap / coverage pass)`, so there
  is no pinned `MUTATE_TIMEOUT` to tune.
- **Scope**: `MUTATE_EXCLUDE` in the `Makefile` (`cmd/`), read by
  `scripts/mutate.sh` so local and CI gate the same set.
- **Two counts, and they are different numbers**: `WATCH_LINES` (every mutant
  considered = the supervisor's denominator) and `EXPECTED_MEASURED` (in-scope
  `RUNNABLE` only = what the verdict compares against the report's
  `mutants_total`, which is `killed + lived + notViable`). `SKIPPED` leaves the
  scope and `NOT COVERED` sits in no cover block (Go cover starts a case
  clause after the colon), so neither can be measured and neither belongs in
  the denominator; the exclusion and its reason are published by the verdict.
- The gitconfig is neutralised (`GIT_CONFIG_GLOBAL`/`GIT_CONFIG_SYSTEM` →
  `/dev/null`, `GIT_CONFIG_NOSYSTEM=1`): gremlins computes its `--diff` ranges
  with a plain `git diff` run with the AMBIENT config, so a dev's
  `diff.algorithm`/`diff.interhunkcontext` would make the local loop measure a
  different mutant set than CI's defaults. Hermetic by construction.
- **Files that make the gate possible** (all committed):
  `.mutation-allowlist` (survivors accepted **by line**; missing = red with the
  command to seed it), `.mutation-timeouts` (`<file> <ceiling>` for mutants that
  expired and were never tested),
  `scripts/watchdog.sh` + `scripts/watchdog_test.sh` (vendored frozen copy) and
  `scripts/mutate_test.sh` (the gate's red paths, ~1s, run as the `Shell suites`
  CI step). The gate compares the diff against the base, so an existing survivor
  cannot block a change: only a NEW one can.

`main` is protected by the **`protect-main`** ruleset: requires a PR with
`Lint`, `Test` and `Mutation` green, and blocks force-push and branch deletion.
`Vuln` is not in that list: it needs the network and reports without gating.
`Build` is not a check: it is a step of `Test`, which keeps the artifact the smoke
exercises identical to the artifact the gate covers. The admin role bypass is deliberate
(owner escape hatch): an admin can merge a red PR or force-push, so the gate is
absolute only for non-admins.

To (re)apply the protection (idempotent, requires `gh` admin + `jq`):

```bash
scripts/setup-repo-protection.sh            # applies
scripts/setup-repo-protection.sh --dry-run  # shows without mutating
```

The script derives the default branch and the real check contexts; it does not
hardcode `main` or check names.

### Waiting for CI: `scripts/watch-ci.sh`

`scripts/watch-ci.sh [PR] [--interval N] [--timeout N]` (or `make watch-ci`) blocks
until the verdict of a review is known and then exits: **0** all green, **1** at
least one check failed (it prints `FAIL <name> <url>` per failure), **2** it could
not watch (no forge CLI, no review, timeout). It polls the forge, not a run id, so
a force-push does not invalidate it: `gh pr checks --json` for GitHub, `glab ci
get` for GitLab, picked from the origin remote (`--forge` overrides).

Run it as a **background job**, never as a foreground wait: launch it, keep
working, and let the job's exit notification be the signal. Never `sleep` + poll by
hand, and never `gh run watch <run-id>`: the id goes stale on the next force-push.

## Architecture

```
cmd/tsk/main.go            → entry point: CLI dispatch → TUI
internal/cli/cli.go        → Run(args) bool — all CLI subcommands
internal/config/config.go  → TOML config, XDG paths, defaults
internal/db/               → SQLite connection, WAL, migrations, CRUD
internal/model/            → Project, Task, workflow helpers
internal/tui/              → Bubbletea v2: Dashboard, List, Kanban, Detail modal
```

## Conventions

- **Files**: `snake_case.go`
- **Types**: `PascalCase`
- **Comments**: English
- **`internal/`** only — no exported packages
- **Config never fails**: defaults + warning pattern
- **Atomic writes**: tmp + rename for persistence
- **Bubbletea v2**: imports with `charm.land/*` (NOT `github.com/charmbracelet`)
- **Tests**: directly on the model (like vroom/gitdash), white-box testing
- **CLI entry**: `internal/cli/cli.go` with `Run(args []string) bool`

## CLI — output

All commands return JSON to stdout by default for AI integration.
Explicit `--json` flags on `project list`/`project show`/`stats` for JSON output.
Without `--json`, they use tabwriter for aligned human output.

## Binary name

The binary, the Go module and the project directory are all called **`tsk`**.
