---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 7d2: types on nodes in JSON clone, restore side, and the typed-wire builders

## Size

`complex`: one PR in `cachegen/typefunctions`: restore clone's own spans, the typed restore walk, and the shared
typed-wire builders that restore clone, compact restore and parse all call (12 marked calls, three writers of stored
local types, the restore object `any`s). It carries the typed-wire builders because it is the first family in the order
that reaches them; the umbrella's 7d (JSON clone) is split in two by size (7d1 prepare, this part restore), as phase A
split it (3c1, 3c2).

Final size: `complex`, as planned: one area, no new construct, more lines gone than added.

## Status

Part 7d2 of the `feature-generated-code-ast` umbrella, phase C: the restore half of the umbrella's 7d.

- Waits for part 6, 7a (typed `castTS`, `asTypeOfCode`, `typedTargetAnn`, `classRebuild`, `untypedKindsGuard`, index key
  helpers) and 7d1 (typed `rawKeyCopy` and `EmitContext.wireType`), all done.
- Order: 7a → 7h → 7d1 → 7d2 → 7f, then 8a → 8b. 7h may run beside it (no shared source file).
- Must not run beside part 6, 7a, 7d1, 7f (parse and compact call the same typed-wire builders), 8a, 8b.

## Problem

Same as every 7x (part 6's todo, Problem). Restore clone (`restoreFromJsonClone`, tag `rjs`) rebuilds a value from
its wire, and under typed input it runs the typed restore walk, whose builders annotate wire locals and brand values:

```text
const w0 = v.a as W_a;  const r0: T_x = {…} as unknown as T_x;  (BigInt(w0) as T_brand)
```

Those builders (`typed_wire.go`, `typed_wire_union.go`) are shared with compact restore and with parse's typed walk.

## Context

### What part 6, 7a and 7d1 leave

Part 6's typed node surface, type model, typed stored local types and "types on nodes" list (part 6's todo, Design and
"The per-family recipe"); 7a's and 7d1's typed helpers, changed in place: no wrapper is left. Phase A (3e3, 3c2) put the
typed-wire builders on nodes (a pair: prologue node plus expression, C6); 5b1b put accessor values into the typed wire
walks; 5c2 made type names nodes inside spans and the stored local types nodes.

### Inventory (main at b912b2c, counted with gopls references)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

Restore clone's own file, 3 marked calls: the restored object's type `: T_x` / `: D_x` and its cast
` as unknown as T_x`, both over the restore object type (a registered class reads as its data type `D_x`), and the
array result `: unknown[]`. Four helpers wrote the first two, for the keyed walk, the typed restore and parse walks,
compact's typed build and parse's single pass.

The typed-wire files, 10 marked calls, 9 of them moved here (one inside a span helper with 6 calls),
and 3 writers of stored local types:

| Builder | Shape | Becomes |
| --- | --- | --- |
| `typedArrayTargetAnn` | `: T_x[number][]` | annotation of an indexed array type |
| `bindWireLocal` | ` as W_x` + stored type | returns the type, for the callers that cast their read |
| wire local by position | stored `W_x[number]`, `W_x[number][0]`, `Extract<…>[1]`, `Exclude<…>` | `wireTypeOf` and the type model |
| `wireIndexRead`, `requiredReadAccessor` | ` as W_x` on a read that may be null | cast on the accessor |
| `brandValue` | `(e as T_x)` | cast with TypeScript-only parentheses |
| branded and literal bigint | `BigInt(v) as T_x` | cast |
| loose fallback, untyped tuple | `: any` | annotation |
| optional slot, rest list | `: T_x \| undefined`, `: T_x[]` | annotation of a union, of an array |
| `bindBareObjectWire`, `narrowObjectMember` | `: Exclude<W_x, …>`, `: W_x` + stored type | annotation, same type stored |

One marked call stays in the typed-wire file: class parse's ` as string`, which only parse reaches (7f).

Body-level `any`s: `const r0: any = {…}` for an object its walk cannot type (the keyed walk: any index signature) or with a loose index signature,
`const r0: any = {}` for a merged union object, `const t0: any[] = []` for a tuple list. No `_`: this family reads
every loop variable and parameter it writes.

## Blockers

- **The builders are shared with parse and compact, which move later (7f).** Each returns a node, a value or a type, so
  it changes in place and no wrapper is needed (C2 / C16). The few lines of those families that change with it are
  listed under End state.
- **A cast node needs the object literal as its child**, so the type and the literal are built together: one
  `restoredObject` writes the whole `const r: T = {…};` in place of the four helpers.
- **The restore object `any`.** `restoredObject` writes it for every caller, as 7d1's copy helper does: the parser
  added the same text at the same place. With a loose index signature AND an optional inherited name the local has only
  its cast, and the parser adds nothing after a cast.
- **The stored local types.** After this part no family stores a type written as code, so `setLocalType` is the only
  setter, a type can no longer hold a code node, and the check for one goes.
- **Registered classes read as their data type.** `restoredObject` picks `D_x` when the node is built, so 5c2's
  import record still sees the `D_` name.

None other found. Checked: no marker API change, no cache or wire change, no docs page, the class serializer restore
wrapper's `classRebuild` is typed by 7a.

## Design

### End state

- Restore clone's spans, the typed restore walk's and the typed-wire builders' are constructs; every stored local type
  is a type of the model.
- An object its walk cannot type, a merged union object and a tuple list write their own `any`.
- `restoreFromJsonClone` is on the "types on nodes" list.
- A type of the model holds types and names only, never a code node.
- Lines of parse and compact that change with a shared helper, same output: parse's two single-pass object builds, the
  typed object, array, set and map parse, the union parse arm's object pair, and the object build compact restore and
  parse share. Compact restore's arrays, tuples, merged unions and keyed objects come from restore clone, so their types
  are nodes too. The type stored for a parsed Map's entry is gone: nothing read it.

### Stages

1. **Spec check.** Done on main at b912b2c, approved 2026-12-23; its findings are folded in above.
2. **Shared typed-wire builders.** Constructs and typed stored local types.
3. **Restored objects, arrays and lists.** `restoredObject`, the family's own `any`s, the array result; list the row.
4. **Types hold no code.** What wrote a type or a cast as code goes from the code nodes.
5. **Proof.** Planted mistakes, each seen failing (tried once in overlays, listed in the PR); the comparison tool full
   run after the final rebase.

## Tests

- Existing, expected strings unchanged: `typed_wire_test.go` (restore rows), `json_restore_clone_test.go`,
  `TestRenderPlainWireReader_*`, `TestRenderTypedDepLookups_NestedContainers` (`restoreFromJsonClone` row),
  `TestWireNameOf_FollowsTheWalkWireForm`, `fixed_flip_test.go`, `TestFixedTuplesNullPlaceholder_TypedRestAndEncoder`,
  union flat and union restore arm tests, class rebuild tests.
- New: each converted builder writes its type in typed output only (`typed_helpers_test.go`), the setters keep each
  type, and the typed walk's types and each form of `any` have a row (`typed_bodies_test.go`).
- Two tests read the text before the parser adds its `any`, so their wording changes:
  `TestTypedWire_LooseIndexSigBuildsUntypedTarget` looks for the type's name, not for any type, and one compact restore
  lifetime row expects the written `any`.
- One lifetime test goes, since a type has no field left that could hold a code node; the one that a walk drops its
  stored types now holds a type of the model.
- The "types on nodes" check covers `rjs`; seen failing.
- Go and JS suites as usual; the comparison tool, full run after the final rebase, `SAME` in every emit mode and
  target, warm equal to cold; the scriptc suites (full run and `--fixed-tuples`) with no skip count or pin raised.

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: byte-identical output, the comparison tool is the oracle.

## Out of scope

- Parse (its own spans, and class parse's ` as string` in the typed parse walk) and JSON compact (its restore object
  line): part 7f.
- Prepare clone: part 7d1. Unknown keys, validate, keyed JSON: part 7a.
- The factory and function level, deleting `tsannotate.EmittedFunction`: part 8a. `tsMark` and the text tools: 8b.

## Limits

- Until 8b, production still prints marked text and splits it.

## Done when

- Every span in the inventory is a construct; the stored local types are typed and no type can hold code; untyped restore
  objects write `any`.
- `restoreFromJsonClone` is on the "types on nodes" list; the check was seen failing once.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella is updated on merge, this todo moves to `docs/done/feature-generated-code-ast/` with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
