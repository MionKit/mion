---
name: plan-review
description: Review a todo's plan before the build: goal, size, new code, history, risks, tests. Use on a child's plan.
---

# plan-review

Use [the tool mapping](../TOOLS.md) for assistant-specific calls and fallbacks.

Judge a plan written with [plan-template.md](../implement-todo/plan-template.md) before any code exists.
Output: one verdict + numbered findings sent to the plan's author. Never edits, never builds.

## Read first

- The todo in full: header (`size`), Intent or Problem, Direction or Design, Blockers, Done when, Out of scope.
  A feature part: also its umbrella's `## Parts`.
- The plan. Missing template section → finding 1: "send the full plan".
- The owner's standing direction for this run, if an orchestrator holds one.

## Checks

Each check that fails is a finding: what is wrong, what the plan must say or do instead.

1. **Goal**: the one-line goal is the todo's intent, all of it, nothing more. Done when items can be checked.
2. **Size** ([sizes.md](../create-todo/sizes.md)): the plan's scope fits the size. Grew → resize.
   `must-split` → verdict split. A `feature` umbrella is never planned: [implement-feature](../implement-feature/).
3. **New code**: every new file, type, abstraction, layer, intermediate model, flag, diagnostic or public API has
   a reason the existing code cannot do it. Look for ones the plan builds without listing them.
   An architectural one (a new layer, model or pipeline stage, a public API, a breaking change) → escalate.
   A regex or text search that reads or changes source code → finding: use the AST
   ([code-style.md](../../docs/code-style.md) has the rule and its one exception).
4. **History**: run `git log --since=30.days --oneline -- <the plan's paths>` and search `docs/done/` yourself
   (specs from older releases: `git log --diff-filter=D -- docs/done`).
   The same area was fixed before → the plan says why that did not hold. No answer → finding.
5. **Overlap**: files or behaviour shared with other running work or open todos. Conflicting decisions or order.
6. **Risks**: each named risk has a check, each blocker the todo lists has its solution in the plan. Unnamed ones:
   wire / API output, breaking change, perf path, known scriptc bug, generated output, target-specific behaviour.
7. **Limits**: the plan names what the finished work will not cover (inputs it cannot reach, skipped targets or
   packages, kept workarounds) and where users read it. A partial fix that calls itself complete → finding.
8. **Tests**: placement per the package's `test/AGENTS.md`. They check behaviour, not implementation.
   No case moved out of a lane, skipped, or hidden to keep a pin or a count.
9. **Docs and release**: user-facing change has its page. Breaking → `!` commit, release note.
10. **Order**: steps in node order where the work follows node kinds, each step left green.
11. **Questions**: answer from the code what the code answers. Only owner decisions stay, each with a recommendation.

## Second look

`complex` → before the verdict, one fresh independent planning agent (tool mapping) gets the todo and
the plan, nothing else, and is asked: what does this plan miss, what would you build instead, smaller? Weigh its
answer under the checks above.

## Verdict

- **approve**: no findings.
- **approve with changes**: findings the author applies without another review.
- **revise**: findings that change the approach. The author sends the plan again.
- **split**: the size is `must-split`, or the plan covers a `feature` umbrella. Send the parts; each gets its own
  todo and plan.
- **escalate**: an owner decision (check 3, or a question only the owner answers). Ask the owner in one message,
  every open decision with a recommendation. The author waits.

Send the verdict and the numbered findings. The author answers each by number.
Decisions taken (yours and the owner's) go into the todo's plan section when the author records it.

## While building and after

- `complex`: the author sends one check-in after the first step: still the approved plan, or what
  changed. A change of approach → review again.
- At the PR: the author lists every difference from the approved plan, and the review-pr findings with how each
  was handled. Compare those, not just the diff against the todo.
