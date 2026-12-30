---
type: fix
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-30
---

# Mocks hold only data, by the same rules as every other generated function

## Size

`complex`: one PR in Go (mock generator, new diagnostics, scriptc gaps) and TypeScript (mocking library, fuzz lanes), with
breaking changes. It removes far more than it adds. Not split: the generator, the options and the diagnostics only make
sense together.

## Problem

`createMockDataFn<T>` says it returns `DataOnly<T>`, but its value follows rules of its own. With default options, on
main today:

```ts
createMockDataFn<{a: number; s: symbol}>()(); // {a: 5, s: Symbol(x)}      the type says {a: number}
createMockDataFn<{a: number; p: Promise<string>}>()(); // {a: 5, p: Promise}
createMockDataFn<{a: number; r: RegExp}>()(); // {a: 5, r: undefined}      a key that should not be there
createMockDataFn<{a: number; b: Uint8Array}>()(); // {a: 5}                right
createMockDataFn<RegExp>()(); // undefined, though createValidateFn<RegExp>() is a build error and throws
```

The option `nonDataTypes: true` adds functions, `RegExp` and buffers on top. So the generator has two sets of union
arms, casts through `unknown`, options that no data type reads, and native limits that exist only for values nobody can
validate or send.

## Context

### Owner decision

2026-12-30: "the mock should be also dataOnly, so functions and other stuff wont be mocked, following exact same rules
for data onky as any otger fucntion". Built on its own, before the scriptc work that types the mocking library, which
gets simpler by it.

Repo rule that applies: a removed thing leaves no trace. No alias, no warning, no test for the old names.

### How the other functions decide (checked in the code and by running it, 2026-12-30)

Two shared answers in the reflection package: what one type is (the Go mirror of `DataOnly<T>`), and what a whole value
is, a container of non-data included. Every family reads them. The rules, which mocks must copy:

| Position | Rule of the other functions |
| --- | --- |
| Root: `symbol`, function, callable interface, `Promise`, `RegExp`, buffer, `Error`, `Blob` | build error, and it throws when created |
| Root: a union with no data arm, or an object, class or record with only non-data members | build error (all members skipped), and it throws |
| Member, required or optional, that is or holds non-data: `symbol`, `symbol[]`, `{s: symbol}` | left out, with a note |
| Method, call signature, static, symbol key, `__proto__` | left out, with a note |
| Array item, tuple slot (optional and rest too), `Set` item, `Map` key or value | cannot be left out: the whole container is non-data, so the member that holds it goes, and a root throws |
| Record value, symbol index signature | the index signature is left out |
| Union arm | the arm is left out |
| Class | like an object. A platform class (`Error`, `Blob`, a buffer) is non-data as a whole |
| Any depth | the same rules, no depth limit |
| Type that holds itself | the loop counts as data, its other members decide |
| `any`, `unknown` | data |
| `{}` written so | data |

With `onlyDataTypes` on (the default) every non-data place below the root is a build error already, for mocks too. Only
a non-data root is silent for a mock today.

### Where the families differ, and what a mock does

| Case | Families | Mock |
| --- | --- | --- |
| `never` at the root | `validate` compiles a check that always fails. The JSON functions are a build error and throw | as the JSON functions: a value is asked for and none exists |
| Non-data below the root | `removeUnknownKeys` passes it on by reference. The others drop it | dropped: a mock has no input to pass on |
| Non-data root of `createFormatTransformFn` and the JSON schema | no diagnostic | the diagnostic, as the validator has it |
| `{list: symbol[]}`, `{b: {s: symbol}}`, `{e: Error}` | the functions drop `list`, `b` and `e`. The type `DataOnly<T>` keeps `never[]`, `{}` and the shape of `Error` | dropped, as the functions do. A type cannot do better, a known limit |
| `{a: string; n: never}` | accepts `{a: 'x'}` | throws, as today: see the owner answers |

## Blockers

1. **Fuzz lanes and tests get their non-data values from mocks.** With `nonDataTypes: true` the mocks feed real
   functions, symbols and promises to validators and encoders, to prove that those are dropped and never read. Solution:
   a test-only helper adds them to a data mock (Design 5). Rejected: keep the option inside the library for tests, since
   then the generator keeps every second path.
2. **A type with no data needs a diagnostic of its own.** A mock site loads the type's validator, so the validator's
   error could stand in. Rejected: under scriptc no validator is loaded, and "can never be validated" is the wrong text on
   a mock. Solution: an own `mock` area with the same codes as `validate`, plus the root code for `never` that the JSON
   functions have. The validator a mock loads stays silent at a mock site, or one mistake is reported twice.
3. **The `any` pool holds two values that are no data**: `Symbol('hello')` and `/abc/`, 2 of 23. Taking them out would
   move every seeded `any`. Solution: swap each for a data value at the same position, so only draws that hit one of the
   two change.
4. **Key rules count non-data keys.** `validate` counts every key of a value, `run` included. A mock no longer has that
   key, so `TF.FormattedObject<{a: string; s: symbol}, {minProperties: 2}>` has no mock: it throws the error of an
   object whose key rules no try meets, the same as `{a: string}` with that rule. A decoded JSON value of this type is refused too. Correct, and listed as breaking.

None other found. Checked: the public type `MockTypeFn<T>` already answers `DataOnly<T>`; the type of `values` already
refuses a function, symbol or `RegExp` field; how the instance of a registered class is built does not change.

## Design

### End state

1. **One rule.** The mock generator asks the two shared answers, like every family, and has no non-data path. A kind that
   is no data is refused in its switch arm. A member goes through the shared "drop this member" step, which also writes
   the note. A dropped member leaves nothing: no key, no draw, no field in the settings type of `values`. A union has one
   list of arms. No cast through `unknown` for a value without a type.
2. **Diagnostics.** Root errors: `mock-non-data-root`, `mock-symbol-root`, `mock-function-root`,
   `mock-all-members-skipped-root`, `mock-never-root`. Notes for a dropped member: the ones `validate` has (function,
   method, static, symbol key, union member, non-data), with the shared `__proto__` note. `createMockDataFn<RegExp>()`
   stops the build, and throws when created, with the text of the diagnostic.
3. **No value can satisfy it** stays what it is for `{a: never}` and contradicting rules: it throws at the call. A
   non-data place never makes a type impossible: `{a: string; p: Promise<never>}` mocks `{a: 'x'}`.
4. **Rules over non-data.**

   | Rule | Mock |
   | --- | --- |
   | `contains` with a type that is no data | throws: no value can satisfy it |
   | `contains` with an object that has a non-data member | the item is drawn without that member |
   | `patternProperties` with a value that is no data | that pattern draws no key. Today it draws one, which the validator refuses |
   | Index and pattern keys | never named like a declared member, a dropped one included |
   | `minProperties`, `maxProperties`, `propertyNames` | count and check only keys that are written |

5. **Test helper.** `plantNonData(runType, mock)` in the fuzz folder fills a data mock with real non-data, put
   back: a function, symbol, `RegExp`, settled `Promise` or buffer at each dropped member, a symbol key, a method, and
   sometimes a dropped arm in a union's place. It has its own walk, on the member and arm helpers of the `DataOnly<T>`
   oracle. No promise it makes rejects, so the "ignore orphan rejections" helper goes too.

### What goes away

| Area | Gone |
| --- | --- |
| Options | `nonDataTypes`, `regexpList`, `symbolName`, `symbolLength`, `symbolCharSet`, `promiseTimeOut`, `promiseReject` |
| Library | the draws of functions, symbols and `RegExp`, `random.symbol()`, `random.regExp()`, the `RegExp` pool, the promise timer, "Mock is disabled for non-serializable types", the error for `values` on a field that is no data |
| `invalid: true` | the case "no validator: replaced whole" for non-data. Such a type no longer has a mock |
| Generator | both arm lists of a union, hidden keys, the unique symbol constant, `Promise` and buffer drawing, symbol index keys |
| scriptc gaps | bare non-data, a union of non-data, a required member that loses its list, key rules beside a dropped member |
| scriptc registry | `promise-rejects-an-error-only` (bug 34, with its repro), `mock-arm-its-type-lacks`, `mock-count-of-a-dropped-key`, `undefined-cast-to-a-member-type`, with their capabilities. `undefined-or-regexp-collection-key` (bug 35) keeps only `undefined`, in its name and repro too |

What stays: `paramsOptions` (the parameters of a function are data), `anyValuesList` and `objectList`, every other
option, the scriptc gaps of `Map` and `Set`, own `serialize` and `undefined` collection items. A class registered with
`registerClassSerializer` keeps its own methods and its own `RegExp` or `Promise` member: the mock no longer overwrites
them.

**`values` for a field that is no data.** TypeScript refuses it, as today. Only a platform class such as `Error` slips
through, since the type sees an object: it is then ignored like a misspelled name, and the build already reports the
field.

### Seeded values

A type that holds only data keeps every seeded value. What moves is only this:

| Type | What changes under a seed |
| --- | --- |
| Data only, no `any` or `unknown` | nothing |
| A method, or a required function or buffer member | nothing |
| A required `RegExp` or `Promise` member | its key goes, all other fields stay |
| A union that loses an arm | nothing: today's default already leaves the arm out, and the pick is still drawn |
| A `symbol` member, or a member with a list, `Map`, `Set` or tuple of non-data | the key goes, and the fields after it move, since that draw is gone |
| A symbol key, a `__proto__` key, a symbol index signature | the same |
| An optional member that is no data | the key goes, and the fields after it move, since "present or absent" is no longer drawn |
| `any`, `unknown` | a draw that hit the symbol or the `RegExp` of the pool, about 2 in 23 |

Measured on 2026-12-30 over 100 seeds, comparing `T` with `DataOnly<T>`. The rule after the change: a dropped member is
as if it was never written, so both give the same value. Keeping the draw of an optional dropped member was looked at
and rejected: it keeps a few seeds of types that hold non-data, and leaves dead code in every such mock.

Of the 769 mock cases of the test suites about 55 hold non-data and 16 hold `any` or `unknown`. All others must keep
their recorded result.

### Breaking changes, for the PR

| Before | After |
| --- | --- |
| `createMockDataFn<symbol>()` gives a symbol, `<Promise<X>>` a promise, `<RegExp>` and `<() => void>` `undefined` | build error, throws when created |
| `createMockDataFn<symbol[]>()`, `<[number, symbol]>`, `<Map<string, Promise<X>>>` mock | build error, throws when created |
| `createMockDataFn<never>()` builds, and throws at the call | build error, throws when created |
| `{a: number; s: symbol}` mocks `s`, a symbol key or a promise member | the key is left out |
| `{a: number; r: RegExp}` mocks `{a: 1, r: undefined}` | `{a: 1}` |
| `{mock: {nonDataTypes: true}}` and the six other options | unknown option, a TypeScript error |
| `random.symbol()`, `random.regExp()` in a `values` function | gone |
| `registerMockingFunction(RunTypeKind.function, fn)` answers for a function, symbol, `RegExp` or promise member | never asked, the member is left out |
| `TF.FormattedObject<{a: string; s: symbol}, {minProperties: 2}>` mocks | throws "Cannot mock a structural format: 32 candidates all failed the formattedObject constraints. Supply its values with the `values` option, so that they satisfy them.", as `{a: string}` does today |
| A few seeded values | see the table above |

### Stages, each leaving the tree working

1. The test helper, with every fuzz lane and test that needs non-data values moved to it. The option still exists.
2. The `any` pool swap.
3. The diagnostics, and the generator on the shared answers. The options do nothing from here.
4. The removals: options, library draws, gaps, registry entries, capabilities, old tests.
5. Docs and recorded results.

A changed function body raises the disk cache format version, once, in stage 3.

## Tests

- **Rules**: the diagnostic grid that puts every non-data kind at every position gets the mock as a family, and the test
  that every family's root agrees with the shared answer loses its exception for mocks. So a mock cannot leave the
  shared rules again.
- **Values**: one case per row of the rule table, checked by the type's validator and by "no key of a dropped member",
  over many seeds, in both call shapes (`createMockDataFn<T>()` and `createMockDataFn(value)`). Class, nested, recursive
  and key rule cases included.
- **Root**: for each root kind, the build error, and the throw when created, in both call shapes.
- **Seeds**: the recorded results are written again. The diff may name only cases that hold non-data, `any` or
  `unknown`. The PR lists them.
- **`T` and `DataOnly<T>`**: the same seed gives the same mock where only object members are dropped.
- **Deleted, since their subject is gone**: the promise timer, the transform inside a promise, mocks of callables under
  `uniqueItems`, symbol index keys, the symbol and `RegExp` draws. That `uniqueItems` compares functions and symbols by
  reference stays checked on values written by hand.
- **Native**: the test of what a native program cannot mock loses the rows that go, and the suites that skip a case for
  a symbol or promise lose the skip.

## Docs

- `container/website/content/02.runtypes/02.guide/07.mocking.md`: existing section "Mock Options", the rows of the seven
  options go, and one line says that a mock holds only data, like the other functions. Existing section "Generating
  Invalid Data", the row of types with no validator goes.
- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Native Mock Limits": the rows
  of a bare `RegExp` or function, a union of non-data, a required field with non-data items, key rules beside a method
  and `nonDataTypes: true` go. The `Set` and `Map` row keeps `undefined` only. The text above the table counts rows.
- The generated diagnostics pages, by codegen, with the new `mock` section.
- `docs/FUZZING.md` and the fuzz README: where the non-data lane gets its values.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

- **Non-data lane**: the same random types, values from the helper. Every check it has stays: encoders drop or throw a
  reported code, both round trips agree, `DataOnly<T>` agrees with the Go answer. A counter fails a run where the helper
  planted too little, so the lane cannot pass on data alone.
- **Stronger than today**: the validator must accept the mock of **every** type, not only of a mock made without
  `nonDataTypes`.
- **New rule**: the mock site joins the check that a build error means a throw, and a throw means a build error.
- **New rule**: `T` and `DataOnly<T>` give the same mock for one seed, on types that lose only object members and hold
  none of the known gaps of the type. Left out too: a type that holds itself, and a type with inherited members, which
  `DataOnly<T>` lists in another order.
- The lane that compares two builds of mion and the clone lane take the helper for their streams with non-data.

## Out of scope

- The behaviour of `never` members in validators and `DataOnly<T>`: open owner decision of its own.
- `ReadonlyMap` and `ReadonlySet` count as non-data in every function. The mock now says so at build time; making them
  data is another change.
- Typing the mocking library for the strict scriptc build.

## Limits

- `DataOnly<T>` keeps the shape of a platform class such as `Error`, so TypeScript shows a member the mock does not have.
  The build reports it.
- `DataOnly<T>` leaves everything under a counted list or record as it is. The mock drops the non-data there.
- A pool the user gives (`anyValuesList: [Symbol()]`) is used as it is.
- With a cast or in plain JavaScript a removed option is ignored without a word.
- Under scriptc a `values` function for an item that is left out of a list, Set or Map is ignored without a word.

## Done when

- `createMockDataFn` gives a value of `DataOnly<T>` for every row of the rule table, and is a build error plus a throw
  for the same roots as `createJsonEncoderFn`.
- The mock is a family of the diagnostic grid and of the non-data agreement test. Only the entry of a single member, which
  nobody can ask for, has no code.
- No option, gap, registry entry or capability that only non-data used is left, and no draw is called. No text names one.
- No recorded result of a type with only data changed, and the PR lists the ones that did.
- The non-data fuzz lane passes with values from the helper, its floors as high as before.
- `pnpm test`, the Go tests and the scriptc suites pass, no strict pin raised.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Owner answers (2026-12-30)

- The plan is approved, the seeded changes of its table included. A type with only data and no `any` or `unknown` keeps
  every seeded value: this is proven, and every recorded result that moves is listed with its reason. A result that moves
  for another reason stops the work.
- A required `never` member keeps the throw "no value can satisfy it", as today:

  ```ts
  createMockDataFn<{a: string; n: never}>()(); // throws "no value can satisfy it"
  ```

  A `never` member is no non-data value to skip, it says that the object cannot exist.
- This only strips non-data. The generated data type `T_<id>` is already right and shared with the encoder, so no type is
  printed in a new way. The function draws only what its type says, the casts through `unknown` go, and the settings type
  `V_<id>` loses its non-data fields. The mock reads the shared classifiers of every other function, no rules of its own.
- The deletion is aggressive: options, draws, native gaps, registry entries, capabilities, tests and texts that only
  non-data used are gone, with no trace left.

## What shipped apart

- Three registrations called by nothing stay until this is on `main`, since the behaviour check still needs them: a todo
  of its own.
- The behaviour check mocks `DataOnly<T>`, so both compilers get the same mocks. Where `DataOnly<T>` still holds
  non-data (deeper than 12 levels, under a list or record), that type runs without mocks. The run prints how many, and
  fails over half.
