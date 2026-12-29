---
type: feature
spec: full-plan
size: complex
status: open
created: 2026-12-26
---

# Generated mocks part 9: invalid mocks

## Size

`complex`: one PR across Go and TS. It adds a second small generated family next to the mock family, a type for "a `T`
with one wrong value in it", a few helpers, and a second demand on mock sites. It follows the mock family's pattern, but
the seeded output changes for some types (the owner said yes).

## Problem

`createMockDataFn<T>()({mock: {invalid: true}})` gives a valid mock with one value replaced by a wrong one. It is the
last option that still needs the runtime interpreter (the "invalid walker"), so part 10 cannot delete it, and it handles
only untyped values.

It also breaks its promise. The guide says "Set `invalid: true` to get a value that fails validation". For many types it
does not:

```ts
type Event = {k: 'a'; v: string} | {k: 'b'; v: number};
createMockDataFn<Event>()({mock: {seed, invalid: true}}); // for about 1 seed in 4: {k: 'b', v: 123}, a valid Event
```

After this part a generated function per type makes the wrong value, and every invalid mock fails the validator, with
two exceptions: a type nothing can fail (`any`), and some unions that take nearly everything (Limits).

## Context

### Fixed before this part

The walker's known wrong values are fixed before part 1, so parity here is with the fixed walker. The fixes that change
the valid mock an invalid one starts from:

- **A tuple with items after its rest is flat**: `[boolean, ...string[], number]` mocks as `[true, 81]`
  or `[true, 'a', 81]`. The old invalid walk still pairs item 1 with slot 1. Checked on such values: it takes `81` for a
  rest item and puts `123` there, which is valid. If that fix also lines the slots up, the walker is right here and
  reason 3 under "Seeded output" gets smaller.
- **Statics are not written**, so they are never positions.
- **A declared property wins over an index key of the same name.** Both walks look the declared member up first.
- **A property named by a unique symbol** is written under its symbol or left out. Never a position either way: only
  `Object.keys` are, and the copy keeps symbol keys.
- **A property named `__proto__`** leaves the prototype alone. It is never read, written or a position: the validator
  drops it.
- **An optional `never` is always absent**, and its mock no longer throws. Its key holds `undefined`, so it is a
  position with its own wrong value (table below), and the validator refuses that value (checked).

Read the merged fixes first: if one of them settled something else for `invalid: true`, the generated code follows it.

### How it works today

1. Make a valid mock with the walker.
2. Walk that value together with its run type and list every **position**: the root, every object and array, every leaf.
   A position has a depth (root = 0) and a leaf flag (nothing was walked inside it).
3. Drop the positions typed `any` / `unknown`, then pick one, by `invalidLeafProbability` (default 0.85):
   - 1 or more: a uniform draw over the leaves (one `int` draw); no leaf → the root;
   - 0 or less: the root, no draw;
   - between: each depth gets the weight `(1 - p) * (1 - d) + p * d` (`d` = depth / deepest depth), shared evenly by the
     positions at that depth, then one `float` draw. No draw when the root is the only depth.
4. Replace the value there with a wrong one, copying the containers on the way.

What the value walk really does, needed for parity:

- Order: a position, then what is inside it. Object keys in `Object.keys` order, so a key like `'2'` comes before the
  others whatever the declaration order. Symbol keys are never positions, but the copy keeps them.
- **An absent optional is a position.** The mock keeps the key, holding `undefined` (`{a: undefined}`, decided with the
  owner), and an optional tuple slot holds `undefined`. The break may put a wrong value there. A hand written copy of
  the generated form that skipped absent optionals matched only 1553 of 2000 seeded mocks; with them, 2000 of 2000.
- A key a rule removed (`maxProperties`) is not there, so it is not a position.
- Date, Map, Set, RegExp, typed arrays: leaves, replaced whole. URL, Temporal, `ArrayBuffer` and Promise values:
  replaced whole too, but **not** flagged as leaves (finding F-B).

The wrong value per kind (parity table):

| Kind                                                                                    | Wrong value                                                                                                                                                   |
| --------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| string                                                                                  | always one `float` draw. Credit card format and draw < 0.5: the card with its last digit raised by one (9 → 0), or `'not-a-card'` without a digit. Else `123` |
| template literal, regexp, symbol                                                        | `123`                                                                                                                                                         |
| number, bigint                                                                          | `'not-a-number'`                                                                                                                                              |
| boolean                                                                                 | `'not-a-boolean'`                                                                                                                                             |
| literal                                                                                 | string literal: `1`. Any other: `'not-the-literal'`                                                                                                           |
| enum                                                                                    | `{}`                                                                                                                                                          |
| null                                                                                    | `'not-null'`                                                                                                                                                  |
| undefined, void                                                                         | `'should-be-undefined'`                                                                                                                                       |
| object, object literal, intersection, class (Date, Map, Set, URL, Temporal, user class) | `'not-an-object'`                                                                                                                                             |
| array, tuple                                                                            | `'not-an-array'`                                                                                                                                              |
| union                                                                                   | the first of `'rt-invalid'`, `1234.5`, `true`, `{rtInvalid: true}`, `[]`, `null` no arm takes, judged by the arm's kind only                                  |
| an optional `never`, always absent                                                      | `'unexpected'`                                                                                                                                                |
| a value with no run type (an undeclared key)                                            | by `typeof` of the value: string → `123`, number / bigint → `'not-a-number'`, ...                                                                             |

The string's draw comes last, so it is visible only to a mocked Promise that draws later from the same source. Keep it.

### Is an invalid mock proven to fail `validate`? Today, no

- The source says "without running the validator". The unit tests check hand-built nodes with `typeof`. The credit card
  test runs the card check. No suite runs `validate` on an `invalid: true` mock.
- Only the website playground does. It retries up to 12 times until the validator refuses, and its comment says why ("a
  multi-type union arm, `any`"). So its tests hide the problem.
- No fuzz lane uses `invalid: true`. The value lane and the type lane have their own corruption code in the test tree,
  which only breaks positions it can prove.

Measured 2026-12-26 (400 seeds, real validators, share of "invalid" mocks the validator accepts):

| Type                                                         | default (0.85)              | leaf only (1) | Why                                                                                  |
| ------------------------------------------------------------ | --------------------------- | ------------- | ------------------------------------------------------------------------------------ |
| `{k: 'a'; v: string} \| {k: 'b'; v: number}`                 | 24%                         | 26%           | keys read from the first object arm, not the value's own                             |
| `{v: string} \| {v: number}`                                 | 85%                         | 100%          | the wrong value for one arm is right for the other                                   |
| `{a: string} \| {a: string; b: number}`                      | 25%                         | 29%           | breaking `b` leaves a valid first arm                                                |
| `{k: 'a'; v: string} \| {k: 1; v: string}`                   | 43%                         | 50%           | wrong value for `'a'` is `1`, the other arm                                          |
| `string[] \| number[]`                                       | 41%                         | 50%           | same, for items                                                                      |
| `{a: any}` / `unknown[]`                                     | 7% / 13%                    | 9% / 15%      | breaks inside a pool value                                                           |
| `{o: object}`                                                | 45%                         | 86%           | same                                                                                 |
| ``{[k: `a_${string}`]: string; [k: `b_${string}`]: number}`` | 40%                         | 47%           | every key read as the first signature                                                |
| `{a: string; s: symbol}`                                     | 42%                         | 51%           | breaks a member `validate` never reads                                               |
| `[string, ...(string \| number)[]]`                          | 25%                         | 29%           | rest items after the first have no run type                                          |
| `[boolean, ...string[], number]`, flat                       | about 40% with no rest item |               | the last item is read as a rest item                                                 |
| `{a: never} \| {b: string}`                                  | about 85%                   |               | keys read from the arm that cannot exist; the validator takes `{b: 123}` as that arm |
| the JSON type (`string \| number \| boolean \| null \| ...`) | 100%                        | 100%          | all six candidates are valid JSON                                                    |
| `string \| number \| boolean \| object`                      | 100%                        | 100%          | picks `[]`, which `object` takes                                                     |

0% for: plain objects, optional members, records, Date / Map / Set / URL / Temporal / class members, recursive trees,
enums, enum with number, formatted strings, `{...} | null`, `Date | {a: string}`.
The two "about" rows are the old break over one fixed valid value (`[true, 81]`, `{b: 'x'}`), 400 draws.

Re-check: a throwaway vitest config with the mion Vite plugin, `createMockDataFn<T>()` and `createValidateFn<T>()` side
by side.

### What the type says today

`MockTypeFn<T>` returns `DataOnly<T>` whatever the options are, so an invalid mock is typed as a valid one. No type test
or page mentions it. The one cast is in `createMockDataFn`, which goes through `unknown`.

### scriptc cannot hand such a value out

Probed with scriptc 0.5.1:

- `return 123 as never` in a function returning `string` builds strict, then throws at run time ("a 'number' value is
  not representable in the target union").
- A factory typed `() => User` that returns `{name: 123, age: 3}` from untyped code throws
  `expected string at $.name, got number`. `createMockDataFn` has that shape, so on a scriptc target `invalid: true`
  should already throw today. This is read from the probe: the real call was not run natively, so run it first (stage
  4). The scriptc mocking suites prove nothing here, they call the internal walker, which returns `unknown`.
- A value typed exactly (`{name: string | number | ...}`) builds with `--strict --tier static-only` and runs, if each
  object is rebuilt field by field. Widening a whole `T` into it (`return v`, `{...v}`) is refused (SC2003, SC2002).

### What the build can know

`invalid` is a run time option, on the factory or on each call. The build already reads a literal `mock.seed` from the
factory options, and could read `invalid: true` there the same way. It cannot see a per-call option:
`const mock = createMockDataFn<User>(); mock({mock: {invalid: true}})`. The playground and callers written like it do
exactly that. So a missing literal never proves the site will not ask.

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond what the umbrella describes. A bug fix found on the way is only the
   smallest fix for that bug.
2. Anything else found (a bug, a doubtful case, a new design, a wider refactor, a breaking change): describe it to the
   owner with a tiny example and do not build it.
3. Seeded mock output: say whether it changes, and wait for the owner's OK. **This part changes it**, only with
   `invalid: true`, for the types listed under "Seeded output". Valid mocks do not change.
4. Every new Go kind walk is a visitor under the visitor contract test (labelled switch, row test), per
   `ts-go-runtypes/AGENTS.md` and `docs/done/feature-visitor-contract-test/`.

5. Generated code and the walker give the same values and draws for the same seed, for fixed and random types, until
   part 10. No second copy of a draw or helper: move it and call it from its old place.

### Decisions

- Owner, 2026-12-26: seeded `invalid: true` mocks may change. The PR lists them as a fix: `{k: 'b', v: 123}` for `Event`
  becomes `{k: 'b', v: 'not-a-number'}`.
- Owner, 2026-12-26: this part keeps today's list of wrong values for a union, no seventh one. "A wrong value for a
  union must be wrong for ALL its arms", which is not always possible, so that is investigated on its own, after this
  part.
- Owner, 2026-12-26: a class registered with `registerClassSerializer` mocks as a real instance everywhere, Node
  included (part 6 builds it). So its invalid mock is an instance too (blocker 10). An unregistered class stays a plain
  object.
- Owner, 2026-12-26: an honest type for invalid mocks is decided after the feature. Until then the public type stays
  `DataOnly<T>`.

### Seams with the other parts

- Part 1: family pattern, call context `{r, o, d}`, pure draw helpers, `isMockSite`, the parity suite with
  `checkSameValues` and `ALLOWED_DIFFERENCES`, the real mock site in the type fuzz fixture, the type name list.
- Part 5: a type that recurses through a required union arm can still hold `undefined` there at the recursion limit.
  Part 8: a hook can supply any value. So a container must not trust its input's shape (blocker 6).
- Part 6 builds the instance of a registered class: `new Cls()`, or the registered `deserialize` when there is one, then
  the properties. This part calls the same step.
- Part 7a owns the card format's mock. Its wrong value becomes a pure helper here (blocker 8).
- Parts 7d and 7e: a key-count rule can remove an optional key, and key rules can add keys no member declares.
- PR #928: this part does not touch the restore emitters, `accessors.go` or the format count rules. No existing entry's
  bytes change, so no cache format bump is planned (if one is needed: main + 1, for whichever merges second).

## Blockers

**1. The position is known only after the whole value exists.** The pick needs the deepest depth and the number of
positions at each depth. Solution: the generated function runs twice over the finished valid mock. The first run only
lists positions, then the pick happens, then the second run breaks the picked one. One function, one order, so both runs
agree. Proven: a hand written copy of this form for a type with integer-like keys, optionals, an array of objects, a
record, a nullable object and a literal union gave the same value as today in 2000 of 2000 runs (4 probabilities, 500
seeds). Rejected:

- breaking while mocking: the pick would need another draw order, a structural format would redraw a candidate that was
  broken, and every valid mock would carry the code;
- making the type's mock twice with the same seed: there is no seed in native mode.

**2. The result is not a `T`.** Solution: a mapped type in the mocking subtree, `InvalidMock<T>` (name free), says what
it is: at every position the value itself or one of a closed set of wrong values (`string | number | boolean | null |
undefined | {rtInvalid?: true} | never[]`). The generated function returns `InvalidMock<T_<id>>`, so its text
holds no `any` / `unknown` and no lying cast. The public type stays `DataOnly<T>`, with the one library cast that exists
today. Checked with `tsc --strict --noUncheckedIndexedAccess --exactOptionalPropertyTypes`:

- arrays **and tuples** must map to `readonly InvalidMock<item>[]`. Mapping a tuple slot by slot, or an array through
  the mapped type, fails on recursive types with TS2589 (`type J = string | J[] | ...`, `type R = [number, R?]`).
  With the plain array form both compile, and so does `type E = number | {l: E} | [E, E]`;
- the array must be `readonly`, or a `readonly` tuple in `T` is refused; object members drop `readonly` so the copy
  can be written; natives (Date, Map, Set, URL, Temporal) are kept as they are.

Rejected: `123 as never` (compiles, but hides the lie in generated code and throws under scriptc); `as unknown as T`
(the family may not say `unknown`); a new Go printer for a per-type `I_<id>` module (a whole new type printer and kind
walk for what one mapped type says).

**3. Which sites carry the code.** Solution: every mock site demands the second function beside `mk`, except on a
scriptc target, where the value cannot leave the function anyway. Cost: about the size of `mk` for the same type (for
the guide's `User`, about 225 characters against 226, written by hand in the expected form, plus the entry's own 150 or
so; the run type graph of a similar type is 1,066 bytes). It is not compiled at run time until the first `invalid: true`
call. The guide says mocks belong in tests and seed scripts, not in shipped code. Rejected:

- demand it only when the factory options say `invalid: true`: a per-call `invalid: true` would then throw. A breaking
  change the owner did not ask for;
- both functions in one entry: the same bytes, but always read and compiled together, and it breaks the "one entry,
  one function" shape every family has;
- a helper walking the value over a table of wrong values from the build: smallest, but it walks values of unknown
  shape, which is the interpreter this feature removes.

**4. Some of today's breaks cannot be typed.** The typed function reads a value through its type. It cannot walk inside
an `any` / `unknown` / `object` value, read a member the value type does not have (a method, a symbol), or read arm 2's
value as arm 1. Solution: the position rules under Design. They also make those types sound. The seeded invalid output
of those types changes, which the owner accepted. Rejected: keeping today's positions with untyped reads.

**5. A break inside a union arm may land on another arm.** Solution, decided at build time and conservative:

- at most one arm that can hold a plain object (object literal, intersection, user class, `object`): walk it, the other
  arms cannot take an object back;
- several, all sharing one required literal property with a different literal each (the existing flat union layout
  already finds that property and prints the test): walk the arm the value has. The shared property itself is a leaf
  whose wrong value is picked against all the arms' literals together;
- several without it: the value is one leaf, replaced whole;
- the same for arrays and tuples: one such arm is walked, several make one leaf.

Arms count as the validator sees them. One it drops (`{a: symbol}`) does not count. One that can never exist
(`{a: never}`) does, though the mock never picks it: the validator takes `{b: 123}` as that arm.

A native arm (Date, Map, Set, ...) never takes a plain object, so it does not count, but the test that picks the object
arm must rule it out first (the layout has that test too).
Rejected: calling each arm's validator to find the arm (validators on every mock site, and "arm 1 also accepts the
broken value" stays unsolved); the existing "may this type take that type's value" check on every pair (more unions
walked, but it must be asked again for every key at every depth; the literal rule covers the unions people write).

**6. The valid mock may not have its type's shape.** `type Expr = {k: 'lit'; v: number} | {k: 'add'; l: Expr; r: Expr}`
can hold `undefined` in `l` at the recursion limit, and a hook can supply a string where an object is expected. Today's
walk replaces such a value whole. Solution: a container checks its value first (is it an object, is it an array). If
not, the position is a leaf and nothing inside is read.

**7. A third function on mock sites.** Part 1's marker injects one list of functions per mock site, and a site is recognised by
its marker, not by an exact list. Solution: add `mi` to that list, nothing else changes there. The shared tables a family needs are the ones
part 1 lists in its blocker 6 (operation, cache module, families count, signature row, `familyMeta`, the no-root-code
list, the nested diagnostics exemption, codegen mirrors).

**8. No second copy of the pick and the card's wrong value.** The old invalid walker stays until part 10 and needs both.
Solution: move them, and the old walker calls them.

- The pick becomes one function over the two lists (depths and leaf flags). Today's `chooseInvalidTarget` filters its
  targets, builds the lists and calls it.
- The string's draw and the card's changed digit become the pure helpers. `negativeFor` calls them and
  `negativeForStringFormat` goes. Their file is part 1's draw file, which keeps its bodies in the package build, so
  ordinary code can call them.
- What stays twice until part 10 is the wrong constant per kind: printed by Go, and a switch in the old walker. Nothing
  can serve both without generating one from the other, and the same-values check compares every one of them.

**9. The same-values check must allow the listed changes on random types too.** `checkSameValues` knows only the valid
path, and most random types contain something from the list under "Seeded output". Solution:

- with `invalid` in its options, the walker side runs the invalid walker, and the generated side runs the same internal
  function `createMockDataFn` runs (mock, list, pick, break). Values and draw logs are compared as for a valid mock;
- each reason is one entry in `ALLOWED_DIFFERENCES`, matched by a test on the run type ("holds a union with two
  object-like arms"), so it works for fixed and random types;
- a matched type may differ only from the pick on: the valid mock and its draws must still be equal, and the generated
  value must fail the validator (the unions of Limits apart);
- the report counts the types compared exactly and the allowed ones, so the list cannot quietly cover everything.

**10. The copy of an instance is not an instance.** `{...v}` of a registered class gives a plain object, while its valid
mock is a real `Money`. Solution: build a second instance with part 6's step, from the **valid** values, then set the
declared properties, the picked one to its wrong value.

- A registered `deserialize` never sees the wrong value: it could throw on it, or repair it.
- Registration is known only at run time, so the generated code asks the registry as part 6's does, and copies with
  `{...v}` when the class is not registered. A break of the whole value (`'not-an-object'`) builds nothing.
- The validator reads a class by its properties, never with `instanceof`, so the broken instance fails like a plain
  object.
- The constructor runs once more per broken instance.
- Rejected: a plain object (the invalid mock would differ from the valid one in more than one value); changing the valid
  instance in place (a hook may have supplied it); `Object.create` with the same prototype (skips the constructor, so
  methods that read `#private` fields throw).
- A setter that refuses or repairs the wrong value: the wrong value is defined as an own property, so no setter runs.

None found for: the wire, client bundles (mocking is its own import), circular entries (values are finite, functions
call each other as in part 5).

## Design

### End state

**The family.** Operation `mockInvalid`, tag `mi`, not public, factory `createMockDataFn`. Same guide family as part 1
(`removeUnknownKeys`): this one really takes a `T` and returns a copy of it, so it is even closer.

```ts
// sketch, names are the build's
function mi_User(v: T_User, b: MockBreak): InvalidMock<T_User> {
  const bad = typeof v !== 'object' || v === null;
  if (isBroken(b, bad)) return 'not-an-object';
  if (bad) return v;
  b.depth++;
  const o: InvalidShape<T_User> = {...v};
  o.name = isBroken(b, true) ? brokenString(b) : v.name;
  if (Object.hasOwn(v, 'age')) o.age = isBroken(b, true) ? 'not-a-number' : v.age;
  o.home = mi_Address(v.home, b);
  b.depth--;
  return o;
}
```

- The value is the accessor, as in every value family. `MockBreak` is the state of one invalid mock: the random source,
  the current depth, the two lists (depth and leaf flag per position), the running position number, and the number to
  break (none in the first run). Internal, exported type-only like part 1's context, and in the same type name list.
- Every position asks `isBroken` exactly once, in today's order. It records the position in the first run and answers
  true once in the second.
- Starting the copy from `{...v}` keeps what today's copy keeps: key order, undeclared keys, symbol keys, methods of a
  `nonDataTypes` mock. Only declared positions are written. The input is never changed.
- Properties are visited in the order `Object.keys` gives: integer-like names first, ascending, then the declaration
  order. The build knows it. An object with an index signature loops over `Object.keys(v)` instead and sends each key
  to its declared member, or to the signature the validators check that key with (the existing signature order and key
  tests).
- An optional member under a key-count or key-name rule asks whether the key is the value's own (`in` would find the
  inherited `toString`). Any other declared key always is there, an absent optional holding `undefined`.

**Positions and wrong values**, the visitor's arms:

- string, number, bigint, boolean, literal, enum, null, undefined, void, template literal: a leaf with the constant of
  the table above; a string goes through `brokenString`, a credit card through `brokenCard`.
- object literal, intersection, user class, array, tuple, rest: walked, with the check of blocker 6 (the copy of a
  class: blocker 10). Every rest item uses the rest's own item type, and the items after the rest are counted from the
  end (nothing optional can follow a rest). An item read by a computed index is cast to its own type (`v[i] as T_User`):
  checked with the same strict `tsc` flags.
- an optional `never`: a leaf, `'unexpected'`.
- Date, Map, Set: a leaf. URL, Temporal: replaced whole, not flagged as leaf (parity).
- `object`: a leaf, replaced whole, never walked.
- any, unknown: not a position, the value is kept.
- union: blocker 5. The wrong value for the union itself is picked **at build time**.
- a required `never`, and every kind that is not data (symbol, regexp, function, method and call signatures, Promise,
  non-serialisable natives): not a position inside a parent, since the validator does not read the member. As a root,
  the constant of the table (no validator exists there, it always throws), except `never`, whose mock already threw.
- property, index signature, tuple member, parameter, rest: reached through their parent, as in part 3 and part 2.

**The union's constant.** Today's six candidates, in today's order, with today's test: an arm takes a candidate by its
kind alone. The first one no arm takes is printed. When every one is taken, today's answer is printed too: a short
`typeof` chain over the valid value (a string → `123`, a number → `'not-a-number'`, ...). For such a union that value
can be valid (Limits). Both are the owner's decision: this part does not look for better values.

**Types with no invalid value**: `any` and `unknown`. An object or array always has one: itself, replaced whole. When no
position exists, `createMockDataFn` returns the valid mock unchanged, as today for `any`.

**Helpers.**

- Pure, called by generated code, in part 1's helper file: `isBroken`, `brokenString` (one draw, then `123`),
  `brokenCard` (the same draw, then the changed card or `123`; `123` when the value is not a string). The last two take
  the random source, so the old walker calls them too (blocker 8).
- Ordinary module code, called by `createMockDataFn` and by the old walker: the pick over the two lists. The arithmetic
  is today's, in the same order, since the float rounding decides which position wins. The first position stands in when
  the root is none, as today.

**Runtime.** With `invalid` set and an `mi` entry present: run `mk` as for a valid mock (hooks included), run `mi` to
list, pick, run `mi` to break. The lookup is by tag and type id, at the first invalid call, kept after. The "`invalid`
is off" condition goes away. A type with no `mi` entry, or a call whose valid mock still runs on the walker, runs the
old invalid walker whole until part 10, never half of each. Only the root options are read: `invalid` or
`invalidLeafProbability` inside `tupleOptions` / `paramsOptions` does nothing, as today.

**On a scriptc target** no `mi` is demanded, so `invalid: true` keeps today's path and today's result until part 10.
Which targets skip it is a profile capability with its reason ("a typed result cannot hold a wrong value"), never a test
on the target's name. Part 10 then makes it a clear error that says invalid mocks need Node.

**Seeded output, stated exactly.** Same seed, same options, `invalid: true`: the same value as the fixed walker's for
every type, except types that contain one of these:

1. an `any`, `unknown` or `object` value that the mock filled with a non-empty object or array;
2. a union with two or more object-like arms (object, class, native, `object`) or two or more array / tuple arms;
3. rest items after the first, where the item type is a string literal, null, undefined, an enum, a union, or holds one,
   and any tuple with items after its rest;
4. two or more index signatures;
5. a member the validator does not read (symbol, regexp, function, Promise), or a key no member declares;
6. a class registered with `registerClassSerializer`: the old walk copies the instance into a plain object, and reads the
   keys the instance holds itself, which a constructor can set in another order and which leave out getters.

In such a type any seed can change, since the number and depth of the positions steer the pick. Valid mocks never
change.

**Kind walks under the visitor contract.** Two:

- the family's `EmitVisitor`: every kind, no `default`, labelled `//mion:visitor TestFamilyEmitters_EveryKindHasARow`,
  with its own grid column (`code` for every kind of the arms above, the record, Map and Set shape rows too) and its row
  in `TestEmitVisitor_UnwalkedKindsKeepTheirAnswer`. It uses part 1's partial coverage option only while the stages
  land;
- "does an arm of this kind take this candidate": a one-node helper, every kind listed, labelled `//mion:every-kind`
  with its own row test over every kind and all six candidates. The existing wire-kind bit set cannot replace it: it
  says a string literal takes any string, and `'on' | 'off'` would change from `'rt-invalid'` to `1234.5`.

Both live in the package that already runs the contract check. No TS kind walk is added. The old invalid walker's two TS
kind tables stay exempt until part 10 deletes them.

### Stages (each leaves the tree working)

1. **Types and helpers.** `InvalidMock<T>` with its type tests, `MockBreak`. The pick and the card move, the old walker
   calls them (blocker 8, ids regenerated). Every existing invalid mock test passes unchanged.
2. **Family skeleton.** Operation, cache module, tables, signature row, grid column. Every arm answers "not generated".
3. **Arms**: leaves and unions of leaves, then containers, then unions with containers, with the Go output tests.
4. **Demand and dispatch.** The demand, `isMockSite`, the runtime path, the invalid mode of `checkSameValues`, the
   parity and validator suites, the fuzz oracle, one real `invalid: true` call on a scriptc target, the size numbers
   (before and after for the `User` app and the run-types test build time) in the PR.
5. **Docs and passes**, each its own commit.

## Tests

- **Go, grid and rows**: the column and the two row tests. Break one row on purpose, watch it fail, restore it.
- **Go, output**: per kind, the typed entry has no `any` / `unknown` word, returns `InvalidMock<T_<id>>`, and asks each
  position once. Integer-like property names come first. The union constant for: literals, enum with number, object with
  null; the `typeof` chain for the JSON type. Tagged, untagged, native-plus-object and two-array unions. A mock site
  demands the three entries, a scriptc site two, a mock-only site keeps its format diagnostics.
- **JS, pick and helpers**: before the move, record what the pick answers over a spread of position lists and
  probabilities 0, 0.3, 0.5, 0.85, 1 and out of range (below 0 means 0, above 1 means 1, unless the walker fixes made it
  throw), and what the card and string breaks give for a few seeds. Kept as a table test over the moved functions.
- **JS, parity**: the parity suite runs `checkSameValues` with `invalid: true` over every case, seeds 1..50,
  probabilities 0, 0.5, 0.85, 1, both call shapes (`createMockDataFn<T>()` and `createMockDataFn(value)`), on the
  factory and per call. Only the six reasons are allowed differences, and one that no case needs fails. New cases: a
  tuple with items after its rest, a class with a static, `key0` next to a string signature, a symbol-named and a
  `__proto__` property, an optional `never`, a registered class.
- **JS, the checker's invalid mode** must fail on broken functions: a wrong pick, one draw too many, a wrong constant,
  and an allowed type whose "invalid" value is valid.
- **JS, the promise**: every case of that suite and every validation suite case: the invalid mock fails its own
  validator, for probabilities 0, 0.85 and 1. Exceptions are listed by name, with "accepts everything" or "a union
  today's list cannot break" as the reason. Every row of the measured table above is a case, now at 0%, but the last
  two.
- **JS, depth odds from the public API**: mock the same seed valid and invalid, find the depth of the first difference,
  check the documented odds on a type with four levels. This replaces the internal checks of the distribution test,
  which still run on the walker until part 10.
- **JS, registered classes**: with a zero-argument constructor and with a `deserialize`, as a root, a property and an
  array item: the invalid mock is an instance, its methods run, exactly one property is wrong, and `deserialize` only
  ever saw valid values. An unregistered class, and a class unregistered between two calls, gives a plain object.
- **JS, the rest**: absent optional members and slots can be broken, and a `toString` a key-count rule removed is not a
  position; the card gives both a non-string and a broken checksum; hooks and invalid together (a supplied value of the
  wrong shape does not throw); a type that hits the recursion limit; `nonDataTypes` keeps its members in the broken
  copy; `{a: any}` always breaks the object itself.
- **Types**: `InvalidMock` over the recursive types of blocker 2, `readonly`, optional, enum, record; `MockTypeFn` pins
  unchanged. The `compile-cli-ts` strict test gets the entries of its mock sites checked too.
- **Unchanged**: every mocking suite, the playground engine tests, the scriptc suites and their pins (none raised).

## Docs

Page `container/website/content/02.runtypes/02.guide/07.mocking.md`, existing section "Generating Invalid Data":

- the promise becomes true for nearly every type, so keep the sentence and add the exceptions: a type that accepts
  everything, like `any`, comes back valid, and a union that takes nearly every kind of value, like a JSON type, may;
- "a valid value with one field replaced": add that a union of objects with no shared literal field is replaced whole.

The example (`mocking-invalid.ts`) stays as it is. Its claims are now covered by the suite.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Yes, no new lane. The oracle is free: an invalid mock must fail its validator.

- **Type lanes** (`types`, `nondata`): through part 1's real `createMockDataFn<T>()` site in the fixture, whose entry
  now brings the `mi` function too. After its valid mock, each drawn type is mocked with `invalid: true` on a seed from
  the iteration, at 0.85 and 1. Violations: the validator accepts it, or a type with a generated mock has no `mi`.
  Skipped and counted, with a ceiling so the skip cannot swallow the lane: a type whose first run lists no position, and
  one that holds a union today's list cannot break (every candidate taken, or `[]` picked beside an `object` arm). Types
  whose validator always throws are skipped as today.
- **The same-values check** on random types runs once more with `invalid: true` (blocker 9), beside the valid
  comparison.
- **It really ran**: part 1's counter also counts the `mi` calls, and the smoke test asserts them for its shapes, a
  tagged union included. The `nondata` lane gets a floor for them, just under the measured share.
- **Value lane** (`unit`): the oracle over its fixed targets, recursive ones included, which the type lanes cannot run.
  Its own corruption check stays: it breaks deeper and more varied values.
- Prove it: make one arm return the valid value, watch the oracle and the comparison fail, restore it.

**Budget** (owner, 2026-12-29): the full run of the invalid checks is for the release CI only. A normal PR runs them on far
fewer types than the rest of the fuzzing, so CI gets no slower: a fixed small share of the drawn types, picked by the seed.
Measure the time added to the PR lanes and write it in the PR. The floors and ceilings above count the share, not all types.

## Out of scope

- Deleting the invalid walker, its two kind tables, their tests on hand-built nodes, the contract exemptions, the
  invalid mode of the same-values check, the partial coverage option and the clear error on scriptc: part 10.
- A wrong value that no arm of a union accepts, for every union: investigated on its own, after this part.
- A public type or function for invalid mocks: decided after the feature.
- Building the instance of a registered class: part 6.
- The test tree's own corruption code (value and type fuzz lanes): stays.
- Breaking inside a Map or Set, wrong values for other formats (an email without `@`): nobody. Today does neither.

## Limits

- The type still says `DataOnly<T>` for an invalid mock.
- Invalid mocks do not work on a scriptc target: there the result type cannot hold the wrong value.
- A union of objects without a shared literal field, and a union of two array types, are only broken whole. Their inside
  is never the wrong part.
- A type whose validator the user replaced (`overrideValidate<T>`) may accept the wrong value.
- **Some unions still give a valid "invalid" mock**, as today. Those whose arms take all six candidates: the JSON type
  (`123`, 100% of the time), or `{a: string; j: Json}` (about half). And those where `[]` is picked beside an `object`
  arm: `string | number | boolean | object`, 100%.
- Every mock site off scriptc carries the second function, used or not.

## Done when

- `invalid: true` runs a generated function for every type off scriptc, both call shapes, factory and per call, with
  hooks. The dispatch condition is gone.
- Every invalid mock of the parity and validation cases fails its validator, but for the listed exceptions. An invalid
  mock of a registered class is an instance. The fuzz oracle is green on the type lanes and the value lane, and the
  floor shows `mi` really ran.
- `checkSameValues` with `invalid: true` finds no difference from the walker, for fixed and random types, but the six
  listed reasons. The pick and the card's wrong value exist once.
- The entries' TS output holds no `any` / `unknown` and type-checks under the strictest tsconfig.
- Both new Go kind switches are labelled, with row tests seen failing once.
- No valid mock changed. No scriptc pin was raised.
- The guide section says what the code does. The simplify-docs pass ran on every touched page and the
  simplify-comments pass on every touched source file, each committed on its own.

## Owner questions

None left. Decided while planning: the wrong value is **defined as an own property** of a registered class instance, so no setter runs.
A setter that throws (`set n(v) {if (typeof v !== 'number') throw …}`) or converts (`Number(v)`) would otherwise break the mock or make it
valid. `mock.n` reads `'not-a-number'`, the mock is still an instance, and the validator refuses it.

## Findings for the owner (rule 2, not built)

- **F-A: the playground's retry loop** (up to 12 tries until the validator refuses) exists because of the bug above.
  After this part it always stops at the first try, except for the types listed in Limits. Smallest follow-up: one call.
- **F-B: leaf only (`invalidLeafProbability: 1`) never picks a URL, Temporal, `ArrayBuffer` or Promise.** For `{u: URL}`
  the whole object is replaced, though the guide says 1 breaks a leaf. `{d: Date}` breaks `d`. Kept by parity. Smallest
  fix: flag them as leaves. It changes seeded output for such types.
