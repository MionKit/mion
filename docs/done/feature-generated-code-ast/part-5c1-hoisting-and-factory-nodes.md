---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-21
---

# Generated code as nodes, part 5c1: hoisted lines, their uses and the factory as one node tree

## Size

`complex` in the header (the largest one-PR size), but past it by the balance rule (O1): about three PRs of work, two
`complex` and one `medium`, kept as one PR by the owner's choice (C37). One area (`cachegen/typefunctions`, its
`formats` subpackage, one recorder in the resolver), but it:

- adds two node kinds every later part builds on (declaration, reference), changes how every hoisted line is
  registered (about 27 sites), turns hoisted function bodies into child nodes, and changes the format interface (42
  format methods return nodes);
- changes how about 100 sites spell a hoisted name (dependency calls in 12 families and the `EmitDependencyCall`
  interface, about 33 error-call sites, regexes, key sets, class serializer slots, ctx fn calls, the circular guard),
  adds the first walk over node kinds (a visitor with its coverage test) and replaces the liveness rule every
  factory's prologue goes through;
- adds one helper (the factory builder), changes what `Compile` hands back, moves the tree check and the lifetime
  rule from "one `Compile`" to "one entry render", and moves four factory builders onto nodes.

No new flag, no cache or wire change. It can stay one PR because the three groups of stages edit the same walker,
emitter and node files in a fixed order, and every stage commit is green with the same output, so the PR reads group
by group. Output stays byte for byte the same, except a dead line a user string happened to spell (C20).

Final: `complex`, past it as planned. What shipped differently is in Result, at the end.

## Status

Part 5c1 of the `feature-generated-code-ast` umbrella, phase B. The coordinator added the format interface and the
factory level to it (C19); the owner made it one PR (C37). Its stages fall in three groups, built in this order:

- **Declarations and formats (stages 2 to 5):** the declaration and reference node kinds; every hoisted line is a
  declaration node with its names given, its value a node (hoisted function bodies become child nodes); the format
  interface returns nodes and formats name their hoisted lines through reference nodes; `declaredNames` goes.
  Liveness stays the text scan (`liveIn`) through these stages, reading names from the declaration.
- **References and liveness (stages 6 to 12):** every use of a hoisted name in `typefunctions` is a reference node
  (dependency lookups, pure fn aliases, regexes, unknown-key sets, class serializer slots, ctx fn calls, the circular
  guard), `EmitDependencyCall`'s leaf included; liveness is a walk over the tree; `liveIn` and the spelling check
  behind it go. Starts with C13's check (an oracle test comparing tree liveness with today's text liveness on every
  Go fixture, kept only while in review), which also lists any paste still hiding a reference.
- **The factory level (stages 13 to 16):** `WrapClosure`'s hoisted lines and body assembly, the cfn override
  redirect, the typed delegate, and the hoisted lines outside the walker registry (JSON composite, typed delegate,
  redirect, C29). The always-throw factory closes as "nothing to convert" (the runtime builds it, C29). 5c2 takes the
  signatures.

Phase B order (C37): 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e. Waits for part 4 and 5a1. Must not run beside
5a1, any 5b1 piece, 5b2, 5a2, 5c2 (same walker, emitter, node and factory files), 5d (it edits the `formats` package:
the format error keys and pure fn types part, C18), nor any part 3 or part 4 still open. 5f and part 10 share no file
with it.

Planned on main at 8de3fb8 (declarations and formats) and at b13343d (references, liveness, factory). Parts 3, 4 and
5a1 change the form of every site below (strings become nodes) but not the names they spell; every count and fact is
re-checked in stage 1 against the state the earlier parts leave.

## Problem

Three things phase B needs as nodes are still text.

**Hoisted lines are strings.** Every line hoisted into a factory's prologue (`const re0 = new RegExp(…)`,
`const val_X = utl.getRT('val_X')!`, `const ctxFn0 = function(v){…}`, `let cs_x, cs_x_ep = -1`) is a string in the
walker's ordered context items. Two facts are then read back from text:

- **Which names a line declares:** `declaredNames` parses `const ` / `let `, splits on `,`, stops at ` `, `=`, `:`
  or the tsMark byte.
- **Which lines the body reaches:** `liveIn` keeps a line when its name is spelled in the body or in a kept line.

And a hoisted function's body is pasted in: the ctx fn hoist (`createFnInContext`) and validate's `propertyNames`
helper print the compiled child and glue its text into the declaration string, so a walk over nodes cannot reach
into hoisted code. Format checks are strings too (only the three structural formats got node forms in 3h), so
everything a format hoists or names is opaque text.

```text
string & {pattern: 'a+'} validate, today:
prologue item  "const reFmt0 = new RegExp(\"a+\", \"\")"      (string; names read back by declaredNames)
body           "return typeof v === 'string' && reFmt0.test(v)"  (format check pasted as text)
```

**Every use of a hoisted name is a string glued into a text piece:**

```text
registerRTLookup("val_x")          declaration  const val_x = utl.getRT('val_x')
dependency call                    text leaf    "val_x.fn(v.a)"          <- names val_x as plain text
```

So which lines a factory keeps is decided by `liveIn`: it scans the printed body for each declared name
(`spellsIdentifier`) and keeps a line whose name is spelled, then repeats over the kept lines. That is a text search
on generated code (the owner's rule forbids it), and it is loose: a dead line (a speculative unknown-keys set the
child never read, a lookup registered by a probe that was dropped) is kept when a user string or property name
happens to spell its name.

**The factory is pasted text.** Every rendered type function is a factory around an inner function:

```js
function g_val_abc(utl){const re0 = new RegExp("a+", "");
const val_x = utl.getRT('val_x');function val_abc(v){return typeof v === 'string' && re0.test(v);}return val_abc}
```

The body, the hoisted lines and the inner function are printed to text inside one `Compile`, and everything after
(`WrapClosure`, the always-text builders outside the walker) glues strings. Four builders write a whole factory by
hand and never had a tree:

- the walker entry: `Compile` prints `function <name>(<args>)<result>{<guard><body>}` with `Sprintf`, then
  `WrapClosure` glues `<context lines>;<inner fn>return <name><cast>` into `function g_<key>(utl…)…{…}`;
- the typed delegate: one hand-written lookup line `const tf = utl.getRT<…>('<key>')!.fn`, a body calling `tf(w)`,
  then `WrapClosure`;
- the cfn override redirect: `const f = utl.usePureFn('<cfn>');return (v) => f(v)<cast>`, wrapped by hand, without
  `WrapClosure`;
- the JSON composite: its own context line list (`const pjsFn = utl.getRT…`, the guard's `fc` and `cyP`) joined with
  `;\n`, the inner function tree (3g) printed once, then `WrapClosure`.

So a pass over the tree stops at the inner function's body: the names those builders hoist and use are invisible,
and the factory that is finally printed is pasted text.

Later parts need the opposite. 5b1a builds ctx fns as declarations with parameters and their calls as nodes that
point at the declaration. 5c2 needs "an entry's whole factory is one tree when it is printed, and nothing printed in
it is pasted text" to collect type module names with one walk, extending this part's walk. The 5b1 pieces and 5b2
build ctx fn calls and parameters on the same tree.

After this part, printed text unchanged:

- the `reFmt0` item is a declaration node (keyword `const`, names `[reFmt0]`, value a text node); the format check is
  a node whose `reFmt0` is a reference node pointing at that declaration;
- the dependency call is a node `<reference to val_x>.fn(v.a)`; the factory keeps exactly the declarations the tree
  reaches through references, from the body or from another kept declaration;
- every factory (walker entry, typed delegate, override redirect, JSON composite) is one node tree printed at one
  print point.

## Context

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`. Counts are calls outside tests; re-check with find
references.

### How hoisted lines are registered today (main at 8de3fb8)

- **The registry.** `Walker.ContextItems` is an `orderedItems`: a key list (insertion order, for deterministic
  output) and a key to string map. `EmitContext.SetContextItem(key, value)` adds a line, `HasContextItem(key)`
  dedupes it. `GetContextItem` has no caller (re-check: find references). The key is usually the declared name;
  the class serializer slot uses `csvar_<id>` for a line declaring two names.
- **About 27 registration sites** (re-check: find references of `SetContextItem` and of the registry's `set`):
  - helpers in `emitter.go`: the RT lookup (`registerRTLookup`), the pure fn alias (`UsePureFn`);
  - the ctx fn hoist (`createFnInContext` in `walker.go`), the circular guard skeleton (`cyP`);
  - regexes: validate (3), parse (2), validation errors, `kinds.go`, the parse union group, bigint wire;
  - unknown keys: the key list, sibling named-key set, sibling pattern regexes and predicate;
  - message constants: JSON union encode, JSON tuple decode; the tuple pop helper (prepare clone);
  - two-name `let` slots: class serializer, flat union layout;
  - validate's `propertyNames` helper (a function whose body pastes the compiled key check);
  - formats: `formats.HoistConst` (`formats/emit.go`) and the string pattern test (`formats/string/pattern.go`).
  Every value starts `const <name> = ` or `let <a>, <b> = `, so no nameless line exists (re-check on the merged
  main). `liveIn` keeps a nameless line always; that branch has no producer.
- **Speculative lines.** Some lines are registered before anyone knows a use will follow (the unknown-keys sibling
  set and pattern predicate, published by the parent for children that may not read them) or inside code that is
  later dropped (probes, inline attempts). `liveIn` is what drops them; that job stays until the liveness switch
  (stage 11).
- **Hoisted function bodies.** The ctx fn hoist takes a body string: `wrapAsCtxFn` prints its child, trims it and
  passes the text; the prepare clone family passes printed children or builder text in five places; the parse
  union group passes its own text. Validate's `propertyNames` helper pastes `childRT.Src()` into its value. These
  are pastes this part removes (C13), the trim in `wrapAsCtxFn` with them (C38).
- **Formats** (`typefunctions/formats`): `Emitter` has three string methods (validate check, validation errors
  check, transform), 42 implementations. Since 3h the structural formats (array, Set, Map) also have an optional
  node form and the node type lives in its own package that `formats` imports (O2). `formats.EmitContext` exposes
  `UsePureFn` (returns the alias string), `HasContextItem`, `SetContextItem`, `NextLocalVar`. About 35 format
  sites hoist or name a hoisted line: pure fn aliases (credit card, uuid, email, ip, domain, string format,
  date and time), regexes (pattern, string format, domain), the object format's key set, regex and three helper
  functions whose bodies name the set and regex. Readers of the methods: validate, validation errors, parse,
  format transform (one each), the error key scan (`formats/errorkeys.go`, unless 5d removed it), the resolver's
  mock site check (`compiler/resolver/mock_site_checks.go`, with its own recorder context) and about 75 calls in
  13 format test files. A nil context makes a format inline (IIFE, inline `new RegExp`): direct format tests only.
- **C19:** the structural formats' string methods are the format interface, not printing wrappers; this part owns
  the format interface returning nodes. 3h left the decision "whether the format interface returns nodes outright"
  to 5c (now this part); it is decided here: yes.

### How a hoisted name is used today (main at b13343d)

Every use is "register (deduped by key), then spell the name in text".

- **RT lookups** (`registerRTLookup`, name = the child's function key, e.g. `val_x`):
  - the shared dependency call (`emitDepCall`): `<key>.fn(<args>)`, or `<FnName>(<args>)` for a self call (the inner
    function's name, not a hoisted line: stays text). Optional `<assignTo> = ` prefix for the mutate families.
  - the validation errors path wrapper (`emitPathTrackedDepCall`) glues that call into `(pth.push(…),<call>,pth.pop())`.
  - `EmitDependencyCall` (interface method, returns a string): 12 real implementations, each one `emitDepCall` call,
    plus 2 that panic (jsonSchema, classSerializerReg). One caller, the walker's dispatch, wraps it in a text node or
    hands it to the parse dep-call path wrapper (`wrapDepCallPath`, glues `try{…<call>…}catch…`).
  - 6 direct sites register a validate lookup and spell it themselves (`<hash>?.fn(v) ?? true` and friends): JSON
    prepare's member check, parse's contains check and class rebuild check, the parse union probe, the typed wire
    class check, validation errors' union check.
- **Pure fn aliases** (`UsePureFn`, returns the alias string; stage 5 makes the format context's form return a
  reference):
  - `callRTErr` (validation errors' error call, `<alias>(pth,er,'<kind>',<path>)`): 30 callers in validation errors,
    2 in unknown-key errors; `callUnknownKeyErr` (same shape, 1 caller);
  - the unknown-keys helpers: get/has unknown keys from the key list (2), the enum key count (2);
  - the circular guard's find-cycle alias (1).
- **Regexes:** validate (pattern properties key, template literal), parse (pattern properties key, template
  literal), validation errors (pattern properties key), the index key regex in `kinds.go`, the parse union group's
  template literal, the bigint wire regex (one helper, 6 callers), the unknown-keys sibling pattern regexes.
- **Unknown-key sets:** the object's key list `k_<id>` (7 uses), the sibling named-key set (`siblingNamed_<id>`, read
  by a skip helper with 3 callers), the sibling pattern predicate (`ppSkip_<id>`, a declaration whose value names the
  regexes above: a value holding references; skip helper with 2 callers).
- **Message constants and helpers:** the JSON union encode message (`fuEncErr`, 2 uses), the tuple decode message
  (`tupWireErr`, 5), the tuple trim helper (`trimTuple`, 1).
- **Class serializer slots** (`let cs_<id>, cs_<id>_ep = -1`, key `csvar_<id>`, two names): `classSerializerLookup`
  returns the name and a refresh statement naming both (5 callers); the flat union layout writes its own (1).
- **Ctx fn calls:** the hoist (`createFnInContext`) returns the call `ctxFnN(<args>)` as a string; callers:
  `wrapAsCtxFn` (the walker's tier 3, plus remove-unknown-keys), 5 in the JSON prepare clone family, 1 in the parse
  union group. The parse path pass later patches call arguments into the printed text (`addCallArg`, until 5b2).
- **validate's `propertyNames` helper** (`pnFn`): its call `pnFn(v)`.
- **The circular guard** (`emitCircularGuard`, armed walkers only): registers the find-cycle alias and `cyP` (the
  skeleton literal), then `EmitCircularGuard(alias, key) string` (3 real implementations: validate, validation
  errors, parse; 10 panic) builds the guard text, which is prepended to the finished body text after `Finalize` and
  the parse path pass.
- **Dedupe and "did the parent publish it":** most sites test `HasContextItem(key)` before registering; the sibling
  skip helpers test it to learn whether the parent published a set they may read, and register nothing. Stage 3 keeps
  `has(key)` and makes registering return the declaration, but a site that finds the key already registered, or only
  reads it, needs the existing declaration: a "declaration by key" lookup (stage 7 adds it if stage 3 did not).
- **Factory-level lines** (the JSON composite's lookups, `fc` and `cyP`, the typed delegate's `tf`, the override
  redirect's `f`) sit outside the walker registry; they and their uses are converted with the factory (stages 15, 16;
  C29). Type module names (`T_<id>`, `__rtcs_<id>`, `ClassHandlerRef`) are 5c2's.

### `Compile`, liveness and the parse path pass today

- **`Walker.Compile`** (`walker.go`): compiles the root, prints the result tree into `Walker.Code` and drops it
  (part 2's lifetime rule; the compiled tree hook sees the root first), runs `Finalize` on the text, the parse path
  pass (rewrites `Walker.Code` and every item string in place, adds params and call args to ctx fns; reads every
  item, kept or not, as binding sources), the circular guard (registers `cyP` and the find-cycle alias, prepends its
  text), then returns the inner function declaration as text: `function <FnName>(<argsList>)<innerResultAnn>{<Code>}`.
  It also returns the shape noop and unsupported verdicts. Later `module.go` calls `ContextLines()` and hands it to
  `WrapClosure` as a string (C7).
- **Liveness.** `ContextLines()` (called by the render after `Compile`) runs `liveIn` over the final body text: a
  line is kept when one of its names is spelled in the body or in a kept line, to a fixpoint; kept lines in insertion
  order, joined by `;\n`.
- **Finalize cannot hide a reference.** Every `Finalize` keeps the body or replaces a body that is empty, `true`,
  `return true` or `return v` with a constant (`return true`, `return v`, `return er`). None of those spells a hoisted
  name. So the references of the tree before `Finalize` are exactly the names the final text spells through code.
  Re-check on 5a1's `Finalize`.
- **The parse path pass** (`resolveParsePaths`, until 5b2) prints-and-rewrites: it reads the body and every context
  item as text, replaces `\x00path:` placeholders with path expressions, and adds walker locals (loop counters,
  for-in keys) as ctx fn parameters and call arguments (`addParam`, `addCallArg`), never a hoisted name, so it cannot
  change which lines are reached. Re-check: the ids it adds come from the dynamic pieces of a path (`identifiersIn` on
  index expressions). Only emitters that write a placeholder change anything: parse (`parse.go`, `parse_union.go`,
  `parse_union_group.go`, `union_flat.go`) and the typed input walk (`typed_wire.go`, `typed_wire_compact.go`,
  `typed_wire_union.go`). Re-check: find references of `pathPlaceholder`.
- **Readers of `liveIn` outside production:** 5 calls in 4 parse test files; the walker test of dropped lines (stage
  3 rewrites it on declarations). `spellsIdentifier` has other callers (5a2's Map dead-binding checks, 5c2's
  `TypeRefsIn`) and stays; only `liveIn`'s use goes.
- Speed (part 2): `liveIn` is 1.38% of the render benchmark.

### Pastes that could hide a reference (C13)

A child printed at build time and glued as text hides its references from a tree walk. The tree check has the same
blind spot ("printed-by comes from first prints"). Known on main, and who removes each:

- validate's `propertyNames` helper pastes its key check into the declaration, and the ctx fn hoist takes printed
  bodies: stage 4 lists them as children.
- validation errors' literal and template literal arms paste validate's check (the template literal check names its
  regex): 3a lists it as a child.
- `wrapAsCtxFn` trims the printed child: stage 4 lists the child and the trim goes (C38).
- The JSON inline leaf validate check pastes a printed check, but its gate excludes every kind that hoists (formats,
  template literals, contains, pattern properties, property names): no reference can sit in it.
- Anything else is found by the oracle (stage 6) and listed as a child in stage 10.

### How the factory is built today (main at b13343d)

- **`renderEntryWithDeps`** (`module.go`): after `Compile`, an unsupported walk becomes the always-throw tuple, a
  noop becomes the short tuple; otherwise `WrapClosure(factoryName, FnName, innerFn, walker.ContextLines(),
  walker.ClosureTypes())` (`printclosure.go`) returns the factory declaration and its body text, `fnSlots` turns them
  into the `code` slot (JS text of the body) and the `createRTFn` slot (TS text of the declaration, through
  `tsannotate.EmittedFunction`, part 8's), and the tuple args go to the disk cache.
- **`WrapClosure`** glues: context lines, then `;` if any, then the inner fn declaration, then `return `, the inner
  name and the return cast; the declaration is `function <factory>(utl<Utl>)<Result>{<body>}`. `ClosureTypes`
  (`Utl`, `Result`, `ReturnCast`) are `tsMark` spans of signature text: 5c2's.
- **The typed delegate** (`typed_delegate.go`, `renderTypedDelegate`): lookup line, a `try` around the one
  `v as W_<id>` conversion, `return tf(w)`, inner fn `function <name>(v: unknown): T_<id>{…}`, then `WrapClosure`
  and `fnSlots`. Never disk-cached.
- **The override redirect** (`override.go`, `buildRedirectEntry`): `const f = utl.usePureFn('<cfn>' as PureFnId);`
  then `return (<params>) => f(<args>)<cast>`, the declaration glued by hand with `closureTypes`. Called by the walker
  families' dispatch and by the composite. Never disk-cached.
- **The JSON composite** (`json_composite.go`): `jsonCompositeBody` returns its context lines (a `[]string` joined with
  `;\n`, appended in call order while its helpers run) and the inner fn; 3g turns the inner fn into a node tree but
  prints it once right before `WrapClosure` and calls the compiled tree hook there. Early returns (redirect, native
  noop, disk hit) build no body.
- **The always-throw "factory" is not built in Go.** `alwaysThrowArgs` (`module.go`) writes `undefined` in the
  `code` and `createRTFn` slots and the complete message as the last slot; the runtime builds the throwing factory
  from the message (`utl.alwaysThrowFactory` in `packages/core`'s run-types adapter). Re-check: read
  `alwaysThrowArgs` and search the JS packages for `alwaysThrowFactory`. So C19's "always-throw factory to nodes" has
  no generated code to convert: the message is a quoted user-facing string in a tuple slot, like the type name slot.
- **Factory-shaped text elsewhere:** only these four builders write `function g_…` or an inner fn declaration
  (re-check: search the package for `"function "` glue); `entrymodules` writes the module's own `init` function,
  not a type function factory.
- **Readers of the old API outside production:** about 65 `Compile()` calls in 20 test files (and one production
  caller besides the render, the noop agreement check in `noop_types.go`, which reads only the noop verdict), about
  46 reads of `ContextLines()`, `ClosureTypes()` or `WrapClosure` in 10 test files (22 in `typed_wire_test.go`, 10 in
  `walker_test.go`). Nothing outside the package calls them. Re-check: find references.
- **The tree check** (`tree_check_test.go`) runs on each root handed to the compiled tree hook: every node printed
  non-empty, every child it prints is listed, its print re-runs to its kept text. Known blind spot (its own comment):
  "printed-by" comes from first prints, so a child first printed at build time and then glued unlisted passes.
- **The lifetime rule** (part 2, `codenode_lifetime_test.go`): no node is reachable after `Compile` while the walker
  is kept alive, nor after `Collect` while the graph is kept alive; 3g adds the composite rows.

### Todo check (main at 3bd9bcf, after part 5a1)

Checked with find references; the plan above holds. What differs or was open:

- The trim never changes a body that has code: a probe over every Go test found none (coordinator, C38).
- Non-test callers: `declaredNames` 1, `liveIn` 1, `GetContextItem` 0, `ContextLines` 1, `WrapClosure` 3, `Compile` 2,
  `EmitDependencyCall` 1, `EmitCircularGuard` 1, `HoistConst` 6, `PureFnAlias` 12.
- `Finalize` (5a1) keeps the body, or answers a constant for an empty or `true` one: no hoisted name is lost.
- Text reads removed here: validate's `propertyNames` body, the array and collection checks (4), the union format
  check, the inline leaf paste, two clone-body pastes and the trim. The "is this variable used" reads stay 5a2's.
- With hoisted bodies listed, validate, validateStrict and validateUnionKeys lose no frame, so they join the lost-frame
  check (`lostFrameFamilies`).

### Decisions that bind this part

- Phase B rule: output byte for byte the same; part 1's comparison tool after the final rebase is the proof (C10).
- C13: every build-time paste left on a path this part relies on becomes a listed child: the hoisted bodies, any
  paste the oracle finds, the factory's parts. Start with a check that no paste is left on such a path, and list any
  remaining ones here.
- C38: the `wrapAsCtxFn` trim goes here; a tree check rule (a hoisted body has no edge whitespace) replaces it.
- C15 / C25: ctx fn params are 5b1a's; this part keeps them as they are. 5b1a builds
  ctx fn declarations and calls on this part's declaration and reference nodes, with parameters from accessor values.
- C7 / C19: the factory level stayed text through phase A; this part converts `WrapClosure`'s hoisted lines and body
  assembly, `EmitDependencyCall`'s leaf (a reference node), the cfn override redirect and the typed delegate; 5c2
  converts the signatures (`ClosureTypes`, `argsList`, `innerResultAnn`, `FnType`, lookup types).
- C20: if tree liveness drops a dead hoisted line that a user string happened to spell, accept it and name it in the
  PR. Every other byte stays the same.
- C29: the hoisted lines outside the walker registry (the JSON composite's, the typed delegate's, the redirect's) and
  their uses are converted with the factory, not with the walker's references. The always-throw factory item of C19
  closes as "nothing to convert" (the runtime builds it), said in the PR; the message stays a quoted string slot. 5b2
  removes this part's text-leaf fallback for rewritten pieces together with the parse path pass.
- C30: a temporary resolver hook for the oracle may be exported while in review; it is deleted before merge. This
  part runs the before/after benchmark of the liveness switch (part 2's protocol).
- C37: the owner's choice, one PR for the three groups of stages.
- Umbrella: "A use of a context item or a type module is a reference node. Live context items and imports come from
  the references in the printed tree. Code built and then dropped drops its references with it, which a record kept
  on the walker could not do." The lookup lines the delegate, the redirect and the composite hoist are context items
  like any other.
- Visitor rule (repo and umbrella): a walk over node kinds is one function, one switch on the kind, every kind
  listed, no `default`, `panic("unreachable")` after, and a coverage test that fails on a kind with no row. 5c2 adds a
  row to this walk.
- Owner rule: no regex or text search to read generated code. `declaredNames` and `liveIn` are such searches and go.
  The oracle's text scan lives in a test, only while in review (C13, like the umbrella's import proof). The parse path
  pass is one, kept until 5b2; this part adds no new text read.
- Part 2's lifetime rule: this part moves it from "one `Compile`" to "one entry render" (Blockers).
- Repo rule "a removed thing leaves no trace": `declaredNames`, `GetContextItem`, the string forms of the format
  methods, the structural formats' optional node capability (folded into the methods), the format context's
  `HasContextItem` / `SetContextItem`, `liveIn`, the string-returning forms of the dependency call and of the helpers
  below, `ContextLines`, the text `WrapClosure` and `Compile`'s string result leave no alias, wrapper, comment or
  test.

### Options rejected

Declarations and formats:

- **Formats keep strings; the host captures what a format call hoisted or named and hangs those references on the
  format's node.** Small, but a second way to record a use (a record kept by the walker, which the umbrella
  rejected), imprecise if a format names one thing and uses another, and a text leaf cannot list children it does
  not print (the tree check forbids it). C19 settles it: formats return nodes.
- **A reference as a field on every node (the names its own text spells) instead of a node kind.** No extra node
  per use, but it grows every node (part 2's numbers: node count and bytes are the cost), and 5b1a needs a ctx fn
  call to be a node that points at its declaration. Rejected for a leaf node kind.
- **Deriving names from the declaration's printed text.** That is `declaredNames` again.

References and liveness:

- **Switching liveness to the tree before every use is a reference.** Needs every `typefunctions` use converted at
  once (about 100 sites); with references only in formats, liveness stays the text scan (which reads the same text)
  until the reference stages are done.
- **Collect on print** (a reference records itself when it prints). Kept prints and build-time reads print subtrees
  that are later dropped (probes, inline attempts), so it over-collects; a walk of the final tree does not.
- **A record on the walker** (each site appends the name it used). The owner's rejection: a missed site fails
  silently, and dropped code keeps its names.
- **Text liveness kept as a fallback beside the tree walk.** A text search on generated code; two answers for one
  question.
- **Liveness computed in pieces** (body references at the first print, each declaration's references at the parse
  path pass, joined at the end). Works, but three collection points; keeping the nodes to the end and walking once is
  simpler and is the shape the factory stages extend.

The factory level:

- **Keep the factory text and give 5c2 a record of what the four builders named.** A record beside the tree is what
  the owner rejected (2026-12-19): a missed merge fails silently.
- **Keep the walker holding the tree until the factory print** (a field on the walker). The lifetime test that keeps
  the walker alive would fail, and any later reader of the walker could reach a stale tree. `Compile` hands the tree
  out instead; the walker holds none.
- **Print the factory body and declaration separately** (two trees). The `code` slot is the factory body and the
  `createRTFn` slot is the whole declaration; one tree whose root lists the body node prints both, and the kept print
  means the body is printed once.
- **Compare the parse path pass's output with its input to decide whether a piece stayed a tree.** A string compare on
  generated code; the pass itself knows whether it rewrote a piece and says so.
- **A separate builder per factory shape.** The redirect is the walker shape with no inner function and an arrow as
  the returned value; one builder covers all four and keeps one print point, where 5c2 adds its collect walk.

## Blockers

- **The parse path pass rewrites printed text** (until 5b2). It needs the body and every declaration as text, and
  for parse families its output differs from the tree. Solution, by stage:
  - Declarations (stage 3): at the point the pass runs today, print every declaration once and run the pass over
    those prints exactly as today (all declarations as binding sources, kept or not). Lines registered later (the
    circular guard's two) are printed when `Compile` ends. Same text, same order.
  - Liveness (stage 11): the pass reads the printed body and declarations and adds only locals, so the walk over the
    nodes gives the same live set; the pass keeps running over prints.
  - Factory (stage 14): the pass reports per piece whether it rewrote it (a placeholder replaced, a parameter or call
    argument added). A piece it left alone stays its node under the factory; a rewritten piece goes under the factory
    as a text leaf holding the rewritten text. Same bytes either way. Non-parse families keep their whole tree; parse
    families keep it wherever no path is written. Rejected: a text compare (owner rule); always a text leaf (the
    factory would hold no tree for any family until 5b2, and the 5b1 pieces need it).
- **The lifetime rule moves twice.** Declaration values, then the body and declarations for the liveness walk, then
  the whole factory, live longer than today's printed result tree. Solution, by stage:
  - Stage 3: declaration values are dropped with the result tree at the end of `Compile`; the walker keeps each
    declaration's final text and names; the lifetime test watches them.
  - Stage 11: the body tree and the declarations stay alive until the end of `Compile` (still inside one `Compile`);
    their texts are printed where they are today; after the liveness walk the walker keeps the live declarations'
    final texts in insertion order and drops every node.
  - Stage 14: the tree lives from the walk to the factory print, after `Compile` returns. `Compile` returns the tree
    (the inner function node, the live declarations, the verdicts) and keeps no reference to it; the render builds the
    factory, prints it, calls the compiled tree hook on the factory root and drops it. Rule restated: a tree lives
    inside one entry render; no walker field, entry, graph or cache holds a node. The walker-kept-alive and
    graph-kept-alive lifetime tests keep passing and gain rows (Tests). The comments that state the old rule ("only
    the text outlives Compile") say the new one.
- **The tree check's blind spot.** It checks only the result root, and "printed-by" comes from first prints, so a
  hoisted body pasted as text, or an unlisted glue of a piece printed earlier (the body and declarations are printed
  at the parse path pass, before the factory glues them), would pass. Solution: the compiled tree hook also checks
  each declaration's value as a root, so a hoisted body that prints a child it does not list fails (stage 3); the
  factory builder lists its pieces by construction, and a reach test (C13) walks each factory root and asserts it
  reaches the result root and every live declaration node by identity (stage 13).
- **Every tree is checked exactly once, where it is dropped.** Noop and unsupported walks build a tree and no factory.
  Solution: one drop point per path: the factory root when a factory is printed, the inner tree when the entry turns
  noop or always-throw, the composite's and the delegate's factory roots. The noop agreement check and test callers
  go through the same drop (a small helper).
- **No reference exists yet outside formats**, so tree liveness can only switch once every site is converted.
  Solution: the oracle comes first (stage 6) and reports, per line category, the names the text spells that no
  reference reaches; each conversion stage turns its category strict; the switch happens only when the oracle is
  clean apart from the allowed user-text rows.
- **A paste hides a reference** and tree liveness would drop a line the body needs (a broken factory, `ReferenceError`
  at run time). Solution: the oracle's per-piece check (Tests) finds every spelled name without a reference on every
  test compile, so a paste fails before the switch; each one found becomes a listed child in this part (C13).
- **Registration order is output order.** Lines print in insertion order, so a reference must be built at the moment
  the string spelled the name today; no registration call moves, and `NextLocalVar` calls stay where they are (only
  the value's form changes). The comparison tool proves it.
- **Shared subtrees.** Kept prints let one node sit under several parents (part 2's tree check uses a seen set for
  this). Solution: the walk keeps a seen set; without one a deep shared tree is walked many times.
- **A reference built by one walker glued into another walker's tree** would point at a declaration that is not in
  the registry being printed. Checked: no production code compiles a child with a second registry and imports its
  text (the bare probe walkers have no registry and emit nothing; the inline leaf check uses the caller's walker).
  Solution, as a guard: the walk asserts every reached declaration belongs to the walker's registry (panic, like the
  tree check), so a cross-walker reference fails loudly.
- **`EmitDependencyCall` changes its return type** across 14 implementations and the parse dep-call path wrapper.
  Solution: it returns the call as a node (`RTCode`); the dispatch uses it as it is; the path wrappers list it as a
  child. The self call stays a text node (the inner function name is not hoisted). The two panicking families only
  change their signature.
- **The sibling skip helpers read a set they did not register.** Solution: the "declaration by key" lookup; a reader
  that finds no declaration writes no skip, as today.
- **Two-name slots.** The class serializer slot declares `cs_<id>` and `cs_<id>_ep`; the refresh statement names both,
  each as a reference to the same declaration (the reference knows which of its names it prints). Re-registering the
  same key returns the existing declaration.
- **Typed output.** A hoisted name could be spelled only inside a TypeScript-only span (`tsAnn`), where a text piece
  hides it. Not seen on main; the oracle runs on typed walkers too (the typed wire tests), so one would show.
- **Format readers outside the families** (error key scan if 5d has not removed it, mock site check, format tests)
  want text. Solution: they print the node (`Src()`); the mock site recorder implements the new context methods.
  These are consumers of finished text (they evaluate or compare it), not decisions read from it.
- **The nil-context path in formats** (direct tests) inlines instead of hoisting. Solution: the hoist helper
  returns no node with no context, the caller builds the inline text node, as today.
- **5d edits `formats` too** (C18). Solution: never beside it; whichever lands second rebases. If 5d's test calls
  the errors check by its string method, it prints the node.
- **The circular guard.** Stage 10 makes it a node naming the guard's two declarations by reference, kept apart in
  front of the body; stage 14 makes the inner function node list guard then body. If the guard is still text at
  stage 14, it is a text leaf child there and the PR names the gap to the coordinator.
- **Byte identity of the joins.** Separators are the builder's: declarations joined by `;\n`, one `;` after the last,
  nothing when there are none; then the inner function (if any), `return `, the returned value, the return cast.
  The redirect through the shared builder prints `const f = …;return (…) => f(v)<cast>`, today's bytes. Proof: the
  existing redirect, delegate, composite and module tests, and the comparison tool.
- **Test churn.** About 65 `Compile` calls and 46 `ContextLines` / `ClosureTypes` / `WrapClosure` reads. Solution: one
  test helper prints a compiled result the way the tests read it today (inner text, context text) and runs the drop;
  test expectations do not change. The helper is test-only and is not named after the removed functions.
- **Speed.** One declaration node per hoisted line (a handful per factory) and one reference leaf per use; one walk
  per `Compile` with a seen set replaces a fixpoint of text scans (1.38% of the render benchmark); the body is
  printed once (kept print) and reused by the factory print, which adds a handful of nodes per entry, and the tree
  lives a few calls longer in the same goroutine. Measure the liveness switch before and after with part 2's
  protocol (`BenchmarkRender`, cold and warm scan), numbers in the PR. A loss is not expected; if the seen set's
  allocation shows, reuse one per walker.

None other found. Checked: no marker API change (no paired `getRunTypeId` tests); the visitor rule is untouched for
RunType kinds (no kind switch changes); disk caches store rendered tuple text only and a hit builds no tree, so no
`FormatVersion` change; no scriptc workaround moves (tsMark spans inside a value stay text pieces); `fnSlots`,
`JsText` / `TsText` and `tsannotate.EmittedFunction` keep taking the printed text (part 8); no docs page describes
hoisted lines, their liveness, the format interface's return type or the factory.

## Design

### End state

- **Declaration node kind** (node package): a keyword (`const` or `let`), the names it declares (one, or two for the
  class serializer slots), and its value as a child node. It prints `<keyword> <names joined by ", "> = <value>`,
  exactly today's text. Built only through one constructor that takes the names; no other way to say what a line
  declares.
- **Reference node kind** (node package): a leaf pointing at a declaration and one of its names; prints that name.
  5b1a builds ctx fn calls on it.
- **The registry** holds declarations by key, in insertion order. Registering returns the declaration so the caller
  can build references to it; re-registering the same key returns the existing declaration; `has(key)` stays for
  dedupe and for "did the parent publish this set"; a "declaration by key" lookup serves sites that only read a
  published set. No string values, no `GetContextItem`.
- **Hoisted functions** are declarations whose value lists the body as a child: the ctx fn hoist takes a node body
  (callers pass their child or their builder's node instead of a printed string; no trim), validate's `propertyNames` helper lists the compiled key check.
  Their `tsAnn` spans stay text pieces.
- **Formats return nodes.** Every format method returns a node ("no node" = today's `""`). The format context's
  `UsePureFn` and `HoistConst` return reference nodes to the declarations they register (no node with no context);
  `HasContextItem` and `SetContextItem` leave the format interface (the pattern test goes through `HoistConst`, same
  text). A declaration value may hold references (the object format's helper functions name its key set and regex).
  The structural formats' optional node form becomes the method itself. The four families glue the format node as
  a child; tests and the mock site check print it.
- **Reference-giving helpers.** Every helper that registers a hoisted line hands back a reference node instead of the
  name: the RT lookup, the pure fn alias (one form for formats and families), the bigint wire regex, the two message
  constants, the tuple trim helper, the key list, the regex helpers, the class serializer slot (the refresh statement
  becomes a node naming both slot names by reference), the ctx fn hoist (it returns the call node: a reference to the
  ctx fn, then the argument text).
- **A builder piece for a reference.** The node builder (part 2's `codeBuilder`) gains a piece that adds a reference
  as a listed child, so a site writes `text("(") · ref · text("?.fn(v) ?? true)")` where it wrote one string.
- **Dependency calls are nodes.** The shared dependency call returns a node (`<ref>.fn(<args>)`, the assignment
  prefix as text, the self call as text); `EmitDependencyCall` returns `RTCode`; the walker dispatch and both path
  wrappers (validation errors' push/pop, parse's try/catch) list the call as a child.
- **Error calls are nodes.** `callRTErr` and `callUnknownKeyErr` return a node; their callers list it.
- **The circular guard is a node**: `EmitCircularGuard` takes the two references and returns a node, kept apart in
  front of the body; the inner function node lists guard then body.
- **Liveness is a walk.** One visitor over node kinds (text leaf, glued node, declaration, reference; every kind
  listed, `panic("unreachable")` after the switch) run once from the body root and the guard: a reference marks its
  declaration live and queues its value; a seen set stops repeat visits; a declaration from another registry panics.
  The live declarations, in insertion order, are what `Compile` hands out.
- **`Compile` hands out a compiled result, not text:** the inner function node (`function <name>(<args>)<result>{`,
  then the guard node and the body node, then `}`; the name, argument list and result annotation stay text pieces
  until 5c2 / 5b1a), the live declarations in insertion order, the noop and unsupported verdicts. Pieces the parse
  path pass rewrote are text leaves holding the rewritten text. The walker keeps no node.
- **One factory builder** replaces the text `WrapClosure`: it takes the factory name, the declarations, an optional
  inner function node, the returned value node and the `ClosureTypes` text (5c2's), and returns one factory node
  whose root lists a body node. Body: declarations joined by `;\n` plus `;`, the inner function, `return `, the
  returned value, the cast. Root: `function <factory>(utl<Utl>)<Result>{` + body + `}`.
- **One print point per factory.** A small function prints the factory (body text for the `code` slot, root text for
  `createRTFn`, through today's `fnSlots`), calls the compiled tree hook on the root and drops the tree. 5c2 adds its
  type-name collect walk right there.
- **Walker entry:** `renderEntryWithDeps` builds the factory from the compiled result (the returned value is a
  reference to the inner function's name); noop and always-throw paths drop the tree through the same hook.
- **Typed delegate:** `tf` is a declaration node (value: the lookup text with its type span), the body's `tf(w)` a
  reference node, the inner function a node; then the factory builder.
- **Override redirect:** `f` is a declaration node, the returned arrow `(<params>) => f(<args>)<cast>` a node holding a
  reference to `f`; the factory builder with no inner function. The hand-glued declaration goes.
- **JSON composite:** its context lines are declaration nodes (lookups, `fc`, `cyP`), each use in the inner function
  tree a reference node; the inner function node goes to the factory builder unprinted; its tree check and lifetime
  rows move to the factory root.
- **Always-throw:** unchanged; no factory is built (Context).
- **Gone:** `declaredNames`, `GetContextItem`, the format methods' string forms and the format context's
  `HasContextItem` / `SetContextItem`, `liveIn` and its spelling check, every string-returning form of the helpers
  above, the string `EmitDependencyCall`, `ContextLines`, the text `WrapClosure` and `Compile`'s string result, with
  no alias. `spellsIdentifier` stays for its other callers (5a2, 5c2).

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: registration sites, ctx fn hoist callers, format methods and readers, the
   pastes into hoisted bodies, whether 5d removed the error key scan; the use-site counts; `Finalize` after 5a1
   (still constants only); the parse path pass callers; the `Compile` and `ContextLines` test call counts. Fold
   differences into this todo.

Declarations and formats:

2. **Node kinds** with unit tests (print shapes, reference points at its declaration).
3. **Registry of declarations:** every registration site builds a declaration with explicit names; `liveIn` reads
   those names; `declaredNames` and `GetContextItem` go; the parse path pass runs over printed declarations;
   `Compile` keeps final texts and drops nodes; the tree check and the lifetime test cover declaration values.
4. **Hoisted bodies as children:** the ctx fn hoist and the `propertyNames` helper list their bodies.
5. **Formats return nodes:** context returns references; every format method returns a node; families glue it;
   tests and the mock site check print it.

References and liveness:

6. **Oracle (in review only).** A test hook runs on every package-test `Compile` and, through a temporary hook the
   resolver's tests set, on every Go fixture render. It computes today's text liveness (the scan moved into the test)
   and the tree liveness (the walk of the end state, run but not used), and, per piece (body and each declaration
   value), the registered names its printed text spells against the names its tree references. Report mode: findings
   grouped by line category (lookup, pure fn alias, regex, key set, message, slot, ctx fn, guard).
7. **Reference helpers and the builder piece** (and the "declaration by key" lookup if stage 3 did not add it), with
   unit tests; nothing uses them yet. Check whether the family `UsePureFn` callers printed the format reference as
   text since stage 5.
8. **Dependency calls**: the shared call, `EmitDependencyCall` in every family, the dispatch, both path wrappers, the
   6 direct lookup sites. Oracle strict for lookups.
9. **Pure fn aliases**: `callRTErr`, `callUnknownKeyErr` and their callers, the unknown-keys helpers. Strict.
10. **Everything else**: regexes, key sets and the sibling predicate (its value references the regexes), message
    constants, tuple trim, class serializer slots, the `propertyNames` helper call, ctx fn calls, the circular guard.
    Any paste the oracle found becomes a listed child here. Oracle strict for every category; its allow-list holds
    only user-text rows (C20), each with the type that shows it.
11. **Liveness switch**: the walk becomes the answer, nodes live to the end of `Compile`, the walker keeps live
    texts; `liveIn` goes; the tests that called it go through `ContextLines`; node-kind coverage test; benchmark.
12. **Oracle removed**, with the resolver hook; its clean result and any C20 rows are recorded for the PR.

The factory level:

13. **Factory builder and print point**, with unit tests: today's exact bytes for the four shapes (declarations or
    none, inner function or none), reach test, tree check on its root. Not used yet.
14. **Walker entry:** the parse path pass reports rewritten pieces; `Compile` returns the compiled result; the render
    uses the builder and the print point; noop and always-throw drop through the hook; test helper; `ContextLines`
    and the text `WrapClosure` go; lifetime comments restated.
15. **Typed delegate and override redirect** on declarations, references and the builder.
16. **JSON composite** context lines as declarations, uses as references, inner function unprinted to the builder.

17. **Proof:** comparison tool after the final rebase, every emit mode and target; its summary, the C20 rows (if
    any), the always-throw "nothing to convert" note and the benchmark numbers in the PR.

## Tests

- Node package (Go, new): a `const` and a two-name `let` declaration print today's exact text; a reference prints
  its name and points at its declaration; a declaration whose value holds a reference lists it.
- Walker (Go, rewritten): the "drops what the body never reaches" test builds declarations (lookup, helper that
  reads another lookup, two-name slot); the nameless-line row goes (no constructor builds one). The ctx fn hoist
  tests pass nodes.
- Tree check (Go): a hoisted body with whitespace at an edge fails (seen failing). A declaration value that prints a child it does not list fails (seen failing on purpose); every
  package-test `Compile` checks declaration values; every factory root goes through the hook; a factory that glues
  an unlisted declaration fails (seen failing on purpose).
- Formats (Go): existing format tests print the node, expectations unchanged; one new test per hoisting shape
  (regex, pure fn alias, object format helper naming its set) asserts the check's reference points at the
  registered declaration.
- Node walk (Go, new): a body naming one lookup keeps it; a helper declaration naming a lookup keeps both, in
  insertion order; a line only a dropped probe named is dropped; a shared subtree is walked once; a reference to a
  declaration of another walker panics.
- Node-kind coverage (Go, new): loops every node kind and fails on a kind with no row; seen failing with one row
  removed.
- C20 pin (Go, new): a declaration whose name a user string literal spells, with no reference to it, is dropped now
  (text liveness kept it). If the oracle found a real case in the fixtures, that type is the pin.
- Dependency calls (Go): for one family per call shape (plain, assignment, validation errors path, parse try/catch)
  the call node lists a reference to the registered lookup; the self call holds none.
- Oracle (in review only, stages 6 to 11): passes on every package test and Go fixture before it is deleted.
- Factory builder (Go, new): each of the four shapes prints today's exact bytes (a walker entry with and without
  context lines, a delegate, a redirect with one and three inner args, an armed composite encoder); the root lists
  the body, which lists each declaration, the inner function and the returned value.
- Reach (Go, new, C13): for a walker entry (deep validate dump, a parse entry with a throw path, an armed circular
  entry), a delegate, a redirect and a composite, walking the factory root reaches the result root, the guard and
  every live declaration node by identity; for the parse entry, the rewritten pieces are text leaves and every other
  piece is the original node.
- Lifetime (Go): the table gains a row with hoisted functions and format hoists (their values unreachable after the
  render); the walker-kept-alive and graph-kept-alive tests still pass; new rows for a delegate, a redirect, a
  composite and a parse entry; each was seen failing with a node kept on purpose.
- Existing tests unchanged in what they expect: every walker, parse, module, override, typed delegate, composite,
  typed wire, family and noop agreement test (the `liveIn` callers and the old API readers through the test helper).
- Every `typefunctions`, `formats` and resolver Go test passes (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`);
  the JS suites pass on a bootstrapped host (`pnpm test`).
- Comparison tool, full run after the final rebase: `SAME`, every emit mode and target, warm equal to cold; any C20
  row named.
- Benchmark: `BenchmarkRender`, `BenchmarkScan_ColdCache`, `BenchmarkScan_WarmCache`, part 2's protocol, before and
  after the liveness switch.
- No marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output and every user-facing behaviour stay the same (a dropped dead line is unused code),
and no page or agent doc describes hoisted lines, their liveness, the format interface's return type or the factory.

## Fuzzing

None new: output is byte-identical; the comparison tool and the in-review oracle are the oracles.

## Out of scope

- The signatures inside the factory (`ClosureTypes`, the inner argument list and result, `FnType`, lookup types),
  type module names as reference nodes (a row in this part's node-kind walk), the `*RefsIn` scanners: 5c2. It adds
  its collect walk at this part's print point.
- Ctx fn parameters from accessor values, ctx fn call arguments as values: 5b1a and 5b1b.
- The parse path pass and its text patching of call arguments: 5b2. 5b2 removes the text-leaf fallback for rewritten
  pieces with it, and every factory child is then a node.
- `spellsIdentifier`'s other callers: 5a2 (Map dead-binding checks) and 5c2 (`TypeRefsIn`).
- `tsMark` spans inside declaration values, `fnSlots`, `JsText` / `TsText`, `tsannotate.EmittedFunction`, `tsAnn`
  spans in the factory: phase C (7x, 8).
- The entry tuple slots (`holeifyArgs`, the message slot, `rtDependenciesSlot`): data, not generated code; nobody.

## Limits

- Until 5b2, a parse-family body or declaration with a throw path is a text leaf under the factory (patched as text
  by the parse path pass): a tree walk sees no node inside it (no reference, no local), and ctx fn call arguments the
  pass adds are text patched into the printed call.
- A disk cache hit, the native JSON noop and the noop short form build no factory and no tree (5c2 stores what it
  needs in the cache).
- Signature text inside the factory stays text pieces until 5c2.
- Between stages 2 and 10 (not after the PR), liveness is still the text scan and uses outside formats are still
  text: a dead line whose name a user string spells is kept until stage 11.

## Done when

- Every hoisted line is a declaration node built with its names; `declaredNames` and `GetContextItem` are gone.
- Hoisted function bodies are listed children; the tree check covers declaration values and was seen failing on a
  pasted body.
- Every format method returns a node; the format context hands out reference nodes; `HasContextItem` /
  `SetContextItem` and the optional structural node form are gone from `formats`.
- Every use of a walker-registered hoisted name in `typefunctions` is a reference node, the dependency call leaf
  included; the circular guard is a node with two references.
- Liveness is one visitor walk over node kinds with its coverage test (seen failing); `liveIn` is gone.
- The oracle passed on every package test and Go fixture and was deleted before merge, with its hook.
- Every rendered factory (walker entry, typed delegate, override redirect, JSON composite) is one node tree printed
  at one print point; the always-throw path builds none (recorded in the PR).
- The delegate's, the redirect's and the composite's hoisted lines are declaration nodes and their uses reference
  nodes.
- `ContextLines`, the text `WrapClosure` and `Compile`'s string result are gone; no node outlives one entry render
  (lifetime rows pass, seen failing on purpose); the reach and tree checks pass on every factory root.
- The comparison tool says `SAME` after the final rebase (C20 rows named, if any); its summary and the benchmark
  numbers are in the PR; all Go and JS tests pass.
- The umbrella's part 5c1 line is ticked `done (#PR)` and this todo is in `docs/done/feature-generated-code-ast/`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Result

Shipped as designed, except:

- **Commits.** Stages 3 to 11 and 13 to 16 landed as one conversion commit: a half converted registry needed a text
  scan and a tree walk side by side. The node kinds came first, the tests and the printing change after.
- **`Finalize` answers with a node** (`return v`, `return true`, `return er`), since the finalized body is part of the
  checked factory tree.
- **Noop and unsupported walks print no tree**, so no drop goes through the hook for them. The walker drops its nodes at
  the end of `Compile` (`dropNodes`), and the lifetime test watches each frame as it is popped.
- **The factory hook sees the body alone in emitMode `code`**, where no declaration is printed.
- **`return <inner name>` and a function's call to itself stay text** (accepted at the plan review, listed in "Kept for
  the optimising phase").
- **The tree check** also reads each piece the parse path pass rewrote, as the tree it was, and fails on a hoisted body
  with whitespace at an edge.
- **A node keeps its print only when `Src()` is called on it**; a printed tree is one string, not one for each node, and
  `codenode.Wrap` is one allocation. Added because a longer lived tree with a print on every node raised peak memory by
  about 40% and allocations by 10% (one round); with it both are below main.
- **The parse path pass runs only for families that throw with a path** (`prefixesDepPath`).

Numbers:

- **Oracle** (deleted): text and tree liveness agree on every function: 82,624 in the Go tests and 173,769 in the output
  comparison's renders of the real packages. No C20 row: the one allowed output change never happened.
- **Lost frames**: `validate`, `validateStrict` and `validateUnionKeys` joined `lostFrameFamilies`: 0 lost of 57,701
  frames in 4,874 trees (31 lost before this part).
- **Memory and time**, 10 interleaved rounds, main vs branch (Intel Xeon 2.30GHz, 4 cores): `BenchmarkRender/all` B/op
  3.897Mi to 3.334Mi (-14.45%), allocs/op 25.24k to 22.94k (-9.11%), time -2.40%; `BenchmarkRenderParallel` B/op -14.17%,
  allocs/op -8.91%, time not significant; peak-live not significant (p=0.063 and 0.912); cold and warm scans unchanged.
  `Node` stays 48 bytes, `rareFacts` grows from 24 to 32.
- **Build-time `Src()` reads left: 20 lines, all 5a2's**: `spellsIdentifier` (validate 2, validation errors 2), typed wire
  12, typed wire union 4. The parse path pass's own read (1) is 5b2's.
