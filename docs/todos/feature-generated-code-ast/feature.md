---
type: chore
spec: guidelines
size: feature
status: open
created: 2026-12-16
---

# Generated code as a typed node tree

## Size

feature: one small fix (part 0), then three phases.
A: every emitter family moves from strings to `src`-only nodes (one family per PR,
after a speed trial decides go or no-go), output byte for byte the same. B: every step that reads generated text
back moves to node fields. C: every family gives its nodes a type, then the text tools that patch types in afterward
go. Type modules naming their children directly is one more, independent part.

## Status

The owner gave the go-ahead on 2026-12-19, part 9 included. Each part is planned in depth as its own todo
(`implement-feature`) before it is built, and every open question is settled with the owner; no step list is fixed
here on purpose. Planning runs in two waves, the owner's call: parts 0 to 2 are planned and built first, and the rest
is planned only after the owner's go on the part 2 speed numbers, so a no-go wastes no plan. The owner said go on
2026-12-20, so the second wave can be planned now. Part 0 comes first. Phase B (part 5) waits for phase A (parts 1–4); phase C (parts 6–8) waits for phase B.

## Intent

Emitters return a node object instead of a string. At first a node carries only its source text: the same text the
emitters build today. One join pass turns the root node into the final string. Output stays byte for byte the same
by construction.

One fix lands before the migration (part 0): the cleanup that squeezes spaces and `;` in finished code also changes
the user's own strings, so today's output is wrong there and must not become the reference.

The migration comes first and stays a plain migration: nodes hold only `src`, nothing is optimised or removed, and
the only questions are "is the output the same" and "is the speed loss acceptable". Everything that reads text back
today keeps working by printing the node.

Then nothing reads generated text back. Today several steps write a placeholder or finished text, then scan it with
regexes or `strings` calls to learn what the emitter already knew (parse error paths, ctx fn parameters, live
context items, type imports, noop checks). Each of those facts becomes a node field or a walk over the nodes, set
when the node is built.

Then each node gets an optional type. The same function that builds a node's code builds its type, so code and type
cannot drift. One render prints JS (types skipped) or TypeScript (types written). Nothing scans, rewrites or
re-parses the text afterward to find or add types.

End state: no placeholder, no regex, no `strings.Contains` / `Index` on emitted code and no re-parse with the
TypeScript parser, anywhere mion reads its own generated output. Where typed output reads a developer's source, it
reads the AST, never the text (parts 5f and 5g).

Type modules (`t/`, `w/`, `c/`) name their children by writing the name at print time, instead of a placeholder the
resolver scans for and replaces (part 9, independent of the node tree).

## Context

### Why

- The owner's call: a node tree is the proper fix. Patching names into strings, or scanning emitted text after the
  fact, only moves the problem around.
- Once nodes carry types, type and code come from the same node, so they cannot drift.
- Hoisting helpers, naming dependencies and finding free variables become tree questions instead of text surgery.
- A tree allows passes before printing (debug output, optimisations).
- The large emitter files (`validate.go`, `module.go`, `typed_wire.go`, `walker.go`, `json_prepare_clone.go`, about
  1,100 to 1,400 lines each) mix control flow, string building and type text.

### The owner's rule (2026-12-19)

Never use a regex or a text search to read or change source code, generated or handwritten: use the AST. The only
exception is a quick check that decides whether to look at a file and never changes it.

The constraint behind typed output: mion always needs a version without types (the `code` string, sent to the client
and rebuilt with `new Function`, which accepts plain JavaScript only) and, in `emitMode: 'ts'`, one with types. One
tree prints both. Nothing else forces text to be searched or patched.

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
- **Speed test before committing.** Convert the walker plus one family first and measure. The bar is a speed loss
  that is not terrible, not a gain: the gain comes later, from phases B and C.
- **Migration first, clean.** Phase A nodes hold `src` only. No node field, no optimisation and no removal of a text
  scanner lands in phase A, so each family PR is a pure conversion the comparison tool proves.
- **`src` plus children is not enough for phase B.** In a text-plus-children node, `const el0 = v.arr[i0]` is still
  a string: nothing says `el0` holds `v.arr[i0]`. The emitter that writes the local is the only one that knows, so
  phase B records it on the node:
  - **A local is a binding node that knows what it holds**: its value is an accessor node with its path from the
    root (`.arr`, `[i0]`). The parse throw builds `'$.arr['+i0+']'` from that path; the generated JS does not change.
  - **A ctx fn is a node** whose parameters are the loop variables on its accessor's path, decided when it is built.
    Its calls name the same node, so nothing patches `ctxFn1(` afterwards.
  - **A use of a context item or a type module is a reference node.** Live context items and imports come from the
    references in the printed tree. Code built and then dropped drops its references with it, which a record kept
    on the walker could not do.
  - **Facts a parent reads are node fields**: noop, ends with a statement, guard kept apart from the body, plain
    path, trailing `!`.

### Findings: the cleanup that changes user strings (part 0)

Landed in part 0: the squeeze is gone, user strings come out as written.

Measured on main at c3ed76e.

- Almost every family's `Finalize` passed the finished body through a whitespace squeeze (`walker.go`). It squeezed
  runs of spaces or tabs into one space and runs of `;` into one, and did not know what a string is.
- Wrong output: `createValidateFn<'a  b'>()` (two spaces) generates `v === 'a b'`, so it refuses `'a  b'` and accepts
  `'a b'`. `'x;;y'` breaks the same way. Property names too: for `{'first  name': Date}` the JSON
  encoder generates `v['first name'].toISOString()`, which crashes, and parse reads and writes `first name`.
- What it does for mion's own code: over about 370 distinct bodies the Go tests build, it never removed a doubled
  space. It only removed doubled `;`, nearly all in validation errors code. To re-check: log its input when it
  differs from its output.
- So the space half goes with no change to mion's own code. The `;` half goes once the emitters stop writing `;;`.
- It blocks the migration if left: it rewrites the finished text, so the join could not be a plain `root.Src()`, and
  "byte for byte the same" would keep the bug.

### Findings: the node tree (phase A, parts 1–4)

Measured on main at 4b9c4b8, paths under `ts-go-runtypes/pkg/cachegen/typefunctions/` unless named.

- Size of the surface: about 23,000 lines of emitter code in about 40 files. About 570 `RTCode{` literals and about
  1,000 lines that glue JS text with `+`. `RTCode` (`codetype.go:26`) is `{Code string, Type CodeType}`; the code
  type (expression, statements, return block, not supported) stays a node property.
- Spacing is nearly uniform today (`if (` 266 times, `if(` 2; `) {` 1,067, `){` 13), so a node that keeps the
  emitter's own text needs no spacing rule. Do not let the join pass add parentheses or spaces: emitters write them.
- Places that read code back as text. Phase A keeps them working by printing the child; phase B (part 5) replaces
  each with node fields (full list in the phase B findings):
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
  pass itself is not a per-kind walk while `src` is a function. The type printers (`typeprint.Printer`, one
  `PrintVisitor` switch each) and the emitter walks follow it: re-check the plan against that shape before the first
  part.
- The JSON composite families (`json_composite.go`) read and write their own cached tuple text
  (`tryReadCachedCompositeEntry`); a cached composite stays text, so the tree only covers what is freshly rendered.

### Findings: the speed trial (part 2)

The owner said go on 2026-12-20 (#859). Measured 2026-12-20 on an Intel Xeon @ 2.10 GHz, 4 vCPU, 15 GB, no swap,
go1.26.8, nothing else running. Sides: base = main plus the harness (`3144b2f`), middle = node type and readers in
place, node mode off (`f5068db`), head = the PR tip. Middle minus base = transition cost (part 4 removes it); head
minus middle = node cost.

Commands: each side built once to a scratch dir (`go build ./cmd/mion`, `go test -c ./pkg/compiler/resolver`).
Go benchmarks: 10 rounds of base, middle, head (`-test.run='^$' -test.bench='^(BenchmarkRender|BenchmarkRenderParallel|BenchmarkScanWithCaches|BenchmarkScan_ColdCache|BenchmarkScan_WarmCache)$' -test.benchmem -test.count=1`),
compared with `go run golang.org/x/perf/cmd/benchstat@latest base.txt middle.txt head.txt`. Suite builds: cold
`mion compile --cwd packages/run-types` through a temp tsconfig (`noEmit: false`, scratch outDir, `--gen-dir` in
scratch), `--emit-mode code` and `ts`, 5 rounds each, under `GODEBUG=gctrace=1` with peak RSS from `getrusage`.
Profiles: `--pprof-cpu` per side and mode, `-test.cpuprofile` of `BenchmarkRender/all` (`-benchtime=3s`), read with
`go tool pprof -top -focus=…`.

Side 1, what the tree costs now:

1. Validate render time (`validate-ms/op`): base 0.883, middle 0.926, head 0.989 ms. Head vs base +12.0%
   (p=0.002). Node cost +6.9% (p=0.007, +0.064 ms); transition +4.8%, not significant (p=0.143).
2. `BenchmarkRender/all` allocations: +7.1% (+1.32k per op), +1.7% bytes (+62 KB per op). Middle is flat.
3. Full-migration estimate, node cost only, upper side: `compileNode` is 12.6% of the base render profile, 2.1%
   under the validate emitter (ratio 6.1), so about +0.39 ms per op, +2.0% of `BenchmarkRender/all`, and about
   +0.11% (`code`) / +0.07% (`ts`) of a suite build's CPU.
4. Suite build wall time, medians base / middle / head: `code` 13.97 / 13.94 / 13.87 s, `ts` 39.97 / 39.64 / 39.71 s.
5. The other Go benchmarks: time per op flat within noise; the scan controls flat.
6. Where the loss lands (extra objects per render, head vs middle): builder text writes 38%, child list appends 31%,
   text nodes 16%, the builder's join closure and slices 13%, `glue` 8%. Node code is 0.23% of the head render
   profile; garbage collection share flat (27.9% base, 27.3% head).
7. Peak live heap (`peak-live-B/op`): no significant change (p ≥ 0.089, spread ±21 to 43%). It cannot resolve below
   about one GC cycle (about 0.3 MB), so flat does not mean memory is fine; item 9 is the tree's own memory.
8. Suite build peak RSS and max live heap: flat, both modes (`code` about 2.17 GB, `ts` about 6.47 GB peak RSS).
9. Kept prints per suite build: 2,162 node-mode renders, 0.88 MB kept against 0.33 MB of final bodies (2.6×); text
   mode made the same copies, the tree keeps them until `Compile` ends. Largest single tree: 13.5 KB (147 nodes,
   depth 5); with 26 families at once, about 0.35 MB. Optimising kept prints would save little memory, but could cut
   allocations.

Side 2, what the tree lets later parts remove (base profiles, share of all CPU samples):

| Pass | Goes in | `BenchmarkRender/all` | Suite `code` | Suite `ts` |
| --- | --- | --- | --- | --- |
| Parse path pass | 5b | 44.7% (≈ 8.7 ms per op) | 0.88% (≈ 0.13 s) | 0.46% (≈ 0.19 s) |
| `orderedItems.liveIn` | 5c | 1.38% | 0.03% | 0.03% |
| Type import scans | 5c | n/a | n/a | 0.16% |
| `withTypedHeader` | 5e | n/a | n/a | 0.90% |
| Import path regexes | 5f | n/a | 0.13% | 0.16% |
| `tsannotate.EmittedFunction` | 8 | n/a | n/a | 0.82% (≈ 0.34 s) |
| Part 0's join helper | 5a | below resolution | 2,306 calls per build | 2,306 calls per build |
| Sum | | 45.9% | 1.04% | 2.53% |

Net: the tree costs about +7% on validate's own render and allocations and nothing a suite build shows; a full
migration is estimated at about +2% of the render benchmark and +0.1% of a build. The passes it unlocks cost about
46% of the render benchmark and 1% to 2.5% of a build.

### Findings: reading generated text back (phase B, part 5)

Every place mion reads its own generated text back, and what replaces it. Paths under
`ts-go-runtypes/pkg/cachegen/typefunctions/` unless named; measured on main at c3ed76e.

| Site | Replaced by |
| --- | --- |
| `parse_path.go` (about 620 lines): `\x00path:` placeholder, `resolveParsePaths`, `collectBindings`, seven regexes (`forInKey`, `loopBinding`, `objectCopy`, `memberAssignment`, `subWrapValue`, `inPlaceUnwrap`, `indexedSlot`) | binding and accessor nodes with a path |
| `passPathReads`, `addParam`, `addCallArg`, `ctxFnDef`, `ctxFnScope` (`parse_path.go`); `ctxFnParamsFor`, `identifiersIn` (`walker.go`) | ctx fn node, parameters from its accessor's path |
| `orderedItems.liveIn` (`walker.go`) | reference nodes |
| `TypeRefsIn`, `WireTypeRefsIn` (`tsmark.go`), `ClassHandlerRefsIn`, `ClassDataRefsIn` (`class_serializer.go`) | reference nodes; the collected names stored in the disk cache |
| about 22 checks on a child's text (`HasSuffix(code, ";")`, `Contains(code, elVar)`, guard stripping in `union_flat.go`, noop detection in each `Finalize`), `TsText(v)` in `json_prepare_clone.go` | node fields |
| `plainPath` regex (`typed_wire.go`) | accessor node |
| `formats.ScanErrorKeys` (`formats/errorkeys.go`) | each format declares its error keys; a test checks they match what it emits |
| `withTypedHeader`, `identifierRE` (`compiler/entrymodules/entrymodules.go`): collects every word of the finished module to pick the run-types imports (`RTUtils`, `FnTypeEntry`, …) | reference nodes, as for type modules; the module renderer adds the names it writes itself |
| `compiler/resolver/relimports.go`: five regexes swap placeholder paths (`rtmod:`, `rtrpc:`, `rtapi:`, `rtsrc:`) for real ones | imports kept as data, the path spelled when the file is written |

Phase C removes the rest: `tsMark`, `JsText`, `TsText`, `tsAnn`, `withRefs` and `tsannotate.EmittedFunction`.
Part 9 removes the `typeprint.DeclRef` placeholder from type modules; part 10 removes it from source conversion and
API types. Code mion did not write still has to be read, with the TypeScript parser: `tsannotate.Function`, `TypedFunction`
and `purefunctions/typedtext.go` stay, except the two text searches below.

More on three of them:

- **The word scan for imports is loose.** A property or string that spells one of those names adds an import nothing
  uses, which fails `noUnusedLocals`.
- **Import paths have two kinds of target.**
  - Files mion generates (type, function, rpc, api and pure fn modules). The same module is also served with its
    placeholder paths, so its imports must stay data until the place it is written to is known.
  - A developer's file. With `transformMode: 'edits'` only the import line mion adds is searched; with `'go'`, and in
    `mion compile`, the whole file is, so a developer's own text holding a placeholder would be changed too. The line
    should get its final path before it goes into the file. It stays one physical line: the source map relies on it.
  - Open for the implementer: `mion compile` writes relative to the output file, known only after tsgo's emit in the
    JS lane. Find the output path first, or keep the import as data across the emit.
- **Types copied from a developer's pure function** (`purefunctions/typedtext.go`) use text twice:
  - For a `typeof x` it prints the type to text, then searches the words to see if it names anything
    (`namesNothing`). Replaced by a visitor over the type itself. Today a property name counts as a name, so a
    `{a: 1}` type falls back to `any`. Keep that answer here; lifting it is its own decision.
  - To learn if an arrow parameter has parentheses it looks for `(` in the text between two nodes
    (`isBareArrowParameter`), which a comment can fool. Replaced by the arrow's own tokens.

Rules from this conversation with the owner (2026-12-19):

- Passing the facts down by hand (an accessor struct on the walker, `Uses` / `TypeRefs` merged on `RTCode` at every
  glue line) was weighed and rejected: as much work as the tree, and a missed merge fails silently. Phase B puts the
  facts on nodes.
- Phase B is not part of the speed trial and not part of any family migration PR.

### Findings: types on nodes (phase C, parts 6–8)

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
- **Proof the new import record is complete** (part 5c, where reference nodes replace the scan): while it is in
  review, keep the old scanner in a test only, run it over every emitted entry and assert it finds exactly the
  names the render collected. Delete it before merge.

## Parts

### First: correct output

0. The squeeze in `Finalize` goes: user strings and property names with doubled spaces, tabs or `;` stay as written,
   in every family and emit mode, and emitters stop writing `;;`. Tests cover a literal and a property name, per
   family. Lands before part 1, so the reference output is right. `medium`. done (#853).

### Phase A: clean migration

1. Output comparison tool: renders everything the Go fixtures and the run-types suites generate, in every emit mode
   (`code`, `functions`, `both`, `ts`) and target, and diffs it against a base ref. It covers whole modules and
   rewritten developer files, import lines included (parts 5e to 5g change those). Local only, no CI lane (the
   owner's call): each PR of parts 2 to 8 runs it after its final rebase. `medium`. done (#858).
2. Speed trial: the walker and the validate family return `src`-only nodes; measure against main with the
   benchmarks above and the suite build; the owner decides go or no-go on the numbers (a speed loss that is not
   terrible is a go). `complex`. done (#859), owner's go 2026-12-20,
   [part-2](../../done/feature-generated-code-ast/part-2-speed-trial.md). Numbers: the speed trial findings above.
3. The remaining families return `src`-only nodes, one part each, every one proven byte-identical by the tool. Each
   is `complex` at most (split further if not); the order is set when they are planned:
   - 3a. validation errors. open
   - 3b. JSON keyed prepare and restore. open
   - 3c. JSON clone. open
   - 3d. JSON compact. open
   - 3e. parse, the largest. `parse_path.go` keeps working by printing nodes. open
   - 3f. unknown keys. open
   - 3g. format transform. open
   - 3h. unique key. open
   - 3i. class handler and serializer. open
   - 3j. JSON composite. open
4. Strings gone from the walker: no emitter returns raw text; `RTCode.Code` and the text-gluing helpers it needed
   go. `complex`. open

### Phase B: nothing reads generated text back

5. Each text read in the phase B findings table moves to node fields, output byte for byte the same. Each
   `complex` at most; the order is set when they are planned:
   - 5a. Fields a parent reads: noop, ends with a statement, guard apart from body, plain path, trailing `!`. The
     checks on a child's text, part 0's statement join helpers (`endStatement`, `joinStatements`, and `addFullStop`,
     which now covers every "ends with `;` or `}`" copy), `plainPath` and `TsText(v)` go. open
   - 5b. Binding and accessor nodes carry their path; ctx fn nodes take their parameters from it. `parse_path.go`,
     `passPathReads`, `addParam`, `addCallArg`, `ctxFnParamsFor` and `identifiersIn` go. open
   - 5c. Uses of context items and type modules are reference nodes. `liveIn`, the `*RefsIn` scanners and the scan
     in `addTypeModules` go; the collected names are stored in the disk cache (`FormatVersion` up once). A warm
     build imports what a cold one does. open
   - 5d. Formats declare their error keys; `formats.ScanErrorKeys` goes. open
   - 5e. The run-types imports of a typed module come from reference nodes; the word scan in `withTypedHeader` goes.
     After 5c. open
   - 5f. Import paths are spelled when a file is written, for generated modules and for the line added to a
     developer's file; the regexes in `relimports.go` go. Independent of 5a to 5e. open
   - 5g. Types copied from a developer's pure function are judged on the AST; the text searches in `typedtext.go` go.
     Independent of 5a to 5f. open

### Phase C: types on nodes

6. A typed node surface and the two-mode render, with the visitor coverage test the repo requires
   ([ts-go-runtypes/AGENTS.md](../../../ts-go-runtypes/AGENTS.md)). `complex`. open
7. Families move their `tsAnn` spans and signature templates to node types, one part each, typed output
   byte-identical, plain JS byte-identical. Each `complex` at most; the order is set when they are planned:
   - 7a. validate. open
   - 7b. validation errors. open
   - 7c. JSON keyed prepare and restore. open
   - 7d. JSON clone. open
   - 7e. JSON compact. open
   - 7f. parse. open
   - 7g. unknown keys. open
   - 7h. format transform. open
   - 7i. unique key. open
   - 7j. class handler and serializer. open
   - 7k. JSON composite. open
8. Text tools gone: `tsMark`, `JsText`, `TsText`, `tsAnn`, `withRefs`, `tsannotate.EmittedFunction`. `complex`. open

### Independent

9. Type modules print their children's names directly, with no placeholder scan. Independent of parts 1–8: may run
   any time. `complex`, done (#855),
   [part-9](../../done/feature-generated-code-ast/part-9-type-module-names.md)
10. Source conversion (`convert`) and API types (`compiler/apitypes/outside.go`) keep each type name as data until
    the output file is written, then spell it; `typeprint.DeclRef`, `DeclRefKeys` and `ReplaceDeclRefs` go. The final
    name is picked per output file (import aliases, `MakeUniqueName`), so it is not known at print time: the reason
    they still use the placeholder after part 9. Independent of parts 1–8; planned in the second wave (the owner's
    call, 2026-12-20). `complex` at most. open

## Out of scope

- Which file each function or type lands in. Module layout stays as it is: no files merge. The tree only changes
  how one function's text is built.
- Type modules (`t/`, `w/`, `c/`, `d/`, `h/`) stay separate files: many functions share them and a type can name
  itself across modules.
- Deriving `W_` modules from encoder nodes: it would change output and needs its own decision (findings above).
- How a pure function's id is made (`purefunctions/hash.go`): it stays for now, the owner's call. It is a hash of the
  body, but spaces are squeezed with a regex first, strings included. Known effect: `s + 'a b'` and `s + 'a  b'` get
  the same id and only one body is kept, with no error. A later fix only has to leave strings alone, so just the ids
  of bodies with doubled spaces inside a string would move.
- The quick checks in `@mionjs/devtools` that decide whether a file needs a look (import and `route(` searches): the
  exception in the owner's rule.

## Docs

None: part 0 makes output match the written type, and the rest keeps output and user-facing behavior the same.

## Done when

- Every emitter returns nodes and the join pass is a plain `root.Src()`.
- A user string or property name is generated exactly as written, in every family and emit mode.
- Nothing reads generated text back: no placeholder, no regex, no `strings` search on emitted code, no re-parse. A
  contract test fails when non-test code in `typefunctions` (its `formats` included), `compiler/entrymodules` or
  `compiler/resolver` imports `regexp`, or when a helper from the phase B findings table, or from part 8, comes back. In
  `purefunctions` only the id hash may import it.
- A developer's file is only changed at the places mion edits: no search and replace over its text.
- No emitter writes TypeScript text by hand; types are node fields.
- No scan, rewrite or re-parse of emitted text decides a type or an import.
- After part 0, the comparison tool shows no byte changed, in every emit mode and target, at every PR, and a warm
  build imports what a cold one does.
- The speed trial numbers are recorded in this spec with the owner's go.
- The scriptc strict lane passes with no pin raised.
- Part 9's own Done when.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
