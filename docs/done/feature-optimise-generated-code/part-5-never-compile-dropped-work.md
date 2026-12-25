---
type: fix
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-24
---

# Optimise the generated code, part 5: work compiled and then dropped is never compiled

## Size

`complex`: one PR in the Go resolver's emitters (the type function walker, the JSON, parse and typed-wire emitters, the
date format package, the tree check), about seven build sites plus one rule for the dependency lists. It also carries
one behaviour change the owner decided (Refusal rule): a type is refused only for code it ships. No JS package source
changes, only tests.

Final size: as estimated. What differed from the plan:

- **More sites.** A `Map` or `Set` array form in the unknown key check, an index signature behind the first catch-all in
  every family (not only parse), index arms at the end of a loop that do nothing, a `contains` or key pattern whose
  type holds no data.
- **Asking first beat the old dependency lists.** The dependency rule is the guard; every site also asks first, and no
  corpus entry has a left-out line any more.
- **A crash was found and fixed.** `contains` or `patternProperties` naming a `symbol` stopped the build with a Go
  panic. It now builds a check nothing passes, and reports `format-invalid-params` (section "A rule that names no data").
- **Parse still refuses a handled class with no data member.** Parse runs the class's own validator after the handler,
  and that validator cannot be built. Only encode and decode ship the handler call alone.

### Measured

Against main at ab53185c9, on the output-compare corpus.

- Hoisted lines built and left out: 60 before and 0 after in emit mode `code`, 58 before and 0 after for scriptc.
- Output: 40 files change in the run-types `code` run, 3,638 bytes less in all, none larger. `rpc-router` and
  `rpc-client` do not change.
- Allocations to build a function of a 6-property scriptc class with its own handler:

| Function              | Before | After |
| --------------------- | ------ | ----- |
| prepareForJsonMutate  | 67     | 34    |
| restoreFromJsonMutate | 79     | 34    |
| prepareForJsonClone   | 76     | 29    |
| restoreFromJsonClone  | 184    | 34    |
| compactForJson        | 104    | 29    |
| compactFromJson       | 162    | 34    |
| parseClone            | 319    | 64    |

`output-compare` compiles the head's tests with the base's binary, and main's crashes on the new
`nonDataRuleValues.test.ts`, so that file was moved aside for the run.

## Problem

Some emitter sites build code, then throw it away: a class body a handler replaces, an index arm the loop never writes,
a date parser for a bound that is not there. Two costs:

- **Build work.** A scriptc class with its own `serialize` builds its whole structural body in every JSON family and in
  parse, then returns `X.ser(v)` or `X.des(v)` alone. For a class of 6 properties that is 60 to 75% of the build:
  prepareForJsonClone 67 allocations against 28 for a class with no property, restoreFromJsonClone 185 against 49,
  compactFromJson 177 against 45, parseClone 287 against 79.
- **Shipped dead imports.** The walk records a dependency when it builds the code that needs it, not when the code is
  kept. A dropped site leaves its dependency in the entry: the module imports a pure function or another type's
  function it never calls, and the bundle carries it.

  Example, validate of `Ticket {id: uuid; day: date}` (format `date` with no `min` / `max`):

  ```js
  import {…} from './pf/_rt/eglb1lzTW9.js'; // dateStrToMs, 1.1 KB: never called
  … function mjzh_BoR5MXO(v){return (… _3RndhrueRD((v.day)) …)}
  ```

  `SharedDatedObjFmtUnion`'s prepareForJsonClone imports two validate modules (`Eq2V_…`) its body never calls.

## Context

### How a walk builds and keeps code today

- The walker compiles a type into one node tree per function. Each child is a frame: compiled, then its result is
  listed by the parent that uses it. A hoisted line (`const x = …`, run once per factory: a regex, a pure fn alias
  `utl.getPureFn(…)`, another type's function `utl.getRT(…)`, a key list) is registered by name in the walker's line
  list when a site asks for it.
- At the end of `Compile`, a walk over the kept tree marks the lines it reaches; unreached lines are left out of the
  output. That is why dropped work rarely shows in the output text. The rest of what a site records is not pruned:
  the type's same-family dependencies, its cross-family dependencies (soft deps, which make the resolver render the
  foreign entries and the module import them) and its pure fn dependencies are appended when the site runs.
  Findings (diagnostics), elided children and read nodes (for the disk cache) are recorded the same way.
- Support is a latch: the first child that compiles to "not supported" makes the whole function unsupported. So a
  dropped body can still refuse its type.
- The tree check (Go tests only) has a lost-frame rule: a frame result that no printed node reaches fails. Only 12
  families are in it; the JSON and parse families stay out, by comment, because the scriptc class serializer and the
  parse index loop drop frames on purpose. A comment also says the mutate families lose frames to "trims"; the census
  below found none.

### Census

How to re-check: a throwaway Go `-overlay` (no repo file changes) that puts every family in the lost-frame rule and
logs each hoisted line `Compile` leaves out, with the stack that registered it.

- **Go suite of the type functions package**, every family checked, on `cf93fb9` (part 4 merged): 251 lost frames, from
  two sites only: the scriptc class with its own serializer and the parse index loop, plain and typed. 32 of 48,030
  hoisted lines are left out: 8 date and time parser aliases and the 4 `dtKey` functions that hold them (dateTime with
  no bound), 4 `propertyNames` predicates with their 4 validate lookups and 1 email pure fn (grouped union predicate),
  5 bigint wire regexes, 3 class key lists (`k_<id>`) and 1 unknown-keys pure fn (all under the scriptc class), 2 made
  by hand in two tests. Part 4's shared regex lines removed the 100 index key regexes an older count held.
- **Real types**, the output-compare corpus rendered with a probe resolver: `run-types` in emit mode `code` leaves out
  60 of 14,148 lines, `--target scriptc` 58 of 11,736: the date and time parser aliases (`dateStrToMs`, `timeStrToMs`)
  and `dtKey` functions in validate and validationErrors of `date`, `time` and `dateTime` formats with no bound, and
  the validate lookups in prepareForJsonClone and compactForJson of merged union properties. Each left its dependency
  behind. An older count, before part 4: 19 entries import a parser module they never call (1.1 and 1.35 KB), 3 entries
  import validate modules they never call. `rpc-router` and `rpc-client` (`scriptc`): none.

### The sites

1. **Date and time bounds** (date, time, dateTime, nativeDate formats). The value key (`dateStrToMs(v,"ISO")`, the
   dateTime split arrow, `v.getTime()`) is built before the bounds are read, so a format with no bound registers the
   parser aliases and drops them. Umbrella 5c1.
2. **Merged union properties** (prepare clone, compact encode, and the mutate prepare twin). A property several object
   members share is encoded per candidate; the emitter builds each candidate's guard (a validate lookup when no
   discriminant picks the arm) beside its code, then returns the plain read when no candidate transforms. Not on the
   umbrella's list; found by the census.
3. **The parse index loop**, plain and typed-wire (the typed one also serves typed encode and restore). Every index
   signature is compiled and its key guard built (hoisting its regex), then the loop writes only: every guarded arm, the
   first catch-all, and the synthetic pattern arms only when there is no signature of the type's own, or the first
   catch-all needs no work. Guarded signatures with no catch-all write no pattern arm, except in the loops that
   copy the raw value: there a pattern arm counts as one more guarded signature.
   Umbrella 5c1 ("an index arm behind a catch-all").
4. **A scriptc class with its own serializer** (registered with `serialize` under static class handlers): the class
   arm of prepareForJsonMutate, restoreFromJsonMutate, prepareForJsonClone, restoreFromJsonClone, compactForJson,
   compactFromJson and parse (plain and typed input) compiles the structural body first, then the class helper returns
   the handler call alone. The strict parse key list `k_<id>`, the bigint regexes, the members' dependency entries
   and their pure fns go with it. The typed-wire class restore already asks the registration first: the model to copy.
   Umbrella 5b1a and 5c1 (`k_<id>`).
5. **Grouped union predicate** (parse). The predicate of a group of union members with one base shape is built member
   by member; when one member has no post-constraint, the whole group is unconstrained and every predicate built so
   far is dropped (the census's email alias). Not on the list.
6. **Contains predicate** (parse, grouped unions). It builds a loop over its parameter to get the item, then learns
   the item needs no check (builds a second loop over the value, drops the first) or cannot be checked (drops it).
   Umbrella 5b1b.
   The same drop: the parse and validate `patternProperties` checks hoist the key regex before they know the value
   needs no check; `emitGroupedNonEnvelopedAtomics` builds its base guard before it knows the group has two members;
   `emitGroupedTryBlock` drops its base when the predicate is unsupported.
7. **typed union arms question** (scriptc). Whether each object member can be encoded through its own type is asked by
   building the atomic exclusion test (`!Array.isArray(v) && !(v instanceof Date)`) on a made-up `v`, keeping only
   whether one exists. Umbrella 5b1a.

### Decisions already taken

- The umbrella: "the tests, not the output comparison, are the safety net"; the output may change, the PR explains
  its output-compare diff. Every decision is taken on nodes, nothing reads printed code back.
- Part 1's plan drops the umbrella entry on the tuple `el` local for a slot with no work. Measured here too: skipping
  saves about 8 allocations per slot, and the question that would skip it (the family's noop test) costs 6.
- Part 4 hoists the date-time split arrow and makes a shared line's build lazy; site 1 builds on that.

## Blockers

- **A dropped body can refuse its type.** Sites 3 and 4: an index signature the loop never writes, or a class body the
  handler replaces, can hold a child that is not supported; today that refuses the whole function. Measured on
  hand-built walkers: a scriptc class with its own `serialize` and a promise, function, symbol or non-serializable
  member is refused by all 7 families. In a real build such a member is dropped with a warning first; the class is
  refused only when every member is non-data (Refusal rule). Solution: the owner's rule (Refusal rule): refuse only for code that ships. Rejected:
  keep refusing (owner's decision, below); a second walk that answers "would the body refuse" without building nodes; it repeats the latch's rules (inlining,
  data-only skips) and drifts.
- **Plain JS ships the structural body.** Without static class handlers the class keeps the structural body as the
  fallback for an unregistered or `serialize`-less handler at run time. Solution: site 4 changes only the scriptc
  path where the registration says `serialize` exists; the plain path is untouched, and so is its refusal.
- **Diagnostics raised while building.** Site 5's predicates report `contains` contradictions as they are built.
  Solution: still report them for every member of a group with no predicate (the report needs no node). Validate
  reports the same contradiction, but a parse-only build must not lose it.
- **A question may say yes where the builder makes nothing.** Site 5 asks the existing "has any post-constraint"
  graph question; a format whose check builds nothing would still be built and dropped. None measured; the tree check
  below catches it in the test shapes.
- **Grouped members and support.** Answering "unconstrained" before building also skips a later member whose
  predicate would be unsupported. Members of one group share one base shape, whose kinds the predicate supports, so
  the answer cannot change; a test pins a group with an unconstrained member.
- **Order of locals and lines.** Building less, and in a new order (site 3 compiles the first catch-all before the
  pattern arms), renumbers locals and hoisted names. Accepted: the output changes in names; the PR explains it.
- **Dependencies recorded elsewhere.** Some dependencies come from no hoisted line: a function's call to itself, the
  JSON composite's and typed delegate's fixed lists. Solution: the dependency rule (Design) removes only an id whose
  line was registered and left out; an id with no line is kept.
- **Tests that drop a line on purpose.** Two Go tests build a line no body uses
  (`TestCompile_DropsALineOnlyAUserStringNames`, `TestSharedSites_WriteEachTypeAsANode`). Solution: each turns the new
  tree check rule off for itself.

## Refusal rule (owner's decision)

**A type is refused only for the code it ships.** Today a scriptc class whose own `serialize` writes its JSON is refused
when a declared member cannot be encoded, and a parse is refused when an index signature it never writes holds an
unsupported value, only because that code is built before it is dropped. The owner chose: refuse shipped code only.
Effect: under scriptc such a class builds (its handler owns the wire); plain JS keeps refusing it, as it ships the
structural fallback; the rare overlapping index signature stops refusing parse. The refusal was measured on hand-built
walkers only: the build session confirms with the real resolver what a real build does today (the data-only check may
stop it first) and pins what it finds.

Checked with the real resolver (clone, compact, mutate, parse; both targets):

- a handled class with a promise, function, symbol or binary member, nested ones included, already builds: the member is
  dropped with a warning;
- a handled class whose members are ALL non-data is refused by the JSON and parse families
  (`*-all-members-skipped-root`), on both targets. `refusesAllSkipped` (walker.go) says so before the class arm runs, so
  it asks site 4's question too. Under scriptc this class now builds;
- the `onlyDataTypes` setting, on by default, still stops both with `data-only-types-non-data`: it is about the type,
  not a family refusing code;
- no real type was found whose never-written index signature refuses its parse: a hand-built walker pins it.

Under scriptc such a class also stops warning about members its handler replaces, as that code is not built.

Rejected (owner's decision): keep refusing. Site 4 would keep building the structural body under scriptc only as a
question (its lines, dependencies and findings left out by the dependency rule), the families would join the lost-frame
check through an explicit "question only" frame, and site 3 would keep compiling never-written signatures for their
support answer alone: the build work stays, for a refusal of code nobody ships.

Shipped:

- Encode and decode of a handled class with only non-data members build under scriptc, and run. Plain JS refuses them.
- Parse refuses such a class on both targets, with its own code (`json-restore-all-members-skipped-root`).
- Inside another type: `Money[]` builds; `{id: string; money: Money}` drops `money` with a warning, and
  `string | Money` drops the arm, as before. That rule looks at the type, which holds no data, not at the handler.
- `Map<never, symbol>`: validate builds (it only accepts an empty map), validationErrors refuses. Each family refuses
  only what it cannot build.

## A rule that names no data

`TF.FormattedArray<unknown[], {contains: symbol}>` and `{patternProperties: {'^x': symbol}}` crashed the build. No JSON
value can match them, so the check answers `false` (or `true` for `minContains: 0`), and each call site gets a
`format-invalid-params` error that names the rule. `never` gets no error: it is the way to write that on purpose.
`propertyNames` only takes string types, so it cannot hold one.

This is a second behaviour change: such a type was a crash, and is now a build error that can be downgraded.

## Design

### End state

- **Ask first, then build.** Every site decides what it will write before it builds anything:
  - Site 1: the value key is built on the first bound found (lazy, as part 4's shared lines are); no bound, no parser
    alias. All four callers (validate and errors checks, both nativeDate calls).
  - Site 2: compile every candidate's code first; build the guards only when a candidate transforms. All three merged
    property emitters (clone, compact, mutate).
  - Site 3 (as built: `orderIndexSignatures` drops every signature behind the first catch-all, for all families; an
    arm that does nothing at the end of a loop is left out; an empty loop is not written): sort the signatures by a question that builds nothing (synthetic pattern, has a key pattern or a numeric
    key test, catch-all), using the same rules the key guard uses today. Then compile and build guards for: every
    guarded signature, the first catch-all, and the synthetic pattern arms only when site 3's rule writes them (the
    first catch-all is compiled first, to know whether its code is empty). Same rule in the plain and the typed loop, keeping the typed loop's
    data-only and raw-copy branches.
  - Site 4: one question, "does a scriptc handler with `serialize` own this class's wire", asked in each class arm
    before the structural body is compiled; when yes, the arm returns the handler body alone. The class helpers keep
    taking the structural body for every other path. Rejected: passing the structural build as a function to the
    helpers (a closure per class arm, and the order hides in the helper).
  - Site 5 (as built: the format question asks the format's own emitter on a throwaway context, and a member that is
    not built still gets its errors reported): ask "has any post-constraint" per member first; one member with none makes the group unconstrained, with
    no predicate built and its contradictions still reported.
  - Site 6: split the match question (noop, supported) from building the match; build the parameter and its loop only
    for a real match, the value's loop only for a noop, nothing for an unsupported child.
  - Site 7: one classification per atomic member (no test, array test, `instanceof` test, no test possible) feeds both
    the yes/no question and the builder, so the two cannot drift.
- **Dependencies come from the kept lines.** After `Compile` knows which hoisted lines it keeps, the walker removes
  from its same-family, cross-family and pure fn dependency lists every id whose line was registered and left out.
  Ids with no line stay. The lists keep their order. This is the guard for sites no test shape reaches: the census
  found site 2 only on real types. Rejected: a test-only check (the unit shapes missed site 2 and site 1's real
  frequency); deriving the lists from the tree alone (fixed lists and self-calls have no line).
- **The tree check covers every family and every line.** The lost-frame family list goes: every family's frames are
  checked. A new rule: every hoisted line a walk registers is in its factory. The tests that add families to the list
  lose those lines, and the comments that explain the drops go.

Findings, elided children and read nodes recorded by dropped work are right only because the sites ask first; the
dependency rule does not cover them (Limits).

### Stages (each leaves the tree green)

1. The dependency rule, with its unit test: a walk whose left-out line named a dependency ships no such dependency.
2. Sites 1 and 2 (the real-type dead imports). output-compare shows the removed imports and dependency slots.
3. Site 3, plain and typed loops.
4. Site 4, the seven class arms; the refusal rule pinned.
5. Sites 5, 6 and 7.
6. The tree check: every family in the lost-frame rule, the no-left-out-line rule; fix whatever else it finds in the
   Go suite (each such site gets the same ask-first treatment, in this PR).

## Tests

- **Go, per site** (paired with the existing pins where one exists):
  - date, time, dateTime and nativeDate with no bound: no parser alias and no parser dependency, in validate and
    validationErrors; with a bound, both present.
  - a merged union property with no transforming candidate: no validate lookup and no cross-family dependency, in
    prepare clone, compact and mutate prepare.
  - a record with pattern properties behind a transforming catch-all, and one with two catch-alls: no index key regex line (`new RegExp(`),
    no lost frame, the output loop unchanged in what it writes; plain and typed parse, typed encode.
  - a scriptc class with `serialize` whose members include a named object type and a bigint, in the 7 families,
    plain and typed: the body is the handler call alone, no hoisted line but the handler's, empty dependency lists.
    Plus the refusal rule pinned with the real resolver: with only non-data members, scriptc builds it; plain JS still
    refuses it.
  - an index signature the parse loop never writes, holding an unsupported value, no longer refuses the parse.
  - a rule that names a type that is not data: false, and its error (Go for the report, a JS feature test for the answer).
  - a grouped union with one unconstrained member: no predicate line, its `contains` contradiction still reported.
  - a contains check on a grouped arm whose item needs no check, and one whose item cannot be checked: no loop over
    the parameter.
  - the typed union arms question gives today's answer on every layout the existing tests use, and builds no node.
- **Go suite** (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`) with the tree check over every family and the
  no-left-out-line rule.
- **JS**: `pnpm test`; the scriptc suites (`pnpm miondevx core scriptc-suites`) pass with no pinned count raised, as no
  type or cast changes; the heavy pre-publish e2e lane runs on the PR.
- **output-compare** on the light `run-types` and `rpc-*` rows plus `run-types/scriptc`: the diff is the removed
  imports, dependency slots and hoisted names, and renumbered locals; the PR explains it.

## Docs

None, because no page names the dropped code or says such a class is refused. Re-read the native scriptc guide's
classes row for a sentence the refusal rule would make wrong.

## Fuzzing

None new: the round-trip and generated-code oracles already run over the nasty corpus; this part ships less code, not
new behaviour on values.

## Out of scope

- The tuple `el` local for a slot with no work: dropped by part 1's plan (measurement above agrees).
- A hoisted function taking locals its body never reads, and a grouped union's members each hoisting a shared
  property's check: part 4.
- emitMode `both` printing a body twice (umbrella 8b): not dropped work, part 7.
- The class handler module building its types per registered class: part 7.

## Limits

- The dependency rule covers same-family, cross-family and pure fn dependencies only. A finding, an elided child or a
  read node recorded by a site that still builds and drops would still count; the tree check finds such a site only
  in the Go test shapes, and the census ran on the output-compare corpus only.
- A grouped union where the question says "constrained" but the predicate builds nothing still builds and drops its
  members' predicates (none measured).

## Preconditions

Parts 1 to 4 merged, by the umbrella's order. Site 1 builds on part 4's lazy hoisted lines (part 4 also hoists the
date-time split arrow it builds); no other case needs an earlier part.

## Done when

- The seven sites ask first; the tree check covers every family and fails on any left-out hoisted line, and the Go
  suite passes with it.
- No entry of the output-compare corpus imports a pure fn or another type's function it never calls (the 19 date and
  time entries and 3 merged-union entries of the census are clean).
- The refusal rule is built and pinned, after the real-resolver check.
- Every Go and JS suite passes; the scriptc suites pass with no pinned count raised; the heavy e2e lane is green.
- The PR shows allocations before and after for the scriptc class (6-property class, 7 families) and explains its
  output-compare diff.
- The older todo "Parse compiles only the arms it writes" asks for sites 3 and 4 and the tree check on the parse families: it
  is closed by the same PR.
- The umbrella's part 5 line is ticked and the entries this part took are deleted there.
- The simplify-comments pass ran on every touched source file, committed on its own (no page touched, so no
  simplify-docs pass).
