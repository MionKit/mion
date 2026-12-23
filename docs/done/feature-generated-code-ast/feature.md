---
type: chore
spec: guidelines
size: feature
final-size: feature
status: done
created: 2026-12-16
---

# Generated code as a typed node tree

## Size

feature: one small fix (part 0), then three phases.
A: every emitter family moves from strings to `src`-only nodes (one family per PR,
after a speed trial decides go or no-go), output byte for byte the same. B: every step that reads generated text
back moves to node fields. C: every family gives its nodes a type, then the text tools that patch types in afterward
go. Type modules naming their children directly is one more, independent part.
Built as sized: 35 parts, one PR each.

## Status

Done with part 8b (2026-12-23). The owner gave the go-ahead on 2026-12-19, part 9 included. Each part was planned in depth
as its own todo before it was built, all of them in this folder. Planning ran in waves, the owner's call: parts 0 to 2
first; the rest after the owner's go on the part 2 speed numbers (given 2026-12-20). From 2026-12-20 the coordinator
supervised the build and settled open questions; every such decision is under "Decisions for the second wave".
Phase B (part 5) waited for phase A (parts 1–4), except 5d and 5f, which ran beside part 3; phase C (parts 6–8) waited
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
`_`. So are the marks (8b): `tsMark`, `JsText`, `TsText`, `tsAnn` and `tsSpan`.
Parts 9 and 10 removed the type name placeholder from type modules, source conversion and API types. Code mion did not write still has to be read, with the TypeScript parser: `tsannotate.Function`, `TypedFunction`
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
- **Types inside bodies** (`e0: T_x`, `as T_x`, `!`, `: T_x[number][]`): since part 7 each is a node field. The kept
  print still wraps it in `tsMark`, and `factory.slots` (`printclosure.go`) splits that one print: the marks go for the
  JS `code` string, their content stays for `createRTFn`. Part 8b prints the tree once per mode instead.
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

Things done only so each part kept the output byte for byte the same (O5). The list left this spec with part 8b: it is
now an open spec of its own, about optimising the generated code.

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
   [part-2](part-2-speed-trial.md). Numbers: the speed trial findings above.
3. The remaining families return `src`-only nodes, every one proven byte-identical by the tool. 11 PRs, built one at a
   time in this order (decision C1); each `complex` at most:
   - 3h. unique key and the structural formats on nodes; the node type moves to its own package first. `complex`.
     done (#866), [part-3h](part-3h-unique-key.md)
   - 3a. validation errors; adds the node forms of the statement join helpers. `complex`.
     done (#871), [part-3a](part-3a-validation-errors.md)
   - 3g. format transform, class handler and serializer (`classSerializerReg`, `jsonSchema`), JSON composite.
     `complex`. done (#873), [part-3g](part-3g-small-families.md)
   - 3b. JSON keyed prepare and restore. `complex`.
     done (#875), [part-3b](part-3b-json-keyed-prepare-restore.md)
   - 3f. unknown keys; gives the safe-clone helpers their node forms. `complex`.
     done (#876), [part-3f](part-3f-unknown-keys.md)
   - 3c1. JSON clone, prepare side. `complex`.
     done (#877), [part-3c1](part-3c1-prepare-clone.md)
   - 3e1. parse core, parse on nodes. `complex`.
     done (#878), [part-3e1](part-3e1-parse-core.md)
   - 3e2. parse unions. `medium`.
     done (#879), [part-3e2](part-3e2-parse-unions.md)
   - 3e3. typed-input parse walk; converts the shared typed builders. `complex`.
     done, [part-3e3](part-3e3-typed-input-parse-walk.md)
   - 3c2. JSON clone, restore side, typed restore walk included. `complex`.
     done (#881), [part-3c2](part-3c2-restore-clone.md)
   - 3d. JSON compact. `medium`.
     done (#882), [part-3d](part-3d-json-compact.md)
4. Strings gone from the walker: no emitter returns raw text; the string form of `RTCode`, the walker's text path
   and every shared-helper wrapper go; the scriptc class root cut goes too (5a1's item 8). After 3d. `complex`.
   done (#883), [part-4](part-4-strings-gone-from-walker.md)

### Phase B: nothing reads generated text back

5. Each text read in the phase B findings table moves to node fields, output byte for byte the same apart from the
   accepted changes named in each part. Each `complex` at most, except 5c1, 5b1a and 5b1b, past it by the owner's
   choice (C37). Built one at a time in this order (decision C37): 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e,
   after part 4. 5d and 5f run beside part 3 instead (5d once 3h is merged), not in this order.
   - 5a1. Statement-shape fields on the node: end kind, identity, constant, guard apart from body; the child-text
     checks, the trims and the noop text checks go. First in phase B. `complex`.
     done, [part-5a1](part-5a1-statement-shape-fields.md)
   - 5c1. Hoisted lines, their uses and the factory as one node tree: declaration and reference node kinds, hoisted
     lines are declarations, the format interface returns nodes, every use of a hoisted name is a reference node,
     liveness walks the tree, the factory level is one node tree (walker entry, override redirect, typed delegate, JSON
     composite); no text scan picks the hoisted lines any more. After 5a1. `complex`, past it (C37).
     done, [part-5c1](part-5c1-hoisting-and-factory-nodes.md)
   - 5b1a. Accessor values: the value type and helpers, walker frames, the emit context, ctx fns from values, the
     validate families, JSON keyed, compact, format transform, flat unions, formats and unique key. After 5c1 and the
     C26 fix. `complex`, past it (C37).
     done, [part-5b1a](part-5b1a-accessor-values-walker-validate-json.md)
   - 5b1b. Accessor values in JSON clone, unknown keys, parse (the throw builders take values) and the typed wire
     walks; no accessor is text any more. After 5b1a. `complex`, past it (C37).
     done, [part-5b1b](part-5b1b-accessor-values-clone-parse-typed-wire.md)
   - 5b2. Error paths built from accessor values, the loop variables a hoisted function's paths read, parameter types by
     what the local is; the parse path pass goes. After 5b1b and the C28 fix. `complex`.
     done, [part-5b2](part-5b2-error-paths.md)
   - 5a2. Facts about values: a value answers whether it is a bare name, a direct read, read in brackets or already
     asserted, and the Map checks ask the nodes what they read; no text check on a value is left. After 5b2. `medium`.
     done, [part-5a2](part-5a2-accessor-facts.md)
   - 5c2. Type module names are reference nodes collected at render and stored in both disk caches
     (`FormatVersion` up once); the text scanners go; the signatures become nodes. After 5a2. `complex`. done,
     [part-5c2](part-5c2-type-name-references.md)
   - 5e. The run-types imports of a typed module come from a record; the word scan in `withTypedHeader` goes. After
     5c2, last in phase B. `medium`. done,
     [part-5e](part-5e-typed-module-imports.md)
   - 5d. Formats declare their error keys, the generator reads them; types copied from a developer's pure
     function are judged on the AST (the former 5g, decision C18); the published signature is written when read
     (C24, C35). Independent of every part; built beside part 3 once 3h is merged. `complex`.
     done (#872), [part-5d](part-5d-error-keys-and-pure-fn-types.md)
   - 5f. Import paths are spelled when a file is written, for generated modules and for the line added to a
     developer's file; the regexes in `relimports.go` go. Needs only part 1; built beside part 3. `complex`, done (#870),
     [part-5f](part-5f-import-paths.md)

### Phase C: types on nodes

6. A typed node surface and the two-mode render, with the visitor coverage test the repo requires
   ([ts-go-runtypes/AGENTS.md](../../../ts-go-runtypes/AGENTS.md)); the signature templates move whole here (C23).
   After all of phase B. `complex`. done,
   [part-6](part-6-typed-node-surface.md)
7. Families move their `tsAnn` spans to node types, typed output and plain JS byte-identical, by
   [part 6's recipe](part-6-typed-node-surface.md#the-per-family-recipe).
   5 PRs, built one at a time in this order (7h may run beside 7d1, 7d2 or 7f); each `complex` at most:
   - 7a. validate, validation errors, unique key, JSON keyed, unknown keys. done,
     [part-7a](part-7a-validate-keyed-unknown-keys.md)
   - 7h. format transform, class handler module and serializer card, JSON composite. done,
     [part-7h](part-7h-format-class-composite.md)
   - 7d1. JSON clone, prepare side. done,
     [part-7d1](part-7d1-prepare-clone.md)
   - 7d2. JSON clone, restore side, with the typed-wire builders. done,
     [part-7d2](part-7d2-restore-clone.md)
   - 7f. parse and JSON compact. `medium`. done,
     [part-7f](part-7f-parse-and-compact.md)
8. Text tools gone, two PRs in order:
   - 8a. typed factories and function headers; no parser over mion's own output. `complex`. done,
     [part-8a](part-8a-function-and-factory-types.md)
   - 8b. one tree rendered as JS and TS; `tsMark`, `JsText`, `TsText`, `tsAnn`, `tsAnnIf` gone. After 8a. `complex`.
     done, [part-8b](part-8b-two-renders-marks-gone.md)

### Independent

9. Type modules print their children's names directly, with no placeholder scan. Independent of parts 1–8: may run
   any time. `complex`, done (#855),
   [part-9](part-9-type-module-names.md)
10. Source conversion (`convert`) and API types (`compiler/apitypes/outside.go`) keep each type name as data until
    the output file is written, then spell it. The final name is picked per output file (import aliases,
    `MakeUniqueName`), so it is not known at print time. Independent of parts 1–8; planned in the second wave (the owner's
    call, 2026-12-20). `complex`, done (#868),
    [part-10](part-10-type-names-as-data.md)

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

All hold since part 8b, each checked in its PR.

- Every emitter returns nodes, and one print per output joins them: `Src` for JS, `PrintAs` for TypeScript.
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
