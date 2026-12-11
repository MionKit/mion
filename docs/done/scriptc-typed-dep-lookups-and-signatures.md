---
type: fix
spec: full-plan
status: ready
created: 2026-12-11
---

# scriptc: typed dep lookups and family signatures

## Problem

Under `mion compile --target scriptc` only a type's entry function is typed. A parent fn reaches each child fn
(object property, array item, Map / Set member) through a dep lookup, `const <key> = utl.getRT<FnType>('<key>')!`,
and most of those lookups are typed `(v: any, ...rest: any[]) => …` or `(v: unknown) => …`. Every nested value
passed through one is boxed: scriptc turns it into a slower runtime-typed object and puts the child fn on its
dynamic tier. On top of that, several family signatures type their inner parameter `any` and return `any`, cast
back in the factory with `as unknown as`.

Measured at `72e2319` with `--target scriptc` on all 224 entries of `scripts/core/scriptc-suites.mjs` plus the 17
bench shards of `scripts/website/bench-data/scriptc-bench.mjs` (about 4,100 unique generated modules):

| What | Count |
| --- | --- |
| Loose dep lookups | 1,137 (628 `(v: any, ...rest: any[])`, 509 `(v: unknown)`) against 507 typed |
| `as unknown as` factory casts (`returnCast`) | 1,275 |
| Inner parameter typed `any` | `jsc` 270, `cj` 182, `jeCO` 170, `fmt` 19, `csr` 7 |

`scriptc coverage --explain-dynamic` lists the result: every family's nested fns land on the dynamic tier (suites:
`pjs` 719, `ruk` 628, `rjs` 587, `jsc` 273, `prs` 192, `fmt` 49, among others). The bench shows the cost: flat types
run at Node speed, nested ones 3x to 10x slower.

### Background the implementer needs

- scriptc 0.5.1: a function with a parameter typed `any` or `unknown` lands on the dynamic tier, even
  `function f(v: unknown): T { return v as T }`. `scriptc build --strict --tier static-only` turns that into a build
  error (SC6107 dynamic-tier function, SC6101 hot dynamic function). `// scriptc-allow <code>` silences one line.
- Typed output names a runtype's printed type `T_<id>` (`TypeRef`) and its JSON wire type `W_<id>`
  (`WireTypeRef`), both in `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go`. `tsAnn` / `tsAnnIf` wrap
  TS-only text in `tsMark` (`\x02`) so `JsText` drops it from the JS slot.
- Cache keys are `<fnHash>_<typeId>`; `keyFamily` (`tsmark.go:305`) recovers tag, type id and whether the key is
  a `typedInput` variant (option letter `I`, `constants.TypedInputOption`).
- Family tags: `val`/`vst`/`vuk` validate, `verr`/`vest`/`veuk` validation errors, `ruk*` remove unknown keys,
  `pjs` prepare for JSON (clone), `rjs` restore from JSON (clone), `prs`/`prst`/`pruk` parse (clone), `jeCL` /
  `jdCL` / `jpCL*` JSON encoder / decoder / parse composites (clone), `fmt` format, `jsc` JSON schema, `csr` class
  serializer name. Mutate families (`pj`, `rj`, `prm*`, `*MU*`) are refused under
  `target: 'scriptc'` (`marker-scriptc-mutate-strategy`). Compact families (`cj`, `cjr`, `prc*`, `*CO*`) have no
  compact wire type yet: typing them end to end is separate work, see Out of scope.

## Plan

One commit per step, each with its Go test.

1. **Typed dep lookups.** `KeyLookupType` (`tsmark.go:323-343`) returns the child's own signature for every
   family that has a typed one:
   - T side (`ruk*`, `pjs`, `jeCL`, `fmt`, typed-input validators): `(v: T_<id>) => …`, already right for
     `pjs` / `ruk*` / `jeCL` and typed-input `val`.
   - Wire side (`rjs`, `prs`, `prst`, `pruk`): `(v: W_<id>) => T_<id>` (`sigFromWire`) whenever the key's type has
     a wire type. Today only the `typedInput` variant gets it; the plain variant gets `(v: unknown)`. A plain
     wire-side entry keeps `(v: unknown)` at its own entry only; its nested deps resolve the typed-input
     (`W_<id>`) variant of the child, so the walker emits the child key with the `I` option (`VariantHash` with
     `TypedInputOption`) when the parent is under `target: 'scriptc'`.
   - Typed-input `verr` / `vest` / `veuk`: drop `...rest: any[]`, use `sigErrorsTyped`'s own
     `(v: T_<id>, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[])`. The comment at
     `tsmark.go:323` says `rest` stays untyped "so `pth`/`er` pass as live refs": check that with a strict build
     (arrays are reference values in scriptc too); if scriptc copies them (SC6001 / SC6007), keep the arrays typed
     and report the copy finding, never `any`.
   - Plain unknown-input validators (`val`, `verr`, ...) keep `(v: unknown)`: their contract is untyped input.
     They are not part of the typed path (see Out of scope).
2. **Circular encoder.** The encoder sets `paramType = "any"` when the root has a cycle guard
   (`json_composite.go:321`, `circularSkeletonJS != ""`): a circular root takes `T_<id>` (the cycle guard
   `findCycle` reads it as `T_<id>` too). Leave the `!hasWire` half of that condition and the composite's
   lookup overrides for void roots and wire-less `prepareForJsonClone` (`json_composite.go:262-268`) alone: they
   go with the wire-type work (see Out of scope), and touching them here would collide with it.
3. **Typed family signatures** (`tsmark.go:174-197`):
   - `sigFormat`: inner `T_<id>`, result `T_<id>`, not `loose`.
   - `sigToJson` (only `pj` / `cj` still use it, both out of scope here): leave.
   - `sigFromJson` for `rjs` / `prs*`: the typed body is `sigFromWire`; the plain variant's entry keeps
     `(v: unknown)` and casts once, `v as W_<id>`, into the typed body (one dynamic fn per entry, not per node).
   - `sigEncoderLoose` / `sigDecoderLoose` stay for the out-of-scope mutate and compact rows only.
   - `sigJsonSchema`: `()` params, result the schema document type the `jsc` emitter builds (a `JsonSchemaDoc`
     type in `RTUtils`' typings or a printed literal type); never `any`.
   - `sigClassName`: `(v: T_<id>) => string | null`.
   Once no in-scope row is `loose`, `returnCast` (`tsmark.go:296-303`) and the `loose` field go for the in-scope
   families; the remaining mutate / compact rows keep them until their own work lands.
4. **Re-measure** with the same forced run (strict build forced, not committed) and `--explain-dynamic`: no loose
   lookup and no `as unknown as` left in the in-scope families; record the counts in this spec before moving it
   to `docs/done/`.

## Tests

- `tsmark_test.go`: `TestKeyLookupType` rewritten as a table over every in-scope tag, plain and typed-input:
  expected lookup text, and a guard that no in-scope row contains `any` or `...rest`.
  `TestTsSignature_EveryFamilyHasARow` keeps its coverage; add a test that no in-scope row is `loose`.
- `json_composite_test.go`: a circular encoder takes `v: T_<id>`.
- A module render test (next to `module_disk_strict_test.go`) for a nested object, array, Map and Set of objects
  under `target: 'scriptc'`: every `utl.getRT<…>` in the rendered `pjs`, `rjs`, `ruk`, `fmt`, `jeCL`, `jdCL` and
  typed-input `val` / `verr` modules names `T_<id>` / `W_<id>` and no `any` / `unknown`.
- `packages/run-types/test/features/scriptcStrictFastPath.test.ts` (the suite built with `--strict --tier
  static-only` by `scripts/core/scriptc-suites.mjs`) grows a nested object + array + Map case per in-scope family.
  Whether that suite builds strict depends on how far the rest of the scriptc work has landed: this change must
  add no scriptc error to it (compare the diagnostics before and after; if the suite pins an expected failure
  list, it shrinks).
- Typed-emit fuzz lane (`packages/run-types/test/fuzz/type/typedEmitFuzz.unit.test.ts`) clean at a long soak.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Native Fast Path": say
nested deps stay typed (`T_<id>` / `W_<id>`), and drop anything implying only the entry is typed.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Types with no wire module (`StripWireTypeRef`, the `!hasWire` branches, void-root lookups), inner `any` fallbacks
  (`useLooseInner`, `emitTypedWireLooseFallback`), the wrong-shape JSON error, the compact strategy, and dropping the
  generated `scriptc-allow` comments: each is separate work.
- Plain unknown-input validators: they take `unknown` by contract.
- Hand-written runtime glue in `packages/run-types/src` (its own `scriptc-allow` comments).

## Done when

- Every in-scope family's dep lookups and signatures are typed: no `any` / `unknown` parameter, no
  `...rest: any[]`, no `as unknown as` cast, pinned by Go tests.
- The re-measured counts are recorded in this spec.
- `scriptcStrictFastPath` has the new nested cases and no new scriptc error; CI green; typed-emit fuzz lane clean at a
  long soak.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## What shipped

- Step 1 as planned, with two changes. Plain unknown-input validators (`val`, `vst`, `vuk`) look up
  `(v: unknown) => v is T_<id>`, their own contract. The error collectors (`verr`, `vest`, `veuk`) look up
  `(v: unknown, ...rest: any[])` plain and `(v: T_<id>, ...rest: any[])` typed-input (deviation): a child scriptc
  cannot lower natively (a format member such as `TF.Email`, an override) runs behind a checked wrapper that copies
  typed `pth` / `er`, so the child's errors never reached the caller. The typed-validation bench's `nested_order` and
  the native `overrides` suite caught it. The mutate and compact rows keep the old text.
- Step 1, wire side, NOT shipped (deviation, approved): the plain `rjs` / `prs` / `prst` / `pruk` entries are also
  the decoders' wrong-shape fallback. Typing their nested deps would make a nested wrong shape throw scriptc's
  `TypeError` inside the fallback instead of the validation error. Their nested deps keep `(v: unknown)` until the
  wrong-shape JSON todo removes that fallback; that todo now carries this step (InnerPrefix taken from the `I`
  variant when the root has a wire type) and its test.
- Step 2 NOT shipped (deviation): a circular clone encoder keeps `v: any`. Its cycle guard compares object
  identity, and a scriptc conversion into a typed root copies the object, so the native `CircularGuard` suite missed
  cycles through a Map or Set.
- Step 3: `fmt` uses the same-type signature (not loose); a format write-back reads the member as a plain string and
  casts back to its branded type (`v.a = ((v.a as string).toLowerCase()) as T_<id>`; scriptc 0.5.1 has no lowering
  for string methods on a brand carrying a tuple param) and a loop element is asserted non-null (`v[i]!`). `jsc` is
  `() => JsonSchemaDoc`, with `JsonSchemaDoc` exported from `@mionjs/run-types/runtime` and its inner fn taking
  `_v?: undefined` (the walker's arg slot) and returning `any`: scriptc throws building the schema literal as the
  recursive `JsonSchemaDoc` union, so the factory casts the body (native `jsonSchemaUnionWire`). `csr` is `(v:
  T_<id>) => string | null`. The `sigFromJson` change for `rjs` / `prs*` waits with the wire-side step above. A
  `fmt` body that reaches a readonly property, array or tuple keeps `v: any`: it writes members back in place, which
  TS refuses there.
- Strict suite: the new nested case covers typed-input validate, prepareForJson, the encoder, removeUnknownKeys and
  format. Left out, each still dynamic for a reason outside this change: typed-input validation errors (they call
  the untyped `getPureFn` error helper), removeUnknownKeys and the decoders over a Map (the `useLooseInner` path and
  the loose decode fallback), the JSON schema fn (the hand-written `createJsonSchemaFn` glue copies its injected
  args, SC6001). The strict pin stays at `main`'s `{SC6101: 2, SC6107: 29}`. Its array member uses
  `TF.String<{transform: {lowercase: true; trim: true}}>`, not `TF.Lowercase`: a `mockSamples` tuple in an array
  item's brand breaks `.length` on the array property (SC2020, a scriptc bug, pre-existing in typed-input
  validators). This one, the silent array copy behind the error collector deviation and the `jsc` union throw are
  filed with repros as one scriptc todo; the first two are also listed under the docs page's Compiler Limits.
  removeUnknownKeys over that member first ran loose: the walker's reachability check descended into the format's
  brand params (its `never` brand name) and took them for a `never` value. It now skips a primitive format's type
  metadata.

The long typed-emit soak (10 min, 526 types) was not clean: 56 `tsc` errors in generated bodies over 11 type seeds.
The same seeds give the same 56 on `main`, so none come from this change; they are filed as their own todo.

Re-measured at the branch head with `mion compile --target scriptc --emit-mode ts` over the whole
`packages/run-types` program (5,426 generated modules), counted by the child family a lookup names. Taken before
the error collector and circular encoder changes above, which put `...rest: any[]` back on `verr*` lookups and
`v: any` back on circular encoders:

| What | Before | After |
| --- | --- | --- |
| `(v: any, ...)` lookups of in-scope families (`val*`, `verr*`, `fmt`) | 500 | 0 |
| `(v: unknown)` lookups of plain unknown-input validators (by contract) | 0 | 498 |
| `(v: any, ...)` lookups of `pjs` (the composite's wire-less override, out of scope) | 65 | 65 |
| `(v: unknown)` lookups of plain `rjs` / `prs*` (wrong-shape fallback, deferred) | 432 | 432 |
| `as unknown as` casts in `fmt` | 33 | 1 (an override redirect through `usePureFn`) |
| `as unknown as` casts, all families | 1,645 | 1,613 |

The casts left belong to out-of-scope paths: `useLooseInner` bodies (`pjs`, `ruk*`, typed-input `rjs` / `prs*`),
the loose `sigFromJson` rows, the compact and mutate rows, and override redirects.

This is not the step 4 run (forced strict build over the 224 entries plus bench shards, `--explain-dynamic`). The
table counts the typed text that decides the tier (lookup types and casts) over a larger corpus instead. The
per-family dynamic-tier counts were not re-taken; the strict suite pin above is the dynamic-tier check that did run.
