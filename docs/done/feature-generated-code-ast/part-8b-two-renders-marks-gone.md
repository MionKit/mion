---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 8b: one tree rendered as JS and as TypeScript; the marks and text tools gone

## Size

`complex`: one PR in `cachegen/typefunctions`: production stops printing one marked string and splitting it, and
renders each factory tree twice (JS for the `code` slot, TypeScript for `createRTFn`); the marked render mode, the
mark byte and every tool built on it are deleted, with the tests that read them (about 120 test reads of `JsText` /
`TsText` in 18 test files) moved to mode renders. It changes the production print path, so it carries a benchmark
and a memory decision. The umbrella's part 8 is split in two by size: 8a made every typed factory explicit; this part
is the switch and the deletions.

As sized.

## Status

Part 8b of the `feature-generated-code-ast` umbrella, phase C, its last part; built 2026-12-23.

## Plan: what was built (approved 2026-12-23)

The sections below are the plan as first written; this one says what shipped.

- `codenode.Mode` is `JS` or `TS`. `PrintAs(node, mode)` makes the text anew each time, in one allocation, and a TS print
  also gives the type names it wrote. `Src()` is the JS print. No node keeps a print, a path leaf's text aside (it is
  the same in both prints unless it spells a cast).
- `factory.slots` prints the body as JS for `code`, and the factory as JS or as TypeScript for `createRTFn`.
- A value's own text is its JS spelling. `Accessor.View` is now two steps: `Parens` (real parentheses) and `As` (a cast,
  TypeScript only).
- Gone beyond the plan: `codenode.TypeNames` and its walk (the TS print gives the names), and `Glue`, `Kept`, `Reprint`,
  `HoldsCast` and `FirstPrintHook`, which only served kept prints. `tsmark.go` is now `tssignature.go`.
- The keeping choice: nothing is kept. Keeping the TypeScript print alone saves nothing, as each print is asked for once.
- New checks, on every tree the tests of the `typefunctions` package build (`checkFactoryTree`):
  - both prints parse, the JS one as plain JavaScript; walked side by side they are one program, less the types; an
    untyped tree prints one text; the names given are the names spelled (`checkPrints`);
  - a node's print is its own text and, in order, the whole print of each child it lists, in both modes
    (`checkChildPrints`).
- Emit mode `both` prints a body twice where it once split one string. Accepted, and on the list of kept cases.
- The umbrella's list of cases kept only for the same output became an open spec of its own. Two entries left it: a cast
  value keeps only its base's JS text now, not its typed text (5c2), and the parse index arms that are compiled and
  never written (5b1b) already have their own open spec.
- The test that a quoted user string never holds a mark went with the marks: no byte is special in a print any more.

Memory against main, 10 interleaved rounds:

| Benchmark | Bytes | Allocations |
|---|---|---|
| render, `code` / `functions` / `both` | same | same |
| render, `ts` | -3.75% | -0.91% |
| scan and render, untyped, three files | same | same |
| scan and render, `ts`, three files | -0.98% to -2.40% | -0.43% to -0.63% |

Time: the test machine is shared and its samples swing 8 to 17%, so wall time could not settle 1%. The share of a render
spent printing, splitting and quoting (`factory.slots`, from profiles of 12,000 to 24,000 renders per side) could:

| Emit mode | Before | After |
|---|---|---|
| `code` | 10.55% | 10.18% |
| `functions` | 4.65% | 4.85% |
| `ts` | 8.56% | 8.01% |
| `both` | 10.82% | 13.39% |

Only `both` changed by more than the sampling error: about 3% slower to render, as its body is walked twice. It allocates
nothing more, since each text was built once before too.

## Problem

Every type is a node field and no parser patches the output, but production still renders the tree once in the
marked mode (TypeScript-only text inside the `\x02` mark byte) and splits that string in `factory.slots`: `JsText` for
the `code` slot (and the factory in emitMode `functions` / `both`), `TsText` for `createRTFn` in emitMode `ts`. The mark
byte, `tsAnn` / `tsAnnIf`, `tsSpan` / `tsSpanIf`, `JsText` / `TsText`, the marked mode and any string wrapper left exist
only to carry that one-string trick. The umbrella's end state: one tree, rendered once per mode, nothing scans emitted
text.

## Context

### What the earlier parts leave (plan against it; stage 1 re-checks)

- Part 6: the render visitor with three modes (marked, kept; js and ts, unkept, run only in tests); the tree check's
  equivalence (`JsText(marked) == js`, `TsText(marked) == ts`) on every compiled tree.
- 5c1: one factory node tree per entry and one print point (it prints, calls the compiled tree hook, drops the tree).
  `factory.slots` takes the printed body and declaration.
- 8a: no parser in `factory.slots`; every typed header and hoisted line writes its own type; no emitter
  writes marked text, only `codenode` does (`Accessor.NonNull` and `Accessor.As` keep a marked text). The tree check
  parses every typed print: each parameter, arrows included, has a type and a `_` exactly when nothing reads it, and no
  variable is left untyped (`checkBindings`; it reads the ts print, not the marks).
- Parts 7a to 7f: every walker and composite tree free of marked text, checked for every family. A type of
  the model holds types and names only, never code.
- **What this part deletes** (gopls references, taken after 8a's last code commit; production / tests):

  | Symbol | Production | Tests |
  |---|---|---|
  | `Walker.tsAnn` | 0 | 10 |
  | `tsAnnIf` | 1, in `tsAnn` | 2 |
  | `Walker.tsSpan` | 0 | 2 |
  | `tsSpanIf` | 1, in `tsSpan` | 0 |
  | `JsText` | 2, `factory.slots` | 46 |
  | `TsText` | 1, `factory.slots` | 75 |
  | `tsMark` | 7, all in `tsmark.go` | 7 |
  | `codenode.Mark` | 4: `accessor.go` 2, `typed.go` 1, `tsMark` | 35 |
  | `codenode.Marked` | 7: `codenode.go` 5, `accessor.go` 1, `typed.go` 1 | 0 |

  So the four writers are left for the tests alone. The marked mode is also what `Node.Src()` prints and `Node.Kept()`
  returns: `Src` has 6 production reads (`factory.slots` 3, `Accessor.As` 1, `codenode.go` 1, `remove_unknown_keys.go`
  1). `PrintAs`, the js and ts print, has 1 (`class_handler.go`) and 20 in tests.
- `Accessor.View` takes any text around a value, but production only asks for real parentheses, `View("(", ")")`, in two
  places (`validate.go`, `formatValExpr` in `emitter.go`). Once no test plants a mark through it, it can shrink to that.
- Readers of marked text after 5a2 (non-test): `factory.slots` (three). Stage 1 confirms only `factory.slots` is left.
- Comments that explain the marks (the walker's `Typed` field, `ClosureTypes`, `quoteJS`'s C0 escape reason) need
  restating.

### Kept prints

Today the node `Src()` is called on keeps its print, so a build-time read and the final print share one walk. Phase B removed the
build-time reads (`TestPrintSites` lists any left). Rendering twice with kept text would keep two strings per
node; rendering unkept walks the tree twice. Part 6 left the choice to this part "on measured numbers".

## Blockers

- **Two renders cost time; kept text costs memory.** Solution: measure, with part 2's harness (`BenchmarkRender`
  `all` and `validate`, `BenchmarkRenderParallel`), 10 interleaved rounds, benchstat, allocations included: (a) render
  js and ts unkept, (b) keep the ts render only. Pick the faster one that does not grow allocations beyond the part 2
  baseline's spread; report both in the PR. No threshold is set by the owner's standing rule for these numbers; a
  large regression is reported to the owner before merge. Emit modes that write no types render js only (no extra
  walk for `code`, `functions`, `both`).
- **Tree lifetime.** The tree now lives until `factory.slots` instead of until the print point's single print. Solution: the
  print point renders both modes and drops the tree in the same place; the lifetime test (weak pointers) keeps proving
  the tree is freed after each entry render.
- **Tests read marked text.** About 120 reads of `JsText` / `TsText` in 18 test files, plus `TestTsMarks_*`. Solution:
  a test helper that compiles and renders a factory in js or ts mode; each test keeps its expected strings. The
  quoted-literal test (`quoteJS` never lets a user literal hold the mark byte) is restated as what it still protects
  (C0 escaping), or deleted if nothing depends on it: decide in stage 1, named in the PR.
- **The equivalence check loses its reference.** With no marked mode, `JsText(marked) == js` has nothing to compare.
  Solution: before deleting the marked mode, run the full comparison tool with production on the two renders (the
  switch commit), then delete the marked mode and its check. Afterward the node and type coverage tests, the "types
  on nodes" check (now: no mark byte in any render, by construction a constant check, deleted) and the comparison tool
  remain the oracles.
- **Leftover wrappers.** Each 7x deleted the wrappers with no caller left (C16). Solution: stage
  1 lists what is left; this part deletes it all.
- **Nothing may come back.** Two contract tests stand since the last phase B part: `TestNoRegexpReadsCode` (who may import
  `regexp`) and `TestPrintSites` (where a tree becomes text). Solution: this part lowers the counts of `TestPrintSites` to
  the print point's two renders, so a new print fails a test. No test lists a deleted
  name.

None other found. Checked: the disk cache stores rendered args text, unchanged (no `FormatVersion` bump); the
composite, the delegate and the redirect use the same print point (5c1); the always-throw entry has no factory.

## Design

### End state

- The print point renders each factory tree in js mode (the `code` slot; the factory in emitMode `functions` / `both`)
  and, when the emit mode writes types, in ts mode (`createRTFn`), then drops the tree. `factory.slots` takes the two texts.
- The render visitor has two modes, js and ts; keeping is per the measured choice.
- Gone, with no alias: the mark byte, `tsAnn`, `tsAnnIf`, `tsSpan`, `tsSpanIf`, `JsText`, `TsText`, the marked mode,
  every string wrapper of a typed helper, the tree check's equivalence check and its marked text checks (no mark can be
  written any more), the comments that describe the marks.
- `TestPrintSites` allows the print point's two renders and nothing else new.

### Stages

1. **Spec check.** Readers of marked text (expect `factory.slots` only), leftover wrappers, test reads,
   comments. Fold differences in.
2. **Benchmark both keeping options** on the switch done behind a test-only toggle; pick one.
3. **Switch production** to the two renders (marked mode still present, equivalence still checked); the comparison
   tool full run here.
4. **Tests** move to mode renders.
5. **Delete** the marked mode, the mark byte and the text tools, wrappers, the equivalence check and
   the marked text checks; restate comments; lower the counts of `TestPrintSites`.
6. **Proof.** The comparison tool full run after the final rebase; the benchmark table in the PR.

## Tests

- Every existing Go test passes with its expected strings, reading mode renders instead of split marked text.
- The node and type coverage tests lose the marked mode; seen failing with a row removed.
- The lifetime test: the tree is freed after each entry render, with both renders done.
- `TestPrintSites` fails when a tree is printed anywhere else (seen failing once with a print added).
- Go: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`; JS suites on a bootstrapped host.
- The comparison tool, full run after the final rebase: `SAME` in every emit mode and target, warm equal to cold.
- The scriptc suites (full run and `--fixed-tuples`) pass with no skip count or pin raised.
- Benchmarks: part 2's protocol, table in the PR.

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: byte-identical output, the comparison tool is the oracle.

## Out of scope

- `tsannotate.Function`, `TypedFunction` and `purefunctions/typedtext.go` on developer code: they stay (umbrella).
- The pure fn id hash's space squeeze: stays (umbrella, the owner's call).
- Deriving `W_` modules from encoder nodes: nobody (umbrella).

## Limits

- None beyond the umbrella's: generated output is unchanged by design.

## Done when

- Production renders each factory tree as JS and as TypeScript; no marked string exists.
- The mark byte, `tsAnn`, `tsAnnIf`, `tsSpan`, `tsSpanIf`, `JsText`, `TsText`, the marked mode and every typed-helper
  string wrapper are gone; no test, comment or doc names them.
- The benchmark table and the keeping choice are in the PR.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella's part 8 line is ticked; the umbrella's own Done when is checked; `feature.md` and this todo move to
  `docs/done/feature-generated-code-ast/` with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
