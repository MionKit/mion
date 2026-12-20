---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 7h: types on nodes in format transform, the class handler module and the JSON composite

## Size

`complex`: one PR in `cachegen/typefunctions`, about 32 typed sites in three places that share little code, two of
them outside the walker (the `h/` class handler module and the JSON composite), plus possibly two type kinds the
type model lacks (see Blockers). Merged from the umbrella's 7h (format transform), 7j (class handler and serializer)
and 7k (JSON composite) under the owner's balance rule (O1): format transform alone is six spans and
`classSerializerReg` none, too small for their own review; the same three were merged in phase A (part 3g).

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
  with `tsAnnIf` spans and cuts its dependency lookup type text at `" => "` to swap the result type.

## Context

### What part 6 and 7a leave (plan against it; stage 1 re-checks)

Part 6's typed node surface, type model, typed signatures and "types on nodes" list, as described in part 6's todo
(sections Design and "The per-family recipe"); 7a's typed helpers. After 5c1c the composite's hoisted lines are
declaration nodes and its factory is a node tree; after 5c2 the composite's type names are type name nodes recorded
for imports. Part 6 kept the pure fn fetch's string form as a one-line wrapper only for the composite.

### Inventory (main at 191f505, non-test call sites on the Go AST; re-count in stage 1)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

**Format transform** (`formatTransform` row): 5 spans in the string arm and 1 in the indexed element helper:

- the read `(v as string)`: TypeScript-only parentheses plus a cast;
- the write-back `(expr) as T_x`: TypeScript-only parentheses around the transform, cast to the branded type;
- the loop element `v[i]!` (non-null under `noUncheckedIndexedAccess`).
- Body-level `any`s: none measured (the deleted scratch measurement described in part 7a's Context; format
  transform's insertions are all `_utl` / `_v` at function level, part 8a). Loose bodies (`TestRenderFormatTransform_ReadonlyStaysLoose`)
  keep `(v: any): any` from the signature (part 6).

**Class handler and serializer:**

- `classSerializerReg` (`csr`): no span; its root returns a string literal. Listed only.
- `jsonSchema` (`jsc`): no span (its `JsonSchemaDoc` result is in the signature, part 6). Listed only. It rides here
  because it has no other part (C8 put it with the class serializer in phase A).
- The `h/<id>` module (`ClassHandlerModuleBody`): not a function body, no walker, no marks: TypeScript always.
  About 14 hand-spelled types: the serialize and deserialize function types `(v: T_X) => W_X` /
  `(data: D_X | W_X) => T_X`, the two module-level `let` slots typed `(fn) | undefined`, the register function's
  constructor parameter (`abstract new (...args: never[]) => T_X`, or `new () => T_X`), the handler object parameter
  (`{serialize?: …; deserialize: …}`, optional or not), `_id?: FnTypeEntry | string`, `: void`, the default rebuild
  arrow `(data: D_X): T_X => {…}`, `let instance: T_X`, and the handler methods `ser(v: T_X): W_X`,
  `des(data: D_X): T_X`.

**JSON composite** (`json_composite.go`, the composite body builder): 13 `tsAnnIf` spans and two text cuts:

- the lookup line `utl.getRT<lookup>('<key>')!.fn` (type arguments, non-null);
- the decoder's wire local `let w: W_x` and `JSON.parse(s) as W_x`;
- the stringify cast `(JSON.stringify as (x: unknown) => string)` under the cast-stringify capability;
- the circular guard fetch's `!` (after the pure fn fetch, whose string form part 6 kept for the composite);
- the inner function headers: `(v: <param>): <result>`, `(s: string): <decodeResult>` (three times);
- **two text reads on type text**: when the root throws or is void, the lookup type text is cut at its last `" => "`
  and given `never` or `undefined` as its result; a loose untyped encoder gets `(v: any, ...rest: any[]) => unknown`
  spelled inline.

### Decisions that bind this part

O1, C2 / C16 (shared helpers and wrappers), C23 (body-level `any`s per 7x; the composite's own factory and function
header are this part's, as part 6's todo assigns: "The JSON composite's own factory text and its `" => "` cut on
lookup text: 7k"). Output byte for byte the same.

## Blockers

- **The `h/` module has no tree and no JS half.** It is a TypeScript module of fixed shape with no children. Solution:
  its code lines stay a text template (as type modules are printed text), but every type in it is a type-model value
  printed by the type printer, and the names it uses (`T_`, `W_`, `D_`, `FnTypeEntry`) come from the model's module
  and run-types name kinds. No marks to remove. Rejected: building the module as code nodes (phase A kept module
  layout and type modules as they are; no output or check gains from it).
- **Two type shapes the model may lack.** The `h/` module needs a constructor type (`abstract new (...args: never[])
  => T`, `new () => T`) and an object type with named, optionally optional members (`{serialize?: F; deserialize:
  F}`). Part 6's inventory was the marked spans, which use neither. Solution: stage 1 checks part 6's kinds; a
  missing one is added here with its printer row, module walk row and coverage row (the visitor rule), named in the
  PR. Open for the owner (see the planning report): whether part 6 should add them instead.
- **The `" => "` cuts read printed type text.** Solution: part 6 made lookup types function-type values; the
  composite asks for the lookup type with its result replaced (a field set on the value: `never`, `undefined`), and
  the loose encoder's lookup is a function type value. No text read left in the composite. Related, so fixed here
  with a test (repo rule).
- **The pure fn fetch wrapper.** Part 6 kept its string form only for the composite. Solution: the composite calls the
  typed form; the wrapper has no caller left and goes here (C16).
- **The composite builds its own factory.** Its inner function header is a function construct (parameter `v` or `s`
  with its type, result type), its lookup lines are type-argument and non-null constructs. Its factory-level `utl`
  type and `_utl` are part 8a's, like every factory.

None other found. Checked: the composite tree is covered by the tree check through its own table (part 3g); the
`h/` module's import record is the resolver's, unchanged (re-check: 5c2 records the names the module prints, and the
type printer reports the same names).

## Design

### End state

- Format transform's string arm and indexed element are constructs; the row is on the "types on nodes" list.
- `classSerializerReg` and `jsonSchema` rows are on the list (no span to move).
- The `h/` module's types are model values printed by the type printer; no type text is concatenated by hand there.
- The composite's spans are constructs, its inner function header a function construct, its lookup types function
  type values with no `" => "` cut; composites are on the list (the tree check's composite table).
- The pure fn fetch string wrapper is gone.

### Stages

1. **Spec check.** Re-count the inventory, re-measure body-level `any`s for format transform and composites, check
   the type model for the two `h/` shapes; fold differences in.
2. **Format transform.** Constructs; listed.
3. **`csr` and `jsonSchema`.** Listed.
4. **`h/` module.** Missing type kinds if any (with coverage rows); every type from the model.
5. **JSON composite.** Constructs, typed lookup result replacement, function header; pure fn fetch wrapper deleted;
   composites listed.
6. **Proof.** Seen failing once (a span put back); the comparison tool full run after the final rebase.

## Tests

- Existing, expected strings unchanged: `TestRenderFormatTransform_CastsBrandedWrites`,
  `TestRenderFormatTransform_ReadonlyStaysLoose`, the class handler module tests, `TestRenderTypedDepLookups_NestedContainers`
  (its `jeCL` / `jdCL` composite rows), the JSON composite tests, the pure fn fetch tests.
- New: the composite's throwing root and void root lookups (`=> never`, `=> undefined`) and the loose encoder lookup
  come from the typed value (one row each); the `h/` module renders the same text for each registration shape
  (serialize and deserialize, deserialize only, neither, optional serialize, a rebuild problem).
- New type kinds, if added: coverage rows seen failing with the row removed.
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

- Format transform, `csr`, `jsonSchema` and the composites are on the "types on nodes" list; the check was seen
  failing once.
- The `h/` module spells no type by hand; the composite cuts no type text; the pure fn fetch wrapper is gone.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella's part 7 line is updated on merge, this todo moves to `docs/done/feature-generated-code-ast/` with
  `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
