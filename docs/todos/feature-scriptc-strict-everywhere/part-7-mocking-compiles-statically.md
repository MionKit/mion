---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 7: what is left of mocking compiles statically

## Size

`complex`: one PR over the mock library, the mock generator and two public types. It adds one small generated function
per `values` type and two modules left out of the native build. It stays a part of its own: the mock library, not the
runtime library of part 7b1, holds most of the findings, so there is nothing to merge away.

## Problem

Every type has a generated mock function, and its text is typed. The library around it is not: options, `values`, the
registry and the `invalid` step still handle `unknown`. scriptc then compiles them to its slow dynamic tier, and a
strict build fails.

```ts
interface User {name: string; age: number}
const made = createMockDataFn<User>()({mock: {seed: 1}});
```

This program alone, with no test runner, has 52 functions on the dynamic tier. Many of them are only a spread: one
untyped read by a computed key makes scriptc compile every method of every class in the program dynamically,
`MockRandom` first.

## Context

### Status and order

- Blocked by the order of the feature: it comes after part 6 and before part 7b1. The features it needs (generated
  mocks, visitor contract, optimised generated code) are merged.
- Mocks hold only data by then (owner, 2026-12-30), see the umbrella's Follow-ups: built before part 1b. Functions,
  symbols, promises, `RegExp` and buffers are never mocked. The options `nonDataTypes` and `promiseReject` are gone, and
  so are `random.symbol()` and `random.regExp()`. The `any` pool holds only data, still 23 values.
- The numbers below were measured before that change.
- The build session re-measures first (stage 1): parts 3f, 5 and 6 change the numbers below.

### How a mock is made today

1. The build writes one mock function per type, family `mk`: `(c: MockCall, v?: MockAnswer<T_x> | V_x) => T_x`. `T_x`
   is the generated type of the value, `V_x` of its settings. `c` carries the random source, the options and a few
   helpers. Neither `any` nor `unknown` is in its signature.
2. `createMockDataFn` finds that function by type id, through an `unknown` lookup, and returns a closure.
3. Each call merges the options (call over factory over defaults), checks them, reads `values`, makes the random source
   and calls the function.
4. `values` is read by one shared reader that walks an `unknown` by key names. It refuses wrong shapes and wrong
   numbers, makes a copy, and later finds the place to name in an error (`values.home.age`).
5. The registry holds what the user registers at run time: one function per kind (`registerMockingFunction`) and named
   string generators (`registerMockGenerator`).
6. With `invalid: true` a last step breaks the finished mock and asks the validator whether the result is wrong.

### What the strict pins hold today (measured 2026-12-30, main `ce9995ede`, scriptc 0.5.1)

Pins on main are exact. `SC6107` counts dynamic functions, `SC6001` counts conversions that copy.

| Group of the SC6107 pin | `MockInvalid` | `MockClass` | `MockRules` | `inlineFactoryCalls` | Owner |
| --- | --- | --- | --- | --- | --- |
| The `invalid` step | 13 | 17 | 11 | 13 | this part |
| Options, lookup, `createMockDataFn` | 3 | 3 | 3 | 3 | this part |
| String generators' params | 5 | 5 | 5 | 5 | this part |
| Registry, `values`, the `any` pool | 5 | 5 | 5 | 5 | this part |
| Draw functions, `MockRandom` spread | 26 | 27 | 17 | 11 | this part and part 6 |
| Validators and their spread | 0 | 0 | 18 | 21 | part 5 (typed inputs) |
| Class handler, run type data module | 0 | 1 | 1 | 1 | parts 3f and 7b1 |
| Native test runner | 3 | 3 | 3 | 3 | part 6 |
| The test file itself | 1 | 2 | 0 | 0 | the suite |
| **Pin** | **56** | **63** | **63** | **62** | |

- The spread lands on whichever dynamic line comes first, so its row and the validators' row are not a clean split.
- `SC6001` is 2 in every suite, both from the options merge. `inlineFactoryCalls` has 2 more in the test file.
- Functions on lines with a `scriptc-allow` mark are not in a pin. `MockInvalid` has 91 more of them: 73 in the entry
  walker and the runner (part 6), 8 in rtUtils and 3 in the class registry (part 7b1), 7 in the test file. The mock
  library itself has two marked lines: the class instance function (Design 3) and the narrowing (Blocker 5).

**What typing the mock library gives.** The forms of the Design were tried by hand on kept build output:

| Program | Before | Mock library typed | What is left |
| --- | --- | --- | --- |
| The `User` program above, no runner | 52 | 1 | the default pool of `any` values |
| `scriptcStrictMockInvalid` | 56 | 33 | the `MockRandom` spread, now caused by the runner |
| `scriptcStrictMockClass` | 63 | 37 | the same |
| `scriptcStrictMockRules` | 63 | 41 | the same, plus validators that take `any` |
| `inlineFactoryCalls` | 62 | 39 | the same |

`SC6001` falls to 0 (2 in `inlineFactoryCalls`). So there are two causes, and each one alone keeps `MockRandom`
dynamic: the mock library and the native runner. Part 6 types the second. Two caveats: `values` was cut out for the
table and tried in small programs only (Blocker 1), and the `invalid` step was replaced by a throw (Blocker 2).

The steps on the `User` program, one after another: without the `invalid` step 35, the impossible flag typed 34, the
`any` draw typed 33, generator params typed 31, `isRegex` read by name 30, **`values` not read by key 5**, the
params' rules read by name 3, options merged field by field 2, `pattern` given one shape 1.

**How to check again:**

- Pins: run the strict suites lane for one suite. `scriptc coverage --strict --tier static-only --print diagnostics`
  on the kept output gives the same counts in two seconds, `scriptc coverage --explain-dynamic` lists each function.
- Split: put a `scriptc-allow SC6107` mark on one line at a time and take the drop.
- Vitest wipes the generated folder, so copy the output right after the native build.

### Every `any` and `unknown` left

| Where | What | Typed form |
| --- | --- | --- |
| Options | the partial options cast before the merge | merge field by field (Design 1) |
| Options | pools `anyValuesList`, `objectList` | types stay, see Design 1 |

| `values` | the reader, its copy, the place search | rows listed by generated code (Design 2) |
| `values` | the option is `any` for a type nobody knows | stays on the public type only (Design 2) |
| `createMockDataFn` | lookup result, closure, injected id, cast to the public type | typed entry (Design 2), id: part 6 |
| `createMockDataFn` | run type `flags` and `kind` | typed members (Design 4) |
| `invalid` | the whole step, the validator lookup | not in the native build (Design 3) |
| Registry | the answer of a registered function | typed for text and number kinds, `unknown` for the others (Design 4) |
| Registry | the transform lookup | a typed call of the transform's entry (Design 4) |
| Registry, generators | params read as a record of `unknown` | the string params type (Design 4) |
| `MockRandom.any` | list and result | left out natively, a call without a list throws (Design 1) |
| Draw functions | caught errors in the union retry and the rule retry | `Error`, narrowed in the catch (Design 4) |
| Draw functions | build a class instance member by member | not in the native build (Design 3) |
| Draw functions | narrow a drawn value with a validator | a registered scriptc limit (Blocker 5) |

| Generated text | validators called by rules take `any` | part 5 |

### What a native program still cannot mock

| Refused or left out | Why | This part |
| --- | --- | --- |
| `Map` or `Set` in a type that holds itself, or of a class with a private member | scriptc bug 33 | nothing |
| `Set` item or `Map` key of `undefined` | scriptc bug 35 | nothing |
| `Set` or `Map` that a rule turns into another type | scriptc bug 36 | nothing |
| A class with its own `serialize` | the generated value type holds data only | nothing: a clear error today |

| `invalid: true` | a typed value cannot hold a wrong one | one clear error always (Design 3) |
| A `URL` run type | its data module reads `globalThis.URL`, which scriptc refuses | **fixed here** (Design 5) |
| `URL[]`, `Set<URL>` | scriptc refuses the type (`SC2009`) | registry entry |
| Any Temporal type | scriptc refuses the type, and has no `Temporal` at run time | registry entry |

The many mock cases that run on Node only are mostly async cases with a native twin, not gaps. Rows 54, 62, 72, 73, 83,
84, 85 and 104 of the small finds list touch mocks. The owner decides on them later and they are not planned
here, with one overlap: the merge of Design 1 no longer hits the bug of row 62.

### Owner rules that hold

- Nothing stays on the dynamic tier by choice. Exceptions: a registered scriptc bug with a repro, an external spec, or
  one the owner listed.
- What does not work natively gives a clear error there. Node never throws only because scriptc cannot do something.
- Same behaviour on Node and native. Pins only go down. No seeded value changes without the owner's OK.
- Code that never runs natively is left out through the `scriptc` import condition. That is not an exception.
- `values` gives "only the static type guarantee": the type of an answer is never checked while mocking.

## Blockers

1. **Settings of `values` have no common type.** `V_User` and `V_Home` share no members, so one shared typed reader
   cannot exist. Measured with small programs:
   - a generic function that reads `v[name]` for each key does not compile (`SC1090`);
   - a generic function whose options name the public conditional type of `values` does not compile (`SC2009`);
   - a function written per type, which lists the parts by name, compiles strict with no finding, and so does passing
     settings through a type parameter of their own.

   Solution: Design 2. Rejected:
   - keep the reader and mark it: no scriptc bug forces it, and its spread costs 25 functions;
   - check only while drawing: wrong settings that are not drawn would pass, and both sides promise to throw at once;
   - drop the checks natively: `min` above `max` would behave differently there.
2. **The `invalid` step works on any value, so it has no typed form.** It also never gives a value natively: a strict
   native build loads no validator and throws, and when the program happens to hold one, the broken value fails
   scriptc's checked cast. Solution: Design 3. Rejected: a generated breaking function per type, much code for a value
   that no typed program can hold.
3. **A spread under a partial type loses fields natively.** `{...base, ...options}` with `options` a `Partial` drops a
   default whose type is `object[]`. Repro without mion, `lost` natively and `1` on Node:

   ```ts
   interface O {list: object[]; n: number}
   const base: O = {list: [{a: 1}], n: 1};
   const merge = (o: Partial<O>): O => ({...base, ...o});
   console.log(merge({}).list === undefined ? 'lost' : merge({}).list.length);
   ```

   Solution: merge field by field and test with `in`, so an option set to `undefined` still replaces the default as
   today. Checked natively. The spread bug gets a registry entry with this repro. Rejected: `??` per field, which
   ignores an explicit `undefined`.
4. **Import condition variants run in lanes without a target.** Some native passes compile without `--target scriptc`
   and would resolve the native variant while the generated code is the plain one. Solution: the rule shared with parts
   6 and 7b1: variants resolve to the plain source in a pass without the target, in the test lane and in the benchmark
   stage (`linkRunTypesPackage` in `scriptc-bench.mjs`). The first of the three parts to need it adds it. Part 8a
   deletes it in the lane, part 9 in the benchmark stage.
5. **Narrowing a drawn value to another object type** needs `unknown`, and the function that does it carries a mark
   without a bug number. A narrowed copy written member by member compiles for a flat object. Solution: stage 1 tries
   that form for the nested types the rules reach. If it holds, generated code writes it and the mark goes. If not, the
   registry entry gets a bug number and a repro. Only programs with such a rule load it.
6. **Registered functions and format transforms are in no strict suite**, so their cost is unknown. Solution: stage 1
   adds them to the new strict suite and measures first.

## Design

### End state

**1. Options.**

- One merge, field by field, typed from `Partial<MockOptions>` to `MockOptions`. No cast, no copy finding.
- The public option type becomes `Partial` instead of the recursive `DeepPartial`, which only added `undefined` values
  inside `optionalPropertyProbability`. Slot lists keep whole bags. A type-only breaking change.
- The pool types stay `unknown[]` and `object[]`. Measured: the types cost nothing, only the default `any` list and
  the draw from it do. The `any` and `unknown` kinds are refused natively at compile time, so that list never serves a
  native mock. It moves to a module whose native variant is empty.
- `random.any()` without a list throws in a native program (owner, 2026-12-30): "`random.any()` has no default list in
  a native program: pass a list, like `random.any(['a', 'b'])`." With a list it works on both sides. Node is unchanged.


**2. `values`.**

- For each settings type the build also writes a **lister**: a function that walks the settings by name and adds one
  row per part, `{path, min, max, length}`. It draws nothing and checks nothing.
- Everything else is shared and typed over rows: a limit that is not finite, `min` above `max`, a `length` that is no
  whole number, and the place to name in a later error. Texts stay as they are.
- Native errors keep today's rule: with equal settings in two places, the error names both.
- The lister sits on the type's `mk` entry, so `createMockDataFn` can run it when the factory is made, where wrong
  settings throw today. Rejected: running it inside the mock function, which would report factory settings only at the
  first call.
- It is written for `target: 'scriptc'` only, behind a capability in the target profile. Elsewhere the shared reader
  stays, since plain JavaScript callers can pass wrong shapes, and bundles do not grow. Both produce the same rows,
  and the checks after them are the same code.
- The reader that takes `unknown` moves to its own module, left out of the native build.
- `createMockDataFn` gets the function typed: its type parameters are the value type and the settings type, both from
  the typed entry. That is part 3f's rewrite of a call to the generated function's own type, extended to this family.
  An `unknown` lookup works too but costs one dynamic function per type.
- The public option type stays, with its `any` for a type nobody knows. The implementation never names that type.

```ts
// one generated lister, as an idea
function list_User(v: V_User, path: string, rows: Row[]): void {
  rows.push({path});
  const age = v.age;
  if (age !== undefined && typeof age !== 'function') rows.push({path: path + '.age', min: age.min, max: age.max});
}
```

**3. Left out of the native build**, each a module with a native variant:

- the `invalid` step with its validator lookup. The variant throws one text always: "`invalid: true` cannot run in a
  native program: a typed value cannot hold a wrong one. Run it on Node.";
- the function that builds an instance through the runtime class registry. Native mocks use the typed class handlers
  and none of the strict suites calls it. Part 7b1 leaves the registry itself out.

**4. Small typed forms.**

- A registered function answers in the type of its kind: `string`, `number` or `bigint`, or `undefined` to leave the
  draw to mion. A list, a class or any other kind does not say its type, so there the answer stays `unknown`, a listed
  exception (owner, 2026-12-30). Generated code reads it through a checked cast, as today.
- The transform of a format is called through its typed entry, which the mock function already depends on. A type with
  an overriding transform keeps the lookup by id, because the override applies only once its own call has run.
  Part 7b1 types that getter.
- Generator params are the string params type. The rules read each param by name, `isRegex` is declared, and `pattern`
  is read as `{source, flags}`, the shape its two forms share. The union of the two forms cost one function.
- The run type's `kind` and `flags` are typed. Mocks read no other open member any more.
- The two retry helpers take `Error`. The generated catch throws anything else again before the call, the same rule as
  part 7b1.

**5. `URL` and Temporal.**

- The data module of a `URL` type leaves out the class reference under `target: 'scriptc'`. Generated code never needs
  it there: `new URL(text)`, `instanceof URL` and a `URL` member all compile strict and run. So `{home: URL}` mocks
  natively.
- Two registry entries, each with a repro. `URL` as a value (`{classType: URL}`, `SC2020`) and in a list or `Set`
  (`SC2009`). Temporal: `interface A {on: Temporal.PlainDate}` is refused with `SC2009`, and
  `Temporal.PlainDate.from('2024-01-02')` compiles but throws `Temporal is not defined`. Part 8a names their ids in
  its skip reasons.

### Stages (each leaves the tree working)

1. **Measure.** Pins, split and every table above again, now that mocks hold only data. A new strict suite holds what
   no suite has: the `User` program, `values` with nested settings, a registered function, a format with a transform, a
   custom generator, a `URL` member. Settle Blockers 5 and 6.
2. **Options**: the merge, the option type, the pool module, the registry entry of Blocker 3.
3. **Native variants**: the `invalid` step, the class instance function, and the lane rule if it is not there yet.
4. **Small typed forms**: generators first, then registry, run type members and catches.
5. **`values`**: rows and shared checks on Node first, with no change of behaviour, then the lister, then the typed
   lookup.
6. **`URL` and Temporal.**
7. **Close**: lower every pin that dropped, rewrite the pin comments (one still says 147 findings over a pin of 63),
   docs, passes.

## Tests

- **Strict suites**: the four pins above and the new suite go down to what is measured. Target after part 6: no finding
  in a mock library file.
- **Merge** (Node and native): call over factory over defaults for every option, and an explicit `undefined`.
- **`values`** (Node and native): one table of wrong settings with the full error text, thrown when the factory is made
  and at a call: nested, in a list, in a `Map`, two places with equal settings.
- **Listers** (Node): for random settings, the rows of the generated lister equal those of the shared reader.
- **Lister text** (Go): one row per kind that takes settings. It extends the existing visitor that prints the settings
  type. A switch of its own needs the visitor contract test.
- **`invalid: true`** natively throws the one text, with and without a validator in the program.
- **Types**: the answer type of each registered text and number kind, right and wrong; `unknown` for a list and a class
  kind; the new option type.
- **A registered list and class function** natively: a right answer passes the checked cast.
- **`random.any()`**: natively it throws the one text without a list and draws with one; on Node both draw as today.
- **`URL`**: a member, an optional member and an answer from `values`, natively. The Node-only entries whose reason is
  the `URL` run type are looked at again.
- **Seeds**: the seeded mock suites pass unchanged.
- The marker API does not change. The typed lookup is tested with both `getRunTypeId` call shapes.

## Docs

- Native scriptc guide, existing section "Compiler Limits": the built-ins row (`URL` members work, `URL[]` does not),
  the index signature row (check whether mocking still crashes) and the mocks row.
- Same page, existing section "Native Mock Limits": the `invalid: true` row, and a new row for `random.any()` without a
  list ("Pass a list").
- Mocking guide, existing section "Mock Options": only if the text on partial options changes.
- Release note for the two type changes: partial options, and the answer types of `registerMockingFunction`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The type fuzz lanes no longer try random `values` (small finds row 109, the owner decides on it later). So this part
adds its own small check to the mock lane: random settings for a random type, and the lister gives the same rows as the
shared reader. If row 109 is built first, use its settings generator.

## Out of scope

- The native runner, the entry walker, the injected id slot: part 6.
- `getPureFn` and `getRTFn` types, the runtime class registry, other catches: part 7b1.
- Validators that take `any`, and their spread: part 5.
- `RunType`'s open members `literal`, `defaultVal`, `values`, `typeMeta`: part 8a. Mocks no longer read them.
- Unique items and key scans: part 7c. The mock library has no copy of the unique items text any more.
- Every mock suite on the strict lane: parts 8a and 8f2.

- The rows of the small finds list, and the todo on tuple brands.

## Limits

- The types in the table of refused mocks stay refused, `URL` members aside.
- Natively, settings changed at run time to hold themselves throw past the 8 levels their type allows, so the place in
  the text is deeper than on Node.
- Natively, wrong shapes passed to `values` through `any` fail with scriptc's own cast error, not with mion's text.
- Until part 5 lands its typed validators, a mock with rules keeps their findings.

## Done when

- No `any` or `unknown` in the mock library's native build, but for the kept option types, the registered scriptc
  limits and the answer of a function registered for a kind that does not say its type. No mark without a registry
  entry that has a bug number and a repro.
- The mock pins are lower and exact, `SC6001` is 0 from the mock library, and no pin went up.
- `createMockDataFn<{home: URL}>()()` runs in a strict native program.
- `random.any()` without a list throws its one text natively and still draws on Node.
- Every wrong `values` setting throws the same text on Node and natively, but for the Limits.
- No seeded value changed.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Owner questions (decided 2026-12-30)

1. **What may a function registered for a list or class kind return?** For text and numbers the kind says the type. For
   other kinds it does not:

   ```ts
   registerMockingFunction(RunTypeKind.array, () => ['x']); // answers for string[] and for {id: number}[]
   ```

   Recommendation: keep `unknown` for those kinds as a listed exception. It works natively today through a checked
   cast. The alternative is a clear native error, which takes a working thing away. Decided as recommended (owner,
   2026-12-30): `unknown` for those kinds, a listed exception; text and number kinds are typed.
2. **May `random.any()` without a list throw in a native program?** It draws from a list of mixed values that no typed
   native mock can use, and the list alone costs a dynamic function in every program:

   ```ts
   values: {note: ({random}) => String(random.any())} // Node: one of 23 values. Native: throws, pass a list
   ```

   Recommendation: yes. `random.any(['a', 'b'])` keeps working on both sides. Decided as recommended (owner,
   2026-12-30): it throws there with a clear text; Node is unchanged.
