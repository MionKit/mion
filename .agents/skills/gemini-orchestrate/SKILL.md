---
name: gemini-orchestrate
description: Antigravity/Gemini-only: run todos to merged PRs via supervised subagents. Use for a batch of todos.
---

# gemini-orchestrate

**Antigravity/Gemini-only skill.** First check you have `invoke_subagent`, `send_message`, `manage_subagents`,
`create_trigger`, and `gh` rights to merge. Not Antigravity/Gemini or any tool missing → stop and report it
immediately; never run the children in this session.

You supervise: one fresh subagent per todo, you approve plans, check PRs, and merge. Done = every todo merged.
You write no product code. [Tools](../TOOLS.md).

## 1. Ask

One `ask_question` call: pick todos from `docs/todos/` or file new ones ([create-todo](../create-todo/)), and confirm
**serial (default, 1 at a time)** vs **parallel (max 3, only when user asks)**.

## 2. Order

- A todo needing another's result waits for its merge. Todos touching the same files run one after another.
- Skill per child: [implement-todo](../implement-todo/), automatic mode.
- New or unmerged todos → one docs PR, merged to `main` before any child starts.
- Show a table (order, todo, mode, waits for). Start on the user's ok.

## 3. Set up

- Fetch `origin/main` so the base is current and the working tree is clean.
- Backup check every 20 minutes: `create_trigger` (`schedule_type: "cron"`, `cron_expression: "*/20 * * * *"`,
  `resume_current_conversation: true`). Prompt: `"Run the gemini-orchestrate check (supervise.md#check)."`.
- Track each child's `conversationId`, branch, worktree path (if parallel), PR number, and phase timestamps.

## 4. Each child

1. **Workspace**:
   - **Serial (default)**: child cuts a new branch from `origin/main` in the repo root (already bootstrapped).
   - **Parallel**: create `git worktree add ../mion-wt-<slug> -b <branch> origin/main`. Host tools are already
     installed, so only prepare the worktree (`pnpm install --frozen-lockfile` and `pnpm miondevx core build`;
     init submodules only if touching Go). Remove with `git worktree remove` after merge.
2. **Spawn**: `invoke_subagent` with `TypeName: "self"`, `Model: "inherit"` (unless user asked another tier),
   `Role: "Todo Implementer (<slug>)"`. Prompt: [child-prompt.md](child-prompt.md).
3. **Plan**: child returns its plan → [review it](supervise.md#plan), approve or ask changes via `send_message`.
4. **PR + CI**: PR open, CI green → [quick check](supervise.md#pr).
5. **Merge + cleanup**: [merge](supervise.md#merge), `manage_subagents` (`kill`) on the finished child, fetch
   `origin/main` (and remove worktree if parallel). Start the next todo.

A todo asking the owner (a decision only the user can take) → ask the user, pass the answer on via `send_message`.

## Stop

All merged → `delete_trigger` on the backup check, report to the user:

- Per todo: PR link (bookmark with `.url.json`), what merged, deviations from the todo, decisions taken.
- Time per phase (plan, plan wait, build, test, review, CI, fixes after check, merge wait) per todo + totals.
- What slowed the run: stalls, failed turns, CI reruns, rebases.

## Never

- Write product code: send the fix to the child via `send_message`.
- Merge on red or pending CI, or before the quick check.
- Run parallel children in the same working tree, or more than 3 at once.
- Rerun a child's tests or lint in the parent session.
