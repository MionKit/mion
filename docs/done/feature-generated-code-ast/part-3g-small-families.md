---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3g: the small families (format transform, class name card, JSON Schema, JSON composites)

## Size

`complex`: one PR in one area (`cachegen/typefunctions`, Go only), but it converts four small families in three
stages and changes one shared test seam (the compiled tree hook takes a name, not a walker). Each stage alone is
`small` to `medium`; together they are about part 2's size. No new abstraction, flag or diagnostic; output stays
byte for byte the same.

Final: `complex`, as planned: Go only, four families and the composites, one test seam changed.

## Status

Part 3g of the `feature-generated-code-ast` umbrella (phase A). Per the owner's "merge small, split big" decision
(2026-12-20), the old parts 3g (format transform), 3i (class handler and serializer) and 3j (JSON composite) are one
part and one PR, still called 3g. Each old part is one stage with its own commits (Design).

Waits for, in the coordinator's build order (3h, 3a, 3g, 3b, 3f, 3c1, 3e1, 3e2, 3e3, 3c2, 3d, then 4):

- parts 0, 1, 2 and 9: done (node type, `codeBuilder`, `RTCode.Node` with `Src()` / `IsEmpty()` / `AsNode()`, the
  walker's `returnsNodes` option, the tree check, the lifetime test, the output comparison tool);
- **3h** (unique key): moves the node type into its own small package (no alias; `typefunctions` keeps its short
  constructors and `RTCode` builder on top) and turns the lifetime test into a table, one row per family. This part
  adds rows to that table;
- **3a** (validation errors): adds, in `codenode.go`, the node forms of the statement join helpers
  (`joinStatements`, `endStatement`, `addFullStop`), with the string forms kept as one-line printing wrappers.
  This part reuses them and adds none. The trim step is 3b's.

Must not run beside 3a or 3h (same files: `codenode.go`, the tree check, the lifetime table). Part 10 can run beside
it (no shared files). Every part 3 piece edits the family options list (one line each): a trivial rebase.

### Todo check (main at de375f8, coordinator approved 2026-12-21)

No drift: since this todo was written only 3a's last commits touched the package. `formattransform.go` has 22
`RTCode{` literals and 13 `.Code` reads; `joinStatementCodes`, `endStatementCode` and `fullStopCode` sit in
`codenode.go`; the lifetime test is 3h's table. Plan additions, approved, as built:

- The popped-frames record the lost-frame check reads is keyed by the function key too, and keeps the walker, which
  says whether the walk stopped unsupported; the check itself takes no walker.
- A lifetime row's `partial` (a walk that stops unsupported) is optional (`noPartial`). None of the three walker
  families has one: `classSerializerReg` and `jsonSchema` support every kind, and format transform consults
  `Supports` only before a dependency call, so an inline walk never stops unsupported.
- All three walker families joined the lost-frame check's family set. That check is what catches a format transform
  child printed early and pasted as text (the printed-by check cannot see it, its known blind spot).
- The composite tree and lifetime tests live in `json_composite_tree_test.go`. Composites have no frames, so its hook
  adds the same guard: a node printed while building must be in the tree (no composite helper prints early).
- Measured minimum depths: format transform 5 (walker and graph), composites 4 (the armed encoder). `csr` and
  `jsonSchema` are one text node (depth 0), so `expectFreed` now also fails when it watched no tree.
- `looseRead`'s bare `return JSON.parse(s);` is not reachable on a fresh body: a composite whose only primitive is a
  noop has no deps and returns the native JSON noop first. The table reaches `wrap`'s pass-through through the
  undefined root encoder (`JSON.stringify([v])`).
- The pin dump covers no required fixed tuple member, so a second test pins that arm
  (`formattransform_test.go`), also captured on main.

## Problem

Every emitter family still returns its code as a finished string (`RTCode.Code`), except validate (part 2) and the
parts landed before this one. Part 4 cannot delete `RTCode.Code` and the walker's text mode until every family
returns `src`-only nodes. Four small families, plus the JSON composites (not a walker family but the same string
glue), are converted here, output byte for byte the same, proven by the part 1 comparison tool:

1. **Format transform** (`createFormatTransformFn<T>`, mion's `sanitizeParams`, the fmt entries generated mocks
   use): a small emitter file that glues child statements with the statement join.
2. **`classSerializerReg`** (`csr`): registerClassSerializer's build-time name card, one literal at the root.
3. **`jsonSchema`**: the JSON Schema document, one literal at the root. No umbrella part named it before; it has the
   same shape as `csr`, so it lands with it (coordinator decision C8, not part 4).
4. **The JSON composites** (`createJsonEncoder`, `createJsonDecoder`, `createJsonParse` and their strategies): their
   inner function is one string glued with `+`.

Tiny example, a clone encoder over `obj1` today, built by nesting string helpers:

```js
const pjsFn = utl.getRT('A0Qb_obj1').fn;function tx9T_obj1(v){return JSON.stringify(pjsFn(v));}return tx9T_obj1
```

`pjsFn(v)` is pasted into `JSON.stringify(…)`, pasted into `return …;`, pasted into the function. After this part
each of those is a node listing the node it wraps; the printed text is the same.

## Context

### Decisions that bind this part (umbrella, part 2, owner and coordinator)

- A node is its own text pieces plus its child nodes, never a child's text pasted in. Wrapping the finished string
  in one box gains nothing (rejected by the owner). `Src()` prints once and keeps the text. Plain text `""` is no
  node (nil); "empty" means no node and no text.
- Logic stays in the emitter: local names (`i0`), child accessors, which parts survive, every branch and every side
  effect are decided when the node is built, in today's order. The print function only joins finished pieces and
  listed children, and captures only finished values.
- Phase A nodes hold `src` only: no new node field, no optimisation, no text scanner removed. A text read that stays
  prints the child at build time (`Src()`, kept) and decides there, never inside a print function. Phase B
  (part 5a) replaces those reads with node fields. The code type stays beside the node.
- A converted family returns `Node`, never `Code`; readers go through `Src()`, `IsEmpty()`, `AsNode()`. Each part
  moves the `.Code` reads it can reach (C5), no package-wide sweep.
- The family option `returnsNodes` turns node mode on per family; part 4 deletes it with the text mode.
- Context items stay plain text in phase A (parts 5b and 5c change them). Spacing and parentheses are the
  emitter's: a join adds nothing, a plain text node holds exactly today's literal.
- **Shared helper convention** (C2): a shared string helper converts with the first part whose walk reaches it; it
  gets a node form, and the string form stays as a one-line printing wrapper for families not yet converted; part 4
  deletes the wrappers. Never edit a sibling family's call sites ahead of its own part.
- **Factory level stays text through phase A** (C7): `WrapClosure`, the cfn override redirect, the typed delegate,
  the always-throw factory and `EmitDependencyCall`'s leaf string. None glues a child node: each wraps one printed
  inner function or is one flat string. Part 4 says so explicitly; they gain structure only where phase B or C needs
  a field (context items in 5b / 5c, types in phase C).
- **The disk cache stores rendered text**: a cached entry (walker family or composite) stays text, so the tree only
  covers what is freshly rendered.

### Stage A model: the format transform family

What it does:

- One family key, `formatTransform` (tag `fmt`, var prefix `g_fmt_`). No variant axis: no `typedInput`, no
  `numberMode`, no `rejectCircularRefs` (its circular guard panics on purpose). One argument `v`, mutated in place
  and returned.
- Only a string with a format that declares a `transform` rewrites anything: `v = <expr>`, with `<expr>` from the
  format's transformer (`v.trim().toLowerCase()`). Objects, user classes (members with no setter skipped), arrays,
  tuples and tuple members recurse to reach those strings. Every other kind (unions, Map, Set, Date, numbers, …) is
  identity: empty code.
- Its emit functions: the kind switch (`EmitVisitor`, already one switch naming every kind, `panic("unreachable")`
  after), object, property, array, tuple, tuple member. `EmitConstraints` returns the base unchanged. `Finalize`
  turns empty or `return v` into the noop short form.
- Code types: a transforming string leaf is an expression (`CodeE`); every other arm returns statements (`CodeS`) or
  empty. Every child is compiled with `CodeS` expected, so the walker never hoists a block into a context function
  for this family (a `CodeE` or `CodeS` child under a `CodeS` parent passes through; the root has its own branch).
  Re-check: the code type cross product in the walker's code type reconciliation.
- It never reaches the walker's typed-wire frames or the dependency path wrapper: its family options set neither
  `typedWire` nor `prefixesDepPath`. Its `typedBodyInPlace` option only decides, from the types, when the typed body
  stays loose (a readonly member); it reads no code.
- Dependency calls (a named child, an override) are a string from `EmitDependencyCall`; in node mode the walker
  already wraps that in a text node (part 2).

Where it reads a child's text today (counted on main at 439e8e9: 22 `RTCode{` literals and 13 reads of a child's
`.Code` in the emitter file; the implementer re-counts):

- 11 of the reads are "is the child empty" (`childRT.Code == ""` / `!= ""`): `IsEmpty()` answers them without
  printing.
- The object and tuple arms collect non-empty child codes into a slice and glue them with `joinStatements`. That
  helper reads the end of each part: it adds `;` after a part that does not end with `;`, **including after `}`**
  (unlike `addFullStop` / `missingFullStop`, which stop at `}`). 3a's node form keeps that rule (its unit table has
  "a part ending in `}` gets `;`"), so the bytes are the same.
- The other reads paste a child into a wrapper: `if (<presence test>) {<child>}`, `for (…) {<child>}`.

Real output, from a probe on main (object `{a?: Lower; b: Lower; t: [Lower?, ...Lower[]]}`, all inline):

```js
function fmt_root(v){if (v.a !== undefined) {v.a = v.a.toLowerCase()};v.b = v.b.toLowerCase();if (v.t[0] !== undefined) {v.t[0] = v.t[0].toLowerCase()};for (let i0 = 1; i0 < v.t.length; i0++) {v.t[i0] = v.t[i0].toLowerCase()} return v}
```

`};` after each block, `;` after the expression, no `;` before ` return v` (the walker's root wrap stops at `}`).
Re-check: a throwaway Go test that builds that dump, runs `Compile` on a `formatTransform` walker with
`InlineAllInternal`, and logs the declaration; delete it after.

Readers outside the emitter:

- `nodeFormatTransform` (the leaf expression from the format's transformer) is also called by the noop predicate
  (`isNoopForFormatTransform`), which only compares the string with `""`. It returns leaf text, not code: it stays a
  string. Its name says "node" in the old sense (a type node), which reads wrong in a package where the code node now
  exists (Design renames it).
- No other family calls this family's emit functions. Re-check: search the package for callers of the `emit…Format`
  functions and `FormatTransformEmitter{}` outside `formattransform.go`.
- Tests that touch it: the callable-interface test calls the property arm directly and reads `.Code`; the noop
  tripwire test's fake (`lyingNoopEmitter`) embeds this emitter, so it inherits the family options, and its own
  visitor returns `Code` text; the typed lookup tests render the family through `Collect` and check substrings; the
  kind rows, user strings and non-data agreement tables name the family key. Once node mode is on, the tree check
  runs on every format transform `Compile` in the package tests by itself (the hooks are set in the package
  `TestMain`).

The statement join's other callers: validation errors (3a, converted before this part), the flat union prepare and
restore (3b), the union layout's prologue (a list of declaration strings, 3b / 3c2). After 3a they call the string
wrapper; this part changes none of their call sites.

What the comparison tool covers here: the run-types suites call `createFormatTransformFn` in about 116 places (the
format transform suites, the override, class accessor, mock and transform feature tests), and rpc-router routes use
`sanitizeParams`. Those are mostly single strings, flat objects and arrays. Optional tuple members, rest members,
no-setter members and long statement chains are rare or absent in that corpus, so the tool alone may not reach every
arm (Tests adds a Go pin).

The separate todo `docs/todos/integrate-format-transform-into-parse.md` (opt-in: the parse family applies a
format's `transform` on each string leaf, so rpc-router's `sanitizeParams` routes can use single-pass `parse`). How
the two meet:

- It reuses the format transformers through the leaf expression helper. This part keeps that helper a plain string
  function (only its name changes), so the parse work can call it whether parse is text or nodes: a transformed leaf
  is leaf text with no child in either form.
- Its code lands in the parse core (string leaves, part 3e1). Before 3e1, 3e1 converts those sites; after 3e1, it
  writes nodes there directly. Its union arms (a failed probe must not mutate) touch the parse union code, part 3e2,
  the same way. Nothing here depends on it, in either order.
- The `formatTransform` family stays after it: `createFormatTransformFn` and the mock fmt demand still use it.
- Default output does not change in that todo (opt-in), so it does not disturb this part's comparison.
- Only shared file: `formattransform.go`, if that todo pulls the leaf write into a shared helper: a plain rebase
  conflict. Its text names the helper by its current name: the rename commit updates that todo's pointer too.

### Stage B model: `classSerializerReg` and `jsonSchema`

"Class handler and serializer" is, on inspection, three things, and only one is a family this part owns:

1. **The `classSerializerReg` family** (`csr`). Its one arm returns `return 'Acc';` (or `return null;` for an
   anonymous class) at the root. No children, no context items, no deps, no hoist. Converted here.
2. **The class serializer wrappers**: shared helpers every JSON codec family wraps its structural class code in
   (registry lookup, `serialize` / `deserialize` / rebuild branches, scriptc typed handler calls). Not a family; they
   convert with the first part whose walk reaches them (table below).
3. **The `h/<id>` class handler module**: a scriptc type module, rendered by the resolver beside `t/` and `w/`. Not a
   function body: no `RTCode`, no walker, no child code. Stays text in phase A (phase A converts function bodies
   only; the umbrella keeps module layout and type modules as they are). Its hand-written TypeScript
   (`(v: T_X) => W_X`, `let ser_X: …`) is phase C's (7j); the scan for the names functions use from it
   (`ClassHandlerRefsIn`, `ClassDataRefsIn`) goes in 5c.

The two families:

- Both render whole at the root: `IsRTInlined` is always true, `EmitDependencyCall` panics, `EmitConstraints`
  returns its base, `IsNoopType` is false and `Finalize` returns the text unchanged with no noop. Neither has a kind
  switch.
- Their root result is a `CodeRB` block, which the walker's code type reconciliation passes through unchanged at the
  root. In node mode `Compile` prints the kept root result once into the body and clears it (part 2), then
  `Finalize`, the parse path pass (a no-op here: no placeholder), the circular guard and the wrap run on text as
  today. So the generated text is the same by construction.
- `jsonSchema`'s document comes from the `schemadoc` renderer as one finished string (`doc.Source`). It is leaf text:
  not code mion glues from children; phase A changes nothing inside it.
- Re-check that nothing else reads their results: search for callers of their `EmitVisitor` outside their files
  (none on main at 439e8e9; the resolver's tests read the rendered modules, not `RTCode`).

Who converts the class serializer wrappers (seams for the other part 3 pieces; callers on main at 439e8e9, re-check
by searching the package for each name; "first to reach" in the build order):

| Helper | Called from | Converted by |
| --- | --- | --- |
| `wrapPrepareWithClassSerializer` | prepare mutate | 3b |
| `wrapRestoreWithClassSerializer` | restore mutate, restore clone, compact restore, typed-wire restore fallback | 3b |
| `scriptcClassRestore`, `scriptcClassRebuild`, `structuralUnlessSerialize` | the restore wrapper and parse's wrapper | 3b (through the restore wrapper) |
| `wrapSafeWithClassSerializer` | clone encoder, compact encoder | 3c1 |
| `wrapParseWithClassSerializer` (in the parse file) | parse object arm, typed-wire parse loose fallback | 3e1 |
| leaf helpers: `classSerializerLookup`, `classRebuild`, `classSerializeExpr`, `classDeserializeExpr`, `userClassName`, `registryClassName`, `scriptcClassReg` | many | stay strings: leaf text inside a node, as part 2 left validate's helpers |

Facts found for whoever converts them (not this part's work, but build sessions start cold):

- **Silent wrong output.** The wrappers read the structural child's `.Code` (five reads: the prepare `else` body,
  the clone `return` expression and its empty test, the restore and parse structural splice). A node-mode walker
  hands them a node, `.Code` reads `""`, and the class's structural code drops out with no error. The comparison tool
  catches it only where the corpus reaches the branch.
- **The scriptc root return cuts a suffix off text it just built** (`strings.CutSuffix` in `scriptcClassRestore`). A
  node form builds from the known pieces instead: nothing, or the structural child followed by its missing `;`, then
  `v = __rtcs_X.des(v)`, or `return __rtcs_X.des(v);` at a typed-result root. Same bytes: the cut removed exactly the
  suffix it had appended.
- **One text read stays in phase A**: the `;` added after the structural decode in `scriptcClassRebuild` reads the
  child's last byte. Print the child at build time (kept print), list it as a child (5a removes the read).
- **Side effect order** to keep: the lookup's `let cs_X, cs_X_ep = -1` context item, then the rebuild's `ci<n>` local
  and its key list. The structural child is built by the caller before the wrapper runs.
- **Empty tests** on the child (`elseBody != ""`, `expr == ""`, `structural == ""`) become `IsEmpty()`.
- **Branch coverage**: the corpus has registered classes in the run-types suites and the scriptc lane, but nothing
  guarantees each wrapper branch. A cheap extra proof: a table test written first against today's text code,
  pinning the exact output per wrapper × registration case (anonymous, runtime registry, scriptc with `serialize`
  optional and required, `deserialize` only, neither, typed-result root) × structural child (`CodeS`, `CodeE`,
  `CodeRB`, empty, `CodeNS`, ending in `}` or not), green before and after the conversion.

The class sites inside other families' arms are theirs too: 3c2 (the folded typed restore's `return __rtcs_X.des(v);`),
3e3 (the typed parse class prologue), 3e2 (the union key check that calls the lookup), 3f (unknown keys' scriptc
class arm, which wraps a child in `__rtcs_X.des(…)`).

### Stage C model: the JSON composites

How a composite renders today:

- Composites are not walker families. They walk no type and have no `Emitter`, no `FamilyOptions`, no `RTCode`. Each
  composite entry (one per type id and composite tag: `jeCL jeMU jeCO`, `jdCL jdMU jdCO`, `jpCL jpCLS jpCLU jpMU jpMUS
  jpMUU jpCO jpCOU`) is a short function that calls the already rendered primitive entries (`prepareForJsonClone`,
  `restoreFromJsonClone`, `compactForJson`, parse, …) through `utl.getRT(key).fn` and wraps them in
  `JSON.stringify` / `JSON.parse`.
- They render after every walker family (`CollectJsonCompositeEntries`, called last by the resolver's dispatch). They
  read the primitives only through the finished entry graph: `IsNoop` (elide a noop primitive), `Throw` (a root whose
  primitive always throws), and the entry keys. Never a primitive's code or `RTCode`.
- `collectJsonCompositeEntry` decides the entry's shape, then returns early on paths that build no body: the cfn
  override redirect (`buildRedirectEntry`, shared with every walker family), the native JSON noop (no live primitive,
  no `[v]` envelope, no guard), and a disk cache hit (`tryReadCachedCompositeEntry`, cached tuple text).
- Otherwise `jsonCompositeBody` builds two things:
  - the context lines, a `[]string` joined with `;\n`: one `const <name> = utl.getRT<…>('<key>')!.fn` per primitive
    used, and for the circular guard `const fc = utl.getPureFn(…)` plus `const cyP = <skeleton>`;
  - the inner function text, from small local helpers that each paste another one's string:
    - `wrap(name, op, expr)`: `name(expr)` when the primitive is live (and registers its lookup line), else `expr`;
    - `arrayWrap(expr)`: `[expr]` for an undefined / void root encoder, else `expr`;
    - `looseRead`: `try{return <wrap(JSON.parse(s))>;}catch(e){throw utl.atPath(e,'$');}`, or `return JSON.parse(s);`;
    - `typedParseBody`: `let w;try{w = JSON.parse(s);}catch(e){…}return <typedVar>(w);`, or `looseRead`;
    - the encoder body `return JSON.stringify(<arrayWrap(wrap(…, "v"))>);`, with the guard
      `const cyR=fc(v,cyP);if(cyR)throw utl.circularError(cyR);` in front when armed;
    - the declaration `function <entryKey>(<param>)<result>{<body>}`, one per op (encoder, decoder, jsonParse).
  - TypeScript-only text is `tsAnnIf` spans (tsMark), kept in the same string.
- Then `WrapClosure` puts the context lines and the inner function into the factory, `fnSlots` splits the JS `code`
  string from the typed `createRTFn`, the args go into the entry, and a plain entry is written to the disk cache.

Re-check: render one entry per tag with `collectJsonCompositeEntry` (as `compositeBodyFor` in the composite tests
does) and print `ArgsText()`.

Side effects run while the body is built: `wrap` and `typedParseBody` append lookup lines to the context list as they
run, so the context order is the order the body helpers are called: the primitive lookup first, then the guard lines
(the encoder builds its return statement before it appends `fc` and `cyP`). Measured output of an armed clone
encoder: `const pjsFn = …;\nconst fc = …;\nconst cyP = {…};function ZLjB_node(v){const cyR=fc(v,cyP);…return
JSON.stringify(pjsFn(v));}`. The node version keeps that order: every helper still runs, and registers, at build time.

Facts checked (main at 439e8e9):

- `jsonCompositeBody` is called only by `collectJsonCompositeEntry`. Its result never leaves the function as anything
  but text (the factory, the args, the cache entry). Re-check: search the package for its callers.
- No text read on generated code in the composites: no `HasSuffix`, `Contains` or trim on a body or a child. The one
  `strings` search is on a type: the lookup type from `keyLookupTypeOf` is cut at its last ` => ` to swap the result
  for `never` (a throwing root) or `undefined` (a void root). That is type text, phase C's (Out of scope).
- About ten string glue sites in one function: the six helpers above, the three declarations, the guard prefix.
- `collectJsonCompositeEntry` is called directly by about ten Go tests in the package (composite, noop, root wrap,
  typed lookups, tsmark, pure fn fetch tests); `CollectJsonCompositeEntries` only by the resolver (another package,
  no tree hooks). Every package test that renders a composite will run the tree check once the hook is called.
- The run-types suites cover every composite op and strategy, the armed guard
  (`createJsonEncoderFn<Node>(undefined, {rejectCircularRefs: true})` in the format-serialization circular suite)
  and, through the `scriptc` corpus run, the `JSON.stringify` cast (`CastsStringify`). Re-check:
  `pnpm miondevx core output-compare --list`, and search the run-types tests for `rejectCircularRefs`.
- The composite calls `placeholderRefs`, `keyLookupTypeOf`, `familyWireTypeRef`, `innerArgType`, `innerResult`,
  `signatureFor`, `closureTypesFor`, `tsAnnIf`, `pureFnFetch`, `quoteJS`, `WrapClosure`, `fnSlots`, `holeifyArgs` and
  the circular skeleton's literal. All return type text or leaf text, and no walk of another family glues them as a
  child, so none converts here. If a sibling gives one a node form first, the composite keeps calling the string
  wrapper. This part adds no shared helper for composites (its helpers are locals of `jsonCompositeBody`).

### The tree check hook

The tree check (test only, `TestMain` of the package) sets a first-print hook (after 3h, exported from the node
package) and a compiled tree hook that checks each root after its print: each print prints exactly the children it
lists, a re-run equals the kept print, no node prints `""`. The lifetime watch rides the same hook and uses weak
pointers to prove no node is reachable after the print. The compiled tree hook takes a `*Walker` today but reads only
its function name (`w.FnName`), for messages and for the lifetime watch's key. Re-check: the body of the tree check
function and of the watch. Composites have no walker (and a class handler module body would not either).

## Blockers

- **The tree check needs a walker** (stage C). Solution (C9): the compiled tree hook takes the function key (a
  string) instead of the walker; the walker's print passes its function name, the composite passes its entry key.
  The tree check and the lifetime watch key on that string; the hook's unit tests pass a name instead of a
  hand-built walker. Nothing else in the walker changes. Rejected: building a throwaway `Walker{FnName: …}` in
  production code just to call a test hook; a second hook for trees without a walker (two hooks for one job).
- **The statement join reads text** (stage A). Its `;` after each non-last part depends on that part's last byte.
  Solution: 3a's node form (C3), which skips empty parts without printing, lists each kept part as a child, prints
  each part but the last at build time (kept) to read its last byte, writes `;` as builder text, and returns one kept
  part as is (no wrapper node), none as empty. This part calls it from the object and tuple arms. Rejected (by 3a and
  here): keeping text for the two join sites (the family would not be on nodes, part 4 could not delete `Code`);
  deciding the `;` inside the print function (breaks "print only joins", and the tree check cannot see it); a second
  copy of the `;` rule (could drift). If 3a's form is missing or differs when this part is built, stop: it is 3a's
  to fix, not a second copy here.
- **The tripwire fake inherits node mode** (stage A). `lyingNoopEmitter` embeds the format transform emitter, so it
  becomes a node-mode walker whose visitor returns `Code`. That still works (the walker reads it through `AsNode`),
  but breaks "a converted family returns `Node`" and leaves a `Code` literal for part 4. Solution: the fake returns a
  text node.
- **Tests read `.Code`** (stage A). The callable-interface test checks the property arm with `.Code != ""`. Solution:
  it checks `IsEmpty()` and the code type; nothing in this family's code or tests reads `Code` after this part.
- **Silent wrong output: a `.Code` read on a node result reads `""`.** Package-wide, unconverted helpers still read
  `childRT.Code` directly; handed a node they read `""` ("adds nothing"), and that slot drops out with no error.
  Checked per stage:
  - format transform: its children are compiled only by its own arms, every one of its 13 reads moves to the reader
    methods, and no helper of another family receives one of its results (the leaf helpers it calls take and return
    strings, never an `RTCode`). The walker already reads through the methods (part 2). Re-check: every call that
    passes an `RTCode` out of the emitter file, and every function reached from it that takes one;
  - `csr` / `jsonSchema`: root only, no reader outside the walker;
  - composites: the node results are built and read only inside `jsonCompositeBody` and
    `collectJsonCompositeEntry`; every read goes through `Src()`, `IsEmpty()`, `AsNode()` (via the builder). The
    composite file has no `.Code` today (it has no `RTCode` yet), so any that appears is new.
  Proof: the format transform pin test and the comparison tool.
- **Corpus gaps** (stage A). The comparison tool may not reach every format transform arm (Context). Solution: a Go
  pin test of this family's output over a dump that reaches every arm, written and passing on main first, left
  unedited through the conversion (Tests).
- **Context order** (stage C). Lookup lines are appended while the composite body helpers run. Solution: each helper
  still runs at build time and returns a node; the print functions only join. A helper that moved its `resolve` call
  into a print function would append after `WrapClosure` joined the context and drop the line. The comparison tool and
  the existing composite tests catch any reorder.
- **Pass-through helpers** (stage C). `wrap` with a noop primitive and `arrayWrap` with no envelope return their
  input unchanged. Solution: they return the child `RTCode` as is, no extra node, so the tree has no node that only
  re-prints its single child.
- **Where the composite tree lives and dies.** The inner function node is a local of `collectJsonCompositeEntry`.
  Solution: printed once, right before `WrapClosure`; the compiled tree hook is called on it right after with the
  entry key; only the text moves on (factory, args, cache). No struct, map or package variable holds a node. The
  lifetime test proves it.
- **The composite's early-return paths.** Redirect, native noop and cache hit build no body. Solution: unchanged, no
  node; the tree and lifetime checks see no tree there.
- **Order with the JSON families.** Composites read the primitives only through the finished entry graph (`IsNoop`,
  `Throw`, keys), never their `RTCode` or code. So stage C needs no order against 3b, 3c1, 3c2, 3d or 3e1 to 3e3.
  Re-check: every use of `rendered` in the composite file reads an entry field, never `Args` or code.
- **`typefunctions` changes almost daily.** Keep the PR short, rebase often, run the comparison tool on the final
  rebased tip.

None other found. Checked: no marker API change (no paired `getRunTypeId` tests); no disk cache format change (the
cache stores text); the visitor rule is already met (format transform's `EmitVisitor` is one switch, every kind listed,
`panic("unreachable")` after; no kind walk is added or changed; `csr`, `jsonSchema` and composites have none); no
typed-wire frame, dependency path wrapper, context function hoist or circular guard is reached by the three walker
families; no cross-family reader of their emit functions; no `RTCode` stored in a struct; the format noop predicate
reads types and the leaf string only; no docs page; no speed concern (part 2 measured the node cost; these families
and composites are a small share of render, and composite render time is in no budget).

## Design

### End state

**Tree hook.** The compiled tree hook takes `(fnKey string, root)`. The walker's print calls it with its function
name, the composite with its entry key; the tree check and the lifetime watch key on that string.

**Format transform** (`returnsNodes` on; the walker's node mode, root wrap, dependency call text node and
print-then-drop in `Compile` are part 2's and need no change). Every arm returns a node or empty:

- the transforming string leaf: a text node of today's text (`v = (<expr>) as <brand>`, with the `tsMark` spans as
  today); otherwise empty;
- property: empty when the child is empty or callable; the optional presence test wraps the child
  (`if (<test>) {` child `}`); a required property passes its child's code through unchanged;
- array and rest tuple member: the loop local is allocated and the child accessor set before the child is compiled,
  as today; the loop text wraps the child; empty when the child is empty;
- fixed tuple member: the same with its positional accessor and the `!== undefined` wrap when optional;
- object and user class: each surviving member is the child code, or the no-setter guard wrapped around it; the
  members are glued with 3a's node statement join; empty when none survive;
- tuple: the members glued with the node statement join;
- every "is it empty" test is `IsEmpty()`; an empty result is `RTCode{Type: CodeS}`, never a `Code` literal.

Leaf helpers stay strings: the transformer expression, accessors, presence tests, the indexed element with its `!`
span, the tuple index and rest end; leaf text inside a node, as part 2 kept validate's. The leaf expression helper
gets a name without "node" (`formatTransformExpr`, say), in its own commit (AST rename), since "node" now means a code
node in this package; comments naming it follow. `Finalize` keeps its `return v` text check on the printed body
(part 5a's).

```go
// object arm, after: which members survive and every guard are decided now; the print only joins
var members []RTCode
for _, child := range objectMembers(rt) {
	// same skips as today …
	childRT := ctx.CompileChild(child, CodeS)
	switch {
	case childRT.IsEmpty():
	case hasNoSetter(resolved):
		members = append(members, wrapped("if ("+propertyIsEnumerableGuard(v, resolved.Name)+") {", childRT, "}", CodeS))
	default:
		members = append(members, childRT)
	}
}
return <3a's node statement join>(members...) // empty when none survive
```

**`classSerializerReg` and `jsonSchema`**: both set `returnsNodes`; their literals become plain text nodes with the
same code type. Nothing else changes.

**JSON composites.** `jsonCompositeBody` returns its context lines as today's text and the inner function as an
`RTCode` holding a node (`Node` set, `Code` empty). Each local helper returns an `RTCode` node built with
`codeBuilder` / `wrapped`, listing the `RTCode` it embeds:

- `wrap`: `name(` + the expression child + `)` when live, after registering its lookup line; the child unchanged
  when not;
- `arrayWrap`: `[` + child + `]` when the root is wrapped, else the child unchanged;
- `looseRead`: the `try{return ` … `;}catch(e){throw utl.atPath(e,'$');}` text around the `wrap` node, or a text node
  `return JSON.parse(s);` for a noop primitive;
- `typedParseBody`: one text node (its pieces are all finished names and type spans), or the `looseRead` node;
- the encoder return statement: `return ` + stringify text + the `arrayWrap` node + `);`;
- the armed guard: the guard text before the return statement node (one builder, the statement as its child);
- the declaration: `function <key>(<param>)<result>{` + body node + `}`.

The leaves are text nodes: `v`, `JSON.parse(s)`, and each finished statement made only of names. The code type each
builder is given says what the text is (`CodeE` for expressions, `CodeS` / `CodeRB` for the bodies and the
declaration); nothing reads it, and it costs nothing to keep honest. `collectJsonCompositeEntry` prints the inner
function once (`Src()`), calls the compiled tree hook with its entry key and the root, then passes the text to
`WrapClosure` exactly as today; from there everything is text. `tsAnnIf` spans, the stringify cast and the lookup
types stay text inside the nodes, as in validate.

```go
// encoder, after: lookups registered now, the print only joins
call := wrap("pjsFn", "prepareForJsonClone", RTCode{Node: textNode("v"), Type: CodeE}) // registers its lookup now
var ret codeBuilder
ret.text("return ", stringify)
ret.code(arrayWrap(call))
ret.text(");")
body := ret.done(CodeRB)
```

### Stages (commits; each leaves the tree green and the output unchanged)

0. Check this spec against main: 3h's node package and lifetime table, 3a's node join forms, the counts above. Correct
   the spec in its own commit if it drifted.
1. **Tree hook takes a function key** (C9): walker call site and tree check unit tests updated. No output change.
2. **Stage A, format transform** (old 3g):
   1. the Go pin test of this family's output, passing on main as is;
   2. the conversion: every arm returns nodes on 3a's join, the option on, the tripwire fake returns a text node,
      the callable-interface test reads `IsEmpty()`, the lifetime table gains a format transform row. Pin test
      unchanged and green;
   3. the leaf helper rename (and the parse todo's pointer to it).
3. **Stage B, `classSerializerReg` and `jsonSchema`** (old 3i): both switch, lifetime rows added (one commit).
4. **Stage C, JSON composites** (old 3j): the body builds nodes, `collectJsonCompositeEntry` prints and hands the
   root to the hook (every existing composite test now runs the tree check); then the composite tree and lifetime
   tests.
5. The simplify-comments pass on every touched source file, own commit.
6. After the final rebase: the full comparison tool run, `SAME`; its summary goes in the PR description.

## Tests

- **Format transform pin test, before the conversion** (Go, `typefunctions`): renders the family through `Collect`
  over one dump that reaches every arm: a formatted string at the root, an object with a required and an optional
  formatted property, an object member with no setter, a user class with a no-setter member (skipped), an array of
  objects (nested loop locals `i0`, `i1`), a tuple with an optional fixed member and a rest member, a named child (a
  dependency call), an override child, a union and a Map holding formatted strings (identity), a callable property
  (skipped), and a type with no transform (the noop short form). Emit modes `both` and `ts` (the `ts` run keeps the
  `as T_x` casts and `!` spans). Expected text inline, captured on main. Passes before and after the conversion with
  no edit: the byte proof for arms the suites may miss.
- **Tree check, walker families**: already wired; it now runs on every format transform, `csr` and `jsonSchema`
  `Compile` in the package tests (the pin test and the typed lookup tests reach every format transform arm). Seen
  failing once on purpose: drop a child from the object arm's member list (glue its text instead), watch it fail,
  restore. 3a's "no frame result is lost" check: add the format transform family to its set if it holds (check
  while building whether the callable property drops a compiled non-empty child); else say in the PR which drop
  keeps it out.
- **Tree hook unit tests**: pass a name instead of a walker; they still fail on each broken tree shape.
- **Composite tree test** (Go, a new composite tree test file, so siblings adding rows to the shared lifetime table
  do not conflict): one table over every composite tag, in emit modes `both` and `ts`, with these shapes: plain
  object root; a noop primitive under the undefined root encoder (wrap passes through: `JSON.stringify([v])`); an
  undefined root encoder (`[v]` envelope); a void root decoder (`=> undefined` lookup); an always-throwing root (`never` result); the
  armed guard (`rejectCircular`); an option variant; the scriptc profile with the stringify cast; a spread tuple root
  under the untyped-spread capability (no wire). Each renders through `collectJsonCompositeEntry` and asserts the
  entry is not the native noop, so the hook really ran on a tree. Seen failing on purpose: drop one child from a
  helper's builder (glue its text instead), watch the tree check fail, restore.
- **Lifetime**:
  - 3h's table gains rows: format transform over the pin test's dump through `Collect`, graph kept alive, a minimum
    depth set from the first run (never 0); `classSerializerReg` and `jsonSchema`, minimum depth 0 (one text node;
    `expectFreed` fails when it watched no tree).
  - Composites (same composite file; the table's rows render walker families through `Collect`, composites render
    through `CollectJsonCompositeEntries`): demand sites for every tag, plain and armed, the returned graph kept alive
    past the check (`runtime.KeepAlive`), then the existing `startLifetimeWatch` / `expectFreed`. Minimum depth: 4 (the
    armed encoder), set from the first run. If 3h's
    table takes a custom render function per row, use a row instead. Seen failing on purpose: keep the root in a
    package variable, watch it fail, restore.
- **Existing tests unchanged in what they assert**: the typed lookup tests, the format noop predicate table, the
  tripwire test, kind rows, user strings, non-data agreement; the resolver's `csr` name card and class registration
  tests, the JSON Schema document tests; the composite tests (they assert on `ArgsText()`, which does not move); the
  run-types class, schema, format transform and JSON suites.
- Every `typefunctions` and resolver Go test passes; `pnpm test` on a bootstrapped host passes; `pnpm run lint`.
- **The part 1 comparison tool** (`pnpm miondevx core output-compare`, full run, not `--quick`) after the final
  rebase: `SAME`, every emit mode and target, scriptc included, cold and warm (the warm pass reads composites back
  from the disk cache the cold pass wrote). A partial run does not count.
- Run the add-diagnostic checklist before editing `typefunctions/` (emit arms change shape, not behavior).
- No marker API change, so no paired `getRunTypeId` tests. No speed measurement (part 2 measured the node cost).

## Docs

None: generated output and every user-facing behavior stay the same.

## Fuzzing

None new: output is byte-identical; the comparison tool and the pin test are the oracle. The existing
`transformIdempotence` fuzz, the generated-code oracle (`GC-GUARD`) and fuzz lanes run unchanged.

## Out of scope

- The other families: 3a, 3b, 3c1, 3c2, 3d, 3e1 to 3e3, 3f, 3h, one part each. Their calls to the string
  `joinStatements` wrapper stay until their own part.
- The class serializer wrappers: 3b, 3c1, 3e1 per the table above. The class sites inside other families' arms: 3c2,
  3e2, 3e3, 3f.
- The factory level (C7): `WrapClosure`, `fnSlots`, the cfn override redirect (`buildRedirectEntry`), the typed
  delegate, the always-throw factory, `EmitDependencyCall`'s leaf string: text through phase A; part 4 says so.
  Context lines as nodes: parts 5b and 5c.
- The composite disk cache (`tryReadCachedCompositeEntry`) holding anything but text: never, by design.
- Deleting `RTCode.Code`, the reader fallbacks, `returnsNodes`, the walker's text mode and the string wrappers
  (`joinStatements` among them): part 4.
- Replacing the build-time text reads kept here (the statement join's `;` check, `Finalize`'s `return v` check, the
  root wrap's `missingFullStop`) with node fields: part 5a.
- The type module names found by scanning the composite's args (`TypeRefsIn` in `addTypeModules`), and the `__rtcs_`
  / `D_` name scans (`ClassHandlerRefsIn`, `ClassDataRefsIn`): part 5c.
- Formats declaring their error keys: part 5d (format transform emits no error keys).
- Types on nodes: format transform's `as T_x` casts and `!` on indexed elements, part 7h; the `h/` module's typed
  form, part 7j; the composite's `" => "` cut on lookup type text and its `tsAnnIf` spans, part 7k; `tsMark` and the
  text tools go in part 8.
- Format transforms inside `parse`: the separate todo above, not part of this umbrella.

## Limits

- The kept prints of these trees add memory per render, as measured for validate in part 2; this part does not
  shrink them.
- The `;` decision still reads a child's printed text until part 5a.
- `csr` and `jsonSchema` are one text node deep: the tree check and lifetime test gain coverage of the switch, not of
  glue.
- The composite tree covers freshly rendered composites only. A disk cache hit, the native JSON noop and the override
  redirect carry text and no tree, so a later pass that walks the tree (phase B) sees nothing there and must read
  those facts elsewhere (for example the type names 5c stores in the cache).
- The resolver package's tests render composites without the tree hooks, so the tree check runs only on this
  package's composite tests; the composite tree table is what makes that coverage complete.

## Done when

- The compiled tree hook takes a function key; the walker and the composite both call it.
- The format transform family returns nodes from every arm on 3a's node statement join, its `returnsNodes` option is
  on, and no code or test of this family reads or writes `RTCode.Code`. Its leaf expression helper no longer says
  "node" in its name.
- `classSerializerReg` and `jsonSchema` have the option on and return nodes.
- Every composite inner function is built as a node tree: each helper that embeds another's code lists it as a
  child, the lookups are registered at build time in today's order, and the root is printed once before
  `WrapClosure`.
- The format transform pin test was green on main and stays green, unedited; the tree check runs on every converted
  `Compile` and on the composite table, and was seen failing on a broken child list (format transform and
  composite); the lifetime table has rows for the three walker families, the composite lifetime test passes, and
  both were seen failing with a node kept.
- All Go and JS tests pass on a bootstrapped host; the comparison tool, full run after the final rebase, shows no byte
  changed in every emit mode and target, its summary in the PR description.
- The umbrella's 3g line (format transform, `classSerializerReg` + `jsonSchema`, JSON composite) is ticked
  `done (#PR)`; this todo moves to `docs/done/feature-generated-code-ast/` with `final-size`.
- The simplify-comments pass ran on every touched source file, committed on its own (no page is touched, so no
  simplify-docs pass).
