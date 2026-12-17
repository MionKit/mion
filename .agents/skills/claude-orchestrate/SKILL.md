---
name: claude-orchestrate
description: Claude-only: run several todos to merged PRs, a supervised child session each. Use for a batch of todos.
---

# claude-orchestrate

**Claude-only skill.** First check that you are running as a Claude agent with cloud session tools (`create_session`,
`get_session`, `send_message`, `list_events`, `create_trigger`) and `gh` rights to merge. Not Claude or any tool
missing → stop and report it immediately; never run the children in this session.

You supervise: one child session per todo, you approve plans, check PRs and merge. Done = every todo merged.
You write no product code. [Tools](../TOOLS.md).

## 1. Ask

One question call: pick todos from `docs/todos/` or file new ones ([create-todo](../create-todo/)), and run in
series or in parallel (max 3).

## 2. Order

- A todo needing another's result waits for its merge. Todos touching the same files run one after another.
- Sizes ([sizes.md](../create-todo/sizes.md)): a `must-split` todo is split before any child starts. A `feature`
  umbrella is never a child's todo: its part todos go in the docs PR, then one child per part todo, in order.
- Skill per child: [implement-todo](../implement-todo/), automatic mode.
- Children clone `main`: new or unmerged todos → one docs PR, merged before any child starts.
- Show a table (order, todo, waits for). Start on the user's ok.

## 3. Set up

- Your session id: `get_session`, no id.
- A check every 20 minutes (`create_trigger`, `*/20 * * * *`). Refused → three hourly ones at :15, :35, :55.
  Prompt: "Run the claude-orchestrate check (supervise.md#check)."

## 4. Each child

1. `create_session`: this repo as `source_url`, title = todo title, tag `claude-orchestrate`, model and effort as the
   user asked (default this session's model, `medium`; fixed at create). Prompt: [child-prompt.md](child-prompt.md).
2. Plan sent → [review it](supervise.md#plan) with the [plan-review skill](../plan-review/), send the verdict.
3. PR open, CI green → [quick check](supervise.md#pr).
4. [Merge](supervise.md#merge). Start what waited on it.

A todo asking the owner (a decision only the user can take) → ask the user, pass the answer on.

## Stop

All merged → disable the checks, report to the user, so the workflow can be traced and changed:

- Per todo: PR, what merged, deviations from the todo, decisions taken (the child's and yours).
- Time per phase (plan, plan approval wait, build, test, review, CI, fixes after your check, merge wait) per todo,
  plus totals: from the children's reports and the session timestamps.
- What slowed the run: stalls, failed turns, CI reruns, rebases.

## Never

- Write product code: send the fix to the child.
- Merge on red or pending CI, or before the quick check.
- Run clashing children together, or more than 3 at once.
- Rerun a child's tests or lint.
