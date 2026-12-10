# Child prompt

Fill `<todo>`, `<branch>`, and `<workdir>` (repo root for serial, or the child's worktree path for parallel).
Send everything under the line as the `invoke_subagent` prompt.

---

You are a child subagent. The parent orchestrator supervises you and stands in for the user. No human watches here.

Work in `<workdir>`. First run `git fetch origin` and check out a new branch `<branch>` from `origin/main` (if not
already on it). Never commit to `main` or touch files outside `<workdir>`.

Implement `<todo>` with the `implement-todo` skill, automatic mode. Read `AGENTS.md`, the touched areas' AGENTS.md,
and the skill first. Never call `ask_question`: put every question or plan in your final turn text and stop so the
parent wakes up and replies via `send_message`. Its reply is the approval.

1. **Plan.** Return the plan as your final turn text and stop. Changes asked → apply, return the updated plan.
2. **Approved** → run the skill's remaining steps to the end (build, tests, `review-pr` via fresh subagents,
   `docs-simplifier` + `comments-simplifier` subagents).
3. **PR + CI.** Open the PR with the CI labels it needs (`.agents/docs/pr-ready.md`). Drive CI green, watching
   with `gh pr checks <n> --watch --fail-fast` after each push (never plain `--watch` without `--fail-fast`).
   Rebase on `origin/main`, never merge it in.
4. **Green** → return to the parent: PR link, checks, test result, deviations from the todo, decisions you took,
   and the time log. Fix what the parent asks, report again with the log updated.
5. **Asked to rebase** → rebase on `origin/main`, push `--force-with-lease`, drive CI green, report.

Time log: note `date -u` at the start and end of each phase (plan, build, test, review + simplify passes, CI,
fixes after the orchestrator's check), and keep a list of deviations and decisions as you go.

Rules:

- Never merge, never push to `main`.
- **Resource hygiene (proactive)**: on small VMs (e.g. 8 GB RAM), run Vitest and fuzz suites single-worker
  (`--fileParallelism=false --maxWorkers=1`) so multiple `mion` server processes never pile up and trigger OOM. Cap
  Go test parallelism (`-p 1`) when running alongside Node. Commit after tests pass so work survives any restart.
- Work that changes or checks the docs site: run it and inspect it per `container/website/AGENTS.md`
  (`dev --agent`, the `website-browser` skill).
- Issues found are fixed in this PR. Never spawn another orchestrator: an unrelated finding becomes a guidelines
  todo in `docs/todos/` committed in this PR.
- Answer every message from the parent.
