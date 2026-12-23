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
(`implement-feature`) before it is built. Planning runs in waves, the owner's call: parts 0 to 2 first; the rest after
the owner's go on the part 2 speed numbers (given 2026-12-20). Parts 3, 4 and 10 are planned (the todos in this
folder); phase B (5a1 to 5f), part 6 and every part 7 are done; part 8 (8a, then 8b) is planned.
From 2026-12-20 the owner is away and the coordinator supervises the build and settles open questions; every such decision is under "Decisions for the second wave".
Phase B (part 5) waits for phase A (parts 1–4), except 5d and 5f, which run beside part 3; phase C (parts 6–8) waits
for phase B.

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
reads the AST, never the text (parts 5f and 5d).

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
- **A node keeps the print it was asked for.** Emitters that read a child's text while building call its function;
  without the kept result, deep types print the same subtree again and again. A node printed only as part of a
  parent keeps none (5c1: one string for each printed tree, not one for each node).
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
  - **Facts a parent reads are node fields**: noop, ends with a statement, guard kept apart from the body, direct
    read, trailing `!`.

### Decisions for the second wave (2026-12-20)

Owner (O) and coordinator (C) decisions, binding for every part todo and build. A part todo that disagrees loses.

Owner decisions (2026-12-20):
- O1. Balance: "merge small, split big". Each part is `complex` at most (about part 2's size); small parts are grouped. Part 3 becomes 11 PRs:
  3h, 3a, 3g (format transform + class handler/serializer + JSON composite, one PR; the old 3i and 3j todos fold into it), 3b, 3f, 3c1 (prepare clone), 3e1, 3e2, 3e3, 3c2 (restore clone plain walk + typed restore walk, the old 3c3 folded in), 3d.
- O2. Unique key (3h): option A. The node type moves into its own small package (`go fix -inline` over a temporary alias, deleted in the same commit) so the formats package builds nodes; structural formats get node forms, string methods stay as one-line printing wrappers.
- O3. Part 10: accept the three api-types output changes (union arm order by final name, no parens around a bare recursive alias, declaration order by first reach) and drop the namespace re-indent (whitespace only).
- O4. Parse: on nodes in 3e1, while union and typed-walk arms still paste printed child text.
- O5. Owner (2026-12-21): every shortcut taken only to keep the output byte for byte the same goes in "Kept for the optimising phase" below, odd generated output and node design compromises alike. Every part adds what it notices, even when it does not change it. After phase C, the list becomes the todo for an optimising phase where output may change and the tests, not the output comparison, are the safety net.

Coordinator decisions:
- C1. Build order, one part at a time: 3h -> 3a -> 3g -> 3b -> 3f -> 3c1 -> 3e1 -> 3e2 -> 3e3 -> 3c2 -> 3d -> 4. Part 10 runs beside them (no shared files). Phases B and C follow part 4 in their own order.
- C2. Shared helpers: a shared string helper converts with the first part whose walk reaches it: it gets a node form, the old string form stays as a one-line printing wrapper for families not yet converted; part 4 deletes every wrapper. Never edit a sibling family's call sites ahead of its own part. Exception (3b's case, until 3d left no family building text, C36): a shared entry point that returns RTCode and is called directly by text-building families (e.g. RestoreFromJsonEmitter{}.EmitVisitor) printed its node at exit when the calling walker built text. No other mode-following builders.
- C3. Statement join helpers: 3a (first to reach the statement joins) adds joinStatementCodes / endStatementCode / fullStopCode in codenode.go; 3g, 3b and the rest reuse them. The trim step goes to 3b, its first caller (coordinator, at 3a's plan review).
- C4. 3h's first stage (moving the node type to its own package) is the first thing merged in part 3. 3h also turns the lifetime test into a table, one row per family; every later part adds its rows.
- C5. Every part moves the reads of the string code it can reach to Src()/IsEmpty() (silent wrong output risk); no package-wide sweep. 3e1 owns the reads of the child-as-expression helper (reads only, test pinning `{a: Rec}` keeps `ctxFn0(v)`, which calls `rec.fn(v.a)`). Its node form, safeChildCode, comes with 3f.
- C6. Typed walks: 3e3 converts the shared typed_wire builders (pair = prologue node + `RTCode` value, `wireRead`: a dependency call is a walker frame, coordinator's decision 2026-12-21); 3c2 (with the folded typed restore walk) and 3d reuse it. 3d's plan reads "3e3 converted the typed compact build", not 3c3.
- C7. Factory level (the factory wrap, the cfn override redirect, typed delegate, always-throw factory, EmitDependencyCall's leaf string) stays text through phase A; part 4 says so explicitly.
- C8. jsonSchema family: converted in 3g (with class serializer reg), not in part 4.
- C9. The tree check hook taking a name string instead of a walker: done in 3g.
- C10. A part's PR runs the output comparison tool after its final rebase; main now carries ts-go-runtypes/patches (mion-0001), so main is a valid base again.
- C11. Part 5a splits (coordinator, owner delegated supervision 2026-12-20): 5a1 statement-shape fields on the node (end kind, identity, constant true/false, guard apart from body; join twins and the full-stop check read the field; TrimSpace on children, Finalize noop text checks, child-equals-accessor compares, union guard strip, allGuarded go), after part 4. 5a2 accessor facts (direct read, bare name, trailing `!`, `depValExpr`'s `]`, the binding-use checks on Map keys and values), after 5b, not beside 5b. A plain text leaf records its end fact when built, from the last byte of the text the builder itself was given (never a child's print), checked only in codenode.go. formats/string/domain.go's own joinStatements is not a 5a site. The wrapAsCtxFn trim is C38's.
- C12. Part 5c splits: 5c1 hoisted declarations become declaration + reference nodes (the scan of the body text for used names goes; after part 4 and 5a1; not beside 5b; 5c1 lands before 5b and adds the declaration/reference node kinds 5b reuses). 5c2 type module names become reference nodes collected at render, stored in both disk caches (FormatVersion up once), addTypeModules reads them, the five text scanners go; after 5c1; 5e after 5c2. 5c2 stays in phase B (not moved to phase C).
- C13. Pasted children: every build-time "print a child and paste it as text" left after part 4 is turned into a listed child by the part that removes the text read behind it (mostly 5a1). 5c1 starts with a check that no paste is left on any path it relies on (a test asserting the tree reaches every child), and lists any remaining ones itself.
- C14. Order for phase B: 5a1 -> 5c1 -> 5b -> 5a2 -> 5c2 -> 5e. 5d, 5f, 5g are independent (may run beside phase A/B parts when they share no files). The order is now C37's.
- C15. Part 5b splits: 5b1 accessors become values in every family (helpers for argument / member / index / local / unwrap; each value knows its text and the locals it reads; ctx fn params from the value; hoisted functions use 5c1's declaration/reference nodes). 5b2 error paths on accessor values (path steps; throws and the dep-call path wrapper hold the value, its path is walked from it; loop emitters declare loop variables with their kind; hoisted functions get extra params by walking their nodes; the parse path pass goes, its throw builders stay). Phase B order: 5a1 -> 5c1 -> 5b1 -> 5b2 -> 5a2 -> 5c2 -> 5e. 5a2 builds on 5b1's values. If the corpus ever prints an unknown path today, the corrected path is accepted and named in the PR (coordinator, owner delegated). 5b2 measures the gain with part 2's protocol. The split is now C25's and C37's, the order C37's.
- C16. C2's exit-print exception covers any shared entry point that returns RTCode and is called directly by a family still building text (3b's EmitVisitor arms, 3c1's seven compact-shared arms, 3c2's restore helpers), until 3d (C36). A printing wrapper or string leftover is deleted by the part that removes its last caller; part 4 deletes whatever is left.
- C17. 5e (medium) stays separate, after 5c2. Pure fn rows get a run-types-names field written on every typed row, even empty, with no artifact format bump; a row without the field (older compiler) takes its typed body from the package's shipped sources (existing fallback), else ships untyped. 5e may drop unused import names the word scan adds today (each listed in the PR); apart from that field nothing else may change.
- C18. 5d (format error keys, medium) and 5g (pure fn types on the AST, medium) merge into one part and PR, named 5d ("format error keys and pure fn types on the AST"). Independent of every other part; it runs beside the part 3 builds once 3h is merged (5d's format files overlap 3h). Its output change: only the broken `/*(*/ async` arrow becomes valid.
- C19. C2's "part 4 deletes every wrapper" means shared-helper wrappers only. The structural formats' Emitter string methods are the format interface, not wrappers: they stay through part 4; the format interface returning nodes goes to 5c1. Factory level (C7) after phase A: 5c1 converts the factory wrap's hoisted lines and body assembly, EmitDependencyCall's leaf (a reference node), the cfn override redirect, the typed delegate and the always-throw factory to nodes; 5c2 converts the signatures. safeChildCode: 3f gives it and moves its reads; 3e1 confirms them and adds the `{a: Rec}` pin test. Typed compact restore: 3c2; typed compact build: 3e3.
- C20. Part 5c1 is built in three steps, in order: declaration and reference node kinds, hoisted lines as declarations, format methods return nodes; then every use of a hoisted name becomes a reference node and liveness walks the tree; then the factory level to nodes. C37 makes the three one PR. If tree liveness drops a dead hoisted line that a user string happened to spell, accept it and name it in the PR.
- C21. 5a2: if a pin or the twin check ever disagrees, take the exact answer and name it in the PR.
- C22. 5c2: unused imports the old scan found only in user text may be dropped, each named in the PR (as C17).
- C23. Part 6 moves the signature templates whole (part 7's line no longer says "and signature templates", part 8's list no longer names their fill step). Body-level `any`s go in each 7x; function and factory level in part 8. The glue print function stays and takes the render mode.
- C24. 5f stays one complex PR. Its three input changes are accepted: a fake path in a developer's own text is no longer rewritten, a path with a `'` is spelled right, the CommonJS compile gets the real path. The `strings.ReplaceAll` in `artifactSignature` (`purefnindex/artifact.go`) joins 5d.
- C25. Part 5b1 is built in five steps, in order: value type and helpers, walker, emit context, ctx fns from values, validate families; JSON keyed, compact, format transform, flat unions, formats and unique key; JSON clone and unknown keys; parse (throw builders take values); typed wire walks (the last pieces of the move from text go with them). C37 groups them in two PRs: 5b1a (the first two steps) and 5b1b (the last three). The value design is written once in 5b1a's todo and binds both 5b1 pieces, 5b2 and 5a2.
- C26. The ctx fn param bug (a quoted key that spells a loop local, such as `'q-i0'`, passes `i0` where it does not exist: ReferenceError) is live on main, so it is fixed now in its own PR, not left for 5b1. The 5b1 pieces keep its tests passing.
- C27. 5a1's plan is accepted as written: the trims go with no production fallback (an edge-whitespace shape never seen keeps one harmless space, no panic).
- C28. 5b2: corrected known and unknown paths are accepted, each named in the PR. The merged-prop restore that prints `'$.a[1]'` for `'$.a'` is live on main, so it is fixed now in its own PR; 5b2 keeps that test green. The loop counter `number` / `any` quirk stays, on the kept list.
- C29. 5c1's factory step owns the hoisted lines outside the walker registry (JSON composite, typed delegate, redirect), not its reference step. C19's always-throw factory item closes as "nothing to convert" (the runtime builds it), said in the PR. The text-leaf fallback 5c1 keeps for pieces the parse path pass rewrote goes with that pass, in 5b2.
- C30. 5c1 may export a temporary resolver hook for its oracle while in review; it is deleted before merge. 5c1 runs the before/after benchmark of the liveness switch (part 2's protocol).
- C31. The 5b1 pieces are accepted as written. The scan of an accessor's text for a hoisted function's parameters goes in 5b1b, with its last caller there. Formats and the unique key take values in 5b1a (that stage moves whole to 5b1b if 5b1a's review sizes it too big for the PR). The rule that types a ctx fn param by its name's prefix stays through 5b1; 5b2 gives param types from the local kinds. 5b1a records allocations with part 2's protocol; the coordinator decides before merge only if validate allocations grow more than 7%. 5b1a waits for the C26 fix to merge. A family not yet converted hands its accessors to the shared helpers as text: a named exception to C2, gone after 5b1b.
- C32. Part 7 is 5 PRs (7a, 7h, 7d1, 7d2, 7f) and part 8 is two (8a, 8b), by the balance rule. Part 6 adds three type kinds in its stage 1: number literal, constructor type, object type with named optional members. The `h/` class handler module takes its types from the type model and keeps its code lines as a text template, as type modules are printed. 8b picks, by benchmark, between rendering both modes without kept text and keeping only the TS render; a large regression goes to the owner before merge, no fixed threshold.
- C34. 5d's `typeof` walk may differ from the old word scan in three accepted cases, each pinned by a test row: a string literal type holding `...` ships its printed type (was `any`), a property name with no ASCII letter (`{é: 1}`) ships `any` (was the printed type), a type past the node builder's 1,000,000-character elision ships `any`. 5d's PR names them with the output comparison result.
- C35. Overrides C24's method: 5d's published signature is written when the signature is read (`TypedPureFn.PublicSig`, each type through its public entry's alias), not renamed by parsing mion's own text back. C24's accepted change stands: a string literal spelling an alias keeps its text.
- C36. 3d (2026-12-21): with no family left building text, 3d deletes the walker's exit print for text-building families (C2, C16) and the test check beside it, not part 4. A printing wrapper with no caller left goes, and its node form takes the plain name (no alias).
- C37. Owner (2026-12-21): fewer, bigger PRs for two phase B groups. Part 5b1 is two PRs: 5b1a (value type, walker, ctx fns, validate families, JSON keyed, compact, format transform, flat unions, formats and unique key) and 5b1b (JSON clone, unknown keys, parse with the throw builders, typed wire walks; the transition goes, last). Part 5c1 is one PR (declarations and formats, then references and liveness, then the factory level). Each keeps its steps in order as stages, every commit green with the same output; their size past `complex` (O1) is accepted for these three parts only. Phase B order: 5a1 -> 5c1 -> 5b1a -> 5b1b -> 5b2 -> 5a2 -> 5c2 -> 5e.
- C38. Coordinator (2026-12-21): the `wrapAsCtxFn` trim goes in 5c1, not 5b1a: it never changes a body that has code. A tree check rule replaces it: a hoisted body has no edge whitespace.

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
  1,000 lines that glue JS text with `+`. `RTCode` (`codetype.go:26`) holds the code as a string beside its code
  type; the code type (expression, statements, return block, not supported) stays a node property.
- Spacing is nearly uniform today (`if (` 266 times, `if(` 2; `) {` 1,067, `){` 13), so a node that keeps the
  emitter's own text needs no spacing rule. Do not let the join pass add parentheses or spaces: emitters write them.
- Places that read code back as text. Phase A keeps them working by printing the child; phase B (part 5) replaces
  each with node fields (full list in the phase B findings):
  - The parse path pass (about 640 lines, gone in 5b2): emit sites wrote a placeholder, then the pass rebuilt what each
    local holds from the finished text with regexes and added parameters and call arguments to hoisted functions by
    string surgery.
  - The liveness scan keeps only the hoisted declarations whose names appear in the body text.
  - About 22 checks on a child's text: `strings.HasSuffix(code, ";")`, `strings.Contains(code, elVar)`, guard
    stripping in `union_flat.go:364`, noop detection in each emitter's `Finalize` (`"return true"` and friends).
- One string holds both outputs today: TypeScript-only spans are wrapped in `tsMark` (`tsmark.go:17`), and
  the factory print strips them for the JS `code` string and keeps them for the typed `createRTFn`. The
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
place, every family still on text (`f5068db`), head = the PR tip. Middle minus base = transition cost (part 4 removes it); head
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
9. Kept prints per suite build: 2,162 node renders, 0.88 MB kept against 0.33 MB of final bodies (2.6×); text
   building made the same copies, the tree keeps them until `Compile` ends. Largest single tree: 13.5 KB (147 nodes,
   depth 5); with 26 families at once, about 0.35 MB. Optimising kept prints would save little memory, but could cut
   allocations.

Side 2, what the tree lets later parts remove (base profiles, share of all CPU samples):

| Pass | Goes in | `BenchmarkRender/all` | Suite `code` | Suite `ts` |
| --- | --- | --- | --- | --- |
| Parse path pass | 5b2 | 44.7% (≈ 8.7 ms per op) | 0.88% (≈ 0.13 s) | 0.46% (≈ 0.19 s) |
| Scan for the hoisted lines in use | 5c1 | 1.38% | 0.03% | 0.03% |
| Type import scans | 5c2 | n/a | n/a | 0.16% |
| `withTypedHeader` | 5e | n/a | n/a | 0.90% |
| Import path regexes | 5f | n/a | 0.13% | 0.16% |
| Parsing mion's own typed factories (gone in 8a) | 8a | n/a | n/a | 0.82% (≈ 0.34 s) |
| Part 0's join helper | 5a1 | below resolution | 2,306 calls per build | 2,306 calls per build |
| Sum | | 45.9% | 1.04% | 2.53% |

Net: the tree costs about +7% on validate's own render and allocations and nothing a suite build shows; a full
migration is estimated at about +2% of the render benchmark and +0.1% of a build. The passes it unlocks cost about
46% of the render benchmark and 1% to 2.5% of a build.

Transition cost removed in part 4 (2026-12-21, Xeon @ 2.30 GHz, base 3c49f7e): `RTCode` 40 to 24 bytes, validate
render -1.77% (p = 0.043), time per op flat, B/op -0.8% and allocs/op -0.3% (both p < 0.001).

The parse path pass is gone (5b2, 2026-12-22, Xeon @ 2.30 GHz, go1.27.5, base 84ac8b4, 10 interleaved rounds):
`BenchmarkRender/all` -72.8% time (15.4 to 4.2 ms), -7.7% B/op, -6.4% allocs/op; `BenchmarkRenderParallel/all` -77.8%;
`BenchmarkScanWithCaches/large` -65.8%; a cold suite build within noise, peak RSS no higher.

### Findings: reading generated text back (phase B, part 5)

Every place mion reads its own generated text back, and what replaces it. Paths under
`ts-go-runtypes/pkg/cachegen/typefunctions/` unless named; measured on main at c3ed76e.

| Site | Replaced by |
| --- | --- |
| the parse path pass (about 620 lines, seven regexes; gone in 5b2) | a path leaf holding the accessor, its text walked from it |
| that pass's extra parameters for hoisted functions (gone in 5b2) | a walk of the hoisted function's nodes for the loop variables its paths read |
| the scan of the body text for the hoisted lines in use (`walker.go`) | reference nodes |
| the scans of the finished text for type module names (gone in 5c2) | type name leaves; the names gathered at print and stored in the disk cache |
| about 22 checks on a child's text (`HasSuffix(code, ";")`, `Contains(code, elVar)`, guard stripping in `union_flat.go`, noop detection in each `Finalize`), `TsText(v)` in `json_prepare_clone.go` (gone in 5a2) | node fields |
| `formats.ScanErrorKeys` (`formats/errorkeys.go`) | each format declares its error keys; a test checks they match what it emits |
| the word scan of a finished typed module for its run-types imports (`RTUtils`, `FnTypeEntry`, …; gone in 5e) | the same name leaves, gathered with the type modules' names; the module renderer, the pure fns and the class handler module, which have no tree, record each name where they write it |
| `compiler/resolver/relimports.go`: five regexes swap placeholder paths (`rtmod:`, `rtrpc:`, `rtapi:`, `rtsrc:`) for real ones | imports kept as data, the path spelled when the file is written |

The parser pass over mion's own typed factories is gone (8a): each parameter and hoisted line writes its own type and
`_`. Phase C removes the rest: `tsMark`, `JsText`, `TsText`, `tsAnn` and `tsSpan`.
Parts 9 and 10 remove the type name placeholder from type modules, source conversion and API types. Code mion did not write still has to be read, with the TypeScript parser: `tsannotate.Function`, `TypedFunction`
and `purefunctions/typedtext.go` stay, except the two text searches below.

More on three of them:

- **The word scan for imports was loose** (gone in 5e). A property or string that spelled one of those names added an
  import nothing uses, which fails `noUnusedLocals`.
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
  since part 6 `tsSignature` rows (`tsmark.go`) name each type (`rowType`), `typeRefs.typeOf` builds it for a root, and a
  function node holds each parameter's type and its result type as fields.
- **Types inside bodies** (`e0: T_x`, `as T_x`, `!`, `: T_x[number][]`): about 130 `tsAnn` calls in about 20 files
  write TypeScript-only text wrapped in `tsMark` (`tsmark.go:17`). `factory.slots` (`printclosure.go`) strips the marks
  for the JS `code` string and keeps their content for `createRTFn`. With nodes, the type is a node field the JS
  render skips.
- **Function headers and hoisted lines** (since 8a): `Param` and `Declaration` hold their type, `any` included, and the
  walker marks a parameter nothing reads (`MarkUnread`) once `Compile` has every read. No parser reads mion's own output.
  `tsannotate.Function` and `TypedFunction` on user pure fns stay: mion did not write that code.
- **Imports come from the tree** (since 5c2): each `T_`, `W_`, `C_`, `D_`, `__rtcs_` name a typed function writes is a
  type name leaf. `factory.slots` gathers the names of the tree it printed (`codenode.TypeNames`) and
  `addTypeModules` (`compiler/resolver/typemodules.go`) imports those, so text that was built and then dropped (a
  span in untyped mode, a pruned declaration, an elided child) never adds an import. An unused type-only import fails
  `noUnusedLocals`.
- **Cache**: `diskcache.RTEntry` (`diskcache/format.go`) stores the rendered text and, beside `ChildRefs` /
  `PureFnRefs`, the type names it spells (`TypeNames`, since 5c2; the run-types ones since 5e). A warm build must import exactly what a cold one
  does.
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
  `any`, and the nodes say `any` themselves (`v?: any`, `const r0: any = {}`). Separate scriptc work shrinks that gate;
  keep the two in step.
- **Lookup types are not the plain signature.** `lookupSignature` and `tsSignature.neverWire` (`tsmark.go`) loosen a
  dependency lookup for the mutate families (`looseLookupTags`) and for the error collectors under a scriptc
  workaround (`errorCollectorTags`). Under `fixedTuples` an encoder's input and wires differ from
  `T_` / `W_` / `C_` (`placeholderRefs`, `json_shared.go`). Each stays a typed choice made when the node is built.
- **scriptc workarounds** read a `Profile` capability, never the target or the emit mode
  ([typefunctions/AGENTS.md](../../../ts-go-runtypes/pkg/cachegen/typefunctions/AGENTS.md)). Node types follow the same
  rule.
- **Proof the new import record is complete** (part 5c2): while it was built, the old scanner ran beside it over
  every emitted entry, outside the repo. The tree check keeps it complete: no text may spell a type module name, only
  its leaf. 5e did the same for the run-types names, which the check covers too.

### Kept for the optimising phase

Things done only so each part keeps the output byte for byte the same (O5), to undo in a later optimising phase.
That phase may change the output: the test suites are its safety net, not the output comparison. Two kinds:

- generated output kept as is (an extra `;`, an unused local, a check that could merge with another);
- node design shortcuts (a node or helper shaped to reproduce the old text, a build step that only exists to
  match it, work compiled and then dropped).

Each part adds every case it notices, in its own PR, even when it does not touch it. After phase C, this list
becomes the todo for the optimising phase, and this section goes.

Entry format: `- <part>: <output line or code site>; why: <what to change and what it would gain>.`

- 5a1: validate tuple with a rest member, `…return false;\n}\n\nreturn true`; why: the tuple writes `\n` after the
  rest loop's head, which already ends in `\n`; drop one for a byte less per rest tuple.
- 5a1: root statement bodies, `…; return v` (`walker.go`, the root wrap writes `" return "`); why: drop the space,
  one byte per mutating body.
- 5a1: `endStatementCode` writes `;` after a `}` block and a lone `;` for an empty child (`missingEnd`); why: no
  statement needs `;` after a block and an empty child needs none, a byte each.
- 5a1: validate `Finalize` takes a bare constant `true` body as a noop, reached only by the resolver's noop agreement
  test (an optional `any` property root); why: a root never compiles to a bare `true` in a real build, so the case
  and its pin can go.
- 5a1: JSON restore of a tuple with a fixed head and a rest (`[Date, ...Date[]]`),
  `if (Array.isArray(v)) {v[0] = …;if (Array.isArray(v)) {for …}}`; why: the rest loop keeps its own array guard
  inside the tuple's; drop the inner one, one check per decode.
- 5a1: the decode union and the tuple restore skip a second guard only when the child's guard is built from the same
  pieces (`isGuardedBy`); why: compare the guarded kinds, so equal checks written two ways also merge.
- 5c1: hoisted lines, `const a = …;\nconst b = …;` (`newFactory` joins them with `;\n`); why: drop the newline, one
  byte per hoisted line.
- 5c1: a record with a pattern beside its index signature, `const rePPSkip_rec_0 = new RegExp("^x_");` then
  `const reKey0 = new RegExp("^x_");`; why: the same pattern is hoisted once per check that needs it; one shared line
  per pattern saves a line and a regex build each time.
- 5c1: the patternProperties and contains checks, `((() => {for (const pk0 in v.rec) {…}return true;})())`
  (`validate.go`); why: every other block is hoisted once per factory, this one builds a closure per call; hoist it too.
- 5c1: a check already in parentheses gets a second pair, `if (!((typeof v.rec[k0] === 'object' && …)))` (validate's
  index signature loop); why: two bytes per check.
- 5c1: lines are hoisted on a guess and dropped when nothing uses them: an index arm behind a catch-all (`reIdx0`), the
  key list of a class read by its own serializer (`k_<id>`), the date and time parsers of a format with no bound
  (`valueKeyExpr` runs before the bounds are read); why: hoist only where the code is kept, less build work.
- 5c1: `let cs_<id>, cs_<id>_ep = -1` is one line with two names, so a declaration has a second reference
  (`codenode.LetPair`, `Declaration.Second`); why: two `const`-shaped lines need no pair and no second name.
- 5c1: the factory's last `return <name>` and a function's call to itself, `<name>(v.next)`, spell the inner function's
  name as text (`newFactory`, `emitDepCall`); why: make the inner function a declaration too, so every name used in a
  factory is a reference and one walk sees them all.
- 5b1a: a scriptc class with its own serializer (`{acc: Acc}` with `Acc` registered) compiles its structural body, then
  drops it, in `prepareForJsonMutate`, `restoreFromJsonMutate`, `compactForJson` and `compactFromJson`; why: ask for the
  serializer first, one body less to build per class, and the four families can join `lostFrameFamilies`.
- 5b1a: a hoisted function takes every local its accessor holds, read or not, `const ctxFn0 = function(v,i0){…}` with no
  `i0` in the body (`hoistOver`); why: take only what the body reads, a parameter and an argument less.
- 5b1a: a required `any` key with an inherited name reads
  `(Object.prototype.propertyIsEnumerable.call(v, 'constructor') ? v.constructor : undefined)`, beside a presence test
  that asks the same (`requiredAnyRead`); why: one test per key.
- 5b1a: `depValExpr` adds the TypeScript `!` after any read in brackets, `v['a b']!` included; why: only an index can be
  missing, a quoted member needs none.
- 5b1a: the JSON content check, `((s) => {try {JSON.parse(s);return true;} catch {return false;}})(v)`, and the inline
  object walk, `((o) => {…})(v)`, build a function per call (`jsonParseCheck`, `hoistedWalkCall`); why: hoist them once.
- 5b1a: a check repeats a long read, `v.a.b[i0].length >= 2 && v.a.b[i0].length <= 5`; why: read it once into a local,
  less code and fewer lookups.
- 5b1a: `jsonKindsGuard` writes `if (true)` for a union member that takes every JSON kind; why: write the body alone.
- 5b1a: `typedObjectArms` builds a union's atomic exclusion (`!Array.isArray(v) && !(v instanceof Date)`) on a made-up
  `v`, only to learn whether one exists, then drops it; why: ask the layout once and keep the answer.
- 5b1b: the keyed clone writes `_r['a'] = …` in an object with an index signature and `_r.a = …` in a plain one; why:
  one spelling, 3 bytes per key.
- 5b1b: the clone restore's index loop ends its last catch-all arm with `; continue;`; why: nothing follows it, 10 bytes
  per loop.
- 5b1b: a Set with nothing to restore, `v = Array.isArray(v) ? new Set(v) : v`; why: `if (Array.isArray(v)) v = new Set(v)`
  writes nothing for a value that stays.
- 5b1b: the union clone's object arm builds then returns, `const _r=[-1, _o];return _r;`; why: return the array.
- 5b1b: `emitParseContainsPredicate` builds a loop over its parameter, then a second one over the value for a child with
  no check, and drops the first; why: ask whether the child has a check first, one loop less to build.
- 5b1b: the clone restore and parse of a tuple take an `el` local for a slot that needs no work; why: name only what is
  read, so the numbers have no gaps and less is built.
- 5b1b: parse checks a number twice with one error, `typeof v !== 'number'` then `!Number.isFinite(v)`; why: the second
  alone refuses both.
- 5b1b: a typed optional tuple slot is read twice, `const el0 = v[1]; … const el1 = el0`; why: one local.
- 5b1b: a typed Map parse binds the entry, then its key and value again (`me0`, `mk0`, `mv0`); why: read the pair once.
- 5b1b: a typed tagged union reads `uw0[0]` into `idx0`, then tests `uw0[0] === 1` per arm; why: test the local.
- 5b1b: parse compiles index arms it never writes; why: [the todo](../parse-compile-only-written-arms.md) says how, less
  work per type and the parse families can join `lostFrameFamilies`.
- 5b1b: a tagged union arm tests again what chose it, `case 'a': {let el0 = u0;if (!(typeof el0 === 'object' && …`
  (parse); why: the switch already read the tag, one check less per decode.
- 5b1b: parse reads `el0.kind` again after the switch on it matched the literal; why: write the literal.
- 5b1b: a grouped union check has extra parentheses, `(((ctxFn0(el0))) || …)`; why: four bytes per member.
- 5b1b: the plain and the compact clone encode Map and Set with two near-equal functions
  (`emitNativeIterablePrepareForJsonClone`, `emitNativeIterableCompactForJson`); why: one function, one place to fix.
- 5b2: three loops name their counter after the child is built, `for (let i0 = 0; …) {let el0 = v[i0]; …}`
  (`emitTypedWireArrayRestore`, `emitArrayRestoreClone`, `emitTupleRestoreClone`); why: name it first, then
  only the two rebuilt union objects (`parse_union.go`) need `Accessor.Bind`, and a path can be written when its throw
  is built.
- 5b2: a hoisted function gets the loop variables its paths read only at the end of `Compile`, added to a list already
  built (`PassPathLocals`, `Node.insert`); why: with every counter named first, the function knows them when it is hoisted.
- 5b2: such a parameter is optional, `const ctxFn0 = function(v,i0?: number)`; why: every call passes it.
- 5b2: such a parameter is `any` when its loop starts past 0, `for (let i0 = 2; …` (`addedParamType`); why: a counter is
  always a `number`.
- 5b2: every throw spells its whole path, `utl.invalid('string','$.a.b.name',…)`; why: throws of one object repeat the
  parent's path, a shared start is less code per type.
- 5a2: validate of a Map writes `const rk0 = true;` then `if (!(rk0)) return false;` for a key or value that takes
  anything; why: nothing to test, so write nothing, two statements less per entry.
- 5a2: validate of a Map binds each check to a name and tests it once (`rk0`, `rv0`); why: test the check itself, one
  local less per key and per value.
- 5a2: validation errors of a `Map<any, any>` loops only to count, `for (const entry0 of v.entries()) {i0++;}`; why: drop
  the loop, it reports nothing.
- 5a2: a branded read with brackets inside brackets is cast in parentheses, `(v['a]b'] as T_id)` and
  `(v[0][(v[0].length - 1)] as T_id)` (`isDirectRead`); why: TypeScript needs none, so the answer becomes "no cast and no
  `!` in it" and the walk loses its flag.
- 5a2: the typed union prepare repeats a cast read, `(v as T_ob).may!`, in every test of a member; why: read it once
  into a local, which narrows, so no cast and no `!`.
- 5a2: typed parse checks a formatted value's type on the read, then names it,
  `if (typeof v.a !== 'string') …;const res0 = v.a;` (`applyTypedWireParsePostConstraints`); why: name it first, one read
  less per value.
- 5c2: each cast is its own small node, two marks around a text and a name, `((v.a as T_x) as W_x)` (`Accessor.As`); why: a
  cast as a field of the read it casts is one node less per cast, and wins back the 2% more allocations a typed render
  makes since 5c2.
- 5c2: a cast value keeps its text beside the node of its cast (`Accessor.As`); why: print it from its parts, so
  no name is spelled twice in memory.
- 5c2: the typed delegate and the JSON decoder name the wire twice, `let w: W_x;try{w = JSON.parse(s) as W_x;}`; why: the
  cast is not needed on an `any` value, and the delegate's `unknown` one needs only one of the two.
- 5c2: a loose factory casts its inner function, `return f as unknown as (v: unknown) => T_x`, right after the factory's own
  result type says the same; why: one of the two is enough.
- 5c2: a hoisted function repeats the narrowed type of its caller's local,
  `function(obj0: Exclude<W_x, string | number | boolean | null>)`; why: name the narrowed type once, less text per function.
- 5c2: a mutate family's lookup is typed `(v: any, ...rest: any[]) => T_x` though every call passes one value
  (`lookupSignature`); why: drop the rest.
- 5e: every pure fn id is cast where it is written, `utl.getPureFn<…>('x' as PureFnId)`; why: the lookup is already typed by
  the fn, so an overload taking a plain string drops the cast and its import.
- 5e: a typed factory says twice what it takes, `const __rt_x: FnTypeEntry={…,createRTFn:function g_x(utl: RTUtils)…`; why:
  the entry's type already gives `utl` its type.
- 5e: a class handler's register function takes an argument it never reads, `_id?: FnTypeEntry | string`
  (`ClassHandlerModuleBody`); why: a narrower type needs no import in the module.
- 5e: a pure fn module says the fn's types twice, in `export type <binding> = (a: string) => boolean` and in the typed body;
  why: one of the two could be read off the other.
- 5e: a package's pure fn index writes `"runTypesNames": []` on every typed row that names none, 564 of 629 rows of the
  comparison corpus; why: an index that says once which compiler wrote it could leave the empty ones out.
- 5e: the pure fn typed text, the module renderer and the class handler module record names in a list beside their text
  (`codenode.NameList`); why: with those texts as nodes the tree is the only record.
- 6: a tuple with batch nulls spells the root's name once per slot, `[null | T_x[0], T_x[1], (T_x[2])?]`
  (`placeholderRefs`); why: one named type per tuple is less text per function that takes it.
- 6: `null` comes first in one type and last in another, `null | T_x[0]` and `string | null`; why: one order, so equal
  types are equal text.
- 6: types are written with spaces, `(v: any, ...rest: any[]) => T_x`, where code has none; why: only a compiler reads
  them, a byte per comma, arrow and union arm.
- 6: the `any`s inside bodies, `const r0: any = {}`, `((dtp?: any) => …)(v)`; why: the emitter knows the
  type of each, and a precise one keeps scriptc on its fast path.
- 6: a cast or a `!` never says how its code ends (`newTyped`), since a marked print ends in a mark; why: with the marks
  gone it can answer with its child's end, and a parent stops adding a `;` it does not need.
- 7a: a cast keeps its parentheses in the plain JS too, `(v)` from `(v as any)` (validate's union) and from
  `(v as string)` (`formatValExpr`); why: only TypeScript needs them, two bytes per check.
- 7a: the domain and email checks declare their locals first, `let start = 0, pos: any, name: any`; why: each is a
  number or a string the emitter knows, and one declared where it is set needs no type.
- 7a: validate of a Map or a Set nothing can fail still loops, `for (const _entry0 of v.entries()) {…}`; why: drop
  the loop, and the `_` of an unread name goes with it.
- 7a: the unique items check of a Set copies it with a function built per call,
  `((src: T_x) => {const copy = new Set<unknown>();…})(v)` (`UniqueItemsHelperArg`); why: hoist it once.
- 7a: the flat union restore casts the value in each test, `(v as unknown)` twice (`untypedKindsGuard`); why: read it
  once into an `unknown` local.
- 7a: the keyed prepare's list of new Map entries is `const ml0: any[] = []`; why: the wire type of an entry is known.
- 7a: a keyed-write-order copy is `const _r: any={a:x as any,…}`, a cast on each value and an `any` around them; why:
  one may be enough, if scriptc still keeps the key order with it.
- 7a: a typed copy says its type twice, `const _r: T_x = {…} as unknown as T_x` (`cloneObjectInitCast`); why: the cast
  alone is enough.
- 7a: `asTypeOfCode` casts with no parentheses, `v as T_x`, so each caller must know nothing is glued after it; why:
  the node could add them where its parent needs them.
- 7a: the formats packages ask their context for `any` in typed output (`EmitContext.AnyType`), since they cannot
  see the output mode; why: with real types in place of each `any` the method goes.
- 7d1: a function hoisted from a tuple's rest item or from a Set or Map entry takes `e0?: any`, one hoisted from an array
  item takes `e0: T_x` (only the array arm calls `setTypeLocal`); why: store those types too, and the copy stays typed.
- 7d1: the raw copy of an unmatched key casts both sides on every pass,
  `(_r as unknown as Record<string, unknown>)[k0] = …`, even when `_r` is `any` (`rawKeyCopy`); why: one typed view
  before the loop, or no cast on an `any`.
- 7d1: a merged union object is typed `Extract<W_u, [-1, unknown]>[1]` (`memberArmAccumulator`); why: a named wire type
  for it is less text and less work for the compiler.
- 7d1: a batch null is cast in two shapes, one with real parentheses for a slot, one with TypeScript-only ones for a
  rest item (`nullOrWire`'s two callers), and the slice spells `(null | T_x)[]` again; why: one helper, and one named
  type per tuple.
- 7d1: a Set or Map whose items copy to a constant loops with an unread name, `for (const _e0 of v) a0.push(null)`; why:
  fill an array of `v.size`, and the `_` goes with the loop.
- 7d1: an array of such items maps with an unread parameter, `v.map(function(_e0: T_x){return null})`; why: a function
  with no parameter.
- 7d1: `asWireCode` casts with no parentheses, `x as W_x`, as `asTypeOfCode` does; why: the node could add them where its
  parent needs them.
- 7d1: the merged union arm reads `(v as any)` for every member, though a root union's body is loose already
  (`unionPrepareForJsonCloneCode`); why: read it once into an `any` local.
- 7d1: an index signature on its own spells its record, `const _r: {[k: string]: W_x} = {}`; why: name the wire type of
  the record once, as an object's is.
- 7h: format transform puts parentheses around a call in typed output, `((v.a as string).toLowerCase()) as T_x`
  (`GroupsChild`); why: a call needs none before `as`.
- 7h: format transform writes a long path twice, `v.items[i0]!.a = ((v.items[i0]!.a as string)…`; why: read the
  parent once into a local.
- 7h: the plain JS decoder has `try{w = JSON.parse(s);}catch(e){if(!(e instanceof TypeError))throw e;…}`; why: given
  a string, only the typed cast can throw that TypeError; without the `try`, a non-string input fails with its raw error.
- 7h: the `h/` module spells each handler type twice, at its slot and in the register function's parameter; why: a
  named type says it once.
- 7h: the `h/` module reads `handler?.deserialize` when `handler` is required; why: drop the `?` there.
- 7h: the `h/` module is a text template that prints its types one by one, with a name list filled beside it
  (`ClassHandlerModuleBody`); why: a node tree gives its text and its names in one print.
- 7h: the `h/` module builds its types again for each registered class, 81 allocations where joined strings took 18; why:
  build them once per handler shape, or share them, and the cost per class goes back down.
- 7d2: a restored object with an optional inherited name says its type twice, `const r0: T_x = {…} as unknown as T_x`,
  and with a loose index signature only in the cast, `const r0 = {…} as unknown as T_x` (`restoredObject`); why: the
  cast alone is enough for both.
- 7d2: a restored object with an index signature (keyed walk, or a loose one), a merged union object and a tuple's list
  are `any`, `const r0: any = {…}`, `const r0: any = {}`, `const t0: any[] = []`; why: their types are known.
- 7d2: a plain array restore builds an `unknown[]`, a tuple's an `any[]` (`emitArrayRestoreClone`,
  `emitTupleRestoreClone`); why: one of the two, or the item's own type.
- 7d2: a union's object pair is picked with `[-1, object]` when read and `[-1, unknown]` when written
  (`typeObjectWirePair`, `typeObjectPair`); why: one spelling, so one shared type.
- 7d2: a narrowed union wire spells its type on the local,
  `const obj0: Exclude<W_x, string | number | boolean | null> = v` (`bindBareObjectWire`), and again on each function
  hoisted below it (5c2's entry); why: name it once.
- 7d2: a readonly array is filled as `const a0: T_x[number][]` (`typedArrayTargetAnn`); why: the item type has a name of
  its own.
- 7d2: a branded value is cast in two shapes, `v.a as T_x` for a direct read and `(BigInt(v) as T_x)` for the rest
  (`brandValue`); why: TypeScript needs the parentheses for neither, where it is written.
- 7f: compact restore's object is `const r0: any = {a:p0}`, restore clone's is `const r0: T_x = {…}`
  (`emitObjectCompactFromJson`, `restoredObject`); why: one builder for both, and the object is typed.
- 7f: parse starts an object with an index signature or an optional readonly property as `const r0: any = {}`; why: its
  type is known.
- 7f: parse unwraps a merged union object into `const src0: any = {}` or `{...v}` (`emitUnpackPositionalMerged`,
  `emitKeyedSubUnwrap`); why: its merged shape is known.
- 7f: parse fills arrays and tuples as `const r0: unknown[] = new Array(v.length)`; why: the item's own type.
- 7f: a union's try arm declares `let el0: any = v` only so a rebuilt value can be assigned back
  (`emitParseUnionTryArm`); why: a second local for the rebuilt value, both typed.
- 7f: a grouped union's check is a hoisted `function(x0: any){…}` (`hoistBoolPredicateFn`); why: the group's shape is
  known.
- 7f: a check no value can pass still loops, `for (const _pk0 in x0) {return false;} return true;` and
  `for (const _el4 of x2) {if (!((0 >= 1))) return false;}`; why: test for "empty" once, and the `_` goes with the loop.
- 7f: each member of a grouped union hoists its own copy of the check of a property they share
  (`emitGroupedPostConstraintPred`); why: hoist it once.
- 8a: a hoisted function types a parameter `?: any` even when its type is known (`typeCtxFn`); why: the call site knows it.
- 8a: that `?` is written on every `any` parameter, though each call passes them all; why: drop it.
- 8a: a hoisted function that never reads `v` still takes it, `function(_v?: any,e0?: any)`, and each call passes it
  (`createFnInContext`); why: leave out both.
- 8a: the JSON schema's inner function takes an argument nothing reads, `(_v?: undefined)`; why: drop it.
- 8a: the hoisted key counter loops over a name it never reads, `for (const _k in o) n++` (`countWalkCall`); why: count
  in the sweep that already runs, or another way.
- 8a: the errors families' `pth` and `er` count as read without asking (`markUnread`), as about 100 places spell them as
  text; none of 44,958 measured factories has an unread one; why: make them values, and the question is asked.
- 8a: "is it read" is asked by name (`ReadsLocal`), so a local of the same name inside counts as a read; why: ask by value.
- 8a: the redirect's arrow and the sibling patterns' arrow are glued from pieces (`buildRedirectEntry`,
  `publishSiblingPatternsForIndexSig`); why: `Function` has no arrow form, so the tree check cannot see their parameters.
- 8a: a second pass over the built functions sets each `_` (`MarkUnread`); why: decide it when the function is built, once
  the loop positions an error path reads are known by then.

## Parts

### First: correct output

0. The squeeze in `Finalize` goes: user strings and property names with doubled spaces, tabs or `;` stay as written,
   in every family and emit mode, and emitters stop writing `;;`. Tests cover a literal and a property name, per
   family. Lands before part 1, so the reference output is right. `medium`. done (#853).

### Phase A: clean migration

1. Output comparison tool: renders everything the Go fixtures and the run-types suites generate, in every emit mode
   (`code`, `functions`, `both`, `ts`) and target, and diffs it against a base ref. It covers whole modules and
   rewritten developer files, import lines included (parts 5d, 5e and 5f change those). Local only, no CI lane (the
   owner's call): each PR of parts 2 to 8 runs it after its final rebase. `medium`. done (#858).
2. Speed trial: the walker and the validate family return `src`-only nodes; measure against main with the
   benchmarks above and the suite build; the owner decides go or no-go on the numbers (a speed loss that is not
   terrible is a go). `complex`. done (#859), owner's go 2026-12-20,
   [part-2](../../done/feature-generated-code-ast/part-2-speed-trial.md). Numbers: the speed trial findings above.
3. The remaining families return `src`-only nodes, every one proven byte-identical by the tool. 11 PRs, built one at a
   time in this order (decision C1); each `complex` at most:
   - 3h. unique key and the structural formats on nodes; the node type moves to its own package first. `complex`.
     done (#866), [part-3h](../../done/feature-generated-code-ast/part-3h-unique-key.md)
   - 3a. validation errors; adds the node forms of the statement join helpers. `complex`.
     done (#871), [part-3a](../../done/feature-generated-code-ast/part-3a-validation-errors.md)
   - 3g. format transform, class handler and serializer (`classSerializerReg`, `jsonSchema`), JSON composite.
     `complex`. done (#873), [part-3g](../../done/feature-generated-code-ast/part-3g-small-families.md)
   - 3b. JSON keyed prepare and restore. `complex`.
     done (#875), [part-3b](../../done/feature-generated-code-ast/part-3b-json-keyed-prepare-restore.md)
   - 3f. unknown keys; gives the safe-clone helpers their node forms. `complex`.
     done (#876), [part-3f](../../done/feature-generated-code-ast/part-3f-unknown-keys.md)
   - 3c1. JSON clone, prepare side. `complex`.
     done (#877), [part-3c1](../../done/feature-generated-code-ast/part-3c1-prepare-clone.md)
   - 3e1. parse core, parse on nodes. `complex`.
     done (#878), [part-3e1](../../done/feature-generated-code-ast/part-3e1-parse-core.md)
   - 3e2. parse unions. `medium`.
     done (#879), [part-3e2](../../done/feature-generated-code-ast/part-3e2-parse-unions.md)
   - 3e3. typed-input parse walk; converts the shared typed builders. `complex`.
     done, [part-3e3](../../done/feature-generated-code-ast/part-3e3-typed-input-parse-walk.md)
   - 3c2. JSON clone, restore side, typed restore walk included. `complex`.
     done (#881), [part-3c2](../../done/feature-generated-code-ast/part-3c2-restore-clone.md)
   - 3d. JSON compact. `medium`.
     done (#882), [part-3d](../../done/feature-generated-code-ast/part-3d-json-compact.md)
4. Strings gone from the walker: no emitter returns raw text; the string form of `RTCode`, the walker's text path
   and every shared-helper wrapper go; the scriptc class root cut goes too (5a1's item 8). After 3d. `complex`.
   done (#883), [part-4](../../done/feature-generated-code-ast/part-4-strings-gone-from-walker.md)

### Phase B: nothing reads generated text back

5. Each text read in the phase B findings table moves to node fields, output byte for byte the same apart from the
   accepted changes named in each part. Each `complex` at most, except 5c1, 5b1a and 5b1b, past it by the owner's
   choice (C37). Built one at a time in this order (decision C37): 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e,
   after part 4. 5d and 5f run beside part 3 instead (5d once 3h is merged), not in this order.
   - 5a1. Statement-shape fields on the node: end kind, identity, constant, guard apart from body; the child-text
     checks, the trims and the noop text checks go. First in phase B. `complex`.
     done, [part-5a1](../../done/feature-generated-code-ast/part-5a1-statement-shape-fields.md)
   - 5c1. Hoisted lines, their uses and the factory as one node tree: declaration and reference node kinds, hoisted
     lines are declarations, the format interface returns nodes, every use of a hoisted name is a reference node,
     liveness walks the tree, the factory level is one node tree (walker entry, override redirect, typed delegate, JSON
     composite); no text scan picks the hoisted lines any more. After 5a1. `complex`, past it (C37).
     done, [part-5c1](../../done/feature-generated-code-ast/part-5c1-hoisting-and-factory-nodes.md)
   - 5b1a. Accessor values: the value type and helpers, walker frames, the emit context, ctx fns from values, the
     validate families, JSON keyed, compact, format transform, flat unions, formats and unique key. After 5c1 and the
     C26 fix. `complex`, past it (C37).
     done, [part-5b1a](../../done/feature-generated-code-ast/part-5b1a-accessor-values-walker-validate-json.md)
   - 5b1b. Accessor values in JSON clone, unknown keys, parse (the throw builders take values) and the typed wire
     walks; no accessor is text any more. After 5b1a. `complex`, past it (C37).
     done, [part-5b1b](../../done/feature-generated-code-ast/part-5b1b-accessor-values-clone-parse-typed-wire.md)
   - 5b2. Error paths built from accessor values, the loop variables a hoisted function's paths read, parameter types by
     what the local is; the parse path pass goes. After 5b1b and the C28 fix. `complex`.
     done, [part-5b2](../../done/feature-generated-code-ast/part-5b2-error-paths.md)
   - 5a2. Facts about values: a value answers whether it is a bare name, a direct read, read in brackets or already
     asserted, and the Map checks ask the nodes what they read; no text check on a value is left. After 5b2. `medium`.
     done, [part-5a2](../../done/feature-generated-code-ast/part-5a2-accessor-facts.md)
   - 5c2. Type module names are reference nodes collected at render and stored in both disk caches
     (`FormatVersion` up once); the text scanners go; the signatures become nodes. After 5a2. `complex`. done,
     [part-5c2](../../done/feature-generated-code-ast/part-5c2-type-name-references.md)
   - 5e. The run-types imports of a typed module come from a record; the word scan in `withTypedHeader` goes. After
     5c2, last in phase B. `medium`. done,
     [part-5e](../../done/feature-generated-code-ast/part-5e-typed-module-imports.md)
   - 5d. Formats declare their error keys, the generator reads them; types copied from a developer's pure
     function are judged on the AST (the former 5g, decision C18); the published signature is written when read
     (C24, C35). Independent of every part; built beside part 3 once 3h is merged. `complex`.
     done (#872), [part-5d](../../done/feature-generated-code-ast/part-5d-error-keys-and-pure-fn-types.md)
   - 5f. Import paths are spelled when a file is written, for generated modules and for the line added to a
     developer's file; the regexes in `relimports.go` go. Needs only part 1; built beside part 3. `complex`, done (#870),
     [part-5f](../../done/feature-generated-code-ast/part-5f-import-paths.md)

### Phase C: types on nodes

6. A typed node surface and the two-mode render, with the visitor coverage test the repo requires
   ([ts-go-runtypes/AGENTS.md](../../../ts-go-runtypes/AGENTS.md)); the signature templates move whole here (C23).
   After all of phase B. `complex`. done,
   [part-6](../../done/feature-generated-code-ast/part-6-typed-node-surface.md)
7. Families move their `tsAnn` spans to node types, typed output and plain JS byte-identical, by
   [part 6's recipe](../../done/feature-generated-code-ast/part-6-typed-node-surface.md#the-per-family-recipe).
   5 PRs, built one at a time in this order (7h may run beside 7d1, 7d2 or 7f); each `complex` at most:
   - 7a. validate, validation errors, unique key, JSON keyed, unknown keys. done,
     [part-7a](../../done/feature-generated-code-ast/part-7a-validate-keyed-unknown-keys.md)
   - 7h. format transform, class handler module and serializer card, JSON composite. done,
     [part-7h](../../done/feature-generated-code-ast/part-7h-format-class-composite.md)
   - 7d1. JSON clone, prepare side. done,
     [part-7d1](../../done/feature-generated-code-ast/part-7d1-prepare-clone.md)
   - 7d2. JSON clone, restore side, with the typed-wire builders. done,
     [part-7d2](../../done/feature-generated-code-ast/part-7d2-restore-clone.md)
   - 7f. parse and JSON compact. `medium`. done,
     [part-7f](../../done/feature-generated-code-ast/part-7f-parse-and-compact.md)
8. Text tools gone, two PRs in order:
   - 8a. typed factories and function headers; no parser over mion's own output. `complex`. done,
     [part-8a](../../done/feature-generated-code-ast/part-8a-function-and-factory-types.md)
   - 8b. one tree rendered as JS and TS; `tsMark`, `JsText`, `TsText`, `tsAnn`, `tsAnnIf` gone. After 8a. `complex`.
     open: `part-8b-two-renders-marks-gone.md`

### Independent

9. Type modules print their children's names directly, with no placeholder scan. Independent of parts 1–8: may run
   any time. `complex`, done (#855),
   [part-9](../../done/feature-generated-code-ast/part-9-type-module-names.md)
10. Source conversion (`convert`) and API types (`compiler/apitypes/outside.go`) keep each type name as data until
    the output file is written, then spell it. The final name is picked per output file (import aliases,
    `MakeUniqueName`), so it is not known at print time. Independent of parts 1–8; planned in the second wave (the owner's
    call, 2026-12-20). `complex`, done (#868),
    [part-10](../../done/feature-generated-code-ast/part-10-type-names-as-data.md)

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
- Nothing reads generated text back: no placeholder, no regex, no `strings` search on emitted code, no re-parse. Two
  contract tests keep it so: no non-test file under `cachegen` or `compiler` imports `regexp`, save the pure fn id hash
  and the package name check, and a tree is printed only at the listed places.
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
