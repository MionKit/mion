---
type: chore
spec: guidelines
size: feature
status: blocked
created: 2026-12-16
---

# Generated function bodies as a node tree

## Size

feature: every emitter family moves from strings to nodes, one family per PR, after a speed trial decides go or
no-go.

## Status

Waits for the owner's go-ahead. Before any build, the implementer investigates each part in depth and settles every
open question below with the owner; no step list is fixed here on purpose.

## Intent

Emitters return a node object instead of a string. In this todo a node carries only its source text: the same text
the emitters build today. One join pass turns the root node into the final string. Output stays byte for byte the
same by construction.

This is the base for later work that adds properties to nodes (the type of each node, so one function writes both
code and type). That work is separate: this todo knows nothing about types.

## Why

- The owner's call: a node tree is the proper fix. Patching names into strings, or scanning emitted text after the
  fact, only moves the problem around.
- Once nodes carry types, type and code come from the same node, so they cannot drift.
- Hoisting helpers, naming dependencies and finding free variables become tree questions instead of text surgery.
- A tree allows passes before printing (debug output, optimisations).
- The large emitter files (`validate.go`, `module.go`, `typed_wire.go`, `walker.go`, `json_prepare_clone.go`, about
  1,100 to 1,400 lines each) mix control flow, string building and type text.

## Design decided with the owner

- **A node keeps its children.** A node is its own text pieces plus its child nodes, never a child's text pasted in.
  Wrapping today's finished string in a box gains nothing: later passes need to walk the tree.
- **`src` is a string or a function that returns the string.** A node resolves its children by calling their
  functions inside its own. The join pass is `root.Src()`, with no or minimum logic.
- **Logic stays in the emitters.** All decisions and side effects (local name allocation, dependency and context
  item registration, branching) run when the node is built, in today's order. The function only glues finished
  pieces and children. A function that read walker state later would see state that has moved on and change output.

  ```go
  name := ctx.NextLocalVar("k") // decided now, same order as today
  return Node{Src: func() string {
      return "for (const " + name + " in v) {" + body.Src() + "}"
  }}
  ```
- **A node also lists its children** next to the function, so a later pass can walk the tree without printing it.
- **A node keeps its first printed result.** Emitters that read a child's text while building call its function;
  without the kept result, deep types print the same subtree again and again.
- **Speed test before committing.** Convert the walker plus one family first and measure.

## Findings (context for the implementer)

Measured on main at 4b9c4b8, paths under `ts-go-runtypes/pkg/cachegen/typefunctions/` unless named.

- Size of the surface: about 23,000 lines of emitter code in about 40 files. About 570 `RTCode{` literals and about
  1,000 lines that glue JS text with `+`. `RTCode` (`codetype.go:26`) is `{Code string, Type CodeType}`; the code
  type (expression, statements, return block, not supported) stays a node property.
- Spacing is nearly uniform today (`if (` 266 times, `if(` 2; `) {` 1,067, `){` 13), so a node that keeps the
  emitter's own text needs no spacing rule. Do not let the join pass add parentheses or spaces: emitters write them.
- Places that read code back as text, which the first step keeps working by printing the child (and later parts can
  replace with node fields):
  - `parse_path.go` (about 640 lines): emit sites write a `\x00path:` placeholder; `resolveParsePaths` (`:47`) then
    rebuilds local bindings from the finished text with regexes (`collectBindings` `:474`) and adds parameters and
    call arguments to hoisted functions by string surgery (`addParam` `:187`, `addCallArg` `:208`), driven from
    `Walker.resolveParsePaths` (`walker.go:540`).
  - `orderedItems.liveIn` (`walker.go:73`) keeps only the hoisted declarations whose names appear in the body text.
  - Free variables of a hoisted context function are read from the accessor text (`ctxFnParamsFor`
    `walker.go:1145`, `identifiersIn`).
  - About 22 checks on a child's text: `strings.HasSuffix(code, ";")`, `strings.Contains(code, elVar)`, guard
    stripping in `union_flat.go:364`, noop detection in each emitter's `Finalize` (`"return true"` and friends).
  - `json_prepare_clone.go:947` reads `TsText(v)` to decide on a `!`.
- One string holds both outputs today: TypeScript-only spans are wrapped in `tsMark` (`tsmark.go:17`), and
  `fnSlots` (`module.go:1177`) strips them for the JS `code` string and keeps them for the typed `createRTFn`. The
  first step keeps this: a node's text may hold the marks, and the join pass returns the same string as today.
- The disk cache stores the rendered tuple text (`diskcache.RTEntry.Args`, `diskcache/format.go:97`), never the
  tree. A tree that renders to the same text needs no cache format change.
- Benchmarks to measure with: `compiler/resolver/bench_test.go` (`BenchmarkScan_ColdCache`,
  `BenchmarkScan_WarmCache`, `BenchmarkRender`), plus a cold build of the run-types test suites. Watch time and
  allocations. Today each parent copies its children's text at every level, so one join at the end may cost less;
  the extra node and function per step may cost more. Only numbers decide.
- No golden corpus of emitted output exists today. "Byte-identical by construction" holds only if every site is
  converted faithfully, so a comparison tool comes first.
- `typefunctions` changes almost daily. A long-lived family PR keeps conflicting: keep each PR short and rebase often.
- The repo's visitor rule ([ts-go-runtypes/AGENTS.md](../../ts-go-runtypes/AGENTS.md)) applies to any later pass
  that walks the tree: one switch, one arm per node kind, a coverage test that fails on a kind with no row. The join
  pass itself is not a per-kind walk while `src` is a function. Work unifying the visitor pattern across
  `typeprint.Generator` and the emitter walks overlaps here: align with it before the first part.
- The JSON composite families (`json_composite.go`) read and write their own cached tuple text
  (`tryReadCachedCompositeEntry`); a cached composite stays text, so the tree only covers what is freshly rendered.

## Parts

1. Output comparison tool: renders everything the Go fixtures and the run-types suites generate, in every emit mode
   (`code`, `functions`, `both`, `ts`) and target, and diffs it against a base ref. `medium`. open
2. Speed trial: the walker and the validate family return nodes; measure against main with the benchmarks above and
   the suite build; the owner decides go or no-go on the numbers. `complex`. open
3. The remaining families, one PR each, every one proven byte-identical by the tool: validation errors, JSON keyed
   prepare and restore, JSON clone, JSON compact, parse (the largest, with `parse_path.go`), unknown keys, format
   transform, unique key, class handler and serializer, JSON composite. The implementer sizes and orders them;
   each is `complex` at most, split further if not. open
4. Strings gone from the walker: no emitter returns raw text; `RTCode.Code` and the text-gluing helpers it needed
   go. `complex`. open

## Out of scope

- Types on nodes, the type of each node and dropping the TypeScript-only marks. Separate work that builds on this
  tree.
- Type modules (`t/`, `w/`, `c/`) and how they name their children. Separate work.
- Which file each function or type lands in. Module layout stays as it is: the tree only changes how one function's
  text is built.

## Docs

None, because generated output and every user-facing behavior stay the same.

## Done when

- Every emitter returns nodes and the join pass is a plain `root.Src()`.
- The comparison tool shows no byte changed, in every emit mode and target, at every PR.
- The speed trial numbers are recorded in this spec with the owner's go.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
