---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 7d2: types on nodes in JSON clone, restore side, and the typed-wire builders

## Size

`complex`: one PR in `cachegen/typefunctions`: restore clone's own spans, the typed restore walk, and the shared
typed-wire builders that restore clone, compact restore and parse all call (about 18 spans, three stored local types,
the restore object `any`s). It carries the typed-wire builders because it is the first family in the order that
reaches them; the umbrella's 7d (JSON clone) is split in two by size (7d1 prepare, this part restore), as phase A
split it (3c1, 3c2).

## Status

Part 7d2 of the `feature-generated-code-ast` umbrella, phase C: the restore half of the umbrella's 7d.

- Waits for part 6, 7a (typed `castTS`, `asTypeOfCode`, `typedTargetAnn`, `classRebuild`, `untypedKindsGuard`, index key
  helpers) and 7d1 (typed `rawKeyCopy` and the walk's wire type ref, whose typed-wire call sites switch here).
- Order: 7a → 7h → 7d1 → 7d2 → 7f, then 8a → 8b. 7h may run beside it (no shared source file).
- Must not run beside part 6, 7a, 7d1, 7f (parse and compact call the same typed-wire builders), 8a, 8b.

## Problem

Same as every 7x (part 6's todo, Problem). Restore clone (`restoreFromJsonClone`, tag `rjs`) rebuilds a value from
its wire, and under typed input it runs the typed restore walk, whose builders annotate wire locals and brand values:

```text
const w0 = v.a as W_a;  const r0: D_x = {…} as unknown as T_x;  (w0 as unknown as T_brand)
```

Those builders (`typed_wire.go`, `typed_wire_union.go`) are shared with compact restore and with parse's typed walk.

## Context

### What part 6, 7a and 7d1 leave (plan against it; stage 1 re-checks)

Part 6's typed node surface, type model, typed signatures, typed stored local types and "types on nodes" list (part
6's todo, Design and "The per-family recipe"); 7a's typed helpers, changed in place, and 7d1's, with string wrappers still called from
the typed-wire file. Phase A (3e3, 3c2) put the typed-wire builders on nodes (a pair: prologue node plus expression
text, C6); 5b1b put accessor values into the typed wire walks; 5c2 made type names nodes inside spans and the stored
local types nodes (the position template became a small builder per position).

### Inventory (main at 191f505, non-test call sites on the Go AST; re-count in stage 1)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

Restore clone's own file (3 spans plus helpers):

- the restore object annotation `: T_x` / `: D_x` (`restoreShapeTypeAnn`, also called by the typed restore walk and
  compact restore) and its init cast ` as unknown as T_x` (`restoreShapeInitCast`, same callers), both over the
  restore object type ref (a registered class reads as its data type `D_x`); parse calls the same pair through
  `restoreObjectTypeAnn` / `restoreObjectInitCast`;
- the array result `: unknown[]`.

The typed restore walk (restore only): 3 spans: ` as T_x` twice in the restore visitor, `!` in the native iterable
restore; the union restore arms narrow an object member (`: T_a` plus its stored local type).

The shared typed-wire builders (restore, compact restore, parse; this part converts them, string forms stay wrappers
for 7f): about 10 spans and 2 stored local types:

| Builder | Spans | Shape |
| --- | --- | --- |
| array target annotation | 1 | `: T_x[number][]` |
| wire local binding | 1 + stored type | ` as W_x` |
| wire local type by position | stored type | a position builder (`W_x[0]`, `W_x[number]`) |
| wire index read | 1 | ` as W_x[…]` |
| `brandValue` | 3 | ` as T_brand`, `(e as unknown as T_brand)` |
| loose fallback | 1 | `: any` on the fallback local |
| tuple build / optional slot / rest | 3 | `: any`, `: T_x \| undefined`, `: T_x[]` |

Already typed by 7a, call sites switch here where the restore walk calls them: `asTypeOfCode`, `castTS`,
`typedTargetAnn`; by 7d1: `rawKeyCopy` (typed restore index loop), the wire type ref.

Body-level `any`s (the deleted scratch measurement described in part 7a's Context): `: any` on restore object locals
`const r0` / `const r1` (13 over that fixture), where the restore object annotation is empty (a shape the typed walk
cannot type, or a loose index signature), and in the flat union merged-props rebuilds (`const r = {}`); `: any[]` on an
empty list (`const t0 = []`), seen by part 6 in the comparison corpus. Compact restore shows the same insertion (30 over
the fixture) from its own restore object line: part 7f's.

## Blockers

- **The builders are shared with parse and compact, which move later (7f).** Solution: the recipe's wrappers (C2 /
  C16): typed forms used by the restore walk; string forms print the marked text for parse and compact until 7f,
  which deletes them. Where phase A made a builder return a pair (prologue node plus expression), the typed form keeps
  the pair, with the expression a node (5b1b's value) carrying the cast or non-null construct.
- **The stored local types.** Three writers here (wire local binding, wire local by position, union arm narrowing).
  Solution: they store typed values; after this part no family writes raw stored types (7a and 7d1 moved theirs), so
  the code node setter wrapper (`setLocalVarType`) loses its last caller and goes here (C16), and with it the raw type
  kind `CodeType` and its coverage row. Re-check that parse's typed walk does not call
  the code node setter directly.
- **The restore object `any`.** The parser adds `: any` where the restore object annotation is empty. Solution: the
  typed annotation answers `any` (an annotation construct) on a typed walker where it answers nothing today, for this
  family's calls; the wrapper keeps today's empty answer for compact and parse until 7f. The init cast stays empty in
  that case. Re-check: the parser's rule (an untyped variable with an object literal or no initializer) matches every
  path; the "types on nodes" check proves it per render.
- **Registered classes read as their data type.** The restore object type ref picks `D_x` for a registered class;
  it stays a choice made when the node is built (a module value of kind data), so 5c2's import record still sees the
  `D_` name.
- **Mark grouping** of the brand cast (three spans to two): allowed while `factory.slots` is the only reader.

None other found. Checked: no marker API change, no cache or wire change, no docs page, the class serializer restore
wrapper's `classRebuild` is typed by 7a.

## Design

### End state

- Restore clone's spans, the typed restore walk's spans and the typed-wire builders' spans are constructs; their
  stored local types are typed values; the code node setter for stored local types is gone.
- The builders' string forms stay as wrappers only for parse's typed walk and compact restore (7f).
- Restore object locals that are untyped today write `: any`, empty lists `: any[]`.
- `restoreFromJsonClone` is on the "types on nodes" list.

### Stages

1. **Spec check.** Re-count the inventory, re-measure body-level `any`s on the corpus shapes, check the pair shape
   the builders return. Fold differences in.
2. **Typed-wire builders.** Typed forms and wrappers, typed stored local types; the code node setter goes when its last
   caller does.
3. **Restore object helpers and the array result.** Typed forms, the `any` answer, wrappers for compact and parse.
4. **Typed restore walk.** Constructs; switch its calls to the typed helpers of 7a, 7d1 and stage 2.
5. **List the row; proof.** Seen failing once with a span put back; the comparison tool full run after the final
   rebase.

## Tests

- Existing, expected strings unchanged: `typed_wire_test.go` (restore rows), `json_restore_clone_test.go`,
  `TestRenderPlainWireReader_*`, `TestRenderTypedDepLookups_NestedContainers` (`restoreFromJsonClone` row),
  `TestWireTypeRefOf_FollowsTheWalkWireForm`, `fixed_flip_test.go`, `TestFixedTuplesNullPlaceholder_TypedRestAndEncoder`,
  union flat and union restore arm tests, class rebuild tests.
- New: each converted builder renders the same js and ts text as its wrapper's marked print split; a restore object the
  typed walk cannot type writes `: any` from the node (`tsannotate.EmittedFunction` over the ts render changes
  nothing).
- The "types on nodes" check covers `rjs`; seen failing once.
- Go and JS suites as usual; the comparison tool, full run after the final rebase, `SAME` in every emit mode and
  target, warm equal to cold; the scriptc suites (full run and `--fixed-tuples`) with no skip count or pin raised.

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: byte-identical output, the comparison tool is the oracle.

## Out of scope

- Parse (its own spans and the typed parse walk: class parse, map parse, union parse arms) and JSON compact (its
  restore object line, its call sites of the builders): part 7f, which deletes the wrappers left here.
- Prepare clone: part 7d1. Unknown keys, validate, keyed JSON: part 7a.
- The factory and function level, deleting `tsannotate.EmittedFunction`: part 8a. `tsMark` and the text tools: 8b.

## Limits

- Until 8b, production still prints marked text and splits it; the wrappers left here print marked text for 7f.

## Done when

- Every span in the inventory is a construct; the stored local types are typed and the code node setter is gone; untyped
  restore objects write `any`.
- `restoreFromJsonClone` is on the "types on nodes" list; the check was seen failing once.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella is updated on merge, this todo moves to `docs/done/feature-generated-code-ast/` with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
