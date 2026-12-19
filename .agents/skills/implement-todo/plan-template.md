# Plan template

Every plan, every section, in this order. One line where one line says it. The plan reviewer
([plan-review](../plan-review/)) checks it section by section.

1. **Goal**: the todo's intent in one line, and its Done when.
2. **Size**: the header size, kept or changed with the reason ([sizes.md](../create-todo/sizes.md)).
   A part of a feature: the part's own todo, its umbrella line, and its `Todo check` ([part-check.md](part-check.md)).
3. **Change**: what changes, key files, in build order. Node order where the work follows node kinds.
4. **Reuse and new**: the existing code each step extends. Then every NEW thing: file, type, abstraction, layer,
   intermediate model, flag, diagnostic, public API. Each with why the existing code cannot do it. None → "none".
5. **History**: recent PRs and todos on the same files or behaviour (`git log --since=30.days -- <paths>`,
   `docs/done/`). The area was fixed before → why that fix did not hold and why this one will.
6. **Risks**: wire or API output change, breaking change, perf-sensitive path, known scriptc bug, generated output
   change, target-specific behaviour. Each with how it is checked. None → "none".
   Source code read or changed through text → redo the step on the AST ([code-style.md](../../docs/code-style.md)).
7. **Tests**: layer, placement (the package's `test/AGENTS.md`), what they pin. Both marker shapes if applicable.
   No case moved out of a lane, skipped or hidden to keep a pin.
8. **Docs**: page + existing or new section, or "none, because …". Breaking → `!` commit and release note.
9. **Fuzzing**: proposed + confirmed, or "not a fuzz candidate because …".
10. **Questions**: only what reading the code cannot answer, each with a recommended answer.
11. **Finish**: gate, `final-size`, `git mv` the spec into `docs/done/`.
