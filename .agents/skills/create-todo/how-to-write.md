# How to write the body: ideas, not code

A todo explains the work. implement-todo turns it into file edits later, against the code as it is then.
Paths, line numbers and private names tend to go stale before that, and an edit list hides the idea behind it.
These are guidelines for both specs, guidelines and full plan: use judgment. The file-level plan is implement-todo's.

## The idea

Aim to write what a reader new to this code needs to understand the problem and judge the fix, more than what
to type.

| Usually write                                                    | Usually leave out                                 |
| ---------------------------------------------------------------- | ------------------------------------------------- |
| Behavior: what happens today, what should happen                 | File paths, line numbers                          |
| The model: the pieces, what each one owns, how data flows        | Private function, variable, field and type names  |
| Areas by role: "the Go resolver", "the client package"           | Edit lists: "in X, rename Y, then add Z"          |
| Public names a user sees: API, options, CLI flags, diagnostics   | Code of the fix, diffs, test file placement       |
| Facts found, as statements, with how to re-check them in words   | Raw command output, search dumps                  |
| A tiny example of the behavior: input, wrong output, right one   | Step by step instructions the implementer re-does |

- A word the whole project uses for a concept ("run type", "marker", "kind") is vocabulary, not a pointer: keep it.
  Define it in one line if a newcomer would not know it.
- Counted something → what, how many, and why it matters. The implementer re-counts.
- About to write a path → first try the job that code does instead.

## When a specific name helps

Exceptions are fine when the name carries the meaning and a description would be vaguer:

- The file is the subject: a config file, a lockfile, a workflow, a generated output the todo is about.
- A short, stable entry point the reader would not find by its role alone. Name it, skip the line number.
- A tiny repro whose code is the behavior (a type and the wrong output it gets).

Ask: will this still make sense after the code moves, and does it explain anything a description would not?

## Wrong / right

Wrong, an edit list:

> In `reflection/value_nondata.go:41`, inline `valueNonDataArm(node.Kind)` into `valueWalk.value`.

Right, the idea:

> The non-data check looks up a helper per type kind, then calls it. Kinds it does not list fall to a default
> answer, so a new kind gets a silent guess. Make it one switch that names every kind: a new kind needs a decision.

Wrong, proof as a dump:

> `rg -n 'default:' pkg/ | wc -l` → 41

Right, proof as a fact:

> About 40 walks over kinds end in a catch-all branch. Re-check by listing each walk's fallback.

## Guidelines body

Short: the concept, the issue, what to do. The implementer investigates and plans.

- `## Size`: one line, why ([sizes.md](sizes.md)).
- `## Intent`: what and why, in the user's terms.
- `## Context`: [write.md](write.md#context).
- `## Direction`: rough approach + constraints found. Say plainly the implementer plans the details.
- `## Docs`: [write.md](write.md#docs-section).
- `## Done when`: the acceptance bar, ending with both simplification passes.

## Full plan body

Deep investigation, written as ideas. It aims to settle every design question, so the implementer mostly maps
it to code.
Reader test: someone who knows the project but not this code gets the problem, the design and every risk.

- `## Size`: as above.
- `## Problem`: what is wrong or missing, who notices, a tiny example.
- `## Context`: how the involved parts work today, as a model (pieces, jobs, flow), + [write.md](write.md#context).
- `## Blockers`: all that could stop or break the work, each confirmed by investigation rather than guessed.
  Per blocker: what it is, why it blocks, the solution, the options rejected with why.
  Owner must settle it → mark it open, with a recommendation. None → "none found", and what was checked.
- `## Design`: the final implementation as concepts. End state first: the new or changed pieces, what each owns,
  how they fit, what is reused, what is new and why. Then the stages in order, each a working step, not an edit.
- `## Tests`: the behaviors pinned and the layer (Go unit, JS unit, end to end).
  Marker API involved → both `getRunTypeId` call shapes.
- `## Docs`: [write.md](write.md#docs-section).
- `## Fuzzing` (a feature): the cheap oracle, or why none.
- `## Out of scope`: what this todo leaves out, and who takes it (a later part by number, or nobody).
- `## Done when`: concrete, checkable.

Skip or merge a section that has nothing to say; say why in one line.

### Blocker example

> **The client bundle has a size budget.** The new validator adds code to every client bundle, so the size check
> fails. Solution: generate the validator only for routes that use it. Rejected: a runtime on/off switch, the code
> still ships.

### Design example

> End state: every walk over type kinds is one switch naming each kind; kinds with the same answer share a case.
> Helpers that look at one node and never visit children keep their names but also list every kind.
> Stages: 1. the rule docs describe the pattern. 2. the reflection walks follow it. 3. the printers follow it.
