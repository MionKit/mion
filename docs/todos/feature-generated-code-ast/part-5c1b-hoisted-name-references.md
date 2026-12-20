---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5c1b: every use of a hoisted name is a reference node, liveness walks the tree

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), but about 100 sites change how they spell a hoisted name
(dependency calls in 12 families and the `EmitDependencyCall` interface, about 33 error-call sites, regexes, key sets,
class serializer slots, ctx fn calls, the circular guard), it adds the first walk over node kinds (a visitor with its
coverage test) and replaces the liveness rule every factory's prologue goes through. Output stays byte for byte the
same, except a dead line a user string happened to spell (C20). Too many sites for `medium`, so 5c1c stays its own
PR.

## Status

Part 5c1b of the `feature-generated-code-ast` umbrella, phase B, the middle of the three 5c1 pieces (C20):
5c1a (declaration and reference node kinds, hoisted lines as declarations, formats return nodes), 5c1b (this todo),
5c1c (the factory level: `WrapClosure`, the typed delegate, the override redirect, the JSON composite).

Waits for, in order: part 4, 5a1, 5c1a. Order (C20, C25): 5a1 → 5c1a → 5c1b → 5c1c → 5b1a → 5b1b → 5b1c → 5b1d →
5b1e → 5b2 → 5a2 → 5c2 → 5e. Must not run beside 5c1a, 5c1c, any 5b1 piece, 5b2, 5a2 (same walker and emitter
files), nor beside any part 3 or part 4 still open. 5d (it edits `formats`, which this part only reads), 5f and part
10 share no file with it.

Planned on main at b13343d. Parts 3, 4, 5a1 and 5c1a change the form of every site below (strings become nodes) but
not the names they spell; stage 1 re-checks every count on the merged main.

## Problem

After 5c1a every hoisted line is a declaration node with its names, and formats name their lines through reference
nodes. Every other use of a hoisted name is still a string glued into a text piece:

```text
registerRTLookup("val_x")          declaration  const val_x = utl.getRT('val_x')
dependency call                    text leaf    "val_x.fn(v.a)"          <- names val_x as plain text
```

So which lines a factory keeps is still decided by `liveIn`: it scans the printed body for each declared name
(`spellsIdentifier`) and keeps a line whose name is spelled, then repeats over the kept lines. That is a text search
on generated code (the owner's rule forbids it), and it is loose: a dead line (a speculative unknown-keys set the
child never read, a lookup registered by a probe that was dropped) is kept when a user string or property name
happens to spell its name. And 5b1a needs a ctx fn call to be a node that points at its declaration, 5c1c needs the
factory to hold references only, 5c2 extends the same walk to type module names.

After this part: the dependency call is a node `<reference to val_x>.fn(v.a)`; the factory keeps exactly the
declarations the tree reaches through references, from the body or from another kept declaration.

## Context

### How a hoisted name is used today (main at b13343d)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`. Every use is "register (deduped by key), then spell the
name in text". Counts are calls outside tests; re-check with find references.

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
- **Pure fn aliases** (`UsePureFn`, returns the alias string; 5c1a made the format context's form return a reference):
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
  skip helpers test it to learn whether the parent published a set they may read, and register nothing. 5c1a keeps
  `has(key)` and makes registering return the declaration, but a site that finds the key already registered, or only
  reads it, needs the existing declaration: a "declaration by key" lookup (re-check whether 5c1a added one).
- **Not this part's:** hoisted lines outside the walker registry (the JSON composite's lookups, `fc` and `cyP`, the
  typed delegate's `tf`, the override redirect's `f`) and their uses belong to 5c1c (coordinator C29). Type module
  names (`T_<id>`, `__rtcs_<id>`, `ClassHandlerRef`) are 5c2's.

### Liveness today

- `ContextLines()` (called by the render after `Compile`) runs `liveIn` over the final body text: a line is kept when
  one of its names is spelled in the body or in a kept line, to a fixpoint; kept lines in insertion order, joined by
  `;\n`. 5c1a reads the names from the declarations instead of `declaredNames`; the spelling check is still text.
- `Compile` order: compile the root, print the result tree into `Walker.Code` and drop it, `Finalize` (text), the
  parse path pass (5c1a prints every declaration here and runs the pass over the prints), the circular guard.
- **Finalize cannot hide a reference.** Every `Finalize` keeps the body or replaces a body that is empty, `true`,
  `return true` or `return v` with a constant (`return true`, `return v`, `return er`). None of those spells a hoisted
  name. So the references of the tree before `Finalize` are exactly the names the final text spells through code.
  Re-check on 5a1's `Finalize`.
- **The parse path pass adds no hoisted name:** it adds walker locals (loop counters, for-in keys) as ctx fn params
  and call args, never a hoisted name (5c1a's finding; re-check).
- **Readers of `liveIn` outside production:** 5 calls in 4 parse test files; the walker test of dropped lines (5c1a
  rewrote it on declarations). `spellsIdentifier` has other callers (5a2's Map dead-binding checks, 5c2's
  `TypeRefsIn`) and stays; only `liveIn`'s use goes.
- Speed (part 2): `liveIn` is 1.38% of the render benchmark; 5c1a left the measurement of the switch to this part.

### Pastes that could hide a reference (C13)

A child printed at build time and glued as text hides its references from a tree walk. The tree check has the same
blind spot ("printed-by comes from first prints"). Known on main, and who removes each:

- validate's `propertyNames` helper pastes its key check into the declaration, and the ctx fn hoist takes printed
  bodies: 5c1a lists them as children.
- validation errors' literal and template literal arms paste validate's check (the template literal check names its
  regex): 3a lists it as a child.
- `wrapAsCtxFn` trims the printed child: 5c1a lists the child and trims at print time; 5b1a removes the trim.
- The JSON inline leaf validate check pastes a printed check, but its gate excludes every kind that hoists (formats,
  template literals, contains, pattern properties, property names): no reference can sit in it.
- Anything else is found by this part's oracle (stage 2) and listed as a child here.

### Decisions that bind this part

- Umbrella: "A use of a context item or a type module is a reference node. Live context items and imports come from
  the references in the printed tree. Code built and then dropped drops its references with it, which a record kept
  on the walker could not do."
- C13: start with a check that no paste is left on a path this part relies on, and list any remaining ones here.
- C20: if tree liveness drops a dead hoisted line that a user string happened to spell, accept it and name it in the
  PR. Every other byte stays the same; part 1's comparison tool after the final rebase is the proof.
- C29: lines hoisted outside the walker registry are 5c1c's. 5c1c also takes `ContextLines`, `Compile`'s string
  result and the guard as a child of the inner function; it expects the guard to be a node naming its two
  declarations by reference (this part).
- C25: 5b1a builds ctx fn declarations and calls on this part's reference node, with parameters from accessor values.
- Visitor rule (repo and umbrella): a walk over node kinds is one function, one switch on the kind, every kind
  listed, no `default`, `panic("unreachable")` after, and a coverage test that fails on a kind with no row. 5c2 adds a
  row to this walk.
- Owner rule: no regex or text search to read generated code. The oracle's text scan lives in a test, only while in
  review (C13, like the umbrella's import proof).
- Repo rule "a removed thing leaves no trace": `liveIn`, the string-returning forms of the dependency call and the
  helpers below leave no alias, wrapper or comment.

### Options rejected

- **Collect on print** (a reference records itself when it prints). Kept prints and build-time reads print subtrees
  that are later dropped (probes, inline attempts), so it over-collects; a walk of the final tree does not.
- **A record on the walker** (each site appends the name it used). The owner's rejection: a missed site fails
  silently, and dropped code keeps its names.
- **A reference field on every node** (5c1a rejected it): grows every node, and 5b1a needs a call node pointing at
  its declaration.
- **Text liveness kept as a fallback beside the tree walk.** A text search on generated code; two answers for one
  question.
- **Liveness computed in pieces** (body references at the first print, each declaration's references at the parse
  path pass, joined at the end). Works, but three collection points; keeping the nodes to the end of `Compile` and
  walking once is simpler and is the shape 5c1c extends (it keeps the tree to the factory print).
- **Converting the factory-level lines here.** C29 gives them to 5c1c.

## Blockers

- **No reference exists yet outside formats**, so tree liveness can only switch once every site is converted.
  Solution: the oracle comes first (stage 2) and reports, per line category, the names the text spells that no
  reference reaches; each conversion stage turns its category strict; the switch happens only when the oracle is
  clean apart from the allowed user-text rows.
- **A paste hides a reference** and tree liveness would drop a line the body needs (a broken factory, `ReferenceError`
  at run time). Solution: the oracle's per-piece check (Tests) finds every spelled name without a reference on every
  test compile, so a paste fails before the switch; each one found becomes a listed child in this part (C13).
- **Registration order is output order.** Lines print in insertion order, so a reference must be built at the moment
  the string spelled the name today; no registration call moves. The comparison tool proves it.
- **The body tree is dropped before `Finalize`**, and declarations right after the parse path pass (5c1a). Solution:
  both stay alive until the end of `Compile` (still inside the lifetime rule: trees live inside one `Compile`); their
  texts are printed where they are today. The circular guard becomes a node built from two references. One walk at
  the end: from the body root and the guard node, through references to declarations, through each newly live
  declaration's value. The walker then keeps the live declarations' final texts in insertion order and drops every
  node. `ContextLines` joins those texts (5c1c replaces it).
- **Shared subtrees.** Kept prints let one node sit under several parents (part 2's tree check uses a seen set for
  this). Solution: the walk keeps a seen set; without one a deep shared tree is walked many times.
- **A reference built by one walker glued into another walker's tree** would point at a declaration that is not in
  the registry being printed. Checked: no production code compiles a child with a second registry and imports its
  text (the bare probe walkers have no registry and emit nothing; the inline leaf check uses the caller's walker).
  Solution, as a guard: the walk asserts every reached declaration belongs to the walker's registry (panic, like the
  tree check), so a cross-walker reference fails loudly.
- **The parse path pass rewrites printed text** (until 5b2). It reads the printed body and declarations and adds only
  locals, so the walk over the nodes gives the same live set. The pass keeps running over prints as 5c1a set it up.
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
- **Speed.** One walk per `Compile` with a seen set replaces a fixpoint of text scans (1.38% of the render
  benchmark). Measure before and after with part 2's protocol (`BenchmarkRender`, cold and warm scan), numbers in
  the PR. A loss is not expected; if the seen set's allocation shows, reuse one per walker.

Checked, no blocker: no marker API change (no paired `getRunTypeId` tests); disk caches store rendered text only
(no `FormatVersion` change); no RunType kind switch changes; no scriptc workaround moves; no docs page describes
hoisted lines or their liveness.

## Design

### End state

- **Reference-giving helpers.** Every helper that registers a hoisted line hands back a reference node instead of the
  name: the RT lookup, the pure fn alias (one form for formats and families), the bigint wire regex, the two message
  constants, the tuple trim helper, the key list, the regex helpers, the class serializer slot (the refresh statement
  becomes a node naming both slot names by reference), the ctx fn hoist (it returns the call node: a reference to the
  ctx fn, then the argument text). A "declaration by key" lookup serves sites that only read a published set.
- **A builder piece for a reference.** The node builder (part 2's `codeBuilder`) gains a piece that adds a reference
  as a listed child, so a site writes `text("(") · ref · text("?.fn(v) ?? true)")` where it wrote one string.
- **Dependency calls are nodes.** The shared dependency call returns a node (`<ref>.fn(<args>)`, the assignment
  prefix as text, the self call as text); `EmitDependencyCall` returns `RTCode`; the walker dispatch and both path
  wrappers (validation errors' push/pop, parse's try/catch) list the call as a child.
- **Error calls are nodes.** `callRTErr` and `callUnknownKeyErr` return a node; their callers list it.
- **The circular guard is a node**: `EmitCircularGuard` takes the two references and returns a node; `Compile` keeps
  it as a separate node in front of the body (5c1c puts both under the inner function).
- **Liveness is a walk.** One visitor over node kinds (text leaf, glued node, declaration, reference; every kind
  listed, `panic("unreachable")` after the switch) run once at the end of `Compile` from the body root and the guard:
  a reference marks its declaration live and queues its value; a seen set stops repeat visits; a declaration from
  another registry panics. The walker keeps the live declarations' printed texts in insertion order and drops all
  nodes. `ContextLines` joins the kept texts.
- **Gone:** `liveIn` and its spelling check, every string-returning form of the helpers above, the string
  `EmitDependencyCall`. `spellsIdentifier` stays for its other callers (5a2, 5c2).

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: the site counts above; 5c1a's API (does registering an existing key return the
   declaration, is there a lookup by key, does the node package have a kind field, did the family `UsePureFn`
   callers print the format reference as text in the meantime); `Finalize` after 5a1 (still constants only); pastes
   left (above). Fold differences into this todo.
2. **Oracle (in review only).** A test hook runs on every package-test `Compile` and, through a temporary hook the
   resolver's tests set, on every Go fixture render. It computes today's text liveness (the scan moved into the test)
   and the tree liveness (the walk of the end state, run but not used), and, per piece (body and each declaration
   value), the registered names its printed text spells against the names its tree references. Report mode: findings
   grouped by line category (lookup, pure fn alias, regex, key set, message, slot, ctx fn, guard).
3. **Reference helpers and the builder piece**, with unit tests; nothing uses them yet.
4. **Dependency calls**: the shared call, `EmitDependencyCall` in every family, the dispatch, both path wrappers, the
   6 direct lookup sites. Oracle strict for lookups.
5. **Pure fn aliases**: `callRTErr`, `callUnknownKeyErr` and their callers, the unknown-keys helpers. Strict.
6. **Everything else**: regexes, key sets and the sibling predicate (its value references the regexes), message
   constants, tuple trim, class serializer slots, the `propertyNames` helper call, ctx fn calls, the circular guard.
   Any paste the oracle found becomes a listed child here. Oracle strict for every category; its allow-list holds
   only user-text rows (C20), each with the type that shows it.
7. **Liveness switch**: the walk becomes the answer, nodes live to the end of `Compile`, the walker keeps live texts;
   `liveIn` goes; the tests that called it go through `ContextLines`; node-kind coverage test; benchmark.
8. **Oracle removed** (and the resolver hook): the last commit before merge. Comparison tool after the final rebase,
   every emit mode and target; summary, the C20 rows (if any) and the benchmark numbers in the PR.

## Tests

- Node walk (Go, new): a body naming one lookup keeps it; a helper declaration naming a lookup keeps both, in
  insertion order; a line only a dropped probe named is dropped; a shared subtree is walked once; a reference to a
  declaration of another walker panics.
- Node-kind coverage (Go, new): loops every node kind and fails on a kind with no row; seen failing with one row
  removed.
- C20 pin (Go, new): a declaration whose name a user string literal spells, with no reference to it, is dropped now
  (text liveness kept it). If the oracle found a real case in the fixtures, that type is the pin.
- Dependency calls (Go): for one family per call shape (plain, assignment, validation errors path, parse try/catch)
  the call node lists a reference to the registered lookup; the self call holds none.
- Existing tests: every walker, parse, module, typed wire and family test passes with unchanged expectations; the
  `liveIn` callers read `ContextLines`. Tree check and lifetime test unchanged (no node outlives `Compile`).
- Oracle (in review only, stage 2 to 7): passes on every package test and Go fixture before it is deleted.
- Every Go test passes (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`); `pnpm test` on a bootstrapped host.
- Comparison tool after the final rebase: `SAME`, every emit mode and target, warm equal to cold; any C20 row named.
- Benchmark: `BenchmarkRender`, `BenchmarkScan_ColdCache`, `BenchmarkScan_WarmCache`, part 2's protocol.
- No marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output and every user-facing behaviour stay the same (a dropped dead line is unused code),
and no page or agent doc describes hoisted lines or their liveness.

## Fuzzing

None new: the comparison tool and the in-review oracle are the oracles.

## Out of scope

- Hoisted lines outside the walker registry and their uses (JSON composite lookups, `fc`, `cyP`; typed delegate
  `tf`; override redirect `f`), `ContextLines`, `Compile`'s string result, `WrapClosure`: 5c1c.
- Ctx fn parameters from accessor values, the `wrapAsCtxFn` trim, ctx fn call arguments as values: 5b1a to 5b1e.
- The parse path pass and its text patching of call arguments: 5b2.
- `spellsIdentifier`'s other callers: 5a2 (Map dead-binding checks) and 5c2 (`TypeRefsIn`).
- Type module names as reference nodes, a row in this part's node-kind walk: 5c2.

## Limits

- Until 5c1c the factory around the inner function is text, so this part's walk covers the body, the guard and the
  walker's declarations, not the composite, delegate or redirect lines (those have no liveness question: always
  used).
- Until 5b2 ctx fn call arguments added by the parse path pass are text patched into the printed call.

## Done when

- Every use of a walker-registered hoisted name in `typefunctions` is a reference node, the dependency call leaf
  included; the circular guard is a node with two references.
- Liveness is one visitor walk over node kinds with its coverage test (seen failing); `liveIn` is gone.
- The oracle passed on every package test and Go fixture and was deleted before merge, with its hook.
- The comparison tool says `SAME` after the final rebase (C20 rows named, if any); benchmark numbers in the PR; all
  Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
