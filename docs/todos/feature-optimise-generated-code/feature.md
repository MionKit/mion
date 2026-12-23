---
type: chore
spec: guidelines
size: feature
status: ready
created: 2026-12-23
---

# Optimise the generated code

## Size

`feature`: about 110 small cases in the Go emitters of the type functions, too many for one PR. One PR per part below.

## Intent

The code the Go resolver generates for each type (validate, parse, prepare, restore and so on) was moved from joined
strings to a tree of code nodes. Every step of that move kept the output byte for byte the same, so odd output and
clumsy node shapes were kept on purpose and written down. The move is done. Now take the cases of the list: less code
shipped per type, fewer checks and allocations at run time, less work per build, simpler emitters.

## Context

- One factory tree per function. The tree is printed once as JS and once as TypeScript; a type is a node of its own, so
  it is in the TypeScript print alone. Every decision is taken on nodes: nothing reads printed code back, and that rule
  stays.
- **The output may change here.** The owner's words on the list: it holds "every shortcut taken only to keep the output
  byte for byte the same", odd output and node design compromises alike, and in this work "the tests, not the output
  comparison, are the safety net". `pnpm miondevx core output-compare` still helps: its diff shows what a part changed,
  and the PR explains it.
- Two kinds of cases: generated output kept as is (an extra `;`, an unused local, two checks that could be one), and node
  design shortcuts (a helper shaped to reproduce the old text, work compiled and then dropped).
- The label in front of an entry (`5a1`, `7d2`) says at which step of the move the case was noticed. It only groups
  entries that touch the same code. Names in an entry are the ones of that time: search for them, some may have moved.
- Some cases remove others: once every loop counter is named before the code inside the loop, four node design cases go.
- scriptc compiles the typed output to native code, and some odd shapes keep it on its fast path. A change to a type or a
  cast needs the scriptc suites, with no pinned count raised.

## Direction

The implementer plans each part. For each case: confirm it still exists, measure what it gains on real types, take it or
delete it from the list with a reason. Suggested order: the cases that make later ones simpler first.

## Parts

1. Names first: loop counters, locals and hoisted functions are named before the code that uses them, so parameters are
   known when a function is built and paths can be written at once. `complex`. open
2. Checks and loops that do nothing or run twice: repeated guards, tests already answered, loops over nothing.
   `complex`. open
3. Fewer bytes: extra `;`, spaces, parentheses, locals read once, long reads written twice. `medium`. open
4. Functions built per call are hoisted once; equal hoisted lines are shared. `medium`. open
5. Work compiled and then dropped is never compiled. `medium`. open
6. Types: known types in place of `any`, one cast in place of two, a name for a type written often. The open scriptc
   work on typed generated code also removes `any`: skip an entry it has already taken. `complex`. open
7. Nodes in place of what is left as text: arrow functions, the class handler module, pure function texts, the errors
   families' path and list. `complex`. open

A part's todo lists its entries and deletes them here.

## The cases

Entry format: `- <label>: <output line or code site>; why: <what to change and what it would gain>.`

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
- 5c2: each cast is its own small node beside the read it casts, `((v.a as T_x) as W_x)` (`Accessor.As`); why: a
  cast as a field of the read it casts is one node less per cast, and wins back the 2% more allocations a typed render
  makes since 5c2.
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
- 6: a cast or a `!` never says how its code ends (`newTyped`, `Accessor.As`, `Accessor.NonNull`), as `{a:1}` ends in a
  brace in JS and `{a:1} as T_x` does not in TypeScript; why: with one end per print a parent stops adding a `;` it does
  not need.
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
- 8a: every arrow is glued from pieces (`buildRedirectEntry`, `publishSiblingPatternsForIndexSig`, `unique_key.go`, the
  string and date formats); why: `Function` has no arrow form, so no walk knows an arrow's parameters.
- 8a: a second pass over the built functions sets each `_` (`MarkUnread`); why: decide it when the function is built, once
  the loop positions an error path reads are known by then.
- 8b: emitMode `both` prints a function's body twice, once for the `code` string and once inside its factory
  (`factory.slots`); why: both hold the same JS, so one walk could serve the two. The second walk allocates nothing
  more and costs about 3% of the render time in that mode (share of the print step in a profile: 10.8% before, 13.4%
  with the second walk).
- 8b: a path leaf keeps the text of its first print, the one print a node keeps (`Node.pathText`); why: a path written
  when its throw is built is plain text, which needs the counters named first (5b2's entry).

## Limits

- Which file a function or a type lands in does not change.
- How a pure function's id is made does not change.

## Docs

None expected, as behaviour stays the same. A page that shows a generated function gets its new output.

## Done when

- The list is empty: every case is taken, or deleted with its reason in the PR that decided it.
- Every Go and JS suite passes; the scriptc suites pass with no pinned count raised.
- Each PR shows the size and speed before and after on the types it changes, and its output diff is explained.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
