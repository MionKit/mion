---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 8b: atomic and format tables strict, the typed case form

## Size

`complex`: a new abstraction in every table family's harness (the typed case form), then about 360 cases converted
across validation, serialization, cloning, the three format families and parse, plus their feature files, and the
tools that read the serialization fixtures. Mostly one area (tests), but the abstraction and the tool change are
decisions the owner sees. If the plan review finds it too big, split it in two PRs in order (allowed by the owner,
2026-12-25): 8b1 the typed case form plus the atomic, literal, enum, Date and template literal tables; 8b2 the three
format families.

## Problem

After 8a every suite builds strict with its measured pin, but the table harnesses erase each case's type on purpose,
so a table suite's pin is mostly the harness: every validator is called through `(value: any) => boolean` (after
part 5), every encoder through `JsonEncoderFn<any>`, every sample is `unknown[]`. Under scriptc each such call boxes.

Tiny example, today's validation case and runner (shape kept short):

```ts
string: {validate: () => createValidateFn<string>(), getSamples: () => ({valid: ['a'], invalid: [1, null]})},
// runner: const fn: (value: any) => boolean = c.validate(); for (const v of c.getSamples().valid) fn(v);  // boxed
```

After this piece:

```ts
string: validationCase({validate: () => createValidateFn<string>(),
  getSamples: () => ({valid: ['a'], invalid: [], wrongShape: [untyped(1), untyped(null)]})}),
// the generic registration knows T = string: the closures it returns call fn(v) with v: string, no box
```

## Context

### Order, owner rules (short; 8a holds the full context)

- Blocked by the order of the feature: parts 1a to 7d and piece 8a merge before this one. 8c, 8d, 8e, 8f1, 8f2, 8g
  follow, each its own PR.
- Nothing stays on the dynamic tier by choice (owner, 2026-12-15). Only exceptions: a registry-listed scriptc bug
  with a minimal repro and the scriptc version, or a case whose subject is untyped input (the target refuses a type the
  user wrote as `any` / `unknown`), pinned with its reason. Pins only go down: no pin raised, no row moved to
  non-strict or skipped. Typing changes annotations and casts only. General causes first, then cases. Any finding is
  fixed in this PR, or the session stops and asks.
- The one cast helper (8a, `test/util/`) is the only way a value leaves the type system, used once per value at setup,
  never inside a measured call or a per-call thunk. Wrong-shaped values reach typed functions as `any`; what scriptc's
  conversion does with them is decided once in the shared asserts (8a's native rule, from part 5's probe).
- Part 9 relies on part 8 for typed serialization suite fixtures; this piece types the atomic, Date, template literal
  and format serialization groups.

### What 8a left

- One strict lane pass, every suite at its measured pin (suite pins plus named batch group pins for shared files), the
  within-pin plain rebuild kept, the lane's Node half built with the scriptc target (fixed tuples on).
- The cast helper, the native wrong-shape rule in the shared asserts, and a cast budget test (per-file count of casts
  to `any` / `unknown` / `never` in lane files, only goes down).

### The tables of this piece (counted 2026-12-30)

- validation `Atomic` (22 cases), `DateTime` (9), `TemplateLiteral` (10); serialization `Atomic` (23), `DateTime`
  (9), `TemplateLiterals` (7); cloning `Atomic` (21), `DateTime` (12), `TemplateLiterals` (7); parse `Atomic`,
  `DateTime`, `TemplateLiteral` (per-test files, not tables).
- format-validation (all groups but `CircularGuard`, which is 8d's): `StringFormat` (69), `DateTime` (32),
  `StructuralFormat` (19), `NumberFormat` (12), `BigintFormat` (8), `Currency` (3), `Realworld` (2),
  `CollectionBuilders`; format-transform `StringFormat` (32), `Containers` (23), `NumberFormat` (4), `BigintFormat`
  (2); format-serialization (all but `CircularGuard`): `StringFormat` (9), `DateTime` (7), `Realworld` (3),
  `NumberFormat` (2), `BigintFormat` (1), `Currency` (1).
- Feature files to start from (confirm by reading each file's types; a file spanning groups goes to the latest piece
  covering one of them, 8g at the latest): `brand`, `boundAliases`, `typeFormats`, `contentFormats`,
  `nativeDateFormat`, `temporal`, `temporalFormat`, `temporalBuilderParams`, `urlObject`, `emailLaneAgreement`,
  `domainAllowedValues`, `formatErrorType`, `formatLengthOverrides`, `formatTransformCallable`, `transformIsolation`,
  `transformSpellings`, `numberMultipleOf`, `builtinPatternSamples`, `generatedPatternSamples`, `jsOnlyPatterns`,
  `unsafePatternOptOut`, `datetime-splitchar-lane-disagreement`, `enumBuilder`, `sameTextLiterals`,
  `symbolLiteralWire`, `kindConstants`, `dateLimits`, `dateTimeBoundLayouts`, `formatLimits`, `patternFlags`,
  `templateLiteralFormat`, `enumValues`, `infiniteLiteral`.
- `format-transform/Containers` is marked `plainBuild`. With typed thunks it gets a normal pin and loses the mark.
- Many `StructuralFormat` cases hold `any` / `unknown` (105 refused sites), so 8a cuts them. The rest is typed here.
- Lane lists with entries for these suites (8a re-measured them under the target): `NO_RUN_TESTS` for
  `parse/DateTime`, `enumBuilder`, `kindConstants`, `typeFormats`; `NO_COMPILE_TESTS` for `parse/DateTime` (nine
  Temporal tests, SC2020), `formatErrorType` ("asserts the per-format errorType a brand types; mion compile strips
  brands for scriptc") and `transformSpellings` ("asserts brand typing with `@ts-expect-error`; mion compile strips
  brands for scriptc"): type-level assertions, not runtime ones, so they stay out of the binary with that reason.

### How the harnesses erase `T` today (re-check each `types.ts`)

- Validation: `AnyValidateFn = (value: unknown) => boolean` (part 5 makes it `(value: any) => boolean`), because a
  type guard's asserted type is checked invariantly and `ValidateFn<never>` (symbol cases, `DataOnly<symbol>` is
  `never`) fits no `ValidateFn<any>` field. Part 5 makes validators return `boolean` on a typed value, so that
  invariance reason goes. Standard Schema thunks: `StandardSchemaV1<unknown>`; mocks: `=> unknown`. Every form thunk
  is required or the `'not-supported'` sentinel (the hardening contract, kept). Samples: `{valid, invalid}` of
  `unknown[]`; some valid samples carry an extra key on purpose (structural typing: extras pass).
- Serialization: `JsonEncoderFn<any>` encoders, `JsonDecoderFn` decoders, `getTestData` returns
  `{values: unknown[]; deserializedValues?: unknown[]}` (deserialized values differ when the decoded shape is not the
  input's: a class instance decodes to a plain object, `Infinity` to `null`). Format-serialization re-exports this type.
- Cloning: "Erases `T` once: strictFunctionTypes rejects `RemoveUnknownKeysFn<T>` where the `<unknown>` form is
  expected"; `getTestData` `unknown[]`.
- `validation/Atomic.test.ts`: "One case type for the loop: scriptc cannot compile a value of the union of every
  case's literal type." `validation/Atomic.ts`: "One enum for every enum case: scriptc cannot build an enum object
  declared inside a function."

### Fixtures other tools read

- Serialization (and format-serialization) cases follow a rule in the suite's agent doc: every thunk is
  self-contained, every type it needs declared inside it, because each thunk is lifted out as a standalone code sample
  (website bench hovers, benchmark harness, code extraction).
- Readers: the JS serialization bench (runs the thunks on Node and extracts thunk bodies with the Go
  `extract-fn-bodies` tool, keyed by group identifier), the scriptc bench stage (part 9: reads the group files and
  strips cases and thunks at AST nodes), the website suite data. Any shape change must keep them working.

### Skips in these tables

- Temporal: 57 per-case `no-compile` skips across the suites, almost all in these Date groups and parse `DateTime`.
  scriptc 0.5.1 has no `Temporal` (SC2020). Each skip names part 7's registry entry and the version.
- `URL`: 3 skipped cases (a `URL` in serialization `Atomic` and in cloning `DateTime`, and cloning's `{link: URL}`),
  `urlObject` cut whole (19 tests). `new URL(text)`, `instanceof URL` and a `URL` member build strict and run (part 7
  measured it), so build each one again. What passes loses its skip. Only `URL` read as a value, `URL[]` and
  `Set<URL>` may keep one, naming part 7's entry.
- `serialization/Atomic` `number_not_supported` (`Infinity` writes `null`): `no-run`, "scriptc throws on a wrong shape
  at decode": 8a's native rule decides it; the skip goes.
- Cases whose type the user wrote as `any` / `unknown` (the `any` and `unknown` atomic cases, broad best-effort
  serialization cases): cut from the native build by 8a with the `dynamic-roots` reason (owner, 2026-12-25); they
  stay cut natively and still run on Node.
- Format transforms with a tuple param (bug 2): settled by 8a (closed, or pinned naming bug 2).

### What the prerequisites will likely change (re-check here first)

- The generated code optimisation and the visitor contract test are on main. The harness has no switch over kinds;
  nothing to label unless a generator fix adds one.
- Part 5: `typedInput` gone, validators take `T`, parse and restore take the wire type, tests that pass wrong values
  cast `as any` at the call (to be folded into the helper here). Part 7: `URL` members, the Temporal and `URL`
  registry entries, typed mocks.
- 8a: the exact names of the helper, the native rule and the batch groups; how it cuts the mutate thunks, since the
  typed form must keep a case valid without them.

## Blockers

**1. `T` must flow without module-level types.** The self-contained thunk rule forbids declaring a case's type outside
its thunks, so a registration call cannot name `T`.
Solution: `T` is inferred. Each case object literal is wrapped in one generic registration call per family
(`validationCase(...)`, `serializationCase(...)`, `cloningCase(...)`, the format families reusing theirs); TypeScript
infers `T` from the form thunks' return types (`createValidateFn<X>()` gives `ValidateFn<X>`), and contextually types
the samples by it. Thunks keep their inline types. Probe (stage 1), on three cases (an atomic, an object spelled inline
in every thunk, a literal union): TypeScript infers one `T` across thunks that each spell or declare it; scriptc
builds a generic instantiated with a type declared inside a closure, and treats two identical thunk-local interfaces as
one type (classes are nominal there: two cases already skip "scriptc enforces nominal class identity across inline
thunk class declarations"). If thunk-local identity fails, the case's values come from the same thunk as the function
(one thunk returns both).
Rejected: an explicit `T` at module scope (breaks the extraction rule); per-form thunks returning closures that each
repeat the samples (duplicates every sample per form).

**2. scriptc and generics.** Bug 5: a mapped type over a generic parameter does not compile inside the generic body
under `--strict`. Solution: the registration body uses `T` plainly (arrays of `T`, functions of `T`); `DataOnly<T>`
and other mapped types appear only in the per-case thunks with a concrete type, as today. Probe: build time and binary
size of one converted group against today; one instantiation per case should be cheap, check it.

**3. The table holds one type.** The registration returns a uniform entry: title, metadata (description, notes,
`scriptc` skip, `factoryThrows`, divergence flags), and one `() => void` closure per form that runs the family's
assert with `T` known. The table is a record of those entries, so no union of every case's literal type is ever
built (the reason for today's `Readonly<Record<string, ValidationCase>>` cast in the runner).

**4. Samples by kind.** A sample typed `T` must be a `T`. Solution: three lists where a family checks rejection:
`valid: T[]`; `invalid: T[]` (right shape, fails a format, bound or literal check: built typed, brand casts of
literals such as `'x' as TF.UUID` are not `any` / `unknown` casts and stay); `wrongShape` (wrong kind, missing or extra
member, `null`): each value `untyped(...)` at setup, judged by 8a's native rule. A valid sample with an extra key goes
through the helper too (the excess property check refuses it typed). Serialization: `values: T[]`; deserialized
expectations typed by the decoder's result. A case over `never` (symbol roots) has no sample: it is `factoryThrows`.

**5. Two forms side by side.** The old untyped form stays until 8f1 deletes it, so later pieces convert their own
tables. Solution: the runners accept both entry kinds for the transition (an old case is wrapped by a shim the runner
owns, typed `unknown`, which is exactly the boxing the later pieces remove); 8f1 deletes the shim with the old form.

**6. The tools that read serialization fixtures.** The registration call wraps the case object literal. Solution:
`extract-fn-bodies` and the JS serialization bench read through exactly one call around the literal (on the AST),
the registration returns the same object with its closures added so `caseObj.getTestData()` still works, and the
suite's agent doc shows the new shape. Part 9's stage reads the same shape (its plan strips cases, thunks and
`satisfies` at AST nodes; it re-checks against this).

**7. Parse files are not tables.** They loop over mixed input lists (`['', 'hello', 123, true, null, {}, []]`).
Solution: valid inputs typed as the parse input (the wire type after part 5), wrong-kind inputs `untyped(...)` at
setup; the oracle helpers are already generic over `T`.

## Design

### End state

- Every family harness has the typed case form: a generic registration that infers `T`, keeps the hardening contract
  (each form a thunk or `'not-supported'`), and returns a uniform entry of `() => void` form closures. The shared
  asserts take typed functions and typed samples, and apply 8a's native rule to `wrongShape`.
- This piece's tables (listed above) and parse files use it. Their ad hoc casts are gone (cast budget at zero for
  these files); wrong-shaped values come from the helper.
- Their per-case skips: Temporal names part 7's entry, and so does any `URL` case that still fails; the wrong-shape skip
  gone; any other skip either gone (passes now) or naming a registry bug and version; dynamic-roots cuts unchanged.
- Their suites' pins measured and lowered, `{}` the goal; any finding left names a registry bug with its repro.
- Their feature files typed the same way (helper for wrong values, no erased harness).
- Agent docs: the test folder's and the serialization suite's describe the typed case form.

### Stages, each leaving the lane green

1. Re-check against main; probes of Blockers 1 and 2 on three cases, built strict.
2. The typed form and the transition shim in each family harness; the tool readers (Blocker 6).
3. Convert the tables group by group (validation, serialization, cloning, then the format families), parse files,
   feature files; re-measure and lower each pin as its suite goes clean.
4. Skips and `--recheck-flags`; cast budget lowered; docs.

## Tests

The change is the tests: each suite of this piece builds strict at its lowered pin in the lane, binary and Node
agreeing, and the Node `pnpm test` run stays green with the same fixtures. Plus a type-level test (the `types/`
folder): a sample of the wrong type in a typed case fails to typecheck (`@ts-expect-error`), and a wrong-shaped sample
through the helper passes. The JS serialization bench extraction runs on one converted group.

## Docs

- Website: none in this piece (the guide page changes once, in 8g).
- Agent docs: the run-types test folder's guide (the case type, now the typed case form) and the serialization suite's
  authoring doc (the self-contained thunk rule holds; the case literal sits inside one registration call).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: no runtime behaviour change; the Node against binary comparison is the oracle.

## Out of scope

- Arrays and tuples (8c), objects, records and every circular guard suite including the format ones (8d), unions (8e),
  the rest of the tables and deleting the old form (8f1), every mock suite (8f2), the remaining feature files and the
  close-out (8g).
- Benchmark shards and staging: part 9 (it reads the fixtures typed here).
- Generator typing per kind (parts 3a to 3g); mocking internals (part 7).

## Limits

- Temporal cases, and `URL` read as a value or held in a list or `Set`, stay out of the native build while scriptc
  refuses them (registry entries).
- Cases the target refuses because the user wrote `any` / `unknown` stay out of the native build.

## Done when

- Every table of this piece and its parse and feature files use the typed case form; no ad hoc cast left in them
  (cast budget zero for those files); wrong-shaped values only through the helper, set up once.
- Their suites build strict with pins lowered to the measured value, none raised; any remaining finding or skip names
  a registry bug with its repro and scriptc version.
- The JS serialization bench and the website suite data still read the converted fixtures.
- CI green, the scriptc lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
