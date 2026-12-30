---
type: fix
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 6: type the entry walker and the native test runner, so no class method is dynamic

## Size

`complex`: one PR across the run-types runtime library (the code that receives, walks and registers generated
entries, plus the eight functions that hand it an entry), the native test runner, and the scriptc suites lane (a new
strict suite, lower pins). It may add one scriptc bug entry with its repro, and, only if a probe says so, one Go
change to the type name the entry writer puts on each typed entry. No behaviour change on Node.

One PR, not two: the walker and the runner share the lane work, the new strict suite and the pins, and each strict pin
counts both. They are measured together.

## Problem

In a scriptc strict build the code that receives generated entries, and the test harness, are untyped. Dynamic here
means scriptc's slower runtime-typed tier: `scriptc build --strict` reports it as SC6107, and the scriptc suites pin
the count. The harness costs more than its own functions: in a program that uses the native runner, **every method of
every class is dynamic**, the user's own classes included.

Tiny example (scriptc 0.5.1, `scriptc coverage --strict --tier static-only --explain-dynamic`, 2026-12-30):

```ts
class Counter { … add(by: number): number { … } }   // alone, or beside a run-types factory: static
describe('a', () => { it('b', () => { expect(c.add(2)).toBe(4); }); }); // with the runner: every Counter method dynamic
```

**`MockRandom` has two separate causes**, each enough alone: the untyped mock library (part 7) and the native runner
(this part). Part 7 measured it: with the mock library typed by hand, a program without the runner keeps 1 dynamic
function, and the mock suites keep the whole `MockRandom` spread, now caused by the runner alone.

## Context

### Status and order

- Blocked by the order of the feature: it comes after parts 5 and 5b and before part 7. The feature's prerequisites
  (optimised generated code, visitor contract test, generated mocks) are merged; checked against main on 2026-12-30.
- Part 5 (typed inputs by default for generated functions) merges before this part. It changes generated function
  inputs and the "+2 per row" restore entries in the wire suite pins, not the walker or the runner, so there is no
  code seam. Its only effect here: every pin moves, so this part measures its baseline after part 5 is on main.
- Part 7 (mocking compiles statically) comes after: its mock pins only lose the `MockRandom` spread once both parts are
  in, so `MockRandom` itself is checked there. This part proves its half with a class of the test's own.

### Owner rules that bind this part (from the umbrella)

- Nothing stays on the dynamic tier by choice (2026-12-15), in generated code, the library and the test harness.
- The only allowed exception is a real scriptc bug: an entry in the scriptc workaround registry
  (`ts-go-runtypes/pkg/target/scriptc_workarounds.json`) with a minimal repro in `testdata/scriptc-bugs/` and the
  scriptc version.
- Pins only go down (2026-12-15): no strict pin rises, no suite or row moves to non-strict, no strict row is skipped.
- Typing changes annotations and casts only: behaviour, wire and errors stay the same on Node.

### How entries reach the runtime today (the model)

- The Go compiler writes one small module per generated function, per pure function and per source file's run type
  data. Each exports one **entry**. In the JS emit modes an entry is a positional tuple; in `emitMode: 'ts'` it is an
  object with a named member per slot. `target: 'scriptc'` forces `emitMode: 'ts'` (the native scriptc page says so,
  and any other emit mode fails at startup), so **under scriptc every entry is an object, never a tuple**. The tuple
  code still compiles into the binary.
- Six entry kinds, told apart by slot 0 (`entryKind`, or `familyTag` for a type function entry): a generated function
  (slot 0 is its family tag text), a pure function, a missing stub (a dropped entry), a run type data bundle (rows plus
  relation rows), a per-root facade (carries the bundle in its deps), and a per-node run type module (only under
  `moduleMode: 'allModules'`).
- Every entry has the same head: a lazy deps thunk returning the entry's direct dependency entries, an `ini` footer
  for run type data, and the cache key. The key arrays in `entryTuple.ts` are the one source of slot order; the Go
  writer mirrors them, and a Go test reads the arrays back from the TS source to pin both ends.
- The entry arrives through a marker parameter. The build injects the entry module's binding as the trailing argument
  of a call (`getRunTypeId`, `getRunType`, every `createX` factory, `registerPureFn` / `registerPureFnFactory`,
  `registerClassSerializer`, `createMockDataFn`, the value-first builders). The marker slot types are one object shape
  with optional members each (`RunTypeIdEntry`, `TypeFnSlotEntry`), on purpose: an intersection with a union splits
  per arm and the Go scanner then loses the marker's name. Each receiving function's implementation signature still
  takes the slot as `unknown`. **Typing that injected id slot is this part's work for every receiver**, mocks included
  (`createMockDataFn` reads it through `injectedIdOf(id: unknown)`); part 7 leaves it here.
- **The walker** registers an entry's whole dependency closure: a shape test tells an entry from a string id or a
  value-first schema; then a post-order walk over deps thunks (a per-call visiting set ends cycles; a cross-call set
  of processed keys prunes subtrees still in the registry; a code-only copy registered earlier gets its live factory
  filled in); each new entry is registered by kind into the runtime caches; then phase 2 wires each new bundle's
  relation rows (row index, foreign id or inline run type literal) into the registered run type objects, and runs
  each new entry's `ini`.
- Every walker helper takes `unknown` and branches on "tuple or object". 40 lines of `entryTuple.ts` carry a
  `scriptc-allow` mark (35 `SC6107`, 5 `SC6001`); the receiving functions carry more. A mark silences the finding on
  its line only: the function stays dynamic, so the program-wide effect on class methods stays too. Re-check: count
  `scriptc-allow` per file in `packages/run-types/src`.
- Tuples become records through one generic helper that writes `record[keys[i]] = tuple[i]` into a fresh object.
  That computed write is the line with the `tupleToRecord` mark.
- **The native runner** (`packages/run-types/test/util/nativeRunner.ts`) stands in for vitest when the scriptc suites
  lane builds a test file into a binary. It wraps `node:test`, prints one result line per test, and implements
  vitest's `expect` matchers over `unknown` values (deep equality, subset match, asymmetric matchers, property paths).
  `it.skip`, `it.each`, `expect.any` and the rest are properties written onto the function objects. 61 lines carry
  a `scriptc-allow SC6107` mark, 2 more `SC6101 SC6107`.
- In strict mode the lane writes `// scriptc-allow SC6107` onto line 1 of every suite's entry file: scriptc attaches
  synthetic runtime bridges for the runner's dynamic expect helpers to that line.

### Evidence (scriptc 0.5.1, `scriptc coverage --strict --tier static-only --explain-dynamic`)

Measured on main, 2026-12-30, with a small user class `Counter` in the same program:

| Program | `Counter` methods |
| --- | --- |
| `Counter` + a typed-input validator factory | static |
| `Counter` + one `registerPureFnFactory` | static |
| `Counter` + `getRunType` of a recursive type (bundle with relation rows) | static |
| `Counter` + the native runner's `describe` / `it` / `expect` | **all dynamic** |

- **The runner's trigger is found:** `actual instanceof (ctor as new (...args: unknown[]) => unknown)`, an untyped value
  against a constructor known only at run time. It is written in three places of `nativeRunner.ts` (`matchesAny`,
  `toBeInstanceOf`, `not.toBeInstanceOf`). With all three cut, `Counter` is static; any one alone brings the effect
  back. Cutting the deep compare, the subset match or `deepStrictEqual` changes nothing. The same line in a ten line
  program is clean, so the minimal repro is still missing.
- **The walker no longer spreads to other classes on main.** An older bisect had one `registerPureFnFactory` call make
  every `MockRandom` method dynamic, down to `collectClosure` and `wireBundleRelations`. That is history: relation
  wiring writes by name since. The walker's own functions are still dynamic (its marked lines).
- `MockRandom` imported alone from `@mionjs/run-types/mocking` gives 52 dynamic functions, all its methods included: the
  mock library's own untyped code (part 7). Adding the walker keeps 52, adding the runner gives 58.
- The `tupleToRecord` write carries a `scriptc-allow SC6107` mark that names no scriptc bug: scriptc reports its shared
  untyped-object helpers (`dyn.class.bagSet`, `bagGet`, `keys`) at the first write that uses them. Without the mark,
  `features/scriptcStrictClassSerializer` counted 7 dynamic functions against its pin of 6 (still 6);
  `Object.fromEntries` in its place gives 19.
- `scriptcStrictMockInvalid` has 73 more dynamic functions on marked lines of the walker and the runner. Its pin counts
  3 of the runner's directly, as do the other mock suites.

### Known scriptc facts this plan leans on (registry, scriptc 0.5.1)

- Bug 30 (computed write, class dispatch): a computed-key write, `Object.assign`, `Reflect.set` or
  `Object.defineProperty` into an object scriptc did not see built as a `{}` literal in the same function, anywhere in
  the program, makes every class method call dynamic. That is why the class rebuild and the walker's relation wiring
  write by name.
- Bug 31 (const tuple index order): an `as const` list of 11 or more items read by a variable index returns the wrong
  item. That is why the relation key list is typed `readonly RunTypeRelKey[]`, not `as const`.
- Bug 7: a recursive union with a `Set` or `Map` arm does not compile (SC2009).
- A function with a parameter typed `any` / `unknown` is dynamic even when its body only casts.
- The Go entry writer keeps every pure function entry a plain `PureFnEntry` "as scriptc copies differently typed
  entries a deps list holds": a list holding entries of several declared types gets copied (SC6001).
- Per-class versus program-wide: `--explain-dynamic` says "an instance of `X` flows into untyped code" when one class's
  instance reaches an untyped value; bug 30 lists every class. The runner reports the first wording, yet it hits a class
  whose instances never reach it.

### The open work that gives both function kinds one entry layout

- By shape: a flat todo, not part of this feature, makes generated function entries and pure function entries share
  member names and order from slot 3 on (id, code, one dependency id list, factory, then each kind's extras), with a
  rename of the Go entry module package before it and an optional single lookup name after. Three sibling flat todos
  touch the same runtime code: one registry and one record type for both compiled function kinds (rewrites the two
  register functions, the live factory fill and the "still registered" check); a public call to register a generated
  module (adds a new entry point taking `unknown` with a `scriptc-allow SC6107` mark); and a real-import output form
  (adds an `fn` member to entries).
- **None has landed** (checked 2026-12-30): the Go entry module package still has its old name; `entryTuple.ts` still
  has two key lists for the two function kinds, with different member names (`rtFnHash` / `key`,
  `createRTFn` / `createPureFn`, two dependency lists) and two factory slot constants; there is one cache per kind.
- The earlier direction said: typing the entry shapes is easier once both kinds share one layout, so do it after that
  work or together with it.
- This plan: do not wait, do not merge them (owner, 2026-12-25, 6a: part 6 goes on its own, neither waits for nor
  absorbs the one-layout work). The typed design below works on member
  names through one function per kind, so the layout work later renames members inside those functions, a change its
  own plan already lists. If the layout work has landed when this part starts, type the shared layout instead: one
  builder for both function kinds. Together in one PR: rejected, it adds the Go writer, the disk cache format and the
  package artifact format, past `complex`.
- The public register call, if it lands first, takes this part's typed entry parameter and loses its mark here. If it
  lands after, it declares the typed parameter from the start.

### What landed on main

- `FnTypeEntry`, `PureFnEntry`, `RTUtils` and `PureFnId` are unchanged, but the factory header no longer annotates
  `utl`: the entry's `createRTFn: (utl: RTUtils) => unknown` field types it. Any reshaping here must keep that
  contextual type. Pure function entries stay plain (the deps list copy fact above).
- A class handler module's unread `_id` parameter is `unknown`. The class registration identity typed here matches it.
- The walker knows the `mk` family (generated mocks): its noop throws, its entry has `mockArgs`, and a facade is never
  "still registered". Type these like the rest.
- **Visitor contract test:** it covers RunType kinds. The switch over entry kinds this part adds needs no label, but is
  written in the same one-switch form. Any new RunType kind walk is a visitor with a label and a row test.
- Pins: exact today in `scripts/core/scriptc-suites.mjs`; parts 1a to 5b move them, so take the baseline fresh.

## Blockers

1. **The runner's trigger is a line, not yet a repro.** The runtime `instanceof` (Evidence) makes unrelated classes
   dynamic, but the same line in a tiny program is clean. Solution: stage 1 reduces the kept runner program until
   removing any further line makes it clean, time-boxed to one day. Isolated or not, the three sites go:
   an `instanceof` with the class written by name (`value instanceof Date`) is static (probed). So the matchers test the
   built-ins the suites pass by name (`Date`, `Map`, `Set`, `URL`, `RegExp`, …), and a suite checking its own class
   (`toBeInstanceOf(Money)`, about 25 classes) writes `expect(value instanceof Money).toBe(true)`. A minimal repro that
   is a scriptc bug → registry entry with a bug number, repro file, the workaround named in its `why`, and filed
   upstream like the registry's other bugs (a filing is outward-facing: it needs the owner's go-ahead). A user can
   write the same line in their own code, so part 10 needs the answer for the guide page. Rejected: typing the rest and
   skipping the isolation.
2. **Discriminating entry kinds without `unknown` or casts.** A discriminated union of six object types needs `in`
   narrowing, and a deps list holding several declared entry types gets copied (the fact above). Solution: the walker
   reads entries through **one entry shape**: one object type with every kind's members optional, like the marker
   slot types already are. The kind is read off its members; one function per kind turns the shape into that kind's
   record by name, checking the members the kind needs. A deps list is then one element type. Probes decide one
   detail before the build (stage 2): does an object declared as a per-kind type (`FnTypeEntry`) pass into a list or
   parameter of the one shape without a copy (SC6001)? If yes, generated modules keep their per-kind type names. If
   no, the Go entry writer names the one shape on every typed entry (a type annotation change only, golden tests
   update), and the per-kind type names stay exported as views. Rejected: a discriminated union with `in` checks
   (copies plus unproven narrowing); casting the `unknown` to each record (a cast from `unknown` keeps the function
   dynamic).
3. **Tuples need a record without the generic computed write.** Solution: one builder per tuple kind writes each
   member by name into a literal, reading slots by literal index (`{familyTag: t[0], deps: t[1], …}`). The key arrays
   stay the one source of slot order: the builders are pinned to them at compile time (the existing head pins
   pattern) and by a unit test that feeds every slot a distinct value and checks each member got the value at its key
   array's index. Rejected: keeping the generic helper with its mark (the mark names no bug; 7 against pin 6 without
   it); `Object.fromEntries` (19); two walkers, one per form (the same logic twice).
4. **Relation rows.** Under scriptc they are objects (`RunTypeRelEntry`); in JS modes tuples. Today one loop reads
   every slot by variable index and a computed read on the object form. Solution: a tuple relation row becomes the
   object form by name (14 literal-index reads); wiring then reads the 14 named members, each resolved and written by
   name. The variable-index read goes, so the bug 31 reason for the key list's type goes from this file: keep the key
   list (the Go pin reads it), update the registry entry's sites, and leave no comment naming the old reason
   (root rule: a removed thing leaves no trace). Relation targets are a row index, a foreign id or an inline run type
   literal (the Go writer marshals a non-ref RunType node to JSON): type them `number | string | RunType`, not
   `object`. Probe a mixed array of the three under strict first; a refusal is a bug entry.
5. **Rows added by a bundle are tracked in a `WeakMap` keyed by the untyped entry.** Phase 2 only runs for entries
   registered in the same call, so the added row indexes can ride with the entry in the per-call list of new entries
   (`{entry, addedRows}`). Same behaviour, no map keyed by an untyped object.
6. **The receiving functions take `unknown` in their implementation signature.** Solution: each declares the injected
   slot as its marker type (or `marker | string | undefined` where a wrapper may forward a resolved id), so "string id
   or entry" is a typed `typeof` test. The value-first builders find the entry among trailing arguments of other
   kinds (params bags, brand args): their argument list gets one closed union in place of `unknown[]`. A value-first
   `_value?: T` slot (`getRunTypeId(value)`) is a user value of any type: try a generic implementation signature; if
   scriptc keeps it dynamic, that is a bug entry with a repro, not a mark. The public overloads users see do not
   change.
7. **The family noops take `unknown`.** They are the identity fallbacks of an `any` / `unknown` root, which the scriptc
   target refuses at build time, so they never run there but still compile. Solution: give each the narrowest
   signature that still fits the noop slot (the JSON parse noop takes `string`). A noop that cannot be typed is left
   out of the scriptc build through the run-types package's scriptc import condition, like the collection brand file:
   the owner's rule for code that never runs under scriptc (2026-12-25, set for part 7b1's `new Function` rebuild and
   runtime class registry; not an exception). A noop scriptc cannot even leave out is a bug entry. The noops do run in
   the plain lane passes (main and fixed-tuples, built without `--target scriptc`), so a variant needs the rule shared
   with parts 7 and 7b1:
   **variants resolve to the plain source in a pass without the target, in the test lane and in the
   benchmark stage. The first of the three parts to need it adds it in both. Part 8a deletes it in the lane, part 9 in
   the benchmark stage.** Today `linkPackage` (`scriptc-suites.mjs`) and `linkRunTypesPackage` (`scriptc-bench.mjs`,
   called for the stage and for its output) always take the `scriptc` arm, and a benchmark run passes the target only
   when every shard is strict, so a full run does not. `#collection-brand` stays as today.
8. **The runner compares values of any shape.** Deep equality, subset match and property paths walk values whose
   type the runner cannot know. A closed type for "any test value" is a recursive union with `Map` and `Set` arms,
   which scriptc does not compile (bug 7). Solution: the runner's registration (`describe`, `it`, `it.each`,
   `it.skip`, `afterEach`) and every matcher that does not walk a structure become typed: `expect<T>(actual: T)`,
   scalar matchers read `actual` through `T`. The structural compare stays one module over `unknown`, its marks
   naming bug 7, **only if** it does not trigger the class method effect (owner, 2026-12-25, 6b: allowed, test only).
   Measured: it does not, the runtime `instanceof` does (Evidence); re-check once those sites are gone. Function object
   properties (`it.each = …`) do not trigger it either, so test files and the runner keep vitest's spelling. Rejected:
   comparing through `JSON.stringify` (Dates, Maps, `undefined` members and key order differ from vitest, and bug
   17 changes key order); matchers typed `expected: T` everywhere (asymmetric matchers and loose `toEqual` literals in
   existing suites would stop compiling: typing the suites' calls is part 8).
9. **The Go pin reads the key arrays by pattern.** It accepts `const NAME = [...] as const;` and
   `const NAME: T[] = [...];`. Keep every key array in one of those forms. (That test reads TS source with a regex,
   against the repo's AST rule; reported separately when this part was planned.)

Owner decisions (2026-12-25), both as recommended at planning:

- 6a, order against the one-layout work: this part goes on its own; it does not wait for it and does not absorb it.
- 6b, the runner's structural compare (`isDeepEqual`, behind `toEqual`, in scriptc test binaries only, never shipped)
  stays untyped, test only, its marks naming bug 7, provided it does not make other code in the binary (other classes'
  methods) dynamic. Measured 2026-12-30: it does not. The owner first asked where this compare is used in serialisation:
  nowhere in shipped code, only in the native test runner's matchers (checked 2026-12-25: the native runner under the
  run-types tests is the only file naming it).

## Design

### End state

- **One entry shape** for the walker: every kind's members, optional, with `familyTag` or `entryKind` telling the
  kind. The deps thunk returns a list of that shape (`EntryDepsThunk` stops returning `unknown[]`). The marker slot
  types stay as they are and are assignable to it.
- **One boundary function** turns an injected entry, tuple or object, into the shape: an object passes through, a
  tuple goes through its kind's builder. Deps come in the same form as their root (one module tree shares one emit
  mode), so each visited dep goes through it too.
- **The walk** (`initFromTuple`, `collectClosure`, the prune and the live factory fill) takes the shape, never
  `unknown`. The cache key and kind are read off named members. Registration is one switch over the entry kind, in
  the repo's one-switch form (`default: { kind satisfies never; … }`, the fallback registering nothing, as an unknown
  future family does today). Each register function takes its kind's record, built by name.
- **Bundles**: each row becomes a RunType through one function writing every member by name (today's by-name
  builder, now also reading a tuple row by literal index). Relation rows become the named object form; wiring reads
  14 named members. The added row indexes ride with the entry into phase 2.
- **No generic tuple-to-record helper**, no `[...KEYS] as readonly string[]` copies (they exist only for it: their 4
  `SC6001` marks go), no computed read or write of an entry or a row, no `WeakMap` keyed by an untyped object.
- **The receiving functions** declare their injected slot typed; the shape test that tells an entry from a string or
  a schema takes the closed union its callers hold.
- **No `scriptc-allow` mark** left in the walker, the boundary, or the receiving functions' entry handling, except a
  mark naming a registered scriptc bug.
- **The runner**: typed registration and scalar matchers; the structural compare as decided in blocker 8. The lane
  stops writing its line-1 mark once no bridge lands there (check the kept output: if a bridge remains, the mark
  stays, named by its cause).
- **A strict suite that pins the effect**: one test file calls a run-types factory, registers a pure function
  factory, registers a bundle with relation rows, and calls methods of a class of its own (not `MockRandom`: the mock
  library alone keeps that one dynamic until part 7); it sits in the strict suites list
  with its measured pin, ideally `{}`. A regression of the class method effect then fails the lane.

### Stages (each leaves the tree green on Node)

1. **Re-check and baseline.** Run the part check against main. Build `features/scriptcStrictClassSerializer`,
   `features/bundleRelations` and the new probe suite strict with `--keep`; list every dynamic function with
   `scriptc coverage --explain-dynamic`, grouped by cause. Record the counts.
2. **Isolate** (blocker 1) and **probe** the entry shape details (blockers 2, 4, 6): tiny programs in the bug repro
   style, built strict. Record each answer as a fact in the PR.
3. **Type the walker**: the entry shape, the boundary function, the per-kind builders with their slot pins, the walk,
   the kind switch, bundles and relations, phase 2 pairs, the noops. Node suites green.
4. **Type the receiving functions' entry slots** and the builders' trailing argument union.
5. **Type the runner**: the three runtime `instanceof` sites go, registration and scalar matchers typed.
6. **Lane and pins**: add the strict suite; drop the line-1 mark if no bridge needs it; re-measure every strict suite
   and lower each pin to its new value. Expect the drop in the suites whose pin comment names the native runner or
   the entry walker (the strict fast path, class serializer, class rebuild, bundle relations, both deep unique items
   suites, and the four wire types suites); rewrite each pin's cause comment to what is left.
7. **Registry**: the new bug entry and repro if stage 1 found one; update the sites of the computed write and const
   tuple index entries to what still works around them.

## Tests

- JS unit (Node): per kind, a tuple with a distinct value in every slot goes through its builder and lands each value
  on the member its key array names; an object entry and its tuple twin register equal records (cache entries, run
  type rows, relations, live factory fill, prune, re-registration after a removal). The existing entry suites
  (`entryTuple*`, `bundleRelations`, `knowsType`, the pure function suites) stay green unchanged.
- Phase 2: a bundle whose rows were partly registered by another module wires only its own rows (existing coverage;
  re-check after the `WeakMap` goes).
- Strict scriptc: the new suite at its pin; every strict suite at or below its old pin; the plain scriptc suites keep
  their pass, fail and skip lines identical (the runner's behaviour does not change).
- Go: the key array pin stays green; if stage 2 changes the typed entry's type name, the entry writer's golden tests
  and the typed emit checks update.
- No marker API change, so no paired `getRunTypeId` call shape tests are needed.

## Docs

The native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`): its "Compiler
Limits" section does not list the class method effect today (checked 2026-12-25), so nothing is removed. If stage 1
registers a scriptc bug a user can hit in their own code, its registry `guide` text becomes a row in "Waiting on
scriptc Fixes".

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Cheap oracle: the tuple form and the object form of the same entry must register the same thing. A property test
can build random entries per kind from the key arrays (random present and missing slots), register each form in a
fresh registry, and compare. Write it under the fuzz rules (fuzzy-testing skill) if the table test above leaves
holes.

## Out of scope

- Generated function bodies and their inputs: parts 1a to 5.
- The mock library (`MockRandom`, the options, the `invalid` step, the draw functions): part 7.
- Typing how each test suite calls `expect` (typed inputs, the one cast helper): part 8.
- The one-layout work, the one-registry work, the public register call and the real-import output: their own flat
  todos.
- The rest of the run-types library's `scriptc-allow` marks outside the entry path (owner split, 2026-12-25): the
  runtime utilities' registry lookups, the `createX` option handling, the class registry beyond its entry slot, the
  standard schema and JSON schema document code, the string format pure functions: part 7b1. The built-in helpers
  generated code calls (unique items, canonical JSON, the key scan, the cycle walker): part 7c. Pure function modules
  writing `any` for an author's type: part 7d.
- RunType's own open members (`literal`, `defaultVal`, `values`, `typeMeta`, …): this part only passes them through.
  If stage 1 shows the pass-through alone dynamic, type them here; otherwise part 8a (mocks no longer read them).

## Limits

- The runner's structural compare may stay on `unknown` under bug 7 (blocker 8; owner, 2026-12-25). Test-only; users
  see nothing.
- A value-first `_value?: T` slot may stay dynamic if scriptc refuses a generic implementation signature; it then
  names its bug entry. A user who calls a marker with a sample value pays that one dynamic call.

## Done when

- The kept strict build of a suite that calls a run-types factory and methods of its own class lists none of that
  class's methods as dynamic, with the native runner in the program, and that suite sits in the strict suites list with
  its pin. (`MockRandom` static is part 7's done check: it needs the mock library typed too.)
- The `tupleToRecord` mark in `entryTuple.ts` and the `dyn.class` bag helpers are gone; no walker or receiving
  function keeps a `scriptc-allow` mark that names no registered scriptc bug.
- If the trigger is a scriptc bug: its registry entry, repro and upstream report (with the owner's go-ahead) exist.
- No strict pin rises; each suite the typing touched is re-pinned at its measured value.
- Node behaviour unchanged: every existing suite green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
