# Step 6 - Write the doc

On approval only.

- `<slug>`: short kebab-case from the title, reads like it (`stamp-the-resolver-binary.md`, not `todo-3.md`):
  the user recognizes it by filename in the `implement-todo` picker. Check no collision with an existing file.
  Pieces of a `must-split` request share one prefix, numbered: `<slug>-1-<topic>.md`, `<slug>-2-<topic>.md`.
- `created`: today's date, absolute (`2026-07-22`, not "today"): relative dates rot.

```markdown
---
type: <fix | feature | docs | chore>
spec: <full-plan | guidelines>
size: <trivial | small | medium | complex | feature>
status: ready
created: <YYYY-MM-DD>
---

# <Concise title>
```

Body, sized to `spec`: sections, wording and examples in [how-to-write.md](how-to-write.md). Read it before
drafting. Both specs lean on ideas over code: paths, line numbers, private names and edit lists only when they help.
A `feature` umbrella (`feature-<slug>/feature.md`, [sizes.md](sizes.md#feature)) adds `## Parts`: one line per part.
Older todos in `docs/todos/` cite `file:line` heavily: not a model to copy.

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
