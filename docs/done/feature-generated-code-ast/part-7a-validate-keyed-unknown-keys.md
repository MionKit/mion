---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 7a: types on nodes in validate, validation errors, unique key, keyed JSON and unknown keys

## Size

`complex`: one PR in `cachegen/typefunctions` (plus the array format's call into the unique key helper in
`typefunctions/formats`), applying part 6's per-family recipe to five of the umbrella's families at once: about 20
TypeScript spans, two stored local types, the first body-level `any`s any family writes itself, and the first
conversions of 14 shared typed helpers. No new abstraction (part 6 owns the surface). Merged from the umbrella's
7a, 7b, 7c, 7g and 7i under the owner's balance rule (O1: merge small, split big): alone, keyed JSON and
validation errors have no span, so neither is worth its own review.

Final size: `complex`, as planned: one area, one new method on the formats interface, no new construct.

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

- One printer visitor writes a tree three ways: marked (`Src()`, production), JS and TypeScript (`codenode.PrintAs`,
  tests only). The tree check proves the last two equal the split halves of the first on every compiled tree.
- Typed constructs (`codenode/typed.go`): `Annotation`, `Cast` with its form, `NonNull`, `Unread` (`_` before a name),
  `TypeArguments`, `Function`; on a value `Accessor.As` and `Accessor.NonNull`. The gate is `w.ts()` (`tsonly.go`); a
  construct given a nil type is its child, or no node.
- The type model (`codenode/tstype.go`), one constructor per shape in this inventory. `CodeType` wraps a type still
  written as a node.
- Shared sites already typed: signatures, the inner function and hoisted functions, the factory header, the dependency
  lookup, the pure fn fetch, `EmitContext.nonNull` (so the `!` that `depValExpr` adds is done). A local's type is set
  with `setLocalType`; `setLocalVarType` wraps a node for unmoved families.
- The test-only `typesOnNodes` list: for a listed family the tree check fails on any marked text and on anything
  `tsannotate.EmittedFunction` would still add inside the inner function's body.

### The recipe (part 6's todo, section "The per-family recipe")

Follow it step by step; it has the swap table, the measured list of what the parser adds per family, and the split of
the spans left. A helper that already returns a node or a value needs no wrapper: a typed construct prints the same
marked text for a family not yet moved. "Wrapper" and "string form" below mean only a helper that returns a string.

### Inventory (re-counted on main at bdbd4a2 with gopls references, after part 6)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

The families this part lists (registry rows): `validate`, `validateStrict`, `validateUnionKeys`, `validationErrors`,
`validationErrorsStrict`, `validationErrorsUnionKeys`, `prepareForJsonMutate`, `restoreFromJsonMutate`,
`removeUnknownKeys`, `removeUnknownKeysShared`, `removeUnknownKeysRefuse`. Unique key is not a registry family: it is
the unique-items helper the array format calls inside validate and validation errors, so it must move with them
(a listed validate render holding a marked unique key span would fail the tree check).

Own spans:

| Where | Spans | Shapes |
| --- | --- | --- |
| validate union (multi-member typed-input union) | 1 | `(v as any)` child accessor cast, real parentheses |
| unknown keys tuple rest | 1 | `(slice as T_x[])` |
| unknown keys native iterable | 1 + 1 stored local type | `new Map<A, B>` type args; entry local type |
| unique key helper (`UniqueItemsHelperArg`, `pairAnn`) | 3 | `new Set<unknown>`, `new Map<unknown, unknown>`, `[T_k, T_v]` callback param; its `: T_x` ones go through `typedTargetAnn` |

Shared helpers this part reaches first (converted in place, no wrapper: a node prints the same marks for the families
still unmoved):

| Helper | Spans | Also called by |
| --- | --- | --- |
| `formatValExpr` (` as string`) | 1 | validation errors |
| `castTS` (`(e as T_x…)`) | 2 | prepare clone, the wire tuple model's item read |
| `asTypeOfCode` (`e as T_x`) | 1 | typed-wire walks |
| `typedTargetAnn` (`: T_x` on a callback param) | 1 | prepare clone, typed-wire walks |
| `setTypeLocal` (stored local type, raw today) | setter | prepare clone |
| `containsLoop`, `iterableTypeArgs`, `setIterableItemType` (the `contains` check's item type) | setter | validation errors, parse |
| `cloneObjectInitCast` (`{…} as unknown as T_x`) | through `cloneTypeAnn` | prepare clone |
| `untypedKindsGuard` (`(v as unknown)` in the flat union restore guard) | 2 | restore clone |
| `indexKey` (`` as `${number}` ``, a `codenode.WordType`) | 1 | prepare clone, typed-wire walks |
| `classRebuild` (`: any` on the rebuilt instance) | 1 | restore clone, compact restore, parse |
| `cloneTypeAnn` (accumulator `: W_x` / `: T_x`) | 2 | prepare clone, compact encode |
| `buildSafeObjectCloneCode` (`as any` entries, `: any` accumulator under keyed-write-order) | 2 | prepare clone |

Keyed JSON (mutate prepare and restore) has no span of its own: it reaches `untypedKindsGuard` (flat union restore)
and `classRebuild` (the class serializer restore wrapper). Validation errors has none either: it reaches
`formatValExpr`, `castTS`.

Body-level `any`s `tsannotate` adds today inside these families' bodies (measured 2026-12-20 with a deleted scratch
test: a walker per family and per root over the nested-containers fixture, a split index-signature object and a
`string | Inner` union, plain and scriptc profiles, with and without typed input; `Compile`, `newFactory`, then
`TsText(decl)` against `EmittedFunction(TsText(decl))`, insertions after the inner function's `{` counted as body):

- unknown keys (each of the three rows): `?: any` on the `.map(function(e0…)` closure parameter (8 per row on that
  fixture), `: any` on the `const _r` accumulator of a loose body (4 per row);
- keyed JSON: `: any[]` on the prepare's `const ml0 = []`.
- validate and validation errors: the fixture showed none, the comparison corpus does (part 6 measured it): `?: any` on
  the parameter of an arrow called in place (`((dtp) => …)(v)`), `: any` on the unset locals of a longer `let`, and `_`
  on a loop variable nothing reads (`for (const item0 of …)`).

### Decisions that bind this part

- Owner O1 (merge small, split big); C2 / C16 (a shared helper converts with the first part whose walk reaches it,
  the old form stays a one-line wrapper, deleted by the part removing its last caller); C23 (body-level `any`s in each
  7x, function and factory level in part 8).
- Logic stays in the emitters: each type is decided when the node is built, by the same code that builds the node, in
  today's order. Typed choices (loose bodies, scriptc capabilities read from the `Profile`, typed input) stay where
  they are and pick typed values.
- Output byte for byte the same in every emit mode and target.

### Changes to this plan (checked on main at bdbd4a2, approved 2026-12-22)

- No wrapper: every helper above returns a node or a value, so each changes in place under its own name and the unmoved
  callers get the same marked text.
- `castSlice` stays marked for its three prepare clone calls, one of which passes `"(null | "` as text; unknown keys
  builds its cast itself.
- `cloneTypeAnn` loses its prefix and `cloneObjectInitCast` takes the literal it casts, so four call sites in prepare clone
  and compact change with them, same output.
- Validate's `any`s are written in the `formats` packages, whose context cannot say the output is typed: its interface
  gets one method that hands a type back only there.
- Unique key moves in the validate commit: the check fails validate while it still writes marks.
- `new Set<>()`, broken TypeScript written for an item with no type name, becomes `new Set()`. No comparison input has
  one, only a Go fixture.
- The "types on nodes" check also fails a listed family that writes a type as code (`CodeType`).

Found while building:

- The parameter a hoisted text function adds (`pnFn`, `okObj`, `cntObj`, `ckObj`) stays untyped here: part 8a owns
  function parameters.
- The ordinary object copy takes its type from the caller (`buildSafeObjectCloneCode`), so prepare clone and compact
  still leave an untyped one to the parser until 7d1 and 7f. The keyed-write-order copy writes its own `any`.
- No unread name exists in an unknown keys body: an item function is written only when its item is used.
- Three more places name something unread: a `contains` item and a `propertyNames` key with a `never` child, and a
  unique key callback whose key never varies. They write their `_` too.
- The tree check now fails on a body that does not parse: `tsannotate` returns such a body unchanged, so the check
  passed it.
- Four more sibling call sites changed with a helper's parameters: prepare clone's two object copies
  (`buildSafeObjectCloneCode` takes the type of its copy) and parse's two `contains` loops (their head needs the body).

## Blockers

- **Unique key lives in another family's tree.** It is a format helper the array format calls inside validate and
  validation errors through the formats interface (`UniqueItemsHelperArg`). Listing validate while unique key still
  writes marked text would fail the "types on nodes" check. Solution: move unique key in this part. The formats
  interface method returns a node already (5c1); this part makes its spans constructs. Rejected: leaving unique key
  for a later part and exempting it from the check (a hole in the check that a later slip could hide in).
- **Keyed JSON and validation errors reach shared helpers only.** They cannot be listed until those helpers are
  typed. Solution: they come in the same PR as the families that convert those helpers.
- **Shared helpers have callers in families moved later.** Solution: each helper returns a node, which prints
  the same marks for prepare clone, restore clone, compact and parse, so it changes in place. Eight sibling call sites change
  with a helper's parameters, same output.
- **The `castTS` group is three spans today.** `tsAnn("(") + e + tsAnn(" as T)")` becomes one cast construct with
  TypeScript-only parentheses, which prints two marked spans. Same text after the split; allowed by part 6 as long as
  nothing reads marked text in between (stage 1 re-checks that `factory.slots` is the only reader).
- **Closure parameters need an explicit `any` that matches the parser's insertion byte for byte.** `tsannotate`
  writes `?: any` on an untyped parameter (optional, because the JS no longer says which parameters were) and `_` on
  an unused one. Solution: the unknown keys closure becomes part 6's function construct with its parameter marked
  optional and typed `any` when it has no type, decided when the node is built. Because the parser only inserts where
  nothing is written, output stays the same before part 8 removes it. The `_` prefix only where the emitter knows the
  name is unread: validate's `item0` and `entry0` loop variables (recipe step 4).
- **Accumulator `: any` under loose bodies.** The `const _r` accumulator of a loose unknown keys body has no type
  today (the loose gate empties `cloneTypeAnn`), and the parser adds `: any`. Solution: `copyType` gives
  this family `any` where `cloneType` has no type, and `cloneTypeAnn` keeps its empty answer for prepare clone and
  compact. An index signature's fresh `{}` writes `any` too; a class copy (`Object.create(…)`) never does.
- **Union restore guard is shared with restore clone.** `untypedKindsGuard` sits in the wire model, called from the
  flat union restore, which both keyed JSON restore and restore clone use. Solution: a cast to `unknown`,
  changed in place.

None other found. Checked: no marker API change, no disk cache or wire change (only rendered text is stored), no docs
page describes the generated code form, no scriptc workaround changes (each still reads a `Profile` capability).

## Design

### End state

- The eleven registry rows above and the unique key helper write no TypeScript text: every span is a construct with
  a type-model value; the types come from the same places as today (`TypeRef` spellings, the wire model).
- Typed forms of `formatValExpr`, `castTS`, `asTypeOfCode`, `typedTargetAnn`, `untypedKindsGuard`,
  `indexKey`, `classRebuild`, `cloneTypeAnn`, `buildSafeObjectCloneCode`, under the same names.
- The two stored local types (validate's `setTypeLocal`, unknown keys' native iterable entry) pass typed values.
- Every untyped name in these bodies writes its own `any`, as recipe step 4 lists: unknown keys' closure parameters and
  loose accumulators, validate's in-place arrows and unset locals, keyed prepare's empty list (`: any[]`). Validate's
  unread loop variables write `_`.
- The "types on nodes" list holds the eleven rows, which cover the unique key helper; the tree check proves no mark, no
  type written as code and no implicit `any` in their bodies.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check.** Re-count the inventory on merged main (gopls references of `tsAnn`, `tsAnnIf`, the stored local
   type setter and the helpers above), sort each span into part 6's construct shapes, re-measure body-level `any`s,
   confirm the type model covers every shape (it should: these are all in part 6's inventory). Fold differences into
   this todo.
2. **Shared helpers.** Converted in place, in one commit, the stored local types and the `new Map` arguments with them. The tree check's equivalence proves each.
3. **Validate and validation errors, with unique key.** Their spans, their `any`s and `_`; list the
   six rows.
4. **Keyed JSON.** No own span; `: any[]` on the prepare's empty list. List the two rows (proves the reached helpers
   are typed).
5. **Unknown keys.** The rest cast; closure parameters and loose accumulators write `any`. List
   the three rows.
6. **Proof.** 26 planted mistakes, each seen failing (tried once in overlays, listed in the PR); the comparison tool full run after the final rebase.

## Tests

- Existing typed tests pass with expected strings unchanged: `TestRenderTypedDepLookups_NestedContainers`,
  `TestCloneTypeAnn_TypesRemoveUnknownKeysAccumulator`, `TestRemoveUnknownKeys_NativeIterableUsesForOf`,
  `TestRemoveUnknownKeys_TypedObjectAccumulator`, `TestRemoveUnknownKeys_DeepNonDataMemberFollowsTheProfile`, the
  unique key tests, `TestTsMarks_*`, the signature tests.
- The "types on nodes" check now covers the eleven rows. A test pins that it fails a listed family on a mark, a type
  written as code, a binding left to the parser and a body that does not parse.
- New (`typed_helpers_test.go`): what each converted helper prints on a typed and on an untyped walker.
- New (`typed_bodies_test.go`): the `any` and `_` each family writes, in typed and untyped output; the tree check proves
  the parser adds nothing in those bodies.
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
- Prepare clone's own spans and its other helpers (`rawKeyCopy`, the wire type ref, the merged member accumulator): part
  7d1.
- Restore clone, the typed restore walk and the typed-wire builders (`brandValue`, `bindWireLocal`, tuple builders, …):
  part 7d2.
- Parse and JSON compact, beyond the call sites named under Changes: part 7f.
- The factory, the inner function's and ctx fns' parameters (`_utl`, `_v`, `?: any`), deleting
  `tsannotate.EmittedFunction`: part 8a. Deleting `tsMark`, the text tools, the marked mode and the
  wrappers left: part 8b.

## Limits

- Until 8b, production still prints one marked string and splits it; the js and ts renders run in tests.
- `castSlice` still writes marks, for prepare clone only: the tree check's equivalence covers it.

## Done when

- Every span in the inventory is a construct; validate's and unknown keys' stored local types are typed; every untyped
  or unread name in these bodies writes its `any` or `_` (the hoisted text functions' parameter is 8a's).
- The eleven rows, which cover the unique key helper, are on the "types on nodes" list; the check was seen failing.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella's part 7 line is updated on merge (7a done), this todo moves to `docs/done/feature-generated-code-ast/`
  with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
