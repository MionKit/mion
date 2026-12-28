---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 7b: string generators, sampling failure and the union's next arm

## Size

`complex`: one PR, in Go and TypeScript, no new diagnostic, option or cache field. The generators, the draws that try again,
the way a failure is marked, and the union's next arm are one chain: these are the first generated draws that can fail to find
a value, and the union must react to it. Splitting them would leave a union that throws where the walker does not.

## Problem

After part 7a, a string with a named generator still has no generated mock, and neither has any type around it:

```ts
interface Person {name: TF.String<{generator: 'lastName'; maxLength: 12}>; pet: TF.String<{generator: 'petName'}> | null}
createMockDataFn<Person>()(); // the walker, because of `generator`
```

The same is true for the few formats whose draw can fail, which 7a leaves here: `TF.Domain<{maxLength: 10}>`.

When this part is done:
- the 15 built-in generators and the custom ones run from generated code, with the same seeded values;
- there is **one copy** of each generator, used by generated code, by the walker, and by `node.generate(name)` in a hook;
- every string and number format 7a left on the walker for that reason is generated;
- a union whose arm finds no value tries its next arm.

## Context

### Preconditions

- **The walker's known wrong values are fixed.** It tries the next arm after every sampling failure (32 failed tries, too few distinct
  values, contradictory `contains`), and recognises every sampling failure one way. This part mirrors that walker.
- **Part 1**: family tag `mk`, `(c: MockCall) => T_<id>`, `c.r` the random source, `c.o` the options, `c.d` the default
  options. The draw helpers are pure functions in a file that keeps its bodies in `dist`, and `MockRandom` calls them.
  Rule: a draw is moved into a helper and called from its old place, never copied. `checkSameValues` is the shared proof.
- **Part 4**: the union prints one `switch` over one drawn index.
- **Part 7a** (its contract section wins where a name differs here):
  - the optional capability on a Go format emitter. It answers "a draw", "the kind draws" or "not generated yet". This part turns
    the last answer into the first for the forms below;
  - the context field `f`, one object that is always there, for what a user registered at run time. This part adds `c.f.generator`;
  - the order: a function from `registerMockingFunction`, the format's draw, the hook's check, the attempts, the transform;
  - the pure functions file for format draws, called by the walker too.

### What 7a leaves here

| Form | Example | What the walker does |
| --- | --- | --- |
| a `generator`, built-in or custom | `TF.String<{generator: 'lastName'}>` | below |
| `domain`, `email`, `url`, `nativeUrl` with a length bound that some possible value breaks | `TF.Domain<{maxLength: 10}>` | draws again until the text fits, 32 times, then throws "Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts …" |
| a `pattern` with no sample left after the length filter | `TF.String<{pattern: …'ab'; maxLength: 1}>` | throws "StringFormat: a `pattern` needs `mockSamples` …" every time. Mostly a build error already |
| a number that no value fits | only if the wrong values PR added a throw | copy that throw |

When every possible value fits, 7a already prints the draw alone (`TF.Email`).

Line numbers are left out on purpose: search by name.

### How the generators work today

All in `packages/run-types/src/mocking/generators/`.
- `mockFromGenerator(name, params, random)` is the only door. The walker's string format mock calls it, and so does
  `node.generate(name, params)` in a hook. It looks the name up in the built-ins, then in a map filled by
  `registerMockGenerator`. A built-in name cannot be registered again (it throws).
- A built-in is a list of **shapes**. A shape is a list of parts: a fixed text, a word list, or a run of digits. The draw
  picks a shape that can reach the wanted length, then a length per part, weighted by how many values have it, then the
  value. `loremIpsum` has 40 shapes (1 to 40 words) and starts from a natural count of 4 to 12.
- Then the **fit**: up to 64 draws. Each gives a few candidates, and the first one every format rule accepts wins. Order:
  1. only if too short: padded with digits when the value is digits only, then padded with more values joined by a space,
     then joined by nothing;
  2. the value padded with letters or cut to the length;
  3. the same with each refused character replaced (its other case, else a vowel for a vowel, else any allowed one).
- A candidate is made only when the one before it was refused, and making it draws. So the lazy order is part of the
  seeded output. Today it is a `yield` generator.
- Errors, texts pinned by tests: not registered; "returned a number, not a string"; "no run-time test for the string param
  'k'"; "64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator."
  Only the last one is a sampling failure.
- Go (`typefunctions/formats/mockgenerators.go`) holds the table of names and refuses a generator together with
  `allowedValues`, `contentMediaType` or `isRegex` (`GeneratorProblems`). `cmd/gen-mock-generators` writes the names and the
  replacement characters into `src/go-generated/`.

### Decisions

- **Exact seeded parity.** No seeded value changes in this part. All draws, their order and their arguments stay.
- **One copy** (owner, 2026-12-26: no duplicated functionality at the end). So the bodies become pure functions, and the
  ordinary code calls them. The precedent is `credit-card-pure-fns.ts`: a file missing from the list in
  `scripts/core/hollow-builtin-purefns.mjs` keeps its bodies in `dist`, so ordinary code can fetch and run them.
  Nothing here is a second copy "kept equal by a test".
- **The next arm after any sampling failure** (owner, 2026-12-26): the walker already does it when this part starts.
- Owner, 2026-12-26: **`node.generate(name, params)` stays on the hook's node, unchanged for users**, and every app that mocks keeps
  shipping all the word lists. So generated code and `node.generate` reach the same pure functions: generated code names the
  function, `node.generate` finds it by its name at run time (Design, the door).

### Checked by a prototype

The generators were rewritten as 23 pure functions in a copy of the repo and compared with today's code.

| Fact | Result | How to check again |
| --- | --- | --- |
| Same values | 60,000 random cases, 0 differences: the value or the error text, **and** the state of the random source after the call. 5,812 of them were failures. All 15 built-ins plus a custom one with accents and emoji; random lengths, characters with and without `ignoreCase`, 4 patterns, `disallowedValues` | stage 1 repeats it before the old code is deleted |
| Pure function rules | no diagnostic. `RegExp`, `Map`, `Set`, `JSON.parse` and `atob` are allowed in a body, `yield` is not | `mion compile` |
| TypeScript output | no error with `strict`, `noUncheckedIndexedAccess` and `exactOptionalPropertyTypes`; the only `any` was `MockRandom`, whose type name part 1 adds | `compile-cli-ts` |
| scriptc 0.5.1 | builds with the plain build; 50 lines of output equal to Node, failures included | `core scriptc-suites` |
| Speed | 50,000 values: `lastName` 847 to 274 ms, `loremIpsum` 1138 to 435 ms | - |

### Size of the word lists

Minified / gzip bytes.

| What | Size |
| --- | --- |
| An app that mocks, today | 85,147 / 30,236 |
| of that, the word lists | 12,039 / 5,330 |
| of that, the lists and the generators | 14,902 / 6,469 |
| Generated code, the shared part (draw, fit, rules, error) | 10,286 / 3,021 |
| Generated code, one generator with the shared part | from 10,571 / 3,121 (`postcode`) to 16,288 / 5,083 (`streetAddress`) |
| Generated code, all 15 | 31,616 / 9,391 |

- The generated sizes are for the default output, where each body is a code string. They are before the shared draw
  helper of part 1.
- The new file as ordinary code, kept whole for the door: 19,159 / 7,636, in place of the 14,902 / 6,469 of today.

**Who pays, after this part and after part 10:**

| App | Pays |
| --- | --- |
| never mocks | nothing |
| mocks, no generator in its types, no hook | all lists and generators once, for `node.generate`: about today's size, plus 1 KB gzip |
| the same, with a hook | the same |
| mocks a type that names a generator | that, plus the generated copy of what the type names: 3 to 5 KB gzip for one generator, 9.4 KB for all 15 |

- The last row is one source under one id that a bundle holds twice: in the module for run time names, and as generated code. The
  credit card functions do the same today. The build measures it again after part 1's shared draw helper.

### Rejected

- **Two copies and a parity test** (the split report's idea): against the owner's rule.
- **Generated code calls today's `mockFromGenerator` through a context field.** One copy, also in the bundle, but the owner decided
  that generated code calls the format generators as pure functions.
- **A second table of lists or generators for `node.generate`**: a second copy, kept only for hooks.
- **One pure function per generator with its own draw code.** 15 bodies with the same logic. With shapes as data there is one
  engine, and a generator is only its list.
- **One pure function per word list, all 11.** Only three lists have two users (first names, last names, countries). The
  others are inside their generator: fewer modules, same bytes.
- **Build the shapes in Go from the word lists.** The lists would move into Go, away from the runtime code that needs them.
- **Marking a failure by message prefix** (what `Cannot mock a constrained child` does today): a reworded text silently stops
  the fallback. **By an exported class**: a pure function body cannot import one. **By a special return value**: it would
  widen the type of every generated function between the failure and the union.

## Todo check (2026-12-28, on part 7a's second PR)

Same scope, size and owner decisions. What no longer held:
- `samplingError` and the name `MockSamplingError` were already there. This part makes it a pure function, `mockSamplingError`.
- No number format can fail: that row of the table below is empty. A malformed bigint param is a build error already.
- `mockLoopRetry` already printed a helper with `error: unknown`, so the reason against a shared helper for the union was gone.
  **The union uses `mockUnionStart` and `mockUnionNext`, in the walker too** (approved), in place of the test written in place.
- `EmitMock` has no type id, which a custom generator needs: an optional ability of the context gives it.
- A custom generator in an email's `localPart` reads the params of that part, so the call names the part.
- `mockLoopArm` and `mockLoopRetry` stay, unused: the same behaviour job builds main's compiler, which names them. Part 7d deletes them.
- Other names than below: `redrawToFit` is `mockRedraw`, and a format left with no sample throws through `mockNoSample`.
- A custom generator's value is fitted inside `c.f.generator`, which goes through the door, not by a second call in the generated code.
- A param of an unexpected type keeps the walker by part 7a's one table, `formats/mock_params.go`, which now has the generator's params too.
- The build refuses samples beside a generator, so a custom generator's `params` hold none.
- A type in a pure function's signature must be exported by the package: `GeneratorShapes` and `StringRules` are, as internal types.

## Blockers

**1. Pure functions cannot use `yield`, and the candidates must stay lazy.** Solution: a plain loop which tests each
candidate right after making it, in the order above. The proof is the 60,000 cases, which also compare the random source.
Rejected: collect the candidates in a list first. It draws for candidates that are not needed, so seeds change.

**2. A pure function that names `StringParams` breaks TypeScript output.** The copied type refers to a private symbol
type, and the build of the emitted module fails with `TS2304: Cannot find name 'formatPatternBrand'`. Solution: the new
file exports its own small types: `StringRules` (only the keys the fit reads), `GenShapes`, and `LengthDraw`
(`(lo?: number, hi?: number) => string`). With them at most 6 types are copied into a module. Do not name
`StringParams` or `GeneratorContext` in a body or in its signature. The bug itself is a finding for the owner, not fixed here.

**3. A native build copies shape literals that have no type.** Strict scriptc reports `SC6001` ("this conversion copies …")
for `const shapes = list.map(…)` returned as `GenShapes`. Solution: write the type on every shape literal
(`const shapes: GenShape[] = []`). The lengths and buckets of a shape are computed once and kept on the shape object, so a
copy would also lose them. Test: `core scriptc-suites` shows no finding in the new modules.

**4. The door must not break when an app is bundled.** The door finds a body in the registry, so the registering file must be
in the bundle when the door is.
- Solution: the door imports the function ids from the new file, by name. Do **not** add the file to run-types'
  `sideEffects`, and do not import it from anywhere else.
- Checked with esbuild and rolldown on a small package of the same form: when the door is used, the file and all its
  registrations are kept. A bundle that does not mock never imports the door, and holds none of it.
- Not in the hollow list, for the reason above. Update that script's comment.

**5. Two calls that fail differently look the same.** The fit throws "64 values failed…" (try the next arm). A custom generator
that is not registered, or returns a number, is a mistake in the user's setup (never try the next arm: the mistake would
hide). Solution: only the one helper `samplingError` makes the first kind. The others stay plain errors. The fixed walker
draws the same line.

**6. Which unions need the retry loop?** All of them, in the end: a hook can make any arm fail, even in `string | number`.
`node.generate('lastName', {pattern: …})` throws a sampling failure when nothing fits, and the walker then tries the next arm.
Solution: print the loop for every union with two or more arms, from this part on. One form of union, and parts 7d, 7e and 8
add nothing to it.
- Cost: about 11 bytes gzip per union (part 8's measure).
- Speed: 30 to 35 ns per call with the plain `switch`, 35 to 39 ns with the loop (Node 26, three arms of constants, 20 million
  calls). The difference is close to the noise between runs.
- Values: the same. Without a failure the loop runs once and draws the same.
- Rejected: a build-time check "can an arm of this union fail?" that prints the loop only where needed. It walks the whole type under
  every union, each later part must add its answer to it, a forgotten answer gives a union that throws, and hooks would need the
  loop everywhere anyway.

**7. The redraws must stay redraws.** Filtering the sample pool at build time looks simpler, but it changes 53 of 200 seeds for
`TF.Domain<{maxLength: 10}>`, because the walker draws, tests and draws again. Solution: the walker's redraw loop moves into one pure
helper, `redrawToFit(draw, min, max)`, called by generated code and from its old place in the walker.
- It counts code points, like the validator. The bound of a `URL` object is tested on its `href`, not on the drawn text.
- After 32 tries it throws through `samplingError`, with today's text.
- Checked with strict scriptc: passing the draw as a function builds with no finding and gives the same values as Node, also for a `URL`.
- For a plain `stringFormat` the walker does filter first, so 7a's build-time filter stays right there.

**8. Is a pattern with no sample left a sampling failure?** Follow the fixed walker. The wrong values fix lists 32 failed tries, too few
distinct values and a contradictory `contains`, not this one: it fails for every seed, and its text tells the user to declare samples. So
the plan is a plain `Error`, no next arm. If the merged fix treats it as a sampling failure, use `samplingError` here. Same
rule for a number that no value fits.

## Design

### End state

**One file of pure functions**, `src/mocking/generators/mockGenerators-pure-fns.ts` (any name that ends the way the ids tool
expects). Ids come from `pnpm miondevx core codegen builtinpurefns`. It holds:

| Function | Does |
| --- | --- |
| `<name>Shapes`, 15 of them | returns that generator's `GenShapes`, always the same object |
| first names, last names, countries | the three lists used by more than one generator |
| `drawShapes(set, r, lo, hi)` | picks a shape and draws it, computing lengths on first use |
| `stringAccepts(value, rules, charsOnly)` | tests a string against the rules |
| `fitGenerated(name, draw, rules, r)` | the 64 attempts and the candidates |
| `mockGenerated(name, set, rules, r)` | `fitGenerated` over `drawShapes`: what a built-in calls |
| `samplingError(message)` | the marked error. This part creates it, later parts and the walker call it |

`redrawToFit` (blocker 7) goes with 7a's format draws, not in this file.

- A shape set is data: `{shapes: [{parts: [{list} | {text} | {digits, maxDigits?, leadingZero?}]}], natural?}`. `natural` is only
  for `loremIpsum`.
- Every draw is an int, through part 1's pure int helper. It is found through the registry both in generated code and
  through the door, because part 1's file keeps its bodies too.
- `state` holds the US states and `postcode` its templates, so the shared country rows keep only the name, the calling code
  and the digit count. A generator with one shape still draws once to pick it, as today.
- The replacement characters are a literal inside `fitGenerated`, as a body reads no import. A test pins it to the constant Go
  generates.
- `stringAccepts` also keeps today's `isRegex` and `contentMediaType` tests: a format cannot combine them with a generator, but a
  hook can pass them to `node.generate`.
- Deleted, with no trace: `builtins.ts`, `compose.ts`, `fit.ts`, `words/*`.
- `stringParamsAccept.ts` stays, for the walker's loose matcher only, and goes with it (part 10). A comment there says so. The
  fuzz lane uses it as the second opinion meanwhile.

**The door.** `mockFromGenerator(name, params, random)` keeps its signature and its users: the walker until part 10, and
`node.generate` for good. It holds no list, no shape and no fitting code. It:
1. finds the `<name>Shapes` function of the file above, or the registered custom function, else throws "not registered". The one
   thing it needs is an index from name to function, typed by the names Go generates, so a missing or extra name fails typecheck;
2. refuses a param it has no test for, with today's text;
3. calls `mockGenerated`, or `fitGenerated` for a custom one.

**Generated code.** Sketch in TypeScript output; the build chooses the names:

```ts
// TF.String<{generator: 'lastName'; maxLength: 12}>
return mockGenerated('lastName', lastNameShapes(), {maxLength: 12}, c.r);
// TF.String<{generator: 'petName'; minLength: 3}>, a custom one
return fitGenerated('petName', c.f.generator('petName', '<node id>', c.r), {minLength: 3}, c.r);
// TF.Domain<{maxLength: 10}>, the pool hoisted as in 7a
return redrawToFit(() => pool0[int(c.r, 0, 4)]!, undefined, 10);
// the same for a URL object
return new URL(redrawToFit(() => new URL(pool1[int(c.r, 0, 2)]!).href, undefined, 30));
// a pattern with no sample left
throw new Error('StringFormat: a `pattern` needs `mockSamples` …');
```

The sketch leaves out 7a's slot for a registered function, which stays in front of every draw (its contract, 3).

- Each is a draw in 7a's sense: a function from `registerMockingFunction` still comes first, and the format transform after.
- The draw inside `redrawToFit` is the one 7a prints for that format without a bound. A generator inside an email's `localPart` is part of that
  draw: when it fails, the error leaves the loop at once, as in the walker.
- The rules are printed as a literal with only the keys the fit reads, like the credit card's `cardParamsLiteral`:
  `length`, `minLength`, `maxLength`, `allowedChars`, `disallowedChars`, `disallowedValues`, `pattern` (source and flags). A string param
  that is neither here nor in the list of params with no check (`mockSamples`, `generator`, `transform`, `contentEncoding`) is an
  internal error at build, so a new param cannot be forgotten.
- User text (a pattern, a character set) goes through the existing literal quoting.
- Go refers to the pure functions through the generated ids, one demand per function, so only the named lists ship.

**The custom generator seam.** `c.f.generator(name, id, random)`, a declared function on 7a's always-present object, returns a `LengthDraw`. It is
ordinary code:
- throws "not registered" when it is called, so before any draw, as today;
- each call builds the public `GeneratorContext` (`{random, lo, hi, params}`), where `params` is the format annotation of the node in
  the type graph. The extra draws of the padding pass no `lo` and `hi`, as today;
- throws "returned a number, not a string".

The fit is the pure function, reached as a dependency. So the generated code of an app without generators holds none of it. Rejected:
print all params of a custom generator in the code (samples included), and run the whole fit behind `c.f` (the draw
would leave the pure functions, against the owner's decision).

**The marked error.** An ordinary `Error` with `name` set to `'MockSamplingError'`, made only by `samplingError`. Messages do not
change.
- If the walker fix already chose a fixed name, use that one. If it chose a class, replace it by the name here: a pure function
  cannot import the class. The walker's recognising function then tests only the name.
- What a user can see: the error's `name`, printed in front of the text in a stack trace. The class was never exported.
- After this part the walker's own sampling failures (the ones fixed before part 1) go through the same helper, so 7d and 7e only call it.

**The union.** Part 4's `switch` is wrapped in every union with two or more arms (blocker 6).

**Already there from part 5**: a union that can reach a loop has its own `for (;;) { try … catch }`. Its arm comes from
`mockLoopArm`, and `mockLoopRetry` answers the depth limit (an error named `MockRecursionError`) with the arm that ends
soonest. Any other error is thrown again. This part adds the next arm there too: a failure to sample goes round the arms,
the depth limit keeps the soonest arm, as the walker does. A `MockRecursionError` is a sampling failure for
`isSamplingError`, so the test below takes both names. `mockLoopRetry` already has `unknown` in its signature, for the
caught error. The other unions still have the plain `switch`:

```ts
const n = mockUnionArm(c.r, c.o.unionIndex, 3);
for (let k = 0; ; k++) {
  try {
    switch ((n + k) % 3) { … }        // part 4's cases, unchanged
  } catch (e) {
    if (c.o.unionIndex !== undefined || k === 2 || !(e instanceof Error) || e.name !== 'MockSamplingError') throw e;
  }
}
```

- Starts at the drawn arm and goes round. A failed arm's draws stay used. The last failure is the one thrown. With `unionIndex`
  set the first failure is thrown.
- The test is written in place: a helper would need `unknown` in its signature, and the output has none today.
- Checked: types with no return after the loop, passes strict scriptc with no finding, and gives the same four answers natively
  and in Node (next arm, `unionIndex` set, other error, last failure).
- Parts 7d, 7e and 8 throw their failures through `samplingError` and change nothing here.
- The arm test reads `c.o.unionIndex` again, the value the pick read. Nested unions each have their own loop.

**No cache format bump**: nothing new is stored. The type's own entry changes its text, as every new kind does.

### Stages (each leaves the tree working)

1. **Pure functions beside the old code, proof first.** Add the file. Compare it with the old code as in the table above (value
   or error text, and the next draws). Freeze a sample of the old outputs in a test: every built-in and one custom one, over a
   fixed set of rules and seeds, with the draw count.
2. **One copy.** The door calls the pure functions, the old files go, and every reader of the old shape table (the names test, the fuzz
   lane) goes through the new ones. The frozen outputs and `mockSeed.test.ts` pass unchanged.
3. **The marked error**, in the walker and the generators.
4. **The union's loop**, in every union with two or more arms. No generated arm can fail yet, so every value stays. The loop goes round the arms
   the fixed walker can pick, as part 4 numbers them.
5. **The redraws**: the helper moved out of the walker, then the forms of 7a's list that are not generators, with the union cases for a
   failing arm. 7a's Go test of forms with no `mk` entry loses them here.
6. **Generated generators.** 7a's capability answers for a string with a generator, the custom seam, the grid and parity cases.
7. **Passes.** simplify-comments over every touched source file, committed on its own.

## Tests

- **JS, the frozen outputs** of stage 1. They stay after part 10, as the pin of the one copy.
- **JS, same values as the walker** (`checkSameValues`, seeds 1 to 50, 5 calls each, both call shapes `createMockDataFn<T>()` and
  `createMockDataFn(value)`):
  - every built-in with no rule, too short, too long, an exact length, allowed and disallowed characters with and without
    `ignoreCase`, `disallowedValues`, a pattern, a lowercase transform, and a rule set nothing can meet (the throw);
  - a custom generator: its context (`lo`, `hi`, `params` with the samples), not registered, returning a number, registered again;
  - each redraw form: `domain` from a pool and from `names` / `tld`, `email` from a pool and from its parts (a generator in `localPart` too), `url`, a
    `URL` object, with `minLength`, `maxLength` and both; samples outside the basic character range; a bound nothing meets (the throw);
    a `pattern` with no sample left; a number that no value fits, if the walker throws there;
  - a generator and a redraw form inside a property, an array item, a tuple slot, an optional member and an index signature value.
- **JS, unions** (same checker): a failing arm first, in the middle and last, once with a generator and once
  with a redraw form (`TF.Domain<{maxLength: 3}> | number`); all arms failing (the last failure is thrown); a
  failing arm deep inside an object arm; a nested union; `unionIndex` on the failing arm (throws) and on another; a custom generator
  that is not registered in one arm (throws, no next arm); a function from `registerMockingFunction` that throws its own error (no next arm).
- **JS, the file keeps its bodies**: a built package outside the repo's `source` condition runs a hook that calls `node.generate` for
  a name no type uses.
- **JS, one source for the constants**: the replacement characters equal Go's, and each name in Go's table has a shape set and
  the reverse.
- **Go**:
  - the rules literal holds only the listed keys, never samples; a param nobody listed fails;
  - only the named generator's functions are demanded;
  - `redrawToFit` is printed exactly when some possible value breaks the bound, and the pool in it is whole;
  - after this part, 7a's list of formats without the capability holds only what 7c, 7d and 7e own;
  - every union with two or more arms prints the loop, a union of literals included, and the last arm's index is the count
    minus one;
  - a type read from the disk cache gives the same text as a cold build;
  - typed output of all of these has no `any` and no `unknown`.
- **Visitor contract**: no new walk and no new switch over kinds. The mock family's formatted string row moves for a string with a
  generator, if 7a gave it one.
- **Strict typecheck**: `compile-cli-ts` gets a built-in, a custom generator, a redraw form, and a union with a loop.
- **scriptc**: `core scriptc-suites` with the generator suites. No pin raised by the new modules.
- **Existing suites, unchanged**: `mockGenerators`, `mockCustomGenerators`, `mockSeed`, `mockHook`, `mockGeneratorNames` (its source
  of shapes changes), and the client bundle split test: its marker names must still appear in a bundle that mocks.

## Docs

Docs: none, because the names, options, values and messages stay the same, and the walker fix documents what it changes for unions.

## Fuzzing

- `test/fuzz/type/mockGenerators.unit.test.ts` (random rules over every generator) runs through the door, so it now fuzzes the one
  copy. Keep its rules. `stringParamsAccept` stays its independent check until part 10.
- The random type lanes never draw a generator today (`typeGen.ts` has no such leaf). Add one built-in leaf with a length, and move
  it over in the type fuzz smoke test with a generator inside a union. Raise the `nondata` floor by what is measured.
- **A failure in a random place**: in the smoke test, a random type around a generator whose pattern can never match is mocked by both
  sides. They must give the same value or the same throw.

## Out of scope

- **Part 8, hooks**: the hook tests for a failure in any arm (the loop is already there). `node.generate` calls the door as it is.
- **Part 7d**: the 32 tries and too few distinct values throw through `samplingError`. **Part 7e**: the same for key rules and
  `contains`. Neither touches the union.
- **Part 9**: `invalid: true`. **Part 10**: deletes the walker's call of the door, the loose matcher and `stringParamsAccept.ts`.

## Limits

- Every app that mocks ships all word lists and generators, about 7.6 KB gzip, also one with no hook (accepted by the owner). The
  lists a type names ship a second time as generated code.
- **Note, not designed**: how only apps that call `node.generate` could pay, with nothing changed for users. The build knows every
  call it compiles, so it could add the generators file to the bundle when the program calls `generate` of `MockNodeContext`, and the door
  would look the functions up in the registry in place of importing them. It needs the walker gone (part 10), it adds a new
  kind of detection to the compiler, and a hook inside a package that was built without that would throw. It would be its own todo.
- A pattern a generator can never match still costs 64 draws and throws, and in a union gives another arm silently, as today.
- A user can make an error that looks like a sampling failure by giving it the same `name`. Harmless: the next arm is tried.
- Every union pays for the loop, about 11 bytes gzip, also one whose arms can never fail.
- A generator behind a `Promise` in a union arm fails after the union has answered: the promise rejects, as today.

## Done when

- A type with any built-in or custom generator, or with any form of 7a's list, has a generated mock, with the walker's seeded values, for both
  call shapes. No string, number, bigint or `URL` format is left on the walker, dates and times aside (7c).
- One copy of each generator, list and fit is left; `builtins.ts`, `compose.ts`, `fit.ts` and `words/` are gone.
- A union tries the next arm after a sampling failure and only then, and every union with two or more arms has the same form.
- `mockSeed.test.ts` and the frozen outputs pass unchanged. No seeded output changed.
- Bundle sizes are measured again for each row of "who pays" and written in the PR.
- Every lane is green, and the simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Owner questions

None left.

## Findings for the owner (rule 2, not built)

- **A pure function that names `StringParams` in its body breaks TypeScript output.**

  ```ts
  registerPureFnFactory(() => { const ok = (p: StringParams): boolean => p.maxLength === 3; return (p: {maxLength?: number}): boolean => ok(p); });
  ```

  `mion compile` reports nothing, but the emitted module does not type: `TS2304: Cannot find name 'formatPatternBrand'`. The type's private
  symbol is not carried along. A user's own function can hit it; this part only avoids it.
