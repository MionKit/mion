---
type: chore
spec: guidelines
status: blocked
created: 2026-12-04
---

# One JSON encode / decode generator for every build mode

**Needs first:** the static output hardening work, merged. Its static suites (each suite category run in static
mode against the normal build) are this work's safety net.

Paths: `TF/` means `ts-go-runtypes/pkg/cachegen/typefunctions/`.

## Intent

A static build (`emitMode: 'static'`) writes plain, fully typed functions that scriptc compiles ahead of time.
For validation it does that the right way: the same emitter writes the same logic in every mode, and static mode
only prints types on top (signature, hoisted helper parameters, a few locals), plus a narrowing test where
TypeScript needs one (`TF/validate.go:723-766`).

JSON encode / decode does not. Static mode swaps in a second generator:

| Family | Normal emitter | Static-only emitter |
|---|---|---|
| prepareForJsonClone (`pjs`) | `TF/json_prepare_clone.go` | `TF/json_prepare_static.go` |
| restoreFromJsonClone (`rjs`) | `TF/json_restore_clone.go` (delegates non-object kinds to `TF/json_restore.go`) | `TF/json_restore_static.go` |
| jsonEncoder / jsonDecoder, clone (`jeCL` / `jdCL`) | `TF/json_composite.go` | `TF/json_composite_static.go` |

The swap happens at `TF/json_prepare_clone.go:67`, `TF/json_restore_clone.go:61` and `TF/json_composite.go:146`.
About 1,250 lines of logic exist twice, and they drift: the hardening work found encode / decode bugs only in the
static copy (bigint literal unions, split index signatures, `p0` capture).

The rule (user decision): **encode / decode works like validation. One logic for every build mode; static mode
only adds the types.** The static-only emitters are deleted.

## Why the normal code cannot just take types today

`emitMode: 'ts'` already prints types on the normal code, but only on the outer signature: every inner function is
`(v: any): any` (`TF/tsmark.go:94-103`). scriptc runs `any` code on its slow dynamic path, and the native build's
gate allows none. The normal bodies cannot be typed as they are, because of three patterns:

1. **A value changes type in place.** `v = typeof v === 'string' ? new Date(v) : v` (`TF/json_restore.go:86`, URL
   at :367, Map / Set at :338 / :345, bigint at `TF/bigint_wire.go:42`; encoder side `v = v.toString()` at
   `TF/json_prepare.go:65`). One variable holds the JSON form, then the app form: not typable without `any`.
2. **Objects built empty, then filled.** `const r0 = {}; r0.a = ...; v = r0;` (`TF/json_restore_clone.go:117-148`,
   `TF/json_prepare_clone.go:323`, :645, :791). A required member is missing at creation: a strict type error.
3. **Unions decoded by index with no narrowing.** `let d; if (Array.isArray(v) ...) {d = v[0]; v = v[1];}` then
   `if (d === N) {...}` (`TF/union_flat.go:335-355`, merged sub-unions :394-400). Nothing tells TypeScript which
   member `v` is in an arm.

The static emitters already solved each one (a typed object literal `const r: T = {...}` at
`TF/json_restore_static.go:190`, `{i, v}` read into a local and narrowed at :415-430). That logic becomes the one
logic, written so it is typable in every mode.

## Direction

### 1. One wire format: objects, in every mode

scriptc's fast JSON parse reads no tuples, so the forms static builds send today become the only forms written:

| Where | Today (normal builds) | Every build after |
|---|---|---|
| Union envelope | `[index, value]` (`TF/union_flat.go:119`, :157; `TF/json_prepare_clone.go:687`, :741) | `{"i": "index", "v": value}` |
| Map entry | `[key, value]` (`TF/json_prepare.go:541`; `TF/json_prepare_clone.go:888`) | `{"k": key, "v": value}` |
| Route params | array (client `packages/rpc-client/src/lib/serializer.ts:66-96`) | object keyed by position, rest param as one array (the static form, `TF/json_prepare_static.go:223-272`) |

- Applies to the clone and mutate strategies (mutate shares the union code in `TF/union_flat.go`). The compact
  strategy keeps its own positional layout: it is an opt-in size format and static builds refuse it.
- Readers in normal builds keep accepting the tuple forms forever (user decision): the union decode already reads
  both (`TF/union_flat.go:350-353`), map entries too (`staticMapEntriesAsPairs`, `TF/json_restore.go:290-296`),
  the router reads both params forms (`packages/rpc-router/src/dispatch.ts:297-349`). Fix the one reader that does
  not: merged sub-unions (`TF/union_flat.go:394-400`) read tuples only.
- Static readers read the object forms only, as today: the typed parse target (`WP_`) is the object form; the
  static server's tuple fallback for params is the generated static router work's concern.
- The JSON schema of a union (`TF/json_schema_doc.go:33-46`, `packages/run-types/src/standard/jsonSchemaDoc.ts`)
  describes the object envelope.
- A wire format change: a server and client must both read the object forms. Mark it as breaking for mixed
  versions in the commit and the changelog.
- Land this first, on its own commits, with the normal tests updated, before any emitter rewrite: then the rewrite
  is checked against an unchanged wire.

### 2. Rewrite the clone encoder and decoder into a typable form

In `TF/json_prepare_clone.go`, `TF/json_restore_clone.go`, the parts of `TF/json_restore.go`, `TF/union_flat.go`
and `TF/bigint_wire.go` they reach, and `TF/json_composite.go`:

- Return a new value; never rebind the parameter to a value of another type. `return typeof v === 'string' ?
  new Date(v) : v`, not `v = ...`.
- Write an object whole: a literal with every required member, then optional members set when present.
- Pick a union member with a test TypeScript narrows by: `typeof`, `instanceof`, `Array.isArray`, a literal tag,
  a key only that member declares, a literal value (`v === 2n`). The decoder reads `{i, v}` into a local and
  switches on `i`.
- Loops and keyed reads go through locals whose type the emitter can name (the walker's existing
  `ctx.SetLocalType`, `staticCtxParam`, `staticValueCtxFn` in `TF/walker.go:800-866`, `TF/emitter.go:199-238`).
- The same JavaScript is emitted in every mode. Speed matters on the Node path: prefer forms that allocate no
  more than today (clone already builds new objects; restore clone builds `{}` then fills, so a literal is no
  worse).

The mutate strategy (`pj` / `rj`) changes values in place by design: it stays as it is beyond the shared code it
uses (union read / write, bigint and date helpers), and static builds keep refusing it.

### 3. Static mode = the same code plus types

- Static mode prints types through the walker's existing hooks: the signature (`TF/static_sig.go`), hoisted
  helper parameters, the locals the emitter names, the object literal's type (`T_`), the wire / parse types
  (`W_`, `WP_`, `TP_` from `TF/wire_type.go`).
- A static-only branch is allowed only where validation has one: a narrowing test TypeScript needs, a refusal
  (`TF/static_data.go`, the refusal table in `TF/static_sig.go:52-66`), the params root form. Never a second
  copy of the logic.
- Delete `TF/json_prepare_static.go`, `TF/json_restore_static.go`, `TF/json_composite_static.go` and the
  static-only paths that call them. No trace (AGENTS rule).
- `emitMode: 'ts'` and `'both'` keep printing byte-identical JavaScript (`TF/tsmark.go`); whether `ts` mode also
  types inner locals now is the implementer's call, stated in the PR.
- The disk cache format version is bumped.

### 4. Proof that the logic is one

- For every type the suites and the typed emit fuzz reach: the static function's body, with its type annotations
  stripped, is the same JavaScript as the normal build's body for that function. The implementer picks the
  comparison (e.g. a TypeScript printer pass that drops types on both sides); module wrapping and import lines are
  outside it.
- The static suites from the hardening work turn on their encode / decode checks for every category (that work
  left them on for atomic through unions only).
- The typed emit fuzz rules SE5 / SE6 (`packages/run-types/test/fuzz/type/typedEmitStatic.ts`) and
  `packages/devtools/test/static-emit.test.ts` compare documents directly: the `tupleWire` normaliser
  (`packages/devtools/test/helpers/staticEmit.ts:123`) is no longer needed and goes.
- The opt-in scriptc test (`packages/devtools/test/static-emit-scriptc.test.ts`) still passes with
  `scriptc coverage --tier static-only` clean on the generated encode / decode.

### 5. Speed

- `pnpm miondevx bench serialization` (clone, mutate, compact rows, `scripts/website/bench-data/gen-serialization.mjs`)
  before the work and after it, same machine, numbers in the PR.
- Any clone or mutate row slower beyond run-to-run noise: report it to the user with the numbers before merging.

### Tests that change

The tuple wire form is pinned in: `TF/union_flat_test.go`, `TF/wire_type_test.go`, `TF/union_flat_layout_test.go`,
`TF/json_compat_test.go`, `TF/cross_family_deps_test.go`, `TF/noop_types_test.go`,
`pkg/compiler/entrymodules/typed_test.go`, `pkg/cachegen/jsonsize/jsonsize_test.go`,
`pkg/compiler/resolver/static_emit_test.go` (params twin tests); JS:
`packages/run-types/test/features/unionDecodeAgree.test.ts`, `jsonSchemaOutput.proto.test.ts`,
`packages/run-types/test/fuzz/value/crossWireOracle.unit.test.ts`, `packages/devtools/test/union.test.ts`,
`wire-types.test.ts`, `helpers/wireCases.ts`, `packages/rpc-client/test/lib/clientResponse.spec.ts`,
`errorDispatch.spec.ts`, `packages/rpc-router/test/dispatch.spec.ts`, `packages/core/test/runtypes/mionAdapter.spec.ts`.
Each keeps a case proving the tuple form is still read.

### Out of scope

- Static support for the mutate and compact strategies and class serializers: they stay refused.
- The compact wire layout.
- A binary format.

The implementer plans the details: the commit order inside the steps above, the strip-and-compare tool, how the
hoisted helpers name their locals' types.

## Docs

- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, existing sections "What the JSON Looks
  Like" and "Union Encoding": one object form in every build; tuples still read.
- `container/website/content/02.runtypes/01.introduction/04.configuration.md`, existing section "Static Output on
  the Wire": the forms are no longer static-only; drop the comparison with other builds.
- `container/website/content/02.runtypes/02.guide/08.json-schemas.md`, existing section "Unions in the Generated
  Schema": the object envelope.
- `container/website/content/01.rpc/02.server/05.error-handling.md`, existing section "Error Response Format": the
  union example.
- `container/website/content/01.rpc/02.server/07.json-round-trip.md`, existing section "Parser Strategies": if a
  strategy's wire form is described.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- One clone encoder and one clone decoder emitter (and one composite); the static-only encode / decode files are
  gone, with no trace.
- Every build writes the object forms; normal-build readers still read the tuple forms (tests for both).
- Static function bodies with types stripped equal the normal build's bodies, for every suite and fuzz type.
- The normal suites, the static suites (encode / decode checks on for every category) and the fuzz lanes are green.
- The opt-in scriptc test passes, static-only coverage clean.
- Serialization benchmark numbers, before and after, in the PR; any slowdown reported to the user before merge.
- Marked as a wire format change for mixed client / server versions.
- `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
