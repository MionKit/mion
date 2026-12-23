---
type: chore
spec: full-plan
size: complex
final-size: medium
status: done
created: 2026-12-20
---

# Generated code as nodes, part 8a: typed factories and function headers, `tsannotate.EmittedFunction` gone

## Size

`complex`: one PR in `cachegen/typefunctions` plus `cachegen/tsannotate`. It types what the redirect and the delegate
still write by hand and the function headers' `any` and `_` that part 6 left to part 8 (the factory's unread `utl`, the
inner function's and ctx fns' untyped or unread parameters), adds the facts that decide `_` prefixes (does a function
read its parameter), and deletes the parser pass on mion's own output. The umbrella's part 8 is split in two by size
(its planning was told to decide): this part makes every typed factory explicit; 8b switches production to two renders
and deletes the marks and the text tools.

Final size: `medium`. Main new surface: `Declaration.Typed`, `MarkUnread`, `codenode.Declared`, `formats.AnyParam`
and the `utl` leaf. No new node kind.

## Status

Part 8a of the `feature-generated-code-ast` umbrella, phase C.

- Built after part 6 and every part 7, on main at 4faf242. Next: 8b.

## Problem

After the part 7 PRs every family body writes its own types. Two kinds of TypeScript text are still hand-written or
patched in:

- **Factory level**: the override redirect's arrow (`(v: any, pth?: any, er?: any): any => f(v, pth, er)`, 6 `tsAnnIf`
  spans), the typed delegate's inner function (`(v: unknown): T_x`, `let w: W_x`, `v as W_x`, 4 spans).
- **Function headers patched by the parser**: `tsannotate.EmittedFunction` re-parses every typed factory and inserts
  `_` on unused parameters (most often the factory's `utl` and the inner function's `v`), `?: any` / `: any` on
  untyped parameters (ctx fn and inner parameters part 6 left untyped), and renames a predicate's parameter with it
  (`_v is T_x`).

Measured 2026-12-20 (a deleted scratch test: a walker per family and root over a small fixture, `Compile` and
the factory wrap typed, `TsText` against `EmittedFunction(TsText)`, insertions before the inner function's body counted
as function level): every family has function-level insertions except the validation errors rows; for example
`jsonSchema` and `classSerializerReg` two per factory (`_utl`, `_v`), validate about one per factory (`_utl`),
removeUnknownKeys about two. Part 6's own measurement: 172 of 354 typed factories changed by the pass.

## Context

### What the earlier parts leave (plan against it; stage 1 re-checks)

- 5c1: the factory is one node tree built by one factory builder for the walker entry, the typed delegate, the
  override redirect and the JSON composite (the always-throw entry has no factory: its `createRTFn` slot is
  `undefined`). One print point per factory calls `factory.slots`, which runs `tsannotate.EmittedFunction(TsText(decl))` in
  emitMode `ts`.
- Part 6: the function construct (parameters with type or none, optional flag, result), typed signatures, and as
  function constructs the inner function, the hoisted functions and the factory header (`ClosureTypes` holds types, the
  return cast is a cast construct). `Param.Unread` writes the `_`; an unread factory `utl` only needs that flag. Part 6
  left their explicit `?: any` / `_` and the factory's `_utl` to this part.
- Parts 7a to 7f: every body-level `any` written by its family; every walker and composite tree free of marked text,
  which the tree check proves for every family. Part 6 typed the composite's inner function header; its factory's `_utl`
  is this part's. A hoisted function takes `codenode.Param`s, and a parameter whose type the caller set keeps it
  (`createFnInContext`, `typeCtxFn`).
- **Marked text left for this part**, all of it (gopls references, after 7f):
  - `override.go`: 6 `tsAnnIf` calls, the redirect's arrow;
  - `typed_delegate.go`: 1 `tsAnn`, 3 `tsSpan`, 1 `named` and 1 `valueRef`.
- **What the parser still adds**, measured on main at #899 with a probe in the one call site. Corpus: the 7 typed rows
  of the comparison input, 41,655 typed factories, 19,491 changed. Go suite: 3,303 typed factories, 1,416 changed.

  | Added | Corpus | Go suite |
  |---|---|---|
  | factory `_utl` | 15,165 | 1,038 |
  | hoisted function `v?: any` | 2,757 | 652 |
  | hoisted function `_v` | 2,150 | 414 |
  | hoisted function, another local `?: any` | 760 | 241 |
  | inner `_v?` (`jsonSchema`) | 1,912 | 30 |
  | inner `_v`, a predicate renamed with it | 365 | 104 |
  | registration slot, `let cs_x: any, cs_x_ep = -1` (`hoistEpochSlot`) | 1,491 | 60 |
  | registration slot, `let cix_x: any, …` | 190 | 2 |
  | circular skeleton, `const cyP: any = {…}` (`circularGuard`, `json_composite.go`) | about 390 | 8 |
  | `trimTuple`, both parameters `?: any` | 39 + 39 | 17 + 17 |
  | `okObj`, `o?: any` and `for (const _k in o)` | 34 + 34 | 0 |
  | `cntObj`, the same two | 4 + 4 | 0 |
  | `pnFn`, `o?: any` | 18 | 3 |
  | sibling patterns arrow, `(k?: any)` | 16 | 9 |

  Nothing else: the error arguments `pth` and `er` never gain a `_`.
- Six hoisted functions are still text with bare parameters: `pnFn` (`validate.go`), `okObj`, `cntObj` and `ckObj`
  (`formats/structural/objectformat.go`), `trimTuple` (`json_prepare_clone.go`) and the sibling patterns check
  `(k) => …` (`unknownkeys_shared.go`). They became function constructs here, but the last: the construct prints
  `function(…)` alone, so the arrow got an annotation node.
- `codenode.ReadsLocal` answers whether code spells a local, but not an argument of the emitter, and skips paths.
- `PassPathLocals` adds parameters and call arguments at the end of `Compile`, so `_` is decided after it.
- 5b1a, 5b1b and 5b2: accessor values know the locals they read; ctx fns get their parameters from values. 5c1:
  uses of hoisted names are reference nodes.

### The parser's rules this part must reproduce (from `tsannotate`)

- An unused plain parameter (not read in the body or in another parameter's default) gets `_`; a `name is T` result
  naming it is renamed too.
- An untyped parameter gets `?: any`, or `: any` with an initializer, a rest, a binding pattern.
- An untyped variable with no initializer or an object literal initializer gets `: any`; an empty array literal
  `: any[]`; an emitted catch binding stays bare (`unknown`); a for-in / for-of head gets none but `_` when unread.
- A recursive function expression bound to a variable gets `: any` as its result. Our output has none, and no untyped
  empty array.

Only insertions, only where nothing is written: so writing the same text from the nodes leaves output unchanged.

## Blockers

- **"Is this parameter read?" must be a fact, not a scan.** `_utl` needs to know whether anything in the factory reads
  `utl`; `_v` whether the inner function reads `v`; a ctx fn parameter likewise. Solution: reads are nodes after
  phase B: an accessor value knows the locals it reads (5b1), uses of hoisted names are references (5c1). `utl` is
  read by the lookup lines, the pure fn fetch and about 20 runtime-helper calls spelled `utl.` in emitter text
  (class serializer, parse, parse path throws, union helpers, composite, delegate, redirect). Solution: every `utl.`
  use is built by one helper that records a read of the factory parameter on its node; the factory builder asks the
  tree whether it holds one. The record is a leaf, `utl` as an accessor, one per factory tree. Rejected: one leaf
  shared by all trees (it needs an exception in the walk marks and in the lifetime test), and keeping the parser in a
  test-only role to decide `_` (it would still read generated text to decide output).
- **The error arguments.** `pth` and `er` are text at about 100 places. Solution: they count as read. Only the errors
  families take them, each body reads both, and none of 44,958 measured factories has an unread one.
- **Untyped inner and ctx fn parameters.** Where the signature gives no type (loose bodies, extra ctx fn parameters
  from values), the function construct writes `any` with the parser's optional rule; the redirect's fixed-arity arrow
  writes it with annotation nodes. Decided when the node is built.
- **Hoisted lines the parser types**: the registration slot, the circular skeleton and the unread `k` of the key
  counting loops. Solution: the first two hold their type on their declaration (`Declaration.Typed`), the loops use
  `codenode.Declared`.
- **A read inside an error path.** A path can read a parameter nothing else reads: `'$['+(v.length - 1)+']'` for the
  item after a rest. Solution: the walk that decides `_` sees arguments in paths too. The parser proof below cannot
  show this one, since the parser skips a name that already has its `_`; the tree check does. Nor can the comparison tool: only a
  `typedInput` restore writes such a path, and no decoder calls it for a tuple with a rest (`typedDelegateOptions`), so it
  is built and then dropped (`pruneUnreachableTypeFnEntries`).
- **Predicate rename.** An inner function whose result is `v is T_x` and which never reads `v` prints `_v is T_x`. The
  predicate type holds the name as text, so the pass that marks the parameter unread rewrites the result with it.
- **Proof that the parser changes nothing.** Solution: before deleting it, the tree check runs
  `tsannotate.EmittedFunction` over every factory's ts render in the package tests (walker entries, composites,
  delegate, redirect) and fails on any change; the comparison tool proves the corpus. Then `factory.slots` stops calling it
  and the emitted mode of `tsannotate` goes (`Function` and `TypedFunction` stay: they type code mion did not write).

None other found. Checked: no cache format change (the args text is stored, unchanged); no marker API change; the
always-throw entry has no factory types.

## Design

### End state

- The factory builder marks its `utl` parameter unread (`_utl`) when the tree holds no read; its types, its result and
  the loose return cast are typed nodes since part 6.
- The override redirect and the typed delegate build their arrows, locals and casts from constructs. The delegate and
  the JSON decoder share the one checked wire read (`checkedWireBody`).
- The registration slot and the circular skeleton write their `any`; an unread name of a text loop writes its `_`.
- The inner function and ctx fn constructs write `any` on untyped parameters and `_` on unread ones, renaming a
  predicate's parameter with it.
- `utl` is a leaf, one per factory tree, so a read of it is found like a read of any parameter.
- `factory.slots` no longer calls the parser; `tsannotate.EmittedFunction` and its emitted mode are deleted, with no alias.

### Stages

1. **Spec check.** Re-check 5c1's factory builder, part 6's function construct, the
   `utl.` spellings, and re-measure the parser's remaining insertions per family (expect the list
   under Context; anything else is a missed 7x item and is fixed here, named in the PR). Fold differences in.
2. **`utl` and every parameter as leaves.** Every builder moves to them; a tree check that no text spells one.
3. **Function headers and hoisted lines.** Untyped parameters write `any`; unread ones `_`; predicate rename; the
   registration slot, the circular skeleton and the key counting loops.
4. **Hoisted helpers**, then **redirect and delegate.** Constructs.
5. **Parser gone.** Tree check asserts the parser changes nothing on every factory; then `factory.slots` drops the call and
   the emitted mode is deleted.
6. **Proof.** The comparison tool full run after the final rebase.

## Tests

- Existing, expected strings unchanged: `override_test.go`, the typed delegate tests (`TestRenderPlainWireReader_*`),
  `TestRenderTypedDepLookups_NestedContainers`, `module_test.go`, the composite tests, the redirect rows of
  `factory_tree_test.go`, the tsannotate tests for `Function` and `TypedFunction`.
- Changed: tests that read a function's text before the parser ran now expect its `?: any` or `_`.
- New: a factory with no `utl` read prints `_utl`; an inner function that never
  reads `v` prints `_v`, and `_v is T_x` for a predicate; a parameter only an error path reads keeps its name.
- The parser over every typed factory changed nothing, before it was deleted: 0 of 3,304 in the Go suite, 0 of 41,655
  in the comparison input (seen failing once with one `_` dropped).
- After the parser, the tree check holds every typed print to: each parameter, arrows included, has a type and starts
  with `_` exactly when nothing reads it, and no variable is left untyped (`checkBindings`); no text spells `utl` or a
  parameter (the error arguments aside).
- `output-compare` asks the same `_` question of every generated `.ts` file, in every run, also when the bytes are the
  same (`wrongUnderscores`).
- Go: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`; JS suites on a bootstrapped host.
- The comparison tool, full run after the final rebase: `SAME` in every emit mode and target, warm equal to cold.
- The scriptc suites (full run and `--fixed-tuples`) pass with no skip count or pin raised.

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: byte-identical output, the comparison tool is the oracle.

## Out of scope

- Rendering production output twice from the tree, deleting `tsMark`, `JsText`, `TsText`, `tsAnn`, `tsAnnIf`, the
  marked mode and any wrapper still left, the contract test: part 8b.
- `tsannotate.Function` and `TypedFunction` (developer code): they stay (umbrella).

## Limits

- Production still prints one marked string and splits it until 8b.

## Done when

- No factory, inner function or ctx fn header relies on the parser: the factory builders, redirect and delegate build
  typed constructs; `_` and `any` come from node facts.
- `tsannotate.EmittedFunction` and its emitted mode are gone; `factory.slots` calls no parser.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella's part 8 line is updated on merge (8a done), this todo moves to `docs/done/feature-generated-code-ast/`
  with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
