---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-24
---

# Optimise the generated code, part 0: same behaviour, old vs new

## Size

`complex`: one PR across areas (a `miondevx` command and its pure library, a test-side runner beside the fuzz
generators, a CI lane) that adds an abstraction: a faithful encoding of any JS result, so two processes can be
compared.

Final: as sized.

## Problem

Parts 1 to 7 change the text of the code the Go resolver generates, on purpose. Until now each step was guarded by
`pnpm miondevx core output-compare`, which demands the same bytes. That guard no longer applies: a renamed local, a
dropped `;` or a merged check all show as differences. The hand-written suites still run, but they only try the values
someone wrote down. Nothing today says "the new generated functions answer exactly like the old ones on many values".

The owner decided: before part 1, add a check that builds the old resolver and the new one, generates both sets of type
functions for the same types, runs both on the same many values and requires identical results.

Tiny example. A part rewrites validate for `{a: number}` from
`if (typeof v.a !== 'number') return false; if (!Number.isFinite(v.a)) return false; return true` to
`return Number.isFinite(v.a)`. The bytes differ (output-compare fails, as intended). The new check feeds both versions
`{a: 1}`, `{a: NaN}`, `{a: '1'}`, `{}`, `null`, a value with an inherited `a`, ... and passes only if every answer is
the same. Had the rewrite dropped the object test, `null` would throw on one side and return `false` on the other: the
check fails and prints that value, both results and the seed to replay it.

## Context

### How the involved parts work today

- **output-compare** (`pnpm miondevx core output-compare`). Builds a base `mion` binary from the merge-base of HEAD with
  `--base` (default `origin/main`): `git archive` of the resolver inputs into a stable cache folder, links this
  checkout's tsgolint submodule, refuses if the base's tsgolint commit or mion patches differ from head's, builds with
  head's version ldflags (so a version bump moves no type id), caches the binary by the inputs' tree ids, keeps the last
  three. The head binary is a copy of `mion-bin/mion`, taken once so a sibling session's rebuild cannot change it
  mid-run. It then runs `mion compile` with each binary over a table of rows (program × variant), each into its own
  render folder with a generated tsconfig, a fresh disk cache, a memory-budgeted pool, file-count floors, a lock and
  exit codes 0 SAME / 1 DIFFERENT / 2 TOOL ERROR. The variants are emit and module flags: `code`, `functions`, `both`,
  `ts`, `scriptc`, fixed tuples, inline all internal, number mode typeof, all modules, all single. The programs are the
  run-types, rpc-router and rpc-client packages and four Go fixtures.
- **The fuzz harness** (run-types `test/fuzz/`). A seeded random type generator (three presets: wild, data, non-data)
  renders TypeScript source; a fixture puts one call site per function family and option set on the type (31 sites:
  validate and its strict, union-keys and DataOnly forms, validationErrors, JSON encoder and decoder per strategy
  (clone, compact, mutate), parse and JSON parse per strategy and unknown-key option, removeUnknownKeys with its shared
  value modes, format transform), plus reflection for the mock. The resolver serves the modules in serve mode; the
  harness evaluates them in process and wires the real public factories. Value generators: a conforming value from the
  type model, a single-point corruption, a mutation to a provably invalid value from the reflected type, undeclared
  keys, one key planted at each unknown-key position, one own key hidden from `for...in` (non-enumerable, inherited, a
  prototype getter), type-blind junk, hostile JSON trees and format pump strings (security lanes), the real seeded
  mock. Everything draws from `Math.random`, swapped for a seeded stream per step, so a seed replays a run exactly.
- **The run-types runtime** keeps its caches (compiled type functions, pure functions, run types) at module level,
  keyed by function hash and type id.
- **CI lanes** (`scripts/ci/lanes.mjs`). Each lane names the paths that feed it and hashes their content; a green run
  saves a marker, so the same content never runs twice. On a pull request the tree is the merge ref, `HEAD^1` is the
  base tip, and a lane whose inputs equal the base's skips.

### Decisions taken with the owner

- Add this check before part 1. It replaces byte-for-byte as the safety net of this phase; output-compare stays as the
  tool that shows what text a part changed.
- Compare: validate true / false, validationErrors lists, prepare / restore for JSON (clone and mutate), compact to and
  from JSON, stringify / parse, binary if present. Mock is not compared (random). Across emit modes, functions and code.
- Thrown errors match in kind, and in message where the message is part of the API.
- A `pnpm miondevx` command, and a CI lane on every PR touching the Go emitters, against the PR base.
- Other answers on this phase that the check must live with: part 3 leaves empty name lists out of the shipped pure
  function index (an older compiler then uses the plain JS body for those functions, still correct); part 3b drops
  spaces the parser does not need, with no readable-output option.

### Facts found, each with how to re-check it

1. **Two sets of generated functions cannot share one process.** Both binaries name a type's functions by the same
   key (`<fnHash>_<typeId>`; ids do not depend on code text, and the umbrella keeps how a pure function id is made),
   and the runtime caches by that key at module level, so the second set loaded would get the first's functions.
   Re-check: read the caches at the top of the runtime service object (`rtUtils`) and `addToRTCache`.
2. **The in-process evaluator cannot run recursive types.** The value, roundtrip and type fuzz lanes skip every type
   their generator flags recursive, because the evaluator cannot link a cyclic function graph. Part 7 rewrites the
   circular guard, so recursion must be covered. Re-check: search the fuzz runners for `isRecursive`.
3. **`mion compile` writes its output even with TypeScript errors** (it exits 1, writes unless the tsconfig sets
   `noEmitOnError`). Re-check: `mion compile --help`.
4. **A compiled program carries no reflection for most of its functions.** A function entry holds its family, key and
   body, not its run type; reflection modules exist only for reflected types. In an rpc-router `ts` render there are
   42 reflection modules beside about 1,340 function modules. So the output-compare programs give no typed values for
   their functions. Re-check: `pnpm miondevx core output-compare --variant rpc-router/ts --keep`, count `gen/types/rt`
   against `gen/types`.
5. **The mock has a seeded mode** with its own PRNG, a fixed "now" and no `crypto` draw: the `seed` option of the mock
   (`MockRandom`). Unseeded it reads `Date.now()` and `crypto.randomUUID()`. Re-check: the mock random source.
6. **No binary family exists.** Public factories of the main entry: validate, validationErrors, removeUnknownKeys,
   format transform, JSON encoder and decoder (string), prepare for JSON and restore from JSON (value), parse, JSON
   parse, JSON schema; the mock on its own subpath. Re-check: the `create*Fn` exports of the run-types main entry.
7. **Parse errors carry API text**: the message is built from expected, path and got. Errors the engine throws inside
   generated code (`TypeError: Cannot read properties of undefined (reading 'a')`, `v0.map is not a function`) quote
   generated local names, which part 1 renames on purpose. Re-check: the parse error builder in the runtime.
8. **Part 5 changes behaviour on purpose** (its Refusal rule): a type refused today only because dropped code was built
   stops being refused. Re-check: the part 5 todo, section "Refusal rule".
9. **No part changes a runtime helper the generated code calls.** Checked: the part 1 to 7 todos; parts 3 and 3b state
   that no runtime code reads generated bodies.
10. **The seeded mock of `any` was not seeded.** Its shared list of odd values held `new Date()`, so two processes drew
   two dates. Fixed here: the list uses the mock's fixed "now".
11. **The type generator never draws** Temporal, template literal or `object` types. The corpus adds a short fixed list
    of them, and one type per string format.
12. **`DataOnly<T>` of a class that holds itself is written out 12 levels deep**, and `--inline-mode allInternal` puts
    all of them in one function: 59 MB for a class of three such fields, which crashes V8. The corpus projects 3 levels
    deep.

## Blockers

- **Shared runtime caches (fact 1).** Solution: each side runs in its own process; a third step compares their
  written results. Rejected: one process with two `vm` contexts (the values would come from another realm, so
  `instanceof Map` and `instanceof Date` in generated code fail on them); one process with a module reset between
  sides (Vitest does not promise to reset every dependency, and a cache-reset hook in the runtime is a product change
  made only for a test).
- **Both processes must feed the same values.** Values hold prototypes, hidden and inherited keys, getters, holes and
  cycles; shipping them from one process to the other needs a serializer and a reviver as rich as the value builders
  themselves. Solution: each process rebuilds every value from its seed with the same generators and records each input
  as an answer of its own. When an input differs, the report lists it and says its answers were not compared, beside the
  function that caused it (an encoder writes what a reader is fed). The mock runs in its seeded mode (fact 5). Any
  leftover nondeterminism shows in the self-check (head against head), which must be SAME.
- **Recursive types (fact 2).** Solution: no in-process evaluation. The corpus is written as a small program and built
  by `mion compile`, like an output-compare row; each side's process imports the built output with the real module
  loader, exactly as a user's build loads it. Rejected: serve mode with the in-process evaluator (skips recursion);
  serve mode with the served modules written to disk (their virtual import specifiers need rewriting, which by repo
  rule needs the AST: new code that compile already does).
- **The output-compare programs give no typed values (fact 4).** Solution: reuse output-compare's base and head binary
  build, its variant table, its pool, lock and exit codes; do not reuse its program rows as the value corpus.
  The corpus is a generated fixture program (below). Rejected: running only
  type-blind junk on the program rows (it stops at the first check, so it proves almost nothing); the hand-written
  suite case tables as a corpus (each suite's case shape needs its own adapter; those suites already assert exact
  answers on their own types and values in every emit config).
- **Engine error messages quote generated names (fact 7).** Solution: the error rule (Design). Rejected: comparing
  every message (part 1 fails on every renamed local); comparing no message (a parse error naming the wrong path
  passes).
- **A broken run must never read as SAME.** Two empty result sets compare equal. Solution: a side whose compile leaves a
  type without a module, or a head type whose module does not run, is a TOOL ERROR, always. So is a run with fewer than
  1,000 calls per type on average, or with a function that returns for fewer than one type in ten; a run of a few chosen
  types (`--type`) skips those two counts. A missing row on either side is a difference.
- **A walk around a cycle fills the call stack** and builds garbage all the way, up to gigabytes on Node's default
  stack. Solution: the runner gets a small stack and a heap limit. How far such a walk got depends on the size of the
  code, so on a cyclic value the input is not looked at after an engine error. A list of validation errors keeps one
  path per error, so it still took over 1 GB (measured: 123 of 123 such calls ended in the same `RangeError`): on a
  cyclic value only its `rejectCircularRefs` form is called.
- **The base binary runs against head's runtime and head's package.** Each side's built code imports the run-types
  runtime of this checkout, and both binaries read head's shipped pure function index. Effect: a runtime helper
  changed together with an emitter would show as a difference (fact 9: no part does so). For part 3 it is a bonus:
  the base side is exactly "an older compiler reading the new index", which the owner accepted as still correct, and
  the check proves it. Rejected: building the base runtime too (a package build from the base tree, which development
  never does, and two runtimes to keep apart).
- **Intended behaviour changes (fact 8).** Any difference fails the check. Solution: a PR label (below).
- **Base and head must accept the same compile flags**, and the base must build here (same tsgolint pin, same patches).
  Otherwise there is nothing to compare with: TOOL ERROR, which the label also lets pass, with the reason in the
  summary, once the head compiled and ran alone. A failure on the head's side always fails.

### The `behaviour-change` label

A PR that changes behaviour on purpose (part 5 stops refusing some types) carries it. The lane still runs, writes every
difference to the job summary (the full report is also an artifact) and passes, but saves no green marker. Rejected: a
committed list of accepted differences (it names cases that later vanish, and a stale entry hides a real change);
treating "refused on base, built on head" as always fine (a part that lifts a refusal by mistake would pass).

## Design

### End state

`pnpm miondevx core behaviour-compare` runs four steps and exits 0 SAME, 1 DIFFERENT, 2 TOOL ERROR.

1. **Binaries.** The base and head binaries come from the same code output-compare uses, moved into one shared library
   both commands call (merge-base, cached base build, head copy, tsgolint and patch checks). `--self-check` uses head
   on both sides.
2. **Corpus.** One generated fixture program, written once and shared by both sides, so the type sources are the same
   bytes by construction. From a seed: random types from the fuzz type generator in rounds of ten over its presets, one
   type that holds itself in each round, plus the fixed list and the formats (fact 11). What TypeScript refuses is left
   out, checked once for the whole program. One module per type, exporting:
   - one thunk per site, `() => createValidateFn<T>()` and so on, never a bare call, so a factory that refuses
     throws inside the runner, not at import;
   - the reflected run type (`getRunType<T>()`) and a seeded mock thunk.

   A type depends on the seed and its own number alone, so a longer corpus keeps the types of a shorter one.
   The site list is one table shared with the fuzz fixture renderer, which keeps rendering its bare calls in today's
   order: one list of families can no longer drift. The table adds the families the fuzz fixture lacks: prepare for
   JSON and restore from JSON per strategy, the `rejectCircularRefs` encoder and validate forms, and the JSON schema. A
   test reads the main entry's `create*Fn` exports and fails if one has no site.
3. **Build and run.** For each variant, each binary compiles the fixture program into its own folder (output-compare's
   variant table, minus `scriptc`, see Limits), and one plain Node process per side imports that output with the real
   module loader. Node runs no `enum`, so the modules written as TypeScript are transpiled first. For each type, value
   and function: build the input from its seed (again only after a call that changed it), call, encode the result and
   the input after. The process writes one short hash per type, stream and function; written out in full, one variant
   alone would be gigabytes.
4. **Compare.** Pure logic in the library, no I/O. Types whose hashes differ (up to 40, each in the first variant that
   shows it) run once more and write their answers in full, only to explain the difference: the type, the function, the
   variants, the first input, both answers and a replay command (`--seed`, `--types`, `--type`). A second run that finds
   no difference is a TOOL ERROR: something is random.

Flags, mirroring output-compare: `--base`, `--self-check`, `--variant` (repeatable), `--list`, `--jobs`, `--keep`, plus
`--seed`, `--types` (corpus size), `--type` (repeatable, only these types), `--accept-differences` (what the label turns
on) and `--summary <file>`. One default size serves CI and local runs; `--types` widens a local run.

### Value streams per type

All reused from the fuzz generators unless marked new; each value is a pure function of (seed, stream, index):

- valid: the conforming value from the type model; the seeded mock; the mock with every optional member drawn;
- invalid: the single-point corruption; the mutation to a provably invalid value at up to six places
  spread over the value;
- unknown keys: undeclared keys; one key planted at a random unknown-key position, three times; one own key hidden from
  `for...in`;
- junk: type-blind junk values;
- strings for the JSON decoders and JSON parse: `JSON.stringify` of the model values, the data mocks and the junk,
  a fixed list of odd texts, and the hostile JSON trees, up to 8 KB each: past that they reach no new code;
- on a type that is one string format, the format pump strings of the security lanes, to the functions that take a
  value;
- new, **cycle**: on a recursive type, a valid value with a back reference tied where the reflected type repeats an
  ancestor, so the circular guard and `rejectCircularRefs` paths run;
- new, **shared**: one object at two places of the same type, so a clone that shares or copies it wrongly shows;
- for the model, mock and shared values, the side's own encoded text, whole and with one spot of another JSON kind,
  back through the readers of the same layout.

### Steps per site

- validate forms, validationErrors: call on the value.
- removeUnknownKeys, format transform, parse forms: call; record result and the input after.
- prepare for JSON per strategy: call; on the model, mock and shared values then restore from JSON on that output (round
  trip of the side's own output). Restore also runs on the parsed tree of every text above.
- JSON encoder per strategy: string out; JSON decoder on that string (same values as above) and on every text.
- JSON parse forms: on every text.
- Mock: never compared; its values are inputs, and inputs must match.
- A thunk that throws: one "refused" row per site, the error encoded by the error rule.

### What "the same result" means: the encoding

One encoder turns any value into a canonical text tree. Two results are the same when their texts are equal.

- **Primitives**: `undefined`, `null`, booleans, strings; numbers keep `-0`, `NaN`, `Infinity`, `-Infinity` apart;
  bigint as its digits with an `n`; a symbol by description and whether it is registered.
- **Identity**: objects get ids in visit order; a second visit writes a reference, so shared parts and cycles show. The
  input's objects are numbered first, so an output object that IS an input object says so with its number (`input#3`):
  mutate returning the same object and clone returning a fresh one encode differently, and so does a clone that shares a
  sub-object it should have copied.
- **Prototype**: by role: `null`, plain object, array, a built-in by its name (Map, Set, Date, RegExp, URL, ArrayBuffer,
  each typed array, DataView, each error class), a class by its name chain. A prototype that is neither (a hidden-key
  value's own prototype) is encoded as an object, so its keys count.
- **Own keys**: every own key in the engine's order (strings and symbols), each with its flags (enumerable, writable,
  configurable) and either its value or "accessor" with which of get / set exists (never called). Key order is
  compared: `Object.keys` and `JSON.stringify` show it, and no part means to change it. Array holes differ from
  `undefined`.
- **Inherited keys**: not walked; they belong to the prototype, which the role or its own encoding covers.
- **Contents**: a Date by its time value (an invalid Date as `NaN`); Map entries and Set members in order, each
  encoded; buffers and typed arrays by length and bytes; a RegExp by source, flags and `lastIndex`; a URL by
  its href; a Temporal value by its text, a Duration field by field; a function by its
  name and whether it is an input object.
- **Errors (the error rule)**: a thrown value is encoded like any value, plus "thrown". An error of the engine's
  built-in classes (TypeError, RangeError, ReferenceError, SyntaxError, EvalError, URIError) compares by class alone,
  unless its message carries a mion marker (a controlled `[code]` prefix, the parse validation prefix, `[mion]`): the
  engine's text quotes generated names. Any other error (plain `Error`, mion's error classes) compares by class,
  message, own fields and `cause`. Stacks never count.
- **validationErrors lists**: compared whole, order included, path segments typed (index `0` is not `'0'`).

### The CI lane

A lane in `lanes.mjs` fed by the Go build inputs and the check's own files, default gate, pull requests only, base
`HEAD^1` of the merge ref, seed = the lane hash (new content draws new types; the seed is printed for replay). A PR
whose lane inputs equal the base's skips through the existing rule. The lane compares two trees, so its hash covers
both: a marker for the head alone would let the revert of a merged change skip the check. The run-types source both
sides run on is in that hash too: alone it never starts the lane, but an old marker no longer counts after it changed.
The job sets up the Go toolchain and builds the base binary each time (no cache for it at first). Over the budget of
about 10 minutes: lower the default size, never drop a variant.

## Tests

- **Encoder (JS unit)**: each pair below encodes differently: `0` / `-0`; `NaN` / `undefined`; a missing key / a key
  holding `undefined`; `{a, b}` / `{b, a}`; a hole / `undefined`; an own key / the same key inherited; enumerable /
  not; accessor / data; a Map or Set in another order; an invalid Date / a valid one; `1n` / `1`; a shared sub-object /
  two equal copies; the input object returned / an equal copy; a cycle / an unrolled copy; a class instance / a plain
  object; `Error('a')` / `Error('b')`; a parse error with another path. And these encode the same: two TypeErrors with
  different engine messages; two runs of the same value built from one seed.
- **Compare (JS unit)**: a function on one side only is a difference; answers to inputs that differ are not compared,
  and the report says so; a run under its floor is a tool error, never SAME; the report names the type, function, input
  and answers.
- **Site table (JS unit)**: every public `create*Fn` has a site; the fuzz fixture still renders its calls in today's
  order.
- **Values (JS unit)**: types, values and texts come out the same twice from one seed.
- **Command, end to end (devtools test, as output-compare's own)**, on a few types and one variant:
  - `--self-check` is SAME, drawn types and the TypeScript output included;
  - **planted behaviour change**: one `===` of a generated validate flipped through the TypeScript AST in the compiled
    copy: DIFFERENT, naming that type and function; the same with a changed error path in a parse body, a key
    written into the input, a copy returned for the input, and a key left on `Object.prototype`;
  - **pure text change**: every generated body reprinted through the TypeScript printer: SAME;
  - a base that cannot be built or run fails, and passes with the label once the head works alone; a head that does not
    run always fails;
  - usage errors exit 2, never 1.
- **Strength, measured once, not kept as a test**: one random AST change in one generated function per type, small run
  of one variant. 181 of 228 found. Looked at, most misses change nothing a caller can see: functions the runtime
  refuses to build for that type, code no finite value reaches, or an equal check.
- **The real base**: on the PR itself, base against head while the tree has no emitter change: SAME.

## Docs

The agent docs get a page for the command (`.agents/docs/behaviour-compare.md`), linked from the testing doc: what it
proves, when to run it, how to replay a seed. The PR labels doc (`.agents/docs/pr-ready.md`) gets the `behaviour-change`
label, the fuzz README the new folder. No website page.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

This is a differential fuzz harness: its oracle is the base build. It reuses the fuzz generators and seeds; it is not
a fuzz lane of `miondevx core fuzz` (it needs two binaries), and no fuzz lane changes.

## Preconditions

None.

## Out of scope

- Editing the umbrella's "safety net" lines and Done when, so each part names this check: the coordinator, with this
  part.
- Running the check on each part's change and explaining any difference: parts 1 to 7, each in its own PR. Part 5's
  intended refusal change goes through the owner's answer above.
- Diagnostics and refusals as the compiler reports them: the Go diagnostic tests. This check sees a refusal only as a
  factory that throws.
- output-compare: unchanged, it keeps showing the text diff.

## Limits

- `scriptc` is not run: its output means what the native compiler makes of it, and the scriptc suites lane already
  holds node against native (with no pinned count raised, the umbrella's rule). A scriptc-only regression shows there,
  on the hand-written suites only.
- Types come from the fuzz generator; a shape it never draws (and the hand-written suites' own odd types) is not
  compared here; the suites' own assertions still guard those.
- Values come from the generators; a branch reached only by a value they cannot build stays unchecked.
- Both sides run head's runtime: a runtime change is invisible to this check (the normal suites cover it).
- Mock output is never compared.

## Done when

- `pnpm miondevx core behaviour-compare` exists with the flags above, a registry row and help text.
- Self-check SAME on every variant; base against head SAME on this PR.
- The planted behaviour change fails and the pure text change passes, both as tests.
- The encoder, compare and site table unit tests pass; output-compare's own tests pass unchanged.
- The CI lane runs on a PR that touches the Go emitters and skips one that does not; its time on a CI runner is in the
  PR.
- Every Go and JS suite passes.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
