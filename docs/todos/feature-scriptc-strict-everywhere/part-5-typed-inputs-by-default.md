---
type: feature
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 5: typed inputs by default, untrusted input keeps its structural checks

## Size

`complex`, at the top: a **breaking change** to the input type of the validator, validation errors, JSON restore and
parse families, across the Go generator, the run-types public types, the overrides, a removed option, mion's own
call sites, tests and four docs pages. If the plan review finds it too big, split it in two pieces that merge in
order: validators and validation errors first (the option goes, the guard goes), then restore and parse (the decode
delegate goes). The name 5b is taken: part 5b (owner, 2026-12-25) gives value-level compact restore / parse their
generated input type through mion compile, after this part. The original guidelines todo said the investigation could
resize it per family; this plan keeps one part because the two halves share the option, the signature table rows and
the docs.

## Problem

Generated functions that read untrusted data take `unknown` at their outer parameter and `any` inside. Typed input is
opt-in (`{typedInput: true}`, validators only). Under scriptc an `unknown` input costs a dynamic conversion at every
call: SC6107 in strict builds, about 50x slower on a flat struct when `typedInput` was added, and every test that feeds
untyped values pays it in its strict pin. The owner sees no benefit left in `unknown` inputs.

Tiny example, today:

```ts
const isUser = createValidateFn<User>();       // generated: function Eq2V_x(v: any): v is T_x
isUser(rawValue);                              // rawValue: unknown, scriptc boxes it (dynamic tier)
const restore = createRestoreFromJsonFn<User>(); // generated entry (scriptc): (v: unknown) => { w = v as W_x … }
```

After this part:

```ts
const isUser = createValidateFn<User>();       // generated: function Eq2V_x(v: T_x): boolean
isUser(typedUser);                             // native struct, static
isUser(rawValue as any);                       // a caller holding untyped data casts at its own call
const restore = createRestoreFromJsonFn<User>(); // generated: (v: W_x) => T_x, the typed wire body
```

The umbrella's original sentence for this part: "Typed inputs (validators and the restore entry taking `unknown` at
the outer parameter) follow the same contract; the typed-inputs todo settles how untrusted input keeps its structural
checks." This todo is that settlement.

## Context

### Status and order

- Blocked by the order of the feature: parts 1a to 4 merge before this one. The feature's prerequisites (optimised
  generated code, visitor contract test, generated mocks) are merged.
- Part 1b (audit and contract) gives every position its type from one contract; part 2's coverage test holds a pinned gap
  list. Part 4 (delete the loose path) leaves **exactly the input row** to this part: its signature table keeps one
  named input row, its gap list holds only input gaps, each marked for part 5, and the `loose` flag itself is gone.
- The sites part 4 hands over, all owned here (supervisor seam, 2026-12-25, part 1b's reason table agrees): validators
  and validation errors and the plain restore / parse families (their inner `any`), their hoisted `v: any` functions
  (count on the router corpus: re-measure at the start), the inner `any` of recursive index signature and recursive
  array validators (part 4 removes their loose gate), the plain error-collector lookups (the bug 1 workaround: re-probe
  it), the fromJson families, and every outer `unknown` parameter.
- Part 6 (typed entry walker, native test runner) comes after; it measures its baseline once this part is on main,
  since every strict pin moves here.
- Checked against main on 2026-12-30. The build session re-checks only what parts 1a to 4 move (last section of
  Context).

### Owner decisions

- **"Generated code has no `any` or `unknown`, inputs included"** (2026-12-15). The investigation decides how, not
  whether. The one hard constraint: untrusted input still gets full structural checks on every target. If a family
  truly cannot take a typed input under scriptc, that is a scriptc bug with a repro in the upstream bug list (the
  workaround registry), not a reason to keep `unknown`.
- **A caller holding an untyped value passes it as `any`** (`value as any`), **not `as unknown as T`**: under scriptc a
  cast to `T` can convert, or break, before the value reaches the function; `any` stays dynamic up to the call.
- Make typed inputs the default, possibly the only form, with a cast at the few call sites that start from untyped
  data.
- Umbrella rules that bind here: nothing stays on the dynamic tier by choice; the only exceptions are a registered
  scriptc bug with a minimal repro and the scriptc version, or a test suite whose subject is untyped input, pinned with
  its reason; strict pins only go down; typing changes annotations and casts only, so JS behaviour, wire and errors stay
  the same on Node; workarounds read a Profile capability, never the target.
- Overall note (owner, 2026-12-25): the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions (a registered scriptc bug with a repro, an external spec forcing `unknown`, or one the owner listed).
- **5a, validators return `boolean`** (owner, 2026-12-25): validators become `(value: T) => boolean`, no longer type
  guards. Breaking, accepted. `createValidateFn<User>()` becomes `(v: User) => boolean`; untyped data is passed
  `as any`; all structural checks still run.
- **5b, compact value-level restore / parse** (owner, 2026-12-25): "we should be generating all types required for the
  compact json". They get the generated `C_x` input type through mion compile in a new part 5b, after this one: no
  refusal, no `unknown`.
- **5c, `createStandardSchema`** (owner, 2026-12-25): keeps its spec-mandated `unknown` input as the one library
  exception, pinned with its reason (the Standard Schema spec requires it).

### How the involved code works today

- **The signature table** (Go, the type functions package) gives each family its outer parameter, inner parameter and
  result. Validate and errors families: outer `unknown`, inner `any`, result `v is T_x` / the errors list. The fromJson
  families (restore `rj` mutate, `rjs` clone, `cjr` compact; every parse family `prs`, `prst`, `pruk`, `prm*`, `prc*`):
  outer `unknown`, inner `any`, result `T_x` through a loose cast. Remove unknown keys, format transform, the clone and
  compact encoders and the class name already take their typed value; the string decoders take `string`.
- **`typedInput` is two things on one option name.**
  - For validators it is a user option (fnHash letter `I`), compiling a sibling validator whose input is `T_x` and
    whose result is `boolean`; same-family children propagate it so nested structs stay native.
  - For restore and parse (clone and compact) the same option marks an **internal typed-wire sibling**: input `W_x` /
    `C_x`, result `T_x`, with its own walk (the typed wire restore and parse visitors). The JSON string composites
    (`createJsonDecoderFn`, `createJsonParseFn`) call it on every target: `JSON.parse(s) as W_x` inside a `try`, the
    catch turning scriptc's shape `TypeError` into the parse error. Under scriptc (the `typed-decode-delegates`
    capability) the plain value-level restore / parse entry becomes a **typed delegate**: `(v: unknown)`, one checked
    `v as W_x` in a `try`, then the typed sibling. A spread tuple keeps the plain body (bug 4, the cast never checks it).
- **The typed-input validator runs every structural check.** Fact, probed 2026-12-25: the JS `code` string of
  `createValidateFn<Order>()` and of `createValidateFn<Order>(undefined, {typedInput: true})` are byte for byte the
  same apart from the function names (`typeof v === 'object' && v !== null && Number.isFinite(v.id) && … ` in both);
  the typed print differs only in annotations, the rest-tuple item cast, a union `(v as any)` cast, `!` on bracket
  reads and `as string` on format reads. In Go, the typed-input flag is read only for those casts, the typed unique
  items check and the typed wire walks; nothing skips a check. Re-check: a resolver test emitting both forms in
  TypeScript mode and comparing their `code` strings (a throwaway test file through `go test -overlay` needs no repo
  edit). **So the seed's premise "`typedInput` checks only formats and bounds and skips the structural checks" is no
  longer true in the generated JS**; the docs sentence ("Never use it for untrusted input") describes what scriptc does
  with a typed input, not what the body does. The real question is what scriptc's conversion does before the body runs
  (Blockers).
- **Node gains nothing and loses nothing from a typed parameter**: types are stripped, and for validators the JS is the
  same (fact above). For restore and parse the JS body changes from the plain walk to the typed wire walk (Design).
- **The public types** (run-types): `ValidateFn<T, D>` is `(value: unknown) => value is DataOnly<T, D>`;
  `GetValidationErrorsFn` takes `unknown`; `ParseFn` and `RestoreFromJsonFn` take `unknown`. The typed-input overloads
  return `TypedValidateFn<T>` = `(value: T) => boolean` and `TypedGetValidationErrorsFn<T>`, selected by
  `TypedValidateOptions` (`{typedInput: true}`). `ParseOptions` and `createStandardSchema` omit `typedInput`. The
  overrides (`overrideValidate`, `overrideGetValidationErrors`, `overrideParse`) take the same fn types, so a user
  override's input follows.

### Call sites that feed validators, restore and parse

- **rpc-router** (via `@mionjs/core`'s marker adapter): request params are `any[]` decoded from JSON; it calls
  `isType.fn(params)` and on failure `typeErrors.fn(params)` inside a `try` that turns a too-deep `RangeError` into its
  own error. Core's own fn types are already `(value: any) => …`. The router is not built with scriptc by any part of
  this feature.
- **rpc-client**: pre-validates the user's typed params (`isType.fn(value)`), typed `T` already.
- **core headers check**: validates a typed headers subset.
- **`createStandardSchema`**: the Standard Schema v1 spec fixes `validate(value: unknown)`; the adapter calls the
  boolean validator, then the errors validator. It already carries a `scriptc-allow SC6107` mark. It stays the one
  library exception (owner, 2026-12-25, 5c).
- A type guard `value is T` that takes `T` proves nothing to TypeScript: a typed validator returns `boolean`.

### Evidence for scriptc's conversions (scriptc 0.5.1)

- A checked cast from an untyped value to a typed wire throws a `TypeError` worded `expected <type> at <$.path>, got
  <kind>`; the run-types shape-error reader maps it to the parse error. The texts are pinned against the scriptc version
  of the workspace (the parse failure from scriptc test).
- Through the JSON string families, every case of the shared wrong-shape table (root not an object, required member
  missing, array a string, array item a number, Date a number, tuple too short, Set an object, Map entry not a pair,
  Map value a string, object null, nested number a boolean, bigint a number, literal another string, literal union
  another string, enum another string, optional member a string, union a boolean) throws the parse error with the same
  expected, path and got on scriptc as on Node (the strict fast path suite runs it, no run failures). The native
  decoder checks the whole wire, so it always throws where the Node decoder may return the value.
- A typed encoder refuses a wrong-typed value passed through `any`, such as `null` in a `[bigint]` slot, where Node
  accepts it (native scriptc page, Compiler Limits): an `any` meeting a typed parameter is converted and checked at
  the call.
- A JSON value is typed as the first union member that fits, and a missing field typed `any` fits, so the binary adds
  the key (a no-run note in the scriptc suites list): a fill, for `any`-typed fields only.
- A typed-input `checkUnknowns` validator rejects an extra key on `JSON.parse(text) as T` under the strict build
  (strict fast path suite): the key scan still sees keys outside `T` there, and also on an `any` built in code
  (probed 2026-12-30).
- Known holes in checked casts: bug 4 (a spread tuple is never checked), bug 16 (a tuple slot typed by a number literal
  is never checked; the binary aborts later), bug 19 (an undefined arm is not narrowed).
- **The restore entry.** Found while adding object-wire class rows: the generated JSON restore entry takes
  `(v: unknown)` and casts `v as C_x` / `W_x`. scriptc cannot adopt an `unknown` into an object wire statically, so
  every restore of an object wire is dynamic (`dyn.adoptable`, SC6107) in every program, not only in tests. A string
  wire casts statically. The entry is the generic typed delegate (rendered by the module writer) for every typed wire,
  not class code.
- **Measured** by hand-patching the four entries of two object-wire classes to take `(v: C_x)` / `(v: W_x)`: SC6107
  dropped by exactly 4, and nothing moved to the decoder, the runner or a bridge. The catch: the entry's
  `try { w = v as C_x } catch` is what turns scriptc's shape `TypeError` into the library's parse error (pinned by the
  parse failure from scriptc test). With a typed parameter a wrong shape fails before the body runs, so typed entries
  need the shape error raised where the untyped value enters (the generated decoder, or the caller) to keep the same
  error on every target.
- **The strict pins that count it.** The seed asked whether the pins counted as "typed restore of untyped JSON" are
  this entry. Checked 2026-12-25 in the scriptc suites list: the classes wire suite now says "+2 per object-wire class
  row: the generated restore entry's (v: unknown) cast into an object wire (dyn.adoptable); typing the entry input
  removes it (verified) but moves the shape error out of the entry"; the unions wire suite says "+2 per row holding a
  colliding union, the generated restore entry's (v: unknown) cast into the union wire (dyn.adoptable), 11 rows", and
  "+1 per tuple member type, the validator the encoder picks it by reads `v: any`". The every-node wire suite still
  says "2 per decoded row (typed restore of untyped JSON)": most likely the same entry, re-check by building one
  decoded row alone before and after.
- **Router corpus counts** (the comparison tool's realistic app corpus, measured by the optimisation work, names of
  2026-12-24): outside the loose factories, the only body `any`s of the `ts` run are the validator inputs, their hoisted
  functions' `v: any` (66 then), the errors lookups' `...rest: any[]` (60 then), plus sites parts 3 and 4 own. The
  optimisation moved both numbers since: re-measure at the start with
  `pnpm miondevx core output-compare --variant rpc-router/ts --variant rpc-router/scriptc --keep`, count in each file's
  text after `createRTFn:` under `node_modules/.cache/mion-compare/results/head/rpc-router/<run>/gen`.

### The generated functions, one by one (the findings the seed asked for)

The native scriptc page's list "Generated code that takes untyped values", classified by what the input really is:

| Family | Input today | What the input really is | Typed form here |
| --- | --- | --- | --- |
| validate (`val`, `vst`, `vuk`) | `unknown` / inner `any` | a `T` value, often untrusted | `T_x` in, `boolean` out (today's typed-input sibling becomes the only form) |
| validation errors (`verr`, `vest`, `veuk`) | `unknown` / inner `any` | same | `T_x`, typed `pth` / `er`, errors list out |
| restore clone / compact (`rjs`, `cjr`) | `unknown`, loose | a JSON value of the wire | `W_x` / `C_x` in (the typed wire walk becomes the only body) |
| parse clone / compact (`prs`, `prst`, `pruk`, `prc`, `prck`) | `unknown`, loose | an untrusted JSON value | `W_x` / `C_x` in, full checks kept in the body |
| restore / parse mutate (`rj`, `prm`, `prmt`, `prmk`) | `unknown`, loose | a JSON value, changed in place | the wire type in, through part 3g's mutate typed form (plain typed build; under scriptc mutate stays refused, owner 2026-12-25) |
| JSON decoder / JSON parse | `string` | JSON text | already typed; their composite now calls the one typed family |
| remove unknown keys, format transform | `T_x` | a typed value | already typed; untyped only on the loose path (parts 3, 4) |
| prepare / JSON encoder | `T_x` | a typed value | already typed; mutate via part 3g (plain typed build only), loose via part 4 |
| JSON schema | none | no input | nothing here (part 4: bug 3 builder) |
| pure functions | the author's types; built-in helpers take `unknown` items | helpers inside generated code, not entry inputs | not here: part 1b lists them; part 7c types the built-in helpers, part 7d the author types mion cannot copy |

### What landed on main since the first draft, and what parts 1a to 4 still change

- **Types said once:** the factory header has no result type and no `utl: RTUtils`, the loose return cast is gone, a
  restored object that nothing writes to is returned directly, `!` stays only on index reads. The typed delegate keeps
  `let w: W_x; try{w = v as W_x}`: this part deletes it.
- **Nodes for text:** the errors families' `pth` / `er` are real parameter leaves, an override redirect prints
  `return (v)=>f(v)`, `okVar` / `cyR` are nodes. The generated body still writes `const cyP:any={…}` for a cycle.
- **Hoisting:** hoisted functions print `ctxFn0=function(v:any):any`.
- **Visitor contract test:** a new RunType kind walk is a visitor with a label (`//mion:visitor <row test>` or
  `//mion:every-kind <row test>`), no `default`, and a row test; an unlabelled one fails the contract test.
- **Generated mocks** call the plain validators inside their rules (Blocker 12).
- **Part 3f:** each clone encoder call returns the generated function's own type in typed builds (the shared call
  result rewrite) and a fixed root tuple's encoder has two signatures. Re-check what landed: Blockers 10 and 11 read
  it.
- **Parts 1a to 4:** the input row is the only `any` / `unknown` left in the signature table; the loose gate, the loose
  fallback and the typed-input toggling inside a loose frame are gone; part 3e gives union member guards a typed
  validator taking the union slot type; part 3a settles rest-not-last and spread tuples; part 3g gives mutate a typed
  form on the plain typed build (scriptc refuses every mutate pick). Re-check each before building.

## Blockers

1. **What scriptc does with a wrong-shaped `any` at a typed parameter: it throws at the call** (probed 2026-12-30,
   scriptc 0.5.1, one native build on this host). Typed-input validator, errors validator and `checkUnknowns` validator
   over `interface U {id: number; name: string; tags: string[]; at: Date; nested: {n: number}; opt?: string}`:

   | Value | Node | scriptc |
   | --- | --- | --- |
   | valid | `true` / no errors | same |
   | `NaN` as `id` | `false` / the `id` error | same |
   | extra field, built in code or from `JSON.parse` | `true`; `false` with `checkUnknowns` | same |
   | missing field, wrong field, wrong item, date as text | `false` / a list | `TypeError: expected number at $.id, got string` |
   | number, `null`, `undefined`, array, string as root | `false` / a list | `TypeError: expected object at $, got null` |

   Every throw is catchable, nothing aborts, nothing is filled in. `v as unknown as U` throws the same text plus a
   line naming the cast, so the owner's `as any` rule stands. So: typed inputs everywhere; the structural check of an
   untrusted value is scriptc's conversion plus the body; mion's own callers that hold untrusted values catch it where
   the call is (Blocker 4); users get the docs rule (Docs). **Stage 1 still probes** value-level parse and restore the
   same way once they take `W_x`, and the known holes of checked casts (bug 4 spread tuple, bug 16 number literal in a
   tuple slot). If one of those aborts or validates as true, stop and ask the owner. Keep the table as a strict suite
   row.
2. **A validator taking `T` cannot be a type guard.** `if (isUser(x)) x.name` on an `unknown` `x` no longer compiles;
   the caller writes `isUser(x as any)` and gets no narrowing. Solution: validators return `boolean`; "turn untrusted
   data into a typed value" is parse's job (`createParseFn` / `createJsonParseFn` return the value). Rejected: keeping a
   TypeScript-only overload `(value: unknown) => value is T` over the typed function (the public type would differ from
   the generated one, so scriptc adapts the function value: SC6107 at every call); `(value: T) => value is T` (proves
   nothing). Breaking: decided (owner, 2026-12-25, 5a), validators return `boolean`, no type guard.
3. **The public input type must match the generated one, or scriptc adapts the function value.** Proven for validators:
   public `(value: T) => boolean` against generated `(v: T_x) => boolean` keeps native structs (the typed-validation
   benchmark, the strict fast path suite). For restore and parse, clone strategy: solution, public input
   `JSONShape<T>` (the clone wire spelled publicly, the type the clone encoder already returns, so an encoder's output
   feeds its decoder with no cast). Stage 1 probe: a strict build of `createRestoreFromJsonFn<U>()(JSON.parse(s))` and
   the parse twin with that public type, SC6107 at the call must be 0; if not, stop and ask. Compact strategy: no
   public type can spell the compact wire (positional objects need the declared key order, which TypeScript types do
   not expose), so `C_x` is unnameable in user code; a compact wire value in user code can only come from
   `JSON.parse`. Decided: compact value-level restore / parse get the generated `C_x` input type through mion compile
   in part 5b (owner, 2026-12-25). This part types the generated compact families' input `C_x` like clone's `W_x`;
   the public compact form keeps today's input until part 5b lands (seam: part 5b removes it). Rejected (owner,
   2026-12-25): keeping `unknown` publicly for compact only (dynamic under scriptc); refusing value-level compact
   restore / parse under `--target scriptc` with a new diagnostic pointing to `createJsonDecoderFn` /
   `createJsonParseFn` with `strategy: 'compact'` (the planner's recommendation; the owner wants the types generated,
   not a refusal).
4. **The shape error moves out of the restore / parse entry.** Today the scriptc delegate's `try` turns scriptc's
   `TypeError` into the parse error. With a typed parameter the conversion runs in the caller. Solution:
   - the JSON string families are unaffected: their composite still does `JSON.parse(s) as W_x` in its own `try`, then
     calls the one typed family;
   - nested reads keep their path handling (the parse error's path joiner already maps a raw shape `TypeError`);
   - mion's own value-level callers (core's marker adapter for the router, `createStandardSchema`) wrap their call:
     a shape `TypeError` becomes the library error (parse error for parse / restore, `false` and one issue or one
     validation error for validators), anything else rethrows. Each wrap reads the error by instance and the existing
     shape-text reader, never by matching user data;
   - a user calling value-level parse / restore with a wrong-shaped `any` under scriptc gets scriptc's `TypeError` at
     their own call (Limit, documented, with the string families as the path that keeps the parse error).
   Rejected: a library wrapper around the returned function (its parameter would need `any` / `unknown`, and the
   conversion already happened at the caller's call into it); keeping the delegate (it is the `unknown` this part
   removes); exporting a new public helper to translate the error (the existing shape-text reader is reachable through
   the run-types utilities for mion's own code; users get the string families).
5. **On Node the restore / parse JS body changes**: the plain walk (in-place dependency assigns, untyped reads) gives way
   to the typed wire walk, so behaviour must be proven equal, not assumed. Facts: the typed wire walks already run on
   Node behind every `createJsonDecoderFn` / `createJsonParseFn` call, and the Node wrong-shape suite passes through
   them. Solution: the optimisation's part 0 check (base and head functions on the same values, same results) on every
   family touched, the parse and JSON suites, and the wrong-shape table run through value-level `createParseFn` too.
   Any difference is fixed in the typed walk (Node behaviour stays). Risks to probe: values JSON never holds but a
   value-level caller can pass (a `Date` object, `undefined`), and in-place assignment the plain restore did that a
   caller might rely on.
6. **The error collectors' `...rest: any[]` is a real scriptc bug workaround** (bug 1, `typed-array-copied-into-untyped-call`:
   a typed array passed to a function scriptc runs untyped is silently copied, so the callee's writes never reach the
   caller; guarded by the overrides suite, the validation error paths suite and the nested order benchmark). A callee
   ran untyped because its input was `any`, which this part removes. Solution: re-run the bug's repro and its guard
   suites with every errors lookup fully typed; if the lists are no longer copied, delete the capability and its
   registry entry; if they still are, the entry stays the allowed exception with the scriptc version re-checked.
7. **Hoisted functions and union arms inherit the input's `any`.** The `v: any` hoisted functions follow the inner
   parameter; the typed errors signature types its hoisted functions' result `any` today. Solution: with the input
   typed, hoisted functions take their caller's type (the contract from part 1b) and return what their body returns
   (`boolean` for validators, the errors list or nothing for errors). A union validator with several complex arms casts
   `(v as any)` under typed input today because the arms cannot narrow `v`: solution, reuse part 3e's member guard form
   (member checks typed with the union slot type as input, narrowing by `in` / `typeof` / `instanceof` before any
   member read; never cast `v` to a member before its test, an early member cast throws on a sibling). Risks: bug 20
   (typeof over a cast read of several arms), bug 19, bug 38 (after a `typeof` scriptc still sees the whole union, so a
   read like `v?.[0]` on a narrowed arm crashes). Also **a union with a template literal string in an array does not
   type check as typed input today** (`` (`id-${string}` | null)[] ``, TS2345,
   `docs/todos/typed-input-of-a-template-array-fails-to-compile.md`): opt-in now, every build of such a type after this
   part. Fix it here if that todo has not landed.
8. **Removing `typedInput` touches the variant machinery.** The option is a fnHash letter, a validate option subset,
   a demand for every composite's typed-wire primitive, a walker flag, a lookup prefix rule and a cache key family.
   Solution: with one form per family the axis goes entirely (Design). Check that no other variant's fnHash moves
   (the generated hash table diff only loses rows) and that the cache format is unchanged apart from fewer entries.
9. **Tests that pass deliberately wrong values stop typechecking.** Rough text count, 2026-12-30, across 205 test
   files: about 3,340 mentions of `createValidateFn`, 1,760 of `createGetValidationErrorsFn`, 530 of `createParseFn`,
   640 of `createRestoreFromJsonFn` (mentions, not wrong-value calls). The table-driven suites go through a few
   helpers whose validator thunk is already widened to `(value: unknown) => boolean`, so they change in one place
   (the thunk becomes `(value: any) => boolean`). In a native run a wrong
   value now throws at that thunk (Blocker 1), so the thunk catches scriptc's shape `TypeError` and returns `false`,
   and the suites that compare the full error list on a wrong shape keep that assertion on Node only. Re-check the real
   number: flip the public types, run the typecheck, count errors per file. Solution: casts `as any` at the call, never
   `as unknown as T` (owner rule); part 8 later makes every suite strict with one cast helper. If the fallout outside
   the table helpers is large enough to push this past `complex`, split as in Size and ask.
10. **A clone encoder's root tuple output may not feed the public clone input** (found by part 5b's planner,
    2026-12-25; the compact twin is part 5b's Blocker 3). Under fixed tuples (always on under scriptc) a root tuple
    whose slot cannot hold `null` takes the batch `null` placeholder: `[bigint, Date]` gets an encoder typed
    `(v: [null | T_x[0], null | T_x[1]]) => [null | W_x[0], null | W_x[1]]`; the decoder never accepts a `null`. Once
    the clone restore and parse take `JSONShape<T>`, `dec(enc(t))` on such a root can stop type checking in the typed
    build. Part 3f, before this part, makes each clone encoder call return the generated function's own type and gives
    such a root a two-signature encoder type (`(v: T_x) => W_x` first), so a user value gets `W_x` back; what is left
    is whether `W_x` feeds `JSONShape<T>`, which is Blocker 11. Stage 1 checks `dec(enc(t))` in the typed build for
    `[bigint, Date]` and `[number, string?, ...Date[]]`, both call shapes. Solution where it fails: part 5b's type
    rewrite, extended to clone (part 5b Blocker 11). Rejected: `null` in the decoders' root input (checked casts that
    throw natively where Node copies the value, for a placeholder no decoder ever receives); dropping the placeholder
    typing (re-breaks the batch encoder).
11. **`JSONShape<T>` is not always equal to `W_x`** (found by part 5b's planner, 2026-12-25). `JSONShape<T>` is a
    type-level mapping of `T`'s props and documents itself as "wider than `W_`" where a type cannot tell (a class
    serializer, a format, a fixed tuple). Where it differs, a public clone restore or parse typed `JSONShape<T>` sits
    in front of a generated function typed `W_x`, so scriptc adapts the function value (SC6107), the same failure as a
    mismatched validator (Blocker 3). Solution: stage 1 lists every kind whose `JSONShape<T>` prints differently from
    `W_x` (a Go or TS type test over every kind, kept as a test) and records the list in the todo's first commit;
    those calls get their exact type from part 5b's type rewrite covering `JSONShape<T>` too (clone restore and parse
    on part 3f's call result rewrite, `JSONShape<T>` rewritten to `W_<id>` in typed builds; part 5b Blocker 11).
    Rejected: changing `JSONShape<T>`'s mapping to match `W_x` (it cannot see what the wire model knows, such as a
    class serializer); keeping `unknown` for those types (the slow path).
    **What holds until part 5b lands:** where `JSONShape<T>` equals `W_x` (Blocker 3's probe) the call is static;
    on the listed kinds the clone restore or parse call stays adapted by scriptc, as it is today through the `unknown`
    input, so no pin rises (each such pin is measured, its comment names the kind and part 5b); a root tuple round
    trip that does not type check in the typed build (Blocker 10) gets a cast `as any` at the call in mion's own tests
    and fixtures, each cast listed in the PR for part 5b to remove; the docs say these calls are exact once part 5b
    lands. Nothing is refused and no `unknown` comes back.
12. **Mock rules call the plain validators with values of another type** (part 7 leaves these to this part: 18 of the
    findings of `scriptcStrictMockRules`, 21 of `inlineFactoryCalls`, spread included). Two forms, both written by the
    mock rules emitter:

    ```ts
    if (validator.fn(value)) …                       // mockFits: value drawn from the other type of the rule
    const fits = mockNarrow(value, validator.fn);    // mockConversion: needs a guard taking `unknown`
    ```

    With a typed input that returns `boolean` neither type checks. Solution: the validator is called with
    `value as any`; the narrowing becomes one cast to the target type followed by the validator. Under scriptc a value
    of another shape throws at the cast (Blocker 1), so there the cast sits in a `try` whose catch means "does not
    fit"; on Node the validator alone decides. `mockNarrow`, its capability `NarrowsMockedValues` and the registry
    entry `value-of-another-object-type` go if nothing else uses them, as does the `: boolean` note on the arrows that
    exist only because the validator was a guard. Re-check first: part 7 may have replaced `mockNarrow` already. Test:
    the mock rules suites on Node and native, same seeds, same values.

## Design

### End state

1. **One form per family, typed input.** The signature table has no `unknown` and no `any` in an input row:
   - validators: outer and inner `T_x`, result `boolean`; errors: `T_x`, typed `pth` / `er`, errors list;
   - restore and parse, clone and compact: outer and inner `W_x` / `C_x`, result `T_x`, body = today's typed wire walk;
   - mutate restore and parse: the wire type in, through part 3g's mutate form (plain typed build only).
   The variant pairs collapse: the typed rows become the family rows.
2. **`typedInput` never existed.** Gone from the public options, the fnHash option list and its letter, the variant
   enumeration and the demand of typed-wire primitives, the walker flag and its lookup prefix rule, the scan's option
   check, the build hints that name it, the diagnostic summary and example that name it, the generated hash table, the
   examples and the e2e container source. No alias, no warning, no test of the old name: an old call site fails like
   any unknown option.
3. **The typed decode delegate is gone**, with its capability and registry entry (`typed-decode-delegates`). The JSON
   composites call the family's plain key, which is now the typed one.
4. **Public types (breaking):** `ValidateFn<T, D>` = `(value: T) => boolean`; `GetValidationErrorsFn` gets a
   `T` parameter (today it only has `Format`) and takes `T` (its pre-seed slots stay), and
   `overrideGetValidationErrors`, typed `PureFunction<GetValidationErrorsFn>` with no `T` today, passes it on;
   `TypedValidateFn`, `TypedGetValidationErrorsFn` and `TypedValidateOptions` go (their shape is now the plain one);
   `ParseFn` and `RestoreFromJsonFn` take the wire input (Blocker 3; compact: part 5b); `ParseOptions` and
   `createStandardSchema` stop omitting an option that no longer exists. The overrides follow their fn types, so a user
   override takes `T` / the wire. `DataOnlyDepthOption` stays (it also stops the build). `RTFunctionByKey` keeps its
   `T = unknown` defaults.
5. **Untrusted input keeps its structural checks**: on Node every check runs in the body (unchanged JS for validators;
   proven-equal JS for restore / parse); on scriptc the conversion at the caller checks the shape (outcome of
   Blocker 1) and the body checks the rest. JSON text stays the recommended entry for untrusted data on scriptc.
6. **mion's own callers**: core's marker adapter and the router keep Node behaviour, types only; core wraps its
   value-level parse / decode / validate calls so a scriptc shape `TypeError` becomes its own error (Blocker 4);
   `createStandardSchema` passes `value as any` and maps a shape `TypeError` to `false` / one issue.
7. **Capabilities that read the flag**: `typed-unique-items` and `typed-set-as-unknown` (bug 14) lose their typed-input
   half (every validator is typed now); `typed-array-copied-into-untyped-call` (bug 1) goes if Blocker 6's probe says so.
8. **Strict pins go down** to the measured value: the classes, unions and every-node wire suites (the entry's
   dyn.adoptable findings, the encoder's `v: any` validator pick), the inline factory calls suite, every suite that fed
   `unknown` values to validators or restore.

### Stages

1. **Re-check and probe.** Part-check against main (prerequisites, parts 1a to 4). Run what is left of Blocker 1's
   probe (parse and restore), Blocker 3's clone probe, Blocker 6's bug 1 repro, Blocker 10's root tuple check and
   Blocker 11's list of kinds whose `JSONShape<T>` differs from `W_x`. Record the answers in the todo's first commit;
   an outcome that says stop goes to the owner first.
2. **Validators and errors typed.** Signature rows, hoisted functions, union arms (Blocker 7), the error-collector
   lookups (Blocker 6), the mock rules (Blocker 12). The validator JS stays byte for byte the same on Node (check with
   the comparison tool).
3. **Restore and parse typed.** The typed wire walk becomes the only body, the delegate goes, the composites call the
   plain key. Part 0 check and the wrong-shape table through `createParseFn` (Blocker 5).
4. **The option goes.** Variant machinery, hash table, scan, hints, diagnostic text (Blocker 8).
5. **Public types, overrides, mion callers.** run-types types, core adapter and router types and wraps, Standard
   Schema adapter, rpc-client types.
6. **Tests and benchmarks.** Casts at wrong-value calls (Blocker 9); the typed-input test folds into the validation
   tests under a name that does not say `typedInput`; the fuzz site list loses its two typed-input sites; the
   typed-validation benchmark shard compares a typed value with the same samples passed `as any` (the cost a caller with
   untyped data pays; under scriptc a wrong shape now throws, so its invalid samples run on Node only).
7. **Docs and pins.** Pages below, pins measured and lowered, `!` commit with the release note.

## Tests

- Go: every family's signature row has a typed input (the signature table's every-family row test); part 2's coverage
  test loses every input gap (its list is empty of part 5 entries); a validator's JS `code` is the same as before for a
  set of kinds (atomic, object, array, tuple with rest, union with object arms, Map, Set, class, format); a restore /
  parse entry is the typed wire body, no delegate, on every target; no fnHash of another variant moves; the scan
  treats `typedInput` like any unknown option.
- JS, Node: the validation, parse, JSON round trip and overrides suites; the wrong-shape table through value-level
  `createParseFn` and `createRestoreFromJsonFn` (same expected, path and got as through the string families); the
  optimisation's part 0 same-behaviour check across every touched family; Standard Schema returns issues for a wrong
  shape; the router's validation error output unchanged (the server validation tests).
- Marker API (validators keep both call shapes): each new or changed marker test pairs the static `<T>()` form and the
  value-first form, as the run-types suites already do.
- scriptc: the strict suites with lowered pins; Blocker 1's table kept as a strict suite row (a wrong-shaped `any` into
  a validator, an errors validator, parse and restore), so a scriptc upgrade that
  changes it fails a test.

## Docs

- `container/website/content/02.runtypes/02.guide/03.validation.md`: existing section "Type Guards" (validators return
  `boolean` on a typed value; untrusted data: parse, or `as any`), existing section "Validation Options" (the
  `typedInput` row goes), existing section "Standard Schema Support" (the "without `typedInput`" clause goes).
- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: "Native Fast Path" (the "Typed boundaries"
  and "Typed-input validation" rows), "Converting Untrusted Input" and its note, "Compiler Limits" (the list of
  functions taking untyped values, the "For a flat object type…" line, and the new limits from Blockers 1 and 4).
- `container/website/content/03.benchmarks/03.runtypes/09.typed-validation.md`: reworded for the new comparison.
- `container/website/content/02.runtypes/02.guide/05.parse.md` and `04.json-round-trip.md`: value-level parse and
  restore take the wire value; `11.all-compiled-functions.md`: signatures; `09.pure-functions.md`: override signatures.
  Grep the content tree for `typedInput`, `ValidateFn`, "type guard" and `unknown` input before closing.
- Breaking: a `!` commit with a release note (validators no longer narrow; inputs typed; `typedInput` removed; cast
  `as any` where data starts untyped).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

No new fuzz test: the type fuzz fixture and the base against head behaviour check already run every family over
random types and values; this part removes two of their sites (the typed-input validator and errors) and changes the
restore / parse bodies, which the base against head check covers.

## Out of scope

- The loose gate, loose fallback, `neverWire` lookup input and every other non-input `any`: part 4.
- Per-kind typed forms (rest-not-last and spread tuples part 3a, objects 3b and 3c, recursion in unions 3d and 3e,
  union member guards 3e, mutate 3g); this part uses them.
- The entry walker and the native test runner: part 6. The run-types library's other `unknown`s: part 7b1 (it keeps
  `createStandardSchema`'s spec input, 5c). Mocking: part 7.
- The public input type of value-level compact restore / parse (mion compile gives each call the generated `C_x`):
  part 5b (owner, 2026-12-25). The exact type of clone restore / parse calls where `JSONShape<T>` differs from `W_x`:
  part 5b's rewrite covering `JSONShape<T>` (Blockers 10 and 11).
- Every suite strict with one cast helper: part 8. Benchmark numbers and pages beyond the typed-validation shard:
  part 9. The guide page's gotchas list: part 10.
- Built-in pure function helpers taking `unknown` items (unique items, canonical JSON, the `checkUnknowns` key scan,
  the cycle walker): part 1b lists them, part 7c types them (owner split, 2026-12-25; no part 3 todo took them).
  Pure function modules writing `any` for an author's type: part 7d.

## Limits

- Under scriptc, a wrong-shaped value passed as `any` to a value-level function is checked by scriptc's conversion at
  the caller (Blocker 1): users get scriptc's `TypeError`, not `false`, the error list or the parse error;
  `createGetValidationErrorsFn` lists errors only for a value of the right shape, where Node lists every error. JSON
  text through `createJsonParseFn` / `createJsonDecoderFn` keeps the parse error on every target.
- The router is not built with scriptc by any part of this feature: it keeps its Node behaviour.
- Standard Schema's spec input is `unknown`: the adapter holds it at that boundary, the one library exception
  (owner, 2026-12-25, 5c).
- Until part 5b lands, the public value-level compact restore / parse keep their untyped input.
- Until part 5b lands, a clone restore or parse call on a kind whose `JSONShape<T>` differs from `W_x` stays adapted
  under scriptc, and a root tuple round trip that does not type check needs `as any` (Blockers 10 and 11).

## Owner decisions (2026-12-25)

1. Validators stop being type guards (Blocker 2): decided as recommended, `boolean` on a typed value; parse is the way
   from untrusted data to a typed value (5a).
2. Value-level compact restore / parse have no public input type (Blocker 3). Options were: (a) keep `unknown`
   publicly for compact only, dynamic under scriptc; (b) under `--target scriptc`, refuse value-level compact restore /
   parse calls with a new diagnostic naming `createJsonDecoderFn` / `createJsonParseFn` with `strategy: 'compact'`,
   keeping `unknown` in the public type for the forms that never reach scriptc (the planner's recommendation: a compact
   wire value in user code only ever comes from `JSON.parse` untyped); (c) a typed call rewrite in `mion compile`
   giving the call the generated `C_x` type (too big for this part). Decided: (c), as its own part 5b after this one
   (owner: "we should be generating all types required for the compact json"). (a) and (b) rejected.
3. `createStandardSchema`'s spec-mandated `unknown` input: decided as recommended, the one allowed exception in library
   code, pinned with its reason (the subject is untyped input by an external spec); it passes `value as any` and maps
   a scriptc shape `TypeError` to issues (5c).

## Done when

- Generated functions take typed input by default, and only typed input: no `unknown` or `any` in any input row,
  hoisted function or error-collector lookup of the validator, errors, restore and parse families; part 2's gap list
  has no part 5 entry.
- Untrusted input still gets full structural checks on every target: Node unchanged (validator JS identical, restore /
  parse proven equal by the part 0 check and the wrong-shape table), scriptc's conversion outcome recorded and pinned by
  a strict suite row.
- `typedInput`, the typed decode delegate and its capability leave no trace; bug 1's capability re-probed and deleted
  or kept with its version.
- Call sites and tests cast `as any` where they start from untyped data; mion's own callers map scriptc's shape error.
- The strict pins are down to the measured values, none raised.
- Blockers 10 and 11 recorded: the root tuple check's answer and the list of kinds whose `JSONShape<T>` differs from
  `W_x`, kept as a test; every interim `as any` listed in the PR for part 5b (allowed by the owner, 2026-12-25: temporary, listed, removed by 5b, no pin rise).
- Docs updated, the `!` commit carries the release note, `final-size` written.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
