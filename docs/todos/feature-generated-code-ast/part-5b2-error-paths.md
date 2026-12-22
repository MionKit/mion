---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5b2: error paths built from accessor values

## Size

complex: it crosses every family that throws a parse error or wraps a dependency call (parse, the three JSON
restores, the union helpers they share), turns about 120 throw sites and about 40 loop heads into value-based
builders, adds the hoisted function's extra parameters as a tree walk, and deletes the text pass that is 45% of the
render benchmark. No new abstraction: it reads the accessor values the 5b1 pieces build.

## Status

Umbrella part 5b2 (phase B). Waits for parts 4, 5a1, 5c1 and both 5b1 pieces (5b1a, 5b1b).
Phase B order (C37): 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e. Must not
run beside any 5b1 piece or 5a2 (same files: the typed walks, the union helpers, `emitter.go`, the walker). The seams
below follow the value design written in [part 5b1a](../../done/feature-generated-code-ast/part-5b1a-accessor-values-walker-validate-json.md) (C25, C31). Re-read the merged 5b1
pieces first and fold any difference into this plan before building.

Also waits for the separate fix of the wrong merged-prop path (`'$.a[1]'` printed for `'$.a'`, a missing
before-unwrap marker, C28): it is live on main and is fixed on main by its own PR before this part; this part keeps
that fix's test green.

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
- **What the 5b1 pieces give this part (C25, [part 5b1a](../../done/feature-generated-code-ast/part-5b1a-accessor-values-walker-validate-json.md)).** Each accessor value is built
  once where the emitter writes it, never changes, prints as a shared leaf with its text set when built. Kinds:
  argument; local (a `NextLocalVar` name, with its kind: index counter, for-in key or element, and its binding);
  member (`.name` or `['name']`); index (`[3]` or `[i0]`); unwrap (same text as its base, adds a `[1]` path step; a
  "read before unwrap" variant replaces the `#before:` marker); TS-only view (`!`, ` as T`, parens: no path step).
  Each value knows its text and the locals it reads, left to right. Hoisted ctx fns are 5c1 declaration nodes whose
  params are values; calls are reference nodes. 5b1b makes the throw builders and the dependency path wrapper take
  values while still printing today's placeholder from the value's text (with the before-unwrap reader where the site
  had a marker), so the text pass keeps working until this part. 5b1b makes every hoisted function take its params
  from a value and moves `identifiersIn` beside the parse path pass, its last caller; this part deletes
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
  marker); this part keeps its test green. The loop counter `number` / `any` quirk stays for part 7f.
- C29: the text-leaf fallback for pieces the parse path pass rewrote (5c1) goes with the pass, in this part.
- 5b1a (coordinator, 2026-12-22): the validation errors path is already a node listing the locals it spells
  (`[...pth,'arr',i0]`), built from the walker frames' path data and taken by the format methods. Start from that
  node; it stays on that data, no value steps needed.
- C31: `identifiersIn` and the `ctxFnLocalParamType` prefix rule go here; param types come from local kinds.
- C15: path steps on values; throws and the dependency path wrapper print `'$.arr['+i0+']'` at build and list the
  loop variables they read; loop emitters declare loop variables with their kind; hoisted functions get extra params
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

- **Byte identity of every path.** The new printer must give the same string as `pathExpr` for every value: folded
  static parts through `jsquote.Single`, `'$'` alone, a trailing for-in key with no closing quote pair
  (`'$.index.'+k0`), a trailing counter closing with `']'`, the tail-tuple expression in parens. Solution: one printer
  over the value walk, unit tests on each shape, the cross-check (Tests) over every fixture, the comparison tool at
  the end. A key prints from the raw property name (`.` + name, escaped once by the fold); today's
  unquote-then-requote round trip gives the same text for what `jsquote` writes (the test's invalid `\u12` input is
  not something an emitter writes; drop that half of the case).
- **What a rebuilt or copied object stands for.** A union arm hands its member child `let el0 = src0`, where `src0` is
  `{...obj0}`, `obj0` itself (mutate), or `{}` filled from positional slots, and some members were replaced by a
  sub-wrap's `[1]`. The 5b1a kinds have no "object whose members came from elsewhere". Solution: a local's binding may
  be a **rebuilt object**: a base value (where the whole object stands) plus a map from member name to the value that
  member was copied from. A member step on it (or on a local bound to it) takes the mapped value's path; any other
  member falls through to the base. Positional: base = the wire array `obj0` (not the first slot's array: that fixes
  the wrong origin), each slot mapped to `obj0[i]`, a sub-wrapped one to `sw0[1]` (`sw0` bound to `obj0[i]`). Copy:
  base = `obj0`, sub-wrapped members mapped to `sw0[1]`. Mutate: the same map on `obj0`. Rejected: keep a text fact
  "obj.key was assigned X" on the walker (the hand-passed record the owner rejected).
- **Built results.** A typed walk's post-constraints read `a0`, `d0`, `r0`, `res0`: values built from the input, not
  read from it. Solution: a local's binding may be **built from** a value: its path is that value's path, a member or
  key step on it adds `.name` / `.`+k. The typed walk's post-constraint step binds its target that way (the input it
  parsed). This is the C15 correction (unknown → right path). Rejected: print the input value's text in `kindOf` too
  (changes what is reported: the check is on the built value).
- **Annotations break today's binding scan, not values.** The typed union's `obj0: Exclude<…, …>` comma and every
  cast or `!` are TS-only views with no path step. No special case.
- **Cold throws after an in-place unwrap.** Solution: they take the read-before-unwrap value (5b1b gives it for the
  paired union restore). The merged-prop cold throw takes it too, which keeps the `$.a` the C28 fix brings (Facts).
  Children compiled inside the unwrap get the unwrapped value as their child accessor (5b1b sets it).
- **Extra params must match today exactly** (names, order, types). Today's order, followed through the fixpoint:
  first the function's own path reads in text order (each dynamic step's read locals, left to right), then what its
  callees added, callee by callee in hoist order (inner functions are always hoisted before the functions that call
  them, so one pass is enough), skipping names already added, the function's params and names its body declares.
  Solution: compute this once when the function is hoisted (Design). Rejected: "extra params = the hoisted
  accessor's loop variables": not exact. A loop declared inside the body adds nothing (the for-in key test), a loop
  variable no path reads adds nothing today, and a path through a local bound in an outer function reads a counter
  the accessor never names.
- **Param types.** for-in key → `string`; index counter → `number` only when its loop starts at the literal `0`,
  else `any` (the quirk); any other local (a tail-tuple expression's `el0`) → `any`. Solution: the loop head records
  its start when it declares its counter; the local kinds 5b1a records say counter or key. Keep the quirk for byte
  identity; typing those `number` is a typed-output change for part 7f (parse types). The same local kinds also give
  the ctx fn param types the prefix rule (`ctxFnLocalParamType`: `i`, `ci` → number; `k`, `pk` → string) gives
  today: a counter local → `number`, a for-in key → `string`, the rest as recorded (`setLocalVarType`) or `any`. The
  prefix rule goes (C31). Re-check in the spec check that the kind answer equals the prefix answer on every local
  the walks allocate (a test-only twin check in review, as for paths); a difference is a typed-output change to
  name in the PR, or to keep with a recorded type when the old answer was right.
- **A throw pasted as text is invisible.** After part 4 a throw string glued into a builder's text piece would hide
  its path reads from the walk, and the hoisted function would miss a param (a `ReferenceError` at runtime, a TS
  "cannot find name"). Solution: every throw and dependency path wrapper is a node listed as a child (5b1b makes them
  take values; this part makes sure each is listed), and a test compares, per hoisted body, the count of
  `utl.invalid(` / `utl.atPath(` in its print with the path nodes the walk found.
- **The declaration print-then-patch step (5c1).** Solution: it goes; declarations print once at the end as every
  other node, extra params already on the declaration.
- **Unconditional mark on the extra param type.** Solution: the extra param prints its `?: T` inside a TS-only mark
  whether or not the walker is typed, as `addParam` does; the comparison tool proves both emit modes.
- **Speed.** Not a risk: this removes work. Measured (Tests).

No other blocker found. Checked: no marker API change (no paired `getRunTypeId` tests); no kind switch changes (the
visitor rule is untouched; the path printer switches on 5b1a's value kinds, one switch listing every kind, no
default, `panic("unreachable")` after it); disk caches store rendered text only, so no `FormatVersion` change; no
scriptc workaround moves; no docs page describes error paths' construction.

## Design

### End state

- **Path of a value**: a walk from the value to its root, one switch over the value kinds of 5b1a:
  - argument → `$`;
  - member → base path + `.name` (raw name);
  - fixed index → base path + `[n]`;
  - index by a local → a dynamic step on that local: `.`+k for a for-in key, `[`+i+`]` otherwise; reads that local;
  - index by an expression (tail tuple) → dynamic step printing the expression's text in brackets; reads its locals;
  - unwrap → base path + `[1]`; read-before-unwrap → base path, no step;
  - TS-only view → base path, no step;
  - local → the path of its binding: an accessor value (follow it), a rebuilt object (its base, with the member map
    consulted by the next member step), or built from a value (that value's path).
  Every value has a root, so `undefined` cannot print. If a 5b1 piece kept an "unknown" answer for some value kind,
  this part removes it: a value with no root is a build-time panic naming the site, caught by the fixtures.
- **The printer** folds consecutive static steps into one `jsquote.Single` string and joins with `+`, giving exactly
  `pathExpr`'s text, and returns the dynamic reads in order.
- **Throw nodes**: `throwInvalidAt(expected, value)` and its siblings (union index, union cold, bad key) build a leaf
  whose text is final at build (`throw utl.invalid('object','$.arr['+i0+']',utl.kindOf(el0));`) and that lists the
  locals its path reads. The dependency path wrapper does the same for its `utl.atPath(de0,…)`. These builders stay
  (in `parse_path.go` or beside the value type); everything else in `parse_path.go` goes.
- **Loop heads** declare their variable through one helper per kind (counter with its start, for-in key); the local
  value 5b1a hands out records the kind and, for a counter, whether it starts at `0`. The head is a node that names
  what it declares, so a walk sees the declaration.
- **Hoisted function extra params**, computed once when the ctx fn is hoisted, by walking its body node: collect the
  path reads of every throw and wrapper node in print order, then each called ctx fn's extra params in hoist order;
  drop names that are params or declared inside the body (loop heads, local declarations); dedupe keeping the first.
  They are appended to the declaration's params (`id` + marked `?: number|string|any`), and every call reference to
  that declaration prints them as extra args. No fixpoint, no text surgery.
- **Gone**: `pathPlaceholder`, `pathOpen` / `pathClose`, the walker's and the package's `resolveParsePaths`,
  `pathExpr`, `pathPieces`, the unwrap counters, `collectBindings`, `collectMemberBindings`, all seven regexes,
  `passPathReads`, `ctxFnDef`, `ctxFnScope`, `addParam`, `addCallArg`, `stripAccessorNoise`, `firstMember`,
  `bracketPiece`, `unquoteJS`, `matchingParen` / `matchingBracket` / `matchingPair` / `skipQuoted`,
  `initializerStart`, `statementEnd`, `identifiersIn`, `ctxFnLocalParamType`; 5c1's print-then-patch of
  declarations; the spelling check's skip for the text leaf that holds resolved paths (5b1b: `'$.arr['+i0+']'` spells
  a local on purpose there), so the check covers every leaf; 5c1's text-leaf fallback for rewritten pieces (every factory child is now a node); `Compile` no
  longer rewrites `w.Code` or the declaration texts after `Finalize`.

### Stages (commits; each leaves the tree green)

1. **Spec check** on the merged main: the 5b1 value kinds and where a local's binding lives, every throw and wrapper
   site takes a value and is a listed child, every loop head in the path families, the before-unwrap sites, the 5c1
   print-then-patch step, 5c1's text-leaf fallback, the C28 fix and its test. Re-run the unknown-path and wrong-path
   counts on the comparison tool's output. Fold differences in.
2. **Path printer and value additions**: rebuilt-object and built-from bindings, counter start, the printer, unit
   tests on every shape (Tests). No output change yet.
3. **Cross-check harness (review only)**: today's pass moves to a test file; a test hook, nil in production, records
   for each throw and wrapper its value and printed path; the test renders every Go fixture in every family and emit
   mode, runs the old pass on the final text with the placeholders 5b1b still prints, and asserts the two paths agree
   except the listed corrections. Same for extra params: the old `passPathReads` result against the new list.
4. **Sites switch to printed paths**: throws, wrappers and union copies / built results bind as designed; loop heads
   declare kinds; ctx fn param types from local kinds. Then the hoisted extra params from the walk; the
   print-then-patch step, the text-leaf fallback and the text pass go.
5. **Delete** the dead code above, the spelling check's skip for the resolved path leaf included; `parse_path_test` becomes value unit tests plus the render tests kept.
6. **Measure** (Tests), run the comparison tool after the final rebase, name every changed path in the PR.
7. **Before merge**: delete the cross-check harness and the old pass from the test files.

## Tests

- **Value unit tests** (Go, replacing the text cases): each `parse_path_test` union case rebuilt from 5b1a helpers
  plus the new bindings, same expected path; argument only `'$'`; for-in key last `'$.index.'+k0`; counter
  `'$.arr['+i0+']'`; tail tuple `'$['+(v.length - 2)+']'`; escaped key; read-before-unwrap; built-from with a key
  (`'$.'+pk0`); TS-only views add nothing; the dynamic reads returned in order; the positional rebuilt object whose
  first slot is sub-wrapped resolves to `'$[1]'`, not `'$[1][0]'` (the confirmed wrong origin).
- **Extra params** (Go, replacing `TestPassPathReads_ThreadsThroughNestedCallers`): a callee reading `i0` gets
  `i0?: number`, its caller gets it too and passes it, the body passes it; a for-in key declared inside adds nothing;
  a rest counter gets `?: any`; order own reads then callees in hoist order.
- **Render tests kept**: the typed throw sites, the union throw, the hoisted function taking its caller's index, the
  for-in key staying local, restore dependency calls prefixing the path. Add: the corrected paths (post-constraint on
  a built result, typed discriminated union members), the C28 fix's merged-prop `'$.a'` test kept green, and no
  `undefined` path over every fixture.
- **Param types from kinds**: a counter, a for-in key and an element local hoisted as ctx fn params get today's
  types in typed output (`number`, `string`, the recorded type or `any`).
- **Factory children are nodes**: a parse-family factory with a throw path has no text leaf under it.
- **Walk sees every path**: per hoisted body, the printed count of `utl.invalid(` / `utl.atPath(` equals the path
  nodes the walk found.
- **Lifetime and tree check** rows unchanged (throw nodes are plain leaves).
- **Measurement**, part 2's protocol (umbrella speed trial): base = main, head = the PR tip, 10 rounds of
  `BenchmarkRender|BenchmarkRenderParallel|BenchmarkScanWithCaches|BenchmarkScan_ColdCache|BenchmarkScan_WarmCache`
  with `-test.benchmem`, compared with benchstat; cold `mion compile` of `packages/run-types` in `code` and `ts`, 5
  rounds each, peak RSS. Expected: `BenchmarkRender/all` time down by about 45%, allocations down; suite build about
  0.9% (`code`) / 0.5% (`ts`) less CPU. Record the numbers in the umbrella's speed findings.
- The scriptc strict lane and the generated-code oracle run unchanged.

## Docs

None: error paths keep their spelling and meaning; the corrected paths name the right value, which is what the
existing error reference already says.

## Out of scope

- Plain path, trailing `!`, binding-use checks, `isSimpleIdentifier`, the `depValExpr` `]` check: part 5a2.
- Ctx fn params from the value: 5b1a and 5b1b. This part deletes only
  `identifiersIn` and the prefix rule.
- The merged-prop `'$.a[1]'` fix: its own PR on main, before this part (C28).
- Liveness of hoisted lines, reference nodes for hoisted names: 5c1. Type module names: 5c2.
- Typing an extra param `number` when its counter does not start at `0`: part 7f.
- Typed nodes and the render mode: part 6.

## Limits

- The extra param of a rest-loop counter stays `?: any` in typed output (loose, still valid TypeScript).
- A path names where the value was read from the wire; in compact wires that is a position (`$[1]`), not a property
  name, as today.

## Decided (coordinator, owner delegated, C28)

Corrected known paths (such as the confirmed positional origin, `$[1][0]` → `$[1]`) and corrected unknown paths are
accepted, each named in the PR. The merged-prop `'$.a[1]'` path is fixed on main by its own PR before this part, so it
is not one of this part's changes.

## Done when

- No placeholder, no regex and no text read is left in the path code; the items listed under Gone are deleted, and
  the cross-check harness is deleted before merge.
- Throws and dependency wrappers print their path at build; hoisted functions get their extra params from a walk
  of their body; loop heads declare their variables with their kind; ctx fn param types come from local kinds.
- `identifiersIn`, `ctxFnLocalParamType` and 5c1's text-leaf fallback are gone; every factory child is a node.
- The positional rebuilt object with a sub-wrapped first slot resolves to `$[1]` (path builder unit test); the C28
  merged-prop fix's test stays green.
- No `undefined` path over every fixture; the comparison tool shows no byte changed except the corrected paths, each
  named in the PR.
- Part 2's measurement recorded, `BenchmarkRender/all` showing the pass's share gone.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
