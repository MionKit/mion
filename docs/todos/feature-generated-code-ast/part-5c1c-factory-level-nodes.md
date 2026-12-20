---
type: chore
spec: full-plan
size: medium
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5c1c: the factory level is one node tree

## Size

`medium`: one PR in one package (`cachegen/typefunctions`). It adds one helper (the factory builder) on top of the
declaration and reference node kinds 5c1a adds, changes what `Compile` hands back, moves the tree check and the
lifetime rule from "one `Compile`" to "one entry render", and moves four factory builders onto nodes. No new node
kind, no new flag, no cache or wire change. Output stays byte for byte the same.

## Status

Part 5c1c of the `feature-generated-code-ast` umbrella, phase B, the last of the three 5c1 pieces (decision C20):
5c1a (declaration and reference node kinds, hoisted lines, format methods return nodes), 5c1b (every hoisted-name
use is a reference node, liveness walks the tree), 5c1c (this todo: the factory level).

Waits for, in order: part 4, 5a1, 5c1a, 5c1b. Phase B order (C20, C25): 5a1 → 5c1a → 5c1b → 5c1c → 5b1a → 5b1b → 5b1c
→ 5b1d → 5b1e → 5b2 → 5a2 → 5c2 → 5e. Must not run beside 5c1a, 5c1b, any 5b1 piece (5b1a to 5b1e), 5b2 (same walker
and emitter files), 5c2 (same factory builders), nor any part 3 or part 4 still open. 5d, 5f and part 10 share no file
with it.

Planned on main at b13343d. Every fact below was measured there and must be re-checked in stage 1 against the state
the earlier parts leave.

## Problem

Every rendered type function is a factory around an inner function:

```js
function g_val_abc(utl){const re0 = new RegExp("a+", "");
const val_x = utl.getRT('val_x');function val_abc(v){return typeof v === 'string' && re0.test(v);}return val_abc}
```

After 5c1b the hoisted lines are declaration nodes and their uses are reference nodes, but only inside one
`Compile`: the body, the hoisted lines and the inner function are printed to text there, and everything after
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
and the factory that is finally printed is pasted text. 5c2 needs the opposite ("an entry's whole factory is one tree
when it is printed, and nothing printed in it is pasted text") to collect type module names with one walk, and the 5b1
pieces and 5b2 build ctx fn calls and parameters on the same tree.

## Context

### How the factory is built today (main at b13343d)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- **`Walker.Compile`** (`walker.go`): compiles the root, prints the result tree into `Walker.Code` and drops it (the
  compiled tree hook sees the root first), runs `Finalize` on the text, the parse path pass, the circular guard
  (registers `cyP` and the find-cycle alias, prepends its text), then returns the inner function declaration as text:
  `function <FnName>(<argsList>)<innerResultAnn>{<Code>}`. Returns also the shape noop and unsupported verdicts.
- **`renderEntryWithDeps`** (`module.go`): after `Compile`, an unsupported walk becomes the always-throw tuple, a
  noop becomes the short tuple; otherwise `WrapClosure(factoryName, FnName, innerFn, walker.ContextLines(),
  walker.ClosureTypes())` (`printclosure.go`) returns the factory declaration and its body text, `fnSlots` turns them
  into the `code` slot (JS text of the body) and the `createRTFn` slot (TS text of the declaration, through
  `tsannotate.EmittedFunction`, part 8's), and the tuple args go to the disk cache.
- **`WrapClosure`** glues: context lines, then `;` if any, then the inner fn declaration, then `return `, the inner
  name and the return cast; the declaration is `function <factory>(utl<Utl>)<Result>{<body>}`. `ClosureTypes`
  (`Utl`, `Result`, `ReturnCast`) are `tsMark` spans of signature text: 5c2's.
- **`ContextLines`** joins the live context items (`liveIn` today, the tree walk after 5c1b) with `;\n`.
- **The parse path pass** (`resolveParsePaths`, until 5b2) prints-and-rewrites: it reads the body and every context
  item as text, replaces `\x00path:` placeholders with path expressions, and adds walker locals as ctx fn parameters
  and call arguments (`addParam`, `addCallArg`). Only emitters that write a placeholder change anything: parse
  (`parse.go`, `parse_union.go`, `parse_union_group.go`, `union_flat.go`) and the typed input walk (`typed_wire.go`,
  `typed_wire_compact.go`, `typed_wire_union.go`). Re-check: find references of `pathPlaceholder`. It adds only
  walker locals, never a hoisted name (5c1a's finding), so it cannot change which declarations are live.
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

### Decisions that bind this part

- C19 / C20: 5c1c converts `WrapClosure`'s hoisted lines and body assembly, the cfn override redirect and the typed
  delegate; 5c2 converts the signatures (`ClosureTypes`, `argsList`,
  `innerResultAnn`, `FnType`, lookup types). `EmitDependencyCall`'s leaf is 5c1b's (5c1a's split).
- C29: hoisted lines outside the walker registry (the JSON composite's, the typed delegate's, the redirect's) and
  their uses belong to this part, not 5c1b. The always-throw factory item of C19 closes as "nothing to convert" (the
  runtime builds it), said in the PR. This part stays its own `medium` PR unless 5c1b comes out `medium`. 5b2 removes
  this part's text-leaf fallback for rewritten pieces together with the parse path pass.
- C13: every build-time paste left on a path this part relies on becomes a listed child; here, the factory's parts.
- Phase B rule: output byte for byte the same; part 1's comparison tool after the final rebase is the proof.
- The umbrella's design: "A use of a context item or a type module is a reference node." The lookup lines the
  delegate, the redirect and the composite hoist are context items like any other.
- Owner rule: no regex or text search to read generated code. The parse path pass is one, kept until 5b2; this part
  adds no new text read.
- Repo rule "a removed thing leaves no trace": `ContextLines`, the text `WrapClosure` and `Compile`'s string result
  leave no alias, wrapper or comment.

### Options rejected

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
  for parse families its output differs from the tree. Solution: the pass still runs where it runs today, over prints
  of the body and of every declaration (5c1a's arrangement), and reports per piece whether it rewrote it (a
  placeholder replaced, a parameter or call argument added). A piece it left alone stays its node under the factory;
  a rewritten piece goes under the factory as a text leaf holding the rewritten text. Same bytes either way. Non-parse
  families keep their whole tree; parse families keep it wherever no path is written. Rejected: a text compare (owner
  rule); always a text leaf (the factory would hold no tree for any family until 5b2, and the 5b1 pieces need it).
- **The lifetime rule moves.** The tree now lives from the walk to the factory print, which happens after `Compile`
  returns. Solution: `Compile` returns the tree (the inner function node, the live declarations, the verdicts) and
  keeps no reference to it; the render builds the factory, prints it, calls the compiled tree hook on the factory root
  and drops it. Rule restated: a tree lives inside one entry render; no walker field, entry, graph or cache holds a
  node. The walker-kept-alive and graph-kept-alive lifetime tests keep passing and gain rows (Tests). The comments
  that state the old rule ("only the text outlives Compile") say the new one.
- **Every tree is checked exactly once, where it is dropped.** Noop and unsupported walks build a tree and no factory.
  Solution: one drop point per path: the factory root when a factory is printed, the inner tree when the entry turns
  noop or always-throw, the composite's and the delegate's factory roots. The noop agreement check and test callers
  go through the same drop (a small helper).
- **The tree check's blind spot.** The body and declarations are printed at the parse path pass, before the factory
  glues them, so an unlisted glue would pass the check. Solution: the factory builder lists its pieces by
  construction, and a reach test (C13) walks each factory root and asserts it reaches the result root and every live
  declaration node by identity.
- **The circular guard.** After 5c1b it is a node naming the guard's two declarations by reference (5c1b's), prepended
  to the body. Solution: the inner function node lists guard then body. If 5c1b left the guard as text, it is a text
  leaf child here and stage 1 names the gap to the coordinator.
- **Byte identity of the joins.** Separators are the builder's: declarations joined by `;\n`, one `;` after the last,
  nothing when there are none; then the inner function (if any), `return `, the returned value, the return cast.
  The redirect through the shared builder prints `const f = …;return (…) => f(v)<cast>`, today's bytes. Proof: the
  existing redirect, delegate, composite and module tests, and the comparison tool.
- **Test churn.** About 65 `Compile` calls and 46 `ContextLines` / `ClosureTypes` / `WrapClosure` reads. Solution: one
  test helper prints a compiled result the way the tests read it today (inner text, context text) and runs the drop;
  test expectations do not change. The helper is test-only and is not named after the removed functions.
- **Speed.** The body is printed once (kept print) and reused by the factory print; the factory adds a handful of
  nodes per entry, and the tree lives a few calls longer in the same goroutine. Negligible next to part 2's numbers;
  no benchmark for this part.

No other blocker found. Checked: the disk cache stores tuple text and a hit builds no tree (unchanged); no
`FormatVersion` change; no marker API change (no paired `getRunTypeId` tests); no kind switch changes (visitor rule
untouched); `fnSlots`, `JsText` / `TsText` and `tsannotate.EmittedFunction` keep taking the printed text (part 8);
no docs page describes the factory.

## Questions settled by the coordinator (C29)

1. **Who owns the composite's, the delegate's and the redirect's hoisted lines and their uses?** 5c1a's site list
   covers the walker registry only; these three builders hoist their own lines outside it. Decided: this part (they
   exist only at factory level); 5c1b's plan excludes them.
2. **The always-throw factory has no Go code to convert** (Context). Decided: that item of C19 closes as
   "nothing to convert", recorded in the PR; the message stays a quoted string slot.
3. **Size.** `medium`, not small, so no merge is needed. 5c1a and (by its scope) 5c1b are `complex`; folding this in
   would push either past `complex`. Decided: it stays its own PR; it merges into 5c1b only if 5c1b comes out
   `medium` (5c1b is planned `complex`, so they stay apart, C30).

## Design

### End state

- **`Compile` hands out a compiled result, not text:** the inner function node (`function <name>(<args>)<result>{`,
  then the guard node and the body node, then `}`; the name, argument list and result annotation stay text pieces
  until 5c2 / 5b1a), the live declarations in insertion order (5c1b's liveness), the noop and unsupported verdicts.
  Pieces the parse path pass rewrote are text leaves holding the rewritten text. The walker keeps no node.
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
- **Gone:** `ContextLines`, the text `WrapClosure` and `Compile`'s string result, with no alias.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: what 5c1a / 5c1b left (`Compile`'s steps, the declaration constructor, the
   liveness result, the guard as a node, who took the composite, delegate and redirect lines), `Finalize`'s form after
   5a1, the parse path pass callers, the test call counts. Fold differences into this todo.
2. **Factory builder and print point**, with unit tests: today's exact bytes for the four shapes (declarations or none,
   inner function or none), reach test, tree check on its root. Not used yet.
3. **Walker entry:** the parse path pass reports rewritten pieces; `Compile` returns the compiled result; the render
   uses the builder and the print point; noop and always-throw drop through the hook; test helper; `ContextLines`
   and the text `WrapClosure` go; lifetime comments restated.
4. **Typed delegate and override redirect** on declarations, references and the builder.
5. **JSON composite** context lines as declarations, uses as references, inner function unprinted to the builder.
6. **Proof:** comparison tool after the final rebase, every emit mode and target; summary in the PR.

## Tests

- Factory builder (Go, new): each of the four shapes prints today's exact bytes (a walker entry with and without
  context lines, a delegate, a redirect with one and three inner args, an armed composite encoder); the root lists
  the body, which lists each declaration, the inner function and the returned value.
- Reach (Go, new, C13): for a walker entry (deep validate dump, a parse entry with a throw path, an armed circular
  entry), a delegate, a redirect and a composite, walking the factory root reaches the result root, the guard and
  every live declaration node by identity; for the parse entry, the rewritten pieces are text leaves and every other
  piece is the original node.
- Tree check (Go): every factory root goes through the hook; a factory that glues an unlisted declaration fails
  (seen failing on purpose).
- Lifetime (Go): the walker-kept-alive and graph-kept-alive tests still pass; new rows for a delegate, a redirect, a
  composite and a parse entry; each was seen failing with a node kept on purpose.
- Existing tests unchanged in what they expect: module, override, typed delegate, composite, typed wire, walker, noop
  agreement (through the test helper).
- Every Go test passes (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`); `pnpm test` on a bootstrapped host.
- Comparison tool, full run after the final rebase: `SAME`, every emit mode and target, warm equal to cold.
- No marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output and every user-facing behaviour stay the same, and no page or agent doc describes the
factory.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle.

## Out of scope

- The signatures inside the factory (`ClosureTypes`, the inner argument list and result, `FnType`, lookup types) and
  type module names: 5c2. It adds its collect walk at this part's print point.
- `EmitDependencyCall`'s leaf and every other hoisted-name use inside the walker families: 5c1b.
- Ctx fn parameters from accessor values, the `wrapAsCtxFn` trim: 5b1a to 5b1e.
- The parse path pass: 5b2. 5b2 removes the text-leaf fallback for rewritten pieces with it, and every factory child
  is then a node.
- `fnSlots`, `JsText` / `TsText`, `tsannotate.EmittedFunction`, `tsAnn` spans in the factory: part 8.
- The entry tuple slots (`holeifyArgs`, the message slot, `rtDependenciesSlot`): data, not generated code; nobody.

## Limits

- Until 5b2, a parse-family body or declaration with a throw path is a text leaf under the factory: a tree walk sees
  no node inside it (no reference, no local).
- A disk cache hit, the native JSON noop and the noop short form build no factory and no tree (5c2 stores what it
  needs in the cache).
- Signature text inside the factory stays text pieces until 5c2.

## Done when

- Every rendered factory (walker entry, typed delegate, override redirect, JSON composite) is one node tree printed
  at one print point; the always-throw path builds none (recorded in the PR).
- The delegate's, the redirect's and the composite's hoisted lines are declaration nodes and their uses reference
  nodes.
- `ContextLines`, the text `WrapClosure` and `Compile`'s string result are gone; no node outlives one entry render
  (lifetime rows pass, seen failing on purpose); the reach and tree checks pass on every factory root.
- The comparison tool says `SAME` after the final rebase; its summary is in the PR; all Go and JS tests pass.
- The umbrella's part 5c1c line is ticked `done (#PR)` and this todo is in `docs/done/feature-generated-code-ast/`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
