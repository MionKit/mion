---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-24
---

# Optimise the generated code, part 2: checks and loops that do nothing or run twice

## Size

`complex`: one PR in the Go emitters of the type functions (validate, validation errors, the JSON decoders, parse,
the date and time formats), about 14 small cases plus one new piece of shared state: what a parent has already proved
about the value its child works on. The new state is the abstraction the owner sees in the plan.

Final size: as estimated. What differed: four writes that look like nothing stay (see "Dropped while building"), and
the compiled output cache got a new version number.

Type `chore`: every case keeps behaviour and only removes work.

## Problem

The generated functions test things that are already known and loop where nothing happens. Examples, printed from
the current emitters:

- JSON restore of `[Date, ...Date[]]` tests `Array.isArray(v)` twice, once inside the other:
  `if (Array.isArray(v)) {v[0] = …;if (Array.isArray(v)) {for (let i0 = 1; …) {…}}}`.
- JSON restore of `Date | Date[]` writes `if (typeof v === 'string') {v = typeof v === 'string' ? new Date(v) : v;}`.
- Parse of a tagged union `{kind: 'a', x: number} | {kind: 'b', y: string}` tests "is an object" before the switch,
  then again inside each arm, then reads `el0.kind` and tests it against `'a'`, which the `case 'a'` already matched.
- Parse of a number throws the same error twice: `typeof v !== 'number'`, then `!Number.isFinite(v)`.
- Validate of a `Map<any, any>` loops over every entry and tests constants:
  `for (…) {const rk0 = true;if (!(rk0)) return false;const rv0 = true;if (!(rv0)) return false;}`.
- Validation errors of a `Map<any, any>` loops only to count: `let i0 = 0; for (const entry0 of v.entries()) {i0++;}`.

Who notices: every user, in shipped size and in run time per call. Nobody sees wrong results.

## Context

### How the involved code works today

- The Go resolver builds one node tree per generated function (the move from joined strings to code nodes is done).
  The tree is printed once as JS and once as TypeScript. Every decision is taken on nodes; nothing reads printed code
  back, and that rule stays.
- Each family (validate, validation errors, JSON prepare / restore in mutate, clone and compact forms, parse in clone,
  mutate and compact forms, typed wire bodies for scriptc) is an emitter with one visitor over the kinds. A parent
  compiles each child against an accessor (the code that reads the child's value: `v`, `v.a`, `el0`, `v[i0]`) and
  gets back a code node, then wraps or joins it.
- A JSON decoder may only call a constructor (`new Date`, `BigInt`, `new Set`, …) after a `typeof`,
  `Array.isArray` or regex test on the SAME variable (the MustValidateJson rule in the typefunctions agent doc). A Go
  test and the JS `GC-GUARD` oracle check this on the printed text: the test must appear earlier in the body, spelled
  on the same name.
- Two places today avoid a second guard after the fact: the flat union restore and the tuple restore ask whether the
  child's code is a block `if (<guard>) {…}` whose guard was built from the same pieces as the guard the parent is
  about to write (a "same build" compare of nodes). If yes the parent skips its own guard. This only works when the
  child's guard is the whole child and is spelled exactly like the parent's; a tuple with a head and a rest, or a Date
  converted by a ternary, falls through and keeps both.
- The parse arms of a union are compiled on a fresh local (`let el0 = v`), so a child never learns what the union
  already tested.
- The name "facts" is already taken in the walker (a memo of subtree predicates per node). The new state below needs
  another name.

### What the owner settled (umbrella)

- The output may change in this phase. "The tests, not the output comparison, are the safety net."
  `pnpm miondevx core output-compare` still shows what changed; the PR explains its diff.
- The heavy end-to-end lane (`pre-publish-e2e`) runs on every PR of this feature, plus a baseline.
- The scriptc suites must pass with no pinned count raised for a type or cast change.
- Which file a function or a type lands in does not change; how a pure function id is made does not change.

### How each proof below was taken

A throwaway Go test in the typefunctions package built small types by hand (the way the typed-body tests do: a ref
table of run types, a walker with the family's emitter, `Typed` on or off, the variant options), compiled them, and
printed the hoisted lines and the inner function in JS and TS. To re-check a case: write such a test for the type
named in the case, run it with `go test -run`, and read the print. The test was deleted; nothing was committed.

## The cases

Each case: what is printed today, what to print, what it gains, measured on the printed output.

**A. Tuple restore guards its rest loop twice** (umbrella 5a1, "JSON restore of a tuple with a fixed head and a
rest"). Confirmed in the mutate restore of `[Date, ...Date[]]`. The clone and compact restores already print one guard.
Gain: 24 bytes and one `Array.isArray` per decode of such a tuple. Taken.

**B. A union arm repeats the kind test its parent made** (umbrella 5a1, "the decode union and the tuple restore skip
a second guard only when the child's guard is built from the same pieces"). Today's "same build" compare misses equal
tests written two ways (with and without the TypeScript-only `as unknown` read) and children whose guard is not a
block. New instance found: a Date member of a union restores as
`if (typeof v === 'string') {v = typeof v === 'string' ? new Date(v) : v;}` in the mutate, clone and compact restores.
Gain: 28 bytes and one `typeof` per Date member, more for an array member. Taken; solved by the proven-state design,
which replaces the same-build compare.

**D. `if (true)` for a union member that takes every JSON kind** (umbrella 5b1a, "`jsonKindsGuard` writes
`if (true)`"). Not built: no type reaches it. An `any` or `unknown` member shares every kind with the other members,
which turns on the `[index, value]` form instead.

**E. A Set with nothing to restore assigns the value to itself** (umbrella 5b1b, "a Set with nothing to restore").
`v = Array.isArray(v) ? new Set(v) : v` in the mutate, clone and compact restores of `Set<number>`. Print
`if (Array.isArray(v)) v = new Set(v)`, the form the Set of Dates already uses. Gain: 1 byte and no self-assignment
per decode. Taken for the argument and for locals (the clone and compact restores); a key keeps today's form (see
"Dropped while building").

**F. Parse tests a number twice with one error** (umbrella 5b1b). In the default number mode parse prints
`if (typeof v !== 'number') throw utl.invalid('number',…);if (!Number.isFinite(v)) throw utl.invalid('number',…);`.
`Number.isFinite` is false for every non-number, so the second test alone refuses both, with the same error. Validate
already uses `Number.isFinite` alone. Gain: 73 bytes per number at the root, about 79 under a property, one test per
value, in every parse family (clone, mutate, compact, typed input). The `notNaN` mode keeps both tests (`Number.isNaN`
is false for a string). The `typeof` mode is one test already. The typed wire guards
(`typeof x === 'number' && Number.isFinite(x)` in a union arm test) keep the `typeof`: TypeScript narrows on it and
`Number.isFinite` is no type guard. Taken.

**H. A union arm re-tests what chose it** (umbrella 5b1b, "a tagged union arm tests again what chose it"). Confirmed
in parse clone and mutate: the union tests "plain object" before the switch, then each `case` arm binds `let el0 = v`
and tests `typeof el0 === 'object' && el0 !== null && !Array.isArray(el0)` again. Same in the try arms of an untagged
object union (`let el0 = src0`, where `src0` is an object the union built). Gain: 119 bytes and three tests per arm.
Taken.

**I. Parse reads and tests the tag again** (umbrella 5b1b, "parse reads `el0.kind` again after the switch on it
matched the literal"). Each arm prints `let el1 = el0.kind;if (el1 !== 'a') throw …;` then writes `kind:el1` (clone)
or `el0.kind = el1;` (mutate). The switch matched `'a'` with `===`, so the test is answered: both write the literal.
Gain: about 90 bytes per arm. A tag of `0` keeps its read: `case 0` matches `-0` too. Taken, with H.

**J, K, M. Validate of a Map or Set tests constants, binds each test to a name, and loops when nothing can fail**
(umbrella 5a2 "validate of a Map writes `const rk0 = true;`", 5a2 "validate of a Map binds each check to a name",
7a "validate of a Map or a Set nothing can fail still loops"). A key, value or item of `any` / `unknown` compiles to
the constant `true`, which the emitter treats as a check because it is not empty. Each check is also bound to a
local and tested once. Print `if (!(<check>)) return false;` with no local; skip a constant true; with no check left,
no loop: `Map<any, any>` validate becomes `return (v instanceof Map && v.size >= 0)`. The `size` read throws the same
`TypeError` as `.entries()` on a fake Map (`Object.create(Map.prototype)`), which passes `instanceof`. A `never` key
or item prints `v.size === 0`; a `never` value keeps the loop, as the key's check runs first and may throw. Accepted: a
subclass that overrides `size` or its iterator can answer differently, as the check now asks `size`. `Map<string, number>`: 168 bytes down to 134. K also fits part 3 (a local read once); it rewrites the same
lines as J, so it is here. The newlines these lines are joined with stay for part 3.

**L. Validation errors of a Map or Set with nothing to check loops only to count** (umbrella 5a2). `Map<any, any>` and
`Set<any>` print `else {let i0 = 0; for (const entry0 of v.entries()) {i0++;}}`. The counter only feeds error paths,
and there are none. Print the "not a Map" error alone, with the same `size` read. Gain: 45 bytes and a pass
over the entries. Taken.

**N. Checks no value can pass still loop** (umbrella 7f, "a check no value can pass still loops"). A `contains` or
`propertyNames` check whose child is `never`, refused (a symbol), or a `closed: []` object format compiles to a
constant. Found on main, in more families than the entry names:
- parse (grouped union predicates): `for (const _el4 of x2) {if (!((0 >= 1))) return false;} return true;` (its
  property names check, `for (const _pk0 in x0) {return false;} return true;`, already had the target form);
- validate: `for (…) {if (false) cn0++;}return (cn0 >= 1)`, `for (const _pk0 in o) {if (!(false)) return false;}`, the
  same for `closed: []`;
- validation errors: per item, push an error then pop it (`{nRT(pth,er,'never');}if (er.length === em0) cn0++;else
  er.length = em0;`), only to learn the count stays 0 or a key exists.
Fold the constant at build time: a count over a check that never passes is 0, so `0 >= min` is known; "every item
fails" is "the collection is empty": `.length === 0` for an array, `.size === 0` for a Set or Map, one `for…in` that
returns at once for an object (no allocation, unlike `Object.keys`). A `contains` every item passes counts them all:
`v.length >= min`. Parse keeps `if (0 < 1) throw …;`: TypeScript refuses the `return v` after a throw with no test. The errors lane writes the min-count error
without the loop, and the property-names error from the emptiness test. Gain: rare types (JSON Schema
`contains: false`, `propertyNames: false`, closed empty objects), so mostly bytes; an array or Set check goes from a
loop to one read. Taken.

**Q. Validation errors count an object's keys twice** (umbrella 8a, "the hoisted key counter loops over a name it never
reads"). Reshaped: the loop needs a name (`for…in` has no form without one, and `Object.keys(o).length` allocates an
array), so that half is rejected. What the measure found instead: with both `minProperties` and `maxProperties`, the
errors lane calls the hoisted counter twice, `if (cntObj0(v) < 1) …;if (cntObj0(v) > 3) …`, two sweeps of the keys per
value (three with `closed`). Bind the count once to a local before the two tests. Validate already counts inside the
one sweep. Gain: one full key sweep per value with both bounds. Taken.

**S. validate's noop check of a bare `true` body** (umbrella 5a1, "validate `Finalize` takes a bare constant `true`
body as a noop"). Confirmed: only a hand-built walker whose root is an optional `any` property reaches it; real roots
are never properties. No output change: an emitter test that never fires. Remove the case and its pin. Taken (fits
part 2 only loosely: a test already answered, in the emitter rather than in the output).

**R. A date or time with both bounds computes its value twice** (found by part 4's planner, not on the umbrella
list). Each bound of the `date`, `time` and `dateTime` formats compares a fresh value key, so `min` plus `max` calls
the date parser twice: `(dateMs(v,"ISO") >= 1577836800000) && (dateMs(v,"ISO") <= 1893456000000)` in validate and in
validation errors. For `dateTime` each key is a closure that searches for the split char and parses both halves, so
both bounds cost two searches, four substrings and four parser calls, beside the format check's own search. Confirmed
on main for `date` and `dateTime`, both families. Compute the key once per value: validation errors binds it to a
local before the bound tests (and reuses the split it already found); validate, an expression, calls one hoisted
function that computes the key once and returns every bound test joined. Gain per value with both bounds: one parser
call for `date` and `time`, one search, two substrings and two parser calls for `dateTime`, and about 100 bytes of
`dateTime` code. Taken. Seam with part 4: part 4 hoists the per-call `dateTime` key closure; whichever lands second
keeps the one key computation per value.

### Dropped while building: a write that looks like nothing

A key written back to itself does something the owner's rule (same behaviour) keeps:

- **Parse mutate writes back a value it only checked** (`v.a = el1;`). An inherited key becomes an own one: a value
  whose prototype holds `a` comes back with own keys `["a"]`, and `[]` without the write. A getter on the prototype with
  no setter throws a `TypeError`, and passes without the write.
- **C. The mutate restore of a required `any` key with an inherited name** (umbrella 5b1a),
  `v.constructor = (<own-key test> ? v.constructor : undefined);`. On a frozen object the write throws, and
  `if (!(<own-key test>)) v.constructor = undefined;` does not.
- **E for a key of the mutate restore**, `v.s = Array.isArray(v.s) ? new Set(v.s) : v.s`. The write brings a missing key
  back as `undefined`; `behaviour-compare` found it.
- **I in mutate**: the store of the tag stays, for the same inherited key. It writes the literal: `el0.kind = 'a';`.

## Blockers

**1. A child must learn what its parent proved, without the parent reading the child's code.** Today the parent
inspects the child's finished node (the same-build compare). That fails for children whose test is not the whole
child, and it reads code back. Solution: the proven-state design below (top-down). Rejected: a richer bottom-up compare
(strip a matching guard out of any child shape): every child shape needs its own stripping, and it is still reading
code back.

**2. The security check reads the guard by name.** The Go MustValidateJson test and the JS `GC-GUARD` oracle accept a
constructor call only after a test spelled on the same name. Parse arms bind locals (`let el0 = v`), so a proof on
`v` carried to `el0` would drop `typeof el0 === 'string'` before `new Date(el0)`, and both checks would fail. Solution:
a proof crosses a local binding, but only parse binds such locals, and parse's constructors (`new Date`, `BigInt`, …)
never ask what is proved. The restores, whose constructors do ask, always test the very same name (cases A, B and E). Rejected: teach the
oracles to follow aliases. They are text checks on purpose, and the security net gets weaker.

**3. A proof must not leak.** A proof holds only while the value is not reassigned. The `[index, value]` union form
reassigns its value (`v.a = v.a[1]`) before compiling the member; a rebuilt clone ends with `v = r0`. Solution: a proof
is set around the child compiles it covers and put back after, never past a write to the value. A
parent that reassigns before compiling a child sets no proof for it. A hoisted child function takes its value as a
parameter, spelled the same as the outer value, so a child compiled as an expression sees no proof at all. Proofs are not part of any memo:
the walker memoizes only kind sets and wire models, not compiled code; the build session re-checks this.

**4. TypeScript narrowing.** Dropping a test can remove a narrowing the typed print relies on. Parse values are `any`
or already their wire type, so F and H need none there; the typed wire arm tests keep their `typeof` (F). The typed
suites and the scriptc suites prove it; a site that fails typecheck keeps its test, noted in the PR.

**5. The tree check test reads guards.** A test hook checks every same-build guard read against the print. With the
compare gone, the hook, the node's guard field and the block constructor that records it go too, unless something
else reads them (on main only the compare does). A removed thing leaves no trace. The tree check also reports a compiled
child that is never printed, which constant folding does on purpose, so the emitter declares it (`dropFrame`).

Checked and not blocking: website pages show no output these cases change (one validate example of a plain object
stays the same); the numberMode variants are separate renders (F touches only the default mode). The disk cache keys its
entries by the resolver build, not by their text, so `FormatVersion` moved to 36, as its own rule asks.

## Design

### End state

- **Proven state.** The walker holds one scoped proof: for an accessor, what the parent has proved about the value it
  reads. One is enough, as a child asks only about its own value. Two kinds of proof are enough: "its JSON kind is one of these" (the existing JSON kind set: string,
  number, boolean, null, array, object; a "plain object" proof is the object kind) and "its tag key equals this
  literal". A parent sets a proof around the child compiles it guards and puts the outer one back after. Lookups compare the steps of
  accessors, never printed text: a pair's unwrapped value prints like the pair and is another value. Name it apart from the walker's existing facts
  memo.
- **Who proves.** The tuple restore (its array guard, written before its children compile; it then always wraps once),
  the flat union restore and decode (each arm's kind test, and each kind of a key its members share), the parse union
  (the plain-object guard, the tag `switch` per `case`, the built object of a try arm, the kind test of an atomic arm).
  A binding of a local to a read carries the read's proof to the local (parse only, Blocker 2).
- **Who asks.** Every emitter that writes a kind test before acting: the array, Set and Map restores, the Date and
  other text restores (the ternary becomes a plain conversion), the object, array and string parses, and the number
  parse in its `typeof` and `notNaN` modes. The object parse takes the tag's literal from the proof, to write it (case I).
- **Constant folding.** A count over a check that is constantly false is 0; "every item fails" becomes an emptiness
  test (case N).
- The same-build guard compare, its test hook and the node guard fact go (Blocker 5).
- The per-case changes F, J/K/M, L, Q, R and S are local to their emitter and need no proof. E also drops its test when
  the parent made it.

### Rejected options

- Fold the repeated tests in a pass over the finished tree: reads code back, breaks the rule that every decision is
  taken on nodes.
- One proof per guard text: two spellings of one test (with and without the TypeScript-only read) would not match,
  the very miss of case B.
- Teaching the security oracles to follow local aliases (Blocker 2).
- For Q, a sweep that returns count and closedness together: it returns two values, so it allocates per call.
- For N, `Object.keys(o).length === 0`: allocates an array; one `for…in` that returns at once does not.

### Stages, each leaving the tree green

1. The local cases with no shared state: F, E, J/K/M, L, Q, R, S.
2. Constant folding of counts: N.
3. The proven state, then its users one family at a time: tuple and union restores (A, B), then the parse union (H,
   I). Remove the same-build compare, its hook and the guard fact last.
4. Output-compare run, the diff explained per case in the PR, with size and speed before and after on the types it
   changes.

## Tests

- Go, typefunctions: one typed-body row per case (the JS and TS print of a small type, as the typed-body tests do),
  showing the new output. Existing pins that show the old output are updated in the case's commit, never weakened.
- Go, proven state: a proof does not leak to a sibling (a union with a Date member and an array member drops only the
  guard its own arm proved); the `[index, value]` union form keeps its member's guard; a hoisted child keeps its test; a
  constructor's guard on a bound local stays (Blocker 2).
- Go: the MustValidateJson test passes unchanged in what it asserts. The tree check no longer reads guards, and accepts a
  child its parent declares folded (Blocker 5).
- Go, formats: the format error-key match test passes unchanged (R keeps every bound's own error key).
- JS, run-types: the date, time and dateTime format tests with `min` and `max` still refuse each bound with its own
  error; parse of `'x'`, `NaN`, `Infinity` as a number gives the same error as before;
  tagged and untagged union parse still refuses a wrong tag, a non-object, an array; the existing features and suites
  pass. The `GC-GUARD` oracle runs over the nasty corpus in `pnpm test` and in the `secgen` fuzz lane.
- The scriptc suites run (`pnpm miondevx core scriptc-suites`, with `--fixed-tuples`), no pinned count raised for a
  type or cast change.
- The `pre-publish-e2e` label is set when the PR opens.
- The marker API is not touched, so no `getRunTypeId` pair is needed.

## Docs

Docs: none, because no page shows output these cases change (checked: the one generated validate example on the
configuration page is a plain object, unchanged).

## Fuzzing

None new: the existing generated-code oracles (`GC-GUARD` above all) and the `secgen` lane already compare every
decoder body against the guard rule, which is the contract this part can break.

## Preconditions

- Part 1 (names first) merged, by the umbrella's order. No case here needs its work.
- The restore fix PR merged: the clone and compact restores read a required `any` key with an inherited name
  (`constructor`) through the own-key test, as the mutate restore does.

## Out of scope

- A typed tagged union that reads the index into a local then tests the tuple slot per arm (umbrella 5b1b, "a typed
  tagged union reads `uw0[0]` into `idx0`"): a local read once, part 3. Note for it: TypeScript narrows the wire on
  `uw0[0] === 1`, not on a test of the local, so testing `idx0` would lose the narrowing.
- The newlines the validate Map and Set bodies are joined with (`…return false;\n}`): bytes, part 3.
- A Set or Map whose items copy to a constant, and the array map with an unread parameter (umbrella 7d1): part 3.
- The contains predicate that builds a loop and drops it (umbrella 5b1b): part 5.
- Each member of a grouped union hoisting its own copy of a shared check (umbrella 7f): part 4.
- The class handler module, its `handler?.deserialize` on a required handler included: part 7.
- The wrong clone and compact read of an inherited-name key: the restore fix PR (Preconditions).

## Limits

- The JS twin of a scriptc decoder keeps its `try … catch (TypeError)` around a conversion that cannot throw in plain
  JS: about 78 bytes in the `.code` string of each typed decoder. Kept on purpose: only scriptc builds have typed
  decoders, scriptc runs the TypeScript print where the checked cast does throw, and dropping the `try` from the JS
  print alone needs a TypeScript-only statement node.
- A constructor's guard on a local bound from an already-tested value stays (Blocker 2): one test per such conversion.
- A proof does not cross into a hoisted child function or a dependency's own factory: their tests stay.

## Done when

- Every taken case above prints its new form, each with its Go row.
- `pnpm miondevx core behaviour-compare` answers `SAME`.
- The same-build guard compare, its hook and the node guard fact are gone.
- Every Go and JS suite passes, the `GC-GUARD` oracle and the MustValidateJson test included; the scriptc suites pass
  with no pinned count raised; the `pre-publish-e2e` lane is green.
- The PR shows size and speed before and after on the types it changes, and explains its output diff per case.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
