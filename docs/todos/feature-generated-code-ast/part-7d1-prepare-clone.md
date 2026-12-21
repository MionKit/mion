---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 7d1: types on nodes in JSON clone, prepare side

## Size

`complex`: one PR in `cachegen/typefunctions`, the densest family file: about 27 TypeScript spans in the prepare clone
file, one stored local type, three shared helpers (one in the index key helpers), the loose accumulator `any`, and
possibly one type kind the model lacks (a number literal). No new abstraction. The umbrella's 7d (JSON clone) is split
in two by size, as phase A split it (3c1, 3c2): prepare here, restore with the typed-wire builders in 7d2.

## Status

Part 7d1 of the `feature-generated-code-ast` umbrella, phase C: the prepare half of the umbrella's 7d.

- Waits for part 6 and 7a (7a converts the clone accumulator helpers `cloneTypeAnn` and `buildSafeObjectCloneCode`,
  `castTS`, `indexKey` / `indexRead`, and the wire tuple model's item cast, all in or beside this family's file).
- Order: 7a → 7h → 7d1 → 7d2 → 7f, then 8a → 8b. 7h may run beside it (no shared source file).
- Must not run beside part 6, 7a, 7d2 (the typed-wire helpers file holds the walk's wire type ref and `rawKeyCopy`'s
  other caller), 7f (compact encode calls this file's helpers), 8a, 8b.

## Problem

Same as every 7x (part 6's todo, Problem). Prepare clone (`prepareForJsonClone`, tag `pjs`) builds a new value of
the wire shape, and its typed output annotates almost every local and cast: the accumulator `_r: W_x`, array element
locals, tuple slices `(v.slice(1) as T_x[number][])`, index signature records `{[k: string]: W_x}`, union arm casts
`(v as T_a)`, discriminant reads `(v as object | null)` and `!`, the merged member accumulator
`Extract<W_u, [-1, unknown]>[1]`.

## Context

### What part 6 and 7a leave (plan against it; stage 1 re-checks)

Part 6's typed node surface, type model, typed signatures and "types on nodes" list (part 6's todo, Design and "The
per-family recipe"). 7a's typed forms of `cloneTypeAnn`, `buildSafeObjectCloneCode`, `castTS`, `asTypeOfCode`,
`typedTargetAnn`, `indexKey`, `indexRead`, `classRebuild`, with string wrappers this family still calls until this
part. 5a2 gave accessor values a "trailing `!`" fact; 5c2 made type names nodes inside spans.

### Inventory (main at 191f505, non-test call sites on the Go AST; re-count in stage 1)

Prepare clone file, 31 `tsAnn` calls (part 6's sizing hint counted 23 at eff0b4c on another method; the AST count is
per call), less the 4 inside `cloneTypeAnn` and `buildSafeObjectCloneCode` that 7a converts: about 27, in these places:

| Builder | Spans | Shapes |
| --- | --- | --- |
| literal prepare | 1 | ` as W_x` |
| safe member read (`safeMemberCode`, shared with compact encode) | 1 | `!` |
| array prepare | 1 + stored local type | `: <elem type>` on the element local |
| tuple prepare | 1 | ` as null \| T_x` |
| short tuple | 4 | `: T_x` element, `(slice as T_x[])` |
| rest slice | 6 | `: elem`, `(slice as T_x[number][])`, `(…) as null \| T_x` |
| index signature | 1 | `: {[k: string\|number]: W_x}` |
| union layout | 9 | `(v as T_a)`, ` as W_u` (2), `(v as object \| null)`, discriminant `!`, `(v as any)` |
| merged object literal | 1 | `!` |
| merged member accumulator | 2 | `: Extract<W_u, [-1, unknown]>[1]`, `: W_u` |

Plus about 7 type names built by concatenation inside those spans (`TypeRef(id) + "[]"`, `"null | " + ref`), which
become model values (array, union, index).

Shared helpers this part reaches first:

- `safeMemberCode` (1 span): also called by compact encode (part 7f): wrapper until then.
- `rawKeyCopy` in the index key helpers (2 spans: `(dst as unknown as Record<string, unknown>)`): also called by the
  typed restore index loop (7d2): wrapper until then.
- the walk's wire type ref (`ctx.wireTypeRef`, in the typed-wire file): returns a name today, a module type value
  after; also called once by the typed-wire walks (7d2): wrapper.

Body-level `any`s (the deleted scratch measurement described in part 7a's Context): `: any` on the `const _r`
accumulator of a loose prepare clone body (4 over that fixture). The object prepare path empties the accumulator
annotation under the loose index-signature gate. No closure parameter insertions measured.

### The discriminant `!` read

Today the union arm decides whether to add a TypeScript-only `!` to the discriminant read by checking whether the
typed text of the accessor already ends in `!` (`TsText(v)` suffix check; the umbrella's phase C findings name it).
5a2 replaced that read with the accessor value's trailing `!` fact. Here, the added `!` becomes the non-null
construct around the read, decided by that same fact (part 6: "If 5a2's trailing `!` fact prints a marked `!`, it
becomes the non-null construct"). Re-check in stage 1 that no text read is left there.

## Blockers

- **`Extract<W_u, [-1, unknown]>[1]` needs a number literal type.** Part 6's model lists keyword, template literal,
  tuple, generic and index, but no literal type (`-1`). Solution: stage 1 checks; if missing, this part adds a literal
  kind with its printer, module walk and coverage rows (the visitor rule), named in the PR. Open for the owner (see the
  planning report): whether part 6's re-check should have added it.
- **Mark grouping.** The short tuple and rest slice casts write three spans (`(`, ` as T)`, `)`); one cast construct
  with TypeScript-only parentheses prints two. Same text after the split; allowed by part 6 while `factory.slots` is the only
  reader of marked text (stage 1 re-checks).
- **Shared helpers with later callers** (compact encode, typed restore walk): the recipe's wrappers (C2 / C16).
- **The loose accumulator.** Under the loose gate the accumulator has no annotation today and the parser adds
  `: any`. Solution: the converted object prepare passes 7a's typed `cloneTypeAnn` its loose answer (`any`), so the
  node writes it. Re-check that every loose path that leaves `_r` bare is covered.
- **Typed choices stay where they are**: the keyed-write-order dynamic accumulator (7a's typed `buildSafeObjectCloneCode`),
  the cast-typeof-operand capability (`CastsTypeofOperand`), the fixed-tuples null slots. They pick typed values.

None other found. Checked: no marker API change; no cache or wire change; no docs page; the prepare clone ctx fn tests
(`json_prepare_clone_ctxfn_test.go`) read the stored local type through the typed map (part 6).

## Design

### End state

- Every prepare clone span is a construct holding a model value; no type is concatenated as text.
- The array element's stored local type is a typed value.
- `safeMemberCode`, `rawKeyCopy` and the walk's wire type ref have typed forms; their string forms stay as wrappers for
  7d2 and 7f.
- The loose accumulator writes its `any`.
- `prepareForJsonClone` is on the "types on nodes" list.

### Stages

1. **Spec check.** Re-count, re-measure the body-level `any`s on the corpus shapes, check the literal type kind, check
   the discriminant `!` reads 5a2's fact. Fold differences in.
2. **Shared helpers.** `safeMemberCode`, `rawKeyCopy`, the wire type ref: typed forms and wrappers.
3. **Literal, array, tuple, rest, index signature builders.** Constructs, typed element local type.
4. **Union layout and merged member builders.** Constructs; literal kind if needed.
5. **Loose accumulator `any`; list the row.**
6. **Proof.** Seen failing once with a span put back; the comparison tool full run after the final rebase.

## Tests

- Existing, expected strings unchanged: `json_prepare_clone_literal_test.go`, `json_prepare_clone_ctxfn_test.go`,
  `TestFixedTuplesNullPlaceholder_TypedRestAndEncoder`, `TestPlaceholderRefs_OnlyNullFreeRootTupleSlots`,
  `fixed_flip_test.go`, `typed_wire_test.go`'s `pjs` rows (`const _r: W_mix = {…}`, the merged accumulator
  `const _o: Extract<W_us, [-1, unknown]>[1]=…`), `TestRenderTypedDepLookups_NestedContainers`, union flat tests.
- New: each converted shared helper renders the same js and ts text as its wrapper's marked print split; the literal
  kind's coverage row if added.
- The "types on nodes" check covers `pjs`; seen failing once.
- Go and JS suites as usual; the comparison tool, full run after the final rebase, `SAME` in every emit mode and
  target, warm equal to cold; the scriptc suites (full run and `--fixed-tuples`) with no skip count or pin raised
  (fixed tuples is where the tuple and rest casts show).

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: byte-identical output, the comparison tool is the oracle.

## Out of scope

- Restore clone, the typed restore walk and the typed-wire builders: part 7d2.
- Compact encode's own call sites of `safeMemberCode` and `cloneTypeAnn`: part 7f.
- Unknown keys (which shares the clone accumulator helpers): part 7a.
- The factory and function level (`_utl`, `_v`, the inner function's parameters), deleting
  `tsannotate.EmittedFunction`: part 8a. `tsMark` and the text tools: part 8b.

## Limits

- Until 8b, production still prints marked text and splits it; wrappers left here print marked text for 7d2 and 7f.

## Done when

- Every prepare clone span in the inventory is a construct; its stored local type is typed; the loose accumulator
  writes `any`; the three shared helpers have typed forms.
- `prepareForJsonClone` is on the "types on nodes" list; the check was seen failing once.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella is updated on merge (7d1 done), this todo moves to `docs/done/feature-generated-code-ast/` with
  `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
