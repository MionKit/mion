# Supervising

## Check

Each child tagged `claude-orchestrate`: `get_session`, `list_events` (kinds `user`, `assistant`, `result`, limit 100).

- Waits for plan → [Plan](#plan). Asks a question → answer it, or ask the user if only they can.
- Quiet 20 minutes, or turn failed → message it to report and go on. Notifications can stop: never only wait.
- PR open → check CI yourself. Red → tell it to fix. Green → [PR](#pr).
- A todo it waited on merged → start its child.

## Plan

Approve when it:

- does what the todo asks, all of it, nothing more (the todo's Out of scope holds);
- follows `AGENTS.md`, the touched areas' AGENTS.md and how `main` already does it;
- names its tests, its docs page (or why none) and its fuzzing decision.

Else send what to change.

## PR

Quick, the deep review ran in the child:

- CI green on the latest commit, seen by you. The CI labels the change needs are on
  ([pr-ready.md](../../docs/pr-ready.md#labels-ci-lanes-run-only-when-labelled)): an unlabelled lane shows green
  without running.
- The diff is the todo, all of it. Spec moved to `docs/done/`.
- Simplify commits there (`docs(simplify):`, `chore(comments):`) where needed.

Off → send the fix, check again.

## Merge

- `gh api -X PUT repos/<owner>/<repo>/pulls/<n>/merge -f merge_method=rebase`. One at a time.
- Behind `main` or conflicting → ask the child to rebase, wait for green, merge.
