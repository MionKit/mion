---
type: feature
spec: full-plan
status: ready
created: 2026-12-02
---

# Static, strongly typed emit of the generated functions

Part 2 of the native compile plan: [the general plan](../scriptc-native-compile-plan.md), "Work split" item 2 and
blocker 2. Paths are from the repo root. `typefunctions/` means `ts-go-runtypes/pkg/cachegen/typefunctions/`,
`resolver/` means `ts-go-runtypes/pkg/compiler/resolver/`.

It builds on the work that prints the JSON wire types: `<genDir>/types/w/<id>.ts` exporting `W_<id>` (the exact
wire type) and `WP_<id>` (the safe `JSON.parse` target), and a printer that can spell the wire of any node.
Steps that need it are marked "needs wire types".

## Problem

A TypeScript to native compiler (first target: scriptc 0.4.17) has no JS engine: no `eval`, no `new Function`.
It compiles typed code to static native code and `any` / `unknown` code to a slower checked tier.

`mion compile --emit-mode ts` already writes a TS tree for such a compiler
(`ts-go-runtypes/pkg/compiler/batchcompile/tstree.go:38`), but that tree is not compilable and not really typed:

- Every entry is a mixed array with optional slots, exported as `any`: `export const __rt_X: any=['val', …]`
  (`ts-go-runtypes/pkg/compiler/entrymodules/entrymodules.go:688`, the tuple the runtime reads in
  `packages/run-types/src/runtypes/entryTuple.ts`). scriptc refuses it: SC2001.
- A call site stays a call into a generic factory: `createValidateFn<User>(undefined, undefined, __rt_X)`. The
  factory is a cast to an intersection of two generic call signatures
  (`packages/run-types/src/createRTFunctions.ts:230-240`). scriptc refuses it: SC1090 "a binding form with no
  lowering".
- Functions find each other through a string registry: `const X = utl.getRT('<key>')`, then `X.fn(v)`
  (`typefunctions/emitter.go:253-256`, `:278-289`), pure functions through `utl.getPureFn('<id>')`
  (`typefunctions/emitter.go:342-348`). The registry is `packages/run-types/src/runtypes/rtUtils.ts:67-72`, and it
  builds functions with `new Function` (`rtUtils.ts:253`, `:273`).
- Inside a function everything is `any`. The input is `v: any` (`innerArgs` in `typefunctions/tsmark.go:95-108`),
  every untyped local gets `: any` from one parser pass (`ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go`, called at
  `typefunctions/module.go:1052`), and the JSON side is `unknown` (`sigToJson` / `sigFromJson`, same lines).

Measured on a small sample (`User` with a Date, a bigint, a Map, an optional member, an object union and an
enveloped union; validate, validationErrors, JSON encoder and decoder): scriptc coverage **16%** (5 of 31
statements), 26 blockers.

Wanted: a new emit where every generated function is a plain named function with real input and output types,
unions included, that scriptc compiles statically.

## scriptc experiments (0.4.17, Linux x64)

All files are under `/tmp/claude-0/-home-user/83923e16-03c0-5b19-a1d8-f987073612b3/scratchpad/try/static/`.
Scratch only, they may be gone. Each one was type checked, built, run natively and run under Node.

### The proposed output, written by hand for the sample (`app/`)

`app/.mion/types/` holds the proposed modules for `User`: `Eq2V_*` (validate), `swxg_*` (validationErrors),
`A0Qb_*` (prepareForJson clone), `Ky89_*` (restoreFromJson clone), `tx9T_*` / `xXCs_*` (string encoder and
decoder), one pure function, the `t/` type modules as mion writes them today, and hand written `w/` wire modules.
`app/dist/main.ts` is the rewritten user file.

| Check | Result |
| --- | --- |
| `tsc` with the strictest tsconfig of the typed emit tests (`packages/devtools/test/helpers/typedEmit.ts:13-37`) | 0 errors in the generated tree, 0 `any` |
| `scriptc coverage dist/main.ts` | **246 of 246 statements static (100%)**, 0 blockers, 0 dynamic slots. Baseline: 16% |
| Dynamic tier | 4 statements: the two `unknown` boundary functions, the union decoder (casts an `unknown` payload per arm), one `JSON.parse` of a test value |
| Native run against Node | same output for valid data. Binary 788,800 bytes |
| 300k loops of encode + decode + validate, one run, rough | native 778 ms, Node 1027 ms |

Bad data differs between the two, by design of scriptc (see "Typing" below):

- `JSON.parse(s) as WP_<id>` throws a catchable `TypeError` with a path (`expected object at $.address, got
  undefined`) before any mion code runs.
- The `unknown` boundary of validationErrors reports one root error natively, the exact list under Node.

### Small probes (`probe/`)

| # | File | Question | Result |
| --- | --- | --- | --- |
| 1 | `pc` | Validator on `unknown` or on `T`? 2M calls on a typed value | typed input 30 ms. `unknown` input 702 ms (the typed value is converted on every call). A typed core behind a `v as T` cast: 56 ms. On a parsed (dynamic) value: `unknown` body 120 ms, cast + typed core 39 ms |
| 2 | `pb` | Does `try { return core(v as T) } catch { return false }` behave like Node? | Yes on every sample: typed values with a `Map<string, Address>`, bigint, Set, values held as `unknown`, garbage. The cast is a checked conversion natively and free under Node |
| 3 | `pa` | `unknown` body read through `{[key: string]: unknown}` | Compiles, 10 statements in the dynamic tier, same answers as Node. Not chosen (probe 1) |
| 4 | `pd` | Cast a whole union to one "merged" object type to read members | **Refused**: SC2003 "union conversion has no unambiguous layout mapping". Arm to merged casts copy the record (SC6001) |
| 5 | `pe` | Union arms through real narrowing: `typeof`, `Array.isArray`, `instanceof`, a literal tag, `'k' in v` | 100% static, same answers. This is the rule for union arms |
| 6 | `pe` | Decode of a `[-1, object]` arm: build the merged record, return it as the union | Works, one copy (SC6001 note) |
| 7 | `circ/` | Two modules that import each other, recursive type, function declarations | 100% static, runs |
| 8 | `pf` | In place change of a member's type (`Date` to `string`, the `mutate` strategy) | Compiles, then **throws at run time**: `expected Date at $.d, got string`. A typed record cannot hold another type |
| 9 | `pf` | A pure function kept `any` inside, exported as a built function | Compiles into the dynamic tier, runs |
| 10 | `pf` | Typed param that is a tuple with optional slots | Works, one dynamic slot (SC6104), as the general plan already says |
| 11 | `pf`, `pg` | Index signature loops, unknown key checks (`for in`, `v.constructor === Object`), same type clone, in place format | Static, key checks in the dynamic tier, same answers |
| 12 | `app` | `throw new Error(msg + w0)` where `w0` was narrowed away | **Refused**: SC2001. Fixed by reading the original accessor: `JSON.stringify(v.alt)` |
| 13 | `app` | An unused `import {createValidateFn} from '@mionjs/run-types'` left in the user file | Elided, build fine. A used one brings 14 blocker lines |

### The run-types runtime under scriptc (`rtcheck/`)

`scriptc coverage` on small entry files:

| Entry imports | Result |
| --- | --- |
| `packages/run-types/src/runtypes/circular.ts` (`CircularReferenceError`) | 100% static |
| `import type {RTValidationError, RTValidationErrorPathSegment}` only, tsconfig with `strict` | 100% static |
| the same type import, tsconfig with the strictest flags | **not analyzable: 57 TypeScript errors** inside `packages/run-types/src` (for example `formats/datetime/dateTime-pure-fns.ts:78`). scriptc type checks every source it loads with the project's flags, and `paths` points at the sources |
| `runtypes/classSerializerRegistry.ts` | 90%, builds and runs, blockers only in unreached code (it imports `entryTuple.ts` and `rtUtils.ts`, `classSerializerRegistry.ts:94`) |
| `@mionjs/run-types/runtime` | blockers: `rtUtils.ts:63`, `:164` (assignment to non-variables), `rtUtils.ts:253`, `:273` (`new Function`), `entryTuple.ts:302`, `:522`, `:664`, 22 dynamic slots on the tuple types |
| `@mionjs/run-types` (main entry) | the same, plus `runtypes/pureFn.ts:28` and `classSerializerRegistry.ts:94` |

So a static tree must not import a value from the main entry or from `/runtime`, and its type imports must reach
only files that are clean under strict flags. Plan step 8 fixes both.

## Decisions

Settled with the user:

- A class with a custom `serialize` is **refused** by a static build, with a build error.
- A bigint always travels as a string. A static decoder accepts only the string form, never a JSON number.
- Union arm numbers may differ between two builds. Client and server are always the same build (the version is in
  every type id and the version middleware enforces it). No sorting, no cross build guard.

Made here (each has a reason below):

1. A new emit mode value, `static`. Not a flag on `ts`.
2. One module per entry, same name and same binding as today. It exports plain functions.
3. Function bodies are written against **typed inputs**. Validators also export a thin `unknown` boundary.
4. A `createX` call site is replaced by the imported function. Wrapper functions with marker slots get no
   functions.
5. The `mutate` and `compact` JSON strategies, class serializer registration and reflection are refused in a
   static build, each with a build error. Nothing falls back silently.

## Plan

### 1. The mode

- `ts-go-runtypes/pkg/constants/constants.go:447-484`: add `EmitStatic EmitMode = "static"`.
  - `EmitsCode()` false, `EmitsFactory()` false, `EmitsTypes()` true (files are `.ts`, type modules are written).
  - new `EmitsStatic()`, true only for it. Extend `Valid()`.
- Why a mode and not a target flag: the mode already says what an entry ships (`constants.go:444-463`), and static
  ships none of the three existing shapes. One enum value means "static plus code string" cannot be asked for.
- CLI: usage, flag help and error text (`ts-go-runtypes/pkg/cli/cli.go:52`, `:161`, `:322`), the compile usage
  (`cli.go:608`). The tsconfig key needs no change (`ts-go-runtypes/pkg/cli/buildconfig.go:79-80`).
- Disk cache: the mode is already in the fingerprint (`ts-go-runtypes/pkg/cachegen/diskcache/fingerprint.go:61`),
  so static gets its own directory. The stored text is the final module body, like today, so `FormatVersion`
  does not move.
- devtools: add `'static'` to the unions at `packages/devtools/src/core/unplugin.ts:58` and
  `core/resolver-client.ts:39`. The mion preset rejects it next to `'functions'`
  (`packages/devtools/src/options.ts:100`): mion's client needs the code strings. The plain adapters accept it;
  the parity test lane below uses that.
- Module mode: static always writes one module per entry. `sess.moduleGrouping()` returns no grouping in static
  mode (`resolver/dispatch.go:139`).
- Relation to the other modes:
  - `code`, `functions`, `both`, `ts` output stays byte for byte the same. Every new branch sits behind
    `EmitsStatic()`. The existing gates stay as they are: the `typedemit` fuzz lane (TE1 strip parity, TE2, TE3)
    and `packages/devtools/test/compile-cli-ts.test.ts`.
  - Both wire modes (`transformMode: 'go' | 'edits'`) stay identical: the new rewrite is a `protocol.Replacement`,
    which both already apply (`ts-go-runtypes/pkg/compiler/sourcerewrite/edits.go:39-41`).
  - Nothing here feeds a type id, a fnHash or a disk fingerprint input other than the mode itself. Entry keys stay
    `<fnHash>_<typeId>`.
- No trace rule: static mode never reads the old shapes. No tuple, no code string, no registry fallback, no shim.

### 2. Shape of a static module

Same module name and binding as today, so the import block of a rewritten file does not change
(`sourcerewrite/transform.go:139`, `:191`).

```ts [.mion/types/Eq2V_pE4kf0h.ts]
import type {T_pE4kf0h} from './t/pE4kf0h.ts';
function ctxFn0(v: T_pE4kf0h) {…}                         // was: const ctxFn0 = function(v?: any){…} in the factory
export function Eq2V_pE4kf0h(v: T_pE4kf0h): boolean {…}   // the typed core, named by the entry key
export function __rt_Eq2V_pE4kf0h(v: unknown): v is T_pE4kf0h {…}  // the unknown boundary, validators only
```

- No tuple, no `g_<key>(utl)` factory (`typefunctions/printclosure.go:15`), no code string.
- Exports:
  - validate and validationErrors families: the typed core under the entry key, and the `unknown` boundary under
    the binding name `__rt_<key>`.
  - every other family: one function under the binding name `__rt_<key>`.
- Dependencies are direct ES imports and direct calls:
  - `emitDepCall` (`typefunctions/emitter.go:278-289`) writes `<name>(args)`, not `<name>.fn(args)`.
  - `registerRTLookup` (`emitter.go:253-256`) records an import of the child module in a new walker list in place
    of the `utl.getRT` context line. A validator child is imported by its core name.
  - The entry's `Deps` stay as they are, so pruning, `Cascade` and the dependency fixpoint do not change
    (`resolver/dispatch.go:117-133`).
- Context items (`typefunctions/walker.go:534`) become module level `const` lines: regexes, key lists, error
  texts. They ran once per factory, now once per module load.
- Context functions (`walker.go:859`) become module level function declarations with typed params: the emitter's
  args with the root signature types, loop counters as `number` (`walker.go:884`). Not exported, so the return
  type is inferred.
- Circular types: nothing special. A self call already calls the inner function by name (`emitter.go:280-281`), a
  cross module cycle is two modules importing each other, and function declarations hoist (probe 7). The
  `materializing` guard of the registry (`rtUtils.ts:295`) is not needed.
  `typefunctions/circular_skeleton.go` is about cycles in values (`rejectCircularRefs`), see step 6.
- Noop entry (`typefunctions/module.go:578-591`): a child noop is already left out of the parent
  (`walker.go:625-637`). A noop root that a call site asks for is written as the typed identity of its family:
  `return true`, `return er`, `return v`.
- Always throw entry (`module.go:528-551`): `export function __rt_<key>(…): never {throw new Error(<message>)}`
  with the family's params. The build already reports it.
- Missing entry stub (`KindMissing`, `resolver/dispatch.go:122-132`): a static build has no run time fallback. A
  demanded key with no entry is a build error (diagnostic `marker-static-entry-missing`).
- `tsannotate` is not run on static type function modules (`module.go:1052`): it only knows how to write `any`.

Rendering:

- `typefunctions/module.go:473` `renderEntryWithDeps`: in static mode build a static body in place of the tuple
  args (`:592-633`). `Entry.ArgsText` carries the module body, a new `Entry.StaticImports` the value imports.
- `entrymodules/entrymodules.go:495` `renderModule`: static branch writes the type imports
  (`typeImportLines`, `:704`), the wire imports, the value imports, the context lines, the functions.
- `resolver/typemodules.go:12` `addTypeModules` already closes over every `T_<id>` the text names. In static mode
  seed the wire modules from every static JSON entry (needs wire types).
- `batchcompile/tstree.go` writes whatever the session returns. Check only that nothing there assumes tuples.

### 3. Call sites

Today the rewrite inserts the binding as a trailing argument (`sourcerewrite/transform.go:279`). In static mode:

| Site | Rewrite |
| --- | --- |
| `createX<T>()`, `createX(value)`, `createX(runType)`, one family | the whole call expression is replaced by the binding: `const isUser = __rt_Eq2V_AX3a5ai;` |
| `getRunTypeId<T>()` / `getRunTypeId(value)` | the whole call is replaced by the id literal: `'AX3a5ai'` |
| any other call with an `InjectRunTypeId` slot | the slot gets the id literal. The slot type is a string (`packages/run-types/src/markers.ts:19`), so it compiles |
| any other call with an `InjectTypeFnArgs` slot (`route()`, `middleware()`, `createStandardSchema`, `getRTFunction`, a user wrapper) | the slot gets **nothing** |

- How: `pendingCall` (`resolver/scan.go:323`) also records the call expression's start and end. In static mode
  `commitPending` (`scan.go:354`) returns a `protocol.Replacement{Start, End, Text: <binding>, ImportFrom:
  <module>}` and no `Site` insertion for a factory call. The demand stays on the site so the entry is still
  rendered. Precedent for replacing a span: `resolver/overrides.go:323`.
- Arguments of a replaced call are dropped: the sample value, the run type, the options literal (it is compile
  time only, `createRTFunctions.ts:197-205`).
- The import specifier of a factory whose every use in the file was replaced is removed by the same rewrite. A
  left over unused import is elided by scriptc (probe 13), but it fails `noUnusedLocals` and it would load the main
  entry under `verbatimModuleSyntax`.
- Why the slots of wrapper functions get nothing:
  - The slot type is `string & {brand}` (`markers.ts:72-89`). scriptc checks an argument against the declared
    parameter type, so a function passed there throws a `TypeError`.
  - A multi family slot is an array of entries with different signatures (`transform.go:262-272`). scriptc cannot
    hold functions of different signatures in one array.
  - mion's adapter reads tuples and the registry (`packages/core/src/runtypes/mionAdapter.ts:206-243`). None of it
    compiles natively.
- How `route()` and `middleware()` get their functions: they do not. The static router part of the general plan
  generates a file that imports each function by name. This todo gives it the names: static mode writes
  `<genDir>/static-sites.json`, one row per marker slot the build left empty:

```json
[{"file": "src/routes.ts", "pos": 412, "slot": "paramsFns", "typeId": "AX3a5ai",
  "fns": {"validateUnionKeys": "Xhuv_AX3a5ai", "prepareForJsonClone": "A0Qb_AX3a5ai"}}]
```

  - Every function a slot names is still rendered (demand is unchanged), so the names always resolve to a module.
  - A slot outside mion's own route helpers is a build error (`marker-static-wrapper-slot`): that wrapper would get
    `undefined` at run time. mion route sites are the ones the route scan already knows (`resolver/apigen.go`).

### 4. Typing, family by family

`T` = `T_<id>` (the printed data type), `W` = `W_<id>`, `WP` = `WP_<id>`. Tags are the ones in
`typefunctions/tsmark.go:111-121`, families in `typefunctions/families.go:25-61`, composites in
`ts-go-runtypes/pkg/constants/constants.go:141-148`, operations in
`ts-go-runtypes/pkg/cachegen/operations/operations.go:61-110`.

| Tags | Family | Static signature | How typed |
| --- | --- | --- | --- |
| `val` `vst` `vuk` | validate, validateStrict, validateUnionKeys | core `(v: T) => boolean`, boundary `(v: unknown) => v is T` | core fully typed, boundary is one cast |
| `verr` `vest` `veuk` | validationErrors and its two variants | core `(v: T, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[]`, boundary the same with `v: unknown` | core fully typed, boundary is one cast |
| `pjs` | prepareForJsonClone | `(v: T) => W` | fully typed (needs wire types) |
| `rjs` | restoreFromJsonClone | `(v: WP) => T` | typed. One `as` per enveloped union arm and per optional or rest tuple slot, where `WP` says `unknown` by design |
| `jeCL` | jsonEncoder, clone | `(v: T) => string \| undefined` | fully typed: `JSON.stringify(pjs(v))` |
| `jdCL` | jsonDecoder, clone | `(s: string) => T` | `rjs(JSON.parse(s) as WP)`: the one typed parse |
| `ruk` `ruks` `rukr` | removeUnknownKeys and variants | `(v: T) => T` | fully typed, already builds a new object literal |
| `fmt` | formatTransform | `(v: T) => T` | fully typed, changes values in place at the same type |
| `jsc` | jsonSchema | `(v?: unknown) => unknown` | unchanged, the body is one literal |
| `pj` `rj` `jeMU` `jdMU` | the `mutate` strategy | refused | a typed record cannot change a member's type in place (probe 8) |
| `cj` `cjr` `jeCO` `jdCO` | the `compact` strategy | refused | its wire is not printed, and the general plan leaves compact out |
| `csr` | classSerializerReg | refused | see step 7 |

- A refused family whose entry is the identity (a noop, for example `mutate` over a type with no Date) is still
  written, as the typed identity. Only a live body is refused.
- Mocks are not a function family here: `createMockDataFn` (`packages/run-types/src/mocking/createMockData.ts`)
  walks reflection data at run time, and it is not server relevant. Its site falls under the wrapper slot rule.
- Overrides (`overrideX<T>(pureFn)`, `typefunctions/override.go:59-66`): the entry re-exports the user's pure
  function with one cast to the family signature: `export const __rt_<key> = <pureFnBinding> as unknown as <sig>;`.
  A user pure function is `any` inside (step 6), so this cast is honest.

Why typed inputs for validators (decision 3):

- Body cost. With `v: T` today's body type checks almost as it is: `typeof v.name === 'string'` is fine on a
  `string`. With `v: unknown` every member read in every arm of every family and every format needs a cast.
- Speed. Probe 1: 23 times faster on a typed value, 3 times faster even on a parsed one.
- The native request flow has a typed value at that point: `JSON.parse(raw) as WP`, restore, then validate.
- Under Node the cast is free and the body holds every runtime check it holds today, so answers do not change.

The boundary functions:

```ts
export function __rt_Eq2V_X(v: unknown): v is T_X {
  try {return Eq2V_X(v as T_X)} catch (e) {if (e instanceof TypeError) return false; throw e}
}
export function __rt_swxg_X(v: unknown, pth: RTValidationErrorPathSegment[] = [], er: RTValidationError[] = []): RTValidationError[] {
  try {return swxg_X(v as T_X, pth, er)} catch (e) {if (e instanceof TypeError) {nRT(pth, er, '<root kind>'); return er} throw e}
}
```

- Under Node nothing throws there, so the result is exactly the core's.
- Natively `v as T_X` is a checked conversion. A value with the wrong layout throws a `TypeError`, which becomes
  `false`, or ONE root error for validationErrors. That is the honest limit: exact error paths for a wrong layout
  exist natively only in scriptc's own parse error. The docs must say it.
- The static router calls the cores, never the boundaries.

### 5. What changes in the body emitters

One rule for where types come from: the declared type of the accessor. The walker knows it at every hop
(`typefunctions/walker.go:412` `setChildAccessor`, `:675` `pushStack`). TS only fragments use the existing mark
mechanism (`tsmark.go:17-27`), so untyped modes never see them.

Rules, each proven in the experiments:

- **R1 optional member or slot.** Inside its `!== undefined` guard the child accessor is `<acc>!` when it is
  passed on or read deeper: `Eq2V_X(v.address!)`.
- **R2 array element** passed to a dependency or read deeper: `<acc>[i]!` (the tree must pass
  `noUncheckedIndexedAccess`). Same for an index signature value in a `for in` loop: `v[k0]!`.
- **R3 union arms use real narrowing, never a cast.**
  - Atomic arms already test with `typeof`, `Array.isArray`, `instanceof`. Those narrow in TypeScript and in
    scriptc. A context function reads the accessor again (`v.alt`), and its own first test narrows it.
  - Object arms: read a member only after a test TypeScript can see. With a literal tag
    (`hasDiscDispatch`, `typefunctions/union_flat_layout.go:101`) that is the tag comparison. Without one, a
    key not declared by every object member is guarded with `'k' in <acc> &&`. That guard never changes an answer:
    a missing key read as `undefined` failed the same check before.
  - Never cast a union to an arm before the arm's test (it throws natively when the value is another arm), and
    never to a merged object type (probe 4, SC2003).
  - Arms touched: `typefunctions/validate.go` and `validationerrors.go` union arms, `validate_union_keys.go`,
    `validate_strict.go`, the union arms of `json_prepare_clone.go:682-758` and `remove_unknown_keys.go`.
- **R4 results are typed object literals.**
  - prepareForJson clone already builds `const _r={…}` and sets optional keys after
    (`json_prepare_clone.go:225-298`, `:369-376`). Static: `const _r: W_<id> = {…}`.
  - A raw union of objects (no envelope) is built per arm after the arm's test, not as one merged record: the merged
    record is not assignable to the union.
  - The `[-1, merged]` arm builds the merged wire record, typed with the text the wire printer gives for that arm.
  - restoreFromJson clone must change shape. Today it changes `v` in place and then copies into `r0`
    (`typefunctions/json_restore_clone.go`, output like `v.createdAt = …; r0.createdAt = v.createdAt`). A typed `WP`
    member cannot take the restored value. Static: one literal, `const r0: T_<id> = {createdAt: <restored>, …}`,
    optional keys after. Maps and Sets are built with `new Map<K, V>()` and `set` in a loop, not by changing the
    pair array in place.
- **R5 guards stay.** The decode guards of the security rule in `typefunctions/AGENTS.md` are kept:
  `typeof v.createdAt === 'string' ? new Date(v.createdAt) : v.createdAt`. The else branch has type `never`, so
  it type checks, and under Node a bad wire value is still left for validate to refuse.
- **R6 the fall through return.** `if (typeof v === 'object' && v !== null && !Array.isArray(v)) {…; return r0}
  return v as never`. The `as never` is the one allowed cast for the "not the wire shape" path.
- **R7 enveloped union decode.** `const dec0 = w0[0]; const p0 = w0[1];` then per index `p0 as <WP of the arm>`.
  These casts are the checked conversions the parse form was designed for.
- **R8 error texts** never read a value that was narrowed away. Read the original accessor through
  `JSON.stringify` (probe 12).
- **R9 bigint.** The static decoder keeps `typeof x === 'string' ? (reBigWire.test(x) ? BigInt(x) : x as never) :
  x` and drops the number branch of `typefunctions/bigint_wire.go:42` (user decision).
- **R10 no `any`.** A local the emitter declares gets its real type or none (inference): `const res0 = …` needs
  nothing, `const _r: W_<id>`, `const r0: T_<id>`, `const pos: [number, (string | null)?]`.

The completeness check is the same as for the earlier typed emit: the strictest type check over the fuzz corpus
finds every arm these rules missed. Each miss is fixed in its arm, with a Go test.

Example, trimmed from the proven sample (`…` = members left out). Type:

```ts
interface User {name: string; email?: string; createdAt: Date; alt: Date | number | string[]; …}
// wire, printed by the wire type work
type W_User = {alt: [0, number] | [1, string[]] | [2, string]; createdAt: string; email?: string; name: string; …};
type WP_User = {alt: [number, unknown]; createdAt: string; email?: string; name: string; …};
```

Before (`--emit-mode ts`, inside `['val', …, function g_Eq2V_X(utl: RTUtils){…}]`):

```ts
const ctxFn1 = function(v?: any){if (!Array.isArray(v.alt)) return false; for (…) {…typeof v.alt[i1] === 'string'…} return true};
function Eq2V_X(v: any): v is T_X {return (typeof v === 'object' && v !== null && typeof v.name === 'string'
  && (v.email === undefined || typeof v.email === 'string') && (v.createdAt instanceof Date && !isNaN(v.createdAt.getTime()))
  && (Number.isFinite(v.alt) || (typeof v.alt === 'object' && v.alt !== null && (ctxFn1(v) || (v.alt instanceof Date && !isNaN(v.alt.getTime()))))) && …)}
// prepareForJson
const ctxFn0 = function(v?: any){if ((Number.isFinite(v.alt))) return [0,v.alt]; if ((typeof v.alt === 'object' && v.alt !== null
  && (Eq2V_AGmxwJE?.fn(v.alt) ?? true))) return [1,v.alt]; if ((… v.alt instanceof Date …)) return [2,v.alt.toISOString()]; throw new Error(fuEncErr)};
function A0Qb_X(v: any): unknown {const _r: any={name:v.name,createdAt:v.createdAt.toISOString(),alt:ctxFn0(v),…};if (v.email !== undefined) _r['email']=v.email;return _r;}
// restoreFromJson
function Ky89_X(v: any): any {if (typeof v === 'object' && v !== null && !Array.isArray(v)) {const r0: any = {};r0.name = v.name;
  if (v.email !== undefined) {r0.email = v.email;}v.createdAt = typeof v.createdAt === 'string' ? new Date(v.createdAt) : v.createdAt;r0.createdAt = v.createdAt;
  if (Array.isArray(v.alt) && v.alt.length === 2) {const dec0 = v.alt[0]; v.alt = v.alt[1];if (dec0 === 0) {} else if (dec0 === 1) {}
  else if (dec0 === 2) {v.alt = typeof v.alt === 'string' ? new Date(v.alt) : v.alt;} else { throw new Error(fuDecErr + dec0) }} else { throw new Error(fuDecErr + v.alt) }r0.alt = v.alt;v = r0;} return v}
```

After (`--emit-mode static`, the text that was built and run):

```ts [Eq2V_X.ts]
function ctxFn1(v: T_X) {const a1 = v.alt;if (!Array.isArray(a1)) return false; for (…) {…typeof a1[i1] === 'string'…} return true}
export function Eq2V_X(v: T_X): boolean {return (typeof v === 'object' && v !== null && typeof v.name === 'string'
  && (v.email === undefined || typeof v.email === 'string') && (v.createdAt instanceof Date && !isNaN(v.createdAt.getTime()))
  && (Number.isFinite(v.alt) || (typeof v.alt === 'object' && v.alt !== null && (ctxFn1(v) || (v.alt instanceof Date && !isNaN(v.alt.getTime()))))) && …)}
export function __rt_Eq2V_X(v: unknown): v is T_X {try {return Eq2V_X(v as T_X)} catch (e) {if (e instanceof TypeError) return false; throw e}}
```

```ts [A0Qb_X.ts]
import {Eq2V_AGmxwJE} from './Eq2V_AGmxwJE.ts';
const fuEncErr = '[mion] Can not json encode union: item does not belong to the union';
function ctxFn0(v: T_X): W_Egk9N5A {const u0 = v.alt;if (typeof u0 === 'number' && (Number.isFinite(u0))) return [0,u0];
  if (Array.isArray(u0) && (Eq2V_AGmxwJE(u0))) return [1,u0]; if (u0 instanceof Date && (!isNaN(u0.getTime()))) return [2,u0.toISOString()]; throw new Error(fuEncErr)}
export function __rt_A0Qb_X(v: T_X): W_X {const _r: W_X={name:v.name,createdAt:v.createdAt.toISOString(),alt:ctxFn0(v),…};if (v.email !== undefined) _r['email']=v.email;return _r;}
```

```ts [Ky89_X.ts]
const fuDecErr = '[mion] Can not json decode union: invalid union index ';
function ctxFn0(v: WP_X): T_Egk9N5A {const w0 = v.alt;if (Array.isArray(w0) && w0.length === 2) {const dec0 = w0[0]; const p0 = w0[1];
  if (dec0 === 0) {return p0 as number} else if (dec0 === 1) {return p0 as WP_AGmxwJE}
  else if (dec0 === 2) {const s0 = p0 as string;return typeof s0 === 'string' ? new Date(s0) : s0}
  else { throw new Error(fuDecErr + dec0) }} else { throw new Error(fuDecErr + JSON.stringify(v.alt)) }}
export function __rt_Ky89_X(v: WP_X): T_X {if (typeof v === 'object' && v !== null && !Array.isArray(v)) {
  const r0: T_X = {name:v.name,createdAt:typeof v.createdAt === 'string' ? new Date(v.createdAt) : v.createdAt,alt:ctxFn0(v),…};
  if (v.email !== undefined) {r0.email = v.email;}return r0;} return v as never}
```

The enveloped arm test in the encoder is `typeof u0 === 'number' && …` where the old text had only
`Number.isFinite(v.alt)`: the result `[0, u0]` needs `u0` to be a `number` for the type. Same answers.

### 6. Shared helpers, pure functions, `utl`

Every `utl.` use in emitted bodies today, and its static form:

| Today | Where | Static |
| --- | --- | --- |
| `utl.getRT('<key>')` | `typefunctions/emitter.go:255`, `json_composite.go:238` | direct import and call (step 2) |
| `utl.getPureFn('<id>')` | `emitter.go:346`, `json_composite.go:274` | direct import of the pure function module's export |
| `utl.usePureFn('<id>')` | `typefunctions/override.go:66` | direct import (step 4, overrides) |
| `utl.circularError(path)` | `json_composite.go:276` | `new CircularReferenceError(path)`, imported from the static entry (step 8) |
| `utl.getClassSerializer`, `utl.csEpoch`, `utl.deserializeClass` | `typefunctions/class_serializer.go:61`, `:137`, `union_flat_layout.go:258` | not emitted: a class travels by its declared data members, see step 7 |

Pure function modules (`ts-go-runtypes/pkg/cachegen/purefunctions/module.go:25`, `:151`):

```ts [.mion/types/pf/_rt/_abcB3do2M.ts]
import type {RTValidationError, RTValidationErrorPathSegment} from '@mionjs/run-types/static';
export const __rt_pf$2F_rt$2F_abcB3do2M: (pλth: readonly RTValidationErrorPathSegment[], εrr: RTValidationError[],
  expected: string, accessPath?: RTValidationErrorPathSegment[]) => void = (function () {return function _err(…): void {…}})();
```

- The export is the built function: the factory is called once at module load. No tuple, no `paramNames`.
- A dependency inside a pure function body (`utl.getPureFn(<id>)`, already replaced by its id,
  `ts-go-runtypes/pkg/cachegen/purefunctions/id.go:12`) becomes the imported binding of that pure function. After
  that the factory param is unused and is not passed.
- Built in pure functions (id prefix `_rt:`, 46 of them, `ts-go-runtypes/pkg/cachegen/purefnids/ids.generated.go`)
  are written with their source types. The extractor behind `cmd/gen-builtin-purefns` keeps the typed text of each
  factory beside the stripped body. Their sources may name only primitives, lib types and types exported by the
  static entry; a Go test enforces it.
  - Finding to fix here: `newRunTypeErr` takes `pλth: readonly StrNumber[]`
    (`packages/run-types/src/runtypes/pure-fns-utils.ts:199-200`), but every caller passes an
    `RTValidationErrorPathSegment[]`. The typed call fails `tsc`. Change both params to the path segment type.
- User pure functions keep `any` inside: their typed source names user types, which generated code never imports.
  Their export is typed `(...args: any[]) => any`. They compile into the dynamic tier (probe 9). This is the one
  allowed place for `any`.

### 7. Things a static build refuses

One diagnostic each. Follow the add-diagnostic checklist (`.agents/skills/add-diagnostic/SKILL.md`): row in a
`codes_*.go` file with Headline, Summary, Fix, Example and NestedExample, emitted through the walker
(`ctx.EmitDiagnosticSlot` / `walker.EmitDiagnostic`), a row in `TestNestedDiagCorpus`, paired tests for both call
shapes. All are `LevelError` (no code is produced for the thing, `ts-go-runtypes/pkg/diagnostics/AGENTS.md`).
Area prefixes are existing ones (`ts-go-runtypes/pkg/diagnostics/catalog.go:267`). All fire only in static mode.

| Code | Scope | When | Fix text |
| --- | --- | --- | --- |
| `json-prepare-static-strategy`, `json-restore-static-strategy` | Graph | a `mutate` or `compact` JSON site whose body is not the identity | use the `clone` strategy |
| `json-prepare-static-class-serializer` | Graph | a `registerClassSerializer` call whose handler has `serialize`, or whose handler is not an object literal the build can read | remove `serialize`; the class travels by its data members |
| `marker-static-wrapper-slot` | Graph | an `InjectTypeFnArgs` slot on a call that is not a `createX` factory or a mion route helper | call the `createX` factory directly |
| `marker-static-reflection` | Graph | a `getRunType` call (the reflection graph needs the run time cache) | read the id with `getRunTypeId`, or build this file without static mode |
| `marker-static-type-not-printable` | Graph | the data type or the wire type of an entry printed as `unknown` (`resolver/typemodules.go:42-44`) | name the member the printer could not spell |
| `marker-static-entry-missing` | Root | a demanded entry did not render and would be a `KindMissing` stub | the cause is the diagnostic that dropped it |

- The examples of these codes only trigger in static mode. `TestDiagExamples_TriggerTheirCode` and
  `TestDiagExamples_TriggerAtDepth` need a per example emit mode; add that field to the example row.
- Classes without a registration travel structurally, as the type module already prints them. The decoder returns
  the data only object. `csr` entries are never written.
- The mion preset's rejection of `emitMode: 'static'` is a config error thrown in `options.ts`, not a diagnostic.

### 8. The run-types runtime a static build still imports

After steps 2 to 6 a static tree imports from `@mionjs/run-types` only:

- types: `RTValidationError`, `RTValidationErrorPathSegment`, and the format brands the type modules name
  (`import type * as TF from '@mionjs/run-types/formats'`, `ts-go-runtypes/pkg/convert/printdecl.go:148-160`);
- one value: `CircularReferenceError`, only in an armed `rejectCircularRefs` entry.

Fixes:

- New entry `@mionjs/run-types/static` (`packages/run-types/src/static/index.ts`, plus `exports` and `source`
  rows in `packages/run-types/package.json`). It exports the two error types and `CircularReferenceError`.
- The error types live in `packages/run-types/src/createRTFunctions.ts:79`, `:105`, which imports the tuple code.
  Move them to a leaf file (`src/runtypes/validationErrors.ts`, type only imports) and re-export them from
  `createRTFunctions.ts`. Public API unchanged.
- The import closure of the static entry must be clean under the strictest tsconfig and under
  `scriptc coverage`: a test type checks an entry file that imports it (see Tests).
- Static modules import these names from `@mionjs/run-types/static`, never from the main entry or `/runtime`.
- Known blocker, handed to the packaging part of the general plan (its blocker 7): the `formats` type entry is
  not clean under strict flags (57 errors measured through tsconfig `paths`). With `strict` alone it loads fine.
  The opt in scriptc test below uses `strict` alone and says why.

### 9. Phasing

Each step lands as its own reviewable change, tests with it.

1. Mode plumbing (step 1), module shape (step 2), call site rewrite (step 3), the refusals (step 7), validate and
   validationErrors families with boundaries, pure function modules, the static entry (steps 6, 8).
2. prepareForJson clone, restoreFromJson clone, the two string composites (needs wire types).
3. removeUnknownKeys variants, formatTransform, strict and union key validators, the armed circular guard,
   overrides, jsonSchema.
4. The fuzz rules, the opt in scriptc test, docs.

## Tests

### Go

- `ts-go-runtypes/pkg/constants`: table test for `Valid` / `EmitsCode` / `EmitsFactory` / `EmitsTypes` /
  `EmitsStatic`.
- `typefunctions`:
  - `TestStaticSignature_EveryFamilyHasARow`: loops every tag of `familySignatures` (`tsmark.go:111`) and every
    `Families` row. Each has a static row: a signature, or the code that refuses it. Copy
    `TestTsSignature_EveryFamilyHasARow`. Break one row on purpose once and watch it fail.
  - `TestStaticEmit_NoRegistry`: over the module test fixtures, no static module holds `utl`, `getRT`,
    `getPureFn`, a tuple export or the word `any`.
  - `TestStaticEmit_OtherModesUntouched`: render the same fixtures in `code`, `functions`, `both`, `ts` and compare
    with the committed expectations those modes already have. No file changes.
  - One test per rule R1 to R10 on hand built `RunType` graphs: optional member, array element, union with a tag,
    union without a tag (`in` guard), `[-1, merged]` arm, raw object union, enveloped union decode, fall through
    return, bigint without the number branch, recursive type, two types that depend on each other.
  - `TestStaticEmit_GuardsStay`: every kind of `reflection.MustValidateJson` still has its guard in the static
    restore text (extend `must_validate_json_test.go`).
- `purefunctions`: a built in is written with source types; a user one with `any`; a dependency is an import; a
  built in whose source names a type outside the allowed set fails the test.
- `entrymodules`: `TestRenderGrouped_StaticModule` (imports, context lines, exports, no tuple), cycle of two
  modules renders.
- `sourcerewrite`: the call replacement in `go` and `edits` mode gives the same text; regenerate the mode parity
  corpus (`cmd/gen-sourcerewrite-fixtures`) with static fixtures.
- `resolver`: `static-sites.json` rows; ids and keys are the same as a `both` build of the same source; a mode
  switch prunes the other mode's files (`resolver/generate.go:366`).
- `diskcache`: add the `static` leg to `TestFingerprint_OptionIsolation`.
- `batchcompile`: static writes a `.ts` tree with relative imports and no tuple module.
- Diagnostics: each new code in `TestNestedDiagCorpus`, `TestDiagExamples_*`, plus a paired test per code.

### JS, paired per run type

New `packages/devtools/test/static-emit.test.ts`, helper `packages/devtools/test/helpers/staticEmit.ts`, built like
`compile-cli-ts.test.ts` (temp project, real binary). devtools never imports run-types; fixture sources may name it
(`packages/devtools/AGENTS.md`).

- One case table: a name, the type source, valid samples, invalid samples. At least one row per run type kind and
  per union rule the wire work lists (raw, enveloped, `[-1, merged]`, sub wrapped key, `T | undefined`, nested).
- Each case file has BOTH call shapes for every supported factory (Marker test coverage rule,
  `ts-go-runtypes/AGENTS.md`): `createValidateFn<T>()` and `createValidateFn(sample)`, same for validationErrors,
  the JSON encoder and decoder, prepare and restore, removeUnknownKeys, formatTransform, and
  `getRunTypeId<T>()` / `getRunTypeId(sample)`.
- One `mion compile --emit-mode static` and one `--emit-mode both` of the same project, one Node run of each.
- Paired `it` per case, static shape then value shape. Each asserts:
  1. the rewritten call is the bare binding, and both shapes name the same module;
  2. every sample gets the same validate verdict, the same error list, the same encoded document and a deep equal
     decoded value as the `both` build;
  3. a document that is not the wire shape is rejected by decode then validate, as in the `both` build.
- One paired test asserts the two call shapes give the same type id.

The type check and the ban on `any`, exactly:

- `strictestTypeCheck` (`packages/devtools/test/helpers/typedEmit.ts:42`) over the whole static tree, generated
  modules and rewritten user files. It has `noImplicitAny` through `strict`, `noUncheckedIndexedAccess`,
  `exactOptionalPropertyTypes`, `isolatedDeclarations`, `erasableSyntaxOnly`. Zero errors.
- `staticModuleViolation(name, source)` in the helper parses each generated module with the TypeScript parser and
  fails on:
  - an `any` keyword node, outside a `pf/` module that is not under `pf/_rt/`;
  - an identifier `utl`, a property named `getRT`, `getPureFn`, `usePureFn` or `fn` call on an import;
  - an export whose initializer is an array literal;
  - an `as` expression that is not one of: `as never` (R6, R9), `as T_<id>` inside a boundary function, a wire
    text inside a restore module (R7), the override cast.
- Both checks also run in the fuzz lane (SE1, SE3).

Other JS tests:

- `packages/devtools/test/compile-cli-static.test.ts`: the project of `compile-cli-ts.test.ts:24-49`. `node
  <outDir>/main.ts` answers like the `both` build; the `ts` build of the same project is byte for byte what it was.
- `packages/run-types`: new vitest project `runtypes-static`, config `vitest.static-emit.config.ts` copied from
  `vitest.ts-emit.config.ts` with `emitMode: 'static'` and its own `genDir`. It runs `test/suites/**` and
  `test/features/**`. A file that needs a refused feature (reflection, `createStandardSchema`, mocking, class
  serializers, `mutate` / `compact`) is excluded by name with a one line reason in the config. Add the project to
  `vitest.config.ts:31` and to a batch in `scripts/core/test-batches.mjs:31`.
- `packages/run-types/test/types`: an entry importing `@mionjs/run-types/static` type checks under the strictest
  tsconfig.
- devtools: `test/vite/emitMode.spec.ts` and `test/mion-presets.test.ts` (preset rejects `static`, plain adapter
  accepts it).
- Add `helpers/staticEmit.ts` to the declared inputs in `scripts/core/test-skip.mjs:41`.

### scriptc, opt in

- Not a CI gate here. The platform part of the general plan owns the scriptc install and the real gate.
- `packages/devtools/test/static-emit-scriptc.test.ts` runs only when the env var `MION_SCRIPTC_BIN` points at a
  scriptc binary, else it is skipped. Document the variable in `.agents/docs/env-vars.md`.
- For each case of the table: `scriptc coverage --fail-on blockers` on a small entry that calls the cores, then
  build and run, and compare the output with the Node run for valid samples.
- It keeps three guards from the experiments: no cast of a union to a merged type (probe 4), no in place type
  change (probe 8), no narrowed away value in an error text (probe 12).
- Its tsconfig has `strict` alone, with a comment naming the `formats` blocker of step 8.

## Docs

- `container/website/content/02.runtypes/01.introduction/04.configuration.md`: option row `emitMode` (`:16`), and
  a new section "Static Output" after "Typed Output" (`:98`): plain typed functions, direct imports, what is
  refused, the typed core and the `unknown` boundary, the native limit on error paths, bigint as string only.
- `container/website/content/01.rpc/07.devtools/03.cli.md`, existing section "Output Locations" (`:52-58`): the
  `static` row and `static-sites.json`.
- `container/website/content/01.rpc/07.devtools/02.vite.md:146`: the preset does not take `static`.
- The diagnostics catalog page is generated: `pnpm miondevx core codegen all` after the new rows.
- `.agents/docs/architecture.md`, "Request pipeline": one line. Static mode writes no tuple, no code string and no
  registry; the other modes and both wire modes are untouched; gate = the static rules of the `typedemit` lane.
- `typefunctions/AGENTS.md`: a new or changed emit arm must also pass the static strict lane. Keep the file under
  its size limit (compact-agent-docs skill).
- `docs/scriptc-native-compile-plan.md`, blocker 2: the measured result, the typed core decision, the refused
  strategies.
- `docs/FUZZING.md` (lane list at `:161`) and `packages/run-types/test/fuzz/README.md:298-310`: the new rules.
- `.agents/docs/env-vars.md`: `MION_SCRIPTC_BIN`.

Could go stale once this merges: the "Typed Output" paragraph that calls `ts` the mode for native compilers, the
`mion compile -h` text at `ts-go-runtypes/pkg/cli/cli.go:608`, and the header comment of
`batchcompile/tstree.go:38`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Good candidate. Cheap oracle: compare to a trusted source, the `both` build of the same type. Read
`.agents/skills/fuzzy-testing/SKILL.md` and `docs/FUZZING.md` first.

Extends the `typedemit` lane (`packages/run-types/test/fuzz/type/typedEmitFuzz.ts`, registry row
`scripts/lib/devx-registry.mjs:148`). It already compiles each generated type in two modes and ends with one strict
`tsc` run. Add a third compile in `static` mode and these rules, same budget variable:

- **SE1 static shape.** Every static module passes `staticModuleViolation`.
- **SE2 same verdict.** The static validate boundary and core answer like the `both` validator on N valid values
  and their one spot corruptions (reuse TE2's values, `typedEmitFuzz.ts:56`).
- **SE3 strict types.** The end of run `tsc` covers the static tree too. Zero errors.
- **SE4 same errors.** The static validationErrors list equals the `both` list on the same values.
- **SE5 same document.** `JSON.stringify` of the static clone encoder result equals the `both` clone document.
- **SE6 same decode.** The static decoder's value re-encodes to the same document (the round trip idea of
  `packages/run-types/test/fuzz/roundtrip/roundtripOracle.ts:5`), and decode of a corrupted document followed by
  validate gives the `both` verdict.
- **SE7 nothing else moved.** The `ts` and `both` builds of the round have the same module names and text with
  and without the static compile in the session.
- **SE8 same text twice.** Compiling the type again in static mode prints the same modules.

Coverage of the input maker:

- Unions first. The lane must draw the mixed union flavour the wire type work adds to the generator (enveloped
  unions with mixed arms, objects sharing a key, untagged object members). Count the rounds that printed an
  enveloped union and the rounds that printed an `in` guard; the run fails when either count is zero.
- Count refused types (a strategy or a class the static build refuses) so they are skipped on purpose, not by
  accident.

Negative controls in `packages/run-types/test/fuzz/type/typedEmitFuzz.unit.test.ts`: break each rule on purpose
(a module with `any`, a flipped verdict, a wrong union index in the document, a changed `ts` module, a different
second print) and watch it fire.

## Open questions

Each has a recommended answer. The plan follows the recommendation.

1. **Hand off to the static router.** Is `static-sites.json` the right contract, or should the router part read
   the route manifest and derive the names?
   Recommended: write `static-sites.json` now. It is small, and the router part can drop it later.
2. **Error paths natively.** The validationErrors boundary gives one root error for a wrong layout under scriptc.
   DECIDED by the user: accept for now. The native request flow gets the path from the typed parse error, and that
   error carries a special marker so a client can tell a parse error from a validation error (the marker is added
   where the request body is parsed, in the generated static router). Later, a single parse function that joins
   parse and validate, fails fast and gives the same errors under scriptc and JS replaces this difference; that
   is separate work.
3. **`registerClassSerializer` with only `deserialize`.** The decision covers a custom `serialize`.
   Recommended: static mode supports no registration at all in this todo. The decoder returns the data only
   object. Rebuilding a class instance needs the class constructor, which generated code never imports.
4. **`mutate`: refuse or silently use the clone body?** Recommended: refuse. Clone drops undeclared keys, so a
   silent swap changes behaviour.
5. **Dropped arguments of a replaced call.** `createValidateFn(makeSample())` no longer calls `makeSample`.
   Recommended: drop them and document it. No diagnostic.
6. **Is `T_<id>` always assignable where the user's code expects its own type?** The rewritten user files are type
   checked in the tests. A class type or a branded type may fail there.
   Recommended: fix the printer when a case appears; if it cannot be fixed, report
   `marker-static-type-not-printable` for that type.
7. **Removing the unused factory import.** Recommended: do it in the rewrite. If it proves fragile across import
   styles, leave the import and rely on elision (probe 13), and exclude user files from `noUnusedLocals` in tests.

## Out of scope

- The `Int32` mapping.
- The static router files (body parser, calling file) and how they are injected.
- The platform adapter, the running binary, the scriptc CI gate, packaging of `@mionjs/*` for scriptc.
- The `mutate` and `compact` strategies, reflection (`getRunType`), mocking, `createStandardSchema` in a static
  build.
- Class instances rebuilt on decode, class serializers.
- Removing `typeof` checks the typed parse already did.
- A validator that walks an `unknown` value natively with exact error paths.
- Typed bodies in the existing `ts` mode: it stays as it is.
- Sorting union members.

## Done when

- `mion compile --emit-mode static` writes plain named typed functions with direct imports: no tuple, no code
  string, no `utl`, no `any` outside user pure functions.
- Every family has its row: typed as in the table, or refused with its diagnostic. The coverage test proves it.
- `createX` call sites are replaced by the function in both call shapes and both wire modes; wrapper slots are
  listed in `static-sites.json` or refused.
- The static tree passes the strictest type check and the `any` ban.
- Every row of the paired case table gives the same verdicts, errors, documents and decoded values as the `both`
  build, unions with envelopes and the `[-1, object]` arm included.
- The `runtypes-static` vitest project is green over the suites, each exclusion has a written reason.
- The `code`, `functions`, `both` and `ts` outputs, type ids and fn hashes are byte for byte unchanged.
- The `typedemit` lane runs SE1 to SE8 with mixed unions, quick budget green on the PR, negative controls in place.
- With `MION_SCRIPTC_BIN` set, the opt in test reports zero blockers for every supported case.
- The six diagnostics exist, follow the checklist and are in the grid.
- Docs listed above are updated.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
