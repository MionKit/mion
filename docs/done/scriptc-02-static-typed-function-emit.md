---
type: feature
spec: full-plan
status: done
created: 2026-12-02
---

# Static, strongly typed emit of the generated functions

Part 2 of the native compile plan: [the general plan](../scriptc-native-compile-plan.md), "Work split" item 2 and
blocker 2. Paths are from the repo root. `typefunctions/` means `ts-go-runtypes/pkg/cachegen/typefunctions/`,
`resolver/` means `ts-go-runtypes/pkg/compiler/resolver/`.

It builds on the work that prints the JSON wire types: `<genDir>/types/w/<id>.ts` exporting `W_<id>` (the exact
wire type) and `WP_<id>` (the safe `JSON.parse` target, fully typed: an enveloped union is `[number, <merged
payload>]`, never `unknown`), a printer that can spell the wire of any node, the merge facts of each envelope, and
a reason when a type has no typed parse form. Steps that need it are marked "needs wire types".

**Needs first:** the wire types work, for phases 2 to 4 (Plan step 9). Phase 1 needs nothing and can start
now: that is why the status is `ready`.

## Problem

A TypeScript to native compiler (first target: scriptc 0.4.17) has no JS engine: no `eval`, no `new Function`.
It compiles typed code to static native code and `any` / `unknown` code to a slower checked tier.

**Strict rule** (user decision, general plan blocker 6): a static build is fully typed across the whole program.
No `any` and no `unknown` anywhere: not in user types that reach a route or a run-type function (a written one is
a build error in a static build; the other emit modes keep today's rule), not in generated code, not in mion's
runtime on the static path. The aim: a build that passes is known to compile fully static under scriptc. No
escape hatch is designed now. The default answer to a hard case is "find a typed form or refuse the type with a
build error". Memory is the goal, not speed.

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
| Dynamic tier | 4 statements: two `unknown` boundary functions, the union decoder (it cast an `unknown` payload per arm), one `JSON.parse` of a test value. **All four are designed out below** (strict round) |
| Native run against Node | same output for valid data. Binary 788,800 bytes |
| 300k loops of encode + decode + validate, one run, rough | native 778 ms, Node 1027 ms |

Bad data differs between the two, by design of scriptc (see "Typing" below):

- `JSON.parse(s) as WP_<id>` throws a catchable `TypeError` with a path (`expected object at $.address, got
  undefined`) before any mion code runs. Under Node the same text parses and the validators refuse it.

### Small probes (`probe/`)

| # | File | Question | Result |
| --- | --- | --- | --- |
| 1 | `pc` | Validator on `unknown` or on `T`? 2M calls on a typed value | typed input 30 ms. `unknown` input 702 ms and dynamic tier (the typed value is converted on every call). So validators take `T` |
| 2 | `pb` | `try { return core(v as T) } catch { return false }` around a typed validator | Works, but the `unknown` input is a runtime-typed value. **Not used: no function takes `unknown`** |
| 3 | `pa` | `unknown` body read through `{[key: string]: unknown}` | Compiles, 10 statements in the dynamic tier. **Not used** |
| 4 | `pd` | Cast a whole union to one "merged" object type to read members | **Refused**: SC2003 "union conversion has no unambiguous layout mapping". Arm to merged casts copy the record (SC6001) |
| 5 | `pe` | Union arms through real narrowing: `typeof`, `Array.isArray`, `instanceof`, a literal tag, `'k' in v` | 100% static, same answers. This is the rule for union arms |
| 6 | `pe` | Decode of a `[-1, object]` arm: build the merged record, return it as the union | Works, one copy (SC6001 note) |
| 7 | `circ/` | Two modules that import each other, recursive type, function declarations | 100% static, runs |
| 8 | `pf` | In place change of a member's type (`Date` to `string`, the `mutate` strategy) | Compiles, then **throws at run time**: `expected Date at $.d, got string`. A typed record cannot hold another type |
| 9 | `pf` | A pure function kept `any` inside, exported as a built function | Compiles into the dynamic tier. **Not allowed by the strict rule** (step 6) |
| 10 | `pf` | Typed param that is a tuple with optional slots | Default tier: one dynamic slot (SC6104). Under `--tier static-only` it is a hard blocker (S6 below) |
| 11 | `pf`, `pg` | Index signature loops, unknown key checks (`for in`, `v.constructor === Object`), same type clone, in place format | Static, but the key checks over declared keys sit in the dynamic tier (S5 below). Record loops, clone and format are static |
| 12 | `app` | `throw new Error(msg + w0)` where `w0` was narrowed away | **Refused**: SC2001. Fixed by reading the original accessor: `JSON.stringify(v.alt)` |
| 13 | `app` | An unused `import {createValidateFn} from '@mionjs/run-types'` left in the user file | Elided, build fine. A used one brings 14 blocker lines |

### Strict round (`../rv/`, `../rv2/`)

The gate, used for every row and from now on: `scriptc coverage <file> --tier static-only --fail-on blockers`
exits 0 AND the report has no `in dynamic tier` line (count 0). `--tier static-only` turns every fall to the
runtime-typed tier into a blocker; the count catches statements on a runtime-typed value that static-only still
lets pass (`rv/e1`: `[number, unknown]` passes and counts 1). `--fail-on dynamic` and `--fail-on dynamic-slots`
do not prove the rule. Each file also passed `tsc` with `strict`, `noUncheckedIndexedAccess`,
`exactOptionalPropertyTypes`, and holds no `any` / `unknown` word.

| # | File | Question | Result |
| --- | --- | --- | --- |
| S1 | `rv2/n1` | What does a reached `x as never` do natively? | Throws a catchable `TypeError`. Under Node the value passes on. This is the typed "cannot happen by type" form |
| S2 | `rv/e2`, `rv2/e3` | Enveloped union decode with no cast: index check plus `typeof` / `Array.isArray` on a typed payload. Also `T \| undefined`, the `[-1, merged]` arm with a sub wrapped key, a recursive type | 0 dynamic. A payload that does not fit its index ends in `as never`: `TypeError` |
| S3 | `rv2/u1`, `rv2/u2` | Arms that share a layout class: `string[] \| number[]`, a Map beside a Set. Payload parsed as one merged array, the arm rebuilt item by item | 0 dynamic. `[2,[]]` and `[3,[]]` both accepted |
| S4 | `rv2/k2` | A whole type: optional member, literal union, enum, bigint string, Set, Map, record, `string \| null`; restore, validate, prepare, a `catch` binding narrowed with `instanceof Error` | 0 dynamic. `for in` over a record with an index signature is static |
| S5 | `rv2/k3`, `rv2/k5`, `rv2/k6`, `rv2/k4` | Undeclared keys of an object with declared keys: `for in`, `Object.keys`. `'k' in v`. A member typed `object` | `for in` and `Object.keys`: 1 dynamic statement each. `'k' in v` and a rebuild from declared keys: static. `object`: 1 dynamic statement |
| S6 | `rv2/x1`, `rv2/x2`, `rv2/o6`, `rv2/x3` | A value whose type holds a tuple with an optional or rest slot | **Hard blocker** (SC2001, SC2009), also as an object member. `[string, ...string[]]` alone compiles (read as `string[]`) |
| S7 | `rv2/o7`, `rv2/p1` | Handler params with optional or rest slots: typed parse, then a fixed length result with `undefined` slots and the rest as one array, then the handler call | 0 dynamic. `h(t[0], t[1], t[2])` and `h(t[0], t[1], ...t[2])` |
| S8 | `rv2/t1` | Raw unions (no envelope) as parse targets, narrowed by tag, by `in`, by `typeof` | 0 dynamic, right arm every time, no abort |
| S9 | `rv2/k6` | JSON schema as a typed literal: `type JsonSchema = string \| number \| boolean \| null \| JsonSchema[] \| {[key: string]: JsonSchema}` | Static, 0 dynamic |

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

Settled with the user (each DECIDED):

- **Fully typed, no `any`, no `unknown`** (the strict rule above). The scriptc proof is `--tier static-only` plus a
  dynamic tier count of 0.
- A class with a custom `serialize` is **refused** by a static build, with a build error.
- A bigint always travels as a string. Encoder and decoder use ONLY strings, in every build: the wire types work
  removes the decoder's number branch for all modes, so this work has nothing to drop.
- The two named exceptions of the general plan are accepted: **E1** (`JSON.parse(s) as <type>`) and **X1**
  (`catch (e)` with no annotation, narrowed with `instanceof Error` in the same statement). A function module
  holds E1 in one place (step 4, "The one parse") and never holds X1: it has no `try`.
- `checkUnknowns` validators and tuples with an optional or rest slot used as data are left out of static
  builds for now.
- **Every refusal is a proper error.** Anything a static build does not support stops the build with a clear,
  located message. If scriptc does not already give one at that spot, mion does. Step 7 lists each item with
  its diagnostic.
- Union arm numbers may differ between two builds. Client and server are always the same build (the version is in
  every type id and the version middleware enforces it). No sorting, no cross build guard.
- The wire type printer never falls back to `unknown`. A type it cannot spell is a build error naming the type.
- A body with the wrong layout is answered natively with the error type `typed-parse-error`. That differs from
  Node for now, and is accepted. One later, separate piece of work joins parse and validate errors.
- Memory is the goal, not speed. A typed form that copies an array once is fine.
- **Error data defaults to `undefined`; the catch-all's data is absent** (user decisions, during the build).
  `RpcError`, `FatalError` and their params types default `ErrData` to `undefined`: an error carries data only
  when its type says so, and returning data under `RpcError<'bad'>` is a type error. Core exports
  `AnyRpcError = RpcError<string, unknown>` for slots that take every error (`thrownErrors`, `platformError`,
  `MayReturnError`). In a static build an `errorData` typed `undefined` is absent, and so is the catch-all's: not
  on the wire, not read by any function; the catch-all's `T_` names `AnyRpcError`. Untyped errorData on any other
  error (`RpcError<'x', unknown>`, `FatalError<string, unknown>`) is refused as untyped. Typed `ErrData` works as everywhere
  else. Known difference: a catch-all error sends its `errorData` from a Node build and none from a static build.
  Reusable pattern: a generic slot left untyped reads as "absent" in typed output, rather than refused.
- **`Data | RpcError` unions** (user decision): a mion error class beside at most one data object arm is picked by
  `instanceof` when encoding and by its index when decoding; every other two-object union with no tag or own key
  stays refused (`static-data-union-overlap`).

Made here (each has a reason below):

1. A new emit mode value, `static`. Not a flag on `ts`.
2. One module per entry, same name and same binding as today. It exports ONE plain function.
3. Every function takes and returns real types. Validators take `T`. **No function takes `unknown`**: the
   `unknown` input form of `createValidateFn` does not exist in a static build.
4. A `createX` call site is replaced by the imported function. Wrapper functions with marker slots get no
   functions.
5. What has no proven typed form is refused with a build error (step 7). Nothing falls back silently, and the
   only named exception a function module holds is E1, the one fixed line of step 4, "The one parse".
6. Applied, for the user to confirm (Open question 1): a user class as data is refused for now.

### The request path, and where a value gets its type

The same four steps, in every static build:

1. **Typed parse.** Untrusted text gets a real type once: `JSON.parse(raw) as WP_<id>`. scriptc parses straight
   into the layout of `WP` and checks kinds, members and lengths. A mismatch is a `TypeError` with a path, before
   any mion code runs.
2. **Restore**, `(v: WP) => T`. It builds the data value (Dates, bigint, Maps, union arms) with real narrowing.
   A payload that does not fit its union index, or a slot of the wrong kind, ends in `x as never`: natively a
   `TypeError` (S1), the same kind of answer as step 1.
3. **Validate**, `(v: T) => boolean`. The value already has type `T`, so natively this only finds what a typed
   parse cannot: literal values (`'admin' | 'user'` accepts any string), formats, number ranges and `NaN`,
   invalid Dates, the union key rules. The body still holds every check it holds today, so under Node, where
   steps 1 and 2 check nothing, the answers are the same as a `both` build.
4. **The handler**, then prepare `(v: T) => W` and `JSON.stringify`.

No step after 1 needs a runtime-typed value. Undeclared keys of an object are not seen after step 2: restore
builds a new value from the declared keys.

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
function ctxFn0(v: T_pE4kf0h): boolean {…}                   // was: const ctxFn0 = function(v?: any){…} in the factory
export function __rt_Eq2V_pE4kf0h(v: T_pE4kf0h): boolean {…} // the one export, under the binding name
```

- No tuple, no `g_<key>(utl)` factory (`typefunctions/printclosure.go:15`), no code string.
- Exports: every family exports exactly one function, under the binding name `__rt_<key>`, validators too. There
  is no second, `unknown` taking export. A self call and a child call use that same name.
- Dependencies are direct ES imports and direct calls:
  - `emitDepCall` (`typefunctions/emitter.go:278-289`) writes `<name>(args)`, not `<name>.fn(args)`.
  - `registerRTLookup` (`emitter.go:253-256`) records an import of the child module in a new walker list in place
    of the `utl.getRT` context line. A child is imported by its binding name, like any other import.
  - The entry's `Deps` stay as they are, so pruning, `Cascade` and the dependency fixpoint do not change
    (`resolver/dispatch.go:117-133`).
- Context items (`typefunctions/walker.go:534`) become module level `const` lines: regexes, key lists, error
  texts. They ran once per factory, now once per module load.
- Context functions (`walker.go:859`) become module level function declarations with typed params: the emitter's
  args with the root signature types, loop counters as `number` (`walker.go:884`). The return type is written
  when the emitter knows it (the family's result type, a wire text), else inferred. It is never `any`.
- A static function module holds no `try` and no `catch`: there is no cast to guard. So exception X1 never
  occurs in one.
- Circular types: nothing special. A self call already calls the inner function by name (`emitter.go:280-281`), a
  cross module cycle is two modules importing each other, and function declarations hoist (probe 7). The
  `materializing` guard of the registry (`rtUtils.ts:295`) is not needed.
  `typefunctions/circular_skeleton.go` is about cycles in values (`rejectCircularRefs`), see step 6.
- Noop entry (`typefunctions/module.go:578-591`): a child noop is already left out of the parent
  (`walker.go:625-637`). A noop ROOT is always written, as the typed identity of its family: `return true`,
  `return er`, `return v`. "Root" means every key a `createX` call site asks for AND every function name a row
  of `static-sites.json` lists (step 3). The static router calls every listed function, also the ones with
  nothing to do, so no listed name may lack a module.
  - The identity type checks with no cast: a restore with nothing to do means `WP_<id>` and `T_<id>` are the
    same shape, so `(v: WP_<id>): T_<id> {return v}` holds. Same for prepare with `T_<id>` and `W_<id>`.
  - Its type modules exist too. Every type id a `static-sites.json` row names gets its `t/<id>.ts` module, and
    its `w/<id>.ts` module with `W_<id>` and `WP_<id>`, also when every function of that id is an identity
    and also for an empty params list (`[]`). The static router names `WP_<paramsId>` in its body types and
    `W_<returnId>` in its response types for every member, without asking which functions do work.
- Always throw entry (`module.go:528-551`): `export function __rt_<key>(…): never {throw new Error(<message>)}`
  with the family's params. The build already reports it.
- Missing entry stub (`KindMissing`, `resolver/dispatch.go:122-132`): a static build has no run time fallback. A
  demanded key with no entry is a build error (diagnostic `static-marker-entry-missing`).
- `tsannotate` is not run on static type function modules (`module.go:1052`): it only knows how to write `any`.
- A tuple with an optional or rest slot at the root of a route's params gets one more type export in its type
  module, static mode only: the fixed length form `TP_<id>` (step 4, "Handler params").

Rendering:

- `typefunctions/module.go:473` `renderEntryWithDeps`: in static mode build a static body in place of the tuple
  args (`:592-633`). `Entry.ArgsText` carries the module body, a new `Entry.StaticImports` the value imports.
- `entrymodules/entrymodules.go:495` `renderModule`: static branch writes the type imports
  (`typeImportLines`, `:704`), the wire imports, the value imports, the context lines, the functions.
- `resolver/typemodules.go:12` `addTypeModules` already closes over every `T_<id>` the text names. In static mode
  seed the wire modules from every static JSON entry, identity entries included, and from the params and return
  type id of every `static-sites.json` row (needs wire types).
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
    The import name of each is `__rt_<name>`.
  - A params row whose type is a tuple with an optional or rest slot also carries `"fixedForm": true`: its
    functions take and return `TP_<typeId>`, not `T_<typeId>` (step 4, "Handler params").
  - A slot outside mion's own route helpers is a build error (`static-marker-wrapper-slot`): that wrapper would get
    `undefined` at run time. mion route sites are the ones the route scan already knows (`resolver/apigen.go`).

### 4. Typing, family by family

`T` = `T_<id>` (the printed data type), `W` = `W_<id>`, `WP` = `WP_<id>`. Tags are the ones in
`typefunctions/tsmark.go:111-121`, families in `typefunctions/families.go:25-61`, composites in
`ts-go-runtypes/pkg/constants/constants.go:141-148`, operations in
`ts-go-runtypes/pkg/cachegen/operations/operations.go:61-110`.

| Tags | Family | Static signature | How typed |
| --- | --- | --- | --- |
| `val` `vuk` | validate, validateUnionKeys | `(v: T) => boolean` | fully typed. Union keys are tested with `'k' in v` on names the build knows (S5) |
| `verr` `veuk` | validationErrors, validationErrorsUnionKeys | `(v: T, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[]` | fully typed |
| `vst` `vest` | validateStrict, validationErrorsStrict | refused when the type holds an object with declared keys | listing the undeclared keys of a typed object is a runtime-typed read (S5). An identity body is still written |
| `pjs` | prepareForJsonClone | `(v: T) => W` | fully typed (needs wire types) |
| `rjs` | restoreFromJsonClone | `(v: WP) => T` | fully typed, no cast to an arm: narrowing and rebuild (rules R6, R7, R11) |
| `jeCL` | jsonEncoder, clone | `(v: T) => string \| undefined` | fully typed: `JSON.stringify(pjs(v))` |
| `jdCL` | jsonDecoder, clone | `(s: string) => T` | `rjs(JSON.parse(s) as WP)`: the one typed parse |
| `ruk` `ruks` `rukr` | removeUnknownKeys and variants | `(v: T) => T` | fully typed, already builds a new object literal from the declared keys |
| `fmt` | formatTransform | `(v: T) => T` | fully typed, changes values in place at the same type |
| `jsc` | jsonSchema | `() => JsonSchema` | the body is one literal. `JsonSchema` is a recursive JSON value type from the static entry (S9, step 8) |
| `pj` `rj` `jeMU` `jdMU` | the `mutate` strategy | refused | a typed record cannot change a member's type in place (probe 8) |
| `cj` `cjr` `jeCO` `jdCO` | the `compact` strategy | refused | its wire is not printed, and the general plan leaves compact out |
| `csr` | classSerializerReg | refused | see step 7 |
| any family, armed with `rejectCircularRefs` | | refused | the cycle walker reads any value by a baked path (`packages/run-types/src/runtypes/circular-pure-fns.ts:21-24`, `value: unknown`). No typed form |

- A refused family whose entry is the identity (a noop, for example `mutate` over a type with no Date) is still
  written, as the typed identity. Only a live body is refused.
- Mocks are not a function family here: `createMockDataFn` (`packages/run-types/src/mocking/createMockData.ts`)
  walks reflection data at run time, and it is not server relevant. Its site falls under the wrapper slot rule.
- Overrides (`overrideX<T>(pureFn)`, `typefunctions/override.go:59-66`) are refused in a static build (step 7).
  The user's function is typed with the user's own type names, which generated code never imports, and a cast
  through `unknown` to the family signature is not allowed.

**What a user call site gets.** `const isUser = createValidateFn<User>()` becomes
`const isUser = __rt_Eq2V_X`, a `(v: T_X) => boolean`. It is not a type guard: its input already is the type.

- It answers what the type cannot say: literals, formats, ranges, `NaN`, invalid Dates, union key rules.
- To check untrusted text, a static program goes through the decoder first:
  `const user = decodeUser(text)` (`createJsonDecoderFn<User>()`, the typed parse plus restore), then
  `isUser(user)`. A wrong layout throws a `TypeError` at the decode.
- A call with an `unknown` or `any` argument does not type check in the rewritten file, and scriptc stops on a
  type error. A user annotation with the public `ValidateFn<T>` type fails the same way. The docs say both.
- The same holds for `createGetValidationErrorsFn`: typed input, the exact error list for what step 3 can find.

Why typed inputs and no `unknown` form:

- Strict rule. A function taking `unknown` is a runtime-typed read: dynamic tier, and 23 times slower (probe 1).
- Body cost. With `v: T` today's body type checks almost as it is: `typeof v.name === 'string'` is fine on a
  `string`.
- Under Node types are erased and the body holds every runtime check it holds today, so answers do not change.
- What is lost natively: the exact error list for a WRONG LAYOUT. That is the `typed-parse-error` of the
  decisions: one error with scriptc's path, in place of mion's list.

**The one parse (exception E1).** `JSON.parse(s) as WP_<id>` is the only place where a value comes from outside.
It is the named exception E1 of the general plan, accepted by the user. TypeScript's own
lib types the call result `any` (scriptc's lib: `unknown`) for the length of that one expression. No untyped
value exists at run time: scriptc parses into the layout of `WP` and reports the line as a checked conversion, 0
dynamic statements (S2 to S4). The word `any` / `unknown` is never written. It appears in exactly two generated
places: the `jdCL` body here, and the body parser the static router part writes. `staticModuleViolation` (Tests)
allows a `JSON.parse` call only as the direct operand of an `as WP_<id>`.

**Handler params.** A route's params are a tuple the build makes from the handler signature. With an optional or
rest param that tuple cannot be a value natively (S6), so nothing may take or return `T_<id>` for it.

- Static mode adds to `t/<id>.ts` the fixed length form: optional slots become `X | undefined`, the rest slot
  becomes one array slot at the end.

```ts [.mion/types/t/p3.ts]
export type T_p3 = [order: T_Order, note?: string, ...tags: string[]];   // unchanged, never a value type
export type TP_p3 = [T_Order, string | undefined, string[]];
```

- Every function of that type id is written against `TP_<id>` where the table says `T`: restore is
  `(v: WP_p3) => TP_p3`, validate is `(v: TP_p3) => boolean`, prepare is `(v: TP_p3) => W_p3`.
- Restore reads the parse form the wire work prints:
  - optional slots, no rest: `WP` is a union of fixed length tuples. Read the length through a widened view
    (`const all: readonly (…)[] = v`), then `v as <the arm of that length>`: a checked conversion to a typed tuple
    that always holds, because the length picked the arm (`rv2/o7`).
  - with a rest slot: `WP` is one array of the merged item types. Each slot and each rest item is narrowed
    (`rv2/p1`).
  - a missing or `null` optional slot becomes `undefined`. A length outside the allowed range ends in `as never`.
- **Error paths do not change.** The validationErrors function written against `TP_<id>` reports the same paths
  as the one over the flat tuple, so a static and a `both` build give the same error list under Node:
  - a fixed or optional slot at position `i` reports path `[i, …]`;
  - item `j` of the rest array reports path `[fixed + j, …]`, where `fixed` is the number of slots before the
    rest. Never `[fixed, j, …]`: the nested array is only how the value is held, the client sent a flat list;
  - an optional slot that is `undefined` reports nothing, as a missing slot does today;
  - `expected` texts are the flat tuple's.
  The emitter gets this by walking the SAME tuple node with a different accessor per member (`v[i]`, and
  `v[fixed][j]` with the path index `fixed + j`), not by walking a second, rewritten type. A paired test and a
  fuzz rule compare the lists (Tests, SE4).
- The caller (the static router part) then calls `h(ctx, p[0], p[1], ...p[2])`.
- The same tuple shape anywhere else (a user's data type, a member, a `createX<[A, B?]>()` site) is refused
  (step 7): the user's own values of that type do not compile either.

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
  - Never cast a union to an arm (it throws natively when scriptc picked another arm's layout), and never to a
    merged object type (probe 4, SC2003).
  - **A mion error class in a return union** (`Data | RpcError<'not-found', …>`, also `FatalError`): the arm is
    tested with `instanceof`, like `Date`. `if (v instanceof RpcError) {…}` narrows in TypeScript and is static
    in scriptc, also across the type arguments of the class.
    - The class is recognised the way the return rules already do it: declared by `@mionjs/core`, by name
      (`ts-go-runtypes/pkg/compiler/routerrules/rules.go:160-163`).
    - The type module names the class itself, `import type {RpcError} from '@mionjs/core'`, with its type
      arguments. It is not printed as a structural object: a class instance passed where a structural object
      type is expected is adapted at run time natively (the dynamic tier).
    - The function module imports the class as a value, only for the `instanceof` test. It is the one value
      import a function module may have from a mion package.
    - Inside the test the encoder builds the wire object from the declared data members (`type`,
      `publicMessage`, `id`, `errorData` when set). It never hands the instance on.
    - The `instanceof` arm is tested before the object arms, so an error is never taken for a data object.
    - A class that is not one of mion's own (the error classes, `HeadersSubset`) is refused as data
      (`static-data-class-instance`, step 7), for the same reason: natively an instance cannot be handed to
      code typed with a structural object.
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
- **R6 `as never` is the one way to say "the type says this cannot happen".** `if (typeof v === 'object' && v !==
  null && !Array.isArray(v)) {…; return r0} return v as never`. Natively a reached `as never` throws a catchable
  `TypeError` (S1). Under Node it passes the value on, so validate still refuses it, as in a `both` build.
- **R7 enveloped union decode, no cast to an arm.** `const dec0 = w0[0]; const p0 = w0[1];`, then per index a real
  test of the typed payload, read from the merge facts the wire printer gives:
  - a primitive arm: `typeof p0 === 'string'`, `p0 === null`;
  - the only array arm, the only object arm: `Array.isArray(p0)`, `typeof p0 === 'object' && p0 !== null &&
    !Array.isArray(p0)`. The narrowed value IS the arm's `WP`;
  - an array arm merged with another one: `Array.isArray(p0)`, then a new array of the arm's item type, each item
    narrowed the same way (S3). One copy, accepted;
  - a payload that fails its arm's test: `return p0 as never` (R6). An index no arm has: the existing
    `throw new Error(fuDecErr + dec0)`.
  A sub wrapped key of the `[-1, merged]` arm is decoded the same way.
- **R8 error texts** never read a value that was narrowed away. Read the original accessor through
  `JSON.stringify` (probe 12).
- **R9 bigint.** The static decoder is `typeof x === 'string' ? (reBigWire.test(x) ? BigInt(x) : x as never) :
  x`. There is no number branch in any build: the wire types work removes it from
  `typefunctions/bigint_wire.go:42` (user decision). Proven in `rv2/k2`.
- **R10 no `any`, no `unknown`.** A local the emitter declares gets its real type or none (inference):
  `const res0 = …` needs nothing, `const _r: W_<id>`, `const r0: T_<id>`. No local is ever typed as a tuple with
  an optional or rest slot (S6).
- **R11 the only `as` forms.** `as never` (R6, R9); `as <fixed length arm>` after the length read of a params
  tuple (step 4, "Handler params"); `JSON.parse(s) as WP_<id>` (step 4, "The one parse"). Nothing else. No `as
  unknown as`, no `as T_<id>`.
- **R12 undeclared keys are never listed.** No `for in` and no `Object.keys` over an object with declared keys
  (S5). `for in` over a record with an index signature is fine (S4).

The completeness check is the same as for the earlier typed emit: the strictest type check over the fuzz corpus
finds every arm these rules missed. Each miss is fixed in its arm, with a Go test.

Example, trimmed from the proven sample (`…` = members left out). Type:

```ts
interface User {name: string; email?: string; createdAt: Date; alt: Date | number | string[]; …}
// wire, printed by the wire type work
type W_User = {alt: [0, number] | [1, string[]] | [2, string]; createdAt: string; email?: string; name: string; …};
type WP_User = {alt: [number, number | string[] | string]; createdAt: string; email?: string; name: string; …};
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

After (`--emit-mode static`). The validator and the encoder are the text that was built and run in `app/`; the
decoder is that text with the casts replaced by the narrowing proven in `rv/e2` and `rv2/e3`:

```ts [Eq2V_X.ts]
function ctxFn1(v: T_X) {const a1 = v.alt;if (!Array.isArray(a1)) return false; for (…) {…typeof a1[i1] === 'string'…} return true}
export function __rt_Eq2V_X(v: T_X): boolean {return (typeof v === 'object' && v !== null && typeof v.name === 'string'
  && (v.email === undefined || typeof v.email === 'string') && (v.createdAt instanceof Date && !isNaN(v.createdAt.getTime()))
  && (Number.isFinite(v.alt) || (typeof v.alt === 'object' && v.alt !== null && (ctxFn1(v) || (v.alt instanceof Date && !isNaN(v.alt.getTime()))))) && …)}
```

```ts [A0Qb_X.ts]
import {__rt_Eq2V_AGmxwJE} from './Eq2V_AGmxwJE.ts';
const fuEncErr = '[mion] Can not json encode union: item does not belong to the union';
function ctxFn0(v: T_X): W_Egk9N5A {const u0 = v.alt;if (typeof u0 === 'number' && (Number.isFinite(u0))) return [0,u0];
  if (Array.isArray(u0) && (__rt_Eq2V_AGmxwJE(u0))) return [1,u0]; if (u0 instanceof Date && (!isNaN(u0.getTime()))) return [2,u0.toISOString()]; throw new Error(fuEncErr)}
export function __rt_A0Qb_X(v: T_X): W_X {const _r: W_X={name:v.name,createdAt:v.createdAt.toISOString(),alt:ctxFn0(v),…};if (v.email !== undefined) _r['email']=v.email;return _r;}
```

```ts [Ky89_X.ts]
const fuDecErr = '[mion] Can not json decode union: invalid union index ';
function ctxFn0(v: WP_X): T_Egk9N5A {const w0 = v.alt;if (Array.isArray(w0) && w0.length === 2) {const dec0 = w0[0]; const p0 = w0[1];
  if (dec0 === 0) {if (typeof p0 === 'number') return p0} else if (dec0 === 1) {if (Array.isArray(p0)) return p0}
  else if (dec0 === 2) {if (typeof p0 === 'string') return new Date(p0)}
  else { throw new Error(fuDecErr + dec0) } return p0 as never} else { throw new Error(fuDecErr + JSON.stringify(v.alt)) }}
export function __rt_Ky89_X(v: WP_X): T_X {if (typeof v === 'object' && v !== null && !Array.isArray(v)) {
  const r0: T_X = {name:v.name,createdAt:typeof v.createdAt === 'string' ? new Date(v.createdAt) : v.createdAt,alt:ctxFn0(v),…};
  if (v.email !== undefined) {r0.email = v.email;}return r0;} return v as never}
```

Arm 1 returns `p0` as it is: `string[]` needs no decode, and it is the only array arm, so the narrowed payload is
already `WP_AGmxwJE`. With two array arms it would be rebuilt (R7).

The enveloped arm test in the encoder is `typeof u0 === 'number' && …` where the old text had only
`Number.isFinite(v.alt)`: the result `[0, u0]` needs `u0` to be a `number` for the type. Same answers.

### 6. Shared helpers, pure functions, `utl`

Every `utl.` use in emitted bodies today, and its static form:

| Today | Where | Static |
| --- | --- | --- |
| `utl.getRT('<key>')` | `typefunctions/emitter.go:255`, `json_composite.go:238` | direct import and call (step 2) |
| `utl.getPureFn('<id>')` | `emitter.go:346`, `json_composite.go:274` | direct import of the pure function module's export |
| `utl.usePureFn('<id>')` | `typefunctions/override.go:66` | not emitted: overrides are refused (step 7) |
| `utl.circularError(path)` | `json_composite.go:276` | not emitted: the armed circular guard is refused (step 7) |
| `utl.getClassSerializer`, `utl.csEpoch`, `utl.deserializeClass` | `typefunctions/class_serializer.go:61`, `:137`, `union_flat_layout.go:258` | not emitted: user classes as data are refused, see step 7 |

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
- User pure functions (`registerPureFn`, `registerPureFnFactory`, `packages/run-types/src/runtypes/pureFn.ts:85`,
  `:94`) are written with their SOURCE types too, under one rule: every parameter and the result are annotated,
  and the annotations name only primitives, lib types (`Date`, `RegExp`, `Map`, arrays) and types of the static
  entry. Anything else is a build error (`static-purefn-untyped`, step 7): an `any` or `unknown`, a missing
  annotation, a user type name. Generated code never imports user types, and there is no `any` export.
- Built in pure functions follow the same rule. Their sources hold `any` / `unknown` today
  (`packages/run-types/src/runtypes/pure-fns-utils.ts`, `formats/string/string-formats-pure-fns.ts`,
  `formats/string/credit-card-pure-fns.ts`, `formats/datetime/dateTime-pure-fns.ts`, `circular-pure-fns.ts`).
  This work retypes every one a static module can reach. A Go table lists all 46: "typed", or the static
  diagnostic that refuses the feature needing it (`findCycle`: the circular guard). The table has a
  break-it-once coverage test.

### 7. Things a static build refuses

One diagnostic each. Follow the add-diagnostic checklist (`.agents/skills/add-diagnostic/SKILL.md`): row in a
`codes_*.go` file with Headline, Summary, Fix, Example and NestedExample, emitted through the walker
(`ctx.EmitDiagnosticSlot` / `walker.EmitDiagnostic`), a row in `TestNestedDiagCorpus`, paired tests for both call
shapes. All are `LevelError` (no code is produced for the thing, `ts-go-runtypes/pkg/diagnostics/AGENTS.md`).
Area prefixes are existing ones (`ts-go-runtypes/pkg/diagnostics/catalog.go:267`). All fire only in static mode.

The user's rule: every refusal is a proper error. So this list is complete for this work: a thing a static
function module cannot do has a row here, or it is a TypeScript type error scriptc reports with file, line and
a caret (the two cases are named under the tables). Nothing is skipped quietly and nothing fails at run time.

Types:

| Code | Scope | When | Fix text |
| --- | --- | --- | --- |
| `static-data-untyped` | Graph | a written `any`, `unknown`, `object` or `{}` anywhere in a type that reaches a route or a `createX` site (`any[]`, `Record<string, unknown>`, a member, a whole param). The wire printer's reason "untyped" names the member | give the member a real type |
| `static-data-tuple-layout` | Graph | a tuple with an optional or rest slot, except at the root of a route's params, and except a rest tuple whose slots all have one type (S6). Left out for now (user decision) | use an object, or an array with one item type |
| `static-data-union-overlap` | Graph | a union, a sub wrapped key or a rest params list that needs two different object shapes in one parse payload. The wire printer's reason "overlap" names the two arms | make the members object literals (they travel as one arm), or wrap one in a property |
| `static-data-class-instance` | Graph | a user class anywhere in a type that reaches a route or a `createX` site (a param, a member, an array item, a union arm). Not mion's own classes (`RpcError`, `FatalError`, `HeadersSubset`) and not the built in ones with a wire (`Date`, `URL`, `Map`, `Set`, Temporal). Applied, for the user to confirm | use an interface or an object type for data |
| `static-marker-type-not-printable` | Graph | the data type of an entry cannot be spelled by the type module printer (today it falls back to `unknown`, `resolver/typemodules.go:42-44`). The wire side has its own error for a wire type that cannot be spelled | name the member the printer could not spell |

Features:

| Code | Scope | When | Fix text |
| --- | --- | --- | --- |
| `static-json-prepare-strategy`, `static-json-restore-strategy` | Graph | a `mutate` or `compact` JSON site whose body is not the identity | use the `clone` strategy |
| `static-json-prepare-class-serializer` | Graph | a `registerClassSerializer` call whose handler has `serialize`, or whose handler is not an object literal the build can read | remove `serialize`; the class travels by its data members |
| `static-unknown-keys-strict` | Graph | a `checkUnknowns` validator (`vst`, `vest`) over a type holding an object with declared keys. Left out for now (user decision) | drop the option: the clone decoder already drops undeclared keys |
| `static-marker-circular-guard` | Graph | a site armed with `rejectCircularRefs` whose type can hold a cycle | drop the option in a static build |
| `static-purefn-untyped` | Graph | a pure function a static module reaches whose source is not fully annotated with primitives, lib types or static entry types | annotate it, or keep it out of static builds |
| `static-override-unsupported` | Graph | an `overrideX<T>(pureFn)` site, of any family. A `jsonEncoder` / `jsonDecoder` override is reported under this code ONLY: the wire printer gives its reason and raises nothing | remove the override in a static build |
| `static-marker-wrapper-slot` | Graph | an `InjectTypeFnArgs` slot on a call that is not a `createX` factory or a mion route helper | call the `createX` factory directly |
| `static-marker-reflection` | Graph | a `getRunType` call (the reflection graph needs the run time cache) | read the id with `getRunTypeId`, or build this file without static mode |
| `static-marker-entry-missing` | Root | a demanded entry did not render and would be a `KindMissing` stub | the cause is the diagnostic that dropped it |

- The four type checks run once per type that a static site names, on the type graph, before any function is
  rendered. Three read the wire printer's reason; they do not repeat its rules. The class check reads the kind. A type on no JSON road (a
  validate only site) is checked the same way, so the answer does not depend on which families a site asks for.
- Other emit modes are untouched: there a written `any` / `unknown` is data, as today.
- The examples of these codes only trigger in static mode. `TestDiagExamples_TriggerTheirCode` and
  `TestDiagExamples_TriggerAtDepth` need a per example emit mode; add that field to the example row.
- User classes never reach an emitter in static mode: `static-data-class-instance` stops the build first. So
  no class is printed structurally, no instance is rebuilt, and `csr` entries are never written. A
  `registerClassSerializer` call still gets its own, more exact code.
- Refused by a type error, not by a code of this work. The message is scriptc's (or tsc's) own, with file, line
  and a caret, and it says what is wrong:
  - a validator called with an `any` / `unknown` value, or annotated with the public `ValidateFn<T>` type:
    `error SC0001: Argument of type 'unknown' is not assignable to parameter of type 'T_<id>'.`
  - nothing else. A case found later that fails only at run time, or with a message that does not name the
    cause, gets a diagnostic here.
- The mion preset's rejection of `emitMode: 'static'` is a config error thrown in `options.ts`, not a diagnostic.

### 8. The run-types runtime a static build still imports

After steps 2 to 6 a static tree imports from `@mionjs/run-types` only:

- types: `RTValidationError`, `RTValidationErrorPathSegment`, `JsonSchema`, and the format brands the type
  modules name (`import type * as TF from '@mionjs/run-types/formats'`,
  `ts-go-runtypes/pkg/convert/printdecl.go:148-160`);
- no value at all. The armed circular guard was the only one, and it is refused (step 7).

Fixes:

- New entry `@mionjs/run-types/static` (`packages/run-types/src/static/index.ts`, plus `exports` and `source`
  rows in `packages/run-types/package.json`). It exports types only: the two error types and
  `JsonSchema = string | number | boolean | null | JsonSchema[] | {[key: string]: JsonSchema}` (S9).
- The error types live in `packages/run-types/src/createRTFunctions.ts:79`, `:105`, which imports the tuple code.
  Move them to a leaf file (`src/runtypes/validationErrors.ts`, type only imports) and re-export them from
  `createRTFunctions.ts`. Public API unchanged.
- The import closure of the static entry must be clean under the strictest tsconfig and under the scriptc gate,
  and hold no `any` and no `unknown` keyword: a test type checks an entry file that imports it and walks the
  closure with the TypeScript parser (see Tests). `RTValidationError` and its path segment type are already free
  of both (`createRTFunctions.ts:70-112`).
- Static modules import these names from `@mionjs/run-types/static`, never from the main entry or `/runtime`.
- Known blocker, handed to the packaging part of the general plan (its blocker 7): the `formats` type entry is
  not clean under strict flags (57 errors measured through tsconfig `paths`). With `strict` alone it loads fine.
  The opt in scriptc test below uses `strict` alone and says why.
- Known gap, same owner: `packages/run-types/src/formats/structural.ts` holds `any` / `unknown` words (24 lines
  match). A type module only names brand types from that entry and type imports are erased, so no untyped value
  comes from it. Whether the strict word ban of the native gate should cover that file is the packaging part's
  call; this work only makes sure no printed `T_` text resolves a brand to `any` (a paired test over every format).

### 9. Phasing

Each step lands as its own reviewable change, tests with it.

1. Mode plumbing (step 1), module shape (step 2), call site rewrite (step 3), the refusals (step 7), validate and
   validationErrors families, pure function modules, the static entry (steps 6, 8).
2. prepareForJson clone, restoreFromJson clone, the two string composites, the fixed length params form (needs
   wire types).
3. removeUnknownKeys variants, formatTransform, union key validators, jsonSchema.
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
    `getPureFn`, a tuple export, `try`, or the word `any` or `unknown`.
  - `TestStaticEmit_AsForms`: the only `as` in any fixture's static text is one of the three of R11.
  - `TestStaticEmit_OtherModesUntouched`: render the same fixtures in `code`, `functions`, `both`, `ts` and compare
    with the committed expectations those modes already have. No file changes.
  - One test per rule R1 to R12 on hand built `RunType` graphs: optional member, array element, union with a tag,
    union without a tag (`in` guard), `[-1, merged]` arm with a sub wrapped key, raw object union, enveloped union
    decode (primitive arms, one array arm, two merged array arms, a Map beside a Set, `T | undefined`), fall
    through return, bigint without the number branch, recursive type, two types that depend on each other.
  - `TestStaticEmit_ParamsFixedForm`: optional slots only, a rest slot, both; `TP_` text, restore, validate, and
    the validationErrors paths: a bad rest item `j` reports index `fixed + j`, an `undefined` optional reports
    nothing.
  - `TestStaticRefusals_UserClass`: a user class as a param, a member, an array item and a union arm is
    refused with `static-data-class-instance`; `RpcError`, `FatalError`, `HeadersSubset`, `Date`, `Map`, `Set`
    and `URL` are not.
  - `TestStaticRefusals_OverrideOneCode`: a `jsonEncoder` override in static mode reports
    `static-override-unsupported` once and no other code.
  - `TestStaticRefusals_NoWireModule`: a type with no `w/` module (not data) is refused by the static build even
    when a comment silences its encoder's own error (the code for that belongs to this work).
  - `TestStaticEmit_ErrorClassArm`: a return union with `RpcError`, with `FatalError`, with a data object beside
    it: the `instanceof` test, the value import, the class named in the type module, the wire built from the
    data members.
  - `TestStaticRefusals_EveryReasonHasACode`: every reason the wire printer can give for "no parse form", and
    every row of the step 7 tables, maps to a code. Break one once and watch it fail.
  - `TestStaticEmit_GuardsStay`: every kind of `reflection.MustValidateJson` still has its guard in the static
    restore text (extend `must_validate_json_test.go`).
- `purefunctions`: a built in is written with source types; a fully annotated user one too; a dependency is an
  import; a source with `any`, `unknown`, a missing annotation or a type outside the allowed set is refused; the
  table of the 46 built ins has a row each.
- `entrymodules`: `TestRenderGrouped_StaticModule` (imports, context lines, exports, no tuple), cycle of two
  modules renders.
- `sourcerewrite`: the call replacement in `go` and `edits` mode gives the same text; regenerate the mode parity
  corpus (`cmd/gen-sourcerewrite-fixtures`) with static fixtures.
- `resolver`: `static-sites.json` rows; every function name a row lists has a module, identity ones included,
  and every type id a row names has its `t/` and `w/` module (a route with no params and a `void` return is the
  case to pin); ids and keys are the same as a `both` build of the same source; a mode switch prunes the other
  mode's files (`resolver/generate.go:366`).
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
  3. a document that is not the wire shape is rejected by decode then validate, as in the `both` build (under
     Node `as never` passes the value on, so the verdict is the validator's).
- One paired test asserts the two call shapes give the same type id.

The type check and the ban on `any` / `unknown`, exactly:

- `strictestTypeCheck` (`packages/devtools/test/helpers/typedEmit.ts:42`) over the whole static tree, generated
  modules and rewritten user files. It has `noImplicitAny` through `strict`, `noUncheckedIndexedAccess`,
  `exactOptionalPropertyTypes`, `isolatedDeclarations`, `erasableSyntaxOnly`. Zero errors.
- `staticModuleViolation(name, source)` in the helper parses each generated module (function modules, `pf/`
  modules, `t/` and `w/` type modules) with the TypeScript parser and fails on:
  - an `any` keyword node or an `unknown` keyword node, anywhere. No exception list;
  - a parameter, a local or a return type spelled as a tuple with an optional or rest element;
  - an identifier `utl`, a property named `getRT`, `getPureFn`, `usePureFn` or `fn` call on an import;
  - an export whose initializer is an array literal;
  - a `try` statement;
  - a `for in` or `Object.keys` whose operand's declared type has named keys (R12);
  - an `as` expression that is not one of R11's three. A `JSON.parse` call that is not the direct operand of an
    `as WP_<id>`.
- The case files written by the test helper are user code of a static build: the same keyword ban runs on them.
  The test harness itself (the code that feeds bad values to a typed function under Node) is not part of the
  program and is exempt.
- Both checks also run in the fuzz lane (SE1, SE3).

Cases for the strict rule, each paired (static shape, value shape):

- one per code of step 7: the build fails with that code and names the member, arm or site (a user class as
  data included);
- a type with a written `unknown` member builds in `both` and `ts` mode and fails only in `static`;
- `createValidateFn<User>()` in static mode is a `(v: T) => boolean`: a call with a typed value type checks, a
  call with an `unknown` value is a type error (`@ts-expect-error` in a separate check file, never built).

Other JS tests:

- `packages/devtools/test/compile-cli-static.test.ts`: the project of `compile-cli-ts.test.ts:24-49`. `node
  <outDir>/main.ts` answers like the `both` build; the `ts` build of the same project is byte for byte what it was.
- `packages/run-types`: new vitest project `runtypes-static`, config `vitest.static-emit.config.ts` copied from
  `vitest.ts-emit.config.ts` with `emitMode: 'static'` and its own `genDir`. It runs `test/suites/**` and
  `test/features/**`. A file that needs a refused feature (reflection, `createStandardSchema`, mocking, user
  classes as data, class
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
- The gate, the same everywhere in the native work, for each case of the table: `scriptc coverage --tier
  static-only --fail-on blockers` on a small typed entry exits 0 AND the report has no `in dynamic tier` line.
  `--fail-on dynamic` and `--fail-on dynamic-slots` are not used: they do not prove the rule.
- Then build and run. The entry decodes each document with the `jdCL` function, validates, encodes, and prints.
  Compare with the Node run for valid samples. For each wrong layout document assert a caught `TypeError`.
- The entry file passes the same keyword ban as generated code.
- Guards kept from the experiments, each must behave as measured:
  - no cast of a union to a merged type (probe 4), no in place type change (probe 8), no narrowed away value in
    an error text (probe 12);
  - a reached `as never` throws a `TypeError` and does not abort (S1);
  - a value type with an optional tuple slot is a blocker (S6). When a newer scriptc accepts it, this guard fails
    and the fixed length params form can be looked at again;
  - `for in` over declared keys counts in the dynamic tier (S5). Same note.
- Its tsconfig has `strict` alone, with a comment naming the `formats` blocker of step 8.

## Docs

- `container/website/content/02.runtypes/01.introduction/04.configuration.md`: option row `emitMode` (`:16`), and
  a new section "Static Output" after "Typed Output" (`:98`): plain typed functions, direct imports, the fully
  typed rule (a written `any` / `unknown` is a build error here and data elsewhere), the list of refused types
  and features with their codes (user classes as data included), validators take the type and are not type guards, decode first then validate,
  a wrong layout is a `TypeError` natively and a validation failure under Node.
- `container/website/content/01.rpc/07.devtools/03.cli.md`, existing section "Output Locations" (`:52-58`): the
  `static` row and `static-sites.json`.
- `container/website/content/01.rpc/07.devtools/02.vite.md:146`: the preset does not take `static`.
- The diagnostics catalog page is generated: `pnpm miondevx core codegen all` after the new rows.
- `.agents/docs/architecture.md`, "Request pipeline": one line. Static mode writes no tuple, no code string and no
  registry; the other modes and both wire modes are untouched; gate = the static rules of the `typedemit` lane.
- `typefunctions/AGENTS.md`: a new or changed emit arm must also pass the static strict lane. Keep the file under
  its size limit (compact-agent-docs skill).
- `docs/scriptc-native-compile-plan.md`: blocker 2 (the measured result, typed inputs only, the refused
  strategies), blocker 6 (the gate is `--tier static-only` plus a dynamic tier count of 0; no `unknown` place is
  left in generated code), blocker 1 (params with optional or rest slots use the fixed length form, nothing is
  parsed as `unknown[]`).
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

- **SE1 static shape, no untyped text.** Every static module, type module and wire module of the round passes
  `staticModuleViolation`: no `any`, no `unknown`, no other `as`, no `try`. One hit fails the round.
- **SE2 same verdict.** The static validator answers like the `both` validator on N valid values and their one
  spot corruptions (reuse TE2's values, `typedEmitFuzz.ts:56`). The lane runs under Node, so the harness may hand
  a corrupted value to the typed function.
- **SE3 strict types.** The end of run `tsc` covers the static tree too. Zero errors.
- **SE4 same errors.** The static validationErrors list equals the `both` list on the same values.
- **SE5 same document.** `JSON.stringify` of the static clone encoder result equals the `both` clone document.
- **SE6 same decode.** The static decoder's value re-encodes to the same document (the round trip idea of
  `packages/run-types/test/fuzz/roundtrip/roundtripOracle.ts:5`), and decode of a corrupted document followed by
  validate gives the `both` verdict.
- **SE7 nothing else moved.** The `ts` and `both` builds of the round have the same module names and text with
  and without the static compile in the session.
- **SE8 same text twice.** Compiling the type again in static mode prints the same modules.
- **SE9 refusals are the marked ones.** The generator marks each type a static build must refuse, with the code
  (`static-data-untyped`, `static-data-tuple-layout`, `static-data-union-overlap`, `static-data-class-instance`). The static compile of a
  marked type must fail with exactly that code; an unmarked type must build. Either mismatch fails the round. The
  `both` and `ts` compiles of a marked type must still pass.

Coverage of the input maker:

- Unions first. The lane must draw the mixed union flavour the wire type work adds to the generator (enveloped
  unions with mixed arms, objects sharing a key, untagged object members). Count the rounds that printed an
  enveloped union and the rounds that printed an `in` guard; the run fails when either count is zero.
- Generator support: the marks of the wire type work (`untyped`, `overlap`) plus two here, `tupleLayout` and
  `classInstance`, set where the generator builds the shape. `GenOptions` gets switches to draw each on purpose: a written `any` /
  `unknown` / `object` member at a random depth, a tuple with an optional or rest slot, a user class member, two
  object arms in one envelope. A union of a class and an object literal is marked `classInstance`: that check
  runs first.
- Count the rounds per mark and the rounds with merged array arms. The run fails when any count is zero, so a
  refusal is hit on purpose, not by accident, and never silently skipped.

Negative controls in `packages/run-types/test/fuzz/type/typedEmitFuzz.unit.test.ts`: break each rule on purpose
(a module with `any`, a module with `unknown`, a `p0 as string` cast, a flipped verdict, a wrong union index in
the document, a changed `ts` module, a different second print, a marked type that builds, an unmarked type that
is refused) and watch it fire.

## Shipped differently

- **Sixteen codes, not fifteen.** `static-data-no-wire` was added (approved): a JSON function for a type that is
  not data stops a static build instead of throwing when called.
- **errorData defaults to `undefined`, breaking** (user decision): see the decision above. `AnyRpcError` is the
  catch-all, and a static build leaves an `undefined`, `unknown` or `any` errorData off the wire.
- **`Data | RpcError` is allowed** (approved): the parse form splits per index when merging would mix two objects.
  Two plain object arms stay refused, with a negative test.
- **More overlap refusals.** `Date[] | bigint[]`, optional or rest tuples of several lengths, and two objects sharing
  a non-literal key of different types are refused as `static-data-union-overlap` in the JSON families. The validate
  families also refuse two array or tuple arms they cannot tell apart, like `string[] | number[]`.
- **Key order.** Static `T_` and `W_` text keeps the declared key order: scriptc lays an object out in its type's
  key order. Other modes still sort.
- **Enveloped decode, form B.** Each arm reads `a[1]` into its own local: the earlier form did not
  compile fully static. An unknown index throws naming it, like the other modes; a document that is not an
  envelope throws with `JSON.stringify(a)`.
- **Built-in pure function ids changed.** Their sources lost every `as` cast and pass the strictest flags, and the
  key-count probe reads `Object.prototype` through an `object` local. Same logic, new ids in every mode.
- **Tests.** `compile-cli-static.test.ts` was not written: `packages/devtools/test/static-emit.test.ts` builds with
  `mion compile --emit-mode static` and covers it. `test/suites` is left out of `runtypes-static` (every suite goes
  through a wrapper slot or reflection). Feature files that need a refused feature, and three that assert on the
  runtime registry, are excluded, each with its reason in `packages/run-types/tsconfig.static.json`. The rule tests use resolver sources. "Other modes
  untouched" was checked once by a diff of the four outputs, then by SE7 of the fuzz lane.
- **Fuzz lane.** A fourth round kind (plain marked data, no class) keeps static value runs above zero. SE9 lets a
  marked type report extra static codes besides its mark.
- **S5 no longer reproduces** at scriptc 0.4.17: `for in` over declared keys compiles static. The R12 ban stays.
- A number return type has no `w/` module.
- **One family and prefix for every static code** (user decision). The static-only codes are `FamilyStatic`,
  named `static-<area>-<rest>` (`static-data-untyped`, `static-marker-wrapper-slot`, ...), and the All Diagnostics
  page lists them under "Static builds": they only appear with static mode on, and read as "a type is missing or
  loose for a native build". Each headline says what to change, since the prefix no longer names the subsystem.
- **Always-throw message, every mode.** A code with no slots (like `unknown-keys-object-union`) now throws its own
  headline instead of "Type `X` is not supported here". This changes the `code`, `functions`, `both` and `ts`
  outputs of those functions.
- **Format types import from the main entries.** A type that names a format (`TypeFormat`) imports it from
  `@mionjs/run-types` and `@mionjs/run-types/formats`, not from `/static`: the format brand holds `unknown`, so it
  cannot sit in the strict `/static` closure.
- **`FormatTransformValue` typing.** A readonly array stays readonly, and `Date`, `Map` and `Set` stay as they are,
  so a value of `T` is always a valid input of `createFormatTransformFn<T>()`.

## Found while building

- An override with three codes, a stale `static-sites.json`, the scriptc decode and null arm, an unfilled `{name}`
  slot and a headline with no slot printing "Type ``value`` is not supported here": each fixed with a test.
- Five static typing bugs under the strictest flags (object arm beside arrays and classes, undefined items, unread
  inputs, an undefined root, a helper typed as the root instead of its member), and a remove-unknown-keys helper
  that took the map callback's item as a parameter. Each fixed with a rule test.
- The wire types scriptc test failed every case at scriptc 0.4.17 (a declared `console`, optional tuple values,
  key order). Fixed.
- scriptc limitation, no emitter workaround: an object key named `map` or `filter` holding an array of differently
  shaped objects throws "not representable in the target union" at run time.

## Open questions

Each has a recommended answer. The plan follows the recommendation. What the user already decided is in
"Decisions".

1. **User classes as data** (`static-data-class-instance`). DECIDED by the user: refused in a static build,
   with this error. The checks below stay as the starting point if it is lifted later.
   The user asked why a class cannot simply travel as its data members, like `DataOnly` does. Checked on scriptc
   0.4.17 with the strict gate (probes in `try/q3/`):
   - Returning a class works. An encoder typed with the class itself that copies the data members into a typed
     object literal, nested classes included, is 100% static with no dynamic line (`c3.ts`). It is what the
     encoders already do for mion's error classes.
   - An instance handed to code typed with the data interface runs, but in the dynamic tier (`c1.ts`,
     `%dyn.class.protocol`), so the gate fails. The copy above is the only static way.
   - A param typed with the class cannot take the parsed plain object: `JSON.parse(text) as User` throws
     `expected User at $, got object` (`c2.ts`) and a data object passed as `User` is a compile error, SC2002
     (`c5.ts`). In a JS build such a handler gets a plain object with no methods unless a class serializer is
     registered (`class_serializer.go:121-122`).
   - A param typed with a small `DataOnly`-like mapped type over the class works, 100% static (`c7.ts`). The
     real `DataOnly` from run-types does not: scriptc resolves `DataOnly<User>` to `User` and refuses the call,
     SC0001 (`c6.ts`, `c8.ts`). Cause found: under scriptc `typeof globalThis.URL.prototype` is `any`
     (`u3.ts`), and `DataOnly` keeps that type as it is, so every type matches it. With the `url` row of
     `DataOnlyNativeExtra` set to `never`, `DataOnly<User>` works, 100% static (`c10.ts`).
   - Later, if wanted: allow a class in a return type (encoders copy it), and for a param ask for the data
     form. That needs `DataOnly` to work under scriptc, or the user writes an interface.
2. **Hand off to the static router.** Is `static-sites.json` the right contract, or should the router part read
   the route manifest and derive the names?
   Recommended: write `static-sites.json` now. It is small, and the router part can drop it later.
3. **`mutate`: refuse or silently use the clone body?** Recommended: refuse. Clone drops undeclared keys, so a
   silent swap changes behaviour.
4. **Dropped arguments of a replaced call.** `createValidateFn(makeSample())` no longer calls `makeSample`.
   Recommended: drop them and document it. No diagnostic.
5. **Is `T_<id>` always assignable where the user's code expects its own type?** The rewritten user files are type
   checked in the tests. A branded type may fail there.
   Recommended: fix the printer when a case appears; if it cannot be fixed, report
   `static-marker-type-not-printable` for that type.
6. **Removing the unused factory import.** Recommended: do it in the rewrite. If it proves fragile across import
   styles, leave the import and rely on elision (probe 13), and exclude user files from `noUnusedLocals` in tests.
7. **A validator called with an `any` / `unknown` argument.** The `unknown` input form does not exist in a
   static build (the strict rule). Should `mion compile` itself report such a call, or is the type error of the
   rewritten file enough? Recommended: the type error is enough. It is located and says what is wrong, for
   example `error SC0001: Argument of type 'unknown' is not assignable to parameter of type 'T_AX3a5ai'.` The
   docs show "decode first, then validate".
8. **Two object arms in one parse payload** (`static-data-union-overlap`). Refused now: no typed form is proven.
   Recommended: keep refusing in this todo. A later piece of work may parse them as one merged record and
   rebuild each arm key by key; it needs its own scriptc proof.
9. **The circular guard.** Refused. A value built from JSON cannot hold a cycle, so the request path loses
   nothing. Recommended: keep refusing; a typed walker per type is its own work if a user needs it.
10. **Overrides and user pure functions with user types.** Refused. Recommended: keep refusing here. Lifting it
    needs the rewrite to spell the user's parameter types as `T_<id>`.
11. **Too many params under Node.** The fixed length params form drops what a wrong length means: natively the
    typed parse refuses it, under Node `as never` passes the array on and the static validator reads only the
    declared slots. Recommended: the static validator of a params root also checks the array length, so Node
    answers "invalid" like a `both` build. Pin with a test.

## Out of scope

- The `Int32` mapping.
- The static router files (body parser, calling file) and how they are injected.
- The platform adapter, the running binary, the scriptc CI gate, packaging of `@mionjs/*` for scriptc.
- The `mutate` and `compact` strategies, reflection (`getRunType`), mocking, `createStandardSchema` in a static
  build.
- User classes as data in a static build (refused for now), class instances rebuilt on decode, class serializers.
- Removing `typeof` checks the typed parse already did.
- A validator that takes an `unknown` value, in any form. Exact mion error paths for a wrong layout natively.
- A typed form for: two object arms in one parse payload, `checkUnknowns` over declared keys, the circular
  guard, overrides, user pure functions that name user types, tuples with optional or rest slots as plain data.
- Any escape hatch that lets `any` / `unknown` through a static build.
- Typed bodies in the existing `ts` mode: it stays as it is.
- Sorting union members.

## Done when

- `mion compile --emit-mode static` writes plain named typed functions with direct imports: no tuple, no code
  string, no `utl`, and no `any` or `unknown` keyword in any generated file, with no exception list.
- No generated function takes or returns a runtime-typed value. The only place a value gets its type from outside
  is `JSON.parse(s) as WP_<id>`.
- A written `any` / `unknown` / `object` in a type that reaches a static site, a tuple with an optional or rest
  slot as data, a user class as data, and two object arms in one parse payload each fail the static build with
  their code, and still build in every other mode.
- Every refusal is a proper error: each row of step 7 has its diagnostic, and an override is reported under one
  code only.
- Every family has its row: typed as in the table, or refused with its diagnostic. The coverage test proves it.
- `createX` call sites are replaced by the function in both call shapes and both wire modes; wrapper slots are
  listed in `static-sites.json` or refused.
- The static tree passes the strictest type check and `staticModuleViolation`.
- Every row of the paired case table gives the same verdicts, errors, documents and decoded values as the `both`
  build, unions with envelopes and the `[-1, object]` arm included.
- The `runtypes-static` vitest project is green over the suites, each exclusion has a written reason.
- The `code`, `functions`, `both` and `ts` outputs, type ids and fn hashes are byte for byte unchanged.
- The `typedemit` lane runs SE1 to SE9 with mixed unions and marked refusals, quick budget green on the PR, negative controls in place.
- With `MION_SCRIPTC_BIN` set, every supported case passes `scriptc coverage --tier static-only --fail-on
  blockers` with a dynamic tier count of 0.
- The fifteen diagnostics of step 7 exist, follow the checklist and are in the grid.
- Docs listed above are updated.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
