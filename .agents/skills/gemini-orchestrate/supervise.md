# Supervising

## Check

Run `manage_subagents` (`Action: "list"`) for every active child (`conversationId`, `state`, `transcript`).

- Child sent a plan → [Plan](#plan). Asked a question → answer via `send_message`, or ask the user if only they can.
- Child `idle` or `errored` without a green PR → read its last message or transcript, then `send_message` to resume.
- **Before spawning any child or continuation**: check `free -h`; if no active subagent owns them, kill orphaned
  test/resolver processes (`pkill -f 'mion-bin/mion|vitest' || true`) so stale processes never pile up into OOM.
- **After quota limit or environment restart**: run `manage_subagents` (`list`), `git status`, `git log -n 5 --oneline`,
  and `gh pr list --state open`; `kill` any errored or stale subagents; clean up orphaned `mion`/`vitest` processes;
  spawn a fresh continuation subagent from the saved branch and working tree (telling it not to re-send an approved
  plan).
- PR open → check CI yourself (`gh pr checks <n>`). Red → `send_message` child to fix. Green → [PR](#pr).
- A todo another waited on merged → start the next child.

## Plan

Approve via `send_message` when it:

- does what the todo asks, all of it, nothing more (the todo's Out of scope holds);
- follows `AGENTS.md`, the touched areas' AGENTS.md, and how `main` already does it;
- names its tests, its docs page (or why none), and its fuzzing decision.

Else `send_message` what to change.

## PR

Quick, the deep review ran in the child:

- CI green on the latest commit, seen by you (`gh pr checks <n>`). Required CI labels are on
  ([pr-ready.md](../../docs/pr-ready.md#labels-ci-lanes-run-only-when-labelled)): an unlabelled lane shows green
  without running.
- The diff is the todo, all of it. Spec moved to `docs/done/`.
- Simplify commits there (`docs(simplify):`, `chore(comments):`) where needed.

Off → `send_message` the fix, check again.

## Merge

- `gh api -X PUT repos/<owner>/<repo>/pulls/<n>/merge -f merge_method=rebase`. One at a time.
- Behind `main` or conflicting → `send_message` child to rebase (`--force-with-lease`), wait for green, merge.
- After merge: `manage_subagents` (`Action: "kill"`) for that child, `git fetch origin`, and remove its worktree if
  parallel.
