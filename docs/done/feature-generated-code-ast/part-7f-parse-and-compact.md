---
type: chore
spec: full-plan
size: complex
final-size: medium
status: done
created: 2026-12-20
---

# Generated code as nodes, part 7f: types on nodes in parse and JSON compact

## Size

`complex` as planned, `medium` after the check against main: about 40 production lines in `cachegen/typefunctions`, no
new abstraction. One PR for parse's own spans, class parse's in the typed walk, the `any`s and `_`s parse and compact
leave to the parser, and the ten parse and compact registry rows. Merged from the umbrella's 7f (parse) and 7e (JSON
compact) under the owner's balance rule (O1).

Final size: `medium`, one area, no new construct.

## Status

Part 7f of the `feature-generated-code-ast` umbrella, phase C. Folds the umbrella's 7e (JSON compact).

- Built after parts 6, 7a, 7h, 7d1 and 7d2, on main at 7c6d7a4. Last of the part 7 PRs, then 8a → 8b.

## Problem

Same as every 7x (part 6's todo, Problem). Parse (eight registry rows: clone, mutate and compact strategies, with
strict and union-keys variants) annotates its result arrays and union locals, and under typed input runs the typed
parse walk (class parse, map parse, union parse arms). JSON compact (`compactForJson`, `compactFromJson`) annotates
through helpers the clone parts own, plus one restore object line of its own.

## Context

### What the earlier parts leave

Part 6's typed node surface, type model and typed signatures. Every shared clone and typed-wire builder writes typed
nodes. No local type is stored as text. A type can no longer hold code.

### Inventory (gopls references and the parser's additions, main at 7c6d7a4)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

Marked spans, five:

- `parse.go`: the array result and the tuple result, `: unknown[]`;
- `parse_union.go`: the union try arm's `let el0: any` (a member that rebuilds its value reassigns a narrowed local);
- `parse_union_group.go`: the grouped predicate's hoisted function takes its parameter as text `x0: any`;
- `typed_wire.go`: class parse's ` as string` on the Date argument.

JSON compact has none.

What the parser adds in bodies of these families, over the comparison corpus:

- `: any` on `const r0 = {}`, compact object parse and keyed object parse (`parse.go`);
- `: any` on a merged union's `const src0`, `{}` or `{...v}` (`parse_union.go`);
- `: any` on compact restore's `const r0 = {…}` (`json_compact_restore.go`);
- `_` on the entry of compact encode's Set or Map loop (`json_compact.go`).

The corpus never reaches three more `_`, a constructed type does: the grouped predicate's loops over a Set's items, a
Map's entries and an object's property names (`parse_union_group.go`), when the check inside is a constant.

## Blockers

- **Object result `any`s.** Solution: each place writes its annotation construct. The "types on nodes" check proves it
  per tree.
- **Unread loop names.** Solution: `ctx.declared` with the check as the body. The key loop of an index signature stays
  plain: its key is always read, by the unsafe key check that opens the loop.
- **The hoisted predicate's parameter is text today.** Solution: `createFnInContext` takes `codenode.Param`s
  and `typeCtxFn` keeps a type already set; the predicate passes one typed `any`.

None other found. Checked: no marker API change, no cache or wire change, no docs page. Parse's error paths are
values since 5b2 and carry no type text.

## Design

### End state

- Parse's spans and the typed parse walk's spans are constructs; the hoisted predicate's parameter is typed.
- Compact's restore object and parse's source locals write their `any`, its unread names their `_`.
- Every walker family writes the types inside its function bodies as nodes, so the "types on nodes" check runs on every
  typed walker, with no list of families to join. The factory's hoisted lines and headers are 8a's.
- One helper hoists a body over an accessor: the walker's third dispatch tier and prepare clone share it.
- One helper copies a Set's or Map's entries, for prepare clone and compact encode (`iterableCopy`), so an unnamed one
  is `any[]` in both.

### Stages

1. **Spec checked against main.**
2. **Hoisted functions take typed parameters.** `createFnInContext` takes `codenode.Param`s, a set type is kept; one
   hoisting helper (`Walker.hoistOver`); the predicate's `any`.
3. **Parse writes its types.** Spans, class parse's cast, `any`s, `_`s.
4. **Compact writes its `any` and underscore.** The check covers every family.
5. **Proof and planted mistakes.**
6. **Spec closed and kept-for-later list.**

## Tests

- Existing, expected strings unchanged: the parse tests (`parse_*_test.go`, but for the one reworded below),
  `TestTypedWireParse_BreaksNonRootObjectCycle`, `typed_wire_test.go` parse and compact rows, `json_compact_wire_type_test.go`, `union_flat_compact_test.go`,
  `wire_compact_keyed_test.go`, `TestSignatureText_EveryFamily`, `TestRenderTypedDepLookups_NestedContainers`
  (`parseClone` row), `TestRepeatedIndexSignatureSweepsOnce` (compact rows), `fixed_flip_test.go`.
- New: one row per place in the inventory, typed body and its JS twin, the three loops the corpus never reaches included;
  a parameter type set by the caller is kept.
- Reworded, as they read the text before the parser added the same `any`: the compact restore row of
  `TestCodeNodes_FreedAfterPrint_WalkerKeptAlive`, `TestParseEmitter_SinglePassTypedObjectLiteral`.
- The "types on nodes" check, seen failing on a mark in any family with no list entry.
- Go and JS suites as usual; the comparison tool, full run after the final rebase, `SAME` in every emit mode and
  target, warm equal to cold; the scriptc suites (full run and `--fixed-tuples`) with no skip count or pin raised.

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: byte-identical output, the comparison tool is the oracle.

## Out of scope

- The other families: 7a, 7h, 7d1, 7d2.
- The factory and function level (`_utl`, `_v`, `?: any` on the inner function's and ctx fns' parameters), the
  override redirect and typed delegate, deleting `tsannotate.EmittedFunction`: part 8a. `tsMark`, the text tools and
  the marked mode: part 8b.

## Limits

- Until 8b, production still prints marked text and splits it.

## Done when

- Every span in the inventory is a construct; parse's and compact's untyped locals write `any`.
- The "types on nodes" check runs on every typed walker; seen failing with a mark put back.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella is updated on merge, this todo moves to `docs/done/feature-generated-code-ast/` with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
