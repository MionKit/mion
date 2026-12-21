---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 7a: types on nodes in validate, validation errors, unique key, keyed JSON and unknown keys

## Size

`complex`: one PR in `cachegen/typefunctions` (plus the array format's call into the unique key helper in
`typefunctions/formats`), applying part 6's per-family recipe to five of the umbrella's families at once: about 25
TypeScript spans, two stored local types, the first body-level `any`s any family writes itself, and the first
conversions of eleven shared typed helpers. No new abstraction (part 6 owns the surface). Merged from the umbrella's
7a, 7b, 7c, 7g and 7i under the owner's balance rule (O1: merge small, split big): alone, keyed JSON has two spans and
validation errors none, so neither is worth its own review.

## Status

Part 7a of the `feature-generated-code-ast` umbrella, phase C. It folds the umbrella's 7a (validate), 7b (validation
errors), 7c (JSON keyed prepare and restore), 7g (unknown keys) and 7i (unique key).

- Waits for part 6 (the typed node surface, the type model, typed signatures, the "types on nodes" list) and so for
  all of phases A and B.
- First of the part 7 PRs. Order: 7a → 7h → 7d1 → 7d2 → 7f, then 8a → 8b.
- Must not run beside part 6, 7h (both touch the shared emitter helpers file and the class serializer file), 7d1
  (the clone helpers in the prepare clone file, the index key helpers), 7d2 or 7f (the typed-wire helpers file), 8a,
  8b.

## Problem

Typed output still comes from text: each TypeScript-only fragment is a `tsAnn` span wrapped in the mark byte, split
at the end by `factory.slots`, and `tsannotate.EmittedFunction` re-parses the typed factory to add the `any`s nobody wrote.
Part 6 built the typed node surface (annotation, cast, non-null, type arguments, function; a type model with one
printer) and moved the shared, family-less sites. This part moves five families' spans onto it, so their JS and
TypeScript renders come from typed nodes with no mark and no implicit `any` left.

Example (unknown keys over an array of objects, typed output today):

```text
marked: v.items.map(function(e0){...})            → tsannotate adds `?: any` to e0
after:  a function construct whose parameter e0 is typed any by the emitter (same TS text, no parser)
```

## Context

### What part 6 leaves (plan against it; stage 1 re-checks)

- Every node has a kind; one render visitor renders three modes: marked (production, kept, the typed text inside
  `tsMark`), js, ts. The tree check proves `JsText(marked) == js` and `TsText(marked) == ts` on every compiled tree.
- Typed constructs: annotation (`: T`, `?: T`), cast (`e as T`, `(e as T)`, `e as unknown as T`), non-null (`e!`),
  type arguments (`<A, B>`), function (parameters with type or none, optional flag, result, body). Built only on a
  typed walker; on an untyped walker the constructor returns the plain child or no node.
- The type model: module (`T_`, `W_`, `C_`, `D_`, handler), keyword, run-types name, index (`T_x[number]`), array,
  union, tuple, parenthesis, function type, predicate, generic, index-signature object, template literal, and the
  transitional raw text kind with its module list. One printer, one module walk feeding 5c2's import record.
- Shared sites already typed by part 6: signatures (`withRefs` gone), the inner function and ctx fn declarations, the
  dependency lookup (`utl.getRT<…>(…)!`), the pure fn fetch. The stored local type map holds typed values; its string
  setter is a wrapper storing raw text for unmoved families.
- The test-only "types on nodes" list: for a listed family the tree check fails on any mark in its js or ts render
  and on any implicit `any` inside its nodes (`tsannotate.EmittedFunction` over the ts render of the node changes
  nothing).
- After 5c2, a span that names a type module is a span node (text pieces plus type name nodes between the marks);
  spans with no name (`!`, `: any`) may still be plain marked text. Either way this part swaps it for a construct.

### The recipe (part 6's todo, section "The per-family recipe")

Inventory, replace each span with a construct holding a type-model value, write the body-level `any`s `tsannotate`
adds inside the family's nodes, convert a shared helper with its first family (string form stays a one-line wrapper
that prints the marked text), drop the family's raw type text, add the family to the "types on nodes" list, prove.

### Inventory (main at 191f505, non-test call sites counted on the Go AST; re-count in stage 1)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

The families this part lists (registry rows): `validate`, `validateStrict`, `validateUnionKeys`, `validationErrors`,
`validationErrorsStrict`, `validationErrorsUnionKeys`, `prepareForJsonMutate`, `restoreFromJsonMutate`,
`removeUnknownKeys`, `removeUnknownKeysShared`, `removeUnknownKeysRefuse`. Unique key is not a registry family: it is
the unique-items helper the array format calls inside validate and validation errors, so it must move with them
(a listed validate render holding a marked unique key span would fail the tree check).

Own spans:

| Where | Spans | Shapes |
| --- | --- | --- |
| validate union (multi-member typed-input union) | 1 | `(v as any)` child accessor cast |
| unknown keys object / tuple / native iterable | 3 + 1 stored local type | `!` (2), `new Map<A, B>` type args; entry local type |
| unique key helper (`UniqueItemsHelperArg`, key callbacks, key map) | 6 | `(src: T_x) => …`, `new Set<unknown>`, `new Map<unknown, unknown>`, `[T_k, T_v]` callback param (2), `: T_x` callback param |

Shared helpers this part reaches first (it converts them; the string form stays a wrapper for the families still
unmoved, deleted by the part that removes the last caller, else 8b):

| Helper | Spans | Also called by |
| --- | --- | --- |
| `depValExpr` (`!` on a dependency value) | 1 | validation errors |
| `formatValExpr` (` as string`) | 1 | validation errors |
| `castTS` (`(e as T_x…)`) | 2 | prepare clone, the wire tuple model's item read |
| `asTypeOfCode` (`e as T_x`) | 1 | typed-wire walks |
| `typedTargetAnn` (`: T_x` on a callback param) | 1 | typed-wire walks |
| `setTypeLocal` (stored local type, raw today) | setter | none: validate only |
| `untypedKindsGuard` (`(v as unknown)` in the flat union restore guard) | 2 | restore clone |
| `indexKey` / `indexRead` (`` as `${number}` ``, `!`) | 2 | prepare clone, typed-wire walks |
| `classRebuild` (`: any` on the rebuilt instance) | 1 | restore clone, compact restore, parse |
| `cloneTypeAnn` (accumulator `: W_x` / `: T_x`) | 2 | prepare clone, compact encode |
| `buildSafeObjectCloneCode` (`as any` entries, `: any` accumulator under keyed-write-order) | 2 | prepare clone |

Keyed JSON (mutate prepare and restore) has no span of its own: it reaches `untypedKindsGuard` (flat union restore)
and `classRebuild` (the class serializer restore wrapper). Validation errors has none either: it reaches
`depValExpr`, `formatValExpr`, `castTS`.

Body-level `any`s `tsannotate` adds today inside these families' bodies (measured 2026-12-20 with a deleted scratch
test: a walker per family and per root over the nested-containers fixture, a split index-signature object and a
`string | Inner` union, plain and scriptc profiles, with and without typed input; `Compile`, `newFactory`, then
`TsText(decl)` against `EmittedFunction(TsText(decl))`, insertions after the inner function's `{` counted as body):

- unknown keys (each of the three rows): `?: any` on the `.map(function(e0…)` closure parameter (8 per row on that
  fixture), `: any` on the `const _r` accumulator of a loose body (4 per row);
- validate and validation errors (all rows), keyed JSON: none in the body. Their insertions are all at function
  level (the factory's `_utl`, the inner function's `_v`): part 8a's.

The fixture is small; stage 1 re-measures on the comparison tool's corpus shapes the same way, filtered to the
family's nodes.

### Decisions that bind this part

- Owner O1 (merge small, split big); C2 / C16 (a shared helper converts with the first part whose walk reaches it,
  the old form stays a one-line wrapper, deleted by the part removing its last caller); C23 (body-level `any`s in each
  7x, function and factory level in part 8).
- Logic stays in the emitters: each type is decided when the node is built, by the same code that builds the node, in
  today's order. Typed choices (loose bodies, scriptc capabilities read from the `Profile`, typed input) stay where
  they are and pick typed values.
- Output byte for byte the same in every emit mode and target.

## Blockers

- **Unique key lives in another family's tree.** It is a format helper the array format calls inside validate and
  validation errors through the formats interface (`UniqueItemsHelperArg`). Listing validate while unique key still
  writes marked text would fail the "types on nodes" check. Solution: move unique key in this part. The formats
  interface method returns a node already (5c1); this part makes its spans constructs. Rejected: leaving unique key
  for a later part and exempting it from the check (a hole in the check that a later slip could hide in).
- **Keyed JSON and validation errors reach shared helpers only.** They cannot be listed until those helpers are
  typed. Solution: they come in the same PR as the families that convert those helpers.
- **Shared helpers have callers in families moved later.** Solution: the recipe's rule: the typed form is what this
  part's families call; the string form stays a one-line wrapper that prints the construct in marked mode, for
  prepare clone, restore clone, compact and parse. Never edit a sibling family's call site. The unknown keys object
  accumulator calls `cloneTypeAnn` and `buildSafeObjectCloneCode`, which live in the prepare clone file: converted here,
  wrappers there.
- **The `castTS` group is three spans today.** `tsAnn("(") + e + tsAnn(" as T)")` becomes one cast construct with
  TypeScript-only parentheses, which prints two marked spans. Same text after the split; allowed by part 6 as long as
  nothing reads marked text in between (stage 1 re-checks that `factory.slots` is the only reader).
- **Closure parameters need an explicit `any` that matches the parser's insertion byte for byte.** `tsannotate`
  writes `?: any` on an untyped parameter (optional, because the JS no longer says which parameters were) and `_` on
  an unused one. Solution: the unknown keys closure becomes part 6's function construct with its parameter marked
  optional and typed `any` when it has no type, decided when the node is built. Because the parser only inserts where
  nothing is written, output stays the same before part 8 removes it. The `_` prefix only where the emitter knows the
  name is unread (none measured in these families; re-check).
- **Accumulator `: any` under loose bodies.** The `const _r` accumulator of a loose unknown keys body has no type
  today (the loose gate empties `cloneTypeAnn`), and the parser adds `: any`. Solution: the converted `cloneTypeAnn`
  returns the annotation construct holding `any` on a loose body instead of nothing, for this family's call; the
  wrapper keeps today's empty answer for prepare clone and compact until 7d1 and 7f. Re-check that the loose gate is
  the only path that leaves `_r` untyped.
- **Union restore guard is shared with restore clone.** `untypedKindsGuard` sits in the wire model, called from the
  flat union restore, which both keyed JSON restore and restore clone use. Solution: typed form here (a cast with
  TypeScript-only parentheses through `unknown`); restore clone's path reaches the same typed builder, so no wrapper
  is needed if the call site is shared (re-check: one call site in the flat union file, used by both families).

None other found. Checked: no marker API change, no disk cache or wire change (only rendered text is stored), no docs
page describes the generated code form, no scriptc workaround changes (each still reads a `Profile` capability).

## Design

### End state

- The eleven registry rows above and the unique key helper write no TypeScript text: every span is a construct with
  a type-model value; the types come from the same places as today (`TypeRef` spellings, the wire model).
- Typed forms of `depValExpr`, `formatValExpr`, `castTS`, `asTypeOfCode`, `typedTargetAnn`, `untypedKindsGuard`,
  `indexKey`, `indexRead`, `classRebuild`, `cloneTypeAnn`, `buildSafeObjectCloneCode`; each string form a one-line
  wrapper for later families (or gone if this part removed its last caller: `setTypeLocal`'s raw use, and any helper
  whose remaining callers are all in this part).
- The two stored local types (validate's `setTypeLocal`, unknown keys' native iterable entry) pass typed values.
- The unknown keys closure parameters and loose accumulators write their own `any`.
- The "types on nodes" list holds the eleven rows and the unique key helper; the tree check proves no mark and no
  implicit `any` in their renders.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check.** Re-count the inventory on merged main (gopls references of `tsAnn`, `tsAnnIf`, the stored local
   type setter and the helpers above), sort each span into part 6's construct shapes, re-measure body-level `any`s,
   confirm the type model covers every shape (it should: these are all in part 6's inventory). Fold differences into
   this todo.
2. **Shared helpers.** Typed forms and wrappers, one commit per helper group (accessor helpers, index key helpers,
   class rebuild, clone accumulator helpers, union guard). The tree check's equivalence proves each.
3. **Validate and validation errors.** Their own span, typed local types; list the six rows.
4. **Unique key.** Its six spans; the array format call takes the typed node. Listed.
5. **Keyed JSON.** No own span: list the two rows (proves the reached helpers are typed).
6. **Unknown keys.** Three spans, the stored entry type, closure parameters and loose accumulators write `any`. List
   the three rows.
7. **Proof.** Seen failing once: put one span back as `tsAnn` and watch the "types on nodes" check fail; the
   comparison tool full run after the final rebase.

## Tests

- Existing typed tests pass with expected strings unchanged: `TestRenderTypedDepLookups_NestedContainers`,
  `TestCloneTypeAnn_TypesRemoveUnknownKeysAccumulator`, `TestRemoveUnknownKeys_NativeIterableUsesForOf`,
  `TestRemoveUnknownKeys_TypedObjectAccumulator`, `TestRemoveUnknownKeys_DeepNonDataMemberFollowsTheProfile`, the
  unique key tests, `TestTsMarks_*`, the signature tests.
- The "types on nodes" check now covers the eleven rows and the unique key helper; seen failing once with a span put
  back.
- New, one per converted shared helper: on a typed walker the typed form renders the same js and ts text as the
  wrapper's marked print split by `JsText` / `TsText`; on an untyped walker it returns the plain child or no node.
- Body-level `any`: a test renders unknown keys over an array of objects and a loose body and asserts the js and ts
  renders of the closure and accumulator (`function(e0?: any)`, `const _r: any`) come from the nodes: running
  `tsannotate.EmittedFunction` over the ts render changes nothing.
- Go: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`. JS suites on a bootstrapped host (`pnpm test`).
- The part 1 comparison tool (`pnpm miondevx core output-compare`), full run after the final rebase: `SAME` in every
  emit mode (`code`, `functions`, `both`, `ts`) and target, warm equal to cold; the summary in the PR.
- The scriptc suites (`pnpm miondevx core scriptc-suites`, full run and `--fixed-tuples`) pass with no skip count or
  pin raised.
- No marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/` (arms change shape, not behaviour).

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: output is byte-identical and the comparison tool plus the tree check's equivalence are the oracles.

## Out of scope

- Format transform, the class handler module and `classSerializerReg`, the JSON composite: part 7h.
- Prepare clone's own spans and its other helpers (`safeMemberCode`, `rawKeyCopy`, the wire type ref, the merged
  member accumulator): part 7d1.
- Restore clone, the typed restore walk and the typed-wire builders (`brandValue`, `bindWireLocal`, tuple builders, …):
  part 7d2.
- Parse and JSON compact, including their call sites of the helpers converted here: part 7f.
- The factory, the inner function's and ctx fns' parameters (`_utl`, `_v`, `?: any`), deleting
  `tsannotate.EmittedFunction`: part 8a. Deleting `tsMark`, the text tools, the marked mode, the raw type kind and the
  wrappers left: part 8b.

## Limits

- Until 8b, production still prints one marked string and splits it; the js and ts renders run in tests.
- The wrappers left here print marked text for families not yet moved; they are covered by the tree check's
  equivalence, not by the "types on nodes" check.

## Done when

- Every span in the inventory is a construct; validate's and unknown keys' stored local types are typed; the unknown
  keys closures and loose accumulators write their `any`.
- The eleven rows and the unique key helper are on the "types on nodes" list; the check was seen failing once.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella's part 7 line is updated on merge (7a done), this todo moves to `docs/done/feature-generated-code-ast/`
  with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
