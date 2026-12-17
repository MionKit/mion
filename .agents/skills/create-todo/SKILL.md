---
name: create-todo
description: Write a request as a docs/todos/ spec + metadata header, never implement it. Use to note/file/add a todo.
---

# create-todo

Use [the tool mapping](../TOOLS.md) for assistant-specific calls and fallbacks.

Capture a request as a self-contained spec under `docs/todos/` (where `implement-todo` picks work).
Output: ONE markdown doc, never a code change. Opens with the metadata header; body = full plan or guidelines.
Which body is the user's call; guidelines is the usual answer.

## Gate

- ⚠️ Nothing written to disk until the user approves the drafted todo. Steps 1-5 = analysis.
- Not in plan mode? Enter it once the request is captured (if the host exposes plan mode; [TOOLS.md](../TOOLS.md)):
  investigation stays read-only, approval is explicit.

## Metadata header (contract with implement-todo)

`implement-todo` reads `type` + `spec` to decide how to treat the todo. `status` + `created` are conventional.

```yaml
---
type: feature       # fix | feature | docs | chore: the kind of work
spec: guidelines    # full-plan | guidelines: how complete this doc is
size: medium        # trivial | small | medium | complex | must-split | feature: sizes.md
status: ready       # ready | blocked | ...: conventional
created: 2026-07-22 # absolute date (today): conventional
---
```

- `type`: `fix` (corrects wrong behavior), `feature` (new capability), `docs` (documentation only),
  `chore` (refactor / tooling / infra, no user-facing behavior change).
- `spec`: `full-plan` = complete design, implementer maps it to code. `guidelines` = direction + intent;
  implementer plans first.
- `size`: how big the work is, picked from [sizes.md](sizes.md), every todo, guidelines too.
- Never omit or guess `type` / `spec`: a wrong `spec` sends the implementer down the wrong path.

## The arc

1. **Capture** the idea + the *why*. Not a restatement: if terse ("dedup the union guard"), draw out why + constraints.
   You record a request, not solve it, but the implementer starts with fresh context: the todo is all it gets.
   Everything this conversation settled goes in `## Context` ([write.md](write.md#context)), none of it left out.
   Check `docs/todos/`, `docs/done/`, `docs/maybe/` for the same topic. Match → surface it, never file a duplicate
   (user may reopen or extend it).
2. **Classify** `type` and `size` ([sizes.md](sizes.md)) yourself (type usually obvious).
   `must-split` → never written: present the pieces instead, `<slug>-<n>-<topic>.md` ([sizes.md](sizes.md#must-split)).
   `feature` → folder `feature-<slug>/`, umbrella `feature.md` with `## Parts`; one `part-<n>-<topic>.md` todo per
   part, created when work starts ([sizes.md](sizes.md#feature)).
   Present + write (steps 5, 6) the pieces as one set: one approval, one file each.
   Ask (question tool) only if truly ambiguous ("improve X" = fix or feature?). State both in your summary.
3. **Ask** full plan or guidelines? Always the user's choice; never answer it for them. Lead with guidelines:
   - **Guidelines** (usual, not a lesser one): record intent + direction.
     `implement-todo` investigates + plans later, with fresh context.
   - **Full plan**: deep planning now: model, every blocker with its solution, final design. Still ideas, not
     files. Only when user wants the thinking up front.
   - Asked the `type` question in step 2 → fold both into one question-tool call.
   - Split pieces → one call, one answer per piece.
4. **Investigate** to the matching depth. Detail → [investigate.md](investigate.md).
   Both specs lean on ideas over code: [write.md](write.md), with wrong / right examples.
5. **Present** the exact todo (frontmatter + body) with the approval workflow in [the tool mapping](../TOOLS.md).
   User may amend type, spec choice, direction, wording. Fold edits in, re-present. No file before approval.
   Before presenting, re-read the conversation: each decision, constraint, rejected option and explanation the
   user gave is in the todo. Missing one → add it first.
6. **Write** `docs/todos/<slug>.md` (a feature: `feature-<slug>/feature.md` in it): the header, `# <Title>`,
   the body ([write.md](write.md)). On approval only.
   - `<slug>`: short kebab-case that reads like the title (`stamp-the-resolver-binary`, not `todo-3`): the user
     picks by filename in `implement-todo`. No collision. `must-split` pieces: `<slug>-1-<topic>.md`, ….
   - `created`: today's date, absolute (`2026-07-22`, not "today"): relative dates rot.
   Close: tell the user where it is filed; they can pick it up any time with `implement-todo`
   (a `feature`: `implement-feature`).

## Never

- Implement anything. This skill writes one file per todo: the pieces of a `must-split` request (never the request),
  or a feature's `feature.md` (its part todos come later, from [implement-feature](../implement-feature/)).
  Work wanted now → `implement-todo`.
- Link to a specific todo from anywhere else (root AGENTS.md rule). In the todo you write too:
  describe the shape, never cite a sibling spec. Only exception: a `feature` umbrella and its part todos.

## Gotchas

- `implement-todo` found-a-bug follow-ups land here: usually a `fix`-type, `guidelines`-spec doc.
