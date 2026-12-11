---
type: fix
spec: full-plan
status: done
created: 2026-12-11
---

# scriptc: a wire type for every type a JSON function handles

## Problem

Under `mion compile --target scriptc` each type's JSON wire shape is printed as `W_<id>` in
`<genDir>/types/w/W_<id>.ts`, so encoders, decoders and parsers stay statically typed. When the printer cannot
print a wire type, the module gets none and `StripWireTypeRef` (`ts-go-runtypes/pkg/cachegen/typefunctions/
tsmark.go:79-118`, called from `ts-go-runtypes/pkg/compiler/resolver/typemodules.go:84-89`) rewrites every `W_<id>`
in that entry to `unknown`, or to `any` on object / array accumulators and inner parameters. Those functions then
run on scriptc's dynamic tier (runtime-typed objects, slower), and the only reason the strict build passes is a
generated `// scriptc-allow SC6101 SC6107` comment.

Measured at `72e2319` (all 224 entries of `scripts/core/scriptc-suites.mjs` plus the 17 bench shards of
`scripts/website/bench-data/scriptc-bench.mjs`, `--target scriptc`, about 4,100 unique generated modules): this is
a small group. Every data kind already prints a wire type (`Set` as an item array, `Map` as entry tuples, `Date`,
`URL`, `bigint` and `Temporal` as `string`; see the `jsonWire` arms of `typeExprCore` in
`ts-go-runtypes/pkg/convert/printtype.go`). What is left:

- About 10 type ids that are roots the wire printer refuses (`symbol`, `Promise`, `RegExp`, functions, `never`,
  non-serializable classes: `unsupportedDiag` arms in `printtype.go`, e.g. lines 274, 345-353, 360). Their JSON
  functions already raise the `json-prepare-*-non-data-root` / `*-function-root` / `*-symbol-root` /
  `*-never-root` diagnostics and emit an always-throwing body.
- 3 type ids of user classes on the class-serializer path: the generated body asks the runtime registry
  (`utl.getClassSerializer`, `utl.csEpoch`, `utl.deserializeClass`) for a `registerClassSerializer` handler. The
  handler type `ClassSerializerHandler<T>` (`packages/run-types/src/runtypes/classSerializerRegistry.ts:38-45`)
  types `serialize` as `(instance: T) => unknown` and `deserialize` as `(data: DataOnly<T>) => T`; the stored
  `ClassSerializerEntry<T = any>` (`:48-53`) is read untyped. A class whose constructor takes arguments must pass
  `deserialize` (overloads at `:149-171`); a zero-arg class may register with no handler at all (auto
  `new cls()`). Custom class serializers are already listed under "Compiler Limits" in the scriptc guide.

A separate switch also drops the wire type: `hasWire` in `collectJsonCompositeEntry`
(`ts-go-runtypes/pkg/cachegen/typefunctions/json_composite.go:124-139`) is false when any of these hold:

1. the root is `void` or `undefined`;
2. the type's `prepareForJsonClone` or `restoreFromJsonClone` primitive always throws (non-data roots above);
3. the composite is `jsonEncoder` and the type reaches an index signature, or is a root tuple with `fixedTuples`;
4. the composite is `jsonParse*`, unless it is `jsonParseClone` with no `parseClone` override and a parse primitive
   that does not throw.

Only cases 1 and 2 belong to this work. Case 3 is the index-signature / tuple encoder shape (typed together with
the inner `any` fallbacks, separate work), and case 4's `parseClone` override is a user-written function whose
types mion does not print.

### Background the implementer needs

- scriptc 0.5.1: a function with a parameter typed `any` or `unknown` lands on the dynamic tier;
  `scriptc build --strict --tier static-only` turns that into a build error (SC6107 / SC6101).
- `registerClassSerializer(cls, handler?)` is a marker call (`InjectTypeFnArgs<T, 'classSerializerReg'>`), so the
  scanner knows at compile time every class that gets a handler, and the handler's static type.
- `wireEqualsValue` (`typemodules.go:102-115`) skips the `w/` module when the wire text equals the value text,
  aliasing `W_<id>` to `T_<id>`.

## What shipped

Measured before the change (all run-types suites and features plus the 17 bench shards, `--target scriptc`, a
debug print at the `StripWireTypeRef` call site): 7 type ids reached it, none of them roots. All were
non-serializable built-ins nested in a container: `Int8Array`, `SharedArrayBuffer`, `ArrayBuffer`, the
`ArrayBufferLike` union, an object holding a native union, `[Int8Array]`, `Int8Array[]`. The root non-data entries
(`symbol`, `RegExp`, functions...) already printed no `W_<id>`, but their JSON functions took `v: any`. The bench
shards reached it 0 times. After: 0 of 420 files (7,041 cache modules) emit the new warning.

Differences from the plan below:

1. **A value no JSON encoder can write prints `null` in the wire type** (`flagsWireNonDataNull`, scriptc only),
   so `Int8Array[]` is `null[]`. Its encoder always throws, so no value fills the slot. `never` was tried first:
   scriptc 0.5.1 has no array form for `never` (SC2009), and union restore bodies pass `any` into a `never` param.
2. **Non-data roots**: the lookup type and decoder / parse result are `never`, the encoder keeps
   `string | undefined` as its result and takes `v: T_<id>`. The always-throw body is unchanged.
3. **Void / undefined roots**: the encoder takes `v: T_<id>` (its wire prints `undefined`). The decoder keeps
   the `!hasWire` parse body, and its restore lookup drops the `any` override for the plain
   `(v: unknown) => T_<id>`. That is the final form, not a remainder: the payload is the `[null]` envelope, not
   `W_<id>`, so `unknown` is the honest input type, and it builds under `--strict --tier static-only`.
4. **Classes under scriptc skip the serializer registry entirely**: every class encodes, decodes and parses
   through its structural path, fully typed (`registryClassName` in `class_serializer.go`, plus the union
   dispatch in `union_flat_layout.go`). `registerClassSerializer` itself does not compile under scriptc strict
   (SC2009 on the `DataOnly<T>` parameter of `deserialize`), so the registered-class steps moved to a new todo,
   together with the typed registry and the `serialize`-derived wire type. Fixing SC2009 here means reshaping the
   public `ClassSerializerHandler<T>` type, a public API change; the split was approved for that reason. A
   `registerClassSerializer` call under scriptc now warns (`marker-scriptc-class-serializer-ignored`) instead of
   being silently ignored. The union wire layout stays target-independent. The disk cache fingerprint (v16) keys on
   a `Scriptc` flag, since the class bodies differ.
5. **The internal error is a graph-scope warning** (`internal-wire-type-unprintable`, LevelWarning): the build
   still succeeds with the old `unknown` fallback. It names the type and carries no call site, since the type's
   call sites include calls that never reach the wire printer.
6. **Found and fixed in this PR**: a property whose union has no data member (`{x: ArrayBufferLike}`) kept the
   property with value type `never`, unlike `DataOnly<T>`, so its scriptc decoder failed to compile.
   `reflection.NonDataOf` now classes such a union as non-data, so the property leaves the wire like any other
   non-data property.
7. **Tests**: the void and non-data root checks live in the resolver tests (`scriptc_mode_test.go`, static and
   value forms), not `json_composite_test.go`: they assert the inner functions and lookups, not the factory type.
8. **The strict suite gained only encoders**: the void root and the no-data union property encode there, with the
   pin unchanged. Their decoders and parsers still carry the loose `v: any` fallback, and a class still reaches a
   dynamic runtime-library path, so the unregistered-class, void and no-data union round trips live in
   `test/features/wireRoundTrip.test.ts` until those are typed. A void root's primitive lookups return `undefined`,
   since scriptc refuses to read a `void` call result (SC1090). Calling a factory's result inline
   (`createJsonEncoderFn<T>()(v)`) is a dynamic call for any type: filed as its own todo.

## Plan

1. **List the ids again.** Add a temporary debug print at the `StripWireTypeRef` call site, run the measurement
   (both scripts with `--target scriptc`, strict build forced, nothing committed) and record in this spec every id
   that hits it, with kind, family and the printer's refusal reason. Expect the two groups above; any other group
   gets its own step here.
2. **Non-data roots.** Their body always throws, so they need no wire type: type the entry
   `(v: T_<id>): never` (encoder side) / `(s: string): never` (decoder / parse side) and import no `W_<id>`. The
   emitter for an always-throwing root (`utl.alwaysThrowFactory`, `rtUtils.ts:197`) must not spell `W_<id>`.
3. **User classes on the class-serializer path, under `target: 'scriptc'`.** No new mion diagnostic: mion types
   what it can see and lets scriptc report what stays untyped (the scriptc build is the one source of
   dynamic-tier errors). The scanner already sees every `registerClassSerializer` marker call, so for each class:
   - **No registration in the program:** emit the structural path only (no registry lookup, no `csEpoch` check).
     Its wire type is its data projection, which the printer already prints (`flagsDataOnly` arm of `KindClass`).
     Decide by a strict-build probe whether restore returns the data-only `T_<id>` or a typed `new Cls()` plus
     field writes (needs the class import in the typed module); pick the one that compiles static and matches
     what the Node build returns for an unregistered class.
   - **Registered with no handler, or with `deserialize` only** (auto-instantiate for a zero-arg class): the wire
     type is the data projection, as above. `deserialize` is already typed `(data: DataOnly<T>) => T`: read the
     entry through a typed cast (`utl.getClassSerializer(...) as ClassSerializerEntry<T_<id>>`, or a typed
     accessor added to `rtUtils.ts`) so the call stays static. Probe it with a strict build.
   - **Registered with `serialize`:** take the wire type from the handler's actual `serialize` return type at the
     marker site (the checker sees the object literal passed, not just the declared `unknown`), print it as
     `W_<id>`, and call the handler through the typed entry. When that return type is `unknown` / `any` (or the
     handler is not a literal the checker can read), print `unknown` and let the scriptc build report it.
4. **`StripWireTypeRef` stays for non-scriptc targets.** `addTypeModules` runs whenever the emit mode emits types
   (`ts-go-runtypes/pkg/compiler/resolver/dispatch.go:138-140`), so `--target js --emit-mode ts` still needs it for
   the shapes the printer refuses. Under `target: 'scriptc'` the call at `typemodules.go:84-89` must no longer be
   reached: a wire type that still fails to print there is an internal error diagnostic at the type's first marker
   site, never a silent `unknown`. Narrow the doc comment on `StripWireTypeRef` (`tsmark.go:79-80`) to say it serves
   the js target only.
5. **Void / undefined roots and throwing primitives (cases 1 and 2 of `hasWire`).** Void / undefined roots wrap as
   `[null]` and restore `undefined`: give them a fixed wire type (`[null]` / `undefined`) so the `!hasWire` lookup
   type at `json_composite.go:264-268` (`(v: any, ...rest: any[]) => any`) and the encoder's `paramType = "any"` at
   `:320-323` go for them. Throwing primitives get the `never` signatures of step 2, so the `!hasWire` branch of
   `typedParseBody` (`json_composite.go:288-290`, `return wrap(looseVar, primOp, "JSON.parse(s)")`) no longer runs
   for them. Leave the branch in place for case 3 (separate work) and case 4's `parseClone` override, which stays
   on `JSON.parse(s)` into the user's function and is listed in the scriptc guide's "Compiler Limits". The encoder's
   circular-guard `any` param (`:321`, `circularSkeletonJS != ""`) is also separate work. The `TypeError` fallback
   after the typed parse is separate work too; leave it as is.
6. **Re-measure**: no entry rewritten to `unknown` / `any` for a missing wire type; record the result here before
   moving the spec to `docs/done/`.

## Tests

- Go, `json_composite_test.go`: a void root and a non-data root under `target: 'scriptc'` carry no `any` lookup
  type or param; a class decoder / parser starts with `JSON.parse(s) as W_<id>`.
- Go, `ts-go-runtypes/pkg/compiler/resolver`: a typemodules test per group (non-data root, unregistered class,
  class registered with no handler, with `deserialize` only, with a typed `serialize`, with an `unknown`
  `serialize`) under `target: 'scriptc'`: no `unknown` / `any` where `W_<id>` stood except the last case, the
  always-throw entries typed `never`. The marker-site handler read is a scanner change: pair the tests over both
  `getRunTypeId` call shapes (Marker test coverage rule, `ts-go-runtypes/AGENTS.md`).
- A `--target js --emit-mode ts` test keeps `StripWireTypeRef` pinned for an unprintable type.
- `packages/run-types/test/features/scriptcStrictFastPath.test.ts` grows an unregistered-class and a
  registered-class round trip. Whether that suite builds strict depends on how far the rest of the scriptc work
  has landed: this change must add no scriptc error to it (compare the diagnostics before and after; if the suite
  pins an expected failure list, it shrinks or stays the same).

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`:

- Existing section "Compiler Limits": update the "Classes and methods" row (unregistered classes and registered
  classes with typed handlers work; a `serialize` returning `unknown` is reported by scriptc; a `parseClone`
  override stays untyped).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Typing dep lookups and family signatures, inner `any` fallbacks (including `hasWire` case 3 and the circular
  encoder param), the wrong-shape JSON error, the compact strategy, and removing the generated `scriptc-allow`
  comments: separate work.
- Class serializers under the default `js` target: unchanged.

## Done when

- Under `target: 'scriptc'` `StripWireTypeRef` is never reached; every JSON function's type has a `W_<id>` or an
  always-throw `never` signature, except a class `serialize` handler typed `unknown` (left for scriptc to report)
  and a `parseClone` override. `hasWire` case 2 no longer occurs under scriptc; case 1 decoders read the `[null]`
  envelope as `unknown` (What shipped, item 3).
- `StripWireTypeRef` still serves `--target js --emit-mode ts`, pinned by a test.
- Go tests pin each group, marker-site reads over both call shapes; CI green.
- The re-measured result is recorded in this spec.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
