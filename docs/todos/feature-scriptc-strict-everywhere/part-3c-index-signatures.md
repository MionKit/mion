---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 3c: index signatures, mixed objects and `patternProperties` typed

## Size

`complex`: one Go PR in the type function emitters and the `T_` / `W_` / `C_` printers. It changes the printed value
and wire type of a `patternProperties` object (adds an index signature), may retire or narrow scriptc bug 11's
capability, and touches every JSON family plus removeUnknownKeys for keyed objects. The decisions the owner sees: the
printed type change, and whether bug 11 keeps an exception.

## Problem

After parts 1a and 1b (printers, contract), 2 (coverage test), 3a and 3b, objects with keys the type does not name still
put whole walks on the loose path:

- **Index signature next to a declared prop of another type** (`{id: Date; [key: string]: Date | number}`): its clone
  and compact encoders and decoders (4 families, 10 untyped functions in the wire types suites) are loose. This is
  scriptc bug 11 `mixed-index-signature-write`: a keyed write into an object whose declared fields differ from its
  index signature does not compile (SC1090, any build, strict or not). Capability `LooseMixedIndexSignatures`, scope
  `all`, so the plain typed build takes the same loose path.
- **Remove-unknown-keys of a mixed index signature object** keeps an untyped copy (the bug 11 path).
- **`patternProperties` objects** (`TF.FormattedObject<{id: string}, {patternProperties: {'^x': number}}>`) keep their
  JSON, parse and unknown-keys functions untyped: their `T_` and `W_` print no index signature, so a keyed write never
  type checks, not even in `tsc`.
- **The raw key copy.** Where no signature admits a key, the copy writes it raw for validation to refuse:
  `(r0 as unknown as Record<string, unknown>)[k] = (v as unknown as Record<string, unknown>)[k]` (two `unknown`s).
  Under scriptc (`DataOnlyValues`) it is not written at all; it stays on the plain typed build.
- **The restored object of a keyed walk with an index signature** (`restoredObject`, `canTypeRestoreShape` refuses an
  index signature outside record mode) and parse's object with an index signature: `const r0: any = {}`.
- **On the plain typed build** removeUnknownKeys is loose on any reachable index signature (no `DataOnlyValues`).

Tiny example (bug 11, the registry's repro, scriptc 0.5.1):

```ts
type Row = {a: string; [key: string]: number | string};
const out: Row = {a: src.a};
for (const k in src) { if (k === 'a') continue; out[k] = src[k]!; } // SC1090
```

## Context

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Goal: `scriptc build --strict --tier static-only` everywhere; no `any` and no `unknown` in generated code. Nothing
  stays on the dynamic tier by choice.
- The only allowed exception is a real scriptc bug with a registry entry, minimal repro and scriptc version. Bug 11 is
  one today; this part tries the typed forms below before leaving any site on it.
- Pins only go down; new findings are typed in the same PR or the part stops and asks.
- Typing changes annotations and casts only: JS behaviour, wire and errors stay the same on Node.
- Fix with a general pattern (original part 3 text): each per-kind part types its kinds through the contract and
  removes their predicates from the loose path.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode.

### Decided: every typed build (owner, 2026-12-25)

Part 4 deletes the loose gate on every typed build, so this part types index signatures on the plain typed build too.
Cost here: the raw key copy and the index signature predicate of the removeUnknownKeys gate exist only there (scriptc
has `DataOnlyValues`), and the `patternProperties` object without a declared index signature only holds pattern keys
on the plain typed build (below). Superseded by the decision: "if the owner says no, those three drop out".

### How it works today (main, 2026-12-25)

- Codecs walk an object's member list (`objectMembers`): declared children, then each `patternProperties` entry as a
  synthetic index signature (id `<parent>_pp<i>`, flag `patternKey:<regex>`), so a pattern-keyed value is encoded,
  decoded, cloned and counted exactly like an index signature value. validate, validation errors and the unknown-keys
  families read the patterns as a constraint instead.
- A keyed object is built "declared props in a literal, then a `for (const k in v)` walk writing the other keys":
  `r0[k] = <encode or decode of v[k]>`. A key no signature admits is copied raw (`rawKeyCopy`) on the plain typed
  build, skipped under `DataOnlyValues`.
- **The gate predicate** `looseIndexSig`: a node with `patternProperties` (its `T` / `W` print no index signature), or,
  under `LooseMixedIndexSignatures`, a mixed object (`hasMixedIndexSigObject`: two index signatures of different value
  types, or a declared prop whose value type is not one of the index signature's). It makes the wire families
  (clone and compact encoders), the typed decoders and removeUnknownKeys loose whenever reachable.
- TypeScript already requires a declared prop's type to be assignable to a string index signature's value type, so in
  every legal mixed object the declared values are a subset of the index value. Bug 11 is scriptc refusing the keyed
  write because the written key might be a declared one.
- Related scriptc bugs: bug 10 `template-keyed-record` (a template-keyed record does not compile under `--strict`,
  SC2006, even unused; mion's typed output reads its keys as string, so only user code holding one fails); bug 30
  `computed-write-class-dispatch` (a computed-key write, `Object.assign`, `Reflect.set` or `Object.defineProperty` into
  an object scriptc did not see built as a `{}` literal in the same function makes every class method call in the
  program dynamic: so every keyed write here must go into a literal built in the same function, as today).

### Facts found (re-check each)

Probe recipe: as in part 3a (`mion-bin/mion compile --target scriptc --gen-dir gen`, and `--emit-mode ts
--fixed-tuples` for the plain typed build; read after `createRTFn:`). scriptc could not run on the planning host.

- `{a: string; [k: string]: number | string}`, `{id: Date; [key: string]: Date | number}` and a template-keyed object
  with `id?: string` are loose under scriptc in pjs, ruk, cj, rjs, prs and cjr (`const _r: any`, `const r0: any`,
  hoisted `ctxFn0(v: any, k0: string): any`). The template-keyed one prints
  `T_ = {id?: string; [key: string]: Date | string | undefined}`.
- `FormattedObject<{id: string}, {patternProperties: {'^x': number}}>`: `T_ = {id: string}`, no index signature
  (still true 2026-12-25), and every JSON, parse and removeUnknownKeys family is loose.
  `FormattedObject<Record<string, Date>, {patternProperties: …}>`: loose too; its validator hoists
  `ppSkip = (k: any) => …`.
- A numeric-keyed object has no `any` under scriptc.
- The typed-input validator of an index signature with `Date | number` values reads `(v[k0] as any)`: a union read,
  part 3e.
- Seed table "Generator fallbacks still untyped" (strict `--target scriptc`, `features/wireTypes*`, untyped functions
  `v: any` per type): "index signature next to a Date prop `{id: Date; [key: string]: Date | number}`: pjs, cj, rjs,
  cjr: 10".
- wireTypesEveryNode pin `{SC6101: 5, SC6107: 64}` names "untyped emitter code: index signature by a Date prop" (plus
  recursive array, index signature and union holding undefined, other parts) and "66 on main: the index signature by
  a Date prop row wrote its number | Date values as index pairs, 2 more". This part's share comes off it.

### What the prerequisites will likely change under this plan (re-check here first)

- **Optimisation part 7:** the sibling patterns predicate (`ppSkip`, `(k?: any) =>`) becomes a function construct.
  If its key is still `any` afterwards, this part types it `string` (the key of a `for…in` walk is a string).
- **Optimisation part 6:** a restored object returned at once becomes `return {…}`; keyed objects keep their local.
- **Visitor contract test:** a new kind switch is labelled and row-tested.
- **Parts 1a to 3b:** the gap reasons "patternProperties object", "mixed index signature (bug 11)", "index signature
  in a value copy", "raw key copy" (part 1b lists the raw key copy with object shapes; it lands here, next to the index
  signature walk it belongs to).

## Blockers

- **Bug 11, the keyed write into a mixed object.** Solution, tried in order with the pinned scriptc (stage 1):
  1. Build the object in a local typed by its index signature only, `const r0: Record<string, V> = {id: …}` (V the
     index value, which already covers every declared value), write the keys into it, then hand it back as `T_x`. In
     TypeScript a `Record<string, V>` is not assignable to `T_x` (declared props missing), so this needs one cast
     `r0 as T_x`; probe that scriptc keeps that cast static and that the class dispatch stays static (bug 30: the
     write is into a literal built in the same function).
  2. Write the declared props by name and the other keys into a second literal `const x0: Record<string, V> = {}`,
     then merge with a spread `{...decl, ...x0}` typed `T_x`: probe for static (a spread may run dynamic) and for key
     order (Node keeps declared props first, then extras in source order: the same).
  3. Neither: the site stays the bug-11 exception (it is a listed scriptc bug with a repro), part 4 turns it into its
     marker. Each still-loose site names bug 11.
  Rejected: narrowing the key type (`k as Exclude<string, 'a'>` does not exist in TypeScript); casting each write
  (`(r0 as any)[k]`, the rule).
- **`patternProperties` prints no index signature.** Two cases:
  - The base type already has an index signature (`FormattedObject<Record<string, Date>, …>`): the pattern values are
    a subset of it; `T_` / `W_` already print it. Solution: drop the `patternProperties` predicate for this case; the
    synthetic members are keys of the declared index signature.
  - The base has none (`FormattedObject<{id: string}, …>`): the value holds keys its type does not name. Under
    `DataOnlyValues` (scriptc) the value cannot hold undeclared keys at all (that is what data-only means), so the
    pattern members never see a key: they emit nothing, like the raw key copy, and the object is a plain typed
    object. On the plain typed build `T_` / `W_` print an index signature whose value is the union of the declared
    values and the pattern values (`{id: string; [key: string]: string | number}`), printed through the printers'
    visitor from `objectMembers`, never by text. That object is mixed, so it then follows bug 11's answer above.
  Rejected: printing the index signature under scriptc too (the user's own value type has none, so the typed function
  would not accept the user's value).
- **The raw key copy's `unknown`s** (plain typed build only). Solution: with the object built as `Record<string, V>`
  (bug 11 answer 1) or with the printed index signature, the raw key is just another key: `r0[k] = v[k]` typed by the
  record. If bug 11 stays open, the copy stays inside the bug-11 site. Rejected: keeping `as unknown as Record<string,
  unknown>` (the rule).
- **The restored object refuses index signatures outside record mode.** Solution: the same build as the encoders: a
  `T_x` local (index signature of one value type: TypeScript and scriptc accept the keyed write today, as record mode
  shows) or bug 11's answer for a mixed object. Parse's object with an index signature takes the same builder (part
  3b makes it one builder for clone, compact and parse).
- **The removeUnknownKeys gate on the plain typed build.** Solution: the index signature predicate goes; a mixed
  object follows bug 11's answer. The body is the same as under scriptc for a single-value index signature (re-check
  byte for byte, as part 3b did for optional props).

None other found. Checked: no wire change (the printed index signature is a type; the JSON is the same); no marker API
change; bug 10's template keys are read as string already.

## Design

### End state

- A single-value index signature object is typed in every family on every typed build.
- A mixed object is typed by bug 11's answer 1 or 2, or is the one bug-11 gap left, named, per family.
- A `patternProperties` object is a plain typed object under `DataOnlyValues`, and an object with a printed index
  signature on the plain typed build (then mixed: as above).
- No raw key copy with `unknown`; no restored or parse object `any` for an index signature.
- removeUnknownKeys has no index signature predicate; the remove-unknown-keys copy of a mixed object follows bug 11's
  answer.
- `ppSkip` takes `k: string` if optimisation part 7 left it `any`.

### Stages (each leaves the tree working)

1. **Re-check and measure.** This todo against main; the probe recipe on the shapes above, both builds; with the pinned
   scriptc: bug 11 still open?; answer 1 (`Record` local plus one cast) and answer 2 (spread) as strict builds, with
   a class in the same program for bug 30. Record each answer; a new scriptc bug gets a registry entry with repro and
   version.
2. **Single-value index signatures and the restored / parse object.** Shrink the refusal, one builder.
3. **Mixed objects.** Bug 11's answer in every family plus removeUnknownKeys; narrow or retire
   `LooseMixedIndexSignatures` to what stays (retire the registry entry if bug 11 is fixed upstream).
4. **`patternProperties`.** The printers' index signature on the plain typed build, the data-only skip under scriptc,
   drop the predicate.
5. **Raw key copy, removeUnknownKeys gate, `ppSkip`.** One commit each.
6. **Proof.** Go and JS suites (node, fixed-tuples, ts-emit), scriptc suites full and `--fixed-tuples`, the
   wireTypesEveryNode pin lowered by this part's share to the measured value, part 2's gap list shrunk.

## Tests

- Go, printers: a `patternProperties` object prints its index signature on the plain typed build and none under
  `DataOnlyValues`; the printers' row tests stay green.
- Go, typed bodies (both builds): a single-value index signature object, a mixed object (`{id: Date; [key: string]:
  Date | number}`), a template-keyed object with an optional declared prop, and both `patternProperties` forms, in
  every JSON family, parse and removeUnknownKeys: no `any` / `unknown`, or only the bug-11 gap naming its entry.
- JS: existing index signature, record and `patternProperties` suites on Node and in the ts-emit project, JSON text
  unchanged (key order checked: declared props first, then extras in source order).
- scriptc suites: the index signature by a Date prop row builds with fewer findings; pins only go down.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": the index
signature lines (mixed index signature, `patternProperties`) shrink to what stays under bug 11, or go if bug 11's
typed form works. No other page states these limits (re-check with a search for "index signature" under
`container/website/content/`).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None new: the type fuzz harness generates index signature and record objects; the round trip and the generated code
oracle's base vs head comparison cover the typed forms. Add a mixed-object shape to its object generator if it has
none (re-check).

## Out of scope

- Recursive index signature validator (`{[key: string]: Dict | string}`, val 2 in the seed table) and its hoisted
  `ctxFn0(v: any): any`: part 4 (unsigned hoisted function) and part 5 (validator inputs).
- The typed-input validator's union read `(v[k0] as any)` for `Date | number` values: part 3e.
- An index signature member inside an object union (`Bag | Record<string, number>`): part 3e (gap 4).
- Index signature classes (`Bag`): part 3f for the class side.
- Bug 10 (template-keyed record in user code): nothing in generated code to change.

## Limits

- If bug 11 stays open and neither typed form passes, a mixed object (and a `patternProperties` object on the plain
  typed build) keeps the bug-11 gap in its JSON and unknown-keys functions until scriptc fixes it. Effect: those
  functions run on scriptc's dynamic tier, with the same output.

## Done when

- No `patternProperties`, index signature or raw key copy predicate or `unknown` left; a mixed object is typed or is
  the single named bug-11 gap.
- Part 2's gap list lost this part's rows; Go and JS suites pass; scriptc suites pass with no pin raised, each pin
  this part moved lowered to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
