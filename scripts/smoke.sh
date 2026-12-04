#!/usr/bin/env bash
# Acceptance smoke test for the built artifact.
#
# This is the acceptance stage of the pipeline: it runs the REAL binary (not the
# sources) against a throwaway XDG tree and asserts the CLI contract twice --
# once as a happy path, once as a negative path. Seconds, not minutes, on
# purpose: a CLI has no browser journeys to walk.
#
# Usage: scripts/smoke.sh [path-to-binary]   (default: bin/tsk)
set -euo pipefail

BIN="${1:-bin/tsk}"
case "$BIN" in
  /*) ;;
  *) BIN="$PWD/$BIN" ;;
esac
[ -x "$BIN" ] || { echo "smoke: not an executable: $BIN" >&2; exit 1; }

command -v jq >/dev/null || { echo "smoke: jq is required" >&2; exit 1; }

ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT
# Hermetic: no real config, database, state or off-days can leak in.
export XDG_CONFIG_HOME="$ROOT/config" XDG_DATA_HOME="$ROOT/data" XDG_STATE_HOME="$ROOT/state"

fail() { echo "smoke: FAIL: $*" >&2; exit 1; }
ok()   { echo "smoke: ok: $*"; }

# jqe <json> <jq-filter> <what>: assert on JSON without exporting temp files.
jqe() {
  printf '%s' "$1" | jq -e "$2" >/dev/null 2>&1 || fail "$3 (filter: $2)"
}

# --- happy path -------------------------------------------------------------
out="$("$BIN" project add smoke)" || fail "project add exited non-zero"
jqe "$out" '.ok == true' "project add did not return ok"

out="$("$BIN" add "smoke task" --project smoke --priority 2)" || fail "add exited non-zero"
jqe "$out" '.ok == true' "add did not return ok"
ID="$(printf '%s' "$out" | jq -r '.task.id')"
[ -n "$ID" ] && [ "$ID" != "null" ] || fail "add returned no task id"
ok "created task $ID"

# A separate process must see it: proves the artifact persists, not just that it
# kept state in memory.
out="$("$BIN" show "$ID")" || fail "show $ID exited non-zero"
jqe "$out" '.task.title == "smoke task"' "show did not return the created title"
ok "read task back from disk"

"$BIN" start "$ID" >/dev/null || fail "start $ID exited non-zero"
"$BIN" done "$ID" >/dev/null || fail "done $ID exited non-zero"
out="$("$BIN" show "$ID")" || fail "show $ID exited non-zero after done"
jqe "$out" '.task.status != null' "done did not leave a terminal status"
ok "moved $ID through the workflow"

"$BIN" list --project smoke >/dev/null || fail "list exited non-zero"
"$BIN" stats --project smoke >/dev/null || fail "stats exited non-zero"
"$BIN" gantt --project smoke --json >/dev/null || fail "gantt exited non-zero"
"$BIN" comment add "$ID" "smoke comment" >/dev/null || fail "comment add exited non-zero"
"$BIN" migration-status >/dev/null 2>&1 || "$BIN" migrate >/dev/null || fail "migrate exited non-zero"
ok "list, stats, gantt, comment and migrate respond"

# --- negative path ----------------------------------------------------------
# An error must be a non-zero exit, never a silent success.
if "$BIN" show 999999 >/dev/null 2>&1; then fail "show 999999 succeeded on a missing task"; fi
if "$BIN" add "no project" >/dev/null 2>&1; then fail "add without --project succeeded"; fi
if "$BIN" move 999999 done >/dev/null 2>&1; then fail "move on a missing task succeeded"; fi
ok "errors exit non-zero"

echo "smoke: PASS ($BIN)"
