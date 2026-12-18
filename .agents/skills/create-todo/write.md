# Writing the todo

Read before drafting (step 4) and use it when writing (step 6). File name, date and header: [SKILL.md](SKILL.md).
These are guidelines for both specs, guidelines and full plan: use judgment.

## Ideas, not code

A todo explains the work. implement-todo turns it into file edits later, against the code as it is then.
Paths, line numbers and private names tend to go stale before that, and an edit list hides the idea behind it.
Aim to write what a reader new to this code needs to understand the problem and judge the fix.

| Usually write                                                  | Usually leave out                                 |
| -------------------------------------------------------------- | ------------------------------------------------- |
| Behavior: what happens today, what should happen               | File paths, line numbers                          |
| The model: the pieces, what each one owns, how data flows      | Private function, variable, field and type names  |
| Areas by role: "the Go resolver", "the client package"         | Edit lists: "in X, rename Y, then add Z"          |
| Public names a user sees: API, options, CLI flags, diagnostics | Code of the fix, diffs, test file placement       |
| Facts found, with how to re-check them in words                | Raw command output, search dumps                  |
| A tiny example of the behavior: input, wrong output, right one | Step by step instructions the implementer re-does |

- Project vocabulary ("run type", "marker", "kind") is not a pointer: keep it, define it if a newcomer needs it.
- Counted something → what, how many, why it matters. The implementer re-counts.
- A specific name helps when it carries the meaning: the file is the subject (a config, a lockfile, a workflow),
  a stable entry point its role alone would not find (skip the line number), a tiny repro whose code is the bug.
  Ask: still true after the code moves, and says more than a description would?
- Older todos in `docs/todos/` cite `file:line` heavily: not a model to copy.

Wrong / right:

- Wrong: "In `reflection/value_nondata.go:41`, inline `valueNonDataArm(node.Kind)` into `valueWalk.value`."
- Right: "The non-data check looks up a helper per type kind. Kinds it does not list fall to a default answer, so
  a new kind gets a silent guess. Make it one switch naming every kind: a new kind then needs a decision."
- Wrong: "`rg -n 'default:' pkg/ | wc -l` → 41". Right: "About 40 walks over kinds end in a catch-all branch."

## Guidelines body

Short: the concept, the issue, what to do. The implementer investigates and plans.

- `## Size`: one line, why ([sizes.md](sizes.md)).
- `## Intent`: what and why, in the user's terms.
- `## Context`: below.
- `## Direction`: rough approach + constraints found. Say plainly the implementer plans the details.
- `## Limits`: what the approach will not cover, if already known (same rule as the full plan).
- `## Docs`: below. `## Done when`: the acceptance bar, ending with both simplification passes.

## Full plan body

Deep investigation, written as ideas. It aims to settle every design question, so the implementer mostly maps it
to code. Reader test: someone who knows the project but not this code gets the problem, the design, every risk.

- `## Size`, then `## Problem`: what is wrong or missing, who notices, a tiny example.
- `## Context`: below, led by how the involved parts work today as a model (pieces, jobs, flow).
- `## Blockers`: all that could stop or break the work, each confirmed rather than guessed. Per blocker: what it
  is, why it blocks, the solution, the options rejected with why. Owner must settle it → open, with a
  recommendation. None → "none found", and what was checked. E.g. "**The client bundle has a size budget.** The
  new validator adds code to every bundle. Solution: generate it only for routes that use it. Rejected: a runtime
  switch, the code still ships."
- `## Design`: the final implementation as concepts. End state first: the new or changed pieces, what each owns,
  how they fit, what is reused, what is new and why. Then the stages in order, each a working step, not an edit.
  E.g. "End state: every walk over type kinds is one switch naming each kind. Stages: 1. the docs describe the
  pattern. 2. the reflection walks follow it. 3. the printers follow it."
- `## Tests`: the behaviors pinned and the layer (Go unit, JS unit, end to end). Marker API → both
  `getRunTypeId` call shapes.
- `## Docs` (below), `## Fuzzing` (a feature: the cheap oracle, or why none).
- `## Out of scope`: what this todo leaves out, and who takes it (a later part by number, or nobody).
- `## Limits`: what the finished work still will not cover (inputs it cannot reach, targets or packages it skips,
  workarounds it keeps), each with its effect on the user. A partial fix says so here, never only in the PR.
- `## Done when`: concrete, checkable.

Skip or merge a section with nothing to say; say why in one line.
A `feature` umbrella (`feature-<slug>/feature.md`, [sizes.md](sizes.md#feature)) adds `## Parts`: one line per part.

## Context

The implementer, a plan reviewer or a child session reads only the todo. Whatever was discussed and is not
written here is lost. Both shapes carry `## Context`, as long as it needs to be:

- How the involved code works today, as explained or found in the conversation: the model, the flow, the concepts.
- Architecture decisions taken with the user, each with its reason. A rule the user stated → their words, quoted.
- Options considered and rejected, each with why, so the implementer does not propose them again.
- Constraints and preferences: what must not change, order, compatibility, style, scope the user drew.
- Open questions the user left open, marked as open, never answered for them.

No conversation behind the todo (a finding, a quick note) → what you verified, and "no prior discussion".
Points only, no narrative of who said what when. Never cite another todo (Never in [SKILL.md](SKILL.md)).

## Docs section

`## Docs` names the page, "existing section <title>" or "new section" (or "none, because …").
Every `## Docs` section, both shapes, ends with this step, word for word (line break optional):

```markdown
Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.
```

- Every `## Done when` lists both passes: "the simplify-docs pass ran on every touched page and the
  simplify-comments pass on every touched source file, each committed on its own".
- No docs impact → "Docs: none, because …", skip the docs line. Touches any page or example → never skip.
- Comments pass: no opt-out short of a branch that touched no source file.
