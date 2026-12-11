---
type: fix
spec: full-plan
status: done
created: 2026-12-11
---

# scriptc: typed pure-function modules

## Problem

Generated validators and formats call shared helper functions, "pure functions", registered with
`registerPureFn` / `registerPureFnFactory` (built-ins in `packages/run-types/src`, user ones anywhere). The
compiler extracts each body and ships it in a pure-function module. Under `mion compile --target scriptc` that
module is typed by `createPureFnTS` (`ts-go-runtypes/pkg/cachegen/purefunctions/typedcode.go:9`), which starts
from the JS-stripped body (`Entry.Code`, `purefunctions/walker.go:16-26`) and re-annotates it with
`tsannotate.Function` (`ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go:35`): every parameter without a type
becomes `: any`. So the author's types are lost, the helper runs on scriptc's dynamic tier (runtime-typed objects,
slower), and the strict build `mion compile` runs reports it.

Several built-ins are also untyped on purpose, written for any object:

| Helper | Parameters today |
| --- | --- |
| `_countEnumKeys` | `obj: Record<StrNumber, any>` (`pure-fns-utils.ts:66`, `:76`) |
| `_hasUnknownKeysFromArray` | `obj: Record<StrNumber, any>, keys: StrNumber[]` (`:86`) |
| `_getUnknownKeysFromArray` | `obj: Record<StrNumber, any>, keys, max` |
| `_canonicalJson` | `value: any` |
| `_uniqueArrayItems` / `_uniqueSetMembers` / `_uniqueMapEntries` | `readonly unknown[]` / `ReadonlySet<any>` / `ReadonlyMap<unknown, unknown>` |

Typed ones lose their types anyway through the stripping: `_isUUID(value: string, params: UUIDParams)`,
`_isDateString(year: string | undefined, month: string, day?: string)`, `_err(…)` and the string / credit-card /
date-time format helpers.

Measured at `72e2319` (all 224 entries of `scripts/core/scriptc-suites.mjs` plus the 17 bench shards of
`scripts/website/bench-data/scriptc-bench.mjs`, `--target scriptc`): 54 of 73 distinct pure-function modules carry
the generated allow comment; `scriptc coverage --explain-dynamic` lists 400 pure-function functions on the dynamic
tier in the suites and 43 in the bench. With the allow comments stripped, the strict suite
(`features/scriptcStrictFastPath`) fails SC6101 on `_countEnumKeys` and `_hasUnknownKeysFromArray`.

### Background the implementer needs

- scriptc 0.5.1: a parameter typed `any` / `unknown` puts the function on the dynamic tier;
  `scriptc build --strict --tier static-only` makes that a build error (SC6107 / SC6101; SC6101 marks hot ones).
- 46 built-in registrations live in `packages/run-types/src` (`runtypes/pure-fns-utils.ts`,
  `runtypes/circular-pure-fns.ts`, `formats/string/string-formats-pure-fns.ts`,
  `formats/string/credit-card-pure-fns.ts`, `formats/datetime/dateTime-pure-fns.ts`, ...).
- Several built-ins carry hand-written `// scriptc-allow` comments on their `any` / `unknown` lines
  (`runtypes/pure-fns-utils.ts:35,66,76,86,113,122,128,139,183`).
- Pure-function bodies go through comment stripping (`ts-go-runtypes/pkg/cachegen/purefunctions/comments.go`)
  before they are hashed and emitted.
- A native scriptc struct holds exactly its declared fields, so "does this object carry undeclared keys" has a
  static answer on a typed `T_<id>` value.

## Plan

1. **Inventory.** Run the measurement (both scripts, `--target scriptc`, strict build forced, nothing committed)
   and list every pure function that reaches a typed module, with its call sites by family and why it is untyped
   (stripped annotation vs. `any` by design). Record the table in this spec.
2. **Keep the author's types.** The extractor keeps the factory's TS text next to the JS body (`Entry.TypedCode` or
   similar), and `createPureFnTS` emits it instead of re-annotating the JS. Annotations naming only global / lib types
   (`string`, `number`, `RegExp`, `Date`, arrays, records of those) print as is; one naming a type from a module gets a
   type-only import in the pure-function module, the path resolved from the declaring file. A type the declaring module
   does not export (for example `UUIDParams`, `formats/string/string-formats-pure-fns.ts:25`) cannot be imported: print
   it structurally from the checker (`{version: string}`), never `any`. The typed text goes through the same comment
   stripping as the JS body (`purefunctions/comments.go`), and the id hash keeps reading the JS body (`CodeHash(code)`,
   `purefunctions/walker.go:483`) so pure-function ids do not change. A parameter the author left untyped keeps `: any`;
   the scriptc build reports it at the user's registration. The typed text must not pass through `tsannotate.Function`'s
   re-annotation of parameters it already typed.
3. **Generic object helpers under `target: 'scriptc'`.** For each `any`-by-design helper, decide by a strict-build
   probe and record the decision here:
   - Key counting / unknown-key checks on a value typed `T_<id>` or `W_<id>`: the struct cannot hold undeclared
     keys, so the generator emits no call (statically true / false). First probe what `JSON.parse(s) as W_<id>`
     does with an undeclared key in the JSON (drops it, keeps it, or throws): if it drops it silently,
     `checkUnknowns` / `checkUnionUnknowns` on JSON input under scriptc cannot reject extra keys any more; then the
     generated parse must keep the check on the raw string side, or the option becomes a compile error under
     `target: 'scriptc'` with a docs row. Never a silent behavior change.
   - `_canonicalJson` and the `unique*` helpers: emit a per-type typed specialization (the generator knows the item
     type) or type them generically if scriptc compiles a generic helper statically per instantiation (probe).
4. **Hand-written allows.** Delete the hand-written `// scriptc-allow` comment on each built-in that step 3 types
   (listed in Background); keep it only where the line still has an `any` by design, with the reason in a comment.
5. **Re-measure**: no built-in pure function on the dynamic tier and none carrying the generated allow comment.
   Record it here before moving the spec to `docs/done/`.

## Results

Recorded while implementing, with `scriptc 0.5.1`.

### Inventory and re-measure

All 46 built-in pure-function modules compiled with `--target scriptc` into one entry, then
`scriptc coverage --explain-dynamic`:

| | Dynamic functions | Dynamic statements | Named pure-function entries |
| --- | --- | --- | --- |
| Before (stripped JS re-annotated `any`) | 143 | 415 | 86 |
| After (author's types kept) | 32 | 32 | 12 |

What stays dynamic, by design (each keeps its hand-written allow with a one-line reason):

| Helper | Why |
| --- | --- |
| `_countEnumKeys`, `_hasUnknownKeysFromArray`, `_getUnknownKeysFromArray` | Read keys a struct type cannot declare; now `obj: object` |
| `_canonicalJson` (and its inner `canonical`) | Walks any JSON value; now `unknown` |
| `_uniqueArrayItems`, `_uniqueSetMembers`, `_uniqueMapEntries` | Compare any item through canonical JSON; now `unknown` |
| `findCycle` and its inner walkers | Walks any object graph |
| `_satisfies_bidi` | A `[...label]` spread scriptc lowers dynamically, not a typing gap |

The strict suite (`features/scriptcStrictFastPath`) went from `{SC6101: 4, SC6107: 27}` to `{SC6101: 2, SC6107: 27}`
before growing it; the grown suite pins `{SC6101: 2, SC6107: 29}`. The 2 added findings are its new format and
`checkUnknowns` validators: generated code fetches a pure function untyped (`utl.getPureFn` returns
`(...args: any[]) => any`), so the caller is dynamic whatever the callee's types. That is filed as its own todo
(typed pure-function call sites). The REALWORLD bench shard stays at its pin `{SC6101: 2, SC6107: 9}`.

### Decisions

- Step 3, unknown-key checks: the call is kept. The generated checks stay the same JS on both targets, and the same
  build also runs under Node, where a `T`-typed value can carry extra keys, so eliding the call would change Node
  behavior. Under scriptc a `T_<id>` struct holds declared keys only, so the check is cheap but still dynamic.
  Probe: `JSON.parse(s) as W_<id>` keeps undeclared keys in scriptc, so `checkUnknowns` on JSON input still rejects
  them; the extra-key cases in the strict suite pin it.
- Step 3, unique / canonical: a generic helper reached through `utl.getPureFn` compiles dynamic (probed), so they
  stay `unknown`; a per-type specialization is filed as its own todo.
- The generated allow comment already no longer existed (`scriptcbuild/sweep_test.go` forbids it), so step 5's
  "none carrying the generated allow comment" held from the start.

### Shipped differently from the plan

- Types a pure function names from a module are copied into the factory body (function-local `type` /
  `interface`, renamed on a clash), not imported: a copy needs no path resolution and also covers types the module
  does not export. The `@mionjs/run-types` public types (`RTValidationError`, `PureFnId`, ...) are imported by name
  through the typed module header. A type that cannot be copied (class, enum, namespace member, a `typeof` of an
  outer value that is not a plain literal) prints as `any`; a `typeof` of an `as const` literal prints the literal.
- `Entry.TypedCode` holds the typed text; the artifact index (`mion-pure-fns/index.json`) carries it as
  `typedCode`, so a consumer's typed modules get the built-ins' types too.
- The factory's first parameter is typed `RTUtils`; a lowered dependency id is branded `as PureFnId`.
- `tsannotate.TypedFunction` only adds `_` to unused names in the typed text; it never re-annotates.
- An untyped parameter gets an explicit `: any` (also a destructured or rest one), so the typed module
  type-checks; a parameter with a default keeps its inferred type. A callback typed by its call site keeps its
  inferred types, unless the factory returns it: the returned pure fn is typed by the registration call, which is
  not shipped. An outer type parameter or a type from an ambient `declare module` prints as `any`.
- Every built-in typed module passes the strictest tsconfig (`noUncheckedIndexedAccess`): 14 built-ins got a `!`
  on indexed reads known to exist (stripped from the JS, so ids did not move). Pinned by
  `typedPureFnModules.integration.test.ts`; `TestMarker_BuiltinsShipTheirTypes` also checks each typed text strips
  back to its code.
- No typefunctions test for a step 3 shape: the emitted checks did not change.
- `TF.FormattedArray` (`uniqueItems`) does not compile under the strict build (SC2009, branded array member), so the
  strict suite has no unique-items case; the docs list it under Compiler Limits.

## Tests

- Go, `ts-go-runtypes/pkg/cachegen/purefunctions`: the typed module keeps the author's parameter and return types,
  a user-type annotation gets its type import, an untyped parameter stays `any`.
- Go, `ts-go-runtypes/pkg/cachegen/typefunctions/module_disk_purefn_test.go`: under `target: 'scriptc'` no
  built-in pure-function module has `: any` or the allow comment.
- Go, typefunctions: a typed `checkUnknowns` validator / parse under `target: 'scriptc'` emits the step 3 shape.
- `packages/run-types/test/features/scriptcStrictFastPath.test.ts` grows `checkUnknowns`, a `TF.uuid` / date
  format and a unique-items case, with the extra-key case pinning the step 3 decision. Whether that suite builds
  strict depends on how far the rest of the scriptc work has landed: this change must add no scriptc error to it
  (compare the diagnostics before and after; if the suite pins an expected failure list, it shrinks or stays the
  same).

## Docs

- `container/website/content/02.runtypes/02.guide/09.pure-functions.md`: one line that a pure function's
  parameter types reach the typed output, so a native build needs them typed.
- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits" (or
  "Compile Checks" if step 3 adds an error): the `checkUnknowns` decision.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Hand-written `// scriptc-allow` comments in `packages/run-types/src` runtime glue outside the pure functions.

## Done when

- Pure-function modules keep their author's types; every built-in reached under `target: 'scriptc'` is typed or
  not emitted, with the `checkUnknowns` decision made and pinned; no built-in carries the generated allow comment.
- Go tests pass; the grown strict suite adds no scriptc error; CI green.
- The re-measured result is recorded in this spec.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
