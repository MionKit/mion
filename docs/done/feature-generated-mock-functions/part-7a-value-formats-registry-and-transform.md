---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 7a: value formats, functions users register, the format transform

## Size

`complex`: two PRs across Go and TypeScript (owner side, 2026-12-28), so that the second one must show zero changes of
mock values:
- **7a1**: nested transforms in today's code (stage 1, blocker 1). The only change of seeded values.
- **7a2**: stages 2 to 5. It adds one optional capability to the Go format emitters, one field to the mock call context,
  one field to the disk cache entries, and moves the format draws into pure functions. No new diagnostic, option or
  public type name. It does not split: a formatted string needs all four to be right at once.

Final size: as sized. 7a1 is #968. 7a2 is one PR, about 920 lines of source added. The card number draw has its own file, because
`mockRandom.ts` imports the other draws and the card table brings the format types with it.

## Todo check (2026-12-28, against part 6)

1. `MockRandom.isSeeded` exists: blocker 5 needs no new flag.
2. The user's functions and the built-in formats are already two maps, and an `undefined` answer defers. `registry` must
   store the user's function itself, with the fallback in `getMockingFunction`, so that `f.format` never reaches a built-in.
3. The walker has `samplingError`: 7b only makes a pure copy of it.
4. The context also has `itemLevel`, `visit`, `pastLimit` and `ending`. 7a2 adds `f` at every place that builds one.
5. A refused format (`FormatAnnotation.Refused()`) keeps no `mk` entry. Ask it first: only then is "not found" an unknown name.
6. Part 6 generates a plain `URL`: reuse its text.
7. `isMultipleOf` has no pure twin, Go prints the condition inline. The walker's own function moves.
8. A template literal with a format: its kind draws, and the registered function is asked for the template literal kind. As an
   index key it is printed with no registered function and no transform. The other key kinds are counters.
9. A type with an `overrideFormatTransform`, and each type holding it, stays on the walker (part 10 has the row).

## Problem

After part 6, a formatted value still has no generated mock, and neither has any type around it:

```ts
interface User {id: TF.UUIDv4; email: TF.Email; age: TF.Integer; site: TF.Url; tag: TF.Lowercase<{mockSamples: ['VIP']}>}
createMockDataFn<User>()(); // runs on the runtime walker
```

When this part is done:
- string, number and bigint formats and a formatted `URL` run a generated, typed function, alone and nested, except the
  few forms that can fail to find a value (7b);
- a function given to `registerMockingFunction` is asked by generated code, as today;
- a format's `transform` applies wherever the string sits. Today it is lost below the root:

```ts
type Low = TF.Lowercase<{mockSamples: ['A']}>;
createMockDataFn<Low>()();      // 'a'
createMockDataFn<{a: Low}>()(); // {a: 'A'} today, {a: 'a'} when done
```

## Contract for parts 7b to 7e and 8

Names are this plan's. The build may pick others, the shapes stay.

**1. How a format mocks: an optional capability on the Go format emitter**, like the one for format transforms. It gets the
annotation, the accessor of the node's own mock context and the emit context, and gives one of three answers:

| Answer | Meaning | Who |
| --- | --- | --- |
| a draw | an expression of the node's type, replacing the kind's draw | 7a: value formats. 7b: generators and draws that can fail. 7c: dates and Temporal |
| the kind draws | the annotation changes nothing in the draw itself | `TF.Date` with no bound (7c), the structural formats (7d) |
| not generated yet | `CodeNS`: no entry, the walker runs | what 7b to 7e still own. None left after 7e |

- An emitter without the capability is "not generated yet". A Go test lists those by name, and the list only shrinks.
- A format name Go does not know (`TypeFormat<string, 'myOwn', {}>`): the kind draws, as today (checked: same value as a
  plain `string`).
- The format is asked **before** the kind's draw is made, so no helper is hoisted and then unused. True for every kind,
  classes included.
- The capability reports no diagnostic. Mock sites keep their own format checks.

**2. The order in the constraints step, from the inside out:**

1. **the draw**: the user's registered function, else the format's draw, else the kind's draw;
2. **the hook's value check** (part 8): asked first at run time. A value from the hook means no draw and no registered function;
3. **the structural attempts** (7d): each try runs 1 and 2 again, with the attempt's context;
4. **the format transform**, last, on the accepted value only.

- **A string** is rewritten whatever its source is (drawn, registered, hook). An `undefined` answered by a hook is returned as it is.
- **A node with children** (7d, 7e) already holds rewritten children when they were drawn. So its own `fmt` function runs
  **only on a value supplied whole**, by a hook or by a registered function, **or when its type or a part of
  it has an `overrideFormatTransform`** (the row says so with one flag), and never on another drawn one. A second pass changes the
  items again, because `replaceAll` is not idempotent. Seen today: `R` rewrites `a` to `aa`, and
  `FormattedArray<R[], {minItems: 1; maxItems: 1}>` gives `['aaaa']` when
  the program also mocks `R` alone. Such a node prints the supplied value as its own
  branch: accepted → `fmt` → returned. A type with no rewrite prints no branch and no call.
- One Go function builds the layers. A capability never wraps anything itself.
- What counts as a key is decided in one place, 7d's count function. This part counts no keys.

**3. The context field `f`: what a user registered at run time.** One object, always there, the same for every call:

```ts
interface UserMocks {
  format: (<T>(c: MockCall, id: string) => T | undefined) | undefined; // set by the first registerMockingFunction
  // 7b adds: generator(name, id, random)
}
(u0 = c.f.format?.<string>(c, '<node id>')) === undefined ? <built-in draw> : u0 // let u0: string | undefined
```

- `=== undefined`, never `??`: only `undefined` defers to the built-in, a `null` answer is the value, as in the walker. It costs one hoisted
  local per annotated type. The local is read right after it is set, so nested calls cannot mix it up. Tried: types under the strictest
  tsconfig with no `!`, static in scriptc, same output as Node.
- Printed on **every** node with a format annotation, whatever its kind (7c: `Date`, Temporal. 7d: arrays, objects).
- It looks the node up in the run type graph by id, takes the function registered for that node's kind, and calls it with the
  annotation, `c.r` and `c.o`. No function, or no answer → the built-in draw.
- A child context copies the field like every field it does not own.
- `f` serves generated code only. `node.generate(name)` stays on the hook's node, unchanged (owner, 2026-12-26), and part 8 wires it to 7b's
  generator door, not to `f`.

**4. A draw that can fail is not generated in this part.** So this part throws no sampling failure and needs no helper for it. The
fix PR gives the walker one way to recognise a sampling failure, and **7b creates the helper `samplingError`**. 7b also takes
the draws listed in blocker 3.

## Context

### Preconditions

- Parts 1 to 6 are merged.
- The bug fixes that come before part 1 (owner: "fix the found bugs first, then start other parts"). "The walker" below is the **fixed**
  one:
  - the wrong mock values: `multipleOf` stays inside the bounds, bigint bounds above the safe range work, a registered
    function that answers `undefined` gives the built-in mock, a union tries its next arm after a sampling failure.
    Must be on `main` first;
  - a mock site always loads the transform it asked for: merged.

### What this part builds on

- **Part 1**: family tag `mk`, `(c: MockCall) => T_<id>`, the context `{r, o, d}` (random source, the node's options, default
  options), pure draw helpers, `CodeNS` = no entry and no diagnostic. `checkSameValues` compares values and draw logs with the
  walker, for fixed and random types. Its rule: a draw is moved into a helper and called from its old place, never copied.
- **Parts 2 to 6**: every container arm, the shared "mock this child" step. An arm reads its **current accessor**, never the
  literal `c`. Part 3 answers `CodeNS` for a formatted index key, part 6 for a formatted `URL`.
- A formatted type prints without its brand: `T_<id>` is `string`, `number`, `bigint` or `URL`. No cast is needed for a draw
  (read in emitted type modules).

### How the walker mocks a formatted node today

1. The hook's value, if any. 2. The function registered for the node's **kind**, if the node has an annotation. 3. The kind's own
draw. Inside the 32 tries of a structural format, all three run again for each try. Last, the `fmt` function of the node's type,
if one was loaded.

The built-in formats sit in the same registry as the user's functions, one function per kind, each a switch on the format name.

| Format | Draw |
| --- | --- |
| `stringFormat` | the first that applies: `allowedValues` (a pick, no length filter); a generator (7b); samples, filtered by length first (own, else the pattern's, else the `disallowedValues` ones); `{}` or `e30=` for a JSON media type; random characters of `allowedChars`, else of the `disallowedChars` samples text; a pattern with no sample left throws; random letters and digits |
| its length | `length`; `int(min, max)`; `int(0, max)`; `int(min, min + 8)`; `int(1, 16)`. With a character set at least 1 |
| `uuid` | version 7, else 4 |
| `creditCard` | a network pick (also with one), then a sandbox number (`testCreditCards`) or prefix, length, digits, check digit |
| `ip` | v4, v6 or either, then `localhost` / loopback, address, port |
| `domain` | allowed values, or a name and a tld from their samples, or samples, or `example.com` |
| `email` | local part (a `stringFormat`) `@` domain, or samples, or `john@example.com` |
| `url`, `nativeUrl` | samples, or `https://example.com`. The object form wraps it in `new URL` |
| `numberFormat` | the bounds merged (`-99999` to `99999` when missing; `gt` / `lt` move by 1, by 0.01 with `float`), then an `int` or a float in the range, then the multiple. With no `multipleOf`, a crossed range that leaves the limits is replaced by the one between them (`uncrossRange`) |
| `bigintFormat` | the bounds merged (the stricter of `min` and `gt`, of `max` and `lt`; a one-sided bound past ±99999 gets a range 199998 wide), then the same through a safe integer, or one draw spread over a wider range, then the multiple |

- An empty own list (`mockSamples: []`) hides the pattern's samples and throws (checked). Keep that. Go's own sample reader falls through to the
  pattern there, so do not reuse its order.
- `domain`, `email`, `url` and `nativeUrl` with a length bound draw again, up to 32 times, until the text fits.
- A formatted index key is ignored: `Record<TF.UUIDv4, number>` gives `key0`, and `validate` accepts any key there (checked, 200 of
  200 valid, and `{nope: 1}` is valid too).

### Why nested transforms are lost

A mock site loads the `fmt` function of **its own type** only. The walker looks one up at every annotated node, and finds none below the
root. When another place in the program happens to load it, the nested value is rewritten:

```ts
createMockDataFn<{a: Low}>()(); // {a: 'A'}
createFormatTransformFn<Low>();  // added anywhere else in the program: the line above now gives {a: 'a'}
```

(Checked with seed 1. So today's value depends on unrelated code.)

### Decisions

- Exact seeded parity with the walker (part 1's recommendation).
- "No duplicated functionality at the end" (owner, 2026-12-26): one copy of each draw.
- Owner, 2026-12-26: **a transform also applies to nested values, and the walker gets it first** (blocker 1).
- Owner, 2026-12-26: **the disk cache re-checks samples for the mock family only** (blocker 2).
- Owner, 2026-12-26: `node.generate` stays on the hook node, unchanged for users.
- A registered function that answers `undefined` defers to the built-in mock: settled by the fix PR. Any other answer, `null` included, is
  the value, as today.

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond the umbrella. A bug fix found on the way is only the smallest fix.
2. Anything else found (bug, doubtful logic, new design, wider refactor, breaking change): describe it to the owner with a tiny
   example, do not build it.
3. Seeded mock output: **this part changes it only for strings with a `transform` below the root**, approved (blocker 1).
   `mockSeed.test.ts` has no such string and passes unchanged.
4. Every new Go kind walk is a visitor under the visitor contract test (labelled switch, row test). This part adds none: the
   capability is found by format name.

### In flight elsewhere

PR #928 edits the restore emitters, `accessors.go` and the count rules: none is touched here. This part edits the disk cache
entry. No format bump is planned (blocker 2). If one is needed, it is main + 1.

## Blockers

**1. Nested transforms: the walker must change too, or it stops being the oracle.** Solution: fix the cause, in
two small changes to today's code, before any format is generated:
- a mock site also loads the `fmt` function of every rewriting string a mock of its type can draw (`reflection.MockReaches`).
  An overridden string is skipped: today it loads its own or none. The site's demand is extended once, before the module
  entry lists what it loads and the `fmt` roots are collected;
- the walker runs a structural node's own `fmt` only on a value supplied whole, or when it runs an override (Contract, 2).

The walker's existing look-up at each node then does the rest, before the uniqueness, key and structural checks.
- *Proof.* The first change was built in a copy. `{a, b?, l: Low[], m: Map<Low, number>, s: Set<Low>, r: Record<string, Low>, u: Low |
  number | null}`: 200 of 200 mocks held an upper case letter before, 0 of 200 after. Two Map keys that become equal are one key. The
  Go tests of the resolver and the function families still passed, but for one
  broken by an unrelated disk cache experiment in the same copy.
  The second change was not prototyped.
- Gains: `ALLOWED_DIFFERENCES` stays empty; hooks and `invalid: true` (walker until 8 and 9) are right as well; seeded values change
  once, here, and not again each time a part takes a type off the walker.
- Cost: mock sites load some `fmt` functions that generated code no longer needs. Part 10 removes them with the site's `fmt` demand.
- **What changes in seeded output**: only types with a rewriting string below the root. For plain fields and items the draws are the same and the
  text is rewritten. Where two drawn values become equal, another number of entries is kept, so later draws move: Set items, Map keys, `uniqueItems`.
- **Side effects, accepted with the answer, to name in the PR**:
  - `FormattedArray<Low[], {minItems: 2; uniqueItems: true}>` with samples `'A'`, `'a'`: `['a', 'a']` today, invalid 200 of 200. Then a clear
    throw. With a third sample `'B'`, always valid.
  - `FormattedSet<Set<Low>, {minItems: 2}>` with samples `'A'`, `'a'` works today (`{'A', 'a'}`, not rewritten). **Then it throws**, because
    both become `'a'`. The same for Map keys. The type needs one more sample.
  - `FormattedObject<Record<string, number>, {propertyNames: Low}>` gets rewritten keys. Names that become equal are drawn again, so an
    entry can be lost.
  - a hook that supplies one item of a formatted list no longer has it rewritten: `FormattedArray<{a: Low}[]>` with the item `{a: 'A'}`
    gives `[{a: 'A'}]`, today `[{a: 'a'}]`. The same for any unformatted part of a formatted object, like a hooked `list` of
    `FormattedObject<{list: Low[]}>`. A whole list from the hook, and each string it supplies, stay rewritten.
  - a user's override of a formatted list gets items that are already rewritten: `(items) => ['got', ...items]` sees `'a'`, not `'A'`.
  - a formatted collection that holds an overridden type still runs its own transform on its drawn parts, so a `replaceAll` there can apply
    twice, as today whenever anything loads it.
  - a nested rewrite that breaks its own bounds (Limits) gives an invalid mock where it gave a valid one.
- Rejected: only generated code rewrites, with a list of allowed differences. Values would change again in 7b to 7e, and the exact check is
  lost for every type with a rewrite.
- Rejected: a run time copy of the rewrites in the walker (a second copy).
- Rejected: `createFormatTransformFn<T>` over the finished mock. It runs after the uniqueness checks: `['A', 'a']` passes as unique and
  becomes `['a', 'a']`, invalid 200 of 200 today for `FormattedArray<Low[], {minItems: 2; uniqueItems: true}>`.

**2. The disk cache can serve an old sample pool.** Two types that differ only in `mockSamples` share one id on purpose, and a cached
entry is checked by id, hash and type name. No entry printed samples until now. A mock entry does, so an edited pool would be ignored on a warm
build. Solution: each node recorded in a cached **mock** entry also keeps **a hash of its sample pools**, at any depth of the params (the
ones the id skips). Another hash = a miss. The entries of every other family stay as they are, bytes and hits.
- A pool the build generates from a pattern, with no seed, is new on every build (three builds gave three hashes). Such a mock entry
  misses every time. That is right: its text holds the pool.
- No format bump: an entry without the hash does not match a node that has a pool.
- `validate` keeps today's behaviour (owner, 2026-12-26): a bad sample edited in is reported on a cold build and lost on a warm one (Limits).
- Rejected: putting the samples in the type id (two pools for one type would be two types; the shared id is documented).

**3. Some draws can fail, and a union with such an arm must try the next one.** That is 7b. Until then the walker must keep those types.
Solution: these forms answer "not generated yet", and 7b takes them:
- `domain`, `email`, `url`, `nativeUrl` with a length bound that some possible value breaks (the 32 redraws). When every possible value
  fits, decided at build time from the pools, the draw is printed with no loop: that covers the presets (`TF.Email` is 7 to 254
  characters and all its samples fit);
- a `pattern` with no sample left after the length filter (the walker's throw; mostly a build error already);
- a number form for which the fixed walker throws, if the fix PR added one.

For 7b: **the pool must not be filtered at build time for the first group.** Filtering changes 53 of 200 seeds, because the walker redraws. For
`stringFormat` samples the walker filters first, so filtering at build time gives the same values (0 of 200 differ). The bound of a `URL` object
is checked on its `href`.
Rejected: generating them now with a plain throw. In `TF.Domain<{maxLength: 10}> | number` the generated union would throw where the walker
takes the number.

**4. scriptc: how the registered function is reached.** Tried with scriptc 0.5.1 (`build --strict --tier static-only`):

| Form | Result |
| --- | --- |
| a generic function member returning `T \| undefined` | static, same output as Node |
| a class with a `has()` method and a `got: unknown` field, cast at the read | dynamic (SC6107) |
| a function answering `unknown`, cast at the call | dynamic for a list type (SC6107) |

So the generic member is used. It also keeps the word `unknown` out of generated code, and has no state between two calls. The members of
`f` must be declared functions: an arrow function with inferred parameter types, written inside the object, was dynamic too.

**5. A UUID needs to know if the source is seeded.** Without a seed, version 4 comes from `crypto.randomUUID()`, and version 7 uses the real
clock with no draw for the time. That fact is private in `MockRandom`. Solution: one read-only `seeded` flag on it. Version 7 is then `now()` plus
`int(0, 0xffffff)` when seeded.
- The two functions move into pure helpers and the methods call them (part 1's rule). `crypto` is allowed in a pure function.
- `typeof crypto.randomUUID === 'function'` makes the function dynamic in scriptc. `try { return crypto.randomUUID(); } catch {}` before the drawn
  form is static and covers a page served without https, where `randomUUID` is missing.
- Rejected: generated code calls the methods (against the owner's pure helper decision).

**6. The transform must read its value once.** `capitalize` names the value twice, which would draw twice. Solution: the rewrite is hoisted as a small
function of one string, the way the email parts rewrite already is, and called with the draw: `lower(<draw>)`. One form for every rewrite.

None found for: the wire, bundles without mocks, public types (`seeded` is one added read-only member), the visitor contract.

## Design

### What is decided when

Go picks the one form that applies and prints only that. The table in Context runs at build time. Below, `ask(id, draw)` is short for the
printed test of Contract 3: the draw runs only when no registered function answered.

```ts
ask('JcUdeoy', uuidV4(c.r))                              // TF.UUIDv4
ask('S8IZdr9', pool0[int(c.r, 0, 2)]!)                   // TF.Email, the pool hoisted and typed string[]
ask('p1', charString(c.r, 'abc', int(c.r, 3, 11)))       // {allowedChars: 'abc', minLength: 3}
ask('B3IP0D1', intFormat(c.r, 1, 10))                    // {integer, gt: 0, max: 10}
ask('jq1', cardNumber(c.r, ['visa'], c.o.testCreditCards))
ask('jeEyRhB', new URL('https://example.com'))           // new URL is not allowed in a pure function
lower0(ask('dn', 'A'))                                   // a rewrite wraps everything
```

- A pick from one sample still draws. An empty `allowedValues` gives `''`.
- A pool is hoisted once per function and per content. Samples and character sets go through the existing literal quoting.
- `int` in the first `ip` branches stays `floor(float * 0xffff)` for a v6 group: an `int` would change the values.
- Bounds are numbers printed by Go: the merge of `min` with `gt`, the 0.01 or 1 step, `ceil` / `floor` for an integer, and the range `uncrossRange` answers: it depends on the parameters only. A bigint bound is reduced as the
  fixed walker does it.

### One copy of each draw

A new pure functions file for the format draws, beside part 1's: the UUIDs, the credit card (with the sandbox numbers), the IP forms, a text from a
character set, the letters and digits text, the number and bigint draws after their bounds are known. The walker's built-in format mocks and
`MockRandom` call them.
- The file is not in the hollow list, because the walker calls it, like the card functions. Part 10 decides again. The card helper reaches the existing checksum
  and network rule functions.
- What stays in the walker is the reading of params at run time, which part 10 deletes.
- `isMultipleOf` has a pure twin for validators. Use that one from the number helper if the results are the same, else move the walker's.

### The registry

The user's functions and the built-in formats are two things: `registerMockingFunction` fills the user's map only, and the built-ins are called by the walker
after it. If the wrong values PR already did this for `undefined` answers, reuse it. `registerMockingFunction` sets `f.format` the first time, so a function registered after
`createMockDataFn` still counts, and a program that registers nothing pays one `undefined` test.

### Index keys

Part 3's refusal of a formatted key goes. The key is printed by its kind, as the walker does. A registered function is not asked for keys, as today.

### Stages (each leaves the tree working)

1. **Nested transforms in today's code** (blocker 1): 7a1.
2. **The registry** and the `f` field on the context. Every place that builds a context (the factory, the same-values check) sets it.
3. **The sample pool hash** in the disk cache, mock family only.
4. **The draws moved** into the pure file, ids regenerated (`pnpm miondevx core codegen builtinpurefns`). Every mock test passes unchanged.
5. **The capability and the layers**: number and bigint, then strings, then `URL`, then the transform, then index keys. The grid rows flip here.
6. **The passes**: simplify-comments over every touched source file, its own commit.

## Tests

- **Go, grid**: the busy container rows are finally all generated, so for the mock family array, tuple, tuple member, object literal, property, property
  signature, index signature, union, class, promise and the record / Map / Set rows become `code`. The kinds nobody builds stay `unsupported`.
  Break one on purpose, watch it fail, restore it.
- **Go, the list of formats without the capability**, by name: it fails when a format is added with no decision, and when a listed one gets it.
- **Go, output**, in JS, typed and scriptc profiles, for each form of the table: the draw, no `\b(any|unknown)\b`, no unused helper (an unformatted draw is never
  hoisted for a formatted node), the slot on every annotated node, one hoisted pool for two fields with the same samples.
- **Go, seam**: no `mk` entry and no diagnostic for a generator, a date format, a bounded `Date`, a structural format, and each form of blocker 3.
- **Go, disk cache**: edit a declared pool, build warm: the mock entry has the new pool. Same for a pool nested in a domain part. An untouched
  pool is a hit. After the same edit, a `validate` entry is still a hit and its stored bytes have no new field.
- **JS, same values** (`checkSameValues`), seeds 1..50, 5 calls each, both call shapes (`createMockDataFn<T>()` and `createMockDataFn(value)`):
  - each row of the table with each of its branches; code points outside the basic range in samples and character sets; an own pool over a pattern pool;
    fractional and integer `multipleOf`; bigint bounds; every credit card network and `testCreditCards`; each `ip` form with and without port and localhost;
    domain and email parts; `URL` and `UrlHttp`;
  - each nested in an object, an array, a tuple, a union, a Map key and value, a Set, a record with a formatted key, a circular type;
  - each rewrite (`replace`, `replaceAll`, `trim`, `lowercase`, `uppercase`, `capitalize`, `stripSeparators`, email parts) at the root and nested.
- **JS, nested transform**: `{a: Low}` alone in its file gives `'a'`, with and without a hook and an unrelated `createFormatTransformFn`. `R` nested in an array gives
  `'aa'`, never `'aaaa'`. A registered function answering a whole formatted array gets the array's rewrite once.
- **JS, registered functions**: asked for string, number, bigint, `URL`; wins over the built-in; `undefined` defers, `null` is returned; registered after the factory was made; draws from the
  passed random source, so a seed repeats; receives the same annotation object and options as from the walker; its answer is rewritten.
- **JS, unseeded**: a UUID uses `crypto.randomUUID` when there is one, and works without it. The fuzz harness swap of `Math.random` still reaches every draw.
- **Existing suites, unchanged**: `mockSeed`, `mockSoundness`, `mockCreditCard`, `mockFormatTransformDemand`, `mockFormatSideEffects`, the format validation suites, the client
  bundle split test, the pre-publish e2e app (it registers a function).
- **Strict typed output** (`compile-cli-ts`): a mock site for each format form and for each rewrite.
- **scriptc suites**: pins kept, none raised. `URL` builds static with 0.5.1.

## Docs

Docs: none, because the mocking guide already says what this part makes true: "A format's `transform` (like `TF.Lowercase`) is applied to the mock", and the custom
function example's "defer to the built-in mock for everything else".

## Fuzzing

- The walker is the oracle: the type lanes already draw formatted strings and numbers, so `checkSameValues` covers them nested in random types. Bigints and cards: the fixed cases.
- Add a rewriting string with mixed case samples to the type generator if it has none, so nested rewrites are compared too.
- The formatted string moves from "not generated" to "ran the generated function" in the smoke test. Raise the `nondata` floor to what is measured: busy containers count from here.

## Out of scope

- Generators, `samplingError`, the union's next arm, the forms of blocker 3: 7b. String dates and times, bounded `Date` and Temporal: 7c.
- Count rules and the 32 tries: 7d. `contains` and key rules: 7e.
- Hook values: part 8. `invalid: true` and the wrong credit card digit: part 9.
- Dropping the mock site's `fmt` demand, the run time reading of params and the walker's built-in switch: part 10.
- Findings: nobody, until the owner decides.

## Limits

- The forms of blocker 3 and every type that holds one stay on the walker until 7b.
- A rewrite can break the format's own bounds: `String<{minLength: 3; mockSamples: ['  x  ']; transform: {trim: true}}>` mocks `'x'`, which `validate` refuses. Today only at
  the root, after this part also nested.
- A mock with an unseeded generated pool is never read from the disk cache.
- A formatted index key gives keys that do not follow the format, as today.
- A warm build still misses a bad sample at `validate` sites, as today. Edit `'aaa'` to `'bbb'` in
  `createValidateFn<TF.String<{pattern: {source: '^a+$'; mockSamples: ['aaa']}}>>()` and build again: no error. Delete the cache:
  `format-sample-mismatch`.
- Open-ended Temporal bounds keep their narrow spread (7c).

## Done when

- `createMockDataFn<T>()` runs a generated, typed function for every value format form outside blocker 3, alone and in every container kind, for both call shapes.
- A registered function is asked for every annotated node, and a rewrite applies once at every depth.
- `checkSameValues` passes for the fixed and the random types with an empty `ALLOWED_DIFFERENCES`.
- Seeded output changed only for nested rewriting strings, in 7a1. 7a2 changes none.
- An edited sample pool never gives an old mock on a warm build.
- One copy of each draw. The entries hold no `any` / `unknown` and type-check under the strictest tsconfig. No scriptc pin was raised.
- No page or example was touched, so no simplify-docs pass; if one was, the simplify-docs pass ran on it. The simplify-comments pass ran on every touched
  source file, each pass committed on its own.

## Owner questions

None left.

## Findings for the owner (rule 2, not built)

- **A rewrite can break the format's own bounds**, with no build error: the `trim` example in Limits, invalid at the root on every mock today. The build checks the samples before the rewrite, not after.
- **An empty own pool hides the pattern's pool**: `String<{mockSamples: []; pattern: {source: '^a+$'; mockSamples: ['aaa']}}>` throws at the first mock, and the build says nothing.
