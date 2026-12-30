---
type: feature
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 7d: pure function modules write no `any` under target scriptc

## Size

`complex`: one PR in Go: the pure function typed copier (`cachegen/purefunctions`), the installed package pure
function index (`cachegen/purefnindex`, the `mion-pure-fns/index.json` rows), and one or two new diagnostics
(`diagnostics/codes_purefn.go`, following the add-diagnostic skill: corpus rows, nested grid, paired marker tests).
Docs on two guide pages. No run-types TS change. Plain typed builds get the better copies and the class and enum
imports too; only the refusals are scriptc-only. `complex` and not `medium` because
of the new diagnostics and the artifact field.

## Problem

When mion copies a pure function's body into its typed module (`<genDir>/types/pf/**/*.ts`), every type it cannot
copy becomes `any`. Under target scriptc an `any` parameter makes the pure function, and every generated function that
calls it with a typed value, box and run on scriptc's dynamic tier. Nobody sees it: the typed module typechecks.

Tiny example:

```ts
// user code
class Box { constructor(public v: number) {} }
registerPureFn(function addBox(b: Box, n: number): number { return b.v + n; });
// typed module today
export function addBox(b: any, n: number): number { return b.v + n; }
```

The typed module also spells the signature out as the alias callers fetch the function with (`export type __rt_pf… =
(b: any, n: number) => number`), so an `any` the copier writes also flows into every caller.

## Status

Blocked by the order of the feature: parts 1a to 7 merge first. The feature's prerequisites (optimised generated code,
visitor contract test, generated mocks) are merged; checked against main on 2026-12-30. Order: 7 → 7b1 → 7b2 → 7c → 7d
→ 8a. This part may run beside parts 7b1 and 7b2: it touches only Go in the pure function copier, the pure function
index and the diagnostics registry, which 7b1 and 7b2 do not touch. It must merge before part 8a.

## Context

### Owner rules and decisions that bind this part

- Umbrella (2026-12-15): nothing stays on the dynamic tier by choice; the only exception is a registered scriptc bug.
  Same JS behaviour on Node.
- Overall note (owner, 2026-12-25): "the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions".
- 7d (owner, 2026-12-25): "copy what checker prints structurally, else refuse under scriptc with clear error naming
  the type; untyped param = author's any; plain builds unchanged." The diagnostic is error level.
- Split (owner, 2026-12-25): "7d may run beside 7b".
- **Written `any` / `unknown` refused** (owner, 2026-12-25, owner question 1): an explicitly written `any` or
  `unknown` in a user pure function is refused under target scriptc, like a type the user wrote as `any` elsewhere;
  built-in pure functions are exempt. Plain builds keep today's output for these refused cases.
- **Every typed build** (owner, 2026-12-25, after the plan): copies and class / enum imports land on every typed
  build (emit mode `ts` and target scriptc), not only scriptc. This replaces the 7d decision's "plain builds
  unchanged" for everything but the refusals: a plain typed build never refuses, it keeps today's `any` where no copy
  is possible.
- **Classes and enums follow the existing importable-signature rule** (owner, 2026-12-25, owner question 2: the owner
  pointed to the rule already written for typed pure fn call sites). That rule, on every target: every type a pure
  function's signature names must be exported from the top level of its module (or by an entry of its package's
  `exports`) and is imported by name by generated code, else `purefn-signature-type-not-exported`. This part applies
  the same rule to the classes and enums the typed copier meets: it imports the exported named type, and never prints
  a class or an enum structurally.

### Where the copier writes `any` today (`typedtext.go`, `typedtext_test.go`, 2026-12-30)

- A type reference to anything but a top-level type alias or interface (`copyable`): a class (`Box`), an enum, an
  interface inside `declare module`.
- **A type with a key read from a module's value** (`{[brand]: 1}`, `interface Row {[Kind.A]: number}`): the copy cannot
  stand alone, so the whole type, alias or interface becomes `any` (`transformTypeLiteral`, `standsAlone`,
  `isModuleKey`). Most `TF` formats are such types: today's guide tip says to use a plain `string` for a strict build.
- `Box<Other>`: a non-copyable reference drops its type arguments with it.
- `typeof x` for an outer value (`cfg: typeof config` → `any`): `transformTypeQuery` keeps `typeof x` when the span or
  the platform declares `x`, else prints `x`'s type only when the print "names nothing" (an `as const` list). The test
  table (`typeofRows`) answers `any` for: exponent and small exponent literals (`1e21`, `1e-7`), a bigint literal
  (`10n`), an identifier property (`{a: 1} as const`), a method, a named parameter, an index signature, a named tuple
  member, a rest element, template literal types, an enum member (`Color.Red`), a type alias, a global class (`new
  Date()`), a unique symbol (`Symbol()`), `1 as any`, a property name with no ASCII letter (`{é: 1}`). The table's
  comment: "Kept on purpose until a later decision lifts them: the `oddity:` rows, and any identifier property or
  parameter name counting as a name". `namesNothing` cannot tell a property or parameter name from a type name, so it
  counts both. Quoted and numeric properties, keyword-named ones, keyword types, `unknown`, unions, `keyof` and
  readonly tuples already copy.
- `import('./x').T` that cannot be copied (`transformImportType`).
- An outer generic factory type parameter used by the inner function (`function <T>() { … (a: T) }` → `a: any`,
  since the factory is emitted without `<T>`; test row `_same<U>(a: any, b: U)`).
- An untyped parameter with no contextual type (`transformParameter`): `_loose(value: any, …)`, `{a, b}: any`,
  `...more: any`, a bare arrow parameter (parenthesised first). Written because the module checks under
  `noImplicitAny`.
- A printed type at the printer cut (`printerCut = 2_000_000` characters).
- `contextuallyTyped` excludes the root function (the registration call that types it is not shipped), so override
  functions and batch mappers with untyped parameters get `any`; the documented form is `overrideJsonEncoder<User>
  ((user) => …)`. A `.js` pure function has no types at all.

### Related rules that exist

- `purefn-untyped-signature` (error): `registerPureFn` / `registerPureFnFactory`'s own function in a TS file needs
  written parameter and return types; overrides, batch mappers and JS files are exempt. `purefn-signature-type-not-
  exported` (error) for a signature naming a type that is not exported. Owner rule recorded in the diagnostics docs:
  "every pure fn has a written, importable signature, on every target".
- `purefn-too-many-copied-types` (dev error, raised on typed emit): over 20 types copied into one module; built-ins
  exempt (`!purefnids.Has(id)`).
- `purefn-src-untyped` (dev error): an installed package's pure fns served untyped (its `src` could not type them).
- `createPureFnTS`: an empty typed text falls back to `tsannotate.Function` (untyped); an untyped pure fn's alias is
  `(...args: any[]) => any`.
- Artifact rows (`purefnindex/artifact.go`, `ArtifactFormat = 1`) carry `typedCode`, `sig`, `typeImports`,
  `runTypesNames`. Precedent for a new field: `runTypesNames` is "written on every row with either, even empty: a
  missing list is an older compiler's".
- `servePackagePureFns` emits installed packages' pure fns in the render's emit mode and reports
  `purefn-src-untyped`, `purefn-artifact-unreadable`, `purefn-artifact-conflict` there.
- `marker-scriptc-any-or-unknown` (error) refuses `any` / `unknown` at any position of a run type under target
  scriptc: the same rule for run types that this part applies to pure functions.
- Diagnostic levels (`diagnostics/AGENTS.md`): question 1, "does the build still produce the code for this? No →
  `LevelError`". A refused typed module is not written, so `LevelError`.

## Blockers

1. **Copy, else refuse.** Solution: under target scriptc only, each `any` site above first tries the checker's
   structural print (`TypeToTypeNode` of the resolved type, copied when it names nothing or names only copyable types,
   under the printer cut). `typeof x`, `import('./x').T` and the `namesNothing` rows that print a closed structure copy
   this way. A class or an enum is never printed structurally: `Box<Other>` is the imported `Box` with its arguments
   copied, and an enum member type (`Color.Red`) is written through the imported enum (Blocker 2). Root parameters of
   overrides and batch mappers take their contextual type (the override API's `T`) under target scriptc. If no copy is
   possible, under target scriptc the build refuses with the new diagnostic and writes no typed module for that pure
   function; a plain typed build keeps today's `any` there. The copies and imports themselves apply on every typed
   build (owner, 2026-12-25: every typed build). Rejected: writing `unknown` (still boxes); copies under scriptc only
   (the owner chose every typed build).
2. **A class or enum printed structurally is not the same type.** A class instance with methods or private fields, or
   an enum's nominal members, printed as an object or literal union is a different type to scriptc (a typed instance
   passed to it may be copied). Solution (owner, 2026-12-25: follow the existing importable-signature rule): the
   copier imports the exported named type, through the `typeImports` mechanism the signature already uses; a global
   (`Date`, the bundled lib) is written by name, as `isGlobalSymbol` already allows for references. A class or enum is
   never printed structurally, not even when the checker's print would name nothing (Blocker 1's structural print
   skips them). Not exported:
   - in a position the existing rule covers (a type the pure function's own parameters or return value name),
     `purefn-signature-type-not-exported` already fires, on every target; this part adds nothing there;
   - in a position the rule does not cover (a type inside the body, an inner function's parameter, a `typeof` of an
     enum value, the contextual parameter type of an override or batch mapper, which the signature rule exempts),
     under target scriptc this part's new code refuses it, naming the type and saying to export it, the same fix
     text as the existing code.
   Rejected: structural print only, as the 7d decision's first words read (a copy of the class instance at the call,
   and a different type for an enum); a new code for positions the existing rule covers (two codes for one fix).
3. **`namesNothing` counts property and parameter names as names.** That is why `{a: 1} as const`, a named parameter
   and a named tuple member print `any` today. Solution: under target scriptc a name counts only where it references a
   declaration (type references, type queries, import types, enum member and class references, read on the AST
   node kind), so those rows copy. The `oddity:` rows (exponent and bigint literals, template literal types,
   keyword-named members) are re-checked one by one: copy when the print is valid TypeScript in any module, else
   refuse (a plain typed build keeps `any` where it cannot copy). Applies on every typed build (owner, 2026-12-25).
4. **Untyped parameters and written `any` / `unknown`.** Owner: an untyped parameter counts as the author's own `any`.
   Solution: under target scriptc an untyped parameter with no contextual type is refused (the error names the
   parameter and says to write its type); `.js` pure functions are refused (no types to copy). An explicitly written
   `any` or `unknown` anywhere in a user pure function's types (parameters, return, body annotations) is refused too
   (owner, 2026-12-25), the same as `marker-scriptc-any-or-unknown` refuses it in run types; the error names the
   position. Built-in ids stay exempt (Blocker 7). Refusals are scriptc-only: a plain typed build keeps today's output
   for these.
5. **Outer generic type parameters.** A factory's `<U>` used inside the returned function has no meaning in the module.
   Solution: refused under target scriptc, naming `U`. Rejected: copying its constraint (wider type, silently).
6. **Installed packages.** An installed package's pure fns may be served untyped (`purefn-src-untyped`) or carry
   copy gaps recorded at their build. Solution: artifact rows gain a field listing the copy gaps found when the row was
   written (written on every typed row, even empty; missing means an older compiler); a consumer build under target
   scriptc refuses a row with gaps or served untyped, with a diagnostic naming the package and fn id. For an older
   artifact the consumer reads the typed text with the TypeScript parser (never a regex) and refuses any `any` it
   finds. The package fix differs from the own-source fix (rebuild or upgrade the package), so this is its own code if
   the add-diagnostic rule "different fixes, different codes" says so. Rejected: bumping `ArtifactFormat` (the
   `runTypesNames` precedent adds a field without it).
7. **Built-in pure functions.** run-types' own helpers take `unknown`; part 7c stops generated code calling them under
   target scriptc or marks them with a bug. Solution: built-in ids stay exempt here (`purefnids.Has`), as for
   `purefn-too-many-copied-types`; part 7c owns them.
8. **Types with a key from a module's value.** Two cases:
   - a **format or brand** (`TF.Email`, `string & {readonly [brand]: 'x'}`): under target scriptc the copier writes the
     base type (`string`), as the metadata strip already does for project sources. No refusal, and the guide tip goes;
   - an **object type** (`interface Row {[Kind.A]: number}`): the rule of Blocker 2 (owner, 2026-12-30). An exported
     `Row` is imported by name, on every typed build:

     ```ts
     export enum Kind {A = 'a'}
     export interface Row {[Kind.A]: number}
     registerPureFn(function read(row: Row): number { return row.a; }); // module: import type {Row} from '...'
     ```

     Not exported, or written inline with no name to import, it is refused under target scriptc, saying to export it; a
     plain typed build keeps `any`. Where `purefn-signature-type-not-exported` already fires, it stays the only error,
     as in Blocker 2. Rejected: a copy with the key resolved (`{a: number}`), which needs no export but has no text for
     a `unique symbol` key.
9. **Copy count.** Structural copies and imports can push a module past 20 copied types. Solution: keep the existing
   dev error and its count; record in the PR which corpus modules move.

## Design

### End state

- Under target scriptc no typed pure function module holds `any` or `unknown` in a user pure function's signature or
  body types: each such type is copied, imported (classes, enums and object types with a key from a module's value
  always by name), or the build stops with an error
  naming the pure function, the parameter or position and the type text. A written `any` / `unknown` is refused.
- Plain typed builds: the same copies and imports; where scriptc would refuse, today's `any` stays.
- Installed package rows say whether their typed text is complete.

### New diagnostics (names final in the build, `purefn-` area)

- `purefn-scriptc-type-not-copyable` (error, own source): Headline names the pure fn and the type; Summary says target
  scriptc needs every type copied; Fix: write a type mion can copy (a structural type, an exported alias, interface,
  class or enum), or type the parameter. Covers a written `any` / `unknown` (Fix: write the real type) and a class,
  enum or object type with a key from a module's value, not exported, in a position the existing
  `purefn-signature-type-not-exported` does not cover; whether those two get their own codes follows the add-diagnostic
  rule "different fixes, different codes". Example and NestedExample per the skill.
- `purefn-scriptc-package-untyped` (error, installed package) if blocker 6 needs its own code.

### Stages (each leaves the tree working)

1. **Copier under target scriptc.** Structural print, contextual root parameters, imports for classes, enums and
   object types with a key from a module's value; copier tests per `any` row, both targets.
2. **Refusal.** The diagnostic(s), corpus rows, nested grid, paired marker tests, docs catalog entry.
3. **Artifact field and consumer check.** Field written on every typed row; consumer refusal; AST check for older rows.

## What landed on main

- The pure fn alias stays spelled out (reading it off the body was dropped: its extra name can clash in single-file
  module mode), so a copy is written in two places, the body and the alias. An untyped pure function keeps
  `(...args: any[]) => any`.
- The typed text keeps its name list `runTypesNames`; run-types' public type names are written as imports, never copied.
- No RunType kind visitor here, so nothing for the visitor contract test.
- Open flat todos on the same copier; re-read whichever landed: `copied-types-replace-a-global-type.md` (names of
  copies), `copied-type-parameter-loses-its-constraint.md` (its fix writes `any` for the whole type, which target
  scriptc would then refuse; importing the class by name removes most cases), `unused-type-imports-in-ts-output.md`,
  `pure-functions-call-each-other-directly.md`.

## Tests

- Go copier tests: each `any` row of `typedtext_test.go` under target scriptc (copied, imported, or refused) and
  copied or imported the same way under a plain typed build (refused rows keep today's `any` there); an exported class and an exported enum imported by name in the body and in an
  inner position; a non-exported class in the signature reports only `purefn-signature-type-not-exported`, in the body
  this part's code; a written `any` and a written `unknown` refused, a built-in pure fn not; a `TF`
  format parameter written as its base type; an object type keyed by an enum member and one keyed by a `unique symbol`,
  each imported when exported, refused when not (a plain typed build keeps `any`).
- Diagnostic: corpus rows (own source and, if split, installed package), nested grid, paired marker tests covering both
  `getRunTypeId` call shapes.
- Artifact: the new field written on every typed row; a consumer target scriptc build refuses a row with gaps, an
  untyped row and an older row whose typed text holds `any`.
- scriptc: a new strict suite with pure functions using classes, enums, `typeof`, an override with a contextual type
  and a batch mapper, pinned at its measured value (zero findings from pure functions); no strict pin rises.

## Docs

- Native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`), generated files table:
  the `types/pf/**/*.ts` row ("typed as you wrote it") says under target scriptc every type is copied or the build
  stops naming it.
- Pure functions guide (`09.pure-functions.md`): the line saying overrides, batch mappers and `.js` files need no
  written types (true for plain builds; under target scriptc the override takes its context and `.js` is refused);
  the "Copied Type Limit" tip on `TF` formats goes; the "too many copied types" line if counts move; the
  `overrideJsonEncoder<User>((user) => …)` example stays valid.
- The diagnostic catalog entry comes from the code's Headline / Summary / Fix (add-diagnostic skill).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

No new fuzz test: the copier's input is user source, covered row by row; the new behaviour is a refusal with a fixed
answer per row.

## Out of scope

- Built-in pure functions taking `unknown`: part 7c.
- The runtime library's pure function lookups (`getPureFn`, `usePureFn`, `PureFunction`): part 7b1.
- Refusals on plain typed builds: they never refuse, they keep today's `any` where no copy is possible.

## Limits

- A pure function whose types cannot be copied does not build under target scriptc until its author types it; the
  error says how.
- Installed packages built by an older compiler are checked by reading their typed text; their authors rebuild to
  clear a refusal.

## Done when

- Under target scriptc no user pure function's typed module holds `any` or `unknown`; each case that would is copied,
  imported or refused with the new error naming the type; written `any` / `unknown` refused; no class or enum
  printed structurally.
- Plain typed builds carry the same copies and imports (golden files updated, each change reviewed); cases scriptc
  refuses keep today's `any` there.
- The artifact field is written and read; older artifacts are checked by AST.
- No strict pin rises; Node suites and fuzz lanes pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Owner questions (decided 2026-12-30)

3. **An object type with a key from a module's value.** `enum Kind {A = 'a'}`, `interface Row {[Kind.A]: number}`, used
   as a parameter of a pure function: today `any`. Recommendation: the rule of question 2, import `Row` by name when it
   is exported, else refuse under target scriptc (a plain typed build keeps `any`). Alternative: copy it with the key
   resolved (`{a: number}`), which needs no export but does not work for a `unique symbol` key.
   Decided as recommended (owner, 2026-12-30): Blocker 8.

## Owner questions (decided 2026-12-25)

1. **Explicitly written `any` / `unknown` in a user pure function under target scriptc.** The owner said an untyped
   parameter counts as the author's own `any`; it does not say what happens to a written one. Recommendation: refuse
   it too, the same as `marker-scriptc-any-or-unknown` refuses it in run types (no untyped path; built-in ids stay
   exempt, so this part still runs beside 7b1). Alternative: keep it as the author's choice (a dynamic pure function
   in a strict build, which part 8a's strict lane would then fail on anyway). Decided as recommended (owner,
   2026-12-25): refused under scriptc; built-ins exempt.
2. **Classes and enums by import.** Recommendation: import the named type when exported (the structural print is a
   different type for a class with methods or an enum), else refuse. Alternative: structural print only, as the 7d
   decision's words say, accepting copies of class instances at the call. Decided (owner, 2026-12-25): follow the
   existing importable-signature rule (Blocker 2): import the exported named type; not exported → the existing
   `purefn-signature-type-not-exported` where it applies, this part's code only where it does not.
