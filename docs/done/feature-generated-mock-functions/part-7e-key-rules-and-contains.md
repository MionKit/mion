---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 7e: key rules and `contains`

## Size

`complex`, one PR. It adds draws to arms that already exist (array, tuple, object, `Map`, `Set`), one emitter step ("does
this value fit that type?") and one ("draw a value that fits all of these types"), and it lets the walker ask the real
validator. No new layer, option, diagnostic or wire change.

Final size: as planned. One PR, all stages. In TypeScript output a few shapes stay on the walker: see "What is still on the
walker after this part".

## Problem

After parts 1 to 7d, a type with one of these rules still has no generated mock, and neither has any type around it:

```ts
type Tags = TF.FormattedArray<string[], {contains: 'x'; minContains: 2}>; // at least two 'x'
type Env = TF.FormattedObject<Record<string, string>, {propertyNames: TF.String<{maxLength: 3}>}>;
type Row = TF.FormattedObject<{id: string; n_a?: unknown}, {patternProperties: {'^n_': number}}>;
createMockDataFn<Tags>()(); // walker
```

The walker tests its candidates with its own **loose matcher** (`childMatch.ts`, 411 lines), a second and different
opinion of what `validate` accepts. So it throws for types that have valid mocks, and returns mocks `validate` refuses.
When this part is done these types run generated code, which asks the child's real `validate` function, and **no type is
left on the walker because of one of these rules alone** in JavaScript output. Part 10's table lists what stays.

## Context

### Preconditions

- Parts 1 to 6 and 7a to 7d are merged, and the walker's known wrong values are fixed on main. Parity
  below means parity with the **fixed** walker. One fix there is used here: declared names are skipped when renaming a
  key. The counts below were taken before those fixes: take them again.
- Part 1 gives exact seeded parity and generates template literals. A format transform also applies to nested values,
  before the checks, in the walker too (7a). A union tries its next arm after every sampling failure (fixed walker).

### What this part builds on

- Part 1: family tag `mk`, signature `(c: MockCall) => T_<id>`; `c.r` the random source, `c.o` the options bag the walker
  holds at that node; `CodeNS` = no entry = the walker; the shared check `checkSameValues`
  (`packages/run-types/test/util/sameValues.ts`), which compares values and the draw log, for fixed and random types.
- Part 2: the shared **"mock this child" step**, the only way an arm compiles a child; `itemContext(c)`: `itemLevel` + 1,
  item cap = round(cap / (1 + 2 × the new `itemLevel`)); `slotContext(c, i)`; tuples fill a typed list, cast once.
  **No arm prints the literal `c`**: it reads its current accessor.
- Part 3: the object literal in graph order, then the index signature loop. Under scriptc a mixed object keeps its index
  keys in a second record and returns `{..._r, ..._x} as T` (scriptc bug 11).
- Part 5: the step pushes a recursion frame for the node it enters. A redraw enters the type again **from the owner's
  context**, so frames do not pile up.
- Part 6: `Map` and `Set` loops written in the generated function.
- 7a: the constraints step, inside out: draw, hook check slot, structural attempts, transform.
- 7b: every sampling failure is an `Error` named `MockSamplingError`, made by the one pure function `mockSamplingError(message)`.
  Every union with two or more arms prints the loop that tries the next arm, so this part only throws through that helper.
- 7b keeps `stringParamsAccept.ts` alive for the loose matcher only. It stays with the walker until part 10.
- 7d, which left a seam for this part: one test answers `CodeNS` for the three rules. Remove it. Its names are
  `mockBounded`, `mockAttemptContext`, `mockMeets` and `mockIsNew`, and its accept test is the walker's own rule, not the
  validator's check (reasons in 7d's done doc). Reused as they are:
  - the 32 attempts around the node's draw and the pure `attemptContext(c, attempt)` (from the 17th, `arrayLength =
attempt % 3` for the whole subtree). 7d prints the loop for a node with one of its four annotations **and none of this
    part's rules**: drop that second half, and only that. This part's draws then sit inside one attempt and read the
    attempt's context, and a throw leaves the loop at once. A node with only this part's rules has no annotation, so no loop;
  - the length clamp, the "is this value new?" helper, and the one Go function that decides what counts as a key (PR #928's
    open decision stays one line). `maxProperties` for the extra keys below calls the same hoisted count;
  - one Go function for "may this key exist" (`closed`, `closedPatterns`), which this part extends with `propertyNames`;
  - for objects: string, number and template index keys live in **their own record** (`Record<string, V>`, called `_x`
    below) until a last step writes them to the object. scriptc refuses to delete a key from an object that also has
    declared ones (SC1090). `object` and `{}` use one local typed `Record<string, unknown>`, with plain writes and `delete`.

### Where the rules can sit (enforced by the build, so no arm is needed elsewhere)

- `contains`: arrays, tuples, `Map`, `Set`. `patternProperties` and `propertyNames`: object literals, `object`, `{}`,
  plain classes, arrays and tuples (their keys are the indexes, `'0'`, `'1'`). Anything else is a build error
  (`invalid_params.go`, `takenRulesVisitor`).
- A `contains` or `patternProperties` child that is not data (symbol, function) is a build error, and so is
  `minContains` above `maxContains`, at mock sites too. `never` is allowed.
- On a node: `contains` = entries `{child, min, max}` (`max` -1 = none), `patternProps` = entries `{source, key?, value}`,
  `propNames` = a list of types a key must fit. `closed` (7d) is a list of allowed keys. The part 5 question "is this
  type on a cycle" already walks all three (`reflection.EachRefSlot`).

### What the walker does, to reproduce draw by draw (`mocking/mockType.ts`)

**The rule types of a key.** `closed` or one `propNames` entry refuses the key: **no value may sit there**. Else the
value types of the patterns matching it, in list order (`new RegExp(source).test(key)`), maybe none.

**`drawFitting(rule types, base type, context)`** draws one value fitting all of them:

1. A rule type of kind `never`: nothing fits, no draw.
2. The types are the rule types, then the base (the slot, item or property type) when there is one. Order: the types with a
   format first, then the others, each group in list order.
3. For each type in that order: the _others_ are the types with another id. None: draw once, keep the value untested, and
   let any error out. Else up to **16** draws, keep the first value every other type accepts. A sampling failure moves to
   the next type, another error is rethrown.
4. A type id listed twice is tried twice. No type gives a value: "nothing fits".

**Arrays**, after the clamped length draw. `drawItem(i)`: `drawFitting(rule types of i, item type)`; nothing fits:
throw when `i < minItems`, else the array ends there.

- No `contains`: 7d's plain and unique loops, over `drawItem`.
- With `contains`:
  1. Per entry: `min > max` throws. Else `min` draws of the child, each tested against the item type.
  2. With `uniqueItems`, all matches must be distinct, else throw.
  3. While matches wait, or the list is shorter than the length, and fewer than **64** fillers were tried: stop if the
     index takes no value; put the **first waiting match** that fits the index's rule types; else count one filler,
     `drawItem`, stop if none, drop it if **any** `contains` child accepts it, drop it if not new under `uniqueItems`.
  4. A match still waiting throws.
- `contains` skips the "too few unique items" throw of the unique loop: the structural attempts catch it.

**Tuples**, after 7d's shaping, for each index of the value in order: no rule types → keep. Else redraw with
`drawFitting(rule types, slot type)`, also an absent optional slot. Nothing fits: a required slot throws, an optional one
ends the tuple there, a rest one ends only the rest. Then `contains` can only be checked, not built: any `min > 0`, or
more accepted items than `max`, throws.

**Objects**, after 7d's trims and top-up:

1. _Names_, for each key of the object in key order. A refused declared key: required throws, optional is deleted. An
   undeclared key is **always** deleted and renamed: up to **8** names drawn from `propNames[0]` with the object's own
   options; a name that is not a string, is declared (also one that was just dropped), is `in` the object
   (inherited names count), or is refused, is skipped. The value
   is kept. No name after 8: the key is gone. With a `never` entry, no name is drawn.
2. _Pattern values_, for each key with at least one matching pattern: an absent optional key is deleted (nothing drawn);
   else redraw with `drawFitting(rule types, declared property's type ?? index value type)`. Nothing fits: required
   throws, else deleted.
3. _One extra key per pattern_ that has a key type, while the key count is below `maxProperties`: draw the key with the
   object's own options, skip it when it is not a string, is `in` the object, or is declared. Its rule types must exist
   and not be empty. Then draw its value as in 2.

**`Map` and `Set`**, after the clamped length draw. Per entry: `min > max` throws; else each match gets up to **32** draws
until it can be added (a taken key or member, by SameValueZero, or not new under `uniqueItems`, is dropped), else throw.
Fillers: up to `max(length, 1) × 32` tries, dropped when any `contains` child accepts them, or when they cannot be added.

- `Set` match: the child's draw, must fit the member type.
- `Map` match: the child's draw, `[key, value]`. Not a pair of 2: both halves are `undefined`. A half its own type refuses
  is redrawn from that type. The pair must then fit the child.

**The item cap.** Items, `contains` children, `Map` and `Set` members: `itemContext`. **Pattern values and the redraw of a
rest item divide by `1 + 2 × itemLevel` and do not raise the level**, because the walker's stack holds the object or
tuple at that point, not a collection inside it. Fixed slot redraws, names and pattern keys do not shrink.

### Errors to keep, word for word (tests match them)

Each ends with "Supply its values with a mock hook", the first one excepted.

| Text                                                                                                                                                                                                                                                                       | Sampling failure     |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------- |
| `Cannot mock contains: minContains exceeds maxContains — the schema is provably empty.`                                                                                                                                                                                    | no, rethrown at once |
| `Cannot mock contains: the contains child and the items type are contradictory.` (Set: `the Set member type`, Map: `the Map entry type … (a Map entry is its [key, value] pair)`)                                                                                          | yes                  |
| `Cannot mock contains with uniqueItems: the contains child cannot produce enough distinct values.`                                                                                                                                                                         | yes                  |
| `Cannot mock contains: a Map holds one entry per key, …` / `a Set holds one copy of a member, …`                                                                                                                                                                           | yes                  |
| `Cannot mock contains over a tuple (prefixItems) base.`                                                                                                                                                                                                                    | yes                  |
| `Cannot mock a constrained child (<reason>).` Reasons: `the key rules leave no index for a value \`contains\` needs`; `no value found for index 0 \| property 'a' that fits patternProperties and its own type`; `closed or propertyNames refuses index 0 \| property 'a'` | yes                  |

Three reasons disappear with the loose matcher: `no runtime test for …`, `cannot test a candidate against …`, and the
depth message (`MAX_MATCH_DEPTH`).

### Loose matcher against `validate` (2026-12-26, throwaway copy of the repo)

The walker ran twice per type, seeds 1 to 200, once with each. 71 types over every rule and base. 49 types gave the same
200 results. The other 22 are the changed types table below. Run again on 2026-12-28: every count still holds.

2,000 random rule types, 40 seeds each: 1,682 unchanged, 318 changed, no new invalid mock. **10 types go from a value to a
throw**: 4 gave invalid mocks before, 6 gave valid ones. Those 6 are lists that need items, but every item the draw can
give matches `contains`, and a match is never a filler:

```ts
TF.FormattedArray<{a?: number}[], {contains: {a?: number}; minContains: 0; minItems: 1; maxItems: 4}>;
```

The old matcher wrongly refused `{}`, so a few items got in. `string[]` with `contains: string; minContains: 0; minItems: 1`
throws for the same reason, before this part too. Owner, 2026-12-28: accepted, see row 70 of
`small-finds-of-the-generated-mocks.md`.

### Decision: the real `validate` replaces the loose matcher

Owner, 2026-12-26: **yes**. Seeded output changes only for a type with one of the three rules, and only for one of these
causes. Any other cause goes to the owner first.

| Cause: the old matcher | Example |
| --- | --- |
| refused an optional member or slot that holds `undefined` | `{a?: number}[]` contains `{a?: number}`, for the mock `{a: undefined}` |
| gave up on, or refused, a type inside itself | `Rec[]` contains `Rec`, `interface Rec {v: string; next?: Rec}` |
| had no test for a format, or threw on its params | `string[]` contains `CreditCard`; `bigint[]` contains `BigInt<{min: 0n}>` |
| took values the format refuses | `UUIDv4[]` contains `UUIDv7`; `string[]` contains `IP`, for the filler `'M=y(]}:X'` |
| took any object for an object or record type | `{a: {a?: number}}` with pattern `'^a'`: `unknown`; `unknown[]` contains `Record<string, number>` |

**The changed types table**, seeds 1 to 200 per type:

| Type                                                                                   | Today                                              | With `validate`               |
| -------------------------------------------------------------------------------------- | -------------------------------------------------- | ----------------------------- |
| `{a?: number}[]` contains `{a?: number}`; the same for `Set`                           | throws "contradictory" 90 times                    | works; 108 other lists change |
| `Map<string, {a?: number}>` contains `[unknown, {a?: number}]`                         | throws 54 times                                    | works; 146 others change      |
| `[string, number?][]` contains the same tuple                                          | throws 89 times                                    | works; 110 others change      |
| `Rec[]` contains `Rec`, `interface Rec {v: string; next?: Rec}`                        | always throws                                      | works                         |
| `StringDate<{format: 'DD-MM-YYYY'}>[]` contains the same date                          | always throws                                      | works                         |
| `string[]` contains `CreditCard`                                                       | throws 197 times                                   | works                         |
| `Date[]` contains a bounded `Date`                                                     | throws 197 times                                   | works                         |
| `bigint[]` contains `BigInt<{min: 0n}>`                                                | throws 197 times ("Cannot convert 0n to a BigInt") | works                         |
| `Record<string, number>` with `CreditCard` names                                       | throws 197 times                                   | works                         |
| `Record<string, number>` with `DD-MM-YYYY` date names                                  | `{}` 197 times                                     | 197 filled records            |
| `UUIDv4[]` contains `UUIDv7`; a `Map` with the same clash                              | invalid mock, always                               | clear throw                   |
| `{a: UUIDv4}`, pattern `'^a'`: `UUIDv7`                                                | invalid mock, always                               | clear throw                   |
| `{a: {a?: number}}`, pattern `'^a'`: `unknown`                                         | invalid 122 times                                  | valid                         |
| a bounded `Date[]` contains `Date`                                                     | always throws                                      | 191 throw another text, 9 work |
| `string[]` or `Set<string>` contains `IP` / `IPv4`                                     | valid                                              | 194 or 195 change             |
| `unknown[]` contains `{a?: number}`, `Record<string, number>` or a template-key record | valid                                              | 186 to 188 change             |

Tiny example of the last kind: the old matcher took any text with a `:` for an IP address, so it dropped the filler
`'M=y(]}:X'` from `string[]`. Now it stays, and the items after it move. Both lists are valid. So this is more than wrong
throws put right: some valid seeded values become other valid values.

### Typing and scriptc probes (hand written code in the shape of Design)

- TypeScript 6.0.3 with `strict`, `exactOptionalPropertyTypes`, `noUncheckedIndexedAccess`: a call to a function typed
  `(v: unknown) => v is T` **narrows the candidate**, so arrays, matches, fitting draws, `Map` halves and union values need
  no cast. Also when the two types have nothing in common (the value becomes `never`, which fits anywhere).
- scriptc 0.5.1, `--strict --tier static-only`: the `contains` loop, the fitting draw with its try/catch, the names loop on
  a plain record, tuple redraws, reading `Object.keys` of both locals and `delete` on a non-readonly local build static and
  match Node. On the dynamic tier (normal build fine, same values): the final `{..._r, ..._x}`, and the **validator** of an
  object, class, `Set` or `Map` child, since a validator takes `unknown`. A `Date`, string or number child is static.
- A typed `Set` or `Map` can be passed to such a validator: scriptc bug 14 is only about `ReadonlySet<unknown>` parameters.

### In flight

PR #928 edits the restore emitters, `accessors.go` and the format count rules. This part touches none of them. No disk
cache bump is expected (new `mk` files only). If an existing file's bytes change, it is main + 1 for whichever merges
second.

## Blockers

**1. Something must replace the loose matcher.** It is run-time code reading the type graph, and part 10 deletes it.
Solution: the child's own `validate` function, called as a normal dependency on another family, as `parse` and the union
encoders do (`registerRTLookup(CrossFamilyVariantHash("validate") + "_" + id)`). It is the function that later judges the
mock, so the mock and the rule cannot disagree. Seeded output changes for the causes in the owner's decision
(Context).

**2. A child whose `validate` accepts all, or nothing.** `any` / `unknown` have no useful function, and `never` or a non-data
type has one that always throws. Solution: decide it at build time with the shared answer `parse` uses (`checkedMatchOf`):

- _all_: no test is printed;
- _none_: the constant "no", and no dependency: `contains: never` matches no filler, a `never` pattern fits nothing, a
  `never` name refuses every key;
- _test_: `val_x.fn(value)`. **Not** `?.fn(value) ?? true`: a missing function must fail loudly, never accept.

Trap: that answer reads the family option `keepsNestedNonData` (removeUnknownKeys sets it). The mock family must not, or
a `symbol[]` child is judged as data. Test it.

**3. The typed output must stay free of `any` / `unknown` and of casts.** Solution, for a value that fits as it is: always
**call** the validator, never print a leaf check inline (`Number.isFinite(v)`). The call narrows the
candidate, and it also honours a validator the user replaced, which the shared inline check does not look at. The lookup line prints the _validator's_ signature, which
holds the word `unknown`, as in every typed family with such a dependency. So the "no `any` / `unknown`" Go test skips
the lookups of another family, and only those.
Rejected: a lookup typed with the candidate's type (another signature for the same function; a validator reads `unknown`
on purpose).

Under scriptc the call does not narrow one object type to another (workaround `value-of-another-object-type`). There,
TypeScript output passes the value and the validator to the pure function `mockNarrow`, which returns `{value}` or
`undefined`. JavaScript output prints the plain test. A `Set` or `Map` cannot be narrowed that way
(`value-of-another-collection-type`), so those shapes stay on the walker in TypeScript output.

**4. The proof against the walker breaks when the matcher differs.** Solution: this PR makes the walker ask the same
validator. `childSchemaMatches` first looks for the child's `val` function, by its exact key: one built with options can
answer differently. A noop accepts all. With no such function, or one that always throws, the old rules answer. The
dependency of the `mk` function brings the validator, so for **every** type with a generated mock both sides use one
matcher. `ALLOWED_DIFFERENCES` gets no entry from this part, for fixed and random types alike. It also keeps one answer for a program that uses hooks, which run on
the walker until part 8.
Rejected: listing the changed types as allowed differences (random types cannot be listed); no parity for these types.

**5. A fitting value can be `undefined`.** `{a?: X}` or an `unknown` slot may draw it, so "nothing fits" needs its own answer.
Solution: the fitting draw returns `{value} | undefined`, as the walker does.

**6. The patterns can only be tested at run time.** Names and extra keys are drawn, and Go has no JavaScript regex engine to
judge the declared ones. Solution: each regex is a hoisted constant (`hoistRegex`, as `validate` does), tested against the key
when the mock runs, for declared keys and tuple indexes too. The _order_ of the types is known at build time and the
non-matching ones are skipped, which gives the walker's order. Rejected: Go's `regexp` for the declared keys, to print
less code: another regex dialect, so a wrong "never matches" would give an invalid mock.

**7. An undeclared key cannot always be written into the object's own type.** `T_<id>` of an object with
`patternProperties` has no index signature (`looseIndexSig` in `kinds.go`), so its keys cannot be written one by one. Solution:
7d's `mockBoundedObject` as it is: the index keys stay in a record of their own. They
were joined by `{...record, ...indexed}`, which crashes natively beside some calls (`record-union-literal-as-unknown`) where
the walker did not. `mockSetIndexKeys` now sets each one with `Reflect.set(record, key, indexed[key])`. That also changes the
printed text, not the values, of two shapes without a rule of this part: declared keys with an index signature and a key
maximum or `closed`, and natively index values of another type than the own keys. `mockIndexKeys.test.ts` crashes without it.

**8. Key order decides draw order, and the targets do not agree on it.** JavaScript lists integer-like keys first (`0`, `1`,
then `a`). A scriptc object with declared keys lists an added integer-like key after them: `{n: 1}` plus `b`, `a`, `1` gives
`n,1,b,a`, Node gives `1,n,b,a`, and the merge does the same. Names and pattern values both draw key by key, so one seed
would give other values there.

Solution: **never read the order from the finished object**. One pure helper takes the keys of `_r` and of `_x` and answers
the JavaScript order: integer-like keys by number, then the rest of `_r`, then the rest of `_x`. Each pass takes its list from
it once, at its start, then dispatches on the name. The merge or 7d's last step comes after the last draw.

- Integer-like means what JavaScript means: `0`, or digits with no leading zero, below 4294967295. So `'01'`, `'-1'` and
  `'4294967295'` are ordinary names.
- `_x` is a pure record, and scriptc orders those as Node does. The helper sorts again, so nothing depends on that.
- Node's seeded output does not change: the helper gave exactly `Object.keys({..._r, ..._x})` for 200,000 random key sets.
  A scriptc 0.5.1 binary gives the same list as Node, on the static tier.
- For `object` and `{}` it gets the keys of the one local.
- Rejected: reading the merged object (the bug above, and dynamic tier); listing the two locals one after the other (Node
  needs `{a: string; [n: number]: string}` to draw for `0`, `1`, then `a`, so its seeded values would change).

**9. A circular child.** The loose matcher gave up below 16 levels and refused `{next: undefined}`. Solution: nothing to build. The
validator is recursive, and part 5's visit counters end the draw, since every rule child goes through the shared step. Past
the last level a required child throws a `MockRecursionError`, which counts as a sampling failure.

**10. New diagnostics or bytes at a mock-only site?** Checked in `module.go`: a site reports another family's findings only
when its family adopts them, and `mk` adopts none. Only an entry that _throws_ is always reported, and blocker 2 never
depends on one at the root of a child. Test: the key rule corpus, mock sites only, reports nothing new. Bytes: a bundle that
mocks gains the validators of the rule children only. A bundle that does not mock gains nothing.

None found for: the wire, public types, other families' output.

## Design

### Two emitter steps

**"Fits"**: value + type → _always_, _never_, or a call (blocker 2). Every arm goes through it, nothing else tests a
candidate.

**"Draw a fitting value"**: rule entries + base type (or none) + context → a local function of the key, printed once per base
type and owner:

```ts
// patternProperties {'^0$': TF.Integer}, item type number. ci = itemContext(c)
const fit = (k: string, call: MockCall): {value: number} | undefined => {
  const p0 = re0.test(k);
  if (!p0) return {value: <draw item>};                                   // the only type left: untested, errors pass
  try { for (let i = 0; i < 16; i++) { const value = <draw integer>; if (val_item.fn(value)) return {value}; } }
  catch (e) { mockTryOther(e); }
  try { for (let i = 0; i < 16; i++) { const value = <draw item>; if (val_int.fn(value)) return {value}; } }
  catch (e) { mockTryOther(e); }
  return undefined;
};
```

- One block per listed type, in the walker's order, each guarded by its pattern's test, each checking the _others_ that
  are active. Same id as the drawn type: no check. A type listed twice keeps two blocks.
- The return type is the base type, since the base is always checked or drawn. With no base, it is the union of the
  pattern value types.
- `closed` and names are not in it: the arm asks "may a value sit under this key" first, because the error differs. That
  test is a list lookup for `closed` and one "fits" per `propNames` entry.
- No rule matches and none can refuse: the arm prints no fitting code at all, and stays 7d's.
- It is code, not a pure helper: a helper would need a generic signature and a list of closures per draw. The
  "constrained child" text around a reason is two Go constants, printed into each `mockSamplingError` call. The walker keeps
  its own copy until part 10.

**Every draw goes through the shared "mock this child" step**, entering the rule's type node directly (no property or slot
frame, as in the walker), from these contexts:

| Draw                                         | Context                                                         | Cursor step part 8 adds                  |
| -------------------------------------------- | --------------------------------------------------------------- | ---------------------------------------- |
| `contains` child of an array, `Map` or `Set` | the collection's `itemContext`                                  | `item`                                   |
| filler, item redraw                          | the same `itemContext`                                          | `item`, `mapKey`, `mapValue`, `setValue` |
| redraw of a fixed tuple slot                 | `slotContext(i)`                                                | `slot`                                   |
| redraw of a rest item                        | `slotContext` of the rest slot, then the shrink without a level | `slot`, then `item`                      |
| property name, pattern key                   | the object's own                                                | none, the owner's cursor                 |
| pattern value of a declared key              | the object's, shrink without a level                            | `property`                               |
| pattern value of another key                 | the same                                                        | detached, no hook                        |

"Shrink without a level": cap = round(cap / (1 + 2 × `itemLevel`)), every other field copied. It is `itemContext` called with
the level lowered by one, so there is one division and no second helper.

### Arrays, `Map`, `Set`

With `contains`, the fill loop becomes the match list and the 64 filler loop above; without, 7d's loops call `fit` where
they drew an item. A sketch for `string[]`, `contains: TF.IP`, `minContains: 1`:

```ts
const m: string[] = [], out: string[] = [];
for (let i = 0; i < 1; i++) { const v = <draw ip>; if (!val_item.fn(v)) throw <contradictory>; m.push(v); }
for (let t = 0; (m.length > 0 || out.length < n) && t < 64;) {
  if (m.length > 0) { out.push(...m.splice(0, 1)); continue; }     // with key rules: the first match fitting the index
  t++;
  const v = <draw item>;
  if (val_ip.fn(v)) continue;
  out.push(v);
}
```

- Several entries share `m`, in order, and a filler is dropped when any child accepts it.
- `min > max` is a build error, so the type stays on the walker.
- A child that fits nothing needs no special case. `contains: never` with `min` 1 throws the `never` mock's own message.
- `Map`: the drawn child is a value of its own type. Test "is an array of 2" and take the halves, test each against the key
  and value type, redraw a refused one, then test the pair. The key and value draws keep their order.
- `Map` and `Set` keep part 6's collection as the "taken key" test (`has`), so no second set is needed. `uniqueItems` uses
  7d's "is it new?" helper, asked **after** the taken key, as today.

### Tuples

The redraw pass, then the `contains` count, run on part 2's typed list, after 7d's dedupe and cut, before the one cast.
Each fixed slot has its own `fit`, the rest item one more. The pass runs over the indexes the list has: an index past the
last slot belongs to the last slot. 7d's `closed` cut moves **into** this pass (first line for each index), because the
walker does both in one loop: slot 0 is redrawn before slot 1 is refused.

### Objects

The draw becomes 7d's steps 1 to 5 (declared literal `_r`, index record `_x`, `closed`, top-up, trim), then names, pattern
values, extra keys, then the last step of blocker 7.

- `_x` holds the index signature's value type when there is one, else the union of the pattern value types. For `object` and
  `{}`, everything stays in 7d's one `object` local: their values are the user's own pool.
- "Is this name `in` the object" asks both locals, so inherited names count as today.
- A declared key: `delete` or a write on `_r`, typed `MockMutable<T>`. Each declared property has its own `fit`, with its own
  base type, chosen by name.
- A method or other member `T_<id>` drops can be hit by a pattern when `nonDataTypes` is on. TypeScript output leaves
  such an object to the walker (7d's `mock-count-of-a-dropped-key`).
- The key count for `maxProperties` is 7d's one count, over both locals.
- Names and pattern values walk the key list of blocker 8's helper. `_r` and `_x` never hold the same key, since declared
  names are never given to an undeclared one.
- The last step gives the walker's key order on Node: declared keys keep their place, renamed and extra keys come at the end.

### What is still on the walker after this part

In JavaScript output, nothing stays because of a rule. In TypeScript output, these stay:

- a rule on a collection whose value or match must become another type, with a `Set` or `Map` inside, and a `Set` item or
  `Map` key of another object type. scriptc cannot turn one into the other. In three pools of 70 random types with rules,
  11, 8 and 20 stay;
- an object with a method that the pattern or the names can hit.

Both are rows of part 10's table, with the formats that stay there. Left, for other reasons:

| Shape or call                                                                                                                                 | Why                     | Ends in     |
| --------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------- | ----------- |
| a call with a hook                                                                                                                            | hooks                   | part 8      |
| `invalid: true`                                                                                                                               | invalid mocks           | part 9      |
| kinds that never stand alone (type parameter, infer, ref, enum member), an odd index key kind                                                 | cannot be a mock's type | part 10     |

A rule **on or around** one of these stays with it. Check the list at the end by turning every remaining mock `CodeNS` into
a named reason. Another one is a hole of an earlier part: report it.

### Stages (each leaves the tree working)

1. **"Fits"** with its Go tests, the shrink and key order helpers with their tests, the error text helper. No type changes path.
2. **`contains`** on `Map`, `Set` and arrays, with the walker asking the validator. Both land together: that is the commit
   that changes the values of the changed types table.
3. **The fitting draw**, on arrays, then tuples with their `contains` check.
4. **Objects**: names, pattern values, extra keys, the merge, over every object base.
5. **Closing**: grid cells, fuzz floor, scriptc lists, the "still on the walker" check.
6. **Passes**: simplify-comments, simplify-docs, each its own commit.

This part adds no walk over kinds. If the build needs one, it is a visitor with a labelled switch and a row test
(`ts-go-runtypes/AGENTS.md`, `docs/done/feature-visitor-contract-test/`).

### Owner's rules for the build

- No architecture change beyond the umbrella. A bug fix found on the way is only the smallest fix.
- Anything else found is not built in. It is reported with a tiny example, and the owner decides.
- Seeded output changes **only** for the causes under the owner's decision. `mockSeed.test.ts` pins none of
  them, so it passes as it is. Another change needs the owner's word first.

## Tests

- **Go, "fits"**: _all_ for `any` and `unknown`; _none_, with no dependency recorded, for `never`, a symbol, a function, an
  empty enum, `symbol[]`; a call for the rest. A child with a replaced validator calls the replacement.
- **Go, entries**, JS and TS: a rule node has an entry whose dependencies name the children's `val` functions; no `any` /
  `unknown` outside another family's lookup; no literal `c` below the root; a regex with quotes and slashes is escaped.
- **Go, golden entries** (`mock_rules_test.go`): one node per rule and base, in JavaScript and TypeScript output. They
  replace the planned grid rows and diagnostics corpus: the site tests of the three rules report nothing new.
- **Pins** (`mockRulePins.ts`): the seeded values of 115 types, 92 recorded on the walker before this part, 23 that moved.
- **JS, key order helper**: equal to `Object.keys({...a, ...b})` for random key sets with `'01'`, `'-1'`, `'1.5'`, `''`, `'4294967294'`
  and `'4294967295'` among them. A scriptc case mocks `{n: string; [k: number]: string}` with a pattern matching all keys and
  gives Node's value for each key, for the same seed.
- **JS, `checkSameValues`** on the types of `mockKeyRules.test.ts`, `containsClassItems` and `respectCollectionKeywords`, both call
  shapes (`createMockDataFn<T>()` and `createMockDataFn(value)`), and assert the generated function ran. Seeds 1 to 200, with
  item caps 3 and 60 and `optionalProbability` 0, 0.5 and 1. Plus cases for each rule of Context:
  - a type listed by two patterns; a base with a format beside a pattern without one, and the reverse; a pattern that is `never`;
    `any` as base; a value that is `undefined`;
  - `contains` with two entries, with `uniqueItems`, with key rules that make a match wait, `min` 0, `max` 0;
  - an array, tuple slot and property with no fitting value: required, optional, rest, below `minItems`;
  - tuple slots with their own `tupleOptions`; nested lists under a pattern and in a rest redraw (the cap without a level);
  - objects: `object`, `{}`, a class, a readonly property, an index signature with declared properties, a number index
    (blocker 8), `closed` with names, `maxProperties` met before the extra key, a method under `nonDataTypes`;
  - a circular type as `contains` child and as pattern value; a rule type under a union with a fallback arm.
- **The changed types table**: one test per row, the new result, 200 seeds, each value accepted by `validate`. Each fails before.
- **Errors**: every text of the table, and whether a union tries its next arm after it.
- **Oracle**: every mocked type above validates.
- **scriptc suites**: `ContainsNative`, `KeyRulesNative` and `RulesPins` run in a binary every case scriptc accepts, against the
  walker. `scriptcStrictMockRules` pins 154 SC6107 findings, 149 of them without rules. No existing pin rises.
- **Existing suites**: all mocking suites unchanged. A test that expects a removed error text changes with its row.

## Docs

The mocking guide page (`container/website/content/02.runtypes/02.guide/07.mocking.md`): check what it says about `contains`,
key rules and the "constrained child" errors, and correct only what the real validator makes wrong. If every line still holds, no
page changes.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change
touched, review its report against the code, and commit it as its own commit.

## Fuzzing

No new lane. The type generator has all three rules, but only for lanes that never draw a value, and always with simple
children (`contains` a `number`, the pattern `'^n_'` with `number`, names of at most 3 letters).

- 7d gave one test of the `types` lane a "count rules only" setting (`countRules`). This part's rules join it there. The
  `nondata` lane waits for row 61 of `small-finds-of-the-generated-mocks.md`.
- The `contains` child is a `number` or the item type itself. Wider children ran once by hand: 987 random rule types and 1,600
  without rules, against `main`. 37 changed, all with `contains`, each for a cause of the owner's decision.
- Rules checked: a mock validates, and `checkSameValues` finds no difference. A sampling failure is compared as a throw
  and counted, not failed. The lane has no floor on the share that gives a value.
- Move the rule shapes over in the smoke test. Rules first, per the fuzzy-testing skill.

## Out of scope

- Hooks on the nodes drawn here: part 8. The contexts it needs are in Design's table.
- `invalid: true` for these types: part 9.
- Deleting `childMatch.ts`, the walker's half of blocker 4 and the fallback: part 10.
- Bounds, `uniqueItems`, `closed`, the attempts: 7d. Generators and fitting text to a length: 7b.

## Limits

- **Fillers never match a `contains` child**, also without `maxContains`, as today. `string[]` with `contains: string` is always
  just the minimum number of items, and throws when `minItems` asks for more. `{a?: number}[]` with `contains: {a?: number}`
  now does the same. Before, it gave a value on some seeds.
- A rule with few fitting values can still fail its 16, 32 or 64 draws and throw, asking for a hook.
- `contains` over a tuple with a minimum above 0 still throws.
- Under **strict** scriptc, a rule whose child is an object, class, `Set` or `Map` calls a validator on the dynamic tier. A
  validator for typed input (`typedInput`) is no way out: its parameter is `T`, and the candidate has another type. The
  scriptc strict feature re-plans mocking after this feature.
- Until part 10, a type still on the walker uses the validator when the program has it and the old rules when not, so its
  mock can depend on that. Only the shapes of "still on the walker" are concerned.
- Each declared property of an object with patterns prints its draw twice (first draw, redraw), even when the pattern can
  never match its name (blocker 6).
- On the scriptc target the finished object can list an integer-like key after the declared ones (7d's limit). The
  values and draws are Node's (blocker 8), only the key order of the result differs.
- Open-ended Temporal bounds stay within microseconds of the bound.

## Done when

- Every type with `contains`, `patternProperties` or `propertyNames` runs a generated, typed function, alone and nested, in
  both call shapes.
- `checkSameValues` finds no difference with the walker, in values or draws, for the fixed cases and the random types.
  `ALLOWED_DIFFERENCES` has no entry from this part.
- Seeded output changed only for the causes of the owner's decision, listed in the PR.
- In JavaScript output no type is on the walker because of one of these rules alone. Every shape left is a row of part
  10's table, with its reason.
- The entries' TS output has no `any` / `unknown` of its own and type-checks under the strictest tsconfig. No scriptc pin was
  raised.
- No new diagnostic at a mock site. The grid, the row tests and every existing test pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Owner questions

None left.

## Findings for the owner (rule 2, not built)

Rows 70 to 74 of `small-finds-of-the-generated-mocks.md`.

## What differs from the plan

- `mockTryOther` and `mockNarrow` are new pure functions. `mockNarrow` has one parameter typed `unknown`, marked
  `scriptc-allow SC6107`.
- Two workarounds and two scriptc bugs (36, 37) joined the registry.
- Two types that can never overlap get no validator call. The entry prints the answer, since scriptc refuses the test.
- One helper for the shorter lists of a redraw, not two.
