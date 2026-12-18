---
type: chore
spec: guidelines
size: feature
status: blocked
created: 2026-12-16
---

# Generated code as a typed node tree

## Size

feature: every emitter family moves from strings to nodes (one family per PR, after a speed trial decides go or
no-go), then every family gives its nodes a type, then the text tools that patch types in afterward go. Type
modules naming their children directly is one more, independent part.

## Status

Waits for the owner's go-ahead. Before any build, each part is planned in depth as its own todo
(`implement-feature`), and every open question below is settled with the owner; no step list is fixed here on
purpose. Parts 5–7 also wait for parts 1–4.

## Intent

Emitters return a node object instead of a string. At first a node carries only its source text: the same text the
emitters build today. One join pass turns the root node into the final string. Output stays byte for byte the same
by construction.

Then each node gets an optional type. Each node gets an optional type. The same function that builds a node's code builds its type, so code and type cannot drift. One render prints JS (types skipped) or TypeScript (types written). Nothing scans, rewrites or re-parses the text afterward to find or add types.

Type modules (`t/`, `w/`, `c/`) name their children by writing the name at print time, instead of a placeholder the
resolver scans for and replaces (part 8, independent of the node tree).

## Context

### Why

- The owner's call: a node tree is the proper fix. Patching names into strings, or scanning emitted text after the
  fact, only moves the problem around.
- Once nodes carry types, type and code come from the same node, so they cannot drift.
- Hoisting helpers, naming dependencies and finding free variables become tree questions instead of text surgery.
- A tree allows passes before printing (debug output, optimisations).
- The large emitter files (`validate.go`, `module.go`, `typed_wire.go`, `walker.go`, `json_prepare_clone.go`, about
  1,100 to 1,400 lines each) mix control flow, string building and type text.

### Design decided with the owner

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

### Findings: the node tree (parts 1–4)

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
- The repo's visitor rule ([ts-go-runtypes/AGENTS.md](../../../ts-go-runtypes/AGENTS.md)) applies to any later pass
  that walks the tree: one switch, one arm per node kind, a coverage test that fails on a kind with no row. The join
  pass itself is not a per-kind walk while `src` is a function. Work unifying the visitor pattern across
  the type printers (`typeprint.Printer`, one `PrintVisitor` switch each) and the emitter walks overlaps here:
  re-check the plan against that shape before the first part.
- The JSON composite families (`json_composite.go`) read and write their own cached tuple text
  (`tryReadCachedCompositeEntry`); a cached composite stays text, so the tree only covers what is freshly rendered.

### Findings: types on nodes (parts 5–7)

Measured on main at 4b9c4b8, paths under `ts-go-runtypes/pkg/cachegen/typefunctions/` unless named.

Where types come from today in a typed function module (emitMode `ts`):

```ts
import type {T_lBumV4u} from 'rtmod:/t/lBumV4u.js';
createRTFn: function g_A0Qb_EQsnFdC(utl: RTUtils): (v: T_EQsnFdC) => W_EQsnFdC {
  const A0Qb_lBumV4u = utl.getRT<(v: T_lBumV4u) => W_lBumV4u>('A0Qb_lBumV4u')!;
  ... items: v.items.map(function(e0: T_lBumV4u){ ... })
```

- **Signatures** (`(v: T_x) => W_x`, the inner function's parameters and result, the `utl.getRT<...>` lookup type):
  `tsSignature` templates with `%T`, `%W`, `%C`, `%I`, `%O`, `%P` filled by string replace (`withRefs`,
  `tsmark.go:230`). With nodes, a function node holds each parameter's type and its result type as fields.
- **Types inside bodies** (`e0: T_x`, `as T_x`, `!`, `: T_x[number][]`): about 130 `tsAnn` calls in about 20 files
  write TypeScript-only text wrapped in `tsMark` (`tsmark.go:17`). `fnSlots` (`module.go:1177`) strips the marks
  for the JS `code` string and keeps their content for `createRTFn`. With nodes, the type is a node field the JS
  render skips.
- **Annotations patched in by a parser**: in emitMode `ts`, `fnSlots` runs `tsannotate.EmittedFunction`
  (`module.go:1184`), which parses mion's own emitted factory with the TypeScript parser and inserts `?: any`,
  `: any` and `_` prefixes. The emitters know every parameter they write, so nodes can carry this directly.
  `tsannotate.Function` and `TypedFunction` on user pure fns stay: mion did not write that code.
- **Imports found by scanning text**: `addTypeModules` (`compiler/resolver/typemodules.go:73`) joins each entry's
  args and searches them for `T_`, `W_`, `C_`, `D_`, `__rtcs_` prefixes (`TypeRefsIn` `tsmark.go:68` and siblings,
  `ClassHandlerRefsIn` / `ClassDataRefsIn` in `class_serializer.go`) to decide which type modules a function
  imports. With nodes, the render collects the type names it actually printed, so text that was built and then
  dropped (a `tsAnn` span in untyped mode, a pruned declaration, an elided child) never adds an import. An unused
  type-only import fails `noUnusedLocals`.
- **Cache**: `diskcache.RTEntry` (`diskcache/format.go:97`) stores only the rendered text, so on a cache hit the scan
  is the only record of which types a function uses. Once the scan goes, the collected names are stored beside
  `ChildRefs` / `PureFnRefs` and `FormatVersion` (now 30) goes up once. A warm build must import exactly what a cold
  one does.
- **Where type text comes from**: body annotations and the `W_` / `T_` module declarations read the same wire model
  (`wire_model.go`), so they agree. Keep that: a node's type names a module (`W_x`, narrowed by position like
  `W_x[number]`) or spells a small atomic type inline.
- **Wire types do not come from the encoder's code.** An experiment (2026-12-13, flat object, nested Map/Set,
  discriminated union) replaced the printed `W_` with `ReturnType<typeof encoder>`: it failed to compile, since
  bodies annotate their own locals with `W_`, and no body infers a union's merged wire shape. Deriving `W_` modules
  from encoder nodes would change output and needs its own decision with that evidence.
- **Rendering twice**: JS and TypeScript come from one tree, rendered once per mode; no re-walk of the type graph.
  `tsMark` exists today only so one render gives both outputs; the tree makes it unnecessary.
- **Loose bodies need explicit `any`.** When `Walker.useLooseInner` (`walker.go:781`) fires, argument 0 is typed
  `any`, closure parameters stay untyped and `tsannotate` fills the implicit `any`s (`v?: any`, `const r0: any = {}`).
  Without `tsannotate`, those nodes must say `any` themselves, byte for byte. Separate scriptc work shrinks that gate;
  keep the two in step.
- **Lookup types are not the plain signature.** `KeyLookupType` / `NeverWireLookupType` (`tsmark.go`) loosen a
  dependency lookup for the mutate families (`looseLookupTags` `:332`) and for the error collectors under a scriptc
  workaround (`errorCollectorTags` `:337`). Under `fixedTuples` an encoder's input and wires differ from
  `T_` / `W_` / `C_` (`placeholderRefs`, `json_shared.go:68`). Each stays a typed choice made when the node is built.
- **Decisions read from emitted type text**: `json_prepare_clone.go:947` checks `TsText(v)` for a trailing `!`. With
  typed nodes that is a node field.
- **scriptc workarounds** read a `Profile` capability, never the target or the emit mode
  ([typefunctions/AGENTS.md](../../../ts-go-runtypes/pkg/cachegen/typefunctions/AGENTS.md)). Node types follow the same
  rule.
- **Proof the new import record is complete**: while each part is in review, keep the old scanner in a test only,
  run it over every emitted entry and assert it finds exactly the names the render collected. Delete it before merge.

## Parts

1. Output comparison tool: renders everything the Go fixtures and the run-types suites generate, in every emit mode
   (`code`, `functions`, `both`, `ts`) and target, and diffs it against a base ref. `medium`. open
2. Speed trial: the walker and the validate family return nodes; measure against main with the benchmarks above and
   the suite build; the owner decides go or no-go on the numbers. `complex`. open
3. The remaining families return nodes, one part each, every one proven byte-identical by the tool. Each is
   `complex` at most (split further if not); the order is set when they are planned:
   - 3a. validation errors. open
   - 3b. JSON keyed prepare and restore. open
   - 3c. JSON clone. open
   - 3d. JSON compact. open
   - 3e. parse, the largest, with `parse_path.go`. open
   - 3f. unknown keys. open
   - 3g. format transform. open
   - 3h. unique key. open
   - 3i. class handler and serializer. open
   - 3j. JSON composite. open
4. Strings gone from the walker: no emitter returns raw text; `RTCode.Code` and the text-gluing helpers it needed
   go. `complex`. open
5. A typed node surface and the two-mode render, with the visitor coverage test the repo requires
   ([ts-go-runtypes/AGENTS.md](../../../ts-go-runtypes/AGENTS.md)). `complex`. open
6. Families move their `tsAnn` spans and signature templates to node types, one part each, typed output
   byte-identical, plain JS byte-identical. Each `complex` at most; the order is set when they are planned:
   - 6a. validate. open
   - 6b. validation errors. open
   - 6c. JSON keyed prepare and restore. open
   - 6d. JSON clone. open
   - 6e. JSON compact. open
   - 6f. parse. open
   - 6g. unknown keys. open
   - 6h. format transform. open
   - 6i. unique key. open
   - 6j. class handler and serializer. open
   - 6k. JSON composite. open
7. Text tools gone: `tsMark`, `JsText`, `TsText`, `tsAnn`, the `*RefsIn` scanners and `withRefs`,
   `tsannotate.EmittedFunction`; collected type names stored in the disk cache. `complex`. open
8. Type modules print their children's names directly, with no placeholder scan. Independent of parts 1–7: may run
   any time. `complex`, blocked on the owner's go-ahead: `part-8-type-module-names.md`.

## Out of scope

- Which file each function or type lands in. Module layout stays as it is: no files merge. The tree only changes
  how one function's text is built.
- Type modules (`t/`, `w/`, `c/`, `d/`, `h/`) stay separate files: many functions share them and a type can name
  itself across modules.
- Deriving `W_` modules from encoder nodes: it would change output and needs its own decision (findings above).

## Docs

None, because generated output and every user-facing behavior stay the same.

## Done when

- Every emitter returns nodes and the join pass is a plain `root.Src()`.
- No emitter writes TypeScript text by hand; types are node fields.
- No scan, rewrite or re-parse of emitted text decides a type or an import.
- The comparison tool shows no byte changed, in every emit mode and target, at every PR, and a warm build imports
  what a cold one does.
- The speed trial numbers are recorded in this spec with the owner's go.
- The scriptc strict lane passes with no pin raised.
- Part 8's own Done when.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
