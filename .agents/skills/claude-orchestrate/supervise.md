# Supervising

## Check

Each child tagged `claude-orchestrate`: `get_session`, `list_events` (kinds `user`, `assistant`, `result`, limit 100).

- Waits for plan → [Plan](#plan). Asks a question → answer it, or ask the user if only they can.
- Quiet 20 minutes, or turn failed → message it to report and go on. Notifications can stop: never only wait.
- PR open → check CI yourself. Red → tell it to fix. Green → [PR](#pr).
- A todo it waited on merged → start its child.

## Plan

Run the [plan-review skill](../plan-review/) on it. Send the verdict and numbered findings by `send_message`.
Escalate → ask the user, pass the answer on. The plan also follows `AGENTS.md`, the touched areas' AGENTS.md and
how `main` already does it.

## PR

Quick, the deep review ran in the child:

- CI green on the latest commit, seen by you. The CI labels the change needs are on
  ([pr-ready.md](../../docs/pr-ready.md#labels-ci-lanes-run-only-when-labelled)): an unlabelled lane shows green
  without running.
- The diff is the todo, all of it. Spec moved to `docs/done/` with `final-size`.
- The child listed its differences from the approved plan and its review-pr findings with how each was handled.
- Simplify commits there (`docs(simplify):`, `chore(comments):`) where needed.

Off → send the fix, check again.

## Merge

- `gh api -X PUT repos/<owner>/<repo>/pulls/<n>/merge -f merge_method=rebase`. One at a time.
- Behind `main` or conflicting → ask the child to rebase, wait for green, merge.
