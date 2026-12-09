---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# scriptc step 3: JSON serialization suites run native, with typed parse and stringify

## Problem

RunTypes must work when compiled by scriptc (TypeScript to a native binary). Every existing suite runs in node
and as a scriptc binary and passes the same tests.

The validation suites already run in `pnpm miondevx core scriptc-suites`, with the two skip flags (`no-compile`:
left out of the build, `no-run`: built but skipped at run time) and `--recheck-flags` in place.

This step covers the JSON families: prepare for JSON, restore from JSON, the encoders and the decoders. Two things
are specific to them:

1. scriptc reads and writes JSON much faster when the type is known. The encoder and decoder must use that:
   `JSON.stringify(v)` on a typed value and `JSON.parse(s) as W`.
2. In scriptc, `JSON.parse(s) as W` checks the shape and throws on the first mismatch. In node it checks nothing.
   Errors must stay the same in both, so a wrong shape falls back to the plain parse.

Rules agreed with the user: one generator for every emit mode, typed parameters and return types are enough,
bodies get types only where a transform needs them, and a case is flagged only when scriptc lacks the feature.

### Measured (scriptc 0.5.0 / 0.5.1, Linux x64, 2026-12-06 / 2026-12-08)

Time per call, a small object with a nested object:

| | node | scriptc |
| --- | --- | --- |
| `JSON.stringify(v)`, `v` typed | 339 ns | 85 ns |
| `JSON.stringify(v)`, `v: any` | 345 ns | 1277 ns |
| `JSON.parse(s) as T` | 1133 ns | 221 ns |
| `JSON.parse(s)` | 1231 ns | 362 ns |
| prepare, `any` parameter | 40 ns | 524 ns |
| prepare, typed parameter and return | 4 ns | 10 ns |

Behavior, each from a small program run in node and scriptc:

- `JSON.parse(s) as W` throws `TypeError` with a path (`expected number at $.id, got string`) for a wrong kind, a
  missing required member, a wrong array item or an unknown union tag. Broken JSON throws `SyntaxError` as in
  node. Extra keys are kept. Key order follows the value, as in node.
- After a typed parse, writing a member with another type in place throws:
  `v.when = new Date(v.when)` gives `expected string at $.when, got Date`. The same write on a plain-parsed value
  works.
- Using a union wire type for in-place mutate (`{ id: number; when: string | Date }`, then casting `v as Target`)
  emits `SC6001` in scriptc 0.5.1 and copies the object anyway on layout conversion. Single-pass clone
  (`const r: Target = { id: v.id, when: new Date(v.when) }; if (v.opt !== undefined) r.opt = v.opt;`) builds with
  zero warnings and allocates once directly in the target layout.
- Building a NEW object from the typed-parsed value works, also through `any`:
  `const r0: any = {}; r0.id = v.id; r0.when = new Date(v.when)`.
- `const _r: any = {id: v.id}; _r.email = v.email` is a BUILD error when `v` is typed. With the local typed as
  the result type (`const _r: W = {…}; if (…) _r.email = v.email`) it builds and runs.
- Typed parse with a `catch (TypeError)` fallback to the plain parse, then a restore that builds new objects:
  same output as node for valid data, a wrong shape, a non-object and broken JSON.
- A function whose return type is `T` throws in scriptc when the value does not fit `T`. Node returns the bad value.
- A decoder body with a plain-parse fallback on `TypeError` works: called directly, a wrong shape is parsed
  untyped, restored, and `getValidationErrors` then gives the full list, same as node. But `createJsonDecoderFn<T>()`
  hands it out as `(s: string) => T`, and scriptc checks the value when it leaves as `T`: a wrong shape throws
  there, before validation can run.

### Where the code is today (`tf/` = `ts-go-runtypes/pkg/cachegen/typefunctions/`)

- Encoder and decoder bodies: `tf/json_composite.go` `jsonCompositeBody` (:226). Encoders :258 (clone), :260
  (mutate), :263 (compact): `return JSON.stringify(<prepare>(v));`. Decoders :278, :280, :283:
  `return <restore>(JSON.parse(s));`.
- Strategy: `packages/run-types/src/createRTFunctions.ts:168` (`'clone' | 'mutate' | 'compact'`, default clone),
  read at build time in `ts-go-runtypes/pkg/compiler/resolver/scan.go:1017`.
- Signatures: `tf/tsmark.go:102-105`. Prepare returns `unknown`, restore takes `unknown`, both bodies are `any`.
- Prepare, clone: `tf/json_prepare_clone.go`. Object with optional members `buildSafeObjectClone` (:385): literal
  at :408, then `_r['x']=…` at :427-433. Index signatures :301-375 and :698-704, merged union object :844-848.
- Prepare, mutate: `tf/json_prepare.go`, everything in place (bigint :65, Map / Set :561-567, tuples :374-409,
  dependency call :576).
- Prepare, compact: `tf/json_compact.go:218-247` returns an array literal; index signatures reuse the clone code.
- Restore, mutate: `tf/json_restore.go`, everything in place (Date :86, bigint through `tf/bigint_wire.go:39`,
  Map / Set :376-380, dependency call :386).
- Restore, clone: `tf/json_restore_clone.go` `emitObjectRebuildFromJson` (:99-134) builds `const rN = {}`, but
  line :126 first runs the child restore IN PLACE on the input (`v.address = fn(v.address); rN.address =
  v.address`). Every non-object kind delegates to the mutate emitter (:72).
- Restore, compact: `tf/json_compact_restore.go:151-213`, writes slots in place (:187-192), then builds the object.
- Wire forms per kind (Date, bigint, Map, Set, tuples, unions, absent marker, classes): the encoders are the source
  of truth. The JSON Schema renderer already reads them through `WireHooks`
  (`ts-go-runtypes/pkg/schemadoc/render.go:74`).
- No printer writes the JSON form of a type as TypeScript today. The only type printer is the value one:
  `ts-go-runtypes/pkg/convert/printdecl.go:513` with flags from `convert/print.go:67-82`.

## Plan

### 1. A named JSON type per type id

- New print mode in `ts-go-runtypes/pkg/convert/print.go`: a flag beside `flagsDataOnly` (:81), checked inside
  the same arms (`print.go:859-915`, `printtype.go:252-320`). It prints what the clone encoder writes: Date,
  Temporal and URL as `string`, bigint as `string`, Map as an array of pairs, Set as an array, tuples per the
  `fixedTuples` setting, unions per their wire layout.
- Reuse the encoders' own decisions (`WireHooks`), never a second copy of the rules.
- Module `<genDir>/types/w/<typeId>.ts` exporting `W_<typeId>`, added next to the value modules in
  `ts-go-runtypes/pkg/compiler/resolver/typemodules.go` (`addTypeModules` :12). When the JSON form equals the
  value form, `W_<id>` is an alias of `T_<id>`.
- A type whose JSON form cannot be printed gets no `W_` module, and its functions keep today's loose types.
- Scope: the clone strategy. Compact and mutate keep today's types in this step.

### 2. Prepare (clone)

- `sigToJsonClone` (`tf/tsmark.go`): the clone prepare takes `T_<id>` and returns `W_<id>` when one exists.
- Fixed-shape object transforms build the wire object in a single pass with no intermediate object copies: an object
  literal for all required members typed as `W_<id>`, then optional members assigned onto that same local
  (`tf/json_prepare_clone.go`). Index-signature and merged-union builders omit the `W_<id>` local annotation (scriptc
  rejects dynamic keyed writes beside named fields).
- `tsannotate.variableAnnotation` (`ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go`) leaves locals the emitter
  already typed untouched.

### 3. Restore (clone and compact) builds once, typed, without writing into its input

- `tf/json_restore_clone.go`: build the target object in a single pass, typed as `T_<id>` for plain fixed-shape
  objects (skipping the local annotation for index signatures, readonly optional/non-enumerable props, format
  annotations, `TypeMeta`, and non-public visibility), never mutating the input object and never creating intermediate
  objects per property. Same non-mutating rule for `tf/json_compact_restore.go`.
- Kinds that change the kind of a member (Date, bigint, Map, Set, tuple slots) write into the new object too.
- This changes generated code in every emit mode. Decode non-mutation is tested across clone and compact strategies in
  `packages/run-types/test/features/jsonRestoreNoMutation.test.ts`.

### 4. Encoder and decoder use the typed JSON calls

- Encoder (`tf/json_composite.go:258`): with a typed prepare result (`W_<id>`), `JSON.stringify` is the typed
  call. Nothing else changes.
- Decoder (`tf/json_composite.go:278`):

  ```ts
  let w: unknown;
  try { w = JSON.parse(s) as W_id; }
  catch (e) { if (!(e instanceof TypeError)) throw e; w = JSON.parse(s); }
  return restore(w);
  ```

  In node the first line is the plain parse and never throws `TypeError`, so nothing changes there. In scriptc the
  fallback keeps a wrong shape readable inside the body; it still throws when returned as `T` (see Plan 6). The
  fallback is there so `createJsonParseFn` can reuse this pattern cleanly.
- **Mutate strategy in scriptc**: `clone` is the native fast-path strategy. Do NOT add union wire types for
  `mutate` (scriptc 0.5.1 warns `SC6001` and copies the object on layout conversion anyway). Mutate decoders keep
  plain `JSON.parse(s)` and untyped bodies; if any mutate case still fails in scriptc due to in-place type change,
  flag it `no-run` (scriptc requires `clone` for typed wire-to-JS transforms).
- Compact decoders keep the plain parse in this step.

### 5. Suites through the lane

Same loop and same order of preference as for validation (fix the emitter or runtime, else fix test code, else
flag, never change an expected result). A flag is `no-run` when the case builds, `no-compile` only when it does
not. Order, `packages/run-types/test/suites/serialization/`:

`Atomic` (22 cases), `Arrays` (10), `Objects` (19), `Records` (8), `Tuples` (7), `CircularRefs` (7), `Unions`
(25), then `DateTime`, `Iterables`, `UtilityTypes`, `TemplateLiterals`, `Functions`, `ExtraParams`, `Others`,
`LargeObjects`, `Realworld`, `CircularGuard`, and the two standalone files `OptionalUnionEncoding.test.ts` and
`RecordUnionEncoding.test.ts`.

Each case runs the encoder and decoder pairs (mutate / clone on both sides, compact with compact) and the schema
form. Read `test/suites/serialization/AGENTS.md` first: every thunk is self-contained.

Known to need care: class instances (`Object.create(proto)` is refused, see `tf/class_serializer.go:127-136` and
`deserializeClass` in `packages/run-types/src/runtypes/rtUtils.ts`), symbols, and a `bigint` passed straight to
`JSON.stringify` (throws in both).

### 6. A wrong shape: the one place node and the binary differ

What the decoder promises today (pinned by `packages/run-types/test/features/jsonDecodeBadContent.test.ts:1-4`
and `jsonDecodeWireForm.test.ts:1-3`):

- It only turns the wire form back into JS values (a string back into a `Date`, and so on). It does not validate
  and returns no error value.
- A wrong shape is left as it is, for `getValidationErrors` / `validate` to refuse afterwards.
- Bad content may throw (`new URL`, `Temporal.X.from`, a tuple not in its wire form) or give a value validate
  refuses. No try / catch, on purpose: it is the hot path.

In a scriptc binary a wrong shape cannot be returned as `T`: the decoder throws `TypeError` with a path
(`expected number at $.id, got string`). A throw on bad input is already part of the promise above, so this is
accepted (decided with the user). The decoder does not call validation, and its return type stays `T`.

Cases that decode a wrong shape and then expect validation errors are flagged `no-run`, reason: "scriptc throws on
a wrong shape at decode". A function that parses and validates in one step (like zod's `parse`) will close this
gap later; it is not part of this work.

## Tests

- Go: `TestPrinters_EveryKindHasAnArm` + `TestWireTypeModulePrinter_EveryKind` + `TestWireTypeModulePrinter_EnvelopedUnion`
  (JSON wire print mode across all kinds and enveloped unions), `TestTypedEmit_OneTypeModulePerID` (`W_<id> = T_<id>` alias
  vs transformed wire shape), `TestTypedEmit_UnprintableWireFallback`, `tsannotate_test.go`, and non-mutating clone/compact
  restore tests.
- JS: `packages/run-types/test/features/jsonRestoreNoMutation.test.ts` (clone and compact decode leave input untouched).
  Typed output type-checks under the strictest tsconfig (`packages/devtools/test/compile-cli-ts.test.ts`).
- Decoder in the binary (`packages/run-types/test/suites/parse/JsonParse.test.ts`): valid data matches node; a wrong shape
  throws `TypeError` in scriptc; broken JSON throws `SyntaxError` in both.
- Strip parity stays green: typed mode minus types equals the `both` output.
- `pnpm test`, `pnpm run lint`, `pnpm run format` green.

## Docs

`container/website/content/02.runtypes/01.introduction/04.configuration.md`, existing section "Typed Output": the
`w/` type modules (one sentence and one sample line), and that a native build parses and writes JSON with the
type known. "Native Build Limits" updated for the serialization suites.

## Fuzzing

Shipped: extended the typed-emit fuzz lane (`packages/run-types/test/fuzz/type/typedEmitFuzz.ts`) with oracle `TE4`
(typed clone encoder then typed clone decoder equals the `both` pair on random types and mock values).

## Out of scope

- Typed parse for the mutate and compact strategies.
- Binary formats.
- Format, cloning and mocking suites, `test/features`.

## Done when

- `W_<id>` modules exist for every type the clone encoder can describe, built from the encoders' own rules.
- Clone and compact restore never write into their input, in every emit mode, with a test.
- Typed-mode clone encoders and decoders use the typed JSON calls.
- Every serialization suite is in the lane and green in node and in the binary, with `no-compile`/`no-run` flags only for
  scriptc 0.5.1 limits (optional tuple elements, `Set<void>`, `URL`, `Temporal`, `Object.defineProperty`, index-signature
  crashes, nominal class checks, `Int8Array`, mutate/compact nested `Map`/`Set` ownership, and wrong-shape `TypeError`).
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
