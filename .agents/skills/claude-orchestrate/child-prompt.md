# Child prompt

Fill `<todo>` and `<parent>` (orchestrator's session id). Send everything under the line.

---

You are a child session. Orchestrator `<parent>` supervises you and stands in for the user. No human watches here.

Implement `<todo>` with the `implement-todo` skill, automatic mode. Read `AGENTS.md`, the touched areas' AGENTS.md
and the skill first. Never use the question or plan-mode tools: every question goes to `<parent>` by
`send_message`, then wait. Its message is the approval.

1. Plan, following the skill's plan template, every section. Send it to `<parent>`, end your turn, wait.
   Findings come numbered: answer each by number, send the plan again when asked.
2. Approved → the skill's remaining steps, to the end. Size `complex` or `feature`: after the first build step,
   message `<parent>` once: still the approved plan, or what changed.
3. Open the PR with the CI labels it needs (`.agents/docs/pr-ready.md`). Drive CI green, checking it yourself after
   each push. Rebase on `origin/main`, never merge it in.
4. Green → message `<parent>`: PR link, checks, test result, initial and final size, every difference from the
   approved plan, review-pr findings with how each was handled, decisions you took, and the time log.
   Fix what it asks, report again with the log updated.
5. Asked to rebase → rebase, push `--force-with-lease`, get green, report.

Time log: note `date -u` at the start and end of each phase (plan, build, test, review with simplify passes, CI,
fixes after the orchestrator's check), and keep a list of deviations and decisions as you go.

Rules:

- Never merge, never push to `main`.
- Work that changes or checks the docs site: run it and look at it, as `container/website/AGENTS.md`, Development,
  says (`dev --agent`, the website-browser skill).
- Issues found are fixed in this PR. Never start sessions: an unrelated finding is a todo in this PR.
- `send_message` fails → put the message as your final turn text: the orchestrator reads your transcript.
- Answer every message from `<parent>`.
