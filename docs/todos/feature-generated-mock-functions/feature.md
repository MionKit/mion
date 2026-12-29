---
type: feature
spec: guidelines
size: feature
status: open
created: 2026-12-26
---

# Generated mock functions: one typed mock function per type

## Size

`feature`: a new generated function family over every kind, with hooks, registered format functions, structural
rejection sampling, invalid mocks and seeded draw order. Several parts, one PR each, planned when work starts.

## Status

Open. Its blocker, the visitor contract test feature, is done (`docs/done/feature-visitor-contract-test/`): every
new Go kind walk lands under that check (labelled switch, row test, per `ts-go-runtypes/AGENTS.md`). Owner order
(2026-12-26): this feature, then the scriptc strict feature, which waits for it; that feature's part 7 (mocking
compiles statically) is re-planned against this feature's result.

## Intent

Today `createMockDataFn<T>()` runs a runtime interpreter: one walker reads the run type tree of `T` and builds a value
of any shape. Replace it with a generated mock function per type, like every other family (validate, encode, ...):
mion prints a small typed function for each type, and nested types call each other.

```ts
function mock_Address(r: MockRandom): Address {
  return {city: randomString(r)};
}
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
  (`new MockRandom(seed)` when a seed is set, else the shared native instance), then runs the type's generated
  mock function, or the walker (`mockRunType`) for a type without one.
- The walker (`packages/run-types/src/mocking/mockType.ts`) is one visitor over every kind (`mockVisitor`), plus
  helpers: object building (index signatures, `formattedObject` key bounds, `patternProperties`, `propertyNames`),
  Map and Set (`drawCollectionEntries`, shared `contains` / `uniqueItems` draw), template literal strings, Promise,
  the non-data mocks (`nonDataTypes`).
- Rejection sampling: a structural format node (`formattedArray`, `formattedObject`, ...) draws up to 32 candidates
  and keeps the first that `structuralFormatAccepts`; `contains`, `patternProperties` and `propertyNames` test
  candidates with the loose matcher (`childMatch.ts`, `childMatchVisitor`).
- With `invalid: true`, `breakMock.ts` replaces one place of the finished mock, picked by depth, and the type's own
  validator proves the result wrong.
- Format mocks: `registerMockingFunction(kind, fn)` keeps one function per kind (string, number, bigint), each a switch
  on the format name; users register their own (guide page "Format-Aware Mocks"). String formats can name a generator
  (`registerMockGenerator`, typed `(ctx) => string`).
- After the kind mock, a node with a format annotation runs its generated format transform (`fmt` family), so a mock
  of a lowercased format comes out lowercased.
- `values`: typed settings, read one level down per property / item / slot / Map key or value / Set member. A function in them
  supplies the value; settings give limits, a length, or what is inside (part 8a).
- Randomness: every draw goes through one `MockRandom`. Seeded output depends on the exact order of draws
  (`mockSeed.test.ts` pins it); native mode calls `Math.random()` live (the fuzz harness swaps it).
- Mock options: pools (`anyValuesList: unknown[]`, `objectList`, `promiseReject`), per-property and per-element tables
  (`optionalPropertyProbability[name]`, `tupleOptions[index]`, `paramsOptions[index]`), format params by name.
- The fuzz lanes use the mock generator as an oracle (every valid mock validates); the validation suites mock each
  case. Temporal has no scriptc lowering in scriptc 0.5.1 (SC2020); `new URL` builds static and runs.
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
  typed `values`, options pools and tables, non-data mocks, Promise, Map / Set, circular types.
- **Invalid mocks are not generated: the type's own validator proves them wrong** (owner, 2026-12-29). A small runtime helper breaks
  one place of the finished valid mock and keeps the first result `validate` refuses. Chosen over a second generated family:
  - the wrong value is proven by the real validator, and an own `overrideValidate` is respected;
  - TypeScript output on Node keeps invalid mocks, which typed generated code could not return;
  - a native program cannot hold a wrong value in either design.
- Seeded draw order: generated mocks keep today's seeded values (same draw order), except the approved changes below.
- **Errors** (owner, 2026-12-29): wrong options throw where they are read, anything that goes wrong while mocking throws, and both
  are the same in Node and in native programs. Contradictory rules always throw, whatever the user supplies.
- **Typed `values` instead of the hook** (owner, 2026-12-29, breaking): `{values: {age: () => 42, address: {zip: () => '1'}}}`. Each
  function names the field it answers for, so TypeScript refuses a wrong type. That static check is the only one: no check
  while mocking, no test mode. It replaces `hook` and its cursor.
  - Lost for now, accepted: one rule for many fields, keeping an optional field with a drawn value by place, going inside a
    union of objects or a rest tuple, naming the item a `contains` rule asks for, values that are no data, and the type of the
    field inside the function. The guide names the way around. Unions and non-data values can be added later without a break.
  - A type that no value can satisfy throws also when `values` answers for the whole of it, wherever the build can see it. The
    build gives it a mark of its own (8b). An answer for one field never gets round a contradiction (8a).
- Delete the runtime walker and the loose matcher when the family covers everything; the fuzz
  oracle and the suites switch to the generated functions.
- Split into parts (plan, build, PR per part) per the implement-feature skill, in the same order as any new generated
  family (owner, 2026-12-26): atomics first, then arrays and tuples, interfaces and objects, unions, recursive types,
  native types (Date, Map, Set, classes, ...), then the rest (formats, `values`, invalid mocks, ...). The visitor rule
  and the contract test labels apply to every new kind walk.

## Parts

Each part: plan, build, PR, merge, before the next starts. Until the last part, `createMockDataFn<T>()` runs the
generated function when one exists for `T` and the walker otherwise. A part ticks its line here with its PR number.

Before part 1, these land on their own: mock sites keep their format transform (merged, #935), and the walker's known wrong
values are fixed, so generated functions are compared with a correct walker. Before part 4: the JSON union arm order
survives a warm cache. Before part 7c: the date formats with bounds give right answers.

### Owner decisions

- 2026-12-26: a clear check proves that generated functions and the walker give the same values: same seed, same
  options, same sequence. It covers every migrated kind and the random types of the fuzz lanes, until part 10.
- 2026-12-26: no duplicated functionality at the end. The walker goes, and so does any second copy of a draw or
  generator that exists only to sit beside it.
- 2026-12-26, the parts below approved, one PR each, in this order. Seeded output may change only here:
  - 7a: a format transform also applies to nested values;
  - 7e: the real `validate` replaces the loose matcher;
  - 9: only mocks with `invalid: true`;
  - 8a: a bigint whose limits are the wrong way round.
- 2026-12-26, breaking changes approved:
  - 6: a class registered with `registerClassSerializer` mocks as a real instance, on Node too: random properties, the class is
    built, the properties are set. One with its own `serialize` that cannot be built empty throws and names the `values` option;
  - 10: `createMockDataFn(schema)` throws when the type is only known at run time;
  - 10: a wrapper must declare the public marker `InjectTypeFnArgs<T, 'mock'>` (part 1 adds it), or it throws;
  - 10: `MockOptions.random` is removed.
- 2026-12-26, kept: `generate` for the user's own functions, with its bytes in every app that mocks. A cached build checks
  edited `mockSamples` for mocks only.
- 2026-12-26, later, each its own decision: a wrong value for every member of a union in an invalid mock, an honest type for
  invalid mocks, and huge mocks of recursive types with a list minimum. Decided on 2026-12-27 instead of later: past the
  depth limit a required place throws, and a union takes its arm that ends soonest (part 5).
- 2026-12-29, for part 10:
  - A: what cannot work in a strict native program (`target: 'scriptc'`) is a clear error there. Node keeps the working mock, generated;
  - B: a build error silenced with `@mion-downgrade-error` is the developer's own problem. Least code, no special texts, no equal behaviour
    with the walker. It only must not crash the compiler;
  - C: the correct reading wins, and seeded values may change for it. A rewrite runs once, a time limit is read as `validate` reads
    it, half of a surrogate pair is drawn as written, a `mockSamples` of the wrong type is a build error. A Temporal limit
    with a part its type does not use (a calendar, a time on a `PlainDate`) is a build error too;
  - D: Node never throws only because a native program cannot do it. It throws for wrong options, or when no valid value exists. A native
    gap is a limit in the native guide or a scriptc bug;
  - E: `MockOptions.maxStackDepth` goes with `MockOptions.random`. An own `overrideFormatTransform` keeps mocking right on Node.

Every part that covers a kind also: adds it to the walker parity suite, moves its shape over in the type fuzz smoke
test, and raises the `nondata` fuzz floor (part 1 adds all three), so random types prove the generated function ran.

1. **Family foundation and atomics**: the Go mock family modelled on the closest family, the typed signature and
   options binding, random draws as pure registered helpers, `createMockDataFn` picking the generated function,
   every atomic kind (string, number, bigint, boolean, literals, template literals, enums, null, undefined, symbol,
   any / unknown / never / void). `complex`. done (#943).
   `docs/done/feature-generated-mock-functions/part-1-family-foundation-and-atomics.md`
2. **Arrays and tuples**: lengths and bounds, optional and rest elements, `tupleOptions` /
   `paramsOptions`, the nested collection shrink, nested calls. Circular types stay on the walker until part 5. `complex`. done (#948).
   `docs/done/feature-generated-mock-functions/part-2-arrays-and-tuples.md`
3. **Interfaces and objects**: properties, optional presence and `optionalPropertyProbability`, index signatures,
   object literals, class-less interfaces, methods skipped or mocked as today. `complex`. done (#952).
   `docs/done/feature-generated-mock-functions/part-3-interfaces-and-objects.md`
4. **Unions and intersections**: arm pick, literal unions, discriminated unions, nested unions. `complex`. done (#954).
   `docs/done/feature-generated-mock-functions/part-4-unions-and-intersections.md`
5. **Recursive and circular types**: depth bounds, self and mutual references between generated functions. `complex`. done (#964).
   `docs/done/feature-generated-mock-functions/part-5-recursive-and-circular-types.md`
6. **Native types**: Date, Map, Set, user classes, Promise (`promiseReject`), Temporal, URL, the non-data mocks,
   `objectList` / `anyValuesList` pools. `complex`. done (#967).
   `docs/done/feature-generated-mock-functions/part-6-native-types.md`
7. **Formats**, split in five (planning, 2026-12-26: too much for one PR), merged in this order:
   - 7a. **Value formats, the registry seam, the transform**: string, number and bigint formats, formatted URL, functions
     from `registerMockingFunction`, the format transform, formatted index signature keys. `complex`. done, in two PRs:
     - 7a1. A transform applies to strings below the root, in today's mocks. done (#968).
     - 7a2. The generated functions. done.
       `docs/done/feature-generated-mock-functions/part-7a-value-formats-registry-and-transform.md`
   - 7b. **String generators and sampling failure**: built-in and registered generators, fitting to length and
     characters, the union's next arm after a sampling failure. `complex`. done (#971).
     `docs/done/feature-generated-mock-functions/part-7b-string-generators-and-sampling-failure.md`
   - 7c. **Bounded dates, times and Temporal**: string date and time formats, bounded `Date`, bounded Temporal. `complex`. done (#970).
     `docs/done/feature-generated-mock-functions/part-7c-bounded-dates-times-and-temporal.md`
   - 7d. **Structural bounds**: `formattedArray` / `Object` / `Map` / `Set`, `uniqueItems`, `closed`, min and max
     properties, the 32 attempts. `complex`. done (#972).
     `docs/done/feature-generated-mock-functions/part-7d-structural-bounds.md`
   - 7e. **Key rules and `contains`**: `contains`, `patternProperties`, `propertyNames`, without the loose
     matcher. `complex`. done (#973).
     `docs/done/feature-generated-mock-functions/part-7e-key-rules-and-contains.md`
8. **Typed `values`** (was: hooks), in two parts, in order:
   - 8a. **The API**: `values` replaces `hook`, its types, the option checks, on the walker. Breaking. `complex`. done (#975).
     `docs/done/feature-generated-mock-functions/part-8a-typed-values.md`
   - 8b. **Generated**: the mock functions take `values` themselves. `complex`. done (#977).
     `docs/done/feature-generated-mock-functions/part-8b-generated-values.md`
9. **Invalid mocks**: one place of the valid mock broken by a runtime helper, proven wrong by the type's own `validate`. The invalid
   walker goes here. `normal`. done (#976).
   `docs/done/feature-generated-mock-functions/part-9-invalid-mocks.md`
10. **Delete the walker**, in two parts, in order:
    - 10a. **Every shape has code**: the last shapes and readings that still reach the walker, build errors, the frozen table of
      seeded values. `complex`. open. `part-10a-every-shape-has-code.md`
    - 10b. **Delete**: the runtime walker and the loose matcher removed; fuzz oracle and suites on the generated functions; guide
      page and generated files table. `complex`. open. `part-10b-delete-the-walker.md`

## Follow-ups

Wrong mocks that are known and not fixed yet, checked on 2026-12-27. Each has its own todo in `docs/todos/`. Until its fix lands, the
generated functions give the same wrong value as the old code, on purpose: the two are compared.

| Todo                                                    | Wrong today                                                              | When                               |
| ------------------------------------------------------- | ------------------------------------------------------------------------ | ---------------------------------- |
| `mocks-of-recursive-unions`                             | a recursive type with a list minimum can get huge                        | after part 10, waits for the owner |
| `mocks-leave-out-an-empty-property-name`                | the mock of `{'': string}` lacks `''`                                    | with part 10                       |
| `date-bounds-leftovers-1-mock-reads-bounds-differently` | five rare spellings of a date limit                                      | after part 10                      |
| `date-bounds-leftovers-3-layouts-with-a-gap`            | a limited date-time whose layout has no day or hour: about 1 in 15 wrong | after part 10                      |
| `date-times-with-fractions-and-offsets`                 | `.5` seconds read as 5 ms, for `validate` and mocks alike                | after part 10                      |
| `template-joined-to-a-string-format`                    | `` `id-${string}` & TF.String<{maxLength: 6}> ``: nearly all wrong       | after part 10                      |
| `record-key-formats-are-never-checked`                  | keys of `Record<TF.Email, number>` are no emails                         | after part 10                      |
| `invalid-mock-wrong-value-for-every-union-member`       | `invalid: true` on a type that accepts everything gives a valid mock     | after part 10                      |
| `uppercase-text-types-accept-any-value`                 | the mock of `Uppercase<string>` can be any value                         | after part 10, waits for the owner |
| `scriptc-mock-and-brand-differences`                    | a symbol and an enum index past the end differ in native programs        | after part 10                      |
| `small-finds-of-the-generated-mocks`                    | `Infinity` for huge limits, and other small ones, not run again yet      | after part 10                      |

After part 10 there is one place to fix instead of two. The owner picks which ones to build and in what order.

## Docs

The mocking guide page (`container/website/content/02.runtypes/02.guide/07.mocking.md`) and the generated files table
(mock functions become compiled per-type functions in `<genDir>/types/*.ts`). Before opening each PR, run the
simplify-docs pass (`docs-simplifier`) over every touched page and example and the simplify-comments pass over every
touched source file, each committed on its own.

## Done when

- Every `createMockDataFn<T>()` runs a generated, typed mock function; the runtime walker is gone.
- Every mocking feature of today still works, each with its tests; fuzz lanes green with the generated oracle.
- The TypeScript output of the family holds no `any` / `unknown`.
- A mock that throws in Node throws in a native program, and the other way round, or the difference is a row the owner accepted.
