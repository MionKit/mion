---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-21
---

# Generated code as nodes, part 5b1b: accessor values in clone, parse and typed wire; the transition goes

## Size

`complex` in the header (the largest one-PR size), but past it by the balance rule (O1): about three `complex` PRs of
work, kept as one PR by the owner's choice (C37). One area (`cachegen/typefunctions`), but it:

- converts JSON clone prepare and restore and unknown keys (about 3,100 lines over five family files plus two shared
  helper files, about 175 places that spell an accessor) and the last context functions whose params come from
  text: every `CtxFnParams` caller moves to values, and `CtxFnParams` goes;
- converts the three parse files (about 2,500 lines, about 260 places that spell an accessor, about 60 throw sites in
  parse plus 9 in the flat union files) and changes the throw builders (the parse error API every later part prints
  paths through) to take values; the `#before:` text marker becomes a value;
- converts the typed wire walks (about 1,650 lines over three files, about 55 local allocations, about 52 throw
  sites, about 150 places that spell an accessor), their expression becoming a node where it spells a value;
- deletes every transition piece 5b1a built (raw values, the context's text mirror, the twin check,
  the remaining string forms).

It can stay one PR because every family stage follows 5b1a's recipe, each commit green with the same output, and the
deletions come last. Output stays byte for byte the same.

Final: `complex`, past it as planned.

## Status

Part 5b1b of the `feature-generated-code-ast` umbrella, phase B; the second and last 5b1 PR (C25, C37). The value
design, the transition pieces (raw value, text mirror, twin check, spelling check) and the rules are
written once in [part 5b1a](part-5b1a-accessor-values-walker-validate-json.md):
read its "The value design" and "Blockers"
first.

Waits for: 5b1a (and everything it waits for). Phase B order (C37): 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e.
Must not run beside 5b1a, 5c1, 5b2, 5a2, 5c2 (same walker, emitter and node files).

## Todo check

Checked against main at e9c74a8 (only a comments commit and a docs commit since 5b1a). Same scope, size, order and
decisions. What differs from the text below:

- `#before:` has two writers, not one: the tagged union decode and the merged prop decode (`union_flat.go`, the second
  came with the C28 fix). Both take the read-before-unwrap value.
- `throwInvalidAt` has 105 calls: parse 41, parse unions 11, parse union group 2, typed wire 41, typed wire unions 8,
  typed compact 1, flat unions 1.
- `propertyAccessor` also spells the objects the code builds (`r0.a = …`, `_r.a = …`), not only reads. They become
  values too, so nothing takes its place.
- The parse path pass writes its result as one text leaf (`'$.arr['+i0+']'`) that spells locals on purpose: the
  spelling check skips that leaf only, and still checks the tree from before the pass. 5b2 removes the skip.
- The parse families cannot join `lostFrameFamilies`: they drop compiled code in two places
  ([the todo](../../todos/parse-compile-only-written-arms.md)), and dropping it earlier renumbers locals, so the output
  changes.
- Memory is measured here too (the coordinator's request), with 5b1a's method.

## Problem

After 5b1a, the walker, the context, the validate, JSON keyed, compact, format transform and flat union families and
the formats hold accessor values. Three groups still build accessors as strings, and the transition pieces that let
them do so are still alive.

**The clone families hoist context functions themselves:** they build a body, then ask the walker for params from an
accessor string (`ctx.CtxFnParams(accessor)`, five callers) and hand both to `CreateFnInContext`. That is the text
scan of 5b1a's problem, and the C26 bug's other door: a quoted key that spells an allocated local in the clone
accessor is passed as a param. These families also build every accessor as a string (element locals, index
signature reads, tuple items, merged union candidates). Example, prepare clone of `{m: Map<string, {a: Date}>}`: the
entry loop's value `me0[1]` is hoisted into a context function; today its params come from scanning `me0[1]`; after
this part they come from the value (`me0` local, reads `[me0]`): same `ctxFn0(v,me0)`.

**Parse throws at the failing value with its path.** Today every throw builder takes the accessor as a string and
writes a placeholder (`\x00path:v.arr[i0]\x00`) that the parse path pass (until 5b2) resolves after the walk by
reading the finished text back with regexes. One case is worse than text: a read before an in-place unwrap is spelled
by gluing a marker into the accessor string (`v#before:dec0`), and the builder cuts the string at the marker to
recover the value for `utl.kindOf`. 5b2 wants every throw to hold a value it can walk to its root; that needs the
builders to take values first. Example, parse of a flat union arm decode today:

```text
const dec0 = v[0]; v = v[1]; … else {throw utl.invalid('union',\x00path:v#before:dec0\x00,utl.kindOf(v));}
```

After this part the throw is built from a read-before-unwrap value (base `v`, unwrap tagged by `dec0`); it prints the
same placeholder text, marker included, until 5b2 replaces the placeholder with a path.

**The typed wire walks** (typed parse and typed restore, shared by the parse, JSON restore and compact restore
families under `typedInput` / typed decode) take the accessor as a string (`v`), build every member, element and slot
read as text, return a pair (prologue statements, expression text), and call the throw builders and index helpers
through their string forms. Their temporary locals reach the walker as raw values. Until they convert, the transition
pieces cannot go, and 5a2 would read binding uses (`const el0 = v[i0];` kept only when the child reads `el0`) off a
tree that still holds text. Example, typed parse of `string[]` today: `for (let i0 = 0; …) {const el0 = v[i0]; if
(typeof el0 !== 'string') throw …; r0.push(el0);}` with `v[i0]`, `el0` and the throw's `\x00path:el0\x00` all text.
After this part each is a value leaf (`el0` a local bound to `v[i0]`), printed the same.

## Context

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`. Facts measured on main at `3e82a00`; re-count after parts
3, 4, 5a1, 5c1 and 5b1a.

### How the clone and unknown keys families work today (parts 3c1, 3c2, 3f change the form of bodies only)

- **The clone primitive** (`safeChildCode`, in the prepare clone file): sets the child accessor, compiles the child,
  returns the accessor itself for a noop child, hoists a statement-shaped child into a context function with
  `CtxFnParams(accessor)`, else returns the child's expression. Callers: prepare clone (11), remove unknown keys (3),
  the compact encode (1; converted in 5b1a, it passes the value's text).
- **The compact families call the clone functions** at 14 places, each handing over `v.Text()`: 8 in
  `json_compact.go` (index signature, tuple, union, literal, array, object, member and child encodes) and 6 in
  `json_compact_restore.go` (iterable, tuple, union, array, object restores, the child read).
- **Prepare clone hoists** (`json_prepare_clone.go`): the primitive's hoist plus four more (merged union object
  builder, union dispatch arms, tagged pair builder, candidate dispatch), each `CtxFnParams` + `CreateFnInContext`
  with a string body. Fixed names inside bodies (`_o`, `_r`) are not accessors.
- **Prepare clone accessors:** element locals (`el`, `e`, `x`), index signature reads through the shared
  `indexRead` (`v[k0]` with the TS-only `` as `${number}` `` key view and `!`), raw key copies (`rawKeyCopy`, TS-only
  view of the object), tuple items through the tuple model (`model.Item`, takes a value since 5b1a), merged member
  reads, the typed union prepare's `!` / cast on the input (its `TsText(v)` check is 5a2's).
- **Restore clone** (`json_restore_clone.go`): temp locals set as child accessors (`tmpVar`, `elemVar`), tuple
  positions through the tuple model, dependency calls; two arms call the JSON keyed restore emitter (converted in
  5b1a).
- **Unknown keys** (`remove_unknown_keys.go`, `unknownkeys_errors.go`, `unknownkeys_shared.go`): the clone primitive,
  index signature reads, tuple items, one direct `wrapAsCtxFn` (uses the walker's current value since 5b1a), the key
  count and the sibling skips (`emitCountKeys`, `siblingNamedSkipCode`, `siblingPatternSkipCode`: values since 5b1a).
- **Shared helpers reached first here:** `indexRead`, `rawKeyCopy`, `indexKey` (`kinds.go`), the tuple model's
  `RestSlice` (`wire_model.go`), the clone primitive. Parse and the typed wire walks also call `indexRead`.

### How parse builds accessors and throws today (parts 3e1, 3e2 change the form of bodies only)

- **Throw builders:** `pathPlaceholder`, `invalidAt`, `throwInvalidAt`, the dependency call path wrapper
  (`wrapDepCallPath`, called by the walker's dispatch for parse dependency calls; reads the context's accessor), all
  in `parse_path.go`; `throwBadKeyAt` (`parse.go`); `unionDecodeThrow`, `unionIndexThrow` (`union_flat.go`). The
  marker: `beforeUnwrap = "#before:"`, written by one site (the flat union tagged decode), cut by `invalidAt` (for
  the `kindOf` argument) and by the parse path pass (`pathExpr`, 5b2's).
- **Throw call sites:** parse about 45, parse unions about 13, parse union group 2, flat union files 9 (converted to
  values in 5b1a, throws given text), typed wire files about 52.
- **Parse accessors:** properties (member builder), index signatures and pattern properties (`for (const k0 in v)`,
  `v[k0]`), tuple slots via the tuple model's index, Map and Set entries, the propertyNames key check, the format
  check (`parseFormatCheck`, passes a raw value to the format since 5b1a), the validate-backed match
  (`parseValidateMatchExpr`), dependency calls (`?.fn(…) ?? true` validate probes).
- **Parse unions** (`parse_union.go`): member probe locals (`u0`, probe results), keyed object parse into a local
  (accessor swap, through `atText` since 5b1a), the union key assertion (validate union keys,
  converted in 5b1a).
- **Parse union group** (`parse_union_group.go`): its own locals, three accessor swaps (through `atText`
  since 5b1a), `containsLoop` (validate's, reads the context's value), and the one explicit-parameter hoist: a
  context function with parameter `x0: any` called with its target.
- **Last string-form callers** (C16): after the clone stages, the parse files are the last callers of the child
  setter's string form; the typed wire walks still call the string forms of the throw builders and the index
  signature read, and wrap text in a raw value for the inherited-name read.

### How the typed wire walks work today (parts 3e3 and 3c2 change the pair's prologue to a node)

- **Entry points** take `(rt, ctx, v string)`: the parse visitor returns `(prologue, expr, ok)`, the restore visitor
  returns code. Builders for objects, classes, arrays, Sets, Maps, tuples (with optional and rest slots), index
  signature loops, unions (`typed_wire_union.go`: flat layouts, merged record views, bare and tagged arms) and the
  compact object build (`typed_wire_compact.go`).
- **Locals:** about 55 `NextLocalVar` calls: result objects (`r`), elements (`el`), keys (`k`), counters (`i`), wire
  reads (`w`, `uw`), loose fallback temporaries (`u`, through the walker's `looseFrame`, which takes a raw value since
  5b1a), class instances, union arm results. Typed locals are recorded with `setLocalVarType` for ctx fn params.
- **The expression** is one of: a local name, the accessor it was given, `undefined`, a constructor call on the
  accessor (`BigInt(v)`, `new URL(v)`), a class handler call on a local, a loose fallback local, or a context
  function call. Callers bind it, compare it to the accessor (`expr == accessor`, 5a1's), or test it as text
  (`isSimpleIdentifier`, `plainPath`, `strings.Contains(…, elVar)`: 5a2's).
- **Merged record views** (`withMergedView`, `requiredReadAccessor`): a walker map keyed by the local's name marks a
  merged wire record, so member reads add a TS-only `!`.
- **Still-string helpers it calls** (left for the typed wire stage by the earlier stages): throw builders, the index
  signature read (`indexRead`, and its wire twin `wireIndexRead`), the string `looseFrame` temporary.
- **Transition pieces in place** before the typed wire stage: the raw kind (and `isAllocatedLocal`, its only user),
  the context's text mirror and its last readers (these files), the twin check (test-only), the
  string forms above. `identifiersIn` has two callers: the raw kind and the parse path pass (`parse_path.go`, 5b2's).

### Decisions that bind this part

Those listed in 5b1a. Plus:

- C16: a string form is deleted by the stage that removes its last caller: here `CtxFnParams` (its only
  caller is in prepare clone), then the parse-only string forms, then every remaining one.
- C15 gives error paths to 5b2: this part changes no path text (the placeholder stays). C25 puts the throw builders
  and the marker in this part.
- C6 (phase A: the pair is a prologue node plus expression text) is the form the typed wire stage starts from; phase
  B may change it. C11 / C15: the facts read off the expression (`plainPath`, `isSimpleIdentifier`, binding uses,
  trailing `!`) are 5a2's; identity compares are 5a1's.
- C26: the quoted-key fix's tests stay green.
- C31, where `identifiersIn` and the scan end: `identifiersIn` cannot go here, since the parse path pass still calls
  it for the reads of each dynamic path piece and the pass is 5b2's; it moves next to that caller (`parse_path.go`)
  and 5b2 deletes it with the pass. Rejected: rewriting the pass's reads here (that is 5b2's binding and path work).
  The parameter scan lives in the raw kind since 5b1a and `CtxFnParams` goes in stage 4 with its last caller, so
  deleting the raw kind in stage 15 removes the scan's last production use.
- C37: the owner's choice, two 5b1 PRs; this one holds the clone, unknown keys, parse and typed wire stages and the
  end of the transition.

## Blockers

Clone and unknown keys:

1. **`CtxFnParams` is the scan.** Solution: each hoist site passes the accessor value to the value-param hoist 5b1a
   built (params = argument values, then the value's reads); `CtxFnParams` loses its last caller and goes, with no
   wrapper left. The explicit-parameter hoist (parse union group) is not
   theirs; it stays for the parse stages.
2. **Hoists against `v` with a body that spells other locals** (the four non-primitive hoists pass `CtxFnParams(v)`
   for bodies built over `v`). Today the scan of `v` adds no local, so params are the arguments only; the value `v`
   (an argument value or the frame's current value) gives the same. Re-check each: the accessor passed today must be
   the same value the body was built against; the twin check (5b1a) confirms over the full Go suite.
3. **Hoisted bodies are builder text** in three of the five sites (string builders, joined arms). 5c1 made hoist
   bodies listed children; if a body here is still one text node, its spellings are not leaves. Solution: the body is
   built as a node whose pieces list the values (the spelling check rows for these families prove it).
4. **Shared index helpers spell TS-only views.** `indexRead` returns `obj[k0 as …]!`: index by a view of a local,
   then a TS-only `!` view; `rawKeyCopy` wraps the object in a TS-only cast view. Solution: value forms built from
   the view and index helpers; string forms
   stay for parse and typed wire until their stages, then go (stages 11 and 15).
5. **The compact families' calls into the clone functions** (14, see above). Each clone function that starts to
   take a value converts its compact call too (5b1a's families, after its PR: allowed).

Parse:

6. **The placeholder must print exactly today's text** (the parse path pass reads it until 5b2). Solution: a throw
   builder given a value writes the same pieces as today with the value as a listed leaf inside the placeholder and
   in `kindOf(…)`. For a read-before-unwrap value the placeholder writes base, the marker text, then the unwrap's tag
   local, and `kindOf` gets the base: the same bytes, no string cut. The marker constant stays only for the parse
   path pass (5b2 deletes it with the pass).
7. **The flat union files are 5b1a's.** Their nine throw sites are converted here (after 5b1a, so allowed): they
   pass values; the tagged decode site passes the read-before-unwrap value built from 5b1a's unwrap.
8. **Typed wire throws** keep the string forms until the typed wire stage: one-line wrappers that wrap their input in
   a raw value (C2), deleted in stage 15.
9. **The explicit-parameter hoist.** Its parameter is a new local value (element kind, bound to the target value, its
   TS-only `: any` annotation kept as today) and its argument is the target value; the hoist API from 5b1a takes both
   as values. Same text: `const ctxFn0 = function(x0: any){…}` / `ctxFn0(<target>)`.
10. **The dependency call path wrapper reads the context.** Solution: it takes the current value from the context's
    value field (5b1a), not the text mirror; the walker's dispatch call does not change.
11. **The `?.fn(…) ?? true` probes and the validate-backed match** spell the accessor inside a text call. Solution:
    built as nodes listing the value (the spelling check rows for parse prove no text spelling is left).

Typed wire and the end of the transition:

12. **The expression is text.** If it stays text while it spells `el0` or the accessor, the spelling check fails and
    5a2's tree answer is wrong. Solution: the pair's expression becomes a node: a value leaf when it is a local or the
    given accessor, a node listing the value when it is a call or constructor over it, plain text only for
    `undefined`. Text compares and checks that 5a1 / 5a2 own keep reading its print until their parts. Rejected:
    leaving it to 5a2 (5b2 walks hoisted bodies before 5a2).
13. **Merged views keyed by name.** Solution: the map keys by the local value, not its printed name (same answers:
    one value per local). Rejected: a flag on every value (a fact only this walk needs).
14. **Deleting the mirror** needs every context accessor reader converted. Re-check: after the typed wire stages,
    find references of the mirror field: none outside the setter; then it goes, and the context holds only the value.
15. **Deleting the raw kind** needs every value producer converted. Solution: run the spelling check and the twin
    check over the full Go suite with every family row on, then delete the raw constructor, `isAllocatedLocal`, the
    twin check and every string form; the build proves nothing calls them.
16. **The loose fallback.** `looseFrame` and the typed loose fallback point the accessor at a temporary `u0`: they
    take the local value (element kind, bound to the accessor it stands in for). The temporary's param type stays
    today's (`setLocalVarType`).

None other found. Checked: no marker API change; no kind switch changes (the typed visitors keep their switches);
disk caches hold rendered text only; no docs page names accessors or context functions; the parse path pass sees the
same text; scriptc typed output unchanged (the comparison tool covers `ts` mode and scriptc).

## Design

### End state of 5b1 (after this part)

- Every family builds each accessor with the value helpers and spells it only as a leaf; the spelling check covers
  every family and passes (the guarantee 5a2 relies on).
- Context functions take params from values everywhere; no text scan feeds a param.
- **Clone:** the clone primitive takes a value, sets it as the child accessor, returns the value itself for a noop
  child (as a leaf, so the caller lists it), and hoists through the value-param hoist. Every prepare clone hoist
  builds its body as a node listing its values and hoists against a value. `CtxFnParams` is gone.
- **Clone and unknown keys accessors:** prepare clone, restore clone and unknown keys build every accessor with the
  helpers (element and temp locals, index signature reads, raw key copies, tuple items, merged member reads, the typed
  union prepare's views) and list each value where they spell it. `indexRead`, `rawKeyCopy` and `indexKey` have value
  forms.
- **Throws:** every throw builder takes values: the expected label and the failing value (or a read-before-unwrap
  value); the path wrapper takes the context's value. They print today's placeholder and `kindOf` text, values as
  leaves.
- **The read-before-unwrap value** exists (5b1a's table): built from an unwrap value and its tag local; prints the
  base; in a placeholder prints base, marker, tag. `invalidAt` no longer cuts a string.
- **Parse:** parse, parse unions and the parse union group build every accessor with the helpers and list each value
  where they spell it: properties, index signature and pattern keys, tuple slots, Map and Set entries, probe and union
  locals, format and match checks, dependency calls, the explicit hoist.
- **Typed wire:** the walks take values at their entry points and in every builder; locals are values; throw, index
  and tuple helpers are called in value form; merged views are keyed by value; the loose fallback uses a local value;
  the pair's expression is a node where it spells a value.
- **The emit context holds only the value;** no raw value, no twin check, no string form of the setter, the
  throw builders, the index helpers, the rest slice, the loose frame, and parse's format call takes no raw value.
- `identifiersIn` remains only beside the parse path pass (5b2 deletes it); the param type prefix rule remains (5b2).

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: re-count the sites per file (throw sites included); re-check what 5b1a left as
   wrappers, the marker's writers and readers; list every transition piece and string form still alive
   and its callers. Fold differences into this todo.

Clone and unknown keys:

2. **Shared helpers** (`indexRead`, `rawKeyCopy`, `indexKey`, `RestSlice`) get value forms.
3. **The clone primitive** takes values; its callers in these families and the compact encode pass values.
4. **Prepare clone** converts, with the 8 compact encode calls: the four other hoists against values; `CtxFnParams`
   goes.
5. **Restore clone** converts, with the 6 compact restore calls.
6. **Unknown keys** (remove, errors, shared) convert.

Parse:

7. **Throw builders take values;** string forms become wrappers for typed wire; the flat union sites convert; the
   read-before-unwrap value replaces the marker glue at its one writer.
8. **parse** converts.
9. **parse unions** convert.
10. **parse union group** converts, the explicit hoist included.
11. **Delete** the string forms whose last caller went: the child setter's string form, the format call's raw
    value from parse.

Typed wire and the end of the transition:

12. **Typed wire walks take values:** entry points, object, class, array, Set, Map, tuple, index signature and union
    builders, compact build; locals as values; throw, index and tuple helpers called in value form; merged views
    keyed by value; the loose fallback with a local value.
13. **The expression is a node** where it spells a value.
14. **Spelling check total:** every family row on, the three 5b1a left off included (`restoreFromJsonMutate`,
    `compactForJson`, `compactFromJson`: their trees held the text of the union throws and the clone helpers); twin
    check over the full Go suite, last run.
15. **Delete** the raw kind, `isAllocatedLocal`, the mirror, the twin check and every remaining string
    form (throw builders, index signature read, rest slice, loose frame, `propertyAccessor`,
    `accessorOf`, which gives a text its value); `identityExpr` and `isIdentityOf` take the value, and `Node.Spells`
    compares values, not their text; move `identifiersIn` beside the parse path pass.

16. **Proof:** comparison tool after the final rebase.

### Sites (main at `3e82a00`; re-count after parts 3, 4, 5a1, 5c1 and 5b1a)

Clone and unknown keys:

| Where | Child accessor sets | Context accessor reads | Member builds | Local allocations (some accessor locals) | Hoists | Spellings (about) |
| --- | --- | --- | --- | --- | --- | --- |
| prepare clone | 1 (in the primitive) | 2 | 5 | 10 | 5 (`CtxFnParams` + `CreateFnInContext`) | 40 |
| restore clone | 3 | 3 | 5 | 18 | 0 | 75 |
| remove unknown keys | 0 | 3 | 1 | 6 | 1 (`wrapAsCtxFn`) | 20 |
| unknown keys errors / shared | 0 | 1 / 2 | 0 | 3 / 0 | 0 | 8 |
| shared helpers (`kinds.go`, `wire_model.go`) | | | | 1 | | 30 |

Clone primitive callers: 15 (prepare clone 11, remove unknown keys 3, compact encode 1). Compact calls into the
clone functions: `json_compact.go` 8, `json_compact_restore.go` 6.

Parse:

| Where | Context accessor reads (swaps) | Member builds | Local allocations (some accessor locals) | Throw sites | Hoists | Spellings (about) |
| --- | --- | --- | --- | --- | --- | --- |
| parse | 12 | 3 | 21 | 45 | 0 | 200 |
| parse unions | 6 (2) | 3 | 12 | 13 | 0 | 30 |
| parse union group | 9 (3) | 1 | 19 | 2 | 1 explicit | 30 |
| flat union files (5b1a's) | | | | 9 (1 with the marker) | | |
| throw builders | | | | 7 definitions | | |

Typed wire:

| Where | Context accessor reads | Member builds | Local allocations | Throw sites | Spellings (about) |
| --- | --- | --- | --- | --- | --- |
| `typed_wire.go` | 12 | 4 | 42 | 40 | 135 |
| `typed_wire_compact.go` | 0 | 1 | 2 | 2 | 10 |
| `typed_wire_union.go` | 0 | 0 | 13 | 10 | 10 (plus wire and record locals) |

## Tests

- Go unit tests per family, existing expectations unchanged: prepare clone ctx fn tests, literal tests, restore clone
  tests, unknown keys tests; parse array, atomic, object, recursive, strategies, unions and parse path tests (the
  placeholder and resolved paths are the same text); typed wire, typed union, compact wire, JSON restore clone typed,
  parse typed.
- New clone pins (`TestAccessorWalks_SpellTheirReads`, as every pin below): a Map entry hoist (`ctxFn0(v,e0)`), a
  numeric-keyed record clone (the `as \`${number}\`` key view and `!`), a tuple item after a rest.
- New parse pins: a flat union tagged decode that fails after the unwrap (`'$.u'` path, `kindOf` on the unwrapped
  value), a nested member unwrap (`sub0`), a propertyNames key failure (`throwBadKeyAt`), a dependency call path
  wrapper under a loop (`$.arr[` + `i0` + `]`), the explicit hoist's `x0: any` in typed output.
- New typed wire pins (written first, green on the old code, unchanged after): typed parse and typed restore of
  `undefined[]` (no `const el0`), of `Date[]` (bound and read), a tuple with an optional and a rest slot, a
  numeric-keyed record, a merged record union member read (`!` kept), a loose fallback (no type in the Go suite hoists
  a function over its `u0`, so there is no parameter to pin).
- Spelling check rows for the clone, unknown keys and parse families (the flat union rows now include their throws),
  then every family row on; twin check clean at each stage and on its last run; then both transition checks'
  deletion leaves the suite green.
- The C26 fix's tests pass: they already cover a quoted key that spells a loop local, over every family.
- Every Go test passes; JS suites on a bootstrapped host (`pnpm test`), parse suites and the scriptc strict lane
  included; comparison tool `SAME` after the final rebase, every emit mode and target, warm equal to cold.
- No marker API change: no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output, error messages and paths stay the same, and no page describes accessors, context
functions or the placeholder.

## Fuzzing

None new: output is byte-identical; the comparison tool and the existing parse path tests are the oracle.

## Out of scope

- Error paths from values, the placeholder and `#before:` constant gone, the parse path pass, its regexes, binding
  collection, `passPathReads`, `addParam`, `addCallArg`, `identifiersIn`'s deletion, param types from local kinds,
  extra params from walking a hoisted body: 5b2.
- `plainPath`, `isSimpleIdentifier`, binding-use checks on the tree, trailing `!` and `]` facts, the typed union
  prepare's `TsText(v)` `!` check and other facts read off values: 5a2.
- Identity compares on the expression (`expr == accessor`): 5a1.
- TS-only spans as node types: phase C (parts 6 to 8).

## Limits

- Paths are still resolved from printed text by the parse path pass until 5b2; `identifiersIn` and the pass still
  read printed text until then.
- The typed wire expression's facts are still read from its print until 5a2.

## Done when

- `CtxFnParams` is gone; every hoist takes its params from a value.
- The clone primitive, the index signature read and the raw key copy have value forms.
- Every throw builder and the path wrapper take values; no emit site glues `#before:` into a string; `invalidAt`
  cuts no string.
- The clone, unknown keys, parse and typed wire families build and spell every accessor only through values; the
  typed wire expression is a node where it spells one.
- No raw value, text mirror, twin check, `isAllocatedLocal` or string form listed above is left, with no
  alias or comment naming them; `identifiersIn` lives only beside the parse path pass.
- The spelling check covers every family and passes, `restoreFromJsonMutate`, `compactForJson` and
  `compactFromJson` included; the twin check found no disagreement before its deletion; the
  C26 fix's tests pass.
- The comparison tool says `SAME` after the final rebase; its summary is in the PR; all Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Result

Shipped as designed, except:

- **Commits.** Stages 2 to 10, 12 and 13 landed as one conversion commit: a text form of a shared helper has to print the value at
  build time, which the lifetime test refuses, so no commit in between is green. The pins came first, on the old code.
- **The spelling check covers every family with no list.** It counts a name only where code reads it: `p1` in
  `{p1:v.p1}` is a key, not the local `p1`. It skips the text leaf that holds a resolved path until 5b2.
- **`Node.Spells` compares steps.** `v.u` and `v.u` after an in-place unwrap print the same and are now two values.
- **The result objects are values too** (`r0.a`, `_r.a`), so the helper that spelled a member as text has no heir.
- **Two throw builders.** `throwInvalidAt` takes a fixed label, `throwInvalid` one that is code, so it lists the value
  it reads (`typeof idx0 === 'number' ? 'union' : 'number'`).
- **`lostFrameFamilies` still lists 12 families.** The parse families join once parse compiles only what it writes
  ([the todo](../../todos/parse-compile-only-written-arms.md)).

Found on the way:

- A builder's list of children grew one by one. It makes room for all parts of one call now. Without it the values cost
  about +1.4% allocations.
- A typed tuple with a rest in the short form asked for its optional slots too, so `[Date?, ...Date[]]` refused `[]`.
  Fixed here. Only Go tests reach it: a real build decodes that tuple untyped (`untypedSpreadWire`).

Proof:

- **Real output:** `output-compare`, full run, base `e9c74a8`: SAME on all 32 runs.
- **Memory and time**, main vs branch, 30 interleaved rounds (Intel Xeon 2.80GHz, 4 cores): `BenchmarkRender/all` B/op
  +0.43%, allocs/op +0.44%; `BenchmarkRenderParallel/all` +0.52% and +0.43%. Time and peak-live-B/op: no significant
  difference. `Node` stays 48 bytes, `Accessor` 88 (one 96 byte allocation).
- **Output of the Go suite:** every compiled entry of the suite, 19,327 of them, prints the same as on main, but for
  that tuple's length check (52 entries).
- **Tree checks:** each was seen failing, by 20 small wrong edits: a local spelled as text in each family group, two
  values told apart only by print, a value held after print, a wrong path before an unwrap, a lost hoist parameter.
- **Lost frames:** the 12 listed families lose none, and the others lose exactly what they lose on main.

  | Family | Lost | Of |
  | --- | --- | --- |
  | `prepareForJsonMutate` | 4 | 14,162 |
  | `restoreFromJsonMutate` | 8 | 17,030 |
  | `prepareForJsonClone` | 6 | 11,137 |
  | `restoreFromJsonClone` | 5 | 11,806 |
  | `compactForJson` | 6 | 11,083 |
  | `compactFromJson` | 4 | 11,740 |
  | the eight parse families | 26 to 28 each | about 12,500 each |
