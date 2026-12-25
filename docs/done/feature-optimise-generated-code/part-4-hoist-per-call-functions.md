---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-24
---

# Optimise the generated code, part 4: functions built per call are hoisted once, equal hoisted lines shared

## Size

`complex`: one PR in the Go resolver's emitters (the type function walker, the validate and parse emitters, the string,
date and structural format packages), but it adds a share key to the hoisted line list and a method to the format
packages' context interface, which every family goes through. One small JS
package change: `registerFormatPattern` judges samples as the emitted check does.

Final size: as estimated. What differed:

- Two more sites were hoisted (the email transform, the raw value test), and a bug with the `g` and `y` pattern flags
  was fixed; see "Todo check" and "Pattern flags".
- `Hoist(prefix, key, build)` replaced `HoistConst`; the helpers on top are `HoistCall` and `HoistRegex`. Every hoisted
  regex is named `re0`, `re1` and so on, whichever site asks first.
- Typed output types the parameter of a `contains` or `patternProperties` check when the function's own input is typed
  (`x0: T_<id>`), so part 6 has less to add.
- The compiled output cache got a new version number.

### Measured

Against main at b6cf44c5b (part 3 merged). The run-types `code` output, 8,468 modules: 311 changed, 235 smaller and 76
larger, 546 bytes less in all. The larger ones hold a hoisted check nothing else shares, 9 to 55 bytes more than inline
and 55 to 125 for a date-time. No function built per call is left at the listed sites (84 before), and no equal regex
line (15 before).

| What changed in a module                  | Modules |
| ----------------------------------------- | ------- |
| only a hoisted regex's name               | 131     |
| a function hoisted                        | 75      |
| `, ""` dropped from `new RegExp("…", "")` | 73      |
| equal date durations share one line       | 11      |
| the `g` or `y` flag of a pattern          | 9       |
| equal regexes share one line              | 8       |
| the date-time split regex hoisted alone   | 4       |

The same types answer the same on both sides (behaviour-compare). The compiler itself allocates as before and takes
the same time (`BenchmarkRender`, 2.17 MB and 19,792 allocations per render on both sides).

Validate, before and after, nanoseconds and bytes allocated per call, best of 7 runs in node:

| Check                      | Optimised     | Baseline compiler only | Allocated, optimised |
| -------------------------- | ------------- | ---------------------- | -------------------- |
| `contains`                 | 15 → 6 ns     | 368 → 336 ns           | 97 → 1 B             |
| `patternProperties`, two   | 59 → 56 ns    | 213 → 172 ns           | 153 → 1 B            |
| date-time                  | 36 → 36 ns    | 141 → 94 ns            | 89 → 33 B            |
| date-time with a bound     | 70 → 59 ns    | 274 → 189 ns           | 177 → 65 B           |
| email with parts           | 23 → 18 ns    | 95 → 84 ns             | 57 → 1 B             |
| domain with parts          | 124 → 117 ns  | 465 → 450 ns           | 129 → 73 B           |
| JSON content               | 122 → 117 ns  | 163 → 153 ns           | 89 → 33 B            |

## Problem

Two kinds of waste in the generated code:

- **A function built on every call.** Some checks are written as a function expression called on the spot (an IIFE),
  so each call of the validator allocates a new closure and calls it. Today's sites:

  - validate's `contains` count: `((() => {let cn0 = 0;for (let ci0 = 0; …) {if (<item check>) cn0++;}return (cn0 >= 1);})())`
  - validate's `patternProperties` sweep: `((() => {for (const pk0 in v) {if (reKey0.test(pk0) && !(…)) return false;}return true;})())`
  - the JSON content check of a string format: `((s) => {try {JSON.parse(s);return true;} catch {return false;}})(v.a)`
  - the email check with its parts and the domain check with its parts: `((e) => {const atPos = e.lastIndexOf('@');…})(v)`,
    `((s) => {let count = 1, start = 0, pos, name;while (…) {…}…})(v)`; the email one holds the domain one inside it.
  - the date-time format: `((dtp) => dtp !== -1 && isDate(v.substring(0,dtp)) && isTime(v.substring(dtp+1)))(v.search(/[Tt]/))`
    for the shape, and `((dtp) => dateMs(…) + timeMs(…))(v.search(/[Tt]/))` in validate with one
    bound (two bounds share one hoisted function). The
    regex literal `/[Tt]/` is also a new RegExp object on every evaluation.
  - the scriptc uniqueItems check of a typed Set or Map copies it with
    `((src: T_x) => {const copy = new Set<unknown>();for (const member of src) copy.add(member);return copy;})(v)`.

- **Equal hoisted lines.** Hoisted lines (`const x = …` run once per factory) are keyed by name only, so two sites that
  need the same thing each hoist their own copy:

  - a record with a pattern beside its index signature: `const rePPSkip_x1_0 = new RegExp("^x_");` and
    `const reKey0 = new RegExp("^x_");` in one factory; the same with the index key regex, `reIdx0` beside `reKey0`;
    two properties with the same format pattern, `reFmt0` and `reFmt1`.
  - a grouped union (members of one wire shape that differ only in their constraints, checked after one parse) hoists
    the check of a property they share once per member: `ctxFn0 = function(x0){for (let i1 …) …}` and
    `ctxFn1 = function(x1){for (let i2 …) …}`, the same code.

Tiny example, `{a: string, [k: string]: …}` with `patternProperties: {'^x_': MaxLength<5>}` in validate. Today:
`function validate(v){return (… && typeof v.a === 'string') && ((() => {for (const pk0 in v) {…}return true;})())}`.
After: `const ctxFn0 = function(x0){for (const pk0 in x0) {if (re0.test(pk0) && !(…x0[pk0]…)) return false;}return true};`
hoisted once, and the body reads `… && ctxFn0(v)`.

## Todo check (2026-12-25, main at 8f30590 plus part 3)

Same scope and size. What moved since the plan, and what it changes:

- Part 1 decides a hoisted function's parameters, and their `_`, when the function is built. `markUnread` is gone; the
  Blocker that names it stands: a parameter spelled as text is one nobody sees read.
- Part 2 gave two date bounds one hoisted function (`inBounds`). Left here: the shape check, the key of a single bound,
  and a share key plus the hoisted split regex for `inBounds`.
- Part 3 rewrote the same lines (`codenode.Atom`, `Not`, `Statements`); this part builds on its output.
- Two more sites build a function per call and are taken: the email transform with parts,
  `((e) => {…return localPart.toUpperCase() + '@' + …})(v)`, and the union encoder's test of a raw value,
  `((w0) => {try {prs_x?.fn(w0);return true;} catch (e0) {…}})(v)`.
- Every format hoist takes a share key, so `HoistConst` is replaced by one keyed method.
- A pattern with the `g` or `y` flag: `.test()` on a hoisted regex remembers its position, so one value passes on one
  call and fails on the next. A bug of main that sharing a regex would spread: fixed here.
- Counts redone with the TypeScript parser on the run-types `code` output, in sites: contains 21, patternProperties 6,
  JSON content 6, email parts 5, domain parts 3, date-time split 8, email transform 3, raw value test 10, `/[Tt]/`
  literals 15, extra equal regex lines 11 in 10 modules.

### Pattern flags

`.test()` on a regex with the `g` or `y` flag starts where its last match ended. The regex is hoisted, so with
`{source: 'ab', flags: 'g'}` the value `'xab'` passed on one call and failed on the next. Now the emitted regex carries
neither flag: `g` says nothing about a whole-value test, and `y` becomes "a match at the start" in the source, `^(?:…)`,
or `(?<![\s\S])(?:…)` beside `m`, where `^` is the start of any line. The build's sample check, its
sample generator and `registerFormatPattern` run the pattern as the user wrote it, from the start of each sample. The credit card format's `.replace(/[ -]/g,'')` keeps its flag.

## Context

### How it worked before this part

- **One factory per function.** `function g_<key>(utl){<hoisted lines>;function <name>(v){…}return <name>}` runs the
  hoisted lines once, when the module loads; the inner function runs per call. The tree is printed once as JS and
  once as TypeScript; nothing reads printed code back to decide anything, and that rule stays.
- **Hoisted lines** are the walker's declaration list: one `const` per name, in registration order, which is the
  output order. `hoist(name, value)` keeps the first line declared under a name; `hoistOnce` is the same for a fixed
  text; `HoistConst(prefix, value)` hoists under a fresh name (so it never dedupes); `hoistRegex` is `HoistConst` of
  `new RegExp("<source>")`. When the body is done, only the lines the body reaches are kept (`Reached`); the rest are
  dropped from the output, though they were built.
- **Hoisted functions.** `createFnInContext(body, params, args)` hoists `const ctxFnN = function(<params>){<body>}`
  and returns the call `ctxFnN(<args>)`. In typed output it types the function (`typeCtxFn`). Two
  callers use it:
  - the walker's tier-3 wrap (`wrapAsCtxFn` → `hoistOver`): a statement-shaped child under an expression parent is
    hoisted with the arguments and locals its body reads from outside as parameters, body text unchanged;
  - parse's grouped union predicates (`hoistBoolPredicateFn`): the body is built over a fresh element local (`x0`),
    the call passes the value. Such a body does not depend on where it is called.
- **The format packages** cannot import the walker. They get a small `EmitContext` interface, whose `HoistConst`
  is how they hoist; with a nil context (direct emitter tests only) it returns nil and the caller keeps an inline
  form. The object format's walks (`okObj`, `cntObj`, `ckObj`) and propertyNames' sweep (`pnFn`) are already hoisted
  functions taking the value as their one parameter: the model for every site here.
- **Typed output and `_`.** After the body is built, each reached hoisted function goes through `markUnread`: a
  parameter nothing reads gets a TypeScript-only `_`. "Reads" means a reference to the parameter's accessor leaf. The
  Go tree check (tests only) also fails when a node's own text spells a local or argument.
- scriptc compiles the typed output to native code. The uniqueItems copy exists only for scriptc (profile features
  `typed-set-as-unknown`, `typed-unique-items`).

### Decisions taken

- The output may change in this feature; the tests (Go suite, JS suites, scriptc suites, the heavy end-to-end lane,
  which runs on every PR of this feature) are the safety net. `pnpm miondevx core output-compare` shows the diff, and
  the PR explains it.
- A type or cast change needs the scriptc suites, with no pinned count raised.
- Which file a function or a type lands in does not change; how a pure function's id is made does not change.

### Facts found, with how to re-check them

Corpus = the run-types package's generated modules (`packages/run-types/.mion/types`, about 7,400 modules from the
test suites). Counts were taken by searching that folder for the shapes above; a module may hold the code twice (the
`code` string and the typed factory), so halve an occurrence count to get sites. Re-check the same way after any
`pnpm test` run, or with an output-compare run.

- **contains IIFE**: 42 occurrences in 21 modules. **patternProperties IIFE**: 12 in 5 modules. **JSON content
  IIFE**: 8 in 4. **email parts IIFE**: 2 in 1. **domain parts IIFE** (also inside email): 6. **date-time split
  IIFE**: 42 in 10 modules, up to three per check (shape, then one per bound; each searches the string again).
  **uniqueItems copy IIFE**: none in the corpus (scriptc profile only); pinned by the unique key Go test.
- **Equal regex lines**: 12 extra `new RegExp(…)` lines in 9 modules: `reKey` + `rePPSkip` (4), `reIdx` + `reKey` (4),
  `reFmt` + `reFmt` (4). About 580 bytes in all, plus a regex built once more per factory load each.
- **Equal grouped union predicates**: none in the corpus; reproduced with a made-up union
  `{a: (string & MaxLength<5>)[], b: string & MaxLength<3>} | {a: (string & MaxLength<5>)[], b: string & MinLength<1>}`
  in parseClone and parseMutate: two equal functions of about 140 bytes. Re-check: a throwaway Go test compiling that
  type with the walker and printing the hoisted lines (`compileText` in the package's tests).
- **Duplicated hoisted functions in general**: a search for hoisted `ctxFn` lines equal up to their local numbers
  finds about 2 real cases in the 7,400 modules. Not worth a general mechanism (see Design, rejected options).
- **Speed**, a node microbenchmark (each case run as validator code by hand, IIFE vs hoisted, 3M calls): the
  patternProperties check 122 → 101 ns per call fully optimized (a second run: 118 → 113, so partly noise), and
  267 → 239 ns with only the baseline compiler (`--max-opt=1`); the date-time shape check 69 → 61 ns and
  191 → 154 ns. So the win is the closure allocation and call, clearest before the optimizing compiler kicks in.
  A regex literal searched per call vs a hoisted one: 44 → 28 ns (`.search`), no gain for `.replace(…/g)`.
  Re-check: a scratch `.mjs` with both forms in a loop.
- **Bytes** of a hoisted function against its IIFE: about the same. The line `const xFn0 = function(x0){…};` and the
  call `xFn0(v.a)` cost about 15 to 25 bytes more than `((() => {…})())`, but the body then reads the short parameter
  in place of the value's path (`x0[ci0]` for `v.list[i0][ci0]`, four times in a contains check), so a nested check
  gets shorter. Shared lines save their whole length.
- **The object walk half of the 5b1a entry is already done**: `hoistedWalkCall` hoisted in every real build; its IIFE
  was only the nil-context fallback of direct emitter tests. Same for the uniqueItems pure-fn fallback in the array
  format.
- **The email check with an unchecked domain part** (`{domain: {transform: …}}`, `{domain: {}}`) emitted
  `if (!()) return false;`, a syntax error. It is fixed by its own PR before this feature starts (see Preconditions),
  so the email body this part hoists already skips an empty domain condition.

## Preconditions

- The email domain fix PR is merged (the unchecked domain part adds no check). This part rewrites the same email
  body and builds on that shape.
- No earlier part of this feature is needed: every case here works on today's naming. Part 1 lands first in the
  feature order and changes `hoistOver`; this part's new functions do not go through it.

## Blockers

- **Parameters written as text inside the moved bodies.** The email, domain, JSON and date-time bodies spell their
  parameter inside fixed text (`e.lastIndexOf('@')`, `s.substring(start, pos)`, `JSON.parse(s)`, `dtp !== -1`).
  Today the parameter is text too, so nothing asks. Once the body is a hoisted function, its parameter is a real
  parameter: `markUnread` would not see those reads and would write `_e` on a read parameter (a TypeScript error under
  `noUnusedParameters`), and the tree check fails on a spelled local. Solution: every spelling of the parameter in
  these bodies becomes the parameter's accessor leaf, as the object walks already do with `o`. Rejected: marking
  these parameters "read" by hand, the shortcut part 7 removes for the errors families' `pth` and `er`.
- **A body built over the call site's value cannot be shared or moved.** The contains and patternProperties bodies
  are built against the value they check (`v.list[i0]`), so their text spells the path and its loop counters.
  Solution: build them over a fresh element local, the function's one parameter, as the grouped union predicates and
  propertyNames' sweep do; the call passes the value. A nested child that hoists again then passes that local on (an
  element local is a local, so `hoistOver` passes it; an argument leaf would not be passed, which is why the
  parameter must be an element local, not an argument). Rejected: wrapping today's body as a statement and calling
  `AsExpression` (tier 3): it works, but the function takes the family's arguments and every counter of the path,
  and its body still spells the path, so two equal checks never share a line.
- **Sharing must never join two lines that differ.** Nothing may compare printed text, and a node comparison does not
  work yet: most locals are text with walker-wide numbers (`res0`/`res1`, `x0`/`x1`), so two equal functions never
  compare equal. Solution: a line is shared by a **share key** built from what the line is built from, by the site
  that builds it: the regex source and flags; the format name and its params; the owning type's id and which check
  it is. A key must name every input that changes the line. A type id names the type's content, so two lines built
  for one id check the same thing; where the walker's state could make the two builds differ (a cycle back to a type
  on the stack is a call to its entry at one site and inline at another), both forms check the same type, so the
  first is right at both sites. Only pure lines take a key: regexes, and functions that return a boolean or a number
  without writing to the value or an error path.
- **Order of hoisted lines.** A shared line keeps the place of its first registration; a later site only gets a new
  reference to it. Anything that uses a line is registered after it (it needs the reference first), so no line can
  read one declared below it. No blocker; a test pins it.
- **Hoisting on a guess.** The date-time bound's value key is built before the bounds are read (part 5's case); after
  this part it hoists a function there too. A line no body reaches is dropped from the output, so the output is
  right; the wasted build is part 5's. The share key's build is lazy (the line is built only on its first use), which
  part 5 can reuse.
- **scriptc.** The uniqueItems copy is typed (`src: T_x`, `Set<unknown>`); hoisted, it keeps the same types, as a
  hoisted function. Every hoisted function already compiles under scriptc today. Gate: the scriptc suites pass with
  no pinned count raised; if one rises, that site stays inline and the PR says why.

None found beyond these. Checked: the validationErrors and parse lanes of contains, patternProperties, email, domain
and date-time are statements, not IIFEs, so they do not change; the override redirect's arrow and the sibling
patterns predicate are built once per factory, not per call; the class handler module is module code.

## Design

### End state

- **Share keys on hoisted lines.** The declaration list keeps a second index, by share key. Hoisting with a key
  returns the line already declared under that key, else builds the line (the build is a function, run on the first
  use only) and declares it under a fresh name. Name-keyed hoisting (`hoist`, `hoistOnce`) stays for lines looked up
  by name. `createFnInContext` declares a function under a key; `sharedCall` finds it and builds only a new call node.
- **One regex line per pattern.** Every regex a factory hoists goes through one helper keyed by source and flags:
  the patternProperties key regex (validate, validationErrors, parse), the index key regex, the sibling patterns'
  skip regexes, the template literal regex, the closed-object patterns, the format pattern (with its
  flags) and the date-time split regex. The helper, `formats.HoistRegex`, sits on the
  context's one hoist method, `Hoist`. The spelling stays `new RegExp("…")` (the bigint wire regex keeps
  its literal); a shorter literal spelling is not this part's.
- **contains and patternProperties are hoisted functions.** Validate builds each check over a fresh element local
  (`x0`), hoists `function(x0){…}` with a share key (the owning type's id, the check kind and its position), and the
  base reads `… && ctxFn0(v.a)`. The bounds of `contains` and the key regex stay as today inside the body.
- **Format checks built per call are hoisted functions.** One formats helper, "hoisted call": with a context, it
  hoists `function(<param>){<body>}` under a share key and returns the call; with a nil context it returns today's
  IIFE, so direct emitter tests keep working. The object walks move onto it (their own fallback goes), and these
  sites use it:
  - the JSON content check, key: the content encoding (`atob` or not);
  - the email check with parts and the domain check with parts, key: format name plus its params; the email body
    calls the hoisted domain function for its domain part;
  - the date-time shape check, key: the split character and the two part checks; the split position becomes a
    `const` inside the function, found with the hoisted split regex;
  - the date-time bound's value key (date plus time in ms), key: the split character.
  In each body every spelling of the parameter is its leaf (Blockers).
- **The uniqueItems copy is a hoisted function** keyed by the collection type and Set or Map, typed as today.
- **Grouped union predicates are shared.** The predicate functions of the post-constraint walk (array items, Set and
  Map entries, a tuple's rest) take a share key: the type of the items (for a rest, the tuple and the rest start).
  The second member asking for the same property's check gets the first function, and its child is not built again.
  The group's `contains` and `propertyNames` checks are keyed the same way.
- **Also keyed:** validate's `propertyNames` sweep (the names type), the email transform and the object walks
  (their params), two date bounds (their params, kind and layout), the text of a date bound (itself), the raw value
  test (the parser) and the clock of a relative bound (the bound and its scale).

### Rejected

- A general "same function" test on built nodes, so every equal hoisted function is shared (including tier-3 ones):
  needs every local as a value first, and builds twice anyway; measured gain on the corpus is about two functions.
- Sharing every tier-3 function by (child type, accessor): what a child builds also depends on the walker's stack
  (cycles, root, parent union), so equality is not provable, and the corpus shows no gain.
- Hoisting the scriptc uniqueItems key callbacks (`v.map((uk0: T) => …)`, `Array.from(v, …)`): no corpus case,
  scriptc only, and a callback the native compiler may handle inline; hoisting risks its fast path for no measured
  gain. They stay arrows (part 7 makes them arrow constructs).
- The credit card format's `.replace(/[ -]/g,'')` regex literal: measured no gain.
- Computing the date bound's value once for both bounds (`dateMs(v) >= A && dateMs(v) <= B` calls it twice, for date,
  time and date-time alike): work run twice, not a function built per call; part 2 takes it. Part 2 lands
  first: when the value key becomes a hoisted function here, keep part 2's single read of it.

### Stages, each leaves the tree working

1. Share keys on the declaration list and in `createFnInContext`, with their Go tests; no site uses them yet.
2. One regex line per pattern: all regex hoists through the keyed helper, the formats context method added.
3. contains and patternProperties hoisted over a parameter, with keys.
4. The formats "hoisted call" helper; object walks moved onto it; JSON, email, domain, date-time moved; each
   parameter spelling a leaf.
5. The uniqueItems copy hoisted; scriptc suites.
6. Grouped union predicates keyed.

## Tests

- **Go, the share key**: a key hit returns the first line and does not run the build again; lines keep the place of
  their first registration; a keyed hoisted function's second call is a new call node to the same function.
- **Go, per site** (the walker's `compileText` rows, untyped and typed): the record with a pattern beside its index
  signature has one `^x_` regex line in validate, validationErrors and parseClone; an index key regex equal to a
  pattern shares; two properties with the same format pattern share one regex line; same source with other flags does
  not. contains (array, Set, Map) and patternProperties: no IIFE, one hoisted function with one parameter, nested in
  an array loop too (an array of arrays with `contains`), two equal checks share one line. JSON, email, domain,
  date-time: hoisted, shared by equal params, not by different ones; the nil-context emitter tests still see the
  inline form. Typed rows: no `_` on any of the new parameters (the tree check's bindings check also asks). The grouped
  union above: one predicate function for the shared property in parseClone and parseMutate.
- **Updated pins**: the rows of the typed bodies tests that pin today's IIFE texts (contains, propertyNames,
  patternProperties, the unique key copy) take the new shape.
- **JS**: `pnpm test`, in particular the run-types validate and parse suites over contains, patternProperties,
  string formats (JSON content, email, domain, date-time) and uniqueItems; behaviour must not change.
- **scriptc**: `pnpm miondevx core scriptc-suites`, full run, no pinned count raised.
- **End to end**: the heavy pre-publish lane runs on the PR, as for every PR of this feature.
- **Output**: `pnpm miondevx core output-compare` full run; its diff shows no IIFE left at the sites above and fewer
  regex lines; the PR explains it. The PR shows size and speed before and after on the changed types (bytes per
  module from the compare, a validator benchmark of a contains, patternProperties and date-time type).

## Docs

None expected: behaviour stays the same. If a website page shows generated code with one of these checks, it gets
the new output.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

No new fuzz test: every check keeps its meaning. The existing format and validate fuzz lanes run in `pnpm test`.

## Out of scope

- Hoisted lines joined with `;\n` (drop the newline): a byte case, part 3.
- A hoisted function taking every local its accessor holds (`hoistOver`): part 1.
- Lines hoisted on a guess and dropped (index arm behind a catch-all, a class's key list, the date-time value key
  before its bounds): part 5.
- Types of the hoisted format parameters, `: any` (a `contains` or `patternProperties` one is typed here): part 6 types
  them, with the `let start = 0, pos: any, name: any` of the domain body now inside its hoisted function.
- The uniqueItems key callbacks and the other arrows left (8a "every arrow is glued from pieces"), as arrow
  constructs: part 7.
- The plain and compact clone's two near-equal Map and Set encoders (5b1b): part 7.

## Limits

- Equal hoisted functions outside the sites above (tier-3 functions of two union members over the same property)
  stay separate; the corpus shows about two.
- Output bytes barely move for a check at the root: the gain there is one closure allocation and one call less per
  check, seen mostly before the optimizing compiler runs.

## Done when

- No validate, parse or format body builds a function per call at the sites above; the corpus search for each shape
  finds none.
- One hoisted line per regex source and flags per factory; grouped union members share their equal predicates.
- Every Go and JS suite passes; the scriptc suites pass with no pinned count raised; the heavy end-to-end lane passes.
- The PR shows the output diff explained, and size and speed before and after on the changed types.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
