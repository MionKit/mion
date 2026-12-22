---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 7d1: types on nodes in JSON clone, prepare side

## Size

`complex`: one PR in `cachegen/typefunctions`, the densest family file: 14 marked calls in the prepare clone file, three
shared helpers (one in the index key helpers), the loose accumulator `any` and `_` on unread names.
No new abstraction. The umbrella's 7d (JSON clone) is split
in two by size, as phase A split it (3c1, 3c2): prepare here, restore with the typed-wire builders in 7d2.

Final size: `complex`, as planned: one area, helpers only, no new construct.

## Status

Part 7d1 of the `feature-generated-code-ast` umbrella, phase C: the prepare half of the umbrella's 7d.

- Waits for part 6 and 7a (7a converts the clone accumulator helpers `cloneTypeAnn` and `buildSafeObjectCloneCode`,
  `castTS`, `indexKey`, and the wire tuple model's item cast, all in or beside this family's file).
- Order: 7a → 7h → 7d1 → 7d2 → 7f, then 8a → 8b. 7h may run beside it (no shared source file).
- Must not run beside part 6, 7a, 7d2 (the typed-wire helpers file holds `wireType` and `rawKeyCopy`'s other
  caller), 7f (compact encode calls this file's helpers), 8a, 8b.

## Problem

Same as every 7x (part 6's todo, Problem). Prepare clone (`prepareForJsonClone`, tag `pjs`) builds a new value of
the wire shape, and its typed output annotates almost every local and cast: the accumulator `_r: W_x`, array element
locals, tuple slices `(v.slice(1) as T_x[])`, index signature records `{[k: string]: W_x}`, union arm casts
`(v as T_a)`, discriminant reads `(v as object | null)` and `!`, the merged member accumulator
`Extract<W_u, [-1, unknown]>[1]`.

## Context

### What part 6 and 7a leave

Part 6's typed node surface, type model, typed signatures and "types on nodes" list (part 6's todo, Design and "The
per-family recipe"). 7a's typed forms of `cloneTypeAnn`, `buildSafeObjectCloneCode`, `castTS`, `setTypeLocal`,
`typedTargetAnn`, `indexKey`, changed in place, so this family already calls them and the array element's stored local
type is typed: no stored local type is left to move. `castSlice` still takes its type as text and writes marks, for this
family's three calls. 5a2 gave accessor values a "trailing `!`" fact; 5c2 made type names nodes inside spans.

### Inventory (main at 0fdfb7c, counted with gopls references)

Prepare clone file: 14 `tsAnn` / `tsSpan` calls, and 3 `castSlice` calls that hold the rest.

| Builder | Spans | Shapes |
| --- | --- | --- |
| literal prepare | 1 | ` as W_x` |
| tuple prepare | 1 | ` as null \| W_x` |
| short tuple | `castSlice` | `(slice as T_x[])` |
| rest slice | 3, `castSlice` twice | `: null \| T_x`, `(slice as T_x[])`, `(slice as (null \| T_x)[])`, `(…) as null \| W_x` |
| index signature | 1 | `: {[k: string\|number]: W_x}` |
| union layout | 5 | ` as W_u` (`encodedCast`), `(v as object \| null)`, `(v as any)` |
| merged member accumulator | 3 | `: Extract<W_u, [-1, unknown]>[1]`, `: W_u` twice |

Plus about 7 types inside those spans built as text around a type name leaf (`T_x[]`, `null | T_x`), which
become model values (array, union, index).

Shared helpers this part reaches first:

- `rawKeyCopy` in the index key helpers (2 spans: `(dst as unknown as Record<string, unknown>)`): also called by the
  typed restore index loop (7d2). It returns a node, so it changes in place and that call stays as it is.
- the walk's wire type ref (`ctx.wireRef`, in the typed-wire file): only this part's file calls it, so `wireType`, a module
  type value, takes its place. `ctx.wireName`, the name it wraps, is shared with the typed-wire walks (7d2).
- `castSlice`, also in the typed-wire file: only this part's file calls it, so it goes.

Body-level `any`s (the deleted scratch measurement described in part 7a's Context): `: any` on the `const _r`
accumulator of a loose prepare clone body (4 over that fixture). The object prepare path empties the accumulator
annotation under the loose index-signature gate. The comparison corpus (part 6) also shows `_` on a loop variable or a
closure parameter nothing reads: `for (const e0 of v)`, `function(e0: T_x)`.

## Blockers

- **`Extract<W_u, [-1, unknown]>[1]`** needs a number literal. Solution: part 6 has the kind.
  `codenode.GenericType("Extract", wire, tuple).At(1)`, with `tuple` built as
  `codenode.TupleType(codenode.TSItem{Type: codenode.NumberType(-1)}, codenode.TSItem{Type: typeUnknown})`.
- **`{[k: string]: W_x}`** is an object type whose one member is named `[k: string]`: `codenode.ObjectType`.
- **Mark grouping.** The short tuple and rest slice casts write three spans (`(`, ` as T)`, `)`); one cast construct
  with TypeScript-only parentheses prints two. Same text after the split; allowed by part 6 while `factory.slots` is the only
  reader of marked text, which it is.
- **Shared helpers with later callers** (compact encode, typed restore walk): each returns a node or a value, so no
  wrapper is needed (C2 / C16).
- **The loose accumulator.** Under the loose gate the accumulator had no annotation and the parser added
  `: any`. Solution: `indexedCopyStart`, shared with unknown keys' `buildIndexObject`, writes `any` itself where
  `looseIndexSig` empties the annotation; an object copy with no type (a nil `rt`) takes it from `copyType`, now called
  by the copy itself. The open copy of a merged union and an index signature with an unnamed value write theirs too, an unnamed Set or Map
  `: any[]`. The
  tree check proves no path leaves `_r` bare.
- **Typed choices stay where they are**: the keyed-write-order dynamic accumulator (7a's typed `buildSafeObjectCloneCode`),
  the cast-typeof-operand capability (`CastsTypeofOperand`), the fixed-tuples null slots. They pick typed values.

None other found. Checked: no marker API change; no cache or wire change; no docs page; the prepare clone ctx fn tests
(`json_prepare_clone_ctxfn_test.go`) read the stored local type through the typed map (part 6).

## Design

### End state

- Every prepare clone span is a construct holding a model value; no type is concatenated as text, apart from an index
  signature's key, which is part of its member's name.
- `rawKeyCopy` builds its casts as constructs; `wireType` and `asWireCode` take the place of the wire type ref.
- `castSlice`, `wireRef` and `encodedCast` are gone.
- A copy with no type of its own writes its `any`, in `buildSafeObjectCloneCode` itself, so compact's copies do too. Unread
  names write their `_`: a Set or Map loop variable, and a `.map` item (`itemFunction`, shared with unknown keys
  and compact).
- `prepareForJsonClone` is on the "types on nodes" list.

### Stages

1. **Spec check.** Done on main at 0fdfb7c, approved 2026-12-22; its findings are folded in above.
2. **Shared helpers.** `rawKeyCopy`, the wire type, the copy helpers with their `any`.
3. **Literal, array, tuple, rest, index signature builders.** Constructs; `castSlice` goes.
4. **Union layout and merged member builders.** Constructs; `encodedCast` and `wireRef` go.
5. **The `any` and `_` left; list the row.**
6. **Proof.** 29 planted mistakes, each seen failing (tried once in overlays, listed in the PR); the comparison tool full
   run after the final rebase.

## Tests

- Existing, expected strings unchanged: `json_prepare_clone_literal_test.go`, `json_prepare_clone_ctxfn_test.go`,
  `TestFixedTuplesNullPlaceholder_TypedRestAndEncoder`, `TestPlaceholderRefs_OnlyNullFreeRootTupleSlots`,
  two `pjs` rows of `typed_wire_test.go` (`const _r: W_mix = {…}`, the merged accumulator
  `const _o: Extract<W_us, [-1, unknown]>[1]=…`), `TestRenderTypedDepLookups_NestedContainers`, union flat tests.
- New: each converted shared helper writes its type in typed output only (`typed_helpers_test.go`), each form of `any`
  and `_` has a row, in `typed_bodies_test.go` or in the tests below.
- Three tests read the text before the parser adds its `any`, so their wording changes: `TestProfile_FixedWorkaroundLeavesTheEmit`
  and `TestTypedWire_LooseIndexSigBuildsUntypedTarget` look for the wire type's name, not for any type, and the object copy
  test in `typed_helpers_test.go` expects the written `any`.
- The "types on nodes" check covers `pjs`; seen failing. The lifetime rows pin the family's own `any`, and a Set whose
  item nothing reads.
- Go and JS suites as usual; the comparison tool, full run after the final rebase, `SAME` in every emit mode and
  target, warm equal to cold; the scriptc suites (full run and `--fixed-tuples`) with no skip count or pin raised
  (fixed tuples is where the tuple and rest casts show).

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: byte-identical output, the comparison tool is the oracle.

## Out of scope

- Restore clone, the typed restore walk and the typed-wire builders: part 7d2.
- Compact encode's own call sites of `cloneTypeAnn`: part 7f.
- Unknown keys (which shares the clone accumulator helpers): part 7a.
- The factory and function level (`_utl`, `_v`, the inner function's parameters), deleting
  `tsannotate.EmittedFunction`: part 8a. `tsMark` and the text tools: part 8b.

## Limits

- Until 8b, production still prints marked text and splits it.

## Done when

- Every prepare clone span in the inventory is a construct; the loose accumulator
  writes `any`; `rawKeyCopy` and the wire type have typed forms, `castSlice` is gone.
- `prepareForJsonClone` is on the "types on nodes" list; the check was seen failing once.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella is updated on merge (7d1 done), this todo moves to `docs/done/feature-generated-code-ast/` with
  `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
