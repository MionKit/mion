---
type: feature
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 5b: compact restore, parse and encoder calls get the generated compact wire type

## Size

`complex`: one PR across the Go resolver (a new type-position rewrite, the compact families joining part 3f's call
result rewrite and root agreement, the pure function signature reader) and the run-types public types (a new public
type, new overloads, the parse override's input). It adds one abstraction (a type marker the compiler rewrites) and a
TypeScript-only breaking change (compact inputs and outputs stop being `unknown`). Smaller than first planned: the
shared "a call returns the generated function's own type" rewrite and the root agreement, the old first half of this
part, are built by part 3f (owner, 2026-12-25, "3f builds it, 5b reuses"); this part reuses them. If the plan review
still finds it too big, split it in two parts that merge in order: first the compact families on part 3f's rewrite
with their root agreement rows, `CompactJSONShape<T>` as an opaque public type and the compact overloads (stages 2
and 3), then the type marker rewrite, pure function signatures, the parse override and the `JSONShape<T>` extension
(stages 4 and 5). Until the second lands, user code can only hold a compact value through inference.

## Problem

After part 5 every generated compact restore and parse takes the compact wire type `C_x` and returns `T_x`. The public
types cannot say that: the compact wire writes each object as an array of its values in declaration order, and
TypeScript types do not expose key order, so no public type can spell it. Today the compact encoder returns `unknown`
and value-level compact restore and parse take `unknown`. Under scriptc the generated function then sits behind a
public type that differs from its own, so scriptc adapts the function value at every call (SC6107, the dynamic tier),
and a user cannot even write a parameter or a field that holds a compact value without falling to `unknown`.

Tiny example, after part 5:

```ts
const enc = createPrepareForJsonFn<User>(undefined, {strategy: 'compact'});  // public: (value: User) => unknown
const dec = createRestoreFromJsonFn<User>(undefined, {strategy: 'compact'}); // public: (value: unknown) => User
dec(enc(user)); // generated (v: T_x) => C_x and (v: C_x) => T_x behind unknown: adapted, dynamic, every call
```

After this part, in every typed build (emit mode `ts`, which `target: 'scriptc'` forces):

```ts
const enc = createPrepareForJsonFn<User>(undefined, {strategy: 'compact'});  // typed build: (v: T_x) => C_x
const dec = createRestoreFromJsonFn<User>(undefined, {strategy: 'compact'}); // typed build: (v: C_x) => T_x
interface Envelope {user: CompactJSONShape<User>}                              // typed build: {user: C_x}
const env = JSON.parse(body) as Envelope;                                       // one typed JSON.parse
dec(env.user); dec(enc(user));                                                  // static, no conversion
```

In the source the user wrote (and on every JS build) `CompactJSONShape<User>` is an opaque public type: the compact
encoder returns it, compact restore and parse take it, `JSON.parse` output (`any`) is accepted, a plain `User` or an
`unknown` is refused.

## Context

### Status and order

- Blocked like the whole feature (owner, 2026-12-25): no part starts before the generated code optimisation feature
  and the visitor contract test feature are fully merged. Parts 1a to 5 merge before this one; part 6 (typed entry
  walker and native test runner) comes after.
- Part 3f builds the shared call result rewrite (the same-name type export, the typed first overload, the type
  argument edit) and the root agreement (the two-signature encoder type) for the clone encoder (owner, 2026-12-25).
  This part re-checks what part 3f landed and adds the compact families to it; it never adds a second channel.
- Part 5 types every generated compact restore and parse input as `C_x` (the typed wire walk becomes the only body,
  the typed decode delegate goes) and leaves the public value-level compact restore / parse with today's untyped
  input until this part lands (its seam, re-check what part 5 shipped). Between the two merges those calls are
  adapted by scriptc; this part removes that.
- Part 6 measures its baseline after part 5; this part moves the pins of the suites it touches again, so part 6
  takes its baseline after this part too (no code seam: part 6 changes the entry walker, not entry module text or
  the factory overloads).
- The build session re-checks this plan against main first (see "What the prerequisites will likely change").

### Owner decisions

- **3f / 5b order** (owner, 2026-12-25, "3f builds it, 5b reuses"): this part's Blocker 1 mechanism is built by part
  3f, which comes first; this part reuses it and only adds `CompactJSONShape<T>` and its compile rewrite.
- **Name** (owner, 2026-12-25): the public type is `CompactJSONShape<T>`, the compact twin of `JSONShape<T>`.
- **Installed package declarations** (owner, 2026-12-25): a `CompactJSONShape` written in an installed package's
  `.d.ts` is not rewritten; the typed build then fails loudly at the call and the caller casts `as any`. A listed
  exception (the umbrella's list).

- **5b** (owner, 2026-12-25), asked whether value-level compact restore / parse should be refused under scriptc:
  "I don't get this question, we should be generating all types required for the compact json?". Then, offered a new
  step where compile gives the call the `C_` type: chosen. Decision: mion compile gives each value-level compact
  restore / parse call the generated `C_x` input type. No refusal, no `unknown`.
- Options the owner rejected (2026-12-25), from part 5's question 2:
  - (a) keep `unknown` in the public compact input: the slow path the feature removes (dynamic under scriptc);
  - (b) under `--target scriptc`, refuse value-level compact restore / parse with a new diagnostic pointing to
    `createJsonDecoderFn` / `createJsonParseFn` with `strategy: 'compact'` (typed end to end, they take JSON text),
    keeping `unknown` for the forms that never reach scriptc. It was the planner's recommendation ("a compact wire
    value in user code only ever comes from `JSON.parse` untyped, like a root the user typed `any`"); the owner wants
    the types generated, not a refusal. Its premise is also not quite true: the value-level compact encoder hands
    user code a compact value too (checked 2026-12-25: `createPrepareForJsonFn` with `strategy: 'compact'` returns
    the compact wire, typed `unknown` today);
  - (c) chosen: a typed call rewrite in mion compile. Part 5 called it "too big for this part", hence this part.
- Overall rule (owner, 2026-12-25): the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions (a registered scriptc bug with a repro, an external spec forcing `unknown`, or a decision the owner
  listed explicitly).
- Every typed build gets the typed form, not only scriptc (owner rule of the feature: types on every typed build).
- Umbrella rules: nothing stays on the dynamic tier by choice; pins only go down; typing changes annotations and
  casts only, so JS behaviour, the wire and the errors stay the same on Node; scriptc workarounds read a Profile
  capability, never the target; a caller holding an untyped value passes it `as any`, never `as unknown as T`.

### How the involved parts work today

- **Factory calls are marker sites.** A `createX` factory declares a trailing `InjectTypeFnArgs<T, family>` slot. The
  Go scanner finds the call on the original program, resolves `T`'s type id, and the source rewrite inserts the
  generated entry's binding as the trailing argument, with a value import line at the top of the file. Both call
  shapes get the same entry: `createRestoreFromJsonFn<User>(undefined, {strategy: 'compact'}, __rt_FFsn_<id>)` and
  `createRestoreFromJsonFn(user, {strategy: 'compact'}, __rt_FFsn_<id>)`. The rewrite never changes a call's type
  arguments today. Options are compile time: the Go side picks the compact family (`cj` encoder, `cjr` restore, `prc`
  parse, `prck` parse with `checkUnionUnknowns`) and bakes options and data-only depth into the entry key.
- **Entry modules in typed builds** export `export const __rt_<key>: FnTypeEntry = {…, createRTFn: <factory>}`. The
  declared type is the one plain `FnTypeEntry` for every entry on purpose: scriptc copies a list that holds entries of
  several declared types (SC6001), and deps thunks hold entries. The same rule keeps pure function entries a plain
  `PureFnEntry`; the generated code optimisation's part 6 rejected "a typed entry per pure fn" for that reason.
- **The same-name type precedent.** A typed pure function module exports `export type __rt_pf… = <signature>` beside
  its entry const of the same name, and generated code fetches it as `utl.getPureFn<__rt_pf…>(…)`. One import of the
  name brings both the value and the type.
- **Type modules**: `T_x` (value), `W_x` (clone wire), `C_x` (compact wire) live in `<genDir>/types/t|w|c/`. `C_x`
  is an alias of `W_x` for a type with no object and for a class with its own `serialize`. Modules are emitted for what
  entries import; nothing demands a type module on its own today.
- **mion compile already rewrites type nodes in user source.** Under scriptc (batch compile, emitting types, building
  native, or `MION_STRIP_METADATA` for the suites' Node lane) the metadata strip walks every project source's type
  nodes through the AST and the checker and drops format brands; a strip that another rewrite covers whole is dropped,
  a partial overlap is an error. This part adds a second type-position rewrite beside it.
- **Public types today** (run-types): the compact encoder overload returns `(value: T) => unknown` (comment: "The
  compact wire is positional: JSONShape<T> spells the clone wire, so a compact encoder returns unknown");
  `RestoreFromJsonFn` and `ParseFn` take `unknown` for every strategy (part 5 moves clone to `JSONShape<T>` and leaves
  compact). `RTFunctionByKey` types `compactForJson` / `compactFromJson` / `parseCompact*` with the clone-shaped types
  at `T = unknown`. The factories are interfaces with ordered call signatures (an earlier fix: an interface keeps
  `createX<T>()(v)` static under scriptc, a generic function type reached through `as unknown as` does not).
- **The parse override covers compact.** `overrideParse<T>(fn)` registers one pure function that also runs for
  `parseCompact` and `parseCompactUnionKeys` (and every clone and mutate parse): the Go override table maps them to the
  plain parse family, and the run-types parse suite pins it ("routes overrideParse across clone, mutate, and compact
  variants"). The user's function receives the raw wire of whichever strategy was called. The JSON primitives
  (`cj`, `cjr` and the clone / mutate ones) are not overridable.
- **mion's own compact users**: core's route adapter requests `compactForJson`, `compactFromJson` and
  `parseCompactUnionKeys` through multi-family markers and resolves them by family tag at run time. The router is not
  built with scriptc by any part of this feature (part 5 Limit); part 7b2 gives these generic wrappers a typed form
  (owner, 2026-12-25).

### Facts found (re-check each)

Probe recipe: a scratch project with a tsconfig (`strict`, `customConditions: ['source']`, `outDir`, `plugins:
[{name: 'mion', onlyDataTypes: false}]`), `node_modules/@mionjs/run-types` linked to `packages/run-types`, then
`mion-bin/mion compile --target scriptc --gen-dir gen` (and `--emit-mode ts` for the plain typed build). Read the
rewritten source in `outDir` and each entry's `createRTFn:` signature in `gen/types/`. TypeScript facts: `tsc --strict`
(6.0.3) over a tiny file. scriptc could not run on the planning host (its native install was not built: "native
installation is incomplete because its install script did not run"), so every scriptc answer is a stage 1 gate.

1. **The compact wire needs declaration order.** For `interface User {id: number; name: string; at: Date;
   tags?: string[]}` the compact module prints `[number, string, string, C_tags | 0]` (declaration order, an absent
   optional is `0`), while `T_x` prints the keys sorted (`{at: Date; id: number; name: string; tags?: …}`). Nothing at
   the type level gives that order, so a public type can never compute it.
2. **Today's compact signatures under scriptc** (main, 2026-12-25): the encoder entry is `(v: T_x) => C_x`; restore
   and parse are delegates `(v: unknown) => T_x` that cast once into `C_x` and call a typed sibling `(v: C_x) => T_x`
   (part 5 removes the delegate). Same for objects, `{a: string} | {b: number}`, `Date | null`, `Map<string, Date>`,
   a recursive `{n: number; next?: K}` and fixed-length nested tuples.
3. **Root tuples break "the encoder's output feeds the decoder".** Under fixed tuples (always on under scriptc), a
   root tuple whose slot cannot hold `null` takes the batch `null` placeholder: `[bigint, Date]` gets an encoder typed
   `(v: [null | T_x[0], null | T_x[1]]) => [null | C_x[0], null | C_x[1]]`, while its decoder takes `C_x`. Same for
   `[number, string?, ...Date[]]`. The encoder really passes a `null` through (the client places it for a batch
   mapping); the decoder never accepts one. Origin: the wire shape model work typed those slots `null | T` so a typed
   encoder takes the placeholder ("the encoder passes it, the typed `[bigint]` wire refused it"). Re-check: the two
   probes above, read both signatures.
4. **TypeScript cannot infer a second type parameter next to an explicit one.** With `create<User>(…, entry)` every
   type parameter the user did not write takes its default; inference from the entry argument never runs (a `<T, F>`
   overload and a conditional on the entry's type both lost `F`). So an entry whose declared type carries the function
   type cannot type the common static call shape `createX<T>()`.
5. **An unused interface type parameter still infers** from a reference to the same generic interface, but trips
   TS6133 under `noUnusedLocals`, which a project compiling run-types from source (the `source` condition) may set.
6. **An explicit function type argument selects an overload.** With a first overload
   `<F extends (v: never) => unknown>(val: ReturnType<F> | undefined, options, id): F` and the plain overloads after it:
   `create<User>(…)` and `create<User, 2>(…)` skip it (the constraint fails) and keep the plain types;
   `create<__rt_x>(…, __rt_x)`, where `__rt_x` is both the entry const and a function type alias, returns the alias
   type; the value-first `create<__rt_x>(user, …)` accepts the user's value through `ReturnType<F>`.
7. **The generated code optimisation drops the factory's declared result type** (its part 6: "nobody reads the
   header"; the entry's field type types `utl`). Once it lands, the generated function's type is written only in the
   body (the inner function's signature). Its part 6 derives the pure fn alias from the body the same way
   (`export type __rt_pf… = ReturnType<typeof f>` with the factory bound to a module-local name), probe-gated there.
8. **No public way to type the compact wire exists**: no run-types export names it; `JSONShape<T>` documents itself as
   the clone wire and "wider than `W_`" where a type cannot tell.

### What the prerequisites will likely change under this plan

- **Optimise part 6 (types said once):** drops the factory header's result type and its `utl: RTUtils`; derives the
  pure fn alias from the body. Look at: whether the derived alias form landed (reuse it for the same-name type) or
  scriptc kept the header under a capability (then the alias can name the header's type; part 3f settled which form
  the clone encoder uses); the batch `null` tuple types it reshaped ("written once per factory"), which part 3f's
  two-signature encoder type covers and Blocker 3 extends; whether the delegate's
  `let w: C_x; try{w = … as C_x}` is gone (part 5 removes it).
- **Optimise part 7 (nodes for text):** keeps the entry module renderer as text and derives a module's imports from
  what its TypeScript print names. Look at: where the same-name type export and its imports are written.
- **Optimise parts 3 to 5:** bytes and hoisting only; re-measure pins.
- **Visitor contract test:** any kind switch this part adds (the agreement test's per-kind rows, the encoder's root
  signature choice) carries its label and row test from the first commit.
- **Parts 3a, 3f, 5:** 3a's fixed wire for middle-rest tuples (the placeholder slots it keeps); 3f's call result
  rewrite and root agreement as landed, with its probe answers (Blocker 1, Blocker 3); 5's compact seam, its Blocker 1
  outcome and its record of the clone gaps (`JSONShape<T>` against `W_x`, Blocker 11).

## Blockers

1. **Typing the call result: reuse part 3f's channel.** The call must return exactly the generated function's type,
   or scriptc adapts the function value (proven for validators in part 5: public `(value: T) => boolean` against
   generated `(v: T_x) => boolean` keeps native structs). This part designed the channel; part 3f builds it first for
   the clone encoder (owner, 2026-12-25, "3f builds it, 5b reuses"). Solution: the compact families join it:
   - the entry module of each compact family (`cj`, `cjr`, `prc`, `prck`) also exports a **same-name type**: the
     generated function's own type, derived from the body in the form part 3f landed (fact 7: the factory bound to a
     module-local name, the alias read off it), never a second copy of the signature text;
   - the run-types compact factories get the **typed overload first**, selected only by a function type argument
     (fact 6), its options limited to `strategy: 'compact'` with every option the plain overload accepts (no excess
     property error on `{strategy: 'compact', checkUnionUnknowns: true}`), returning that function type; the encoder's
     reuses part 3f's overload if its options already admit compact, else gets a compact twin;
   - the call-site rewrite, at a compact site in a typed build, **replaces the call's type argument list** with the
     same-name type, or inserts one when the call has none (value-first shape), the edit part 3f added for clone
     encoder sites. `T` and the data-only depth are already baked into the entry, so nothing the user wrote is lost.
     The import line already brings the name.
   Stage 1 probes, each with the pinned scriptc under `--strict --tier static-only`, re-run for the compact families
   (part 3f ran them for the clone encoder): the call result is static (0 SC6107 at a call of the result); the
   derived alias resolves for these modules and gets `utl` typed the way part 3f settled; if scriptc refuses the
   derived form, the alias is spelled out for these families (the signature then written twice, a recorded cost).
   Rejected: the entry's declared type carrying the function type, the plan part 3f first had for its encoder
   overload, rejected there too (owner, 2026-12-25; facts 4 and 5: it cannot type `createX<T>()`, and per-entry
   declared types get copied in deps lists); a cast of the returned function at the call (scriptc adapts it, SC6107;
   part 3f rejected it too); an annotation on the user's variable (does not reach inline calls, and adapts when the
   types differ); replacing the whole call with a direct typed getter (loses the factory's identity fallback, its
   value-first id override and its name in errors); a second channel beside part 3f's.
2. **Naming the compact wire in user code.** Inference covers `const w = enc(u)`, but a function parameter, an
   envelope field or a cast needs a name. Solution: a public type `CompactJSONShape<T>`, the compact twin of
   `JSONShape<T>`, that **mion compile rewrites**: in every typed build, each reference in a project source whose type
   argument is fully resolved becomes `C_<id>` of that type, with a type-only import of its compact module. On JS
   builds and in the source the user typechecks it is an opaque brand: the compact encoder returns it, compact restore
   and parse take it, `any` fits, a plain value of `T` or an `unknown` does not (TypeScript's weak type check). The
   scan is a marker site of its own (a type reference, found through the checker by the type's brand, never by text);
   it resolves the id like a marker call (both `getRunTypeId` shapes give the same id), reports what a compact marker
   site of the same type reports (a refused root, `any` / `unknown` under scriptc), and demands the compact type
   module even when no factory call for that type exists. A reference whose argument holds a free type parameter
   (a generic function, a generic alias) cannot get an id: in typed builds it reports
   `marker-unresolved-type-parameter`, the existing error for a marker type argument holding a free type parameter
   (its "marker call" wording becomes "marker site" if needed); JS builds read nothing and report nothing. A
   non-generic alias (`type UserWire = CompactJSONShape<User>`) is rewritten at its declaration. Rejected: a
   structural TypeScript computation (fact 1); a type-level map matched by structure (two types with one shape
   collide, and scriptc would have to evaluate it); module augmentation keyed by type name (names are not unique,
   ids are not something a user writes); `Parameters<typeof dec>[0]` / `ReturnType<typeof enc>` as the main way (needs
   a factory value in scope; scriptc support unproven): it keeps working, the docs need not mention it.
3. **The encoder's output must feed the decoder for every type** (fact 3). With both ends typed, `dec(enc(t))` on a
   root tuple stops type checking in the typed build. Solution: part 3f's root agreement, applied to the compact
   encoder: at a fixed root tuple with batch `null` slots, its function type gets **two call signatures**:
   `(v: T_x) => C_x` first, the placeholder form after. A user value of `T` picks the first, so its result feeds the
   decoder; a batch caller passing a `null` placeholder picks the second. The JS body is unchanged. Part 3f probed
   that scriptc keeps a call through an overloaded function type static; re-check it for a compact root. Part 3f's
   every-kind row test gains the compact rows: the compact encoder's first result type and the compact restore's and
   parse's input type print the same text, with and without fixed tuples. Rejected: `null` in the decoders' root input
   (the restore body would need checked casts that throw natively where Node copies the value, for a placeholder no
   decoder ever receives); dropping the placeholder typing (re-breaks the batch encoder it was added for); a cast in
   user code. The clone side: part 3f gave the clone encoder the same two signatures; whether its result feeds part
   5's public clone input `JSONShape<T>` is part 5's blocker, solved here when needed (Blocker 11).
4. **`JSON.parse` output and untyped values.** `JSON.parse` returns `any`; `dec(JSON.parse(s))` type checks on both
   sides of the rewrite, and under scriptc the `any` is converted at the call, which is part 5's Blocker 1 (its
   recorded outcome applies here unchanged). The fast form, documented as the way: name the wire in the cast or the
   envelope (`JSON.parse(s) as Envelope`, a field typed `CompactJSONShape<Item>`), which the rewrite turns into the
   typed `JSON.parse(s) as C_x` read mion's own JSON composites use: one checked parse, then static calls. A wrong
   shape then throws scriptc's shape `TypeError` at the user's cast, not the parse error (Limit, the same as part 5's);
   JSON text through `createJsonDecoderFn` / `createJsonParseFn` with `strategy: 'compact'` keeps the parse error.
5. **The parse override receives compact values.** After part 5 `overrideParse`'s function is typed by `ParseFn<T>`,
   whose input is the clone wire, yet the same function runs for compact parse. Solution: its input becomes
   `JSONShape<T> | CompactJSONShape<T>` (mutate shares the clone shape); the pure function signature reader, which
   copies the author's written signature into the typed custom function module, rewrites the marker inside it to
   `C_<id>` like a project source; each family's generated redirect passes its own wire. Probe: a parameter typed as
   the union of an object wire and a tuple wire stays static under scriptc when a member is passed. If scriptc makes
   it dynamic, that is a scriptc bug with a minimal repro and a registry entry (the allowed exception), or the part
   stops and asks. Rejected: one override per strategy (a new API and a Node behaviour change, the parse suite pins
   one override for all); `unknown` (the slow path).
6. **The typed overload's value slot.** It is typed from the function type (`ReturnType<F>` for restore and parse,
   the input type for the encoder), so the static shape passes `undefined` and the value-first shape passes the user's
   value with no `unknown` parameter at the user's call. Probes: a value whose type has non-data members (methods) may
   be copied into `T_x` at that one call per factory (SC6001); the `RunType<T>` first argument must be assignable to
   `RunType<ReturnType<F>>`. A failing probe: the value slot takes the run type form only, the value-first call keeps
   its argument typed by an inserted second type argument; if neither holds, stop and ask.
7. **Type-only imports.** `C_` modules export only types, and an `import {C_x}` of a type through a value import
   fails under `verbatimModuleSyntax`. Solution: a replacement can ask for a type-only import; the import block,
   built in Go for both the code and the edits wire, renders those clauses as `import type`. The JS edit applier
   inserts the block verbatim, so it does not change.
8. **Module text must not depend on call sites.** Entry modules are disk cached by key. Solution: the same-name type
   is exported by every entry of the four compact families in typed builds, whether or not a site uses it.
9. **Overlap with the metadata strip.** A `CompactJSONShape<TF.String<…>>` holds a brand the strip would rewrite;
   the marker replacement covers it whole, so the strip is dropped as covered. A brand around the marker
   (an intersection with the reference inside) keeps the reference as a kept node: no partial overlap. Pinned by a test
   with a brand on each side.
10. **Part 3f planned a different channel for the same job.** Part 3f first gave a class with its own `serialize`
    its wire type at the encoder through `FnTypeEntry` gaining a type parameter. Facts 4 and 5 and the deps list copy
    say that form cannot type `createPrepareForJsonFn<Price>()` and may copy entries. Reported to the umbrella owner;
    decided (owner, 2026-12-25, "3f builds it, 5b reuses"): part 3f builds this part's channel and the root agreement,
    and this part reuses them (Blockers 1 and 3). Solved; kept for the record. This part still re-checks what part
    3f landed; never two channels.
11. **Part 5's clone gaps** (found while planning this part, recorded in part 5 as blockers): a clone encoder's batch
    `null` root tuple output may not feed `JSONShape<T>` input, and `JSONShape<T>` is not always equal to `W_x` (it is
    "wider than `W_`" where a type cannot tell), so a clone restore or parse call typed `JSONShape<T>` is adapted by
    scriptc where they differ. Solution, when part 5's record says it is needed: the same machinery covers clone. The
    clone restore and parse families (`rjs`, `prs`, `prst`, `pruk`) join part 3f's call result rewrite (same-name
    type, typed first overload, type argument edit), and in typed builds a `JSONShape<T>` reference in a project
    source or a copied pure function signature, its argument fully resolved, becomes `W_<id>` with a type-only import,
    through the same type marker scan as `CompactJSONShape<T>` (Blocker 2, its free type parameter error and brand
    overlap rules included). On JS builds and in the source the user typechecks `JSONShape<T>` keeps its documented
    meaning. Part 3f's every-kind row test gains the clone decoder rows. Re-check first: part 5's list of types whose
    `JSONShape<T>` differs from `W_x`; an empty list means this blocker needs no work, recorded in the first commit.
    Rejected: changing `JSONShape<T>`'s type-level mapping to match `W_x` (fact 1's limit applies to whatever the wire
    model knows that the type level cannot see, such as a class serializer).

None other found. Checked: no wire change (types only; the JS bodies and module code strings stay byte for byte);
no new runtime path on Node; the router keeps its own resolution (not built with scriptc; its generic wrappers get a
typed form in part 7b2).

## Design

### End state

- **Typed call results.** In every typed build, each compact encoder, restore, parse and union-keys parse call site
  returns the generated function's own type: `(v: T_x) => C_x` and `(v: C_x) => T_x`, through part 3f's call result
  rewrite. Static under scriptc.
- **One name for the compact wire.** `CompactJSONShape<T>` in run-types: opaque in the user's source and on JS
  builds, `C_<id>` in every typed build, in project sources and in copied pure function signatures. The compact
  encoder returns it; compact restore and parse take it (new compact overloads, before the plain ones, the way the
  encoder already has one). `RTFunctionByKey`'s compact keys use the compact function types at `T = unknown`.
- **Root agreement.** For every type, the compact encoder's result (its first signature) is the compact restore's
  and parse's input, part 3f's two-signature form. Fixed root tuples with batch `null` slots carry the second,
  placeholder signature.
- **Clone, when part 5 needs it** (Blocker 11): clone restore and parse calls on the same rewrite, `JSONShape<T>`
  rewritten to `W_<id>` in typed builds.
- **The parse override** takes either wire, typed exactly in typed builds.
- **Reused, not new**: part 3f's call result rewrite (same-name type, typed first overload, type argument edit) and
  its two-signature root encoder type, the marker site resolution and its diagnostics, the same-name type precedent of
  pure functions, the body-derived alias form of the generated code optimisation, the type-position rewrite pattern of
  the metadata strip, the existing interface-typed factories. **New**: one public type, one site kind (a type
  reference marker), the type-only import clause, the compact (and, if needed, clone decoder) families joining part
  3f's rewrite.

### Stages (each leaves Node green)

1. **Re-check and probe.** Part check against main (prerequisites, parts 3f and 5). Record what part 3f landed
   (Blockers 1, 3, 10) and part 5's list of types whose `JSONShape<T>` differs from `W_x` (Blocker 11). With the
   pinned scriptc: the typed compact call result static at a call, the derived alias on the compact modules, the
   overloaded compact root encoder type, the union override parameter, the value slot probes, and part 5's recorded
   outcome for an `any` at a typed parameter. Each answer goes in the todo's first commit; an answer that says stop
   goes to the owner.
2. **Compact families on part 3f's rewrite.** The same-name type on the compact families' entries; the typed
   overloads; the type argument edit at compact call sites, both call shapes; the compact rows of the every-kind
   agreement test, with the two-signature compact root encoder type.
3. **The public type.** `CompactJSONShape<T>`, the plain compact overloads, `RTFunctionByKey`'s compact keys,
   the parse override's input.
4. **The type marker rewrite.** The scan, the id and its checks, the module demand, the replacement with its
   type-only import, the free type parameter error, the pure function signature reader.
5. **Clone decoders, if needed** (Blocker 11). The clone restore and parse families on the rewrite, the
   `JSONShape<T>` marker, the clone decoder rows of the agreement test. Skipped, with the reason in the PR, when part
   5's list is empty.
6. **Tests, suite, pins, docs.** Below; every suite whose pin counts a compact value-level call goes down to its
   measured value; the `!` commit carries the release note.

## Tests

- Go, resolver (marker rule: paired tests, both `getRunTypeId` shapes, at least one asserting the ids are equal):
  - `createRestoreFromJsonFn<User>(undefined, {strategy: 'compact'})` and `createRestoreFromJsonFn(user, {strategy:
    'compact'})` are rewritten with the same entry and the same same-name type argument; likewise the encoder, parse
    and union-keys parse; a call with `<User, 2>` loses both type arguments;
  - mutate sites, clone restore and parse sites (unless Blocker 11 runs), and every JS build keep their rewrite (no
    type argument edit, no alias export); clone encoder sites keep part 3f's;
  - `CompactJSONShape<User>` becomes `C_<id>` with an `import type` line, where `<id>` equals the id of
    `getRunTypeId<User>()` and of `getRunTypeId(user)`; a non-generic alias is rewritten at its declaration; a generic
    function or alias reports `marker-unresolved-type-parameter` in a typed build and nothing in a JS build; a refused
    type reports what its compact factory site reports; a type no factory uses still gets its compact module; brands
    inside and around the reference (Blocker 9);
  - an `overrideParse` function whose written signature names the marker gets `C_<id>` in its typed module.
- Go, type functions: the compact rows of part 3f's every-kind agreement test (compact encoder first result =
  restore and parse input, fixed and not fixed), a row test over every kind under the visitor contract rule; the entry
  modules of the four compact families export their same-name type, as the clone encoder already does, others do not.
- If Blocker 11 runs: the clone decoder rows of the same test, `JSONShape<User>` becoming `W_<id>` with the same
  checks as the compact marker, paired call shapes for the clone restore and parse sites.
- TS type tests (run-types): the compact encoder's result feeds compact restore and parse with no cast; `any` is
  accepted; a plain value of `T` and an `unknown` are refused; a data type argument keeps the plain overloads; the
  parse override accepts both wires.
- devtools: the JS plugin marker tests pair both call shapes for the compact families and the type marker in emit
  mode `ts`; the compile-CLI typed emit check builds a program with a compact round trip, an envelope typed with
  `CompactJSONShape`, `JSON.parse(s) as Envelope`, a root tuple `[bigint, Date]`, a union and a class with its own
  `serialize`, and type checks the rewritten output under every strictness flag it already uses.
- scriptc: a new strict feature suite with that program, pinned at its measured value (target: no finding at a user
  call), and a row passing `JSON.parse(s)` (an `any`) to a typed compact restore, asserting part 5's recorded outcome.
- Node: the parse, JSON round trip and override suites unchanged (types only).

## Docs

- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`: existing section "Encoding Values Inside
  Your Own JSON" (a compact example with an envelope typed by `CompactJSONShape<T>`) and existing section "Typing the
  JSON Output" (`CompactJSONShape<T>`: the compact twin, opaque, exact in typed builds).
- `05.parse.md`: value-level compact parse takes `CompactJSONShape<T>`.
- `06.native-scriptc.md`: the generated files table row for `C_<id>` (also what `CompactJSONShape<T>` becomes in your
  rewritten source), "Native Fast Path" (compact value functions typed), "Compile Checks" (the free type parameter
  error for `CompactJSONShape`), "Compiler Limits" (the shape error at the user's cast, the installed package limit).
- `11.all-compiled-functions.md`: compact signatures. `09.pure-functions.md`: `overrideParse` takes either wire.
- Breaking (TypeScript only): a `!` commit with a release note (compact encoder returns `CompactJSONShape<T>`;
  compact restore and parse take it; cast `as any` or `as CompactJSONShape<T>` where the data starts untyped).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Cheap oracle: the typed emit fuzz lane already type checks emitted TypeScript for random types. Add, per random type,
a compact round trip written through `CompactJSONShape<T>` (encode, hold in a typed envelope field, restore, parse):
the rewritten output must type check. It finds any type whose encoder output and decoder input disagree (Blocker 3)
without scriptc. Written under the fuzzing skill's rules.

## Out of scope

- The public clone input (`JSONShape<T>` against `W_x`): part 5 sets it and records where it differs from `W_x`; this
  part covers clone through Blocker 11 only when that record says so. The clone encoder's call result and placeholder
  typing: part 3f.
- Generic wrappers that read compact families through `getRTFunction` or a multi-family marker (core's route
  adapter): their `T` is unresolved inside the wrapper body, as for every family. Decided (owner, 2026-12-25): part 7b2
  gives them a typed form, no exception.
- A class with its own `serialize` at the encoder, and the shared call result rewrite itself: part 3f (Blocker 10).
- The entry walker and the native test runner: part 6. Every suite strict with the one cast helper: part 8.
- The compact JSON string functions: already typed (`string` in, `string` out).

## Limits

- A `CompactJSONShape<T>` written in an installed package's declarations is not rewritten (only project sources
  are); passing a typed compact value to such a package's function fails to type check in the typed build, loudly,
  until the call casts `as any`. A listed exception (owner, 2026-12-25), in the umbrella's list.
- If Blocker 11 runs, the same holds for a `JSONShape<T>` in an installed package's declarations: the same listed
  exception (owner, 2026-12-25). Both are temporary: installed packages are their own task, the follow-up
  `scriptc-installed-packages-typed.md` (owner, 2026-12-25).
- Under scriptc a wrong-shaped compact value fails at the user's cast or call with scriptc's shape `TypeError`, not
  the parse error (part 5's limit); the JSON string functions keep the parse error.
- `CompactJSONShape<T>` stays opaque in the source the user typechecks, on every build: the positional layout is
  never readable there, by design.

## Owner questions (decided 2026-12-25)

1. The public name: `CompactJSONShape<T>`. Recommended: it reads as the compact twin of the documented
   `JSONShape<T>`. Decided as recommended (owner, 2026-12-25).
2. Installed packages' declarations keep the opaque type (Limits). Recommended: accept as a listed exception, since
   the build fails loudly at the call (never a silent slow path) and rewriting installed declarations would change
   files mion does not own. Decided as recommended (owner, 2026-12-25): a listed exception, in the umbrella's list.

## Done when

- In every typed build each compact encoder, restore, parse and union-keys parse call returns the generated function's
  own type, both call shapes, with paired marker tests; `CompactJSONShape<T>` becomes `C_<id>` in project sources and
  copied pure function signatures, and reports a free type parameter in typed builds.
- The every-kind agreement test passes with its compact rows: the compact encoder's output feeds compact restore and
  parse for every type, fixed tuples included; part 3f's rewrite is the only channel.
- Blocker 11 done (clone decoders on the rewrite, `JSONShape<T>` rewritten) or recorded as not needed with part 5's
  empty list.
- The typed emit check and the fuzz lane type check the compact round trip; the new strict suite is pinned at its
  measured value with no finding at a user call; no pin rose; each touched pin is at its measured value.
- No `unknown` left in any public compact input or output; the parse override takes both wires.
- Docs updated, the `!` commit carries the release note, `final-size` written.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
