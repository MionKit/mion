---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 5b2: error paths built from accessor values

## Size

`complex`, and it stayed so. It crosses every family that throws a parse error or wraps a dependency call (parse, the
three JSON restores, the union helpers they share), gives every loop counter its start and every local a path can
reach its exact source, adds the hoisted function's extra parameters as a walk of its nodes, and deletes the text pass that is 45% of
the render benchmark.

## Status

Umbrella part 5b2 (phase B). Waits for parts 4, 5a1, 5c1 and both 5b1 pieces (5b1a, 5b1b).
Phase B order (C37): 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e. Must not
run beside any 5b1 piece or 5a2 (same files: the typed walks, the union helpers, `emitter.go`, the walker). It
follows the value design written in
[part 5b1a](part-5b1a-accessor-values-walker-validate-json.md) (C25, C31).

## Todo check

Checked against main at 84ac8b4. Same scope, size and order. What differed from the plan as first written, all folded in
below:

- The wrong merged-prop path (`'$.a[1]'`, C28) and the wrong positional origin (`$[1][0]` for `$[1]`) were both already
  right on main, each by a patch inside the text pass. Their tests stay, the patches are replaced by values.
- A path cannot be final text when its throw is built: three emitters name their loop counter after the child is built.
  Naming it earlier renumbers locals, so the output changes. The path is written on first print instead, by a walk that
  only reads the value.
- The typed wire walks printed a child during the build to ask whether it reads a local. A node keeps its print, so an
  inner path would freeze too early: that check (`spellsLocal`, planned in 5a2) moved here.
- The step for "read before the unwrap" had one reader, the text pass: a value before an unwrap is just the value.

## Problem

A parse error says where the bad value sits: `utl.invalid('string','$.arr['+i0+'].name',utl.kindOf(el0.name))`.
The emitter that writes `el0.name` knows nothing about `$.arr[i0]`: `el0` is a local bound earlier, maybe in
another hoisted function. So today every throw writes a placeholder (`\x00path:el0.name\x00`), and after the body is
finished a text pass rebuilds every local's binding from the printed code with seven regexes and a hand parser,
then follows `el0 → v.arr[i0] → v` to print the path. A second text pass adds parameters to hoisted functions whose
paths read a loop index they do not have (`i0?: number`) and appends the argument to every call by string surgery.

After 5b1b every accessor is a value that knows its kind, its base and what a local holds. The path is a walk from the
value to its root. The text passes have nothing left to do, cost 45% of `BenchmarkRender/all`, and get several paths
wrong today (below).

## Context

### How paths work today (main at eff0b4c)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- **Spelling.** scriptc's: `$` for the function's argument, `.key` for a property (even an unsafe key prints bare,
  unescaped from the JS literal), `[n]` for a fixed index, `[`+i+`]` for a loop counter, `.`+k for a for-in key.
  Each function has its own `$`; a dependency call wraps the callee's error with `utl.atPath(de0,'$.map')` so the
  paths compose at runtime.
- **Who throws.** About 106 `throwInvalidAt` calls (parse.go 41, typed_wire.go 40, parse_union.go 12,
  typed_wire_union.go 8, parse_union_group.go 2, typed_wire_compact.go 2), union_flat.go's index and cold throws
  (shared by the restore families), parse's bad-key throw, and the dependency path wrapper (`wrapDepCallPath`, called
  once from the walker's dispatch for every family with the `prefixesDepPath` option: parse, JSON restore, JSON
  clone restore, compact restore). Almost every site passes the current accessor string (`v`, 84 of them); the rest
  pass a local (`entryVar`, `objVar`, `srcVar`, `wire`), `accessor+"["+kVar+"]"`, `swVar+"[0]"` or the
  post-constraint `target`.
- **The text pass** (`parse_path.go`, about 620 lines, driven by the walker's `resolveParsePaths` after `Finalize`):
  - `collectBindings` scans the body and every context item for `let|const name[: T] = <expr>`; `objectCopy` turns
    `{...x}` into x; `collectMemberBindings` binds `obj.key = <expr>` on an object built `{}` (positional union
    member), records the object's origin array (`indexedSlot`), and records in-place unwraps (`inPlaceUnwrap`:
    `const sub0 = p0[0]; p0 = p0[1];`, and `subWrapValue`: `obj.key = sw0[1]`) with the reader local, in text order.
  - `pathPieces` follows a root through the bindings (depth cap 32), adds `[1]` for every in-place unwrap of a prefix
    (only those before a `#before:` reader when the site marked one), strips casts, parens and `!`.
  - `pathExpr` folds static pieces into quoted strings; a dynamic bracket is a for-in key (`forInKey` regex over all
    sources) → `.`+k, else `[`+x+`]`; it returns the identifiers each dynamic piece reads.
  - `passPathReads`, a fixpoint over the context items: for each hoisted function (`ctxFnDef` reads
    `const NAME = function(PARAMS)`), the identifiers its paths read that are neither params nor declared in it
    (`ctxFnScope`: params, `collectBindings`, `loopBinding` regex) become params: `addParam` appends
    `id` + tsMark `?: number|string|any` + tsMark, the type found by searching all sources for `let id = 0` (number)
    or `for (const id in ` (string), else any. `addCallArg` appends `id` to every call of that function in the body
    and in every other item, and adds `id` to that item's reads, so callers pass it on.
  - The mark around the extra param's type is written unconditionally (raw `tsMark`, not `tsAnn`), as today.
- **What the 5b1 pieces give this part (C25, [part 5b1a](part-5b1a-accessor-values-walker-validate-json.md)).** Each
  accessor value is built once where the emitter writes it, never changes, prints as a shared leaf with its text set
  when built. Kinds: argument; local (a `NextLocalVar` name, with its kind: index counter, for-in key or element, and
  its binding); member (`.name` or `['name']`); index (`[3]` or `[i0]`); unwrap (same text as its base, adds a `[1]`
  path step; a "read before unwrap" variant replaces the `#before:` marker); TS-only view (`!`, ` as T`, parens: no
  path step). Each value knows its text and the locals it reads, left to right. Hoisted ctx fns are 5c1 declaration
  nodes whose params are values; calls are reference nodes. 5b1b makes the throw builders and the dependency path
  wrapper take values while still printing today's placeholder from the value's text (with the before-unwrap reader
  where the site had a marker), so the text pass keeps working until this part. 5b1b makes every hoisted function take
  its params from a value and moves `identifiersIn` beside the parse path pass, its last caller; this part deletes
  `identifiersIn` (C31). The param type prefix rule (`ctxFnLocalParamType`) is still there after 5b1b: this part
  replaces it (C31).
- **What 5c1's factory stages left for this part (C29):** pieces the parse path pass rewrote go under the factory as text leaves
  holding the rewritten text (the text-leaf fallback). That fallback goes with the parse path pass here, and every
  factory child is a node.
- **What 5c1's declaration stages left for this part:** the walker prints every declaration once where the pass runs today, runs the pass
  over those prints (all declarations as binding sources, kept or not), and keeps the final texts. That print-then-
  patch step goes here.

### Decisions that bind this part

- Phase B rule: output byte for byte the same, proven by part 1's comparison tool after the final rebase (C10),
  except paths the text pass gets wrong today: corrected known paths and corrected unknown paths are accepted, each
  named in the PR (C15, C28).
- C28: the merged-prop `'$.a[1]'` path is fixed on main by its own PR before this part (missing before-unwrap
  marker); this part keeps its test green. The loop counter `number` / `any` quirk stays, on the umbrella's kept list.
- C29: the text-leaf fallback for pieces the parse path pass rewrote (5c1) goes with the pass, in this part.
- 5b1a (coordinator, 2026-12-22): the validation errors path is already a node listing the locals it spells
  (`[...pth,'arr',i0]`), built from the walker frames' path data and taken by the format methods. Start from that
  node; it stays on that data, no value steps needed.
- C31: `identifiersIn` and the `ctxFnLocalParamType` prefix rule go here; param types come from local kinds.
- C15: path steps on values; throws and the dependency path wrapper hold the value, and their path is written on first
  print by a walk that only reads it; loop emitters declare loop variables with their kind; hoisted functions get extra params
  by walking their body; `parse_path.go` goes except the throw builders; `addParam`, `addCallArg`, `ctxFnDef`,
  `ctxFnScope`, `collectBindings` and its regexes, `passPathReads`, `resolveParsePaths` go. 5b2 measures with part 2's
  protocol.
- C13: a throw pasted as text into a parent's piece is invisible to a tree walk; every throw is a listed child.
- Owner's rule (2026-12-19): no regex or text search on generated code. Tests may read printed text.
- Rejected by the owner (umbrella): passing facts by hand on the walker or merging `Uses` on every glue line; facts
  live on nodes.

### Facts gathered (re-check each on the merged main)

- **Speed.** Part 2's base profile of `BenchmarkRender/all`: the parse path pass 44.7% of CPU (≈ 8.7 ms per op);
  suite build 0.88% (`code`) / 0.46% (`ts`). Re-read with `go tool pprof -top -cum` on a render profile: the cost is
  almost all regex backtracking in `collectMemberBindings` (`memberAssignment`, `inPlaceUnwrap` over every body and
  item). `passPathReads` alone is about 3%: it parses every hoisted function's scope even when no path is present.
- **Unknown paths print today** (expected zero; not zero). A probe that logs every `pathExpr` that falls to
  `undefined`, over `go test ./pkg/cachegen/typefunctions/...` (15 hits), plus a search of a part-2-era run-types
  suite build (`,undefined,utl.kindOf(`, 4 entries, each in both the code string and the typed factory):
  - Typed-input parse post-constraints (format, contains, pattern props, prop names) run on the built result
    (`a0 = new Array`, `s0 = new Set()`, `m0`, `d0 = new Date(…)`, `r0 = {id:v.id}`, `res0 = BigInt(…)`), whose
    binding has no accessor root. Corpus: `formattedArray`, `formattedMap`, `formattedSet` on `$`, `nativeDate` on
    `$.joined`. Go fixtures: pattern-prop checks `r0[pk0]` on a rebuilt keyed object. Right paths: the input value's
    path (`'$'`, `'$.joined'`); a key on the rebuilt object reads `'$.'+pk0`.
  - Typed discriminated union restore in a typed walker: the object local's annotation
    `Exclude<W_ud, string | number | boolean | null>` holds a comma, so `collectBindings` skips `obj0` and every throw
    under the narrowed member local (`om0`, `om0.k`, `om0.x`) prints `undefined` (Go fixtures in the typed wire union
    tests; not in that corpus). Right paths: `'$'`, `'$.k'`, `'$.x'`.
  - No `utl.atPath(deN,undefined)` and no `,undefined,'string')` seen.
  - Re-check: count `,undefined,utl.kindOf(`, `,undefined,'string')` and `utl.atPath(` followed by `undefined` in the
    comparison tool's output on main.
- **A wrong known path prints today** (fixed on main by its own PR before this part, C28; kept here as the shape the
  values must keep right). The merged-prop sub-wrap restore (`mergedPropRestoreCode`): `if (pair) {const
  sub0 = v.a[0]; v.a = v.a[1]; …} else {throw utl.invalid('union','$.a[1]',utl.kindOf(v.a))}`. The cold throw sits
  where `v.a` was not unwrapped, but the site passes no before-unwrap marker, so the pass counts the unwrap: `$.a[1]`
  instead of `$.a`. Corpus: 4 entries (`$.a[1]` 3 times, `$.v[1]` once, both forms). The paired union restore's own
  cold throw does pass the marker and is right. Re-check: search the output for `} else {throw utl.invalid('union',`
  with a `[1]'` path whose `kindOf` argument has no `[1]`.
- **A wrong origin (confirmed by the coordinator).** Compact parse of an undiscriminated object union copies
  positional slots into an object built empty; the rebuilt object stands at the array its first slot came from
  (`indexedSlot`). When the first slot is sub-wrapped, its slot is `sw0[1]`, so today's resolver takes the sub-wrap
  local as the source array and the whole object resolves to `$[1][0]` instead of `$[1]`. Unreachable at run time
  today (every member runs in a try block that throws `expected union at $`), so no output shows it. This part pins
  it and fixes it: the value walk resolves the whole object to `$[1]` (rebuilt object base = the wire array, Design),
  with a Go unit test on the path builder.
- **Rest-loop counter quirk.** `addParam` types an extra param `number` only when a source holds `let i0 = 0`. A
  counter that starts elsewhere (tuple rest loops `for (let i1 = 2; …`, typed restore `for (let i = start`) gets
  `?: any`. Whether any extra param hits this is not known (the corpus's `?: any` params all come from the loose
  annotator); keep it byte for byte (Design) and count it in the PR.
- **Before-unwrap shapes the pass handles** (each a `parse_path_test` case today, each becomes a value test):
  shallow copy `{...obj0}`; object built `{}` from positional slots `src0.data = obj0[1]`; sub-wrap unwrapped in place
  `obj0.f0 = sw0[1]` read through `obj0.f0` and through an alias `el1 = obj0`; sub-wrap into a shallow copy;
  envelope and sub-wrap unwrapped into locals (`u0 = u0[1]`, `p1 = p1[1]`); envelope inside a sub-wrap on the same
  local; the root argument, an element and a deep member unwrapped in place; an escaped quoted key
  (`'$[1].line\nbreak…'`); the positional object as a whole (`'$[1]'`).
- **Where unwraps happen.** `pairedUnionRestoreCode` (`const dec0 = v[0]; v = v[1];`, cold throw before the unwrap),
  `mergedPropRestoreCode` (`const sub0 = acc[0]; acc = acc[1];`), `emitSubWrapUnwrap` in parse unions
  (`const sw0 = src; … dst = sw0[1]`), the enveloped union parse (`const obj0 = v[1]`, `const in0 = v[1]`, then
  `v = el0`). Children compiled inside read the unwrapped value through the child accessor the site sets.
- **Loops whose variable can reach a path:** parse (`parse.go`: index signature, array, tuple and rest, Set, Map,
  pattern props and prop names `pk`), typed walk (`typed_wire.go`: 8 heads), JSON clone restore (7), JSON restore
  (1), and any loop under a dependency call in a `prefixesDepPath` family. Union-group predicate loops sit in hoisted
  predicates with no throw.
- **Tail tuple index.** After a rest element the index is an expression, `v[(v.length - 2)]`; the pass prints it as a
  dynamic piece `'$['+(v.length - 2)+']'` and counts `v` as read.

## Blockers

- **Byte identity of every path.** The new printer must give the same string as the old one for every value: folded
  static parts through `jsquote.Single`, `'$'` alone, a trailing for-in key with no closing quote pair
  (`'$.index.'+k0`), a trailing counter closing with `']'`, the tail-tuple expression in parens. Solution: one printer
  over the value walk, unit tests on each shape, main's output compared with the branch's over the whole Go suite, and
  the comparison tool. A key prints from the raw property name, escaped once.
- **What a rebuilt or copied object stands for.** A union arm hands its member child `let el0 = src0`, where `src0` is
  `{...obj0}`, `obj0` itself (mutate), or `{}` filled from positional slots, and some members were replaced by a
  sub-wrap's `[1]`. The 5b1a kinds have no "object whose members came from elsewhere". Solution: a step **replaced**
  on the accessor: the same object, its member `name` now comes from another value. A member step on it (or on a local
  bound to it) takes that value's path, any other member falls through to the base. Positional: base = the wire array
  `obj0`, each slot replaced by `obj0[i]`, a sub-wrapped one by its pair's `[1]`. Copy: base = `obj0`, sub-wrapped
  members replaced. Mutate: the same on `obj0`. Rejected: keep a text fact "obj.key was assigned X" on the walker (the
  hand-passed record the owner rejected).
- **Built results.** A typed walk's post-constraints read `a0`, `d0`, `r0`, `res0`: values built from the input, not
  read from it. Solution: the local's base is the value it was built from: its path is that value's path, a member or
  key step on it adds `.name` / `.`+k. This is the C15 correction (unknown → right path). Rejected: print the input
  value's text in `kindOf` too (changes what is reported: the check is on the built value).
- **Annotations break today's binding scan, not values.** The typed union's `obj0: Exclude<…, …>` comma and every
  cast or `!` are TS-only views with no path step. No special case.
- **Cold throws after an in-place unwrap.** Solution: they take the value itself, children compiled inside the unwrap take
  the unwrapped one (5b1b sets it).
- **Extra params must match today exactly** (names, order, types). Today's order, followed through the fixpoint:
  first the function's own path reads in text order (each dynamic step's read locals, left to right), then what its
  callees added, callee by callee in hoist order (inner functions are always hoisted before the functions that call
  them, so one pass is enough), skipping names already added, the function's params and names its body declares.
  Solution: compute this once, at the end of `Compile`, before anything prints
  (Design). Rejected: "extra params = the hoisted accessor's loop variables": not exact. A loop declared inside the body
  adds nothing, a loop variable no path reads adds nothing, and a path through a local bound in an outer function reads a
  counter the accessor never names.
- **Param types.** for-in key → `string`; index counter → `number` only when its loop starts at the literal `0`,
  else `any` (the quirk); any other local (a tail-tuple expression's `el0`) → `any`. Solution: a counter
  records its start when it is made. The other hoisted parameters get their type by what the local is: a counter
  `number`, a for-in key `string`, the rest as recorded (`setLocalVarType`) or `any`. The rule that read the name's prefix
  goes (C31).
- **A throw pasted as text is invisible.** After part 4 a throw string glued into a builder's text piece would hide
  its path reads from the walk, and the hoisted function would miss a param (a `ReferenceError` at runtime, a TS
  "cannot find name"). Solution: every throw and dependency path wrapper is a node listed as a child, and the tree
  check refuses a path that reads a loop variable its function does not have.
- **The declaration print-then-patch step (5c1).** Solution: it goes; the extra params are added to the parameter
  list and to the one call before the first print. A list already printed panics.
- **Unconditional mark on the extra param type.** Solution: the extra param prints its `?: T` inside a TS-only mark
  whether or not the walker is typed, as before; the comparison tool proves both emit modes.
- **Speed.** Not a risk: this removes work. Measured (Tests).

No other blocker found. Checked: no marker API change (no paired `getRunTypeId` tests); the new node kind has its line
in every node switch, and the path walk is one switch over the steps; disk caches store rendered text only, so no
`FormatVersion` change; no scriptc workaround moves; no docs page describes error paths' construction.

## Design

### End state

- **Path of a value**: a walk from the value to its root, one switch over the value kinds of 5b1a:
  - argument → `$`;
  - member → base path + `.name` (raw name);
  - fixed index → base path + `[n]`;
  - index by a local → a dynamic step on that local: `.`+k for a for-in key, `[`+i+`]` otherwise; reads that local;
  - index by an expression (tail tuple) → dynamic step printing the expression's text in brackets;
  - unwrap → base path + `[1]`;
  - replaced → the object's path; the member step after it takes the path of the value put in;
  - TS-only view → base path, no step;
  - local → the path of what it holds.
  Every value a throw names has a root: one without panics, so `undefined` cannot print.
- **The printer** folds consecutive static steps into one `jsquote.Single` string and joins with `+`, giving the old
  pass's text; a second walk lists the loop variables read, in order.
- **Path leaf** (`codenode.Path(at)`, kind `KindPath`): a leaf that holds only the value. Its text is written on first
  print, with no decision left to that moment. `throwInvalidAt` and its siblings and the dependency path wrapper glue it.
- **Loop heads** take a counter that knows its start. The three loops that name their counter after the child is built
  give the item its source then (`Accessor.Bind`, once, else it panics).
- **Hoisted function extra params** (`codenode.PassPathLocals`), once, at the end of `Compile`, only in the families whose
  errors carry a path. Per hoisted function in hoist order: the loop variables its paths read in print order, then those
  its callees gained, minus every local its own code already spells. They go to the end of its parameter list
  (`id` + marked `?: number|string|any`) and of its one call. All are computed first, then added. No fixpoint, no text
  surgery.
- **Reads without printing** (`codenode.ReadsLocal(node, local)`): the typed wire walks and the union arms ask the nodes
  whether a local is read. `brandValue` asks the plain path regex only about an accessor leaf.
- **Gone**: the before-unwrap step, `Walker.parseOrigins`, `addPath`, `pathOpen` / `pathClose`, the walker's and the
  package's `resolveParsePaths`, `pathExpr`, `pathPieces`, the unwrap counters, `collectBindings`,
  `collectMemberBindings`, all seven regexes, `passPathReads`, `ctxFnDef`, `ctxFnScope`, `addParam`, `addCallArg`,
  `stripAccessorNoise`, `firstMember`, `bracketPiece`, `unquoteJS`, `matchingParen` / `matchingBracket` /
  `matchingPair` / `skipQuoted`, `initializerStart`, `statementEnd`, `identifiersIn`, `ctxFnLocalParamType`; 5c1's
  print-then-patch of declarations; the spelling check's skip for the text leaf that holds resolved paths (so the
  check covers every leaf); 5c1's text-leaf fallback for rewritten pieces (every factory child is now a node);
  `Compile` no longer rewrites printed text after `Finalize`.

### Stages

Every site had to switch at once: a throw holding a path leaf prints no placeholder for the old pass, and the old pass
turns the tree into text. So the stages share one commit.

1. Path leaf, the new steps, exact sources, unit tests.
2. Sites switch, extra parameters by the walk, the text pass goes.
3. Main's output against the branch's, function by function over the Go suite; then the comparison tool.
4. Measure.

## Tests

- **Value unit tests** (Go, replacing the text cases): one row per step, plus the rebuilt object cases; argument only `'$'`; for-in key last `'$.index.'+k0`; counter
  `'$.arr['+i0+']'`; tail tuple `'$['+(v.length - 2)+']'`; escaped key; built-from with a key
  (`'$.'+pk0`); TS-only views add nothing; the dynamic reads returned in order; the positional rebuilt object whose
  first slot is sub-wrapped resolves to `'$[1]'`, not `'$[1][0]'` (the confirmed wrong origin).
- **Extra params** (Go, replacing `TestPassPathReads_ThreadsThroughNestedCallers`): a callee reading `i0` gets
  `i0?: number`, its caller gets it too and passes it, the body passes it; a for-in key declared inside adds nothing;
  a rest counter gets `?: any`; order own reads then callees in hoist order.
- **Render tests kept**: the typed throw sites, the union throw, the hoisted function taking its caller's index, the
  for-in key staying local, restore dependency calls prefixing the path. Add: the corrected paths (post-constraint on
  a built result, typed discriminated union members), the C28 fix's merged-prop `'$.a'` test kept green, and no
  `undefined` path over every fixture.
- **Param types**: a counter, a for-in key, a symbol, a Set item and a Map entry hoisted as parameters.
- **Tree check**: in every function the Go suite compiles, a path reads, and a call passes on, only locals its function
  has.
- **Runtime** (JS): each corrected shape of the Result table, both call shapes. Not the object beside scalars: node says
  `union` there, only the scriptc target names the member.
- **Measurement**, part 2's protocol (umbrella speed trial): base = main, head = the PR tip, 10 rounds of
  `BenchmarkRender|BenchmarkRenderParallel|BenchmarkScanWithCaches|BenchmarkScan_ColdCache|BenchmarkScan_WarmCache`
  with `-test.benchmem`, compared with benchstat; cold `mion compile` of `packages/run-types` in `code` and `ts`, 5
  rounds each, peak RSS. Expected: `BenchmarkRender/all` time down by about 45%, allocations down; suite build about
  0.9% (`code`) / 0.5% (`ts`) less CPU.
- The scriptc strict lane and the generated-code oracle run unchanged.

## Docs

None: error paths keep their spelling and meaning; the corrected paths name the right value, which is what the
existing error reference already says.

## Out of scope

- Plain path, trailing `!`, the Map checks' local reads, `isSimpleIdentifier`, the `depValExpr` `]` check: part 5a2.
- Ctx fn params from the value: 5b1a and 5b1b. This part deletes only
  `identifiersIn` and the prefix rule.
- The merged-prop `'$.a[1]'` fix: its own PR on main, before this part (C28).
- Liveness of hoisted lines, reference nodes for hoisted names: 5c1. Type module names: 5c2.
- Typing an extra param `number` when its counter does not start at `0`: the umbrella's kept list.
- Typed nodes and the render mode: part 6.

## Limits

- The extra param of a rest-loop counter stays `?: any` in typed output (loose, still valid TypeScript).
- A path names where the value was read from the wire; in compact wires that is a position (`$[1]`), not a property
  name, as today.

## Decided (coordinator, owner delegated, C28)

Corrected known paths and corrected unknown paths are accepted, each named in the PR. The merged-prop `'$.a[1]'` path was
fixed on main before this part. The compact union slot (Result, last row) was found during the build and accepted then.

## Done when

- No placeholder, no regex and no text read is left in the path code; the items listed under Gone are deleted.
- Throws and dependency wrappers hold the value; hoisted functions get their extra params from a walk of their nodes;
  parameter types come from what the local is.
- `identifiersIn`, `ctxFnLocalParamType` and 5c1's text-leaf fallback are gone; every factory child is a node.
- The positional rebuilt object with a sub-wrapped first slot resolves to `$[1]` (path builder unit test); the C28
  merged-prop fix's test stays green.
- No `undefined` path over every fixture; the comparison tool shows no byte changed except the corrected paths, each
  named in the PR.
- Part 2's measurement recorded, `BenchmarkRender/all` showing the pass's share gone.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Result

Shipped as designed. The paths that changed, all wrong or unknown before (`P` is the path of the value parsed):

| Shape | Before | After |
| --- | --- | --- |
| a check on a value just built: array, Set, Map, Date, `URL`, `Temporal`, `BigInt`, object | `undefined` | `P`, such as `'$.joined'` |
| a pattern key check on a rebuilt object | `undefined` | `'$.'+pk0` |
| a tagged union member, typed restore and parse | `undefined` | `P`, `P.kind`, `P.at` |
| an object beside scalars in a typed union | `undefined` | `P`, `P.a` |
| compact parse of an object union, a slot read through a second name | `'$.at'`, `'$[1].kind'` | `'$[0]'`, `'$[1][0]'` |

The last one was not in the plan. Compact writes an object as an array, so the wire has no `at`; the same slot read
directly already printed `'$[0]'`.

Found on the way:

- The item a Set or Map `contains` check hands to a hoisted function was typed `number`, only because its name starts
  with `ci`. It has the item's type now. Neither the Go suite nor the corpus reaches it.
- The symbol local of the clone was made as a for-in key. It is a plain value now, so a hoisted parameter keeps its type.
- A counter named `e0`, handed to a hoisted function, had no type and is `number` now. Nothing reaches it.
- Two rest loops of validate and the grouped union start past 0, but their counter said 0. It says where it starts now.

Proof:

- **Whole output** (`pnpm miondevx core output-compare`, base 84ac8b4, all 32 runs): 166 files differ in 21 runs, 264
  throws that had no path and 850 compact slots. All are the shapes above, 0 changed outside a path, and the warm runs
  match the cold ones.
- **Go suite, main's output against the branch's**, every finished function: 41,151 compared, 479 with a changed path, all
  of the shapes above, 0 changed outside a path. This took the place of the planned copy of the old pass in the tests: it
  asks the same question and leaves nothing to delete.
- **Lost frames**, every family included: 248 in 71 functions on both sides, the same count in each function.
  `lostFrameFamilies` is unchanged.
- **Time and memory**, main against the branch, 10 interleaved rounds (Xeon @ 2.30 GHz, 4 cores, go1.27.5), all p < 0.001:

  | Benchmark | Time | B/op | allocs/op |
  | --- | --- | --- | --- |
  | `Render/all` | 15.4 → 4.2 ms, -72.8% | -7.7% | -6.4% |
  | `RenderParallel/all` | 15.4 → 3.4 ms, -77.8% | -7.7% | -6.2% |
  | `ScanWithCaches/large` | 17.2 → 5.9 ms, -65.8% | -6.6% | -6.1% |

  `ScanWithCaches/object` is 14.9% faster and `/union` 7.7%, `/atomic` is flat. `Scan_ColdCache` and `Scan_WarmCache` show
  no significant change (p ≥ 0.28), same memory. `validate-ms/op` read +6.6% (p = 0.03) in that run; 20 longer rounds gave no
  significant change (p = 0.12), and with the collector off it leans down (p = 0.16): the collector now lands on a run
  four times shorter.
- **Cold build** of `packages/run-types`, medians of 5: `code` 12.9 → 12.1 s, peak RSS 2,925 → 2,829 MB; `ts` 38.1 →
  36.2 s, 6,570 → 6,472 MB. Within noise.
