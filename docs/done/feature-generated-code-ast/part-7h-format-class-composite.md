---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 7h: types on nodes in format transform, the class handler module and the JSON composite

## Size

`complex`: one PR in `cachegen/typefunctions`, about 25 typed sites in three places that share little code, two of
them outside the walker (the `h/` class handler module and the JSON composite).
Merged from the umbrella's 7h (format transform), 7j (class handler and serializer)
and 7k (JSON composite) under the owner's balance rule (O1): format transform alone is four spans and
`classSerializerReg` none, too small for their own review; the same three were merged in phase A (part 3g).

Final size: `complex`, as planned: three places, no new construct.

## Status

Part 7h of the `feature-generated-code-ast` umbrella, phase C. Folds the umbrella's 7h, 7j and 7k. The unique key
helper (the umbrella's 7i) moved to part 7a, because validate's tree reaches it; the class serializer's one body span
(`classRebuild`) also moves in 7a, its first family (keyed JSON restore).

- Waits for part 6 and part 7a (7a converts `classRebuild` and the shared emitter helpers this part's files sit
  beside).
- Order: 7a → 7h → 7d1 → 7d2 → 7f, then 8a → 8b. This part shares no source file with 7d1, 7d2 or 7f, so it may run
  beside any one of them (only the test-only "types on nodes" list is shared: a trivial rebase). Must not run beside
  part 6, 7a, 8a or 8b.

## Problem

Same as every 7x (part 6's todo, Problem): TypeScript-only text is still written by hand as marked spans and patched
by a parser at the end. Here it is in three places:

- the format transform family's body (`v.name = ((v.name as string).toLowerCase()) as T_lower`);
- the `h/<id>` class handler module, a TypeScript-only module rendered for scriptc with every type spelled by string
  concatenation (`let des_X: ((data: D_X) => T_X) | undefined = undefined;`);
- the JSON composite (`jsonEncoder` / `jsonDecoder` / `jsonParse*`), which builds its own factory and inner function
  with `tsAnnIf` and `tsSpanIf` spans.

## Context

### What part 6 and 7a leave (plan against it; stage 1 re-checks)

Part 6's typed node surface, type model, typed signatures and "types on nodes" list, as described in part 6's todo
(sections Design and "The per-family recipe"); 7a's typed helpers. After 5c1 the composite's hoisted lines are
declaration nodes and its factory is a node tree; after 5c2 the composite's type names are type name nodes recorded
for imports. Part 6 typed the composite's inner function headers, its lookup line and its circular guard fetch, all
through the shared builders.

### Changes to this plan (checked on main at 0fdfb7c, approved 2026-12-22)

- `classSerializerReg` is built typed by the package tests already (its lifetime row); it still gets its own test.
- `ClassDataRef` loses its one caller, the `h/` module, and goes.
- The composite test runs all the checks a listed family gets, not the mark check alone.
- The `h/` module reports every name it writes, `T_`, `W_` and `D_` included. The renderer reads the run-types ones only,
  so its imports stay the resolver's; a test compares the two.
- No body-level `any` or `_` is left to the parser in any of these bodies (measured over the comparison corpus).

### Inventory (main at 0fdfb7c, by gopls references)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

**Format transform** (`formatTransform` row): 4 calls, all in the string arm:

- the read `(v as string)`: TypeScript-only parentheses plus a cast;
- the write-back `(expr) as T_x`: TypeScript-only parentheses around the transform, cast to the branded type.
- Body-level `any`s: none measured (the deleted scratch measurement described in part 7a's Context; format
  transform's insertions are all `_utl` / `_v` at function level, part 8a). Loose bodies (`TestRenderFormatTransform_ReadonlyStaysLoose`)
  keep `(v: any): any` from the signature (part 6).

**Class handler and serializer:**

- `classSerializerReg` (`csr`): no span; its root returns a string literal. Listed only.
- The `h/<id>` module (`ClassHandlerModuleBody`): not a function body, no walker, no marks: TypeScript always.
  About 14 hand-spelled types: the serialize and deserialize function types `(v: T_X) => W_X` /
  `(data: D_X | W_X) => T_X`, the two module-level `let` slots typed `(fn) | undefined`, the register function's
  constructor parameter (`abstract new (...args: never[]) => T_X`, or `new () => T_X`), the handler object parameter
  (`{serialize?: …; deserialize: …}`, optional or not), `_id?: FnTypeEntry | string`, `: void`, the default rebuild
  arrow `(data: D_X): T_X => {…}`, `let instance: T_X`, and the handler methods `ser(v: T_X): W_X`,
  `des(data: D_X): T_X`.

**JSON composite** (`json_composite.go`, the composite body builder): 4 spans; its lookup lines, inner function headers
and circular guard fetch are typed nodes since part 6:

- the decoder's wire local `let w: W_x` and `JSON.parse(s) as W_x`;
- the stringify cast `(JSON.stringify as (x: unknown) => string)` under the cast-stringify capability (two spans).

### Decisions that bind this part

O1, C2 / C16 (shared helpers and wrappers), C23 (body-level `any`s per 7x). Output byte for byte the same.

## Blockers

- **The `h/` module has no tree and no JS half.** It is a TypeScript module of fixed shape with no children. Solution:
  its code lines stay a text template (as type modules are printed text), but every type in it is a type-model value
  printed by the type printer, and the names it uses (`T_`, `W_`, `D_`, `FnTypeEntry`) come from the model's module
  and run-types name kinds. No marks to remove. Rejected: building the module as code nodes (phase A kept module
  layout and type modules as they are; no output or check gains from it).
- **The two `h/` type shapes** are in part 6's model: `codenode.ConstructorType` (`new () => T`),
  `codenode.AbstractConstructorType` (`abstract new (...args: never[]) => T`) and `codenode.ObjectType` with named,
  optional members (C32).
- **`typesOnNodes` lists walker families, and a composite has no walker.** Solution: the composite tree test
  (`json_composite_tree_test.go`) runs a listed family's checks (`checkTypesAreNodes`) over each typed composite's
  tree. Its `_utl` is part 8a's, like every factory's.
- **The `h/` module needs a type as text.** Solution: `codenode.PrintAs(codenode.Annotation(of, false), codenode.TS)`
  gives `: T` and the names it wrote, which feed the module's `NameList`; count the call in `TestPrintSites`.

None other found. Checked: the composite tree is covered by the tree check through its own table (part 3g); the
`h/` module's import record is the resolver's, unchanged (re-check: 5c2 records the names the module prints, and the
type printer reports the same names).

## Design

### End state

- Format transform's string arm is constructs; the row is on the "types on nodes" list.
- The `classSerializerReg` row is on the list, with a test of its typed text.
- The `h/` module's types are model values printed by the type printer; no type text is concatenated by hand there.
- The composite's spans are constructs, and its tree test runs the checks of a listed family.

### Stages

1. **Spec check.** Re-count the inventory, re-measure body-level `any`s for format transform and composites.
   Fold differences in.
2. **Format transform.** Constructs; listed.
3. **`csr`.** Listed (`jsonSchema` is since part 6).
4. **`h/` module.** Every type from the model.
5. **JSON composite.** Constructs; the tree test checks them.
6. **Proof.** Seen failing once (a span put back); the comparison tool full run after the final rebase.

## Tests

- Existing, expected strings unchanged: `TestRenderFormatTransform_CastsBrandedWrites`,
  `TestRenderFormatTransform_ReadonlyStaysLoose`, the class handler module tests, `TestRenderTypedDepLookups_NestedContainers`
  (its `jeCL` / `jdCL` composite rows), the JSON composite tests, the pure fn fetch tests.
- New: the `h/` module renders the same text for each registration shape
  (serialize and deserialize, deserialize only, neither, optional serialize, a rebuild problem).
- Go: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`; JS suites on a bootstrapped host.
- The comparison tool, full run after the final rebase: `SAME` in every emit mode and target, warm equal to cold.
- The scriptc suites (full run and `--fixed-tuples`) pass with no skip count or pin raised: the `h/` module and the
  composites only exist under scriptc-typed output, so this lane is where a slip shows.

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: byte-identical output, the comparison tool is the oracle.

## Out of scope

- The unique key helper and `classRebuild`: part 7a.
- Every other family: 7a, 7d1, 7d2, 7f.
- The factory level of every builder (the composite's `utl: RTUtils`, `_utl`, return cast), the override redirect,
  the typed delegate, deleting `tsannotate.EmittedFunction`: part 8a. `tsMark` and the text tools: part 8b.

## Limits

- The `h/` module's code lines stay a text template: only its types come from the model.
- Until 8b, production still prints marked text and splits it.

## Done when

- Format transform and `csr` are on the "types on nodes" list, and the composite tree test finds no marked text; each
  check was seen failing once.
- The `h/` module spells no type by hand; the composite cuts no type text.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella's part 7 line is updated on merge, this todo moves to `docs/done/feature-generated-code-ast/` with
  `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
