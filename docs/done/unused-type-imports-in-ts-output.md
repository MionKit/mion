---
type: fix
spec: guidelines
size: medium
final-size: medium
status: done
created: 2026-12-27
---

# A type import used only by a pure function stays unused in the TypeScript output

## Size

`medium`: one area (the rewrite of the emitted source file), but it needs a new step that finds which imports lost
their last use.

Final size: `medium`, as planned.

## Order

After the breaking release (owner, 2026-12-31).

## Intent

A TypeScript build (`emitMode: 'ts'`) moves a pure function's body, with copies of its types, into a generated module.
The import those types came from stays in the emitted source file with nothing left to use it. A project that checks
the output with `noUnusedLocals` gets errors it cannot fix in its own source.

## Context

Reproduced on `main`, 2026-12-27:

```ts
// src/main.ts
import type {UserId} from './models.ts';
export const isUser = registerPureFn((id: UserId): boolean => id.length > 0);

// dist/main.ts
import type {UserId} from './models.ts'; // error TS6133: 'UserId' is declared but its value is never read.
export const isUser = registerPureFn(__rt_pf$…, '…');
```

Nothing breaks without `noUnusedLocals`: the code runs and typechecks. The JavaScript output is not affected, because
TypeScript already handles these imports there.

Each import shape, checked with `noUnusedLocals`, where only the pure function used `A`:

| Import in the emitted file              | Error                                 |
| --------------------------------------- | ------------------------------------- |
| `import type {A} from './types.ts'`     | `TS6133`                              |
| `import {A} from './types.ts'`          | `TS6133`                              |
| `import {type A} from './types.ts'`     | `TS6133`                              |
| `import type * as T from './types.ts'`  | `TS6133`                              |
| Two or more names, all unused           | `TS6192`, once for the whole import   |
| `import type {A, B}`, `B` still used    | `TS6196` or `TS6133`, on `A` only     |
| `import {A, val}`, `val` still used     | `TS6133`, on `A` only                 |
| `A` is also used outside the function   | None                                  |

A type declared in the same file and used only by the pure function has the same problem: `interface Local {…}` gives
`TS6196`.

`import type` against a value import matters when the last name goes:

- `import type {A} from './types.ts'` never runs the module, so the whole line can go.
- `import {type A} from './types.ts'` still runs the module under `verbatimModuleSyntax`: TypeScript writes
  `import {} from './types.js'`. Dropping the line would drop the module's side effects. Leaving
  `import {} from './types.ts'` keeps them, gives no unused error, and TypeScript still drops it without that setting.
- A plain `import {A}` of a type is an error under `verbatimModuleSyntax` (`TS1484`). The empty form is right there too.

Options:

1. **Remove only the names the move left unused (recommended).** After the bodies move out, a name whose every use was
   inside them goes. An `import type` with no names left goes whole. A value import with no names left becomes
   `import {} from '…'`.
2. **Leave it and document it.** Costs nothing, and a project can turn `noUnusedLocals` off for the output. Fair if
   nobody checks the output with that flag.
3. **Remove every unused import.** Rejected: an import the author left unused is theirs, and their own source check
   already reports it.

Owner, 2026-12-31: option 1.

## Direction

Option 1. The implementer plans the details. A fix must keep:

- Imports the author already left unused, exactly as written.
- Line numbers of the code that stays, so source positions still match.
- JavaScript output byte for byte: this is only for the TypeScript output.
- Which modules run, and in which order.

Decide in the plan whether a non-exported type in the same file goes too. Removing one can leave another type or
import unused, so it has to repeat until nothing changes. Suggested: include it only if that stays simple, otherwise
name it under Limits.

## Limits

- A type declared in the same file, used only by the pure function and not exported, keeps its `TS6196`. Export it.
  Removing it could leave another type or import unused, so it would have to repeat.
- `import A = require('…')` and an import TypeScript cannot resolve are left as written.
- A name that only a `{@link A}` comment still uses goes too.

## Docs

Docs: none, because no page describes the imports of the TypeScript output.

## Done when

- Every import row above typechecks with `noUnusedLocals` in a compile test.
- A test pins that an import the author left unused stays.
- A test pins that a value import with no names left still runs its module under `verbatimModuleSyntax`.
- The JavaScript output is unchanged.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: drop each name whose every use moved (approved 2027-01-02)

One step in the transform of a source file, only for `mion compile` writing a TypeScript tree. For each imported name
it counts the uses inside the code the build replaces and the uses outside. A name with uses inside and none outside
goes. A name with no use at all is the author's own and stays.

- Uses are matched by what TypeScript says the name means, so another `A` in an inner scope does not count.
- `export {A}`, `export type {A}` and `{A}` as a short property count as uses outside. So does `<div/>` for `React`.
- No edit spans a line break, so no line moves.
- A value import left empty becomes `import {} from '…'`. Checked with `verbatimModuleSyntax` on and off: the same
  modules run as with the source.

Changed: `pkg/tsimports/unused.go` (new), called from `opTransform` through `pkg/compiler/resolver/unusedimports.go`.

Tests: every row of the table, compiled and checked with `noUnusedLocals`, plus one Go row for each import shape and
each kind of use that must keep the import, and one for each kind of replaced code.
