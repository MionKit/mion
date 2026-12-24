---
type: chore
spec: full-plan
size: complex
status: ready
created: 2026-12-24
---

# Optimise the generated code, part 6: each type said once, one cast, known types in the format helpers

## Size

`complex`: one PR in the Go emitters (the code node package, the type functions, the entry module writer for pure
functions), plus the Go tree check that reads every typed print, plus one docs sample. It may add scriptc
capabilities, a decision the owner already took (see Decisions). The changes are many but small; most are a form or
an annotation that goes.

## Problem

The typed output (`emitMode: 'ts'`, the scriptc target) says some types twice, casts where nothing needs a cast,
and keeps forms chosen only to keep the old bytes. Measured on the router corpus (below): the factory header repeats
the inner function's type in every typed factory, 6.5% of the typed text in the `ts` run and 8.9% in the `scriptc`
run; the factory's `utl: RTUtils` adds 1.3% to 1.8%; a loose factory casts its inner function right after that
header, 2% of the `ts` text. Smaller cases: a cast node is a second allocation beside the read it casts, a batch
`null` tuple slot is cast in two shapes, a restored object is built into a local only to be returned, a pure
function's type is written in its alias and again in its body, and the format helpers type their own locals `any`
where the type is a known string or number.

Tiny example, a typed validator factory today:

```ts
createRTFn: function g_Eq2V_x(_utl: RTUtils): (v: unknown) => v is T_x {
  function Eq2V_x(v: any): v is T_x {…}
  return Eq2V_x;
}
```

After this part (the entry's `FnTypeEntry` type already gives `utl` its type and nobody reads the header):

```ts
createRTFn: function g_Eq2V_x(_utl) {
  function Eq2V_x(v: any): v is T_x {…}
  return Eq2V_x;
}
```

## Context

### How it works today

- Each generated function is one factory tree, printed once as JS and once as TypeScript. A type is a node of its own,
  so it is in the TypeScript print alone. Every decision is taken on nodes; nothing reads printed code back.
- The factory is `function g_<key>(utl: RTUtils): <fn type> { hoisted lines; function <key>(…): …{…} return <key> }`.
  The typed entry around it is `export const __rt_<key>: FnTypeEntry = {…, createRTFn: <factory>}`, and run-types
  types that field as `(utl: RTUtils) => unknown`. So TypeScript already knows `utl`, and nothing reads the factory's
  declared result: the runtime stores it as `unknown`, and each typed lookup of a dependency names its own type
  (`utl.getRT<(v: T_y) => W_y>('…')`).
- The signature table gives each family its inner parameter and result types. A family or a type with no typed form
  takes the "loose" body: inner `(v: any): any`, and the factory then returns `<key> as unknown as <fn type>`. The
  override redirect does the same with its arrow.
- A cast on a value of the walk is an accessor step holding a separate cast node (two allocations). Its caller picks
  one of three forms: bare ` as T`, TypeScript-only parentheses around cast and value, or TypeScript-only parentheses
  around the value alone.
- A branded value is cast bare when it is a "direct read" and in parentheses otherwise; "direct read" says no to a
  bracket read inside brackets only to keep the old text.
- In fixed-tuples mode a root tuple's batch `null` slots read `(v[0] === null ? null : …)` cast to `null | W_x` with
  real parentheses, and its rest items the same ternary with TypeScript-only parentheses: two shapes of one cast.
- The format packages cannot see the output mode, so they ask their context for `any` (`AnyType`) both as "is this
  typed output" and as the type: `((s?: any) => …)(v)` in the domain, email and JSON content checks, `let count = 1,
  start = 0, pos: any, name: any` in the domain check, `((dtp?: any) => …)` in the date-time checks, `o?: any` in the
  hoisted object walks.
- The mutate families' dependency lookup is typed `(v: any, ...rest: any[]) => …`; every call passes one value.
- Typed-input validators add `!` to any read in brackets before a dependency call, a quoted member
  `v['a b']!` included, which can never be missing.
- A copy or a restored object whose type has an optional member named like an `Object.prototype` member writes both
  an annotation and a cast, `const _r: T_x = {…} as unknown as T_x`.
- A restored object that nothing writes to after it is built is still declared and then returned,
  `if (…) {const r0: T_x = {a:v.a,b:v.b};return r0;}throw …`, mostly in the typed-input JSON restore.
- A union's object pair is picked with `[-1, object]` in one place and `[-1, unknown]` in another.
- A pure function module writes `export type __rt_pf… = (obj: object, keys: string[]) => boolean;` (callers fetch the
  fn by that type) and then the author's typed body, `function f(obj: object, keys: string[]): boolean {…}`, inside
  `createPureFn: function(){return …}`. The signature is said twice. The body is the author's own text and is never
  rewritten, so only the alias can change. The entry stays a plain `PureFnEntry` (scriptc copies a deps list's
  entries, which must share one type).

### Measured facts (re-check them; parts 1 to 5 land first and may move numbers)

Corpus: the router package, the realistic app corpus of the comparison tool, two light runs. Re-check:
`pnpm miondevx core output-compare --variant rpc-router/ts --variant rpc-router/scriptc --keep`; the head output is
under `node_modules/.cache/mion-compare/results/head/rpc-router/<run>/gen`. Count on each file's text after
`createRTFn:`, the typed factory. The JS `code` string sits before it. Pure function modules are under `types/pf/`.

| | `ts` run | `scriptc` run |
|---|---|---|
| typed factories / their text | 1,123 / 755 KB | 960 / 471 KB |
| factory header result types | 49.4 KB (6.5%) | 42.0 KB (8.9%) |
| `: RTUtils` on the factory parameter | 10.1 KB (1.3%) | 8.6 KB (1.8%) |
| loose return casts | 451 factories, about 15.3 KB (2.0%) | 47 factories, about 1.6 KB |
| mutate lookups with `...rest: any[]` | 3 | 0 |
| batch `null` tuple types | 0 | 194 spellings, 5.2 KB (two per factory are the header's) |
| JS batch `null` slots in real parentheses | 0 | about 40 |
| casts in TypeScript-only parentheses / around the value alone | 9 / 2 | 13 / 1 |
| restored object built then returned (`const r0 = {…};return r0`) | 4 | 154, about 77 factories |
| typed pure fn aliases / their signature text | 6 / 350 B | 4 / 262 B |

- Part 3's planning counted the restored object built then returned 193 times over its corpus.
- No format check is in the router corpus; the run-types corpus has them (its heavy run was not measured here).
- TypeScript 5 (`tsc --strict`) accepts, in a probe: a factory parameter typed only by the entry's field type; a
  factory with no result type returning its inner function; a loose `(v: any): any` inner returned where
  `(v: unknown) => T_x` is expected, with no cast; `o['a]b'] as B` and `BigInt(x) as unknown as B` as object literal
  values; `s.toLowerCase() as B` on the right of `=`. scriptc could not be probed here (its native install is not
  built on this host), so each scriptc answer is a stage-1 gate below.
- The typed render's allocations were not measured here. Re-check with the render benchmark of the resolver
  (`BenchmarkRender`, allocs/op of the typed sub-benchmark, head minus main: allocation counts are exact). The move's
  own record: the typed render took 2.0% more allocations when type names became nodes.

### Decisions and constraints

- The output may change; the Go suite, the JS suites, the scriptc suites and the heavy end-to-end lane (it runs on
  every PR of this feature) are the safety net. The comparison tool's diff shows what changed; the PR explains it.
- A change to a type or a cast runs the scriptc suites (full and fixed tuples) with no pinned count raised.
- "Which file a function or a type lands in does not change." No new type name in a type module.
- Owner: every `any` in a body that this feature's list named goes to the scriptc work on typed generated code, which
  aims at no `any` and no `unknown` anywhere through one type contract every emitter reads, and deletes the loose
  path. Those entries now sit in that work's own list, with their measurements. This part takes the `any`s of the
  format helpers only.
- Owner: if scriptc refuses dropping the header result type, the `utl` type or a loose cast, that form stays for the
  scriptc target only, behind a Profile capability with its entry in the scriptc workarounds registry (with `bug` and
  a repro when it is a scriptc bug), and goes for the `ts` target.
- Owner: the `as PureFnId` cast on each pure fn fetch stays: removing it needs a plain-string overload on the public
  `getPureFn`, and run-types' public types do not change here.
- A scriptc workaround reads a Profile capability, never the target.

## Blockers

- **scriptc may need what TypeScript does not.** The header result type, the `utl` annotation, the loose return
  cast and the pure fn alias read off its body are fine for TypeScript (probed, but the alias) and were not probed
  with scriptc. Solution: stage 1 builds the scriptc suites with each removal alone; one scriptc refuses takes the
  owner's rule above. The pure fn alias is the exception: its gain is a few hundred bytes, so if scriptc refuses it
  the entry is deleted with that reason rather than given a capability.
- **The tree check says every parameter has a type.** The factory's `utl` would have none. Solution: the check accepts
  exactly that parameter, a function expression's parameter typed by its context (the entry's field type). Rejected:
  keeping `: RTUtils` (1.3% to 1.8% of typed text for a type TypeScript already has).
- **Parentheses around a cast need the position, which glued text does not carry.** A cast followed by a read
  (`(v as T).a`) or used as an operand needs them; one on the right of `=`, in a list or after `return` does not.
  Solution: a cast accessor prints its TypeScript-only parentheses when a step is read off it (member, index, call,
  `!`), so the accessor callers stop choosing. Casts of glued expressions keep their caller's form; each caller of the
  bare forms was checked to sit where none is needed, and a wrong one fails the typed-output typecheck of the suites.
  The two callers that add real parentheses (`.Parens()`) are part 3's; this part keeps whatever form part 3 left
  them in. Rejected: a printer that knows each parent's precedence (the glued tree has no position facts; nodes for
  the remaining text are part 7, and even they would not carry precedence).
- **Format helpers must type their locals without seeing the output mode.** Solution: the format context answers a
  named word type (`string`, `number`, `object`) in typed output and nothing in JS, and a plain "typed or not" for
  the unread-loop-name rule; `AnyType` goes from the context. The date-time split position is a `number`, the domain
  and email inputs and parts `string`, the object walks' input `object` (they only loop over its keys). A typed
  parameter there is plain, not optional.
- **The tuple trim helper cannot take a precise type.** Its result is assigned to a typed wire tuple; a precise
  parameter would need a generic helper, a form scriptc may not keep static. Solution: its tuple stays `any`, its
  length becomes `number`. `any` stays in the emitters' own vocabulary for that and for the scriptc work's sites.
- **The pure fn alias cannot be shortened by rewriting the author's body.** The body is user text. Solution: the
  module binds the factory to a module-local name and derives the alias from it,
  `export type __rt_pf… = ReturnType<typeof f>;`, so the signature is written once, in the body. The entry and its
  `PureFnEntry` type are unchanged; the build stops computing a separate signature text for the alias when every
  typed pure fn uses the derived form (an untyped pure fn keeps `(...args: any[]) => any`). Rejected: annotating the
  factory's result with the alias and dropping the body's annotations (rewrites user text); a typed entry per pure
  fn (scriptc copies a deps list's entries, which must share one type).
- **A restored object returned at once has no local to name.** Today the read's value is the local and the
  declaration is the last line of its prologue. Solution: when nothing is written to the object after it is built
  (no optional write, no index loop), the read's value is the object literal itself and the prologue ends before it;
  at the root that prints `return {…}`, typed by the function's own result type, so it takes no annotation (the cast
  case keeps its cast). A parent that reads the value once gets the literal where the local stood. Rejected: a
  printer pass that folds `const x = …;return x` (decides on printed shapes, which the node rule forbids).
- **Work the scriptc work may land first.** If its loose-path removal is merged before this part, the loose return
  cast is already gone: skip it and say so in the PR.

None other found. Checked: no cache format change (the stored JS code changes only by the restored object's return
and the batch `null` parentheses); no marker API change; no public run-types type changes (`FnTypeEntry`, `RTUtils`,
`PureFnEntry` and `PureFnId` stay as they are).

## Design

### End state

1. **The factory says its types once.** No result type on `g_<key>`; no `as unknown as <fn type>` on a loose
   factory's return or on the override redirect's arrow; no `: RTUtils` on `utl` (the `_` rule for an unread `utl`
   stays). The `RTUtils` import goes from a module whose factories no longer name it. The factory's closure types
   lose their result and return cast fields; what stays is what the inner function and lookups print. A form scriptc
   needs stays for the scriptc profile only, behind its capability.
2. **A cast on a value is one node.** The cast accessor carries its type and form itself (one allocation, as a typed
   construct already is), and prints TypeScript-only parentheses when a step is read off it. Callers of value casts
   no longer pass a parentheses form.
3. **One shape per cast.**
   - A branded value is cast bare wherever it is written (object literal value, `.set` argument, right of `=`), so
     "direct read" and its brackets-inside-brackets flag go.
   - The format transform casts its call chain bare: `v.a = (v.a as string).toLowerCase() as T_x`.
   - A batch `null` slot and a batch `null` rest item use one helper: the ternary grouped for TypeScript only, then
     ` as W_x | null`. The JS slot loses its parentheses, `[v[0] === null ? null : …]`. `null` goes last, as in the
     other generated types (`string | null`), in the root signature's tuple types too.
   - An object literal whose type needs the `as unknown as T_x` cast gets no annotation beside it, in the keyed
     copy and in the restored object alike.
   - A union's object pair has one spelling, shared by the read and the write side.
   - A typed-input dependency call asserts `!` only on a read that can be missing: an index or a position, never a
     quoted member name.
4. **A restored object returned at once is returned**, `return {a:v.a,b:v.b}`, with no local and no annotation.
5. **A pure fn's signature is written once**, in the author's body; its alias is read off it.
6. **Known types in the format helpers**, as in the blocker above; `AnyType` leaves the format context.
7. **A mutate lookup takes one value**, `(v: any) => …`, with no rest.

### Stages

1. **Spec check and scriptc gates.** Re-measure the table on the router corpus after parts 1 to 5. Build the scriptc
   suites with the header result, the `utl` annotation, the two loose casts and the derived pure fn alias each
   changed alone. Record each answer; a refusal takes the owner's rule (capability and registry entry), the alias
   excepted. Confirm each entry below still exists.
2. **Cast accessor.** One allocation; parentheses from the steps read off it. Measure allocs/op with the render
   benchmark against main.
3. **One shape per cast.** Branded values, the transform, the batch `null` helper and the order, the literal with its
   cast, the pair spelling, the `!` on quoted members.
4. **The factory says its types once.** Header, loose and redirect casts, `utl`, the `RTUtils` import, the tree
   check's one exemption, with the stage 1 answers.
5. **Restored objects and pure fn aliases.** The returned literal; the derived alias and the end of the separate
   signature text.
6. **Formats and the mutate lookup.** The format context's word types; `AnyType` gone from it; the lookup's rest.
7. **Proof.** Go and JS suites; scriptc suites full and `--fixed-tuples` with no pin raised; the comparison tool's
   full run with its diff explained in the PR; size and speed before and after on the router corpus (the table) and
   the render benchmark.

## Tests

- Go, `go -C ts-go-runtypes test ./pkg/... ./cmd/...`. Expected strings that show a factory header, a loose or
  redirect cast, `utl: RTUtils`, a batch `null` slot, a restored object's `return r0`, a pure fn alias or one of the
  cast forms above change with the output.
- New, Go:
  - A cast accessor is one allocation (`testing.AllocsPerRun`), prints `(v as T).a` in TypeScript and `v.a` in JS when
    read from, and `v as T` with no parentheses when nothing is read from it.
  - Typed bodies (the typed body rows helper): a bracket branded read prints `v['a]b'] as T_x`, a converted one
    `BigInt(v.a) as T_x`, both bare; the format transform prints `toLowerCase() as T_x` with no parentheses around
    the call; a batch `null` slot and rest item print one shape and `| null` last, and the JS slot has no
    parentheses; a quoted member dependency call has no `!`, an index read keeps it; a mutate lookup has no rest; the
    copy and the restored object with an inherited optional name print the cast alone.
  - Restore: an object with only required members returns its literal (`return {…}`, no `r0`) in every restore
    family that built then returned it; one with an optional member or an index signature keeps its local.
  - Factories: a typed factory prints no result type and an untyped `utl`; a loose factory and the redirect return
    their function with no cast, or keep it under a scriptc capability if stage 1 adds one, with a row per profile.
  - Pure fn modules: a typed pure fn's alias is read off its factory and the module typechecks; an untyped one keeps
    `(...args: any[]) => any`; a typed caller's `utl.getPureFn<alias>` still types its result.
  - The tree check over every typed print: the factory's `utl` is the one parameter with no type; every format
    helper's parameters and locals have a non-`any` type.
- JS: the full suites on a bootstrapped host; the typed-output typecheck catches a cast that needs parentheses.
- scriptc: `pnpm miondevx core scriptc-suites` full and with `--fixed-tuples`, no pinned count raised.
- The comparison tool: full run, every diff explained; its parameter `_` check stays clean.
- The heavy end-to-end lane, as on every PR of this feature.

## Docs

`container/website/content/02.runtypes/01.introduction/04.configuration.md`, existing section "Typed Output": its
shortened factory sample loses the header result type and `: RTUtils`. Before opening the PR, run the simplify-docs
pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the
code, and commit it as its own commit.

## Fuzzing

None new: the suites, the scriptc suites and the generated code oracle already run every family over random inputs;
this part changes types, parentheses and where a restored object is named.

## Out of scope

- Every `any` or `unknown` in a body that this feature's list named: the scriptc work on typed generated code, whose
  list now holds them with their measurements.
- The class handler module's types (a handler type written twice, the register function's unread `_id` type):
  part 7, which rebuilds that module as nodes.

## Dropped umbrella entries

Measured on the router corpus (2,083 typed factories over the two runs, see Context); each leaves the list with
this reason.

- 5a2, the typed union prepare repeats `(v as T_ob).may!`: 1 hit; a local per member adds code for no measurable gain.
- 5c2, the typed delegate and the JSON decoder name the wire twice (`let w: W_x;try{w = … as W_x}`): the cast is
  scriptc's checked shape read, and the annotation is what types `w` (an unannotated `let` is an evolving `any` the
  tree check refuses). Neither can go.
- 5c2, a hoisted function repeats the narrowed type of its caller's local (`Exclude<W_x, …>`): 0 hits; a name for it
  needs a new type name in a type module, which this part does not add.
- 6, a tuple with batch nulls spells the root's name once per slot: once the header goes, each tuple type is written
  once per factory (input and wire are different types); a shared name needs a new type name in a type module.
- 6, a cast or a `!` never says how its code ends: a cast always wraps an expression, and an expression needs its `;`
  whatever its last byte (`x={a:1}if(…)` is a syntax error), so a per-print end could only drop a needed `;`.
- 7d1, the raw copy of an unmatched key casts both sides: 4 casts in 2 factories; a typed view before the loop costs
  about what it saves.
- 7d1, a merged union object is typed `Extract<W_u, [-1, unknown]>[1]`: 0 hits; naming it needs a new type name in a
  type module.
- 7d1, an index signature on its own spells its record: 0 hits; the change adds a branch to save a few typed bytes.
- 7d2, a narrowed union wire spells its type on the local (`bindBareObjectWire`): 0 hits; same naming cost as the
  5c2 entry above.
- 7d2, a readonly array is filled as `T_x[number][]`: 0 hits; the item may have no exported name, so a second form
  would ask that per item for a few bytes.

## Limits

- The tuple trim helper keeps an `any` tuple parameter (see Blockers); the user sees nothing of it.
- A cast of glued text still takes its form from its caller; only value casts decide their own parentheses.
- If scriptc refuses a removal, its typed output keeps that form; the `ts` target loses it anyway.

## Done when

- Every entry this part took is done or, if stage 1 refused it, deleted from the list with its reason in the PR.
- The factory header, `utl` annotation and loose casts are gone from the `ts` run (and from the `scriptc` run unless a
  capability keeps one), with the bytes before and after.
- A value cast is one allocation; no restored object is built only to be returned; no pure fn signature is written
  twice; no `any` in a format helper.
- Go and JS suites pass; the scriptc suites pass with no pinned count raised; the heavy end-to-end lane passes.
- The PR shows size and speed before and after and explains the output diff.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
