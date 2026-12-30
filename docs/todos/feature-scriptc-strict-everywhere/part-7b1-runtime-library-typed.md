---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 7b1: the runtime library compiles statically

## Size

`complex`: one PR, mostly TS in the run-types library (runtime utilities `rtUtils.ts`, the `createX` option handling
in `createRTFunctions.ts`, the class registry, the JSON schema document and standard schema helpers, issue mapping,
the string format pure functions, the circular error class, builder helpers, pure function registration), the
run-types `package.json` `imports` (new scriptc variant modules), the scriptc suites lane and benchmark stage (one
per-pass rule), a small Go change at the generated call sites whose helper signature changes (catch sites, `kindOf`),
and scriptc bug registry entries for every claim a probe confirms. Some public types change, each listed in the PR with
its reason. It stays `complex` because every change is annotation, cast or module-split work over files that already
exist; no new family, no new generator. Re-sized 2026-12-25: two owner decisions added scope (the Standard JSON Schema
boundary typed, generic wrappers typed). With both, the part crossed `complex` (run-types, core, the Go call-site
rewrite), so it was split: this part keeps the runtime library with the JSON schema boundary typed (run-types only,
Blocker 9); part 7b2 takes the generic wrappers.

## Problem

Each `scriptc-allow` mark in the run-types library silences one scriptc finding on one line; the function around it
still runs on scriptc's dynamic tier (slow, boxed values). Unmarked `any` / `unknown` signatures do the same without a
mark. The runtime library is linked into every native binary, so its dynamic functions show up in every strict build,
and part 8a builds every suite with `--target scriptc` and `scriptc build --strict --tier static-only`, which fails on
any of them.

Tiny example of the shape that boxes today:

```ts
// rtUtils.ts: a typed generated value meets an `unknown` parameter, so scriptc boxes it.
kindOf(v: unknown): JsonKind { return kindOf(v); }
// generated parse code: throw utl.invalid('string', '$.name', utl.kindOf(v.name));
```

Marks counted on 2026-12-30 (re-check: `grep -rc "scriptc-allow" packages/run-types/src --include=*.ts`): 115 in 14
files. Part 6 takes the entry path (`entryTuple.ts` 40, `markers.ts` 1, every entry id slot), part 7 the two in the mock
library. This part takes the rest outside the built-in helpers (those are part 7c). After part 6 the count is re-taken;
the per-file split below is the plan.

## Status

Blocked by the order of the feature: parts 1a to 7 merge first. The feature's prerequisites (optimised generated code,
visitor contract test, generated mocks) are merged; checked against main on 2026-12-30. Order inside the library work:
7 → 7b1 → 7b2 → 7c → 7d → 8a. Part 7d may run beside this part (different files: 7d is Go in the pure function copier,
the pure function index artifact and the diagnostics registry; this part is run-types TS, its `package.json` and the
suites lane). Part 7b2 comes after this part (both touch the `createX` file). This part waits for part 4 (redirect and
JSON schema builder types), part 5 (input typing; `createStandardSchema` keeps its spec input) and part 6 (entry id
slots, the receiving path). The build session re-checks what those parts moved (see "What landed on main").

## Context

### Owner rules and decisions that bind this part

- Umbrella (2026-12-15): nothing stays on the dynamic tier by choice; the only exception is a real scriptc bug, an
  entry in `ts-go-runtypes/pkg/target/scriptc_workarounds.json` with a minimal repro under `testdata/scriptc-bugs/` and
  the scriptc version. Pins only go down. Typing changes annotations and casts only: same JS behaviour on Node. A
  public type change is listed in the PR with its reason; prefer none.
- Overall note (owner, 2026-12-25): "the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions": a registered scriptc bug with a repro, an external spec forcing `unknown`, or one the owner listed.
- Split (owner, 2026-12-25): "7b runtime library / 7c generated code stops calling untyped built-ins / 7d pure fn no
  any; 7d may run beside 7b".
- Code that never runs under scriptc (owner, 2026-12-25): "never-run code (new Function rebuild, runtime class
  registry) left out of scriptc build via scriptc import condition. Not an exception." No mark, no registry entry.
- `createStandardSchema`'s `validate(value: unknown)` stays `unknown` (owner, 2026-12-25, 5c): "the one library
  exception, pinned with reason" (the Standard Schema spec requires `unknown` input). Owned by part 5; this part keeps
  it and types everything around it.
- `mutate` under target scriptc is a compiler error, in compiler options and function options (owner, 2026-12-25,
  3g). Library code here never picks it.
- **The Standard JSON Schema spec boundary must be typed** (owner, 2026-12-25, asked whether a read there that stays
  slow could be a second spec exception: "No, must be typed"). No second spec exception: `createStandardSchema`'s
  `unknown` input (5c) stays the one library exception. Blocker 9.
- **Generic wrappers get a typed form** (owner, 2026-12-25, "Add to step 7b"): `getRTFunction` and markers covering
  several families (core's route adapter is the one mion case) get a typed form, no exception. Moved to part 7b2 by
  the re-size above.

### Marks by file and owner (2026-12-30)

| File | Marks | Part 6 takes | This part takes |
| --- | --- | --- | --- |
| `runtypes/entryTuple.ts` | 40 | all | none |
| `runtypes/rtUtils.ts` | 15 | none | all |
| `createRTFunctions.ts` | 13 | the `args` slot, maybe `val` (receiving path: `resolveTupleEntry`, two factory builders) | `options?: unknown`, the `as unknown as CreateX` casts of the 10 public `createX`, the `F extends AnyFn` identity fallbacks; re-count after part 6 |
| `runtypes/pure-fns-utils.ts` | 12 | none | none (part 7c) |
| `mocking/mockDraw-pure-fns.ts` | 2 | none | none (part 7) |
| `runtypes/classSerializerRegistry.ts` | 7 | identity, `registerClassSerializer`'s `id` | `cls`, `handler`, `classSerializerName`, `getClassSerializer`, `newClassInstance` (3 marks) |
| `standard/jsonSchemaDoc.ts` | 15 | none | `DIALECT_KEY_SET` (SC6001), the options readers (`isPortable`, `encoderStrategyOf`), the document walks (`stripDialect`, `mapSubschemas`, `followRef`, `closeNode`, and the planner that closes objects: `planNode`, `planUnion`, `armsOf`, `isPairArm`, `isMergedObjectArm`, `pairPayload`, `keepsUndeclaredKeys`, `isOneIndexSignature`) |
| `runtypes/builderCore.ts` | 4 | the `builderResult` id slot | its carrier `unknown`, the `RunType<T>` SC6001 cast, the `standIn` computed copy loop, `presetBuilder` |
| `runtypes/pureFn.ts` | 2 | `id?: unknown` | `fn: unknown` |
| `formats/string/string-formats-pure-fns.ts` | 1 | none | `[...label].some(isRtlLetter)` |
| `standard/issueMapping.ts` | 1 | none | the SC6001 `errs.map` literal with a conditional spread |
| `standard/createStandardSchema.ts` | 1 | the ids | `valOrSchema`, `_options`, the `as unknown as` (its `validate(value: unknown)` is part 5's exception) |
| `runtypes/circular.ts` | 1 | none | `this.name` in the `CircularReferenceError` subclass |
| `markers.ts` | 1 | all | none |

The 15 `rtUtils.ts` marks: `runTypeIdOf(val: unknown)`, the whole `rtUtils` object literal, the `findRTForTypeMemo.set`
SC6001, `getRTFnCaches` SC6001, `buildPureFnFactoryFromCode`, `buildOrNameEntry`, `buildFactoryFromCode`, `entryCode`,
`materializeRTFn` plus its 3 SC6001 casts, the cycle `placeholder` (2 marks), and the `buildFactoryFromCode` call.
The 13 in `createRTFunctions.ts` share their lines with the entry slot part 6 types, so "13 outside the entry slot" is
not exact: re-count after part 6.

### Unmarked untyped signatures (this part)

- `parseError.ts`: `kindOf`, `atPath`, `invalidShape`, `isParseValidationError` take `unknown`.
- `types.ts`: `AnyFn` and `PureFunction` are `any` functions; `PureFunctionFactory` and `createRTFn` return `unknown`.
- `RTUtils.getRTFn` returns `(...args: any[]) => any`; `getPureFn` / `usePureFn` default to `PureFunction`.
- `RTUtils` is `typeof rtUtils`, so every method signature above is public through it.
- Not here: `RunType`'s own open members (`literal`, `defaultVal`, `values`, `typeMeta`): part 8a (mocks no longer read
  them; the typed `kind` / `flags` of a run type are part 7's).

### Generated call sites (Go `cachegen/typefunctions`)

Since the emitters write nodes, most utility calls go through one shared helper, so there are few places to change.
Counted on 2026-12-30 (`.name(` in non-test files): `isInvalid` 5, `getClassSerializer` 4, `getRT` 3, `getPureFn` 3,
`csEpoch` 3, `invalid` 2, `atPath` 2, `kindOf`, `usePureFn`, `newClassInstance`, `invalidShape`, `circularError` 1 each.
Catch sites: `atPath(e, …)` in `parse_path.go` and `json_composite.go`; `isInvalid(e)` in `parse_union.go`,
`parse_union_merge.go`, `parse_union_group.go` and `union_dropped_key.go`; `invalidShape(e)` in `typed_delegate.go`
(behind `if(!(e instanceof TypeError))throw e;`; part 5 removes it). The mock rules' retry catches are part 7's.

### Code that never runs under target scriptc

- **The `new Function` rebuild.** `buildFactoryFromCode`, `buildPureFnFactoryFromCode` and the rebuild arm of
  `buildOrNameEntry` (its `EvalError` message names emit mode `'code'`) turn a code string into a function. Emit mode
  `ts` is `both` plus types (`constants.go`: "the code string stays byte-identical to EmitBoth's"), and target scriptc
  forces emit mode `ts`, so every entry carries a live `createRTFn` and the rebuild never runs. The only input that
  could reach it is a code-only entry from a precompiled package built in emit mode `code`; natively that throws
  `EvalError` today. `buildFactoryFromCode`, `buildPureFnFactoryFromCode` and `entryCode` are public on `./runtime`
  and documented (pure functions guide, cross-bundle restore example).
- **`entryCode`'s body derivation** (`Function.prototype.toString.call` on a live factory when `code` is absent): under
  emit mode `ts` `code` is always present.
- **The runtime class registry.** Under target scriptc the `StaticClassHandlers` capability makes generated code never
  call `utl.getClassSerializer` / `csEpoch` / `newClassInstance`; `registerClassSerializer` calls in code mion compiles
  are rewritten to typed `h/<id>` register functions (module slots `ser_<id>` / `des_<id>`); a later registration with
  a different handler shape stays on the runtime registry and is reported (`marker-scriptc-class-registrations-differ`,
  dev error, "is ignored"); `isClassSerializerRegistered` is already false for rewritten calls. mion never rewrites
  `node_modules` source. The registry is untyped because of bug 5 (`generic-mapped-type-in-generic-body`, site
  `classSerializerRegistry.ts`); the `wireTypesClasses` pin (SC6101: 4, SC6107: 41) blames "the class registry's error
  path", which is `newClassInstance`'s catch.
- **Precedent for leaving code out:** `#collection-brand` in run-types' `package.json` `imports`: arms `scriptc` →
  `./src/formats/collectionBrand.scriptc.ts`, `source` → `collectionBrand.ts`, `types` {`scriptc`, default dist
  `.d.ts`}, default dist `.js`. It is type-only today (`CollectionBrand<_Brand> = unknown` against `= Brand`; bug 6).
  The suites lane's `linkPackage()` (`scripts/core/scriptc-suites.mjs`) maps imports to `conditions.scriptc ??
  conditions.source` in every pass; exports map to `source`. The published e2e (`container/pre-publish-e2e/
  mion-scriptc`) confirms scriptc compiles run-types' `src` through the `scriptc` conditions. A finished cleanup once
  said to delete `#collection-brand`; it still exists, and a flat follow-up of the umbrella (collection brand parity)
  may remove it later. This part adds runtime (not type-only) variants beside it.

### Lane passes today (`scripts/core/scriptc-suites.mjs`, 2026-12-30)

The main pass (290 suites) and the fixed-tuples pass (7) compile with `--emit-mode ts` and no `--target scriptc`:
`StaticClassHandlers` is off there, so those suites use the runtime class registry and the `countEnumKeys` fast path.
Only the strict pass (20 suites) uses `--target scriptc`. Part 8a moves every suite to `--target scriptc` and calls a
pass without it "a mode no user builds natively". The native page says `scriptcEntry` needs `target: 'scriptc'`.

### Claims in comments with no registry entry (each one is a probe)

1. `rtUtils.ts` `runFactory`: calls through `unknown` because "scriptc reads `(...args: any[]) => any` as taking no
   arguments and fails at run time".
2. `types.ts` `PureFunctionFactory` returns `unknown` for the same stated reason.
3. `rtUtils.ts` `entryCode`: "`Function.prototype.toString.call` … scriptc compiles only this form".
4. `parseError.ts` `atPath`: "`instanceof Error`, not `TypeError`: scriptc types the plain Error check, the subclass one
   goes dynamic". Contradicted in part by generated code: `typed_delegate.go` already writes `e instanceof TypeError`.
5. `parseError.ts` `atPath`: "Narrowed first: comparing an `unknown` to an Error sends atPath to scriptc's dynamic
   tier".
6. `createRTFunctions.ts`: "Interfaces, not function types: scriptc calls an inline `createX<T>()(v)` statically only
   through an interface" (the `as unknown as Create...Fn` cast "restores the generic `<T>` the Go marker scanner reads
   at call sites").
7. `pureFn.ts`: "`fn` stays `unknown`: a cast to a union of function types breaks the calls in a scriptc build".
8. Registry entry `typed-entry-copy` (no bug number, no repro; sites `rtUtils.ts`): "A typed getRT() result is a copy
   of the cache entry (SC6001), so a fn taken inside a dependency cycle holds the cycle placeholder, which forwards to
   the real fn once its factory returns."

Under the owner rule each is either true (registry entry with bug number + repro; the code keeps its form; any mark
names the bug) or false (comment removed, code typed). `static-class-handlers` has no bug number either, but it is a
design capability, not a bug: it stays.

### Other facts

- The factory header no longer annotates `utl`: the entry's `createRTFn: (utl: RTUtils) => unknown` field types it, and
  each pure fn fetch keeps its `as PureFnId` cast (owner). This part keeps both, and `FnTypeEntry`, `RTUtils`,
  `PureFnEntry` and `PureFnId` as they are.
- Two flat todos touch the same surface. If `class-serializer-lookup-without-epoch.md` lands first, `csEpoch` and
  `newClassInstance` are gone from the utilities; if `pure-functions-call-each-other-directly.md` lands first,
  `PureFnId` and the `getPureFnByKey` family are. Drop them from this plan then.
- The override redirect (`override.go` `buildRedirectEntry`) writes `utl.usePureFn(id)` with an untyped return and
  `any` parameters; part 4 owns the redirect's types. `usePureFn` has no type parameter today; `getPureFn` has one, and
  generated code writes `utl.getPureFn<binding>(id)!` (`emitter.go`).
- The JSON schema document type comes from part 4 (bug 3, `recursive-json-union-literal`, capability
  `LooseJsonSchemaBuilder`). The Standard JSON Schema spec types `libraryOptions` as `Record<string, unknown>`
  (`standard/spec.ts`); `JsonSchemaFn` / `JsonSchemaDocFn` return `Record<string, unknown>`; the guide example passes
  `{libraryOptions: {portable: true}}` and `{encoderStrategy: 'clone'}`.
- `CircularReferenceError` is exported from `index.ts`; the parse and JSON round trip guide pages name it. The
  `uniqueItemsDeepCollections` / `uniqueItemsDeepValues` strict pins (SC6107: 5 each) blame "the native runner and the
  shared runtime's error class".
- TypeScript only allows `any` or `unknown` on a `catch` binding (language rule); part 2's coverage test does not see
  the implicit `unknown` of a catch binding (part 2, Limits).
- Existing Go test near the lock-in idea: `TestGeneratedCode_HasNoScriptcAllow` in `scriptcbuild/sweep_test.go`. The
  registry test (`target/registry_test.go`) already checks every bug has its repro and back.

## Blockers

1. **`kindOf` must report the runtime kind, not the declared one.** On Node a typed parse can still meet a wrong value
   (that is why it reports `got <kind>`). Solution: a generic `kindOf<V>(v: V)`. It keeps Node
   behaviour, and scriptc compiles it static for a string, a `string | null`, an object and an array with the same
   answer as Node (probed 2026-12-30, `scriptc build --strict --tier static-only`). Rejected: Go writing the kind
   expression inline at each site (the same text many times); answering from the declared type, or Go writing the kind
   as a literal when the position has one static JSON kind (both give the wrong `got` text on Node for a wrong value,
   the very case the call reports); keeping `unknown` (boxes every call site).
2. **Catch bindings are `unknown` by language rule.** `atPath`, `invalidShape`, `isInvalid` take the caught value.
   Solution: they take `Error`; each generated catch narrows first with the same answer for a non-Error that Node gives
   today: `atPath` returns a non-Error unchanged, so `throw e instanceof Error ? utl.atPath(e, p) : e`; `isInvalid` is
   false for a non-Error, so `e instanceof Error && utl.isInvalid(e)`; `invalidShape` is already behind `instanceof
   TypeError`. A typed `atPath(e: Error, …)` behind
   `e instanceof Error ? … : e` compiles static (probed 2026-12-30). Probe 4 and 5 decide `instanceof TypeError` against
   `instanceof Error`. Rejected: a typed catch clause (not legal TypeScript).
3. **Code that never runs under scriptc still compiles into the binary.** Solution (owner rule above): each such piece
   moves to its own module with a `scriptc` variant reached through a new `imports` entry like `#collection-brand`:
   - registry variant: `registerClassSerializer` does nothing, lookups answer `undefined`, `csEpoch` answers `0`,
     `newClassInstance` throws a named error;
   - rebuild variant: `buildFactoryFromCode` / `buildPureFnFactoryFromCode` and the rebuild arm throw a named error that
     says a native build has no code rebuild (same `EvalError` class Node code catches today, if any caller tests it);
   - `entryCode` variant: returns `entry.code ?? ''`.
   Each variant exports the same typed signatures as its Node module, so `RTUtils` (`typeof rtUtils`) and the public
   `./runtime` types do not change; a type test pins that the two modules' exports are assignable both ways. Rejected:
   typing the registry (bug 5 refuses it); a mark (no bug blocks code that never runs); deleting the functions (public
   API on Node).
4. **Plain lane passes and full benchmark runs still use the runtime registry and `countEnumKeys`.** The main and
   fixed-tuples passes compile without `--target scriptc`, and `linkPackage()` resolves `scriptc` imports in every
   pass, so the registry variant would break the class serializer suites there (their noCompile counts 18 / 7 / 4 / 4 /
   6 / 14 in the plain lane). Solution, the rule shared with parts 6 and 7: **variants resolve to the plain source in a
   pass without the target, in the test lane and in the benchmark stage. The first of the three parts to need it adds
   it in both. Part 8a deletes it in the lane, part 9 in the benchmark stage.** Today `linkPackage`
   (`scriptc-suites.mjs`) and `linkRunTypesPackage` (`scriptc-bench.mjs`, called for the stage and for its output)
   always take the `scriptc` arm, and a benchmark run passes the target only when every shard is strict, so a full run
   does not. `#collection-brand` stays as today. Rejected: target scriptc in every pass now (that is part 8a's whole
   job).
5. **A code-only entry could still reach a native build.** Solution: stage 1 checks every path that hands entries to a
   target scriptc build (an installed package's precompiled entries, pure fns served from `mion-pure-fns/`, which
   `servePackagePureFns` emits in the render's emit mode). If one can hand over a code-only entry, mion compile refuses
   it at build time with a diagnostic naming the package (add-diagnostic skill); the variant's throw stays the runtime
   backstop. If none can, a test pins that every entry under target scriptc carries `createRTFn`.
6. **The `createX` casts and option bags.** Ten public `createX` return `… as unknown as CreateXFn` and take `options?:
   unknown`. Solution: probe 6; give each a typed implementation (`options?: XOptions`, a generic implementation whose
   type the interface accepts without a double cast). If an interface is really the only form scriptc calls statically,
   keep the interface and register the bug; the double cast is then the only spelling and its mark names the bug.
   The identity fallbacks (`F extends AnyFn`) take the narrowest signature that fits their slot, like part 6's noops.
7. **`AnyFn`, `PureFunction`, `getRTFn`, `getPureFn`, `usePureFn`.** Solution: replace the `any` function types with a
   non-`any` top (`(...args: never[]) => unknown` or a named union) if scriptc keeps it static (probe); `getRTFn` and
   `usePureFn` take a type parameter like `getPureFn`; Go writes the binding at each `usePureFn` site if part 4 left the
   redirect untyped. `createRTFn: (utl: RTUtils) => unknown` and the `as PureFnId` cast stay (optimise part 6 relies on
   them). If probes 1 and 2 hold, the `unknown` factory return stays, its comment names the new bug.
8. **Cache copies (`typed-entry-copy`).** `findRTForTypeMemo`, `getRTFnCaches` and `materializeRTFn` copy cache entries
   (SC6001). Solution: one declared entry type for every read so no copy happens; if the copy is real, write the repro,
   give the entry a bug number, keep the placeholder forwarding. Otherwise remove the entry.
9. **JSON schema document helpers read a spec-typed bag.** `libraryOptions` is `Record<string, unknown>` by the
   Standard JSON Schema spec and the returned document is `Record<string, unknown>`. The first plan kept the spec types
   on mion's public signatures, read the bag once into a typed internal options type, and asked the owner to accept a
   read that stays dynamic as a second spec exception (owner question 1). Superseded (owner, 2026-12-25: "No, must be
   typed"). Solution: mion's own code never holds a `Record<string, unknown>`:
   - **Typed options.** mion's JSON schema option type names its fields: `target`, and `libraryOptions` typed
     `{portable?: boolean; encoderStrategy?: 'clone' | 'mutate'}` (the two keys mion reads; the guide example passes
     `{portable: true}` and `{encoderStrategy: 'clone'}`). `JsonSchemaFn`, `JsonSchemaDocFn` and the converter mion
     builds take it; reads are plain typed field reads.
   - **Typed document.** They return part 4's typed document type (bug 3's builder outcome), declared as a type alias
     or with an index signature so it stays assignable to `Record<string, unknown>`. `stripDialect` and
     `closeDeclaredObjects` walk that type; `DIALECT_KEY_SET` is built so nothing is copied (a typed `Set` from a
     typed list, or a `switch`).
   - **The spec is met by structure, like `createStandardSchema`'s result already is** ("Structurally assignable to
     StandardSchemaV1 and StandardJSONSchemaV1, with typed RTValidationIssue results"). The converter is declared with
     mion's own typed converter type, its methods written in method form (TypeScript checks method parameters
     bivariantly, so a typed options parameter still satisfies the spec's `Record<string, unknown>` one); the spec
     types stay in `spec.ts` for the conformance type test only. A consumer that holds mion's schema through the spec's
     own types reads through them in its own code; mion's code and every mion call stay typed.
   Probes (stage 1): `tsc` accepts the typed converter where the spec's converter is expected (a type test with
   `satisfies` against both spec interfaces); the pinned scriptc keeps a call through mion's typed converter and the
   document walks static under `--strict --tier static-only`. If TypeScript refuses the structural match, the
   converter keeps the spec's parameter type only in a one-line forwarding method that reads the two known keys by
   name with literal compares into the typed options, then calls the typed function; if scriptc keeps that one read
   dynamic, it is a registered scriptc bug with a repro (the allowed exception kind), or the part stops and asks.
   Public type change (TypeScript only): unknown keys in a fresh `libraryOptions` literal now fail the excess property
   check; listed in the PR with a `!` commit if the review counts it as breaking. Rejected: keeping the spec types on
   mion's signatures with a typed internal bag (the read at the boundary can stay dynamic, which the owner refused);
   a second spec exception (refused, owner 2026-12-25); a mion-own typed options overload beside the spec one (two
   ways to pass the same option); changing the spec types in `spec.ts` (breaks the Standard JSON Schema contract).
10. **Smaller forms.** `issueMapping`: build each issue by name (assign the optional field in an `if`), no conditional
    spread literal. String formats: a `for … of` loop in place of `[...label].some`. `builderCore`: if the `RunType<T>`
    SC6001 cast is the "`RunType<T>` does not compile for recursive or function types" gap, it is part 8a's (owner,
    2026-12-25: "RunType<T> compiling stays in 8a") and listed in the PR as handed over; else typed here. `standIn`
    copies by declared fields; `presetBuilder` typed. `pureFn.ts` `fn`: probe 7; typed as the registered function type.
    The live-function dev override path keeps the same behaviour.
11. **`CircularReferenceError`'s `this.name`.** Solution: probe the Error subclass forms (name set in the constructor, on
    the prototype, `Object.defineProperty`). If every form is dynamic, register the bug with a repro; the class stays
    (public, `instanceof` users) and its mark names the bug. Rejected: turning it into a tagged plain Error like the
    parse error (public type change for a scriptc gap).

## Design

### End state

- No `scriptc-allow` mark in the files this part owns, except marks naming a registered bug (5 if any registry code
  is still compiled, bug numbers from the probes), each in the format below.
- Runtime utilities, `createX`, builder helpers, issue mapping, string format pure functions, JSON schema document
  helpers and pure function registration typed with no `any`; `unknown` only where an external spec forces it, which
  is `createStandardSchema`'s input alone (5c). The JSON schema options and document are typed (owner, 2026-12-25).
- The registry, the code rebuild and `entryCode`'s derivation are not in any native binary; Node behaviour unchanged.
- Every claim in a comment about scriptc is either a registry entry or gone.
- Mark format: a mark names the registry id it relies on (on the same line after the codes if scriptc's mark parser
  accepts trailing text, else on the line above; stage 1 probes it). Part 7c adds the AST lock-in test over all of
  run-types `src` once the built-in helpers are done; this part leaves only marks that pass it.

### Stages (each leaves the tree working)

1. **Re-count and probe.** Re-count marks after part 6; run probes 1 to 8 (claims) plus the top function type, the mark
   text format, the Error subclass and the code-only entry paths, each a minimal `.ts` built with the pinned scriptc.
   Write a registry entry and repro for each confirmed bug.
2. **Leave out never-run code.** New variant modules and `imports` entries, the per-pass rule in lane and benchmark
   stage (unless part 6 or 7 added it), the exports type test. Pins should drop for suites linking the registry.
3. **Runtime utilities and Go call sites.** `kindOf`, catch helpers, `getRTFn` / `usePureFn` / `getPureFn` types,
   cache entry type; Go changes at the catch and `kindOf` sites, `usePureFn<binding>` at redirect sites.
4. **`createX`, builders, registration.** Option types, casts, fallbacks, `builderCore`, `pureFn.ts`.
5. **Standard and formats.** JSON schema typed options, document and converter (Blocker 9) with the conformance type
   test, issue mapping, the `createStandardSchema` surroundings, string formats, the circular error class.

## What landed on main

- The factory header has no result type and no `utl: RTUtils`; the pure fn alias stays spelled out in the module.
- Go internals are nodes (`cyR`, `okVar`, the `h/<id>` class handler module, whose `_id` parameter is `unknown`): change
  the catch and `kindOf` sites through the node.
- Pins are exact today; parts 1a to 7 move them. Read them on main.
- Visitor contract test: a new RunType kind walk is a labelled visitor with a row test. None is planned here; the JSON
  schema document walks go over a document, not over RunType kinds.
- **Parts 4 to 7 of this feature, still to come**: redirect types and the JSON schema document type (4),
  `createStandardSchema`'s exception and input typing (5), id slots and receiving functions (6), `getPureFn` calls of
  the mock library (7). Re-read their merged PRs.

## Tests

- Node: every run-types suite unchanged (rtUtils, class serializer, standard schema, JSON schema, string formats,
  parse, circular).
- Type tests: each public type change; each variant module's exports assignable both ways to its Node module; mion's
  typed JSON schema converter and `createStandardSchema`'s result satisfy both Standard Schema spec interfaces.
- If blocker 5 finds a path: the new diagnostic's marker tests (both `getRunTypeId` call shapes, paired) and nested
  corpus row.
- Go: catch and `kindOf` site emitter tests updated; golden output re-generated.
- scriptc: each new registry entry's repro in the registry test; `pnpm miondevx core scriptc-suites --strict` with no
  pin raised; pins that drop lowered to the measured value (`scriptcStrictClassSerializer`, `scriptcStrictClassRebuild`,
  `wireTypesClasses`, `uniqueItemsDeep*`, `inlineFactoryCalls`, `bundleRelations` are the likely movers); the plain
  lane and a full mion-scriptc benchmark build still green with the per-pass rule.
- Rebuild tests that only make sense on Node stay as they are (they are already JS-only or no-run in the lane:
  `publicCompiledFnExports`, `entryTuplePureFn`, `entryTupleLiveFactoryFill`, `generatedCodeAudit`, the rtUtils
  suite's functions-mode body derivation and its 5 no-run cases, `unionUnknownKeys`, `test/util/
  deserializeRTFunctions.ts`).

## Docs

- Native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`), "Compiler Limits":
  the "Dynamic code" row (functions rebuilt from code strings) says a native build has no rebuild at all (left out,
  throws a named error) and that target scriptc never needs one; any new registry bug a user meets through mion gets
  its line (part 10 owns the gotchas list format).
- Pure functions guide (`09.pure-functions.md`), the cross-bundle restore section: say `buildFactoryFromCode` is
  Node-only (throws in a native binary).
- JSON schemas guide (`08.json-schemas.md`): the options section names the typed `libraryOptions` fields
  (`portable`, `encoderStrategy`) and the typed document return.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

No new fuzz test: typing and module splits, no new behaviour. The existing fuzz lanes run every family through the
runtime utilities and must stay green.

## Out of scope

- The entry path (`entryTuple.ts`, `markers.ts`, id slots, receiving functions) and the native test runner: part 6.
- The built-in helpers generated code calls (cycle walker, unique items, canonical JSON, the `checkUnknowns` key scan,
  `countEnumKeys`) and the AST lock-in test over every mark: part 7c.
- Pure function modules writing `any` for an author's type: part 7d.
- `createStandardSchema`'s `unknown` input: part 5 (5c). The redirect's parameter types: part 4.
- `RunType`'s open members and `RunType<T>` compiling for recursive or function types: part 8a.
- Deleting the per-pass rule: part 8a in the lane, part 9 in the benchmark stage.
- Generic wrappers (`getRTFunction`, markers covering several families, core's route adapter): part 7b2.

## Limits

- `createStandardSchema(...).validate(value: unknown)` stays `unknown` (owner exception, part 5).
- On Node every rebuild and registry function works as today; in a native binary the variants throw or answer empty.
  A class registered at runtime in a native build (through code mion did not compile) is ignored, as the existing
  dev error already says.
- Public type changes are listed in the PR: likely `AnyFn` / `PureFunction`, `getRTFn` / `usePureFn` type parameters,
  `createX` option types, catch helper parameters, the JSON schema option and document types, maybe
  `CircularReferenceError` internals.

## Done when

- The files this part owns carry no mark that does not name a registered scriptc bug; the count before and after is
  in the PR.
- Every claim listed under "Claims in comments" is a registry entry with a repro or is gone.
- The registry, the rebuild and `entryCode`'s derivation are left out of the scriptc build; the lane passes with its
  per-pass rule; the exports type test passes.
- No strict pin rises; pins that drop are lowered to the measured value; Node suites and fuzz lanes pass.
- Every public type change is listed in the PR with its reason; type tests pin each.
- No `Record<string, unknown>` in mion's JSON schema code outside `spec.ts`'s conformance types; the conformance type
  test passes.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Owner questions (decided 2026-12-25)

1. **The Standard JSON Schema spec boundary** (`libraryOptions: Record<string, unknown>`, the returned document). The
   owner's 2026-12-25 rule allows "an external spec forcing `unknown`", but 5c called `createStandardSchema` "the one
   library exception". Recommendation was: if a read at that boundary stays dynamic after blocker 9's typed internal
   bag, accept it as a second spec exception, pinned with the same kind of reason as 5c. Rejected alternative: a
   mion-own typed options overload beside the spec one (two ways to pass the same option). Decided (owner,
   2026-12-25): "No, must be typed". No second exception; Blocker 9 types the boundary.
