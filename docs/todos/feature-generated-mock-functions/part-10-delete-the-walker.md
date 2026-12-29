---
type: feature
spec: full-plan
size: complex
status: open
created: 2026-12-26
---

# Generated mock functions part 10: delete the walker

## Size

`complex`: one PR, mostly deletion (about 2,000 lines of TypeScript). It crosses the run-types library, the Go family
options and resolver demand, the tests and fuzz lanes, the scriptc lists and the docs, and it turns one group of calls
that work today into errors. No split: with the walker gone, every other piece is dead code or a stale name, and the
repo rule is that a removed thing leaves no trace.

## Problem

After parts 1 to 9 every type mocks through its generated function, but the old runtime interpreter (the walker) is
still in the package as a fallback. While it is there:

- a build or runtime mistake that loses a generated function is silent, because the walker answers instead;
- every app that mocks ships it: about 44 KB minified, 11 KB gzip, out of 107 KB / 32 KB for an app with one
  `createMockDataFn<User>()` (measured below);
- the strict scriptc build still meets untyped code, the reason this feature exists.

Goal: `createMockDataFn` runs the generated function or throws. The walker, the loose matcher, the invalid walker, the
fallback and the partial coverage option are gone, with no comment, test, list entry or doc naming them.

## Preconditions

Parts 1 to 9 are merged, part 7 in all its five pieces (7a to 7e). Two fixes landed before part 1, and this part counts
on both. No mock site loses its extra functions any more (sites of three or more types in one file, or of a type another
file already loaded). And the walker's known wrong values are fixed: among them, a probability outside 0..1
(`optionalProbability`, `optionalPropertyProbability`, `invalidLeafProbability`) always throws when it is passed, for
every type, checked once where the options are read, before any mock runs. So that check does not live in the walker and
stays as it is. Before anything else, the build session checks these facts, each a stop if false:

- Every reason a call still reaches the walker is on the list in blocker 9. Another one is a hole in an earlier part,
  reported, not filled here. The same for a mock grid cell that is still `unsupported`.
- A type whose only value is NaN, `enum Only {A = 0 / 0}`, is read and generated: the NaN check in `mock.go` is gone (part 1,
  Limits).
- `createMockDataFn` has only one condition left: "no generated function exists".
- With a temporary throw in place of the fallback, the whole test suite fails only in the places this todo lists ("Calls
  that have no generated function" and "Tests that call the internals"). Run this first: it is the cheapest proof that
  nothing else depends on the walker. Any other failure is a finding.
- The "Registration" tests below pass, run before any deletion. Until now a lost mock function only meant a silent walk
  by the walker. From here it is a thrown error in a correct program.

This plan was written against the todos of the other parts. Nothing was built yet: where a name differs, the code wins.

## Context

### The pieces, and who uses them (checked 2026-12-26)

- **Walker** (`mocking/mockType.ts`, 1,044 lines): one visitor over every kind. Used by `createMockDataFn` and the
  invalid walker.
- **Loose matcher** (`mocking/childMatch.ts`, 411 lines): used by the walker only.
- **Structural check** (`mocking/structuralFormat.ts`, 125 lines): used by the walker and the matcher. It holds its own
  copy of the unique items key function; the other copy is a pure function that validators and generated mocks use. A
  test keeps the two equal, and a comment beside the pure function names the walker as the reason.
- **Invalid walker** (`mocking/mockInvalid.ts`, 355 lines): used by `createMockDataFn` only.
- **Two kind tables in the invalid walker**, plain switches over every kind: the wrong value per kind, and which arm
  takes a candidate. Part 9 prints both from Go and leaves these two for this part to delete. The pick and the card's
  wrong value already have one copy, which generated mocks use too.
- **Which types loop, and which union arm ends soonest** (`isRecursive`, `soonestArm` and `mockSteps` in
  `mocking/recursion.ts`): used by the walker only. Go's `MockLoopIDs` and `MockSteps` answer the same for generated mocks, and a comment beside each names the other. The file goes, and so do the Go
  comment lines that name it (`mock_loops.go`, `mock_steps.go`, `refslots.go`) and the one in `mock.go` that names `takesUndefined`, and the GM3 fuzz check moves to Go's answer.
- **Helpers reached mostly through these**: Temporal mocks (315 lines, walker only), date bounds (370, walker and the
  string format mock), decimal multiple check (matcher and number format mock), string params check
  (`stringParamsAccept.ts`, matcher only after 7b). Which of them generated code still calls is known only when 7a and
  7c are merged.
- **Stays**: `createMockDataFn`, `MockRandom`, the registry, the generators and their entry point `mockFromGenerator`,
  the option types, the pure draw helpers, the hook types.

Re-check each with a search for importers.

### Public surface

`@mionjs/run-types/mocking` exports `createMockDataFn`, `MockRandom`, `registerMockingFunction`, `registerMockGenerator`
and their types, plus part 1's context type. The walker, the matcher and the invalid walker are not exported there, so
**no public export disappears**. Two public type fields exist only for the walker:

- `RunTypeMockOptions.hookCursor`, doc comment "Internal, set by the walker";
- `MockOptions.random`, doc comment "Internal, not caller-facing", how the walker carried the random source.

Both go. `seed` is the supported way to fix the output.

### Other places that know about the walker

- **Other packages**: rpc, drizzle and the examples use only the public API. The benchmarks use no mocking. The
  playground engine uses real `createMockDataFn` sites and links all their entries; only a comment names the walker.
- **Go**: the partial coverage option, comments in the site scan (one names a walker function), the reflection entry
  demand, the mock site checks, the `contains` writer and the string and number format files.
- **Exemption lists**: the devtools visitor contract test (`visitor-rows-contracts.test.ts`) exempts the walker's and
  the matcher's visitors, and its header names them. The scriptc bug registry
  (`ts-go-runtypes/pkg/target/scriptc_workarounds.json`), entry 30, lists both walker files as sites and says "the mock
  walkers write only into literals they built". `scripts/core/scriptc-suites.mjs` holds pins, title lists and JS-only
  reasons for about 15 mocking suites.
- **Comments** in the format mocks, registry, `MockRandom`, option types, credit card pure functions, runtime utils and
  several tests and fuzz files.
- **Docs**: `docs/FUZZING.md` (four mentions) and `packages/run-types/test/fuzz/README.md`. The site pages never say
  "walker".

### Tests that call the internals

These import a walker function directly, most with hand-built nodes no compiler produced:

| Test                                         | What it calls                      | What it proves                                         |
| -------------------------------------------- | ---------------------------------- | ------------------------------------------------------ |
| `checkSameValues` (part 1 on)                | walker, invalid walker             | generated output equals the walker's                   |
| `perElementOptions`                          | walker on a hand-built tuple       | `tupleOptions` / `paramsOptions` behaviour             |
| `mockInvalid`                                | invalid walker, hand-built nodes   | where an invalid mock breaks and how                   |
| `mockInvalidDistribution`                    | invalid walker's position lister   | depth odds, no mutation of the input, version mismatch |
| `mockCreditCard`                             | walker, invalid walker, hand-built | card numbers pass the validator, pinned networks       |
| `isMultipleOf`                               | multiple check and the matcher     | decimal multiples                                      |
| `respectCollectionKeywords`                  | structural check                   | the two unique items copies agree                      |
| `mockGenerators` (fuzz unit lane)            | `stringParamsAccept`               | a generated string meets its rules (one of two checks) |
| `mockSeedFuzz`, `mockSeedDeterminism` (fuzz) | walker on random hand-built graphs | same seed, same value                                  |

`core/runTypeGen.ts`, the generator of random hand-built graphs, serves only `mockSeedFuzz`.

Added after this table was written, by the fixes of the walker's wrong values (checked 2026-12-27). Every one of those fixes has a
test, and all others go through `createMockDataFn`, so they check the generated functions with no change:

- `mockNoValue`: two lines call `negativeFor` of the invalid walker, on a union no value fits. Part 9 or this part moves them to an
  invalid mock made through the public API.
- `mockDateBoundKeys`: calls the bound readers `resolveDateKey`, `resolveTimeKey` and `resolveEpochKey`. It stays while they are the
  shared helpers, else its spellings move to mocks with those bounds.

Before the deletion, list again every test file that imports the walker: later parts may have added more.

`mockSeed.test.ts` uses the public API, but its helper takes `schema: RunType<unknown>`: see below.

### Calls that have no generated function

Probed 2026-12-26 with a production Vite build, one call shape per build: does the site get the functions a mock needs?
Re-check by giving the same probes a `Lowercase<…>` type and looking for a lowercased mock.

They keep working:

```ts
createMockDataFn<User>();                    // static type
createMockDataFn(TF.lowercase({...}));       // typed schema
createMockDataFn(getRunType<User>());        // typed run type
function fakeOf<T>(id?: InjectTypeFnArgs<T, 'mock'>) {...}   // a wrapper with part 1's marker, one or several
```

They throw after this part. Today the walker mocks them, most without the format transform (`'AAA'`, not `'aaa'`):

```ts
// 1. the type is known only at run time
const fake = (schema: RunType<unknown>) => createMockDataFn(schema)();
[userSchema, orderSchema].map((s) => createMockDataFn(s)); // the site knows only the union
createMockDataFn(getRunType<User>().children[0].child); // a node picked from the graph

// 2. a wrapper that declares only the type's marker, whatever its other parameters
function fakeOf<T>(id?: InjectRunTypeId<T>) {
  return createMockDataFn<T>(undefined, undefined, id)();
}
```

Errors today, and still errors after this part, so not a loss:

- no plugin: "no id injected" is thrown;
- a hand-built node: `no RunType entry for "handmade"` is thrown (an internal register call avoids it, undocumented);
- a call inside a generic body: build error `marker-in-generic-function`.

### Measurements (2026-12-26, minified / gzip bytes)

| App with one `createMockDataFn<User>()`               | minified | gzip   |
| ----------------------------------------------------- | -------- | ------ |
| today                                                 | 106,872  | 32,483 |
| invalid walker stubbed                                | 101,149  | 31,140 |
| both walkers stubbed, with everything only they reach | 62,377   | 21,087 |

The real saving is smaller: generated code still calls some helpers (dates, Temporal, formats), and the entries cost
bytes per type. The injected run type graph of that `User` is 1,066 bytes (596 gzip), against 204 for `string`.

### Rules that bind this part (owner, 2026-12-26)

- The walker goes: "we will get rid of the dynamic mock alternative".
- No architecture change beyond the umbrella. Another thing found is reported, the owner decides.
- Seeded output changes only with the owner's OK. **This part changes no seeded output** for a call with a generated
  function. The calls listed above throw instead of returning a value.
- Values must match the walker's until this part: "same seed, same options, same sequence", for every kind and for the
  random types of the fuzz lanes. The proof is `checkSameValues` (part 1): values and draw log, plus the invalid mode
  (part 9) and the hook call log (part 8). It ends here, with the walker.
- "No duplicated functionality at the end. The walker goes, and so does any second copy of a draw or generator that
  exists only to sit beside it" (blocker 10).
- Owner, 2026-12-26: `createMockDataFn(schema)` **throws when the type is only known at run time** (blocker 1).
  Breaking.
- Owner, 2026-12-26: a wrapper asks for a mock with the public marker **`InjectTypeFnArgs<T, 'mock'>`** (part 1). One
  that declares only `InjectRunTypeId<T>` throws, and the message says what to write (blocker 1). Breaking.
- Owner, 2026-12-26: `RunTypeMockOptions.hookCursor` and `MockOptions.random` are removed. A user who passes one gets a
  type error: `createMockDataFn<User>()({mock: {random: myRandom}})`.
- Owner, 2026-12-26: a registered class with its own `serialize` **throws and points to a mock hook** where it cannot be
  built: on scriptc always, on Node when `new Cls()` throws (blocker 9).
- Owner, 2026-12-26: `node.runType` stays, so mock sites keep the run type graph (blocker 7).
- Owner, 2026-12-26: `node.generate` stays, and every app that mocks ships all the word lists: accepted, with its size.
- Owner, 2026-12-26: a format transform applies to nested values too, so the site's own transform can go (blocker 5).

### In flight

PR #928 edits the restore emitters and the format count rules. This part touches neither. If this part changes entry
text, the cache format is main + 1 for whichever merges second. Expected: no entry text changes, only which entries a
site demands, so check whether a bump is needed at all.

## Blockers

**1. Calls without a generated function have nothing to run.** The calls above return a value today. They must not
return garbage: for `schema: RunType<unknown>` the site does get an entry, the one for `unknown`, and running it would
return a random string or number for a `User` schema.

- Solution: the lookup uses the id of the run type that was passed, falling back to the injected id only when none was
  passed. No entry for it → throw when the factory is created, never when the mock is called. Two messages, one per fix
  (the wording is the build's):
  - a run type was passed: "No mock function was compiled for type 'User'. Its type is only known at run time here: call
    `createMockDataFn` where the type is written, and pass the mock function on.";
  - only a handle came in: "No mock function was compiled for type 'User'. In a helper, declare
    `id?: InjectTypeFnArgs<T, 'mock'>`, not `InjectRunTypeId<T>`."
- The old rule goes with it: a site that has a mock options slot and one `InjectRunTypeId<T>` got the format transform.
  Now only the marker asks for functions, and the options slot only serves to read a literal `mock.seed`.
- Rejected: use the injected id's function when the schema's is missing (wrong values, silently). Also rejected: every
  schema builder call demands a mock function (ships mock code to production bundles that never mock). Keeping a small
  walker for these calls is what the owner ruled out.

**2. The oracle disappears with the walker.** `checkSameValues` compares against it, for the parity suite, the hook
runs, the invalid runs and the random types.

- Solution: freeze first, delete second. While the walker still exists, the parity suite writes its expected values to a
  checked-in file, taken from the walker: per case and option bag, a digest over the 50 seeds plus the first value in
  readable form. The comparison is then generated output against that file. The suite keeps its cases and gets a name
  that says what it now is, a seeded output table.
- **The hook call logs are frozen with them.** Part 8 logs every `value`, `bounds`, `length` and `present` call of its
  three hooks (one silent, one answering from the path, one failing in a generator): method, cursor path, node id,
  `mock` bag. A digest of that log stands beside the digest of the values. `descend` stays frozen by the cursors it
  gives, not by its count. Without this, a hook asked twice, or in another order, would pass.
- The invalid runs are frozen too: value and draws, over part 9's probabilities.
- The rows of `ALLOWED_DIFFERENCES` (part 9's reasons, the only ones) are frozen from the generated output, each marked
  with its reason. Then the list goes.
- After the freeze `checkSameValues` has no second side left: it goes, its invalid mode and its hook option included.
  Its value comparison stays only if the frozen table uses it.
- 7b's frozen generator outputs stay as they are. They never used the walker.
- It is a pin, not a proof of correctness. The proofs of correctness are the oracles that never needed the walker: every
  valid mock passes the validator, every invalid mock fails it, the option tests, the Go grid and typed output tests,
  and the fuzz lanes.
- The file needs a stable text form for a symbol (description), function (type tag), promise (settled value), class
  instance, Map, Set, bigint and Temporal value. A value with no stable form gets a listed reason and stays covered by
  the validator oracle.
- Rejected: no pin at all (`mockSeed.test.ts` covers only a few types, so a changed draw order elsewhere would pass).
  Keeping the walker under `test/` is rejected too: about 2,000 lines to maintain, a hidden second definition.

**3. The type fuzz lanes must prove they run generated code.** They built mocks from a tuple injected at a
`getRunTypeId<T>()` site, which demands no mock function, so the walker would have answered silently in every part. Part
1 turns that site into a real `createMockDataFn<T>()` site, counts how often the generated function ran, and sets a
floor in the `nondata` lane that each part raises.

- Solution: here the floor becomes every drawn type, and the comparison with the walker leaves the lanes. With no
  fallback a miss is a throw, so the counting that proved "not the walker" can go too if it only served that.
- Two oracles of earlier parts stay in the lanes: "an invalid mock fails its validator" (part 9) and "a hook that
  answers nothing changes nothing" (part 8).

**4. Hand-built nodes cannot be mocked any more.** Several tests build a node by hand to reach a shape quickly.

- Solution: each becomes a real type at a real site, in both call shapes (`createMockDataFn<T>()` and
  `createMockDataFn(value)`), through the public API. What each test proves, in the table above, is kept.
- Kept as unit tests: `isMultipleOf` on the function itself, if it still exists.
- Goes with the code: the matcher half of `isMultipleOf`, the structural twin check in `respectCollectionKeywords`, the
  position lister and the version mismatch cases in `mockInvalidDistribution`. The depth odds stay proven from the
  outside: mock with `invalid: true` many times under seeds, find the depth where the value first differs from the valid
  mock of the same seed, check the documented odds. Part 9 plans this test: then only the old one is deleted.
- The generator fuzz test keeps its own plain check of length and characters, which knows nothing of the product code.
  Add the pattern to it, the one rule only `stringParamsAccept` read, and drop the call.
- The random graph lane goes, with its generator. Its oracle (same seed, same value) moves to the compiled type lane.

**5. A mock site still demands the format transform.** After part 9 a mock site demands three functions: the transform
(`fmt`), the mock (`mk`) and the invalid mock (`mi`, not on a scriptc target). The transform was demanded for the
walker, which applied it after each mock. Since 7a the site also loads the transform of every rewriting string its type
reaches. Transforms now apply to nested values inside the generated code, so nothing reads the transform from the site:
a string has its rewrite inline, and a node with children calls its own `fmt` entry as a normal dependency of its `mk`
entry, for a value supplied whole.

- Solution: drop `fmt` from the list a mock site loads (part 1), and the walk over the type that finds the nested ones.
  `mk` and `mi` are left, `mk` alone on a scriptc target. **The list is the same for a wrapper's marker**, so
  `invalid: true` works inside a wrapper as in a direct call.
- Check before removing: with the demand gone, a transform on a root string, on a property, on an item under
  `uniqueItems` and on a value a hook supplies still applies.
- Why it matters: a leftover demand ships a transform nobody calls.
- Keep the behaviour that test protects: a mock-only site still reports its format diagnostics, and a validator-only
  build demands no mock function.

**6. Removing partial coverage could hide a hole instead of showing it.** With the option on, a kind without code leaves
no entry and no diagnostic.

- Solution: remove it, so a kind without code is the same internal error as in every other family, and add one Go test:
  over the whole corpus of types the compiler tests already use, every mock site ends with a live entry for each
  function it demands, never a missing stub. Then no type can throw at run time for a hole in the compiler.
- A kind that cannot be mocked (`never`; a non-data kind without `nonDataTypes`) stays a generated function that throws
  its message. The walker's texts "not yet supported by the mock walker" must not survive in any arm.

**7. The run type graph stays at mock sites.** The walker read it at every node. Two readers are left, both looking a
node up by its id at run time:

- the hook's `node.runType` (part 8), a public field whose kind, optional flag and format the hook tests read;
- a format function a user registered (7a): generated code passes the node's id, and the format's name and params come
  from the graph. The built-in format mocks do not need it, their params are in the code.

Both are given at run time, so the build cannot know which sites need the graph.

- Solution: keep it injected, and write the reason in one comment beside the demand, since the walker no longer explains
  it. Test: a hook and a registered function each find their node in a program where the mock site is the only
  reflection of the type, in every module mode.
- Dropping it would save about 0.6 KB gzip for a type like `User`, and break `node.runType` and every registered format
  function. The owner keeps it.

**8. Bundle test markers.** The client bundle split test proves mock code stays out of client bundles by looking for a
few names (`mockStringFormat`, `mockBoundedDateTime`, ...). Both go here (blocker 10), so their names can never appear
and that check would be empty.

- Solution: re-check that each marker still appears in a bundle that does mock, and replace the ones that do not.

**9. Everything that still reaches the walker after part 9.** The full list. No option is on it.

| Why the call lands on the walker                                                      | Ends in | How                                                               |
| ------------------------------------------------------------------------------------- | ------- | ----------------------------------------------------------------- |
| the type is only known at run time (`RunType<unknown>`, a node picked from the graph) | here    | throws at creation (blocker 1)                                    |
| a wrapper that declares only `InjectRunTypeId<T>`                                     | here    | throws at creation (blocker 1)                                    |
| a class with its own `serialize`, scriptc target only, and any type that holds one    | here    | a generated throw naming the way out, below                       |
| `invalid: true` on a scriptc target                                                   | here    | a clear error, below                                              |
| type parameter, infer, ref, enum member: never a node of their own                    | here    | internal error at build (blocker 6)                               |
| intersection: never a node, it collapses to an object                                 | here    | internal error at build (blocker 6)                               |
| index key that is not string, number, symbol or template: no TypeScript type has one  | here    | a generated throw with today's text                               |
| an object with a member named `''` or `þ@…`                                           | here    | generated, `docs/todos/mocks-leave-out-an-empty-property-name.md` |
| a hand-written `TypeFormat` with a value of the wrong type: `{mockSamples: 'a@b.io'}` for an email draws one letter, `b` | here | owner decides: a build error, or the text as a list of one |
| `FormatBrand<'myBrand', {}>` on a function member, or on an object, list or Map that holds a string with a rewrite: the walker rewrites that string twice | here | owner decides: a rewrite runs once, which changes such a mock |
| a sample or character set with half of a surrogate pair, `'\uD800'`, which the walker draws as broken text | here | owner decides: the value as written, and the cache's sample hash must then tell two halves apart |
| a time in a limit written another way than its layout, `TF.StringTime<{format: 'HH:mm'; min: '1:05'}>`, with a small `t`, or read another way by the check, `TF.StringDateTime<{min: '2020-01-01T45:30'}>` | here | owner decides: the check's reading, as `date-bounds-leftovers-1-mock-reads-bounds-differently.md` asks |
| a `PlainYearMonth` limit that names a calendar, `min: '2020-01-01[u-ca=hebrew]'`: the walker counts that calendar's months | here | owner decides: a build error, or ISO months |
| a wrong date, time or Temporal format, built with `@mion-downgrade-error`: a limit nobody can read, an unknown layout, a broken `now`, two Temporal limits on one side | here | owner decides: a generated throw, or today's text |
| in TypeScript output, key rules next to a member a native program drops: `TF.FormattedObject<{a?: number; run(): void}, {maxProperties: 1}>`, a symbol key, a name like `''` | here | owner decides: another count in a native program, or a build error |
| counts no value meets, built with `@mion-downgrade-error` (else a build error): `TF.FormattedArray<string[], {minItems: 3; maxItems: 2}>`, `TF.FormattedObject<{a?: string}, {minProperties: 2; maxProperties: 1}>`. The walker throws `Cannot mock a structural format: 32 candidates all failed the formattedArray constraints. ...` | here | owner decides: a generated throw with today's text, or a clear one |
| a param of the wrong type, built with `@mion-downgrade-error`: `{minItems: '2'}`, `{closed: 'a'}`. The walker draws a normal value | here | owner decides: the same value, or a throw |
| the shapes part 6 left on the walker in TypeScript output                             | here    | owner decides (blocker 12)                                        |
| tests that call the walker or the invalid walker, `checkSameValues`, the fuzz lanes   | here    | blockers 2 to 4                                                   |

Gone before this part. Check that none is left:

| Was a reason                                                                | Ended in                                          |
| --------------------------------------------------------------------------- | ------------------------------------------------- |
| a lost mock function (three types in one file, a type another file loaded)  | the fix before part 1                             |
| circular types, `maxMockRecursion`                                          | 5 (no value of the option is a condition)         |
| tuples with an optional slot, a rest, or items after the rest, in any build | 2                                                 |
| symbol-keyed members, statics, buffer members                               | the fix before part 1, then 3 and 6               |
| unions, also with an arm that is all non-data or can never exist            | 4 (the fix before part 1 never picks such an arm) |
| a union with no data arm                                                    | 6                                                 |
| native types, functions, non-data kinds                                     | 6                                                 |
| string, number, bigint and `URL` formats, formatted index keys, transforms  | 7a                                                |
| string generators, the next arm after a failed one                          | 7b                                                |
| bounded dates, times and Temporal                                           | 7c                                                |
| bounds, `uniqueItems`, `closed`                                             | 7d                                                |
| `contains`, `patternProperties`, `propertyNames`                            | 7e                                                |
| a call with a hook                                                          | 8                                                 |
| a probability outside 0..1                                                  | the fix before part 1, it throws earlier          |
| a wrapper with two markers                                                  | 1, when both name `'mock'`                        |
| `invalid: true` off scriptc                                                 | 9                                                 |

A missing child drops every parent, so one leftover shape breaks many types. Before starting, read the limits and out of
scope sections of every part again, and add what they leave.

Two cells of the grid flip from "not yet" to "never": the kinds that never stand alone and the intersection. Their
reason says so, and the test that no other `unsupported` cell is left goes by that reason.

**A class with its own `serialize`, on the scriptc target.** A registered class mocks as a real instance everywhere. Off
scriptc part 6 builds this one with `new Cls()`, and throws with a pointer to a mock hook when that fails. On scriptc
the typed handler has no way in but the class's own wire text, which a mock does not have, so part 6 generates nothing
there.

- Solution: the generated function throws when it is called, with part 6's text: supply the value with a hook. The
  hook's answer is asked before the throw, so
  `value: (cursor) => (cursor === 'price' ? {value: new Money(5)} : undefined)` works, also for a class deep inside
  another type.
- Without it, every type that holds such a class would lose its whole mock and throw when the factory is created, hook
  or not.

**`invalid: true` on a scriptc target.** Part 9's family `mi` covers every mock site except there, because a typed
result cannot hold a wrong value. The call reaches the invalid walker. It is **expected** to throw today with a message
that explains nothing: in a probe, a function typed to return `User` threw `expected string at $.name, got number` for
such a value. The real call was never run natively. Part 9 runs it in its stage 4, and its result is in that PR.

- Solution: `createMockDataFn` throws when `invalid` is set and the type has no `mi` function, and says that invalid
  mocks need Node (a JavaScript build). If part 9's run showed a call that works, this breaks it: list it with the
  breaking changes and tell the owner before the merge.
- Off scriptc no type may have `mk` without `mi`, and the Go test of blocker 6 checks both.
- The scriptc runs of the invalid mock suites pass today only because they call the internal walker, which returns
  `unknown`. Those suites become JS only, with this reason, and one scriptc case checks the message.

**10. Second copies.** Most are gone: parts 1 to 9 moved each draw into one shared helper that the walker calls. Those
helpers only lose a caller here (the draws of `MockRandom`, the item cap, the slot bag, the presence draw, the property
probability, the option decay, the union pick, the generators and their fit, the date and regexp draws, the invalid
pick, the card's wrong value). What is really left, all of it deleted:

| Second copy, used only by the walker                                                   | The one that stays                         | Left by |
| -------------------------------------------------------------------------------------- | ------------------------------------------ | ------- |
| the wrong constant per kind, and "does this arm take this candidate" (invalid walker)  | Go prints them                             | 9       |
| `structuralFormat.ts`: the structural check and the unique items key                   | the generated check, `mockIsNew`           | 7d      |
| `childMatch.ts`: the loose rules, used when the program has no validator for the child | the child's own validator                  | 7e      |
| `stringParamsAccept.ts`: string rules                                                  | the generators' pure check, and validators | 7b      |
| the parsers of date and Temporal bounds, `now` included                                | the validators' keys                       | 7c      |
| the code that writes a `URL`, the buffers and the Promise (no draw)                    | the generated function                     | 6       |
| the built-in format mocks: a switch per kind, reading the params at run time           | what Go prints                             | 7a      |
| the walk that keeps the hook's cursor in the options bag                               | part 8's bound hook                        | 8       |

- Check each row with an importer search. A helper that generated code still calls stays.
- The decimal multiple check: 7a uses the validators' pure one or moves the walker's. What has no caller left goes, with
  its test.
- `MockRandom` stays, it is public: hooks, generators and registered format functions draw through it.
- Tests that kept two copies equal go with the second copy.

**11. Draw files kept whole only for the walker.** A package build empties the pure function files on the list in
`scripts/core/hollow-builtin-purefns.mjs`, because generated code brings the bodies it needs. The draw files (part 1's,
7a's format draws) and 7b's generators are kept off that list, since ordinary code calls them. Without the walker, few
callers are left: `MockRandom`'s methods, and `mockFromGenerator`. The other bodies would ship in every app that mocks,
for nobody.

- Solution: per function, search for a caller in ordinary code. Those with one stay in a file kept whole, the others
  move to a file on the list. Regenerate the ids. 7a left this decision to this part.
- Test with a built package outside the repo's `source` condition: a hook that calls every `MockRandom` method and
  `mockFromGenerator`, for a type that draws none of them itself. A body emptied by mistake throws there.
- Rejected: emptying all of them (the methods would find nothing).

**12. The shapes part 6 left on the walker need an answer.** Part 6 has no generated code for the shapes below, so each would throw
once the walker is gone. Measured 2026-12-27 with scriptc 0.5.1. "Every TypeScript output" holds `emitMode: 'ts'` run on
Node, since the resolver cannot tell whether that output is built natively later.

| Shape                                                                                       | Generated, in a native program                                          | Stays on the walker in  |
| ------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- | ----------------------- |
| a union with an arm its `T_<id>` lacks, `{a: symbol} \| string`                             | throws `expected string at $, got object` at the pick                   | every TypeScript output |
| a Map or Set on a loop, `interface T {kids: Map<string, T>}`                                | throws `expected map<…> at $.kids, got Map`, as its JSON decoder does   | every TypeScript output |
| a Map or Set of a class with a private or protected member | throws `expected map<…> at $, got Map` | every TypeScript output |
| a Set item or Map key of `undefined`, `void` or RegExp, `Set<RegExp>`                       | does not build (SC1090)                                                 | every TypeScript output |
| a RegExp or function as a root, an item or a Promise's value, `RegExp[]` | throws on the cast of `undefined` | every TypeScript output |
| a buffer as a root, an item or a Promise's value, and any object with a buffer member, `{b: Uint8Array}` | throws, or does not build inside a Set | the scriptc target |
| a registered class with its own `serialize`                                                 | its handler reads the wire, which a mock does not have                  | the scriptc target      |
| a type with its own `overrideFormatTransform`, and each type holding it | nothing yet: the override is reached at run time only | every output |
| a rule on a collection whose value or match must become another type, with a `Set` or `Map` inside: `TF.FormattedArray<Set<string>[], {contains: Set<'a'>}>`. Also a `Set` item, a `Map` key or an `unknown` half of a `Map` pair, when it must become another object type: `TF.FormattedSet<Set<{a?: string}>, {contains: {a?: number}}>`. Also a `Set` item or a half of a `Map` pair that only partly fits: `TF.FormattedMap<Map<string, number>, {contains: [string, number?]}>`. In three pools of 70 random types with rules, 11, 8 and 20 stay (`RulesNode.ts`, `TestMock_RuleValueOfAnotherType`) | does not build (SC2002, SC1090, SC2020) or throws | every TypeScript output |
| `minContains` above `maxContains` | a build error already, so nothing to generate | every output |
| a count, `closed`, `patternProperties` or `propertyNames` on an object with a method or a member of no data type: `TF.FormattedObject<{a?: number; run(): void}, {patternProperties: {'^a': number}}>` (`mock-count-of-a-dropped-key`) | a native program drops such a key | every TypeScript output |

- On Node nothing speaks against generating the first five in TypeScript output. A flag that says the output is for a native
  build would settle them there.
- In a native program the walker gives a value for the first five today, so a throw there is a change the owner decides.

## Design

### End state

`createMockDataFn` does four things: find the id (the passed run type's, else the injected one), look up its generated
function once, merge the options, call it. There is one path:

```ts
const fake = createMockDataFn<User>(); // looks up mk_User here, throws here if there is none
fake({mock: {seed: 1}}); // merges options, runs mk_User
```

- No condition decides between two implementations, and no option selects one.
- The run type graph stays injected for hooks and format functions (blocker 7).
- A wrapper gets the same functions as a direct call, through part 1's marker. The shape of a signature decides nothing.
- The mocking folder holds the factory, the random source, the draw helpers, the registry of user format functions, the
  generators and the types. Every module left has an importer. Every draw, generator and rule has one copy.
- In Go, mocking is a family like the others: no partial coverage option, every kind is code or a thrown message, a mock
  site loads `mk` and `mi` (blocker 5).
- Nothing in the repo names the walker, the loose matcher or the invalid walker, except the docs of finished work.

### Stages (each leaves the tree working)

1. **Settle the last shapes** (blocker 9), walker still present: the throw for a class with its own `serialize` on
   scriptc, the final reasons in the grid, the hook test for that class.
2. **Freeze the oracle.** The parity suite writes and then reads its frozen values, walker still present: the suite must
   pass against both the walker and the file in the same run, once. Then drop the walker side of the comparison.
3. **Move the tests off the internals.** Every row of the table above becomes a public API test or is dropped with the
   reason in blocker 4. The type fuzz floor becomes every drawn type, the walker comparison leaves the lanes and the
   same-seed check joins the type lane. Move `mockSeed.test.ts` from its `RunType<unknown>` helper to typed sites: **its
   expected values must not change**. No test imports the walker after this stage.
4. **Delete the runtime.** The fallback goes and the missing function errors arrive. Then the walker, the matcher, the
   structural check, the invalid walker with its two kind tables, and every helper left with no importer. Remove their
   internal types and the two option fields. Repeat the importer search until it finds nothing. Check the package's
   `sideEffects` list against the files left: a file that registers something on import must stay listed.
5. **Second copies** (blockers 10 and 11): go down that table, one row at a time, the suites green after each. Then sort
   the draw files.
6. **Clean the compiler.** The partial coverage option, the demand (blocker 5), the old options slot rule (blocker 1),
   the "every mock site has an entry" test, the comments. Regenerate the mirrors.
7. **Clean the lists.** The visitor contract exemptions and that test's header. Bug registry entry 30: drop its two
   mocking sites and the sentence about them, keep the entry for its other sites. scriptc suites: renamed or removed
   files, title lists, and pins measured again, lowered where they drop, **none raised**.
8. **Docs and passes.** Docs below, simplify-docs, simplify-comments, each its own commit. Then search the repo for
   "walker" beside "mock", and for the deleted file and function names. Only docs of finished work and other open todos
   may answer.
9. **Close the feature.** This is the last part: its todo and the umbrella `feature.md` move to
   `docs/done/feature-generated-mock-functions/`, with their final size, and the umbrella's line is ticked.

## Tests

- **Missing function (JS).** For the `RunType<unknown>` helper, the list of schemas, the picked child node and the
  wrapper with only `InjectRunTypeId<T>` (with and without an options slot): creation throws, with the message for that
  case, and the mock is never called. A `RunType<unknown>` helper must not return a mock of `unknown`. The shapes that
  keep working do, each with a format transform in its type.
- **Wrappers (JS and typed output)**, with part 1's marker: static, value and schema calls, two markers of two types,
  and `'validate', 'mock'` in one marker. In each, `invalid: true` gives a mock the validator refuses, and a hook sees
  its `node.runType`.
- **Registration (JS, real build), run before any deletion.** Each asserts that the generated function ran, not only the
  value:
  - one file mocks four types, each with its own transform: every one runs its own function;
  - one file reflects a type (`getRunTypeId<User>()`, and in a second case validates it) and is loaded first, another
    file mocks the same type: the mock's function is found. The same with the load order reversed, and with two files
    that both mock it.
  - In every module mode, JS and typed output, a dev build and a production bundle.
- **Seeded output.** The frozen table with its hook logs and invalid runs, 7b's frozen generator outputs, part 1's draw
  table and `mockSeed.test.ts`, all with unchanged values.
- **Valid and invalid.** Every validation suite case mocks and validates, both call shapes. Every `invalid: true` mock
  fails its validator.
- **Behaviour moved from hand-built nodes** (blocker 4), both call shapes.
- **A class with its own `serialize` on the scriptc target**: the call throws the message, a hook value is used instead,
  alone and as a member of an object.
- **`invalid: true` on a scriptc target**: the new message. In a JS build every invalid case of the frozen table still
  matches and fails its validator (part 9's suite, with its listed exceptions such as `any`).
- **Go.** The mock column's only `unsupported` cells are the kinds that are never a node (blocker 9), every mock site
  gets a live entry, a mock-only site still reports its format diagnostics, a validator-only build demands no mock
  function.
- **Bundle.** The client split test with live markers (blocker 8). Measure the `User` app again, put before and after in
  the PR.
- **Contract and lists.** The visitor contract test without the two exemptions, the scriptc suites, the strictest type
  check of emitted code.
- Then the full lanes: JS tests, Go tests, website snippets, fuzz `unit`, `types`, `nondata`, `behaviour`.

## Docs

- Mocking guide (`02.runtypes/02.guide/07.mocking.md`), section "Generating Mock Data": the build compiles one mock
  function per type, so call `createMockDataFn` where the type is written, then pass the function around. One small
  right and wrong example (a helper that takes the mock function, not the schema), as a typed file in
  `packages/private-examples`. The note about the missing plugin and this new error are one short list of two errors.
- Same page: the two removed option fields were never documented there, so nothing to change. Check.
- Native scriptc guide (`06.native-scriptc.md`), generated files table: it already lists mock functions among the
  compiled ones, and that becomes true. Keep the line. Re-check the mocking sentences in "Compiler Limits" against the
  pins measured in stage 7.
- Reflection guide (`02.reflection.md`): it says validation, the JSON round trip and mocks "read the same graph".
  Reword: the build compiles them from the same graph.
- Compiler markers guide (`10.compiler-markers.md`): part 1 added the helper that mocks. Add that one with only
  `InjectRunTypeId<T>` throws, and link to it from the mocking page's list of errors.
- `docs/FUZZING.md` and the fuzz README: mocks come from compiled functions. The random graph lane goes, the type lane
  gains the same-seed check, and the mention of the random graph the walker reads goes with it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

No new lane. The type lanes (blocker 3) carry four oracles over random types: a valid mock validates, an invalid mock
does not, a hook that answers nothing changes nothing, and the same seed gives the same value twice. The last replaces
the random graph lane and is stronger: it runs the code users run. It needs the compiler, so it leaves the fast unit
lane. Fix the seeds of a short smoke run so a normal test run still covers it. The behaviour lane already uses a real
mock site.

The type lane skips the runtime of recursive types (its in-process linker cannot build a cyclic function graph). So the
recursive types keep their same-seed check in the frozen table and their validity check in the cloning lane, which mocks
a circular tree through a real site.

**Test time** (2026-12-29). The comparison suites run each type through both the generated mock and the walker, for many seeds, in
two projects; the JS job went from about 11 to 14 minutes and more while they were added. With the walker gone nothing is left to
compare: they become light tests of the generated code alone, no shape lost. The PR reports the CI times of the JS suite and
the fuzz jobs before and after.

## Out of scope

- Typing the open option pools (`anyValuesList`, `objectList`, `promiseReject`) and the registered format functions: the
  scriptc strict feature.
- Dropping the injected graph from mock sites: nobody, the owner keeps it.
- A build diagnostic where a mock site gets a schema typed `RunType<unknown>`: nobody. It would also catch `unknown`
  meant on purpose.
- The graph fields that only the walker and the matcher read at run time (`contains`, `patternProps`, `propNames`): they
  stay, they are public on `RunType` and the reflection API returns them.
- Fixes parts 3 and 5 suggest for "once the walker is gone" (no key for an absent optional property, no invalid mock of
  a union that recurses through required members): nobody here, each changes output and needs its own decision.
- Findings F1 to F3: nobody, until the owner decides.

## Limits

- A type known only at run time cannot be mocked. A schema passed around as `RunType<unknown>`, or a node picked from
  the graph, throws. A hand-built node threw already.
- A wrapper that declares only `InjectRunTypeId<T>` throws, where before it returned a mock without format transforms.
- Both errors ask whether the program holds the function, not how the call was written. If another file loaded the mock
  function of the same type first, such a call still gives a right mock, and it starts to throw when that file goes.
- Every mocked type now carries its own code. An app that mocks many types and few features may lose part of the bytes
  the walker's removal saves.
- The frozen table proves that output did not change, not that it was right. A later change the owner accepts (for
  example the known invalid mocks of unions that recurse through required members, which part 5 keeps) rewrites the
  affected rows on purpose and shows them in its PR.
- Mock sites still carry the run type graph, for hooks and registered format functions.
- Every app that mocks still ships all the word lists, for `node.generate`, plus the generated copy of what its types
  name (7b's table).
- Optional and rest tuples keep a checked dynamic value under scriptc (warning SC6104), and a strict scriptc build of
  any type holding one fails until scriptc fixes bug 13. Mocking cannot change that.

### What the scriptc strict feature needs to know

Its mocking part is planned again after this one, against main. What this part leaves it:

- **Gone, so its plan for them is void**: the shared `MockValue` type, typing the walker's node reads, the transform
  lookup at each node, and the walker and matcher stages.
- **Still dynamic**: `anyValuesList: unknown[]`, `objectList: object[]`, `promiseReject: unknown`; the merge of partial
  options; the one untyped lookup in `createMockDataFn` (the function is held as `unknown`, then cast); `MockFormatFn`
  returning `unknown` with params as an open record, called through the context field 7a adds; the hook's cursor and
  value, as part 8 leaves them; the `any` / `unknown` types themselves; every value of an optional or rest tuple type,
  typed body or not (bug 13, still open in scriptc 0.6.0); Temporal and `URL`, which scriptc 0.5.1 cannot lower
  (SC2020).
- **`MockRandom`** calls were dynamic because of the untyped entry code and the native test runner, not the walker.
  Since part 1 a method calls its draw through the pure function registry, which part 1 probed as typed.
- **Numbers**: the count of 77 dynamic mocking functions is older than this whole feature. Measure again.
- **Bug registry**: entry 30 has no mocking site left. The visitor contract test never covered the two runtime visitors
  (they were exempt), so it was no safety net for that plan.
- **Docs**: its task to take "mock functions" out of the scriptc guide's files table is reversed: the line is now true.
- **Suites**: mocking suites were renamed, removed or measured again, so its lists are stale. A strict suite must create
  its mocks at typed sites, never through a `RunType<unknown>` helper.

## Done when

- `createMockDataFn` has one path. The walker, loose matcher, structural check, invalid walker, fallback, partial
  coverage option and every helper left without an importer are gone, and a repo search for their names finds only docs
  of finished work and other open todos.
- A call with no generated function throws when the factory is created, with a message naming the fix. No call returns a
  mock of the wrong type.
- The registration tests pass with no fallback in the code.
- Every mock site in the Go corpus has live `mk` and `mi` entries (`mk` only on a scriptc target), and none demands
  `fmt`. The mock column's only `unsupported` cells are the kinds that are never a node (blocker 9).
- A wrapper with `InjectTypeFnArgs<T, 'mock'>` mocks as a direct call does, `invalid: true` included.
- Every draw, generator and rule has one copy: each row of blocker 10's table is gone, or named in the PR with its
  reason.
- No seeded value and no hook call changed: `mockSeed.test.ts` keeps its expected values and the frozen table passes.
- Every behaviour in the internals table is still tested through the public API, or is listed in the PR as gone with its
  code.
- The type fuzz lanes run generated mocks and check validity, invalidity and same-seed equality.
- The visitor contract exemptions, the bug registry sites and the scriptc lists hold no stale mocking entry. No pin was
  raised.
- The PR gives the bundle size before and after, the final readers of the injected graph, and the list of breaking
  changes.
- This todo and the umbrella are in `docs/done/feature-generated-mock-functions/`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Owner questions

None left.

## Findings for the owner (not built here)

- **F1: a plain value with a string `id` and a `kind` is taken for a run type.**
  `createMockDataFn({id: 'abc', kind: 'circle', r: 1})` throws `no RunType entry for "abc"`, and `createValidateFn` on
  the same value throws too. The static form works.
- **F2: a validator made from a widely typed schema accepts everything.**
  `createValidateFn(userSchema as RunType<unknown>)('not an object')` returns `true`, with no diagnostic: the same
  missing entry case as blocker 1, but silent.
- **F3: `MockOptions.maxStackDepth` does nothing.** Declared, defaulted to 50, read nowhere.
