---
type: feature
spec: guidelines
size: feature
status: blocked
created: 2026-12-26
---

# Generated mock functions: one typed mock function per type

## Size

`feature`: a new generated function family over every kind, with hooks, registered format functions, structural
rejection sampling, invalid mocks and seeded draw order. Several parts, one PR each, planned when work starts.

## Status

Blocked on the visitor contract test feature (every kind switch labelled, every visitor with a row test): this family
adds new kind walks in Go and they must land under that check. Owner order (2026-12-26): visitor contract test, then
this feature (planned and built in its own session), then the scriptc strict feature, which waits for it.

## Intent

Today `createMockDataFn<T>()` runs a runtime interpreter: one walker reads the run type tree of `T` and builds a value
of any shape. Replace it with a generated mock function per type, like every other family (validate, encode, ...):
mion prints a small typed function for each type, and nested types call each other.

```ts
function mock_Address(r: MockRandom): Address { return {city: randomString(r)}; }
function mock_User(r: MockRandom): User {
  return {name: randomString(r), age: randomInt(r), home: mock_Address(r)};
}
```

Random on every call (all draws through `MockRandom`), fully typed, the exact type built directly. The dynamic
walker is deleted once the generated family covers everything (owner, 2026-12-26: "we will get rid of the dynamic
mock alternative").

Why (owner discussion, 2026-12-26): under a strict scriptc build (`--strict --tier static-only`) the walker cannot
compile. Its values have no static type, so they sit on scriptc's dynamic tier, and every strict build of code that
mocks fails (every validation suite mocks each case). Options weighed and not taken:

- **Type the walker with one closed recursive value type** (`MockValue = string | number | ... | MockValue[] |
  {[key: string]: MockValue}`), converted to `T` once per call. Named properties become dictionary keys inside the
  walker, the conversion to an interface like `User` was never proven to compile statically, and the walk stays an
  interpreter. This was the scriptc feature's first plan for mocking.
- **Keep the walker as a test-only exception and cast its value once into the real type** (with the generated parse
  function or a small typed copy). Cheaper, but the owner prefers removing the dynamic path over an exception.
- **Print random values at build time as literals.** Values must differ per call and per seed or option given at run
  time; hooks and invalid mocks cannot be computed ahead; Node and scriptc would differ. Only a call whose seed and
  options are constants could be precomputed: a possible later speed-up, not the fix.
- **Hand scriptc a source string at run time.** A scriptc binary has no compiler inside (same reason mion avoids
  `new Function` under scriptc).

## Context: how the mock generator works today

- `createMockDataFn<T>(valOrSchema?, options?)` finds the run type of `T` in the runtime cache, merges the factory
  options over the defaults once, and returns a function. Each call merges the call options, picks the random source
  (`new MockRandom(seed)` when a seed is set, else the shared native instance), then runs the walker (`mockRunType`)
  or, with `invalid: true`, the invalid walker (`mockRunTypeInvalid`). The Go resolver emits nothing for mocking.
- The walker (`packages/run-types/src/mocking/mockType.ts`) is one visitor over every kind (`mockVisitor`), plus
  helpers: object building (index signatures, `formattedObject` key bounds, `patternProperties`, `propertyNames`),
  Map and Set (`drawCollectionEntries`, shared `contains` / `uniqueItems` draw), template literal strings, Promise,
  the non-data mocks (`nonDataTypes`).
- Rejection sampling: a structural format node (`formattedArray`, `formattedObject`, ...) draws up to 32 candidates
  and keeps the first that `structuralFormatAccepts`; `contains`, `patternProperties` and `propertyNames` test
  candidates with the loose matcher (`childMatch.ts`, `childMatchVisitor`).
- The invalid walker (`mockInvalid.ts`) mocks a valid value, collects every position by walking the value with its
  node, picks one by depth, and replaces it with a value of the wrong type, copying the path.
- Format mocks: `registerMockingFunction(kind, fn)` keeps one function per kind (string, number, bigint), each a switch
  on the format name; users register their own (guide page "Format-Aware Mocks"). String formats can name a generator
  (`registerMockGenerator`, typed `(ctx) => string`).
- After the kind mock, a node with a format annotation runs its generated format transform (`fmt` family), so a mock
  of a lowercased format comes out lowercased.
- Hooks (`MockNodeHook<C>`): a caller cursor of type `C`, stepped down per property / item / slot / Map key or value /
  Set member; the hook can supply a value, bounds, a length or presence.
- Randomness: every draw goes through one `MockRandom`. Seeded output depends on the exact order of draws
  (`mockSeed.test.ts` pins it); native mode calls `Math.random()` live (the fuzz harness swaps it).
- Mock options: pools (`anyValuesList: unknown[]`, `objectList`, `promiseReject`), per-property and per-element tables
  (`optionalPropertyProbability[name]`, `tupleOptions[index]`, `paramsOptions[index]`), format params by name.
- The fuzz lanes use the mock generator as an oracle (every valid mock validates); the validation suites mock each
  case. Temporal and `URL` have no scriptc lowering in scriptc 0.5.1 (SC2020).
- History: #813 typed the options bag the walker reads; #815 removed the computed writes that made class method calls
  dynamic.
- Found by the visitor contract test planning (2026-12-26): `childMatchVisitor` throws for every `class` kind, so
  mocking `Date[]`, a user-class array or `Map<string, Date>` with a `contains` rule fails. The contract test feature
  fixes it in the walker meanwhile; the generated family must handle those cases too.

## Direction

- One new family in the Go resolver, emitted through the code node tree like the other families, typed from the start
  (no `any` / `unknown` in the TypeScript output, the strict scriptc rules), JS and TS printed from the same tree.
- **Model it on the closest existing family** (owner, 2026-12-26): find which generated family the mock family is
  most like (for example an encoder, which walks a typed value and builds a new one, but here building random values
  instead of safe JSON) and use it as the guide for the emitter's structure, its dependencies between types, its typed
  signatures and its tests. The planning session picks the family and says why.
- **Random helpers become pure functions** (owner, 2026-12-26): the random draws generated code calls (a random
  number, string, length, pick, the format generators) move to pure functions, the way generated code already calls
  shared helpers, so each generated mock calls typed, registered functions and keeps one draw order.
- `createMockDataFn<T>()` keeps its public shape; it returns the generated function bound to the options.
- Everything the walker does today has a generated form: every kind, formats and registered format functions,
  generators, structural rejection sampling, `contains` / `uniqueItems` / `patternProperties` / `propertyNames`,
  hooks with typed cursors, options pools and tables, invalid mocks, non-data mocks, Promise, Map / Set, circular
  types.
- Seeded draw order: decide in planning whether generated mocks keep today's seeded values (same draw order) or the
  seeded values change once (a listed behaviour change). Owner question.
- Delete the runtime walker, the loose matcher and the invalid walker when the family covers everything; the fuzz
  oracle and the suites switch to the generated functions.
- Split into parts (plan, build, PR per part) per the implement-feature skill, in the same order as any new generated
  family (owner, 2026-12-26): atomics first, then arrays and tuples, interfaces and objects, unions, recursive types,
  native types (Date, Map, Set, classes, ...), then the rest (formats, hooks, invalid mocks, ...). The visitor rule
  and the contract test labels apply to every new kind walk.

## Docs

The mocking guide page (`container/website/content/02.runtypes/02.guide/07.mocking.md`) and the generated files table
(mock functions become compiled per-type functions in `<genDir>/types/*.ts`). Before opening each PR, run the
simplify-docs pass (`docs-simplifier`) over every touched page and example and the simplify-comments pass over every
touched source file, each committed on its own.

## Done when

- Every `createMockDataFn<T>()` runs a generated, typed mock function; the runtime walker is gone.
- Every mocking feature of today still works, each with its tests; fuzz lanes green with the generated oracle.
- The TypeScript output of the family holds no `any` / `unknown`.
