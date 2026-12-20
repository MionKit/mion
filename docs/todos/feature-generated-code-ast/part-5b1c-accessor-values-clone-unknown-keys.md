---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5b1c: accessor values in JSON clone and unknown keys

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), about 3,100 lines over five family files plus two shared
helper files, about 175 places that spell an accessor, and the last string-param context functions: every
`CtxFnParams` caller moves to values, and `CtxFnParams` goes. Between `medium` and `complex`, so `complex`. Output
stays byte for byte the same.

## Status

Part 5b1c of the `feature-generated-code-ast` umbrella, phase B; third of the five 5b1 pieces (C25). The value
design, the transition pieces (raw value, text mirror, bridge node, twin check, spelling check) and the rules are
written once in `part-5b1a-accessor-values-validate.md`: read its "The value design" and "Blockers" first.

Waits for: 5b1a, 5b1b (and everything they wait for). Phase B order (C25): 5a1 → 5c1a → 5c1b → 5c1c → 5b1a → 5b1b →
5b1c → 5b1d → 5b1e → 5b2 → 5a2 → 5c2 → 5e. Must not run beside any other 5b1 piece, 5c1a to 5c1c, 5b2, 5a2, 5c2.

## Problem

The clone families hoist context functions themselves: they build a body, then ask the walker for params from an
accessor string (`ctx.CtxFnParams(accessor)`, five callers) and hand both to `CreateFnInContext`. That is the text
scan of 5b1a's problem, and the C26 bug's other door: a quoted key that spells an allocated local in the clone
accessor is passed as a param. These families also build every accessor as a string (element locals, index
signature reads, tuple items, merged union candidates).

Tiny example, prepare clone of `{m: Map<string, {a: Date}>}`: the entry loop's value `me0[1]` is hoisted into a
context function; today its params come from scanning `me0[1]`; after this part they come from the value (`me0`
local, reads `[me0]`): same `ctxFn0(v,me0)`.

## Context

### How these families work today (main at `3e82a00`; parts 3c1, 3c2, 3f change the form of bodies only)

- **The clone primitive** (`safeChildExpr`, in the prepare clone file): sets the child accessor, compiles the child,
  returns the accessor itself for a noop child, hoists a statement-shaped child into a context function with
  `CtxFnParams(accessor)`, else returns the child's expression. Callers: prepare clone (11), remove unknown keys (3),
  the compact encode (1; converted in 5b1b, it passes text through the bridge).
- **Prepare clone hoists** (`json_prepare_clone.go`): the primitive's hoist plus four more (merged union object
  builder, union dispatch arms, tagged pair builder, candidate dispatch), each `CtxFnParams` + `CreateFnInContext`
  with a string body. Fixed names inside bodies (`_o`, `_r`) are not accessors.
- **Prepare clone accessors:** element locals (`el`, `e`, `x`), index signature reads through the shared
  `indexRead` (`v[k0]` with the TS-only `` as `${number}` `` key view and `!`), raw key copies (`rawKeyCopy`, TS-only
  view of the object), tuple items through the tuple model (`model.Item`, a TS-only cast after a rest), merged member
  reads, the typed union prepare's `!` / cast on the input (its `TsText(v)` check is 5a2's).
- **Restore clone** (`json_restore_clone.go`): temp locals set as child accessors (`tmpVar`, `elemVar`), tuple
  positions through the tuple model, dependency calls; two arms call the JSON keyed restore emitter (converted in
  5b1b).
- **Unknown keys** (`remove_unknown_keys.go`, `unknownkeys_errors.go`, `unknownkeys_shared.go`): the clone primitive,
  index signature reads, tuple items, one direct `wrapAsCtxFn` (uses the walker's current value since 5b1a), the key
  count and key list helpers that spell the accessor (`emitCountKeys`, the sibling set call); 5b1a gave the strict key
  count a value form (validate reached it first).
- **Shared helpers reached first here:** `indexRead`, `rawKeyCopy`, `indexKey` (`kinds.go`), the tuple model's item
  cast (`wire_model.go`), the clone primitive. Parse (5b1d) and typed wire (5b1e) also call `indexRead` / the tuple
  model.

### Decisions that bind this part

Those listed in 5b1a. C16: a string form is deleted by the piece that removes its last caller; here that is
`CtxFnParams` and the string-param `CreateFnInContext` (their only callers are in prepare clone). C26: the
quoted-key fix's tests stay green.

## Blockers

1. **`CtxFnParams` is the scan.** Solution: each hoist site passes the accessor value to the value-param hoist 5b1a
   built (params = argument values, then the value's reads); `CtxFnParams` and the string-param `CreateFnInContext`
   lose their last callers and go, with no wrapper left. The explicit-parameter hoist (parse union group) is not
   theirs; it stays for 5b1d.
2. **Hoists against `v` with a body that spells other locals** (the four non-primitive hoists pass `CtxFnParams(v)`
   for bodies built over `v`). Today the scan of `v` adds no local, so params are the arguments only; the value `v`
   (an argument value or the frame's current value) gives the same. Re-check each: the accessor passed today must be
   the same value the body was built against; the twin check (5b1a) confirms over the full Go suite.
3. **Hoisted bodies are builder text** in three of the five sites (string builders, joined arms). 5c1a made hoist
   bodies listed children; if a body here is still one text node, its spellings are not leaves. Solution: the body is
   built as a node whose pieces list the values (the spelling check rows for these families prove it).
4. **Shared index helpers spell TS-only views.** `indexRead` returns `obj[k0 as …]!`: index by a view of a local,
   then a TS-only `!` view; `rawKeyCopy` wraps the object in a TS-only cast view; the tuple item cast wraps a
   from-the-end index read in a cast view. Solution: value forms built from the view and index helpers; string forms
   stay for parse and typed wire until 5b1d / 5b1e.
5. **The compact encode's bridge.** Converting the clone primitive converts that call too (5b1b's family, after its
   piece: allowed); its bridge goes.

None other found. Checked: no marker API change; no kind switch changes; disk caches hold rendered text only; no
docs page names accessors.

## Design

### End state of this part

- The clone primitive takes a value, sets it as the child accessor, returns the value itself for a noop child (as a
  leaf, so the caller lists it), and hoists through the value-param hoist.
- Every prepare clone hoist builds its body as a node listing its values and hoists against a value. `CtxFnParams`
  and the string-param `CreateFnInContext` are gone.
- Prepare clone, restore clone and unknown keys build every accessor with the helpers (element and temp locals,
  index signature reads, raw key copies, tuple items, merged member reads, the typed union prepare's views) and list
  each value where they spell it; the key count and sibling set helpers take values.
- `indexRead`, `rawKeyCopy`, `indexKey` and the tuple item cast have value forms; their string forms remain only for
  parse and typed wire.
- Spelling check rows cover these five families.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: re-count the sites, re-check what 5b1a and 5b1b left as wrappers and bridges
   here. Fold differences into this todo.
2. **Shared helpers** (`indexRead`, `rawKeyCopy`, `indexKey`, tuple item cast) get value forms.
3. **The clone primitive** takes values; its callers in these families and the compact encode pass values.
4. **Prepare clone** converts: the four other hoists against values; `CtxFnParams` and the string-param hoist go.
5. **Restore clone** converts.
6. **Unknown keys** (remove, errors, shared) convert.
7. **Proof:** twin check and spelling check clean over the full Go suite; comparison tool after the final rebase.

### Sites (main at `3e82a00`; re-count after parts 3, 4, 5a1, 5c1a to 5c1c, 5b1a, 5b1b)

| Where | Child accessor sets | Context accessor reads | Member builds | Local allocations (some accessor locals) | Hoists | Spellings (about) |
| --- | --- | --- | --- | --- | --- | --- |
| prepare clone | 1 (in the primitive) | 2 | 5 | 10 | 5 (`CtxFnParams` + `CreateFnInContext`) | 40 |
| restore clone | 3 | 3 | 5 | 18 | 0 | 75 |
| remove unknown keys | 0 | 3 | 1 | 6 | 1 (`wrapAsCtxFn`) | 20 |
| unknown keys errors / shared | 0 | 1 / 2 | 0 | 3 / 0 | 0 | 8 |
| shared helpers (`kinds.go`, `wire_model.go`) | | | | 1 | | 30 |

Clone primitive callers: 15 (prepare clone 11, remove unknown keys 3, compact encode 1).

## Tests

- Go unit tests per family, existing expectations unchanged (prepare clone ctx fn tests, literal tests, restore clone
  tests, unknown keys tests).
- New pins: a quoted key spelling a loop local in a clone hoist (`{a: string[], 'q-i0': Map<string, {d: Date}>}`
  prepare clone: the Map's context function gets `(v)` only), a Map entry hoist (`ctxFn0(v,me0)`), a numeric-keyed
  record clone (the `as \`${number}\`` key view and `!`), a tuple item after a rest.
- Spelling check rows for the five families; twin check clean; the C26 fix's tests pass.
- Every Go test passes; JS suites on a bootstrapped host (`pnpm test`); comparison tool `SAME` after the final rebase,
  every emit mode and target, warm equal to cold.
- No marker API change: no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output and user-facing behaviour stay the same, and no page describes accessors or context
functions.

## Fuzzing

None new: output is byte-identical; the comparison tool is the oracle.

## Out of scope

- Parse, parse unions, the throw builders, the parse union group's explicit-parameter hoist: 5b1d.
- Typed wire walks (their `indexRead` and tuple model calls), the end of every transition piece: 5b1e.
- The typed union prepare's `TsText(v)` `!` check and other facts read off values: 5a2.
- Error paths, param types from local kinds: 5b2.

## Limits

- Parse and typed wire still call the string forms of the index and tuple helpers until 5b1d / 5b1e.

## Done when

- `CtxFnParams` and the string-param `CreateFnInContext` are gone; every hoist in these families takes its params
  from a value.
- The clone primitive, the index signature read, the raw key copy and the tuple item cast have value forms used here.
- These families spell accessors only through values (spelling check rows pass); the twin check found no
  disagreement; the C26 fix's tests pass.
- The comparison tool says `SAME` after the final rebase; its summary is in the PR; all Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
