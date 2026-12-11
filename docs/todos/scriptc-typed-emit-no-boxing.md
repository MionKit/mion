---
type: fix
spec: guidelines
status: ready
created: 2026-12-11
---

# scriptc: generated code statically typed end to end (no `any` / `unknown` boxing)

## Intent

Overall goal: full strict typing and the scriptc native fast path everywhere. Under `mion compile --target scriptc`
the generated code must stay statically typed end to end, so `scriptc build --strict --tier static-only` builds it
with no dynamic fallback (no boxing of values into scriptc's slower runtime-typed objects).

The typed fast path work (PR #725, `fix/scriptc-typed-fast-path`) stopped short of that: only the entry function of
a type is typed. Every nested call (object property, array item, Map / Set member) goes through a loosely typed dep
lookup and boxes its value. The benchmark numbers show it: flat types run at Node speed under scriptc, nested ones
are 3x to 10x slower, and parse is about 10x slower than Node.

This todo covers the **generator** (`ts-go-runtypes/pkg/cachegen/`). Moving every test suite and benchmark shard to
the strict build is separate follow-up work that starts once this lands: without a typed generator, the strict build
fails on generated code, not on the tests.

### Background the implementer needs

- scriptc facts (`/docs/coverage` in the scriptc repo):
  - Code on values typed `any` / `unknown`, or an untyped `JSON.parse` result, compiles into dynamic-tier
    functions: native, but they check types and look up properties at runtime. SC6101 flags hot dynamic functions,
    SC6107 flags function value adaptation (`fn.adapt` thunks).
  - `--strict` turns those performance warnings into build errors; `--tier static-only` keeps every construct with
    no static lowering a build error instead of demoting it to the dynamic tier. `// scriptc-allow <code>` silences
    one site.
  - `JSON.parse(s) as T` is a checked type claim: scriptc reads the JSON straight into the native shape and throws
    a `TypeError` at the conversion when the data contradicts `T`. That is the typed parse primitive.
- Generated typed output: a typed module names each runtype's printed type `T_<id>` and its JSON wire type
  `W_<id>` (`TypeRef` / `WireTypeRef` in `typefunctions/tsmark.go`). TS-only text is bracketed by `tsMark` (`\x02`):
  `JsText` drops it for the JS code slot, `TsText` keeps it for the typed factory. `tsAnn` / `tsAnnIf` add marks
  only when the walker renders typed output.
- Family tags (`familySignatures` in `tsmark.go`): `val`/`vst`/`vuk` validate, `verr`/`vest`/`veuk` validation
  errors, `ruk*` remove unknown keys, `pj`/`pjs`/`cj` prepare for JSON (mutate / clone / compact), `rj`/`rjs`/`cjr`
  restore from JSON, `prs*`/`prm*`/`prc*` parse (clone / mutate / compact), `je*`/`jd*`/`jp*` JSON
  encoder / decoder / parse composites (`CL` clone, `MU` mutate, `CO` compact), `sck` scriptc cast, `fmt` format,
  `jsc` JSON schema, `csr` class serializer. Cache keys are `<fnHash>_<typeId>`; `keyFamily` recovers tag, type id and
  whether the variant is `typedInput`.
- `typedInput` (`constants.TypedInputOption`, letter `I`) is an existing compile option: validators take `T`
  directly (`sigValidateTyped`, `sigErrorsTyped`), wire-side families take `W_<id>` (`sigFromWire`). It is the shape
  every typed path should converge on.
- `target: 'scriptc'` already has compile checks (`marker-scriptc-mutate-strategy`,
  `marker-scriptc-any-or-unknown`) that reject user types forcing scriptc off the fast path. New "cannot be typed"
  cases join that family.

## Direction

The implementer plans the details. Work from general root causes, never suite by suite.

1. **Measure first.** Build every scriptc test suite and benchmark shard with `--target scriptc` +
   `scriptc build --strict --tier static-only` (a local run of `scripts/core/scriptc-suites.mjs` and
   `scripts/website/bench-data/scriptc-bench.mjs` with the flags forced; do not commit the forced flags). Collect
   every diagnostic with its generated-code location, and grep the generated modules for `getRT<(v: unknown`,
   `getRT<(v: any`, `: any`, `: unknown`, `as unknown as`, `scriptc-allow`.
2. **Group by emitter root cause**, with counts, write the groups into this spec, plan one fix per group, then fix
   group by group (own commit + Go test each). Groups already known (at head `3083fd2` of PR #725 the generated
   bench code held about 150 loose dep lookups against about 20 typed ones):
   - **Loose dep lookups.** `KeyLookupType` (`typefunctions/tsmark.go:325`) types the `utl.getRT<…>(key)` lookup a
     parent registers for a child (`registerRTLookup` / `emitDepCall`, `emitter.go:260-299`). It returns the typed
     signature only for `typedInput` keys and `pjs`/`ruk*`/`jeCL`; `(v: unknown) => …` for
     `rjs`/`rj`/`cjr`/`prs*`/`prm*`/`prc*`/`sck`; `(v: any, ...rest: any[]) => …` for everything else.
     `jsonCompositeBody` (`json_composite.go:257`) overrides it again with `any` for void roots and wire-less
     `prepareForJsonClone`. Direction: emit the dep's own typed signature, `(v: T_<id>) => …` on the T side,
     `(v: W_<id>) => T_<id>` on the wire side, `(v: T_<id>, pth?: …, er?: …)` for typed validator deps.
   - **Loose family signatures.** In the `tsmark.go` table `sigToJson`, `sigFromJson`, `sigFormat`,
     `sigEncoderLoose`, `sigDecoderLoose`, `sigJsonSchema`, `sigClassName` type their inner arg `any`, and the
     `loose` rows return `any` and cast `as unknown as` in the factory (`returnCast`). Type each where the value is
     statically known (e.g. prepare `(v: T) => W`, restore `(v: W) => T`).
   - **Unprintable wire types.** A type with no `w/` module (e.g. one holding a `Set` or `Map`) has no `W_<id>`:
     `StripWireTypeRef` (`tsmark.go:81`) degrades the ref to `any` / `unknown`, and `emitTypedWireLooseFallback`
     (`typed_wire.go:64`) binds a `let u: any` local and sets `usedLooseFallback`. Direction: print a wire type for
     every kind that has a JSON form (Set → item array, Map → entry tuples, Date → string, bigint → string, …).
   - **Inner fallbacks to `any` / `unknown`.** `Walker.useLooseInner` (`walker.go:729`) forces a loose inner for
     `pjs` and `ruk*` on unions, index signatures, rest tuples, unsafe optional / non-enumerable names, fixedTuples
     root tuples (and tuples in general for `ruk*`). Branded primitives were partly fixed (`brandValue`,
     `isBrandedPrimitive` in `typed_wire.go`). Direction: narrowed typed locals per union arm, typed records for
     index signatures, typed rest tuples, bracket access for unsafe names, typed root tuple for fixedTuples.
   - **`scriptc-allow SC6101 SC6107` suppressions.** `Walker.Compile` (`walker.go:523`) appends one whenever the
     inner is loose (`useLooseInner`, `usedLooseFallback`, inner arg `any`, or family `prst` / `pruk`);
     `tsannotate.FunctionAllowDynamic` (`cachegen/tsannotate/tsannotate.go`) adds one to dynamic pure-function
     bodies. Both go away once the cases above are typed; anything left is a bug the strict build must show.
   - **Parse starts from `unknown`.** `typedParseBody` in `jsonCompositeBody` (`json_composite.go:288`) already does
     `try{return typed(JSON.parse(s) as W_<id>)}catch(e){if(!(e instanceof TypeError))throw e;return loose(JSON.parse(s))}`
     for clone decoders and parsers, but only when the type has a wire module, and the `prs*` parse families are
     still typed `(v: unknown)`. Direction: the hot path is `JSON.parse(s) as W_<id>` → typed `W_<id> → T_<id>`
     restore → typed validate, for every type. Keep an untyped decode only where the input really is unknown (the
     `TypeError` fallback that reproduces Node's error), out of the hot path.
3. A case that truly cannot be typed becomes a compile error under `--target scriptc` (follow the add-diagnostic
   skill checklist), never a silent `any`.
4. Re-run the step 1 measurement at the end: the generated code is clean and the remaining strict-build failures are
   test / benchmark fixtures only (the follow-up's work).

## Tests

- Go (`go -C ts-go-runtypes test ./pkg/...`): one test per group pinning the typed output (typed dep lookup
  signatures, `W_<id>` for Set / Map holders, typed inner for each former fallback, typed parse body, no
  `scriptc-allow` in any rendered module, the new diagnostic). Existing pins to update: `tsmark_test.go`
  (`TestTsSignature_EveryFamilyHasARow`), `typed_wire_test.go`, `module_disk_strict_test.go`.
- `features/scriptcStrictFastPath` (the one suite already built strict) stays green and grows a nested case per group.
- Typed-emit fuzz lane (`packages/run-types/test/fuzz/type/typedEmitFuzz.unit.test.ts`) clean at a long soak.

## Docs

The scriptc guide page `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing sections
"Native Fast Path" and "Compile Checks": update what runs statically (nested deps, Set / Map wire types, typed parse,
the one dynamic `TypeError` fallback), the "Typed boundaries" row, and any new compile check. "Compiler Limits" if a
limit is lifted or added.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The measured root-cause groups are listed in this spec, each fixed or turned into a compile error.
- Generated code under `--target scriptc` has no `any` / `unknown` parameter, dep signature or result in typed
  paths, and no `scriptc-allow SC6101 SC6107` suppression.
- Go tests pin each group; CI green; typed-emit fuzz lane clean at a long soak.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
