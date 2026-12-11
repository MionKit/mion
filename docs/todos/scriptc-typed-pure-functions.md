---
type: fix
spec: full-plan
status: ready
created: 2026-12-11
---

# scriptc: typed pure-function modules

## Problem

Generated validators and formats call shared helper functions, "pure functions", registered with
`registerPureFn` / `registerPureFnFactory` (built-ins in `packages/run-types/src`, user ones anywhere). The
compiler extracts each body and ships it in a pure-function module. Under `mion compile --target scriptc` that
module is typed by `createPureFnTS` (`ts-go-runtypes/pkg/cachegen/purefunctions/typedcode.go:9`), which starts
from the JS-stripped body (`Entry.Code`, `purefunctions/walker.go:16-26`) and re-annotates it with
`tsannotate.FunctionAllowDynamic` (`ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go:40`): every
parameter without a type becomes `: any`, and a function with such a parameter gets
`// scriptc-allow SC6101 SC6107` (`dynamicAllowBlockInsertion`, `tsannotate.go:74-93`). So the author's types are
lost and the helper runs on scriptc's dynamic tier (runtime-typed objects, slower).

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
   the scriptc build reports it at the user's registration. Whether `createPureFnTS` still calls
   `tsannotate.FunctionAllowDynamic` or already calls `tsannotate.Function` when this lands (the generated allow
   comments are being removed by separate work), the typed text must not pass through the re-annotation of parameters it
   already typed.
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

- Deleting `FunctionAllowDynamic` and the other generated allow comments: separate work, which may land before or
  after this one.
- Hand-written `// scriptc-allow` comments in `packages/run-types/src` runtime glue outside the pure functions.

## Done when

- Pure-function modules keep their author's types; every built-in reached under `target: 'scriptc'` is typed or
  not emitted, with the `checkUnknowns` decision made and pinned; no built-in carries the generated allow comment.
- Go tests pass; the grown strict suite adds no scriptc error; CI green.
- The re-measured result is recorded in this spec.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
