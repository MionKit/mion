---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5b1a: accessor values, the walker and the validate families

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), but it adds the accessor value, a node kind every later
part reads (5b1b to 5b1e, 5b2, 5a2), changes how the walker, its frames and the emit context hold the current
accessor, moves context function parameters from a text scan to the value, and converts the four validate families
(about 2,450 lines, about 120 places that spell an accessor). Output stays byte for byte the same.

## Status

Part 5b1a of the `feature-generated-code-ast` umbrella, phase B. Part 5b1 (accessors become values in every family,
C15) was split in five by its planner (C25):

- **5b1a (this todo):** the value design below (written once here; 5b1b to 5b1e point to it), the value type and its
  helpers, walker frames, the emit context, the child accessor setter and every accessor override carry values;
  context functions take their parameters from the value; the `wrapAsCtxFn` trim goes; validate, validateStrict,
  validateUnionKeys and validationErrors convert. Unconverted families pass a temporary raw text value.
- **5b1b:** JSON keyed prepare and restore, both compact families, format transform, the flat union files, the JSON
  shared loops, the class serializer wrappers, the rest of the accessor helpers, and the format interface (formats and
  the unique key builder take values).
- **5b1c:** JSON clone prepare and restore, unknown keys (remove and errors): every `CtxFnParams` caller, the clone
  composition primitive (`safeChildExpr`), the prepare clone family's local accessor strings, the index signature and
  tuple tail read helpers.
- **5b1d:** parse and parse unions: the throw builders and the dependency call path wrapper take values (they print
  today's placeholder until 5b2); the `#before:` marker becomes the read-before-unwrap value.
- **5b1e:** the typed wire walks; last piece: the raw kind, the context's text mirror, the transition checks go.

Waits for: part 4, 5a1, 5c1a, 5c1b, 5c1c (order C25: 5a1 → 5c1a → 5c1b → 5c1c → 5b1a → 5b1b → 5b1c → 5b1d → 5b1e →
5b2 → 5a2 → 5c2 → 5e), and for the separate fix of the context function parameter bug (C26, below), which must be on
main first (C31): it was not on main at `3e82a00`; the coordinator started its own PR on 2026-12-20.

Must not run beside: any other 5b1 piece, 5c1a to 5c1c, 5b2, 5a2, 5c2 (same walker, emitter and node files), nor any
part 3 or 4 still open.

## Problem

The walker hands every emitter the current accessor (`v`, `v.arr[i0]`, `el0`, `me0[1]`) as a string. Two jobs then
read that string back:

- **Context function parameters.** When a statement-shaped child must sit in an expression slot, the walker hoists
  it into a context function (`const ctxFn0 = function(v,i0){…}`) and calls it (`ctxFn0(v,i0)`). The parameters are
  the emitter's own arguments plus every loop local the accessor spells, found by scanning the accessor text for
  identifiers (`identifiersIn`) and keeping the ones the walk allocated (`isAllocatedLocal`).
- **Everything phase B still needs** (5b2's error paths, 5a2's "is this local read", plain path, trailing `!`): each
  wants to know what an accessor is made of, and the text is all there is.

The scan cannot tell a local from a quoted key that spells one. Live bug (C26): `{a: string[], 'q-i0':
Map<string,string>}` validate compiles to `return (… && ctxFn0(v) && ctxFn1(v,i0))`: the Map arm is hoisted against
`v['q-i0']`, the scan finds `i0` inside the quotes, `i0` was allocated by the array loop, so it is passed where no
`i0` exists: `ReferenceError` at run time. A separate PR fixes it on main now (C26); this part removes the cause.

Tiny example, after this part (printed text unchanged):

```text
accessor   member(index(member(argument v, "arr"), local i0), "name")   prints v.arr[i0].name, reads [i0]
ctx fn     declaration ctxFn0, params [argument v, local i0], body = the child's node
call       reference ctxFn0 + "(" + v + "," + i0 + ")"                   prints ctxFn0(v,i0)
```

## Context

### How accessors work today (main at `3e82a00`; parts 3, 4, 5a1, 5c1a to 5c1c change the form of bodies, not this)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- **Frames.** Each stack frame (`StackItem`) snapshots the accessor (`Vλl`) on push and holds `ChildAccessor`, set by
  a collection emitter before each `CompileChild` (`SetChildAccessor`, reset with `""`). On push the child adopts
  the parent's `ChildAccessor` if set, else the parent's own accessor; at an empty stack, the first emitter
  argument's name. `Walker.Vλl` is the current accessor; `popStack` restores the parent's.
- **Emit context.** `EmitContext.Vλl` is the accessor snapshot an emitter reads. Contexts are pooled
  (`getEmitContext` / `putEmitContext`). One family builds its own context literal: the JSON keyed prepare's inline
  leaf probe (`tryInlineLeafValidateCheck`) builds `{Vλl: v}` and calls the validate emitter on it.
- **Overrides.** Code that points the accessor at a temporary local: `looseFrame` (walker, for the typed wire loose
  fallback), and six swaps of `ctx.Vλl` in parse unions (2), the parse union group (3) and the typed wire loose
  fallback (1), plus the leaf probe literal. Some swaps call validate helpers inside the window: the parse union
  group calls `containsLoop` (validate) and the parse union key assertion calls the validate union keys helpers.
- **Context functions.** `wrapAsCtxFn` (walker; reached from `handleCodeInterpolation`, `EmitContext.AsExpression`
  and remove unknown keys) prints the child, trims it (`strings.TrimSpace`), and hoists it with params =
  `ctxFnParamsFor(w.Vλl)`: the emitter's `Args()` then the scanned allocated locals, first appearance order, no
  repeats; the call passes the same names. `EmitContext.CtxFnParams(accessor)` exposes the same scan to the prepare
  clone family (5 callers); `CreateFnInContext` takes params and args as strings; the parse union group hoists with
  an explicit parameter (`x0: any`, argument = its target). Param types in typed output: the emitter argument's type,
  else a type the emitter recorded for the local (`setLocalVarType`), else a rule on the name's prefix
  (`ctxFnLocalParamType`: `i`, `ci` → number; `k`, `pk` → string).
- **After 5c1a to 5c1c:** the hoisted line is a declaration node (5c1a) whose value lists the body; the call is a
  reference node (5c1b); the factory level is nodes (5c1c). The params are still a string list, and the trim is
  applied on the listed child at print time (5c1a kept it for this part).
- **Locals.** `NextLocalVar(prefix)` hands out `prefix + n`, one counter per prefix per walk; the call order fixes the
  names. Of about 60 prefixes, the ones that hold or index the walked value are the accessor locals: loop counters
  (`i`, `ci`, `idx`, `e` where used as an index), for-in keys (`k`, `pk`), elements and entries (`el`, `e`, `x`,
  `item`, `entry`, `me`, `val`, `s`, `m`, `u`, …). Results, flags, regex and helper names (`res`, `r`, `ok`, `reKey`,
  `pnFn`, `ccMode`, …) are not accessors.
- **Shapes found.** Over the typefunctions Go suite (977 tests), the accessors set on frames are: the argument `v`;
  dot members; quoted members (`v['a']`); fixed indexes (`v[0]`); indexes by a local (`v[i0]`, `v[k0]`, `v[e0]`);
  an index by a TS-only view of a local (`v[k0 as \`${number}\`]!`); TS-only non-null (`v.a!`); TS-only casts in
  TS-only parens (`(v as T_x).k`); JS parens with a TS-only cast (`(v.uni as any)`); plain JS parens (`(v.uni)`);
  locals and members of locals (`el0.name`, `me0[1].name`). Elsewhere (5b1b, 5b1c) a tuple tail read indexes from
  the end (`v[(v.length - 2)]`). Re-check: log each accessor the setter receives, run the package tests, delete the
  probe.

### Decisions that bind this part

- Phase B rule: output byte for byte the same; part 1's comparison tool is the proof after the final rebase (C10).
- C15 / C25: accessors become values; each value knows its text and the locals it reads; ctx fn params come from the
  value; hoisted functions use 5c1a's declaration and 5c1b's reference nodes; the `wrapAsCtxFn` trim goes here (C11).
- C31: `ctxFnParamsFor` folds into the raw kind here and goes in 5b1e; `CtxFnParams` goes in 5b1c (its last caller);
  `identifiersIn` moves beside the parse path pass in 5b1e and 5b2 deletes it; the param type prefix rule
  (`ctxFnLocalParamType`) stays through every 5b1 piece, 5b2 gives param types from local kinds. The setter that
  writes raw values for validate helpers running inside other, unconverted families (Blocker 1) is a named exception
  to C2.
- C26: the quoted-key parameter bug is fixed on main by its own PR; 5b1a waits for it to merge (C31) and every 5b1
  piece keeps its tests green.
- C2 / C16: a shared helper gets its value form with the first piece that reaches it; the old string form stays as a
  one-line printing wrapper for unconverted callers and is deleted by the piece that removes its last caller.
- Part 2's lifetime rule: no node outlives `Compile`; measure allocations with part 2's protocol.
- Owner (2026-12-19): facts are not passed down by hand; they live on nodes.
- Repo rule "a removed thing leaves no trace".

### The value design (binding for every 5b1 piece, 5b2 and 5a2)

**A value is built once, where the emitter writes the accessor, never changes, and prints as a shared leaf node whose
text is set when it is built.** Every place the emitter spells the accessor in output lists that leaf as a child
(one value can sit under many parents). Each value knows its text and the locals it reads, left to right, no repeats.

| Kind | Prints | Reads | Built by |
| --- | --- | --- | --- |
| argument | an emitter argument's name (`v`, `pth`, `er`) | nothing | the walker, one per emitter argument, at walk start |
| local | its allocated name | itself | the local helper: prefix, local kind, binding |
| member | base + `.name`, or base + `['name']` for an unsafe name | the base's | the member helper (today's `propertyAccessor` rule) |
| index | base + `[` index `]` | the base's, then the index's | the index helper: a fixed position, a value (a local or a view of one), or "from the end" (`(base.length - n)`) |
| unwrap | the base's text | the base's | the unwrap helper: an in-place `x = x[1]` adds a `[1]` path step |
| read before unwrap | the base's text | the base's | the unwrap: the base as it was before that unwrap ran (5b1d) |
| view | fixed text around the base: TS-only `!`, TS-only ` as T`, TS-only or JS parens | the base's | the view helper; adds no path step; the text keeps its TS-only marks |
| raw (temporary) | the text an unconverted family gave | today's scan of that text | the string forms of the setter and helpers; deleted in 5b1e |

- **Local kinds** (recorded now; 5b2 prints paths from them): index counter, for-in key, element. A local's binding
  is the value it holds (`el0` ← `v.arr[i0]`), or the collection it iterates (a for-of element), or none (a
  counter). Allocation order does not move: the local helper allocates its name exactly where `NextLocalVar` is
  called today. Names that are not accessors stay plain `NextLocalVar` strings.
- **Reads** are the local values spelled in the value's own text: a local reads itself, not its binding (`el0` reads
  `[el0]`, the same answer as today's scan, which never looked through a binding). Arguments are not locals.
- **Raw values** compute their reads when asked, with today's scan (identifiers outside dot names, kept if
  allocated, scanned at hoist time as today, C26 fix included), so a raw value gives exactly today's params.
- **Where the type lives.** The value is a node kind in the node package, beside 5c1a's declaration and reference,
  built the way 5c1a built those (its facts on the value, not on every node). The formats package can then take
  values (5b1b).
- **How later parts read it.** 5b2: path = walk from the value to its root (argument `$`, member `.name`, fixed index
  `[n]`, index by a local = a dynamic piece, unwrap `[1]`, a local follows its binding, anything else unknown =
  `undefined`); a ctx fn declaration keeps its params as values, so 5b2 adds params by walking the body. 5a2: plain
  path = only argument, member and fixed index steps; trailing `!` = the outermost step is the TS-only non-null view;
  "is this local read" = a walk for a value leaf whose reads include it; the `]` check = the last printed step is an
  index or quoted member; bare name = an argument or local with no step.

### Options rejected

- **Keep strings and fix the scan** (skip quoted spans). That is C26's patch: it removes this bug, not the cause, and
  phase B still has nothing but text to read paths and reads from.
- **Values that are not nodes, printed into text at each use.** The tree would again hold text that spells locals
  with nothing saying so: 5a2's "is this local read" and 5b2's body walk would miss them. Rejected by the umbrella's
  rule (facts on nodes) and by 5a2's need.
- **A fresh leaf per use wrapping a shared value.** One more allocation per spelling for no fact gained; the value is
  immutable, so sharing the leaf is safe.
- **Reads that follow bindings** (`el0` reads `[el0, i0]`). Today's params never include a binding's locals (the local
  is passed, not its source); following bindings would add params and change output.
- **Converting every family in one PR.** About 1,000 spellings in 30 files: far past `complex` (C25 split it).
- **Switching all `ctx.Vλl` readers to the value now.** About 60 reads in families converted later; C2 forbids
  editing a sibling family ahead of its piece. A text mirror serves them until 5b1e (Design).
- **Param types from the local's kind now.** Today's rule is by name prefix and gives `number` only to `i` and `ci`
  counters; a kind rule would annotate other counters (`idx0`, `e0`) that print no type today: output change. The
  prefix rule stays; 5b2 replaces it together with the parse path pass's own type rule.

## Blockers

1. **Unconverted code reads and writes the accessor as text.** Solution: the context holds the value plus a text
   mirror (its print), and one setter writes both. Every write goes through it: the pooled context constructor, the
   accessor overrides (the six swaps and `looseFrame`) and the leaf probe literal, all converted here, passing raw
   values where the family is unconverted. The seven edits in parse union, parse union group, typed wire and JSON
   keyed prepare files are required, not ahead of time: validate helpers run inside those windows (`containsLoop`, the
   union keys assertion, the leaf probe calls the validate emitter) and must read the right value (a named exception
   to C2, C31). Unconverted
   reads keep reading the mirror unchanged. Re-check: find every write of the context's accessor field; after this
   part only the setter writes it.
2. **Shared helpers validate reaches first** (wherever they live): the member and index builders (today
   `propertyAccessor` and the inline `[`…`]` glue), the presence and absence tests, the dependency call builder and
   its path tracked form (`emitDepCall`, `emitPathTrackedDepCall`, `depValExpr`), `formatValExpr` (a view),
   `containsLoop`'s loop shape, the strict key count (in the unknown keys shared file), the validate union keys
   assertion. Solution: value forms here; the string forms stay as one-line wrappers that wrap their input in a raw
   value (C2), deleted by the piece that removes the last caller (listed in each piece).
3. **Converted code calling a helper that still takes text** (validate's format checks until 5b1b, the clone
   primitive until 5b1c, throw builders until 5b1d). Solution: a temporary bridge node, "text with its values": the
   helper gets the values' prints and its returned text is wrapped in a node that lists the values it was given as
   its reads. Deleted in 5b1e with the raw kind.
4. **The lifetime rule.** Values are nodes, yet frames, pooled contexts and the walker hold the current one while the
   walk runs; part 2's rule (and the node type's comment) forbid nodes in frame slots and pooled contexts. Today's
   `popStack` truncates the slice, so a popped frame still sits in the backing array. Solution: popping zeroes the
   popped slot, putting a context back clears its value, and `Compile` ends by dropping the walker's current value
   and its argument values; the comment says values may sit on frames and contexts only while the walk runs. The
   "walker kept alive" lifetime test then proves it. A predicate context made after `Compile` (the noop tripwire in
   `module.go`, the agreement harness) gets no value; noop predicates read none (re-check: no `IsNoopType` arm reads
   the context's accessor).
5. **Shared leaves under several parents.** The tree check and the lifetime test were written for trees; a value is
   listed by every parent that spells it. Solution: re-check both accept a node with several parents (a kept print is
   returned again; the check counts per parent); if not, teach them, with a test that builds one value under two
   parents.
6. **The trim.** `wrapAsCtxFn` trims the child's print. Fact found: over the typefunctions Go suite, the trim changes
   text only in the synthetic unit test that hoists a body of two spaces; no emitter produced a hoisted body that
   starts or ends with whitespace (re-check: log in `wrapAsCtxFn` when the trim changes its input, run the package
   tests, delete the probe). Solution: in review, a test-only check fails when a hoisted body's print starts or ends
   with whitespace, over the full Go suite and the comparison tool; then the trim goes; an empty body still hoists
   nothing (`IsEmpty`), and the synthetic test uses an empty body.
7. **Params must not move.** Solution, in review only: a twin check (a test-only hook) compares, at every hoist, the
   params from the value with today's scan of the value's print (C26 fix included); the full Go suite runs with it.
   Any disagreement stops the build: it is either a missed value (fix the site) or a C26-shaped case (report to the
   coordinator). The hook stays in test code while raw values exist and goes in 5b1e.
8. **A spelling left as text** (the "hole" 5a2 fears: text that spells `el0` with no leaf, so a tree walk says "not
   read"). Solution: a test-only spelling check, run by the tree check hook: in a converted family's tree, a node's
   own text (children masked, as the tree check already masks them) never spells a local value's name outside
   quoted strings; a bridge node may spell the values it lists. Rows per family; each piece adds its families; 5b1e
   runs it on all. This is the guarantee 5a2 asked the 5b1 pieces for.
9. **Speed.** One value per accessor built and one child entry per spelling, where today a string is concatenated.
   Part 2 found child list appends are 31% of the tree's extra objects. Solution: measure with part 2's protocol
   (base = main, head = this part; `BenchmarkRender/all` allocs/op and B/op, `validate-ms/op`, benchstat over 10
   rounds) and write the numbers in the PR. If validate's allocations grow by more than part 2's node cost (+7%),
   ask the coordinator before merge (C31: the coordinator decides only past +7%). No other piece re-measures; 5b2
   measures the gain.
10. **The C26 fix may still be open.** Solution: this part starts after it merges and rebases on it; its tests run
    unchanged, and the twin check compares against the fixed scan.

None other found. Checked: no marker API change (no paired `getRunTypeId` tests); no kind switch changes (visitor
rule untouched); the disk caches store rendered text only (no `FormatVersion` change); no docs page names accessors;
the parse path pass still reads printed text (5c1a prints declarations before it, unchanged).

## Design

### End state of this part

- **The value kind and helpers** in the node package (table above): argument, local, member, index, unwrap, view,
  raw; the read-before-unwrap variant is added by 5b1d. Each prints its fixed text and lists nothing (a leaf); reads
  are computed when built (raw: when asked).
- **The walker** builds argument values at walk start, holds the current value on frames and as its current
  accessor, adopts the parent's child value on push, restores on pop, zeroes popped slots and drops everything at the
  end of `Compile`. `looseFrame` takes a raw value for its temporary.
- **The emit context** holds the value and its text mirror, written only by the setter; the child setter takes a
  value (the string form wraps a raw value). `InlineContext.CurrentVλl` has no caller today and goes.
- **Context functions** are 5c1a's declaration node with params as values (the argument values, then the value's
  reads not already present) and 5c1b's reference call listing the same values as arguments. Param types follow
  today's rule (argument type, recorded local type, name prefix rule). `wrapAsCtxFn` lists the child without the
  trim. The explicit-parameter hoist (parse union group) takes values for its parameter and argument; its caller
  passes raw values until 5b1d. `ctxFnParamsFor`'s scan becomes the raw kind's reads; `CtxFnParams` stays as a
  string wrapper for the prepare clone family until 5b1c removes its callers.
- **validate, validateStrict, validateUnionKeys, validationErrors** build every accessor with the helpers and list the
  value wherever they spell it: loops (`for (let i0 = 0; i0 < v.length; i0++)` spells `i0` and `v` as leaves),
  members, Map and Set entries, index signatures and pattern properties (`for (const pk0 in v)`), the union `as any`
  view, the typed format read (`formatValExpr`, a view), contains loops, property names, dependency calls (the value
  and its `!` view under `typedInput`). Validation errors' path literals stay as they are (built from data, not read
  back).
- **Transition pieces**, all deleted by 5b1e: the raw kind, the text mirror, the bridge node, the twin check. The
  spelling check is a lasting test: its rows grow per piece and 5b1e makes it cover every family.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: re-count the sites below, re-check 5c1a's declaration and 5c1b's reference
   shapes, the override sites, the C26 fix and its tests, the shapes table (probe, then delete it). Fold differences
   into this todo.
2. **Value kind and helpers** with unit tests (each kind's print and reads; a shared leaf under two parents passes
   the tree check).
3. **Walker and context carry values:** frames, current value, setter, overrides (raw values for unconverted
   families), the leaf probe context, lifetime clearing; `CurrentVλl` goes. Twin check and spelling check
   mechanism land (test-only).
4. **Context functions from values:** declaration params and call arguments are values; the trim goes after the
   whitespace check ran clean over the Go suite and the comparison tool.
5. **validate and validateStrict / validateUnionKeys convert;** shared helpers they reach get value forms.
6. **validationErrors converts.**
7. **Proof:** twin check and spelling check clean over the full Go suite; allocation numbers; comparison tool after
   the final rebase.

### Sites (main at `3e82a00`; re-count after parts 3, 4, 5a1, 5c1a to 5c1c)

| Where | Child accessor sets | Accessor reads and overrides | Member builds | Local allocations (some are accessor locals) | Hoists | Spellings (about) |
| --- | --- | --- | --- | --- | --- | --- |
| validate | 11 | 11 | 1 | 20 | 4 (`AsExpression`) | 55 |
| validateStrict, validateUnionKeys | 0 | 3 | 0 | 0 | 0 | few |
| validationErrors | 11 | 9 | 1 | 18 | 0 | 65 |
| walker, emitter, inlining, module, noop types | 2 | about 40 | 0 | 1 | 10 | infrastructure |
| overrides in other families | | 7 (6 swaps + leaf probe) | | | | |

Re-check: find references of the setter, the context and walker accessor fields, the member builder, `NextLocalVar`,
the hoist entry points.

## Tests

- Node package (Go, new): each kind prints today's text (`v.a`, `v['a b']`, `v[0]`, `v[i0]`, `v[k0 as …]!`,
  `(v as T_x).k`, `(v.uni)`, `el0`, an unwrap printing its base); reads, left to right, no repeats (`el0[i1]` →
  `[el0, i1]`; `v['q-i0']` → none; `v.i0` → none).
- Walker (Go, rewritten): the three `wrapAsCtxFn` tests build values (allocated counter passed; lookalike dot and
  quoted names not passed; an empty body hoists nothing).
- C26 pin: `{a: string[], 'q-i0': Map<string,string>}` validate calls the Map's ctx fn with `(v)` only, with the C26
  fix's own tests unchanged.
- Lifetime (Go): the existing family rows, walker kept alive, still pass (no value reachable after `Compile`).
- Tree check: a value under two parents passes; a node spelling a local value's name in its own text fails the
  spelling check (seen failing on purpose).
- Twin check and whitespace check: run over the full Go suite in review, then the whitespace check is deleted; the
  twin check stays (test-only) until 5b1e.
- Every Go test passes (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`); the JS suites pass on a bootstrapped host
  (`pnpm test`).
- Comparison tool, full run after the final rebase: `SAME`, every emit mode and target, warm equal to cold.
- No marker API change: no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output and user-facing behaviour stay the same, and no page or agent doc describes accessors
or context function parameters.

## Fuzzing

None new: output is byte-identical; the comparison tool and the twin check are the oracle.

## Out of scope

- JSON keyed prepare and restore, compact families, format transform, flat unions, JSON shared loops, class
  serializer wrappers, the remaining accessor helpers, formats and the unique key builder taking values: 5b1b.
- JSON clone prepare and restore, unknown keys, `CtxFnParams` and its callers, the clone primitive, the index
  signature and tuple item helpers: 5b1c.
- Parse and parse unions, the throw builders, the dependency call path wrapper, the read-before-unwrap value: 5b1d.
- Typed wire walks; deleting the raw kind, the text mirror, the bridge, `isAllocatedLocal`, the twin check: 5b1e.
- Error paths from values, the parse path pass, param types from local kinds (replacing the prefix rule), extra
  params from walking a hoisted body: 5b2.
- Plain path, trailing `!`, "is this local read", `isSimpleIdentifier`, the `]` check: 5a2.
- Whether validation errors' path literals derive from value steps: not planned (they are built from data, not read
  back).

## Limits

- Until 5b1e, families not yet converted hand the walker raw values: their params still come from the text scan
  (C26-fixed), and their spellings are not leaves.
- Param types in typed output still come from the local's name prefix (5b2).

## Done when

- Accessors on frames, the walker and the emit context are values; only the setter writes the context's accessor;
  `CurrentVλl` is gone.
- Context function params and call arguments are values from the accessor; the `wrapAsCtxFn` trim is gone, after the
  whitespace check ran clean.
- The four validate families build every accessor with the helpers and spell it only as a leaf (spelling check rows
  pass for them).
- The twin check found no disagreement over the full Go suite; the C26 fix's tests and the C26 pin pass.
- No node outlives `Compile` (lifetime rows pass with the walker kept alive).
- Allocation numbers (part 2's protocol) are in the PR description.
- The comparison tool says `SAME` after the final rebase; its summary is in the PR; all Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
