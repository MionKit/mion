---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-21
---

# Generated code as nodes, part 5b1a: accessor values, the walker, the validate and JSON families, formats

## Size

`complex` in the header (the largest one-PR size), but past it by the balance rule (O1): about two `complex` PRs of
work, kept as one PR by the owner's choice (C37). One area (`cachegen/typefunctions` and its `formats` subpackage,
one recorder in the resolver), but it:

- adds the accessor value, a node kind every later part reads (5b1b, 5b2, 5a2), changes how the walker, its frames
  and the emit context hold the current accessor, and moves context function parameters from a text scan to the
  value;
- converts the four validate families (about 2,450 lines, about 120 places that spell an accessor);
- converts JSON keyed prepare and restore, both compact families, format transform, the flat union files, the JSON
  shared loops and the class serializer wrappers (about 170 places that spell an accessor);
- changes the format interface: 42 format methods and the unique key builder take a value (about 260 accessor
  spellings in 22 format files, mechanical).

It can stay one PR because the infrastructure stages come first and every family stage after them is the same
recipe, each commit green with the same output. Output stays byte for byte the same.

Final: `complex`, past it as planned. What shipped differently is in Result, at the end.

## Status

Part 5b1a of the `feature-generated-code-ast` umbrella, phase B. Accessors become values in every family (C15), in
two PRs (C25, C37):

- **5b1a (this todo):** the value design below (written once here; 5b1b, 5b2 and 5a2 point to it), the value type
  and its helpers, walker frames, the emit context, the child accessor setter and every accessor override carry
  values; context functions take their parameters from the value; validate,
  validateStrict, validateUnionKeys and validationErrors convert; then JSON keyed prepare and restore, both compact
  families, format transform, the flat union files, the JSON shared loops, the class serializer wrappers, the rest
  of the accessor helpers, and the format interface (formats and the unique key builder take values). Families not
  yet converted pass a temporary raw text value.
- **5b1b:** JSON clone prepare and restore, unknown keys (every `CtxFnParams` caller, the clone composition
  primitive `safeChildCode`, the prepare clone family's local accessor strings, the index signature and tuple tail
  read helpers); parse and parse unions (the throw builders and the dependency call path wrapper take values and
  print today's placeholder until 5b2; the `#before:` marker becomes the read-before-unwrap value); the typed wire
  walks; last: the raw kind, the context's text mirror and the transition checks go.

Waits for: part 4, 5a1, 5c1 (phase B order, C37: 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e), and for the
separate fix of the context function parameter bug (C26, below), which must be on main first (C31): it was not on main
at `3e82a00`; the coordinator started its own PR on 2026-12-20.

Must not run beside: 5b1b, 5c1, 5b2, 5a2, 5c2 (same walker, emitter and node files), 5d (format error keys and pure fn
types: it edits `formats`), nor any part 3 or 4 still open.

### Todo check (2026-12-22, plan approved by the coordinator)

Checked `de18de6..7d82391`: the only code commits there are part 5c1's own. What changed here:

- C26 is on main: `identifiersIn` uses the TypeScript scanner. Blocker 9 is closed.
- Eight places swap the context's accessor (three in `typed_wire.go`, not one), plus the leaf probe literal.
- `module.go` and `noop_types.go` hand the walker's accessor, always empty there, to a predicate context: they pass
  no value.
- The three validate families are already in `lostFrameFamilies`, and 5c1 removed the hoisted body trim.
- `codenode.Value` is the constant fact, so the value type is `codenode.Accessor`.
- Coordinator's answers: no bridge node (nothing would read its list before 5b1b deletes it); the spelling check for
  `restoreFromJsonMutate`, `compactForJson` and `compactFromJson` moves to 5b1b, as their trees hold text of the union
  throws and the clone helpers; the error path is a node listing its locals, still built from today's data, the
  formats' path argument included; reads are walked, not stored; leaner node building comes first, as its own commit.
- Four families lose frames for one reason (a scriptc class with its own serializer compiles its structural body, then
  drops it): 4, 8, 6 and 4 frames for keyed prepare, keyed restore, compact encode and compact restore over the Go
  suite. They stay out of `lostFrameFamilies`.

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

Every family builds accessors as strings and hands them to the walker or spells them as text, so a tree walk cannot
see what they read. Formats are the same for every family: each format check takes the accessor as a string
(`isEmail(v.a)`), so a format check under a Map key (`k0`) spells the local as text, and 5a2's "is this local read"
would say no and drop a binding that is read.

Tiny examples, after this part (printed text unchanged):

```text
accessor   member(index(member(argument v, "arr"), local i0), "name")   prints v.arr[i0].name, reads [i0]
ctx fn     declaration ctxFn0, params [argument v, local i0], body = the child's node
call       reference ctxFn0 + "(" + v + "," + i0 + ")"                   prints ctxFn0(v,i0)
```

JSON keyed restore of `{d: Date}` today: `v.d = new Date(v.d)` is one string; after this part `v.d` is one member
value listed twice, and the printed text is the same.

## Context

### How accessors work today (main at `3e82a00`; parts 3, 4, 5a1 and 5c1 change the form of bodies, not this)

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
  and remove unknown keys) hoists the child with params =
  `ctxFnParamsFor(w.Vλl)`: the emitter's `Args()` then the scanned allocated locals, first appearance order, no
  repeats; the call passes the same names. `EmitContext.CtxFnParams(accessor)` exposes the same scan to the prepare
  clone family (5 callers); `CreateFnInContext` takes params and args as strings; the parse union group hoists with
  an explicit parameter (`x0: any`, argument = its target). Param types in typed output: the emitter argument's type,
  else a type the emitter recorded for the local (`setLocalVarType`), else a rule on the name's prefix
  (`ctxFnLocalParamType`: `i`, `ci` → number; `k`, `pk` → string).
- **After 5c1:** the hoisted line is a declaration node whose value lists the body; the call is a reference node;
  the factory level is nodes. The params are still a string list.
- **Locals.** `NextLocalVar(prefix)` hands out `prefix + n`, one counter per prefix per walk; the call order fixes the
  names. Of about 60 prefixes, the ones that hold or index the walked value are the accessor locals: loop counters
  (`i`, `ci`, `idx`, `e` where used as an index), for-in keys (`k`, `pk`), elements and entries (`el`, `e`, `x`,
  `item`, `entry`, `me`, `val`, `s`, `m`, `u`, …). Results, flags, regex and helper names (`res`, `r`, `ok`, `reKey`,
  `pnFn`, `ccMode`, …) are not accessors.
- **Shapes found.** Over the typefunctions Go suite (977 tests), the accessors set on frames are: the argument `v`;
  dot members; quoted members (`v['a']`); fixed indexes (`v[0]`); indexes by a local (`v[i0]`, `v[k0]`, `v[e0]`);
  an index by a TS-only view of a local (`v[k0 as \`${number}\`]!`); TS-only non-null (`v.a!`); TS-only casts in
  TS-only parens (`(v as T_x).k`); JS parens with a TS-only cast (`(v.uni as any)`); plain JS parens (`(v.uni)`);
  locals and members of locals (`el0.name`, `me0[1].name`). Elsewhere a tuple tail read indexes from the end
  (`v[(v.length - 2)]`): the JSON keyed and format transform families here, the clone families in 5b1b. Re-check: log
  each accessor the setter receives, run the package tests, delete the probe.

### How the JSON keyed, compact, format and flat union families build accessors today

- **JSON keyed prepare and restore** (`json_prepare.go`, `json_restore.go`): properties via the member builder, then
  the child setter; index signatures (`v[k0]`), Map and Set entries (`e0`), tuple slots through the tuple model's
  index (a fixed position or, after a rest, `(v.length - n)`), the accessor copy for class getters
  (`v = {...v, id: v.id}`), the inherited-name read (`requiredAnyRead`), presence tests, and the leaf probe context
  (stage 4 sets it through the setter).
- **Compact families** (`json_compact.go`, `json_compact_restore.go`): wire slots by member name or position, the
  compact entry loop; the encode calls the clone primitive (`safeChildCode`, converted in 5b1b).
- **Format transform** (`formattransform.go`): properties, array elements (`indexedElement`), tuple slots, the
  format's own transform method (`EmitFormatTransform(annotation, v, nil)`).
- **Flat unions** (`union_flat.go`, `union_flat_compact.go`, `union_flat_layout.go`): merged properties, the
  discriminator read, the tagged pair decode with its in-place unwraps (`const dec0 = v[0]; v = v[1];` and the same
  on a member, `sub0`), throw sites (`unionDecodeThrow`, `unionIndexThrow`, including the `#before:` site).
- **JSON shared loops** (`json_shared.go`): the array element loop (`i0`, `v[i0]`).
- **Class serializer wrappers** (`class_serializer.go`): the instance local (`ci0`) and member copies.
- **Accessor helpers** (`accessors.go`): the presence tests by name, the `in` test, the inherited-name read, the
  accessor copy, the own-enumerability guard. Stage 6 gives value forms to the member builder and the two presence
  tests validate reaches.
- **Formats** (`typefunctions/formats`): the format interface (`EmitValidateCheck`, `EmitValidationErrorsCheck`,
  `EmitFormatTransform`; since 5c1 they return nodes) takes the accessor as a string, as do the format context's
  unique items hooks (`TypedUniqueItemsCheck`, `UniqueItemsHelperArg`), served by the unique key builder
  (`unique_key.go`), whose arrow parameters (`uk0`, `uv0`) are its own locals. Callers: validate and validation
  errors (converted in stages 6 and 7: they pass the value's print until the formats stage), parse (5b1b),
  format transform (here), the resolver's mock site check (`compiler/resolver/mock_site_checks.go`, passes `"v"`),
  the format error key scan's scratch context (unless 5d removed it), and about 75 calls in about a dozen test files.
  Format locals (`ccMode0`, `reFmt0`) are not accessors.

### Decisions that bind this part

- Phase B rule: output byte for byte the same; part 1's comparison tool is the proof after the final rebase (C10).
- C15 / C25: accessors become values; each value knows its text and the locals it reads; ctx fn params come from the
  value; hoisted functions use 5c1's declaration and reference nodes.
- C31: `ctxFnParamsFor` folds into the raw kind here and goes in 5b1b; `CtxFnParams` goes in 5b1b (its last caller);
  `identifiersIn` moves beside the parse path pass in 5b1b and 5b2 deletes it; the param type prefix rule
  (`ctxFnLocalParamType`) stays through both 5b1 pieces, 5b2 gives param types from local kinds. The setter that
  writes raw values for validate helpers running inside other, unconverted families (Blocker 1) is a named exception
  to C2. Formats and the unique key take values here (stage 13; it moves whole to 5b1b if the plan review sizes it
  too big for this PR).
- C26: the quoted-key parameter bug is fixed on main by its own PR; this part waits for it to merge (C31) and every
  5b1 piece keeps its tests green.
- C2 / C16: a shared helper gets its value form with the first stage that reaches it; the old string form stays as a
  one-line printing wrapper for unconverted callers and is deleted by the stage or piece that removes its last
  caller.
- C37: the owner's choice, two 5b1 PRs; this one holds the walker, validate, JSON keyed, compact, format transform,
  flat union and format stages.
- Part 2's lifetime rule (as 5c1 restated it: no node outlives one entry render); measure allocations with part 2's
  protocol.
- Owner (2026-12-19): facts are not passed down by hand; they live on nodes.
- Repo rule "a removed thing leaves no trace".

### The value design (binding for 5b1a, 5b1b, 5b2 and 5a2)

**A value is built once, where the emitter writes the accessor, never changes, and prints as a shared leaf node whose
text is set when it is built.** The type is `codenode.Accessor`: one allocation holding the leaf node and its facts.
Every place the emitter spells the accessor in output lists that leaf as a child
(one value can sit under many parents). Each value knows its text; the locals it reads are walked
from its base and index when asked, left to right, no repeats.

| Kind | Prints | Reads | Built by |
| --- | --- | --- | --- |
| argument | an emitter argument's name (`v`, `pth`, `er`) | nothing | the walker, one per emitter argument, at walk start |
| local | its allocated name | itself | the local helper: prefix, local kind, binding |
| member | base + `.name`, or base + `['name']` for an unsafe name | the base's | the member helper (today's `propertyAccessor` rule) |
| index | base + `[` index `]` | the base's, then the index's | the index helper: a fixed position, a value (a local or a view of one), or "from the end" (`(base.length - n)`) |
| unwrap | the base's text | the base's | the unwrap helper: an in-place `x = x[1]` adds a `[1]` path step |
| read before unwrap | the base's text | the base's | the unwrap: the base as it was before that unwrap ran (5b1b) |
| view | fixed text around the base: TS-only `!`, TS-only ` as T`, TS-only or JS parens | the base's | the view helper; adds no path step; the text keeps its TS-only marks |
| raw (temporary) | the text an unconverted family gave | today's scan of that text | the string forms of the setter and helpers, built only when asked for; deleted in 5b1b |

- **Local kinds** (recorded now; 5b2 prints paths from them): index counter, for-in key, element. A local's binding
  is the value it holds (`el0` ← `v.arr[i0]`), or the collection it iterates (a for-of element), or none (a
  counter). Allocation order does not move: the local helper allocates its name exactly where `NextLocalVar` is
  called today. Names that are not accessors stay plain `NextLocalVar` strings.
- **Reads** are the local values spelled in the value's own text: a local reads itself, not its binding (`el0` reads
  `[el0]`, the same answer as today's scan, which never looked through a binding). Arguments are not locals.
- **Raw values** compute their reads when asked, with today's scan (identifiers outside dot names, kept if
  allocated, scanned at hoist time as today, C26 fix included), so a raw value gives exactly today's params.
- **Where the type lives.** The value is a node kind in the node package, beside 5c1's declaration and reference,
  built the way 5c1 built those (its facts on the value, not on every node). The formats package can then take
  values (stage 13).
- **How later parts read it.** 5b2: path = walk from the value to its root (argument `$`, member `.name`, fixed index
  `[n]`, index by a local = a dynamic piece, unwrap `[1]`, a local follows its binding, anything else unknown =
  `undefined`); a ctx fn declaration keeps its params as values, so 5b2 adds params by walking the body. 5a2: plain
  path = only argument, member and fixed index steps; trailing `!` = the outermost step is the TS-only non-null view;
  "is this local read" = a walk for a value leaf whose reads include it; the `]` check = the last printed step is an
  index or quoted member; bare name = an argument or local with no step.

### Why the formats are in this part

The format interface must take values before 5a2 (Map key and value checks, typed walks) or 5a2 drops read bindings.
This part holds format callers (validate, validation errors, format transform). Rejected: 5b1b (typed wire plus every
deletion); leaving it to 5a2 (5a2 would grow to `complex` and the hole would live through 5b2). If the plan review
sizes the formats stage too big for this PR, it moves whole to 5b1b (C31).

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
- **Converting every family in one PR.** About 1,000 spellings in 30 files: far past `complex` (C25 split it; C37
  made it two PRs).
- **Switching all `ctx.Vλl` readers to the value at once.** About 60 reads in families converted in later stages or
  in 5b1b; C2 forbids editing a sibling family ahead of its stage. A text mirror serves them until 5b1b (Design).
- **Param types from the local's kind now.** Today's rule is by name prefix and gives `number` only to `i` and `ci`
  counters; a kind rule would annotate other counters (`idx0`, `e0`) that print no type today: output change. The
  prefix rule stays; 5b2 replaces it together with the parse path pass's own type rule.

## Blockers

1. **Unconverted code reads and writes the accessor as text.** Solution: the context holds the value plus a text
   mirror (its print), and one setter writes both. Every write goes through it: the pooled context constructor, the
   accessor overrides (the eight swaps and `looseFrame`) and the leaf probe literal, all converted in stage 4, passing
   raw values where the family is unconverted. The nine edits in parse union, parse union group, typed wire and JSON
   keyed prepare files are required, not ahead of time: validate helpers run inside those windows (`containsLoop`,
   the union keys assertion, the leaf probe calls the validate emitter) and must read the right value (a named
   exception to C2, C31). Unconverted reads keep reading the mirror unchanged. Re-check: find every write of the
   context's accessor field; after stage 4 only the setter writes it.
2. **Shared helpers validate reaches first** (wherever they live): the member and index builders (today
   `propertyAccessor` and the inline `[`…`]` glue), the presence and absence tests, the dependency call builder and
   its path tracked form (`emitDepCall`, `emitPathTrackedDepCall`, `depValExpr`), `formatValExpr` (a view),
   `containsLoop`'s loop shape, the strict key count (in the unknown keys shared file), the validate union keys
   assertion. Solution: value forms in stage 6; the string forms stay as one-line wrappers that wrap their input in a
   raw value (C2), deleted by the stage or piece that removes the last caller.
3. **Converted code calling a helper that still takes text** (validate's format checks until stage 13; the clone
   primitive and the throw builders until 5b1b). Solution: the helper gets the value's print and its text goes in as
   text. No node lists what that text spells: nothing reads it before 5b1b converts those helpers.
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
6. **Params must not move.** Solution, in review only: a twin check (a test-only hook) compares, at every hoist, the
   params from the value with today's scan of the value's print (C26 fix included); the full Go suite runs with it.
   Any disagreement stops the build: it is either a missed value (fix the site) or a C26-shaped case (report to the
   coordinator). The hook stays in test code while raw values exist and goes in 5b1b.
7. **A spelling left as text** (the "hole" 5a2 fears: text that spells `el0` with no leaf, so a tree walk says "not
   read"). Solution: a test-only spelling check, run by the tree check hook: in a converted family's tree, a node's
   own text (children masked, as the tree check already masks them) never spells a local value's name outside
   quoted strings. Rows per family; each family stage adds its rows
   (formats under a converted family included); 5b1b runs it on all, `restoreFromJsonMutate`, `compactForJson` and
   `compactFromJson` included. This is the guarantee 5a2 asked the 5b1 pieces
   for.
8. **Speed.** One value per accessor built and one child entry per spelling, where today a string is concatenated.
   Part 2 found child list appends are 31% of the tree's extra objects. Solution: measure with part 2's protocol
   (base = main, head = this part; `BenchmarkRender/all` allocs/op and B/op, `validate-ms/op`, benchstat over 10
   rounds) and write the numbers in the PR. If validate's allocations grow by more than part 2's node cost (+7%),
   ask the coordinator before merge (C31: the coordinator decides only past +7%). 5b1b does not re-measure; 5b2
   measures the gain.
9. **The C26 fix may still be open.** Solution: this part starts after it merges and rebases on it; its tests run
    unchanged, and the twin check compares against the fixed scan.
10. **Throw builders are 5b1b's.** The flat union decode throws (9 sites, one with the `#before:` marker) keep
    calling the string builders; 5b1b gives the builders value forms and converts these
    sites. The unwrap values themselves are built here (the decode writes them).
11. **The clone functions are 5b1b's.** The compact families call them at 14 places with a string; they pass the
    value's print until 5b1b converts the functions and these calls.
12. **The tuple index is shared** (format transform, keyed prepare and restore here; parse and clone restore in
    5b1b). Solution: the index helper's "from the end" form (`(v.length - n)`, reads the base) is built in stage 8,
    the first stage reaching it; the string form stays for parse and clone until 5b1b.
13. **Formats spell the accessor about 260 times.** Solution: each format method takes the value and lists it as a
    child wherever it writes it today (with 5c1's node builder, a text piece split around a value child). The two
    unique items hooks take the value too; the unique key builder's own arrow parameters become local values
    (element kind, no binding the walker tracks). Readers outside the families (mock site check, scratch context,
    format tests) build an argument value `v`. Parse's call passes a raw value until 5b1b.
14. **5d edits `formats`.** Never beside it; whichever lands second rebases; a 5d test calling a format method passes
    an argument value.

None other found. Checked: no marker API change (no paired `getRunTypeId` tests); no kind switch changes (visitor
rule untouched); the disk caches store rendered text only (no `FormatVersion` change); no docs page names accessors
or the format interface; the parse path pass still reads printed text (5c1 prints declarations before it,
unchanged).

## Design

### End state of this part

- **The value kind and helpers** in the node package (table above): argument, local, member, index, unwrap, view,
  raw; the read-before-unwrap variant is added by 5b1b. Each prints its fixed text and lists nothing (a leaf); reads
  are walked when asked.
- **The walker** builds argument values at walk start, holds the current value on frames and as its current
  accessor, adopts the parent's child value on push, restores on pop, zeroes popped slots and drops everything at the
  end of `Compile`. `looseFrame` takes a raw value for its temporary.
- **The emit context** holds the value and its text mirror, written only by the setter; the child setter takes a
  value (the string form wraps a raw value; after this part only clone and parse call it, until 5b1b).
  `InlineContext.CurrentVλl` has no caller today and goes.
- **Context functions** are 5c1's declaration node with params as values (the argument values, then the value's
  reads not already present) and 5c1's reference call listing the same values as arguments. Param types follow
  today's rule (argument type, recorded local type, name prefix rule). The explicit-parameter hoist (parse union group) takes values for its parameter and argument; its caller
  passes raw values until 5b1b. `ctxFnParamsFor`'s scan becomes the raw kind's reads; `CtxFnParams` stays as a
  string wrapper for the prepare clone family until 5b1b removes its callers.
- **validate, validateStrict, validateUnionKeys, validationErrors** build every accessor with the helpers and list the
  value wherever they spell it: loops (`for (let i0 = 0; i0 < v.length; i0++)` spells `i0` and `v` as leaves),
  members, Map and Set entries, index signatures and pattern properties (`for (const pk0 in v)`), the union `as any`
  view, the typed format read (`formatValExpr`, a view), contains loops, property names, dependency calls (the value
  and its `!` view under `typedInput`). Validation errors' path literals stay as they are (built from data, not read
  back).
- **JSON keyed prepare and restore, both compact families, format transform, the flat union files, the JSON shared
  loops and the class serializer wrappers** build each accessor with the value helpers and list the value wherever
  they spell it: members, quoted members, index signature reads, Map and Set entries, tuple slots (fixed and from the
  end), array elements, merged union properties, the discriminator read, the unwraps (unwrap values), the class
  serializer's instance local, the accessor copy, the inherited-name read.
- **The remaining accessor helpers** have value forms; their string forms stay only while a 5b1b family calls them.
- **The format interface and the unique items hooks** take a value; every format lists it as a child; the unique key
  builder's parameters are local values. Validate and validation errors pass their value directly, parse passes a raw
  value.
- **Spelling check rows** cover every family converted here and the formats (format nodes under a converted family).
- **Transition pieces**, all deleted by 5b1b: the raw kind, the text mirror, the twin check. The
  spelling check is a lasting test: its rows grow per family and 5b1b makes it cover every family.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Check the spec** against the merged main (the Todo check above).
2. **Leaner node building:** a glued node keeps its texts and children in one list, a constant piece copies nothing,
   so the new values are paid for.
3. **The value type:** the kind, its helpers and unit tests; the tree check re-spells every value, scans its text for
   its locals, compares hoist params with today's scan, and finds a local spelled as text.
4. **The walker holds values:** frames, current value, one setter, the overrides, the leaf probe context, lifetime
   clearing; `CurrentVλl` goes.
5. **Hoisted functions take values** as parameters and arguments.
6. **Validate:** the three families and the shared helpers they reach.
7. **Validation errors:** the three families, with the error path as a node listing its locals.
8. **Shared field helpers:** the rest of the accessor helpers, the tuple index, guards as nodes.
9. **JSON keyed:** prepare, restore, the shared loops, the class serializer wrappers.
10. **Compact:** both families; the clone primitive still gets text.
11. **Flat unions:** the unwrap values included; the throws still get text.
12. **Format transform.**
13. **Formats and unique key:** the interface and the unique items hooks take values; parse passes a raw value; the
    mock site check, the scratch context and the format tests pass an argument value.
14. **Proof:** the four checks clean over the full Go suite; memory numbers; comparison tool after the final rebase.

### Sites (main at `3e82a00`; re-count after parts 3, 4, 5a1 and 5c1)

Walker and validate families:

| Where | Child accessor sets | Accessor reads and overrides | Member builds | Local allocations (some are accessor locals) | Hoists | Spellings (about) |
| --- | --- | --- | --- | --- | --- | --- |
| validate | 11 | 11 | 1 | 20 | 4 (`AsExpression`) | 55 |
| validateStrict, validateUnionKeys | 0 | 3 | 0 | 0 | 0 | few |
| validationErrors | 11 | 9 | 1 | 18 | 0 | 65 |
| walker, emitter, inlining, module, noop types | 2 | about 40 | 0 | 1 | 10 | infrastructure |
| overrides in other families | | 7 (6 swaps + leaf probe) | | | | |

JSON, compact, format transform, flat unions and formats:

| Where | Child accessor sets | Context accessor reads | Member builds | Local allocations (some accessor locals) | Spellings (about) |
| --- | --- | --- | --- | --- | --- |
| JSON keyed prepare | 4 | 5 | 2 | 3 | 30 |
| JSON keyed restore | 3 | 2 | 1 | 4 | 45 |
| compact encode / restore | 0 | 2 / 3 | 1 / 1 | 2 / 1 | 8 / 13 |
| format transform | 4 | 2 | 1 | 2 | 13 |
| flat union files | 5 | 0 | 4 | 2 | 32 (plus 9 throw sites, 5b1b) |
| JSON shared loops | 1 | 0 | 0 | 1 | 7 |
| class serializer | 0 | 0 | 2 | 1 | 14 |
| accessor helpers | | | 2 | | 7 |
| formats (22 files) and unique key | | | 1 | 6 (unique key) | about 260 + 25 |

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
- Go unit tests per family, existing expectations unchanged; new pins where a value matters: a tuple slot after a
  rest (from-the-end index), a quoted property in keyed restore (`{'a b': Date}`), a flat union tagged pair (unwrap
  value printing its base), a class getter copy.
- Formats: the existing format tests pass an argument value, expectations unchanged; one test per format family
  shape (string, numeric, datetime, structural) asserts the check lists the value it was given.
- Lifetime (Go): the existing family rows, walker kept alive, still pass (no value reachable after `Compile`).
- Tree check: a value under two parents passes; a node spelling a local value's name in its own text fails the
  spelling check (seen failing on purpose, on a deliberately text-spelled local).
- Spelling check rows for every family converted here, except the three 5b1b adds, and for formats under validate.
- Twin check: runs over the full Go suite and stays (test-only) until 5b1b.
- Every Go test passes (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`); the JS suites pass on a bootstrapped host
  (`pnpm test`).
- Comparison tool, full run after the final rebase: `SAME`, every emit mode and target, warm equal to cold.
- No marker API change: no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output and user-facing behaviour stay the same, and no page or agent doc describes accessors,
context function parameters or the format interface.

## Fuzzing

None new: output is byte-identical; the comparison tool and the twin check are the oracle.

## Out of scope

- JSON clone prepare and restore, unknown keys, `CtxFnParams` and its callers, the clone primitive, the index
  signature read helpers: 5b1b.
- Parse and parse unions, the throw builders (the flat union throw sites included), the dependency call path wrapper,
  the read-before-unwrap value: 5b1b.
- Typed wire walks; deleting the raw kind, the text mirror, `isAllocatedLocal`, the twin check: 5b1b.
- Error paths from values, the parse path pass, param types from local kinds (replacing the prefix rule), extra
  params from walking a hoisted body: 5b2.
- Plain path, trailing `!`, "is this local read", `isSimpleIdentifier`, the `]` check: 5a2.
- Whether validation errors' path literals derive from value steps: not planned (they are built from data, not read
  back). Here they only become nodes listing the locals they spell.
- The class handler module's fixed helper body (`data`, `instance`): not a walk accessor; stays as is (phase C, 7h,
  may type it).

## Limits

- Until 5b1b, the clone, unknown keys, parse and typed wire families hand the walker raw values: their params still
  come from the text scan (C26-fixed), and their spellings are not leaves.
- The flat union throws and the compact families' calls into the clone families still get text until 5b1b, so the spelling check starts
  there for `restoreFromJsonMutate`, `compactForJson` and `compactFromJson`.
- Parse's format calls pass raw values until 5b1b.
- Param types in typed output still come from the local's name prefix (5b2).

## Done when

- Accessors on frames, the walker and the emit context are values; every write of the context's accessor sets text
  and value together (`atText`, `atAccessor`); `CurrentVλl` is gone.
- Context function params and call arguments are values from the accessor.
- The four validate families and the JSON keyed, compact, format transform, flat union, JSON shared loop and class
  serializer families build and spell accessors only through values. Spelling check rows pass for validate,
  validation errors, keyed prepare and format transform; 5b1b adds `restoreFromJsonMutate`, `compactForJson` and
  `compactFromJson`, whose trees hold the text of the union throws and the clone helpers.
- The format interface and the unique items hooks take values; no format spells an accessor as text.
- The twin check found no disagreement over the full Go suite; the C26 fix's tests and the C26 pin pass.
- No node outlives `Compile` (lifetime rows pass with the walker kept alive).
- Allocation numbers (part 2's protocol) are in the PR description.
- The comparison tool says `SAME` after the final rebase; its summary is in the PR; all Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Result

Shipped as designed, except:

- **Commits.** Stages 6 to 12 landed as one conversion commit: the families share helpers whose parameters change type,
  so none of them builds alone.
- **No single setter.** The context's accessor is assigned where it changes, always through `atText` or `atAccessor`, so
  its text and its value cannot part.
- **The tuple item cast** takes and returns a value already: the typed validate families reach `castTS`.
- **`Accessor` is 88 bytes (a 96 byte allocation), `Node` stays 48.** The fact a glued node with its own print needs moved to the node's rare
  facts, and the walker builds an argument value the first time it is asked for.
- **A guard is a node.** The class and wire guards the main families share return nodes, so a guard lists the value it
  tests; two guards are equal when they are built from the same pieces.
- **`accessorOf(text)`** gives a text family the context's own value when the text spells it, else a raw value. It goes
  with the raw kind (5b1b).
- **The unwrap throws of the flat unions** still get text, as planned.
- **A view keeps no wrapper text.** `StepView` does not say if it is a `!`, a cast or parentheses; 5a2 adds that.

Found on the way, fixed here in their own commits:

- The JSON content check with base64 wrote `s` over its own code when the checked value's name starts a word in it
  (`stob(a)` for `atob(a)`). Reached only by a value named so, which no walk builds today; a test pins it.
- Untyped output worked out the TypeScript type of every hoisted parameter, then dropped it.
- Five helpers had no caller.

Proof:

- **Tree checks over the Go suite:** every accessor prints what its steps say, every hoisted function
  that takes its parameters from an accessor takes the ones a scan of its text finds, and no text of the eight checked families spells a local. Each check was seen failing.
- **Values are freed:** taking out any one of the four clearing steps (popped frame, pooled context, arguments, current
  value) leaves over 160 trees reachable in the lifetime test.
- **Formats:** every registered format, over every sample, lists the value and the path it was given.

Numbers:

- **Output comparison**: `SAME` on all 32 runs, base 7d82391.
- **Lost frames**: the 12 listed families lose none. The other keyed and compact families lose the structural body of a
  scriptc class with its own serializer, as on main: 4 of 14,162 frames in `prepareForJsonMutate`, 8 of 17,030 in
  `restoreFromJsonMutate`, 6 of 11,083 in `compactForJson`, 4 of 11,740 in `compactFromJson`.
- **Memory and time**, 10 interleaved rounds, main vs branch (Intel Xeon 2.10GHz, 4 cores): `BenchmarkRender/all` B/op
  3.331Mi to 2.524Mi (-24.24%), allocs/op 22.93k to 21.09k (-8.05%), time -11.11%; `BenchmarkRenderParallel` B/op -23.94%,
  allocs/op -7.86%, time -8.62%; validate's own time -40.72%; peak-live not significant for `all`, -37.74% for `validate`;
  cold and warm scans unchanged. The values alone cost about +1.3% B/op; the untyped parameter types no longer worked
  out pay for it many times over.
- **Tried and left out**: the pending text of a builder as a plain string, 28 lines less, allocs/op +4.17%.
