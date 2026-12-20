---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5b1e: accessor values in the typed wire walks; the transition goes

## Size

`complex`: one PR in one area (`cachegen/typefunctions`): the typed wire walks (about 1,650 lines over three files,
about 55 local allocations, about 52 throw sites, about 150 places that spell an accessor), their expression becoming
a node where it spells a value, and the deletion of every transition piece the 5b1 pieces built (raw values, the
context's text mirror, the bridge node, the twin check, the remaining string forms). Output stays byte for byte the
same.

## Status

Part 5b1e of the `feature-generated-code-ast` umbrella, phase B; last of the five 5b1 pieces (C25). The value design,
the transition pieces and the rules are written once in `part-5b1a-accessor-values-validate.md`: read its "The value
design" and "Blockers" first.

Waits for: 5b1a, 5b1b, 5b1c, 5b1d (and everything they wait for). Phase B order (C25): 5a1 → 5c1a → 5c1b → 5c1c → 5b1a
→ 5b1b → 5b1c → 5b1d → 5b1e → 5b2 → 5a2 → 5c2 → 5e. Must not run beside any other 5b1 piece, 5c1a to 5c1c, 5b2, 5a2,
5c2.

## Problem

The typed wire walks (typed parse and typed restore, shared by the parse, JSON restore and compact restore families
under `typedInput` / typed decode) take the accessor as a string (`v`), build every member, element and slot read
as text, return a pair (prologue statements, expression text), and call the throw builders and index helpers through
their string forms. Their temporary locals reach the walker as raw values. Until they convert, the transition pieces
the earlier 5b1 pieces added cannot go, and 5a2 would read binding uses (`const el0 = v[i0];` kept only when the
child reads `el0`) off a tree that still holds text.

Tiny example, typed parse of `string[]` today: `for (let i0 = 0; …) {const el0 = v[i0]; if (typeof el0 !== 'string')
throw …; r0.push(el0);}` with `v[i0]`, `el0` and the throw's `\x00path:el0\x00` all text. After this part each is a
value leaf (`el0` a local bound to `v[i0]`), printed the same.

## Context

### How the typed wire walks work today (main at `3e82a00`; 3e3 and 3c2 change the pair's prologue to a node)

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
- **Still-string helpers it calls** (left for this piece by 5b1b to 5b1d): throw builders, the index signature read
  (`indexRead`, and its wire twin `wireIndexRead`), the tuple index and item cast, the inherited-name read, the
  string `looseFrame` temporary.
- **Transition pieces in place** after 5b1d: the raw kind (and `isAllocatedLocal`, its only user), the context's text
  mirror and its last readers (these files), the bridge node, the twin check (test-only), the string forms above.
  `identifiersIn` has two callers: the raw kind and the parse path pass (`parse_path.go`, 5b2's).

### Decisions that bind this part

Those listed in 5b1a. C6 (phase A: the pair is a prologue node plus expression text) is the form this part starts
from; phase B may change it. C11 / C15: the facts read off the expression (`plainPath`, `isSimpleIdentifier`, binding
uses, trailing `!`) are 5a2's; identity compares are 5a1's. C26's tests stay green.

### Deviations from the C25 split (flagged to the coordinator)

- **`identifiersIn` cannot go here:** the parse path pass still calls it for the reads of each dynamic path piece,
  and the pass is 5b2's. Recommendation: it moves next to that caller (`parse_path.go`) and 5b2 deletes it with the
  pass. Rejected: rewriting the pass's reads here (that is 5b2's binding and path work).
- **`ctxFnParamsFor` and `CtxFnParams` are already gone:** 5b1a folded the scan into the raw kind; 5b1c removed
  `CtxFnParams` with its last caller (C16). This piece deletes the raw kind, so the scan's last production use goes.

## Blockers

1. **The expression is text.** If it stays text while it spells `el0` or the accessor, the spelling check fails and
   5a2's tree answer is wrong. Solution: the pair's expression becomes a node: a value leaf when it is a local or the
   given accessor, a node listing the value when it is a call or constructor over it, plain text only for
   `undefined`. Text compares and checks that 5a1 / 5a2 own keep reading its print until their parts. Rejected:
   leaving it to 5a2 (the bridge would have to survive 5b1e, and 5b2 walks hoisted bodies before 5a2).
2. **Merged views keyed by name.** Solution: the map keys by the local value, not its printed name (same answers:
   one value per local). Rejected: a flag on every value (a fact only this walk needs).
3. **Deleting the mirror** needs every context accessor reader converted. Re-check: after this piece, find
   references of the mirror field: none outside the setter; then it goes, and the context holds only the value.
4. **Deleting the raw kind** needs every value producer converted. Solution: run the spelling check and the twin
   check over the full Go suite with every family row on, then delete the raw constructor, `isAllocatedLocal`, the
   bridge, the twin check and every string form; the build proves nothing calls them.
5. **The loose fallback.** `looseFrame` and the typed loose fallback point the accessor at a temporary `u0`: they
   take the local value (element kind, bound to the accessor it stands in for). The temporary's param type stays
   today's (`setLocalVarType`).

None other found. Checked: no marker API change; no kind switch changes (the typed visitors keep their switches);
disk caches hold rendered text only; scriptc typed output unchanged (comparison tool covers `ts` mode and scriptc).

## Design

### End state of 5b1 (after this piece)

- Every family builds each accessor with the value helpers and spells it only as a leaf; the spelling check covers
  every family and passes (the guarantee 5a2 relies on).
- Context functions take params from values everywhere; no text scan feeds a param.
- The emit context holds only the value; no raw value, no bridge, no twin check, no string form of the setter, the
  dependency call, the throw builders, the index and tuple helpers, the inherited-name read, the loose frame.
- `identifiersIn` remains only beside the parse path pass (5b2 deletes it); the param type prefix rule remains (5b2).

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: re-count the sites; list every transition piece and string form still alive
   and its callers. Fold differences into this todo.
2. **Typed wire walks take values:** entry points, object, class, array, Set, Map, tuple, index signature and union
   builders, compact build; locals as values; throw, index and tuple helpers called in value form; merged views keyed
   by value; the loose fallback with a local value.
3. **The expression is a node** where it spells a value.
4. **Spelling check total:** every family row on; twin check over the full Go suite, last run.
5. **Delete** the raw kind, `isAllocatedLocal`, the mirror, the bridge, the twin check and every remaining string
   form; move `identifiersIn` beside the parse path pass.
6. **Proof:** comparison tool after the final rebase.

### Sites (main at `3e82a00`; re-count after parts 3, 4, 5a1, 5c1a to 5c1c, 5b1a to 5b1d)

| Where | Context accessor reads | Member builds | Local allocations | Throw sites | Spellings (about) |
| --- | --- | --- | --- | --- | --- |
| `typed_wire.go` | 12 | 4 | 42 | 40 | 135 |
| `typed_wire_compact.go` | 0 | 1 | 2 | 2 | 10 |
| `typed_wire_union.go` | 0 | 0 | 13 | 10 | 10 (plus wire and record locals) |

## Tests

- Go unit tests (typed wire, typed union, compact wire, JSON restore clone typed, parse typed) pass with expectations
  unchanged.
- New pins (written first, green on the old code, unchanged after): typed parse and typed restore of `undefined[]`
  (no `const el0`), of `Date[]` (bound and read), a tuple with an optional and a rest slot, a numeric-keyed record,
  a merged record union member read (`!` kept), a loose fallback (`u0` param in a ctx fn).
- Spelling check with every family row; twin check's last run clean; then both transition checks' deletion leaves
  the suite green.
- The C26 fix's tests pass.
- Every Go test passes; JS suites on a bootstrapped host (`pnpm test`), scriptc strict lane included; comparison tool
  `SAME` after the final rebase, every emit mode and target, warm equal to cold.
- No marker API change: no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output and user-facing behaviour stay the same, and no page describes accessors.

## Fuzzing

None new: output is byte-identical; the comparison tool is the oracle.

## Out of scope

- Error paths from values, the placeholder, the parse path pass, `identifiersIn`'s deletion, param types from local
  kinds, extra params from walking a hoisted body: 5b2.
- `plainPath`, `isSimpleIdentifier`, binding-use checks on the tree, trailing `!` and `]` facts: 5a2.
- Identity compares on the expression (`expr == accessor`): 5a1.
- TS-only spans as node types: phase C (parts 6 to 8).

## Limits

- The expression's facts are still read from its print until 5a2.
- `identifiersIn` and the parse path pass still read printed text until 5b2.

## Done when

- The typed wire walks build and spell every accessor only through values; their expression is a node where it
  spells one.
- No raw value, bridge node, text mirror, twin check, `isAllocatedLocal` or string form listed above is left, with no
  alias or comment naming them; `identifiersIn` lives only beside the parse path pass.
- The spelling check covers every family and passes; the C26 fix's tests pass.
- The comparison tool says `SAME` after the final rebase; its summary is in the PR; all Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
