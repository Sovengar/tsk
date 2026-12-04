# Changelog

## [Unreleased]

### Added
- `make pre-push`: the CI commit stage run locally (build, vet, lint, one race+coverage
  test run, acceptance smoke, diff-coverage gate). Same stages and order as `ci.yml`.
- `make init` (`scripts/init.sh`): one idempotent entry point for a fresh clone. It wires
  the committed `.githooks/` (`pre-commit` formats and vets the staged Go files,
  `pre-push` runs `make pre-push`), checks the tools and prints the next steps. Both
  hooks stay bypassable with `--no-verify`.
- `scripts/watch-ci.sh` (`make watch-ci`): blocks until a PR/MR's CI verdict is known and
  exits 0 green / 1 red / 2 could not watch, printing one `FAIL <name> <url>` line per
  failure. For an agent: run it as a background job and react to the notification.
- `tsk update <id> --project <name>`: move a task to another project. The
  target project must exist and not be archived, and the task's current status
  must already be in the target project's workflow (otherwise the move is
  rejected with a clear error).
- `tsk delete <id> [--force]`: hard-delete a single task (and its comments).
  `--force` skips the confirmation prompt; the TUI confirms with `D` on the
  opened task.
- `tsk ask <task-id> [--harness NAME]`: hand a task off to an external AI
  harness from the CLI (JSON output by default; auto-selects only when exactly
  one harness is available).
- Ask AI picker in the TUI: press `a` on a focused task to list the available
  harnesses and hand the task off without blocking the dashboard.
- `[[harness]]` config list (additive to PATH detection; `name` + optional
  `binary`) and `[handoff]` section (`command` shell template + optional `cwd`)
  to configure harness discovery and the launch mechanism.
- `model.IsOverdue(due, now)`: pure helper to detect overdue tasks. A zero
  due date (no date) or a future one never appears overdue.

### Changed
- `.githooks/pre-push` is now **opt-in** (`git config hooks.prepush true`, or `PREPUSH=1`
  for one push). `pre-commit` stays active: it costs seconds. In a single-person repo the
  local pre-push plus CI duplicates the same stage; CI remains the gate.
- One CI pipeline (`.github/workflows/ci.yml`) for every branch push and every PR:
  the advisory `CI fast` workflow is gone. Tags are released by
  `.github/workflows/release.yml`, which publishes cross-compiled binaries plus
  `checksums.txt` and refuses to overwrite an existing release.
- The `Test` job builds `bin/tsk` first and then runs `scripts/smoke.sh` on it: the
  acceptance stage exercises the artifact rather than the sources. `make check` and
  `make smoke` run the same script locally.
- The coverage gate checks the DIFF only. `scripts/coverage-floor` is gone: a floor on
  the project total cannot be moved usefully by one change, so it sat at a stale 100.00%
  and failed every green tree. The total is still printed, never enforced.
- Documented the Ask AI handoff contract in `docs/adr/0001-ask-ai-handoff-contract.md`,
  `docs/FEATURES.md` and the README config example.

### Fixed
- A handoff to the default `~/Tasks` directory failed on a fresh machine: the
  create-if-missing guard compared the dir against `model.EffectiveDir("", "")`, which
  resolves to the home directory, so it never matched. It now compares against
  `~/Tasks` itself and creates it.
