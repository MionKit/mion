---
type: fix
spec: full-plan
size: complex
status: done
created: 2026-12-26
final-size: complex
---

# Visitor contract test, part 2b: the format transform reaches inside unions, records, Map and Set

## Size

`complex`, upper end: one Go family (the format transform emitter and its noop predicate, in step), three new arms
(union, index signature, Map / Set), typed bodies, then JS suite cases, a router test, a property fuzz and one docs
page. A behaviour change on purpose: the PR carries the `behaviour-change` label. If the typed forms under scriptc
need more than the workarounds named below, stop and ask before growing the PR.

## Problem

The format transform (`createFormatTransformFn<T>()`, and the param sanitizer a mion route runs with
`sanitizeParams: true`, client and server) writes no code for a union, an index signature (a record) or a Map / Set.
Every string format under one of them is silently left as is.

```ts
type Lower = TF.Lowercase;
const fmt = createFormatTransformFn<{a: Lower | null}>();
fmt({a: 'ABC'}); // today {a: 'ABC'}, expected {a: 'abc'}
```

Same for `Record<string, Lower>`, `Lower | number`, `Map<string, Lower>`, `Set<Lower>`, `{a?: Email | null}`.
A route param typed `Lower | null` is never sanitized: the whole params transform is the noop, so the router skips
the sanitize step entirely. The docs page never says these shapes are skipped.

## Context

### How the format transform works today

- One family, `formatTransform` (tag `fmt`), one emitter. It mutates the value in place and returns it. A string with
  a transforming format rebinds itself (`v=v.toLowerCase()`); an object, user class, array or tuple recurses to reach
  its strings; every other kind is the identity (no code). It has no unsupported kind and never throws on purpose.
- Only string formats transform: six format emitters implement the transform, all under the string formats. Number
  and bigint formats never transform.
- A string leaf is not guarded: `createFormatTransformFn<Lower>()(5)` throws a `TypeError`. The router and the client
  catch any throw from the transform and let validation report the real error ("a value with the wrong shape skips
  the transform", validation page). A throw aborts the whole params transform, so the params after it stay raw.
- It runs BEFORE validation (router: decode, then transform, then validate). A format may be valid only after its
  transform (an `Email` with spaces around it). So the transform cannot pick a union member by running that
  member's validator: the validator would refuse the value the transform exists to fix.
- The noop predicate (`isNoopForFormatTransform`, its visitor `formatNoopVisitor`) answers "is this entry the
  identity?" over the type graph. The walker asks it before a dep call and elides the child when it says yes; the
  router and the client skip sanitizing when the params entry is the noop. Soundness is one way: a "noop" verdict
  over a body that does something silently drops a transform. It mirrors the emitter arm by arm today and must keep
  doing so: each new emitter arm and its predicate arm land in the same commit.
- Union, index signature, Map and Set sit on the identity arms. This was a known scope cut, not an accident: the
  emitter's doc comment says "A union arm, Map, Set or Date passes through unchanged", and the predicate's unit test
  calls union identity the "MVP" answer. It never reached the user page. Re-check: read the doc comment above
  `FormatTransformEmitter`, and the union row of `TestNoopType_FormatTransform`.

### Facts, each with how to re-check it

- Today's output. Re-check: a throwaway test in `typefunctions` building by hand `{a: Lower | null}`,
  `Lower | number`, an object with one index signature of `Lower`, `Map<string, Lower>` and `Set<Lower>` (shapes as
  in `formatTransformDump`), rendered with the package's `renderWithDiag` helper for `formatTransform`: every entry
  above the string comes out as the noop short form `init('<id>','<kind>',,true)`; only the string's own entry has
  `v=v.toLowerCase()`. (Run 2026-12-26: confirmed for all five.)
- An optional property `a?: Lower` already works: the serializer strips the `undefined` the checker adds to an
  optional member. `a: Lower | undefined` and `a?: Lower | null` are unions and are skipped.
- Pins of today's behaviour that this part flips: `TestFormatTransform_PinnedOutput` ("Unions and Maps are identity,
  even holding formatted strings"; its `noop` root holds a Map of `Lower` and stops being noop),
  `TestNoopType_FormatTransform` (union row), and the rows part 2 adds (see "Needs from part 2").
- The flat union layout the JSON encoders build (`buildFlatLayoutForm`) already finds a shared, required,
  plain-literal discriminant across a union's object members (`HasDiscriminant`, `DiscName`, `DiscValues`) and
  renders its test (`discCandidateGuard`). The JSON member pick already computes a member's top-level value kinds
  (`valueKinds`: string, number, bigint, boolean, null, undefined, array, object), and `unionMemberValidateCheck`
  renders a member's validator as a check (inlined for a leaf, else a lookup of its validate entry).
- `isStrippedUnionMember` says which union members no family writes (non-data); `SafeUnionChildren` is the member
  order validate uses (atomics first, then object members with supersets before their subsets, then any / unknown).
- The JSON mutate encoder's index signature loop already solves keys: it skips the object's declared keys
  (`publishSiblingNamedKeysForIndexSig`, `siblingNamedSkipCode`), filters template-literal and pattern keys
  (`indexSignatureKeyGuard`), and orders several signatures (`orderIndexSignatures`).
- Map and Set children: `mapKeyValueTypes` and `setItemType` read the inner types through their parameter wrappers.
- Typed bodies: the family's typed form is "written back in place" (`typedBodyInPlace`). The only loose trigger
  today is a readonly node (TS refuses an in-place write to it).
- scriptc: the format transform suites run in the scriptc lane with zero skips
  (`format-transform/StringFormat`, `noCompile: 0, noRun: 0` in the scriptc suites list). Registered scriptc bugs that
  touch these shapes: `mixed-index-signature-write` (bug 11, a keyed write into an object whose declared fields
  differ from its index signature does not compile; capability `LooseMixedIndexSignatures`, read by `looseIndexSig`),
  `computed-write-class-dispatch` (bug 30, a computed-key write into an object scriptc did not build as a literal
  makes every class method call dynamic; no capability yet), `typeof-cast-read-several-arms` (bug 20, capability
  `CastsTypeofOperand`), `typed-union-arms` (unions go member by member, each through its own type).
- Both resolver corpora already run the family: the noop soundness test (`TestNoopPredicate_SoundAgainstEmitters`)
  and the nested diagnostics grid (`formatTransform` row in its families list).
- The type fuzzer wires `formatTransform` but no oracle checks its answers, and its random types hold no
  transforming format. The only fuzz over transforms is the "do it twice" property test over fixed types
  (`test/fuzz/type/transformIdempotence.test.ts`).

### Owner decisions

- 2026-12-26: the gap is fixed in this part of the visitor contract test feature, its own todo and PR right after
  part 2. It is a behaviour change: a generated function answers differently on purpose.
- Rules of this part's design not ruled on by the owner are listed in Blockers 1 and 3 with the rejected options;
  the planner raised them with a recommendation.

### Corrections to earlier notes

- Part 2's notes say the union and index signature identity had "no recorded decision behind it". The predicate's
  unit test names it an MVP scope; the emitter comment states it. Still a gap to fix.
- Part 2's probe stands: the noop predicate is sound today (it mirrors identity arms with `true`). What is wrong is the
  emitter's scope, so this part changes both together.

### Todo check against main (2026-12-26, after part 2, #930)

Range `46f5b5d..2073165` on typefunctions, the resolver, the run-types suites, rpc-router and the string formats page:
part 2's commits only. `formattransform.go`, `noop_types.go`, `walker.go`, `families.go`, `json_prepare.go`,
`kinds.go` and `validate.go` gained labels, nothing else.

- Part 2's rows: the family grid's `notYet = identity` (reason "the format transform does not reach inside this
  shape yet") on union, index signature, record, Map and Set; the noop table's format column (fifth) on union, index
  signature and `noopShapeRows` (record, Map, Set). Flipped here to `code` and `false`, `notYet` and the reasons gone.
- Today's output re-run (throwaway test through `go test -overlay`): all five shapes render the noop short form above
  the string. Confirmed.
- Every helper named above sits where it says; the suite is `format-transform/StringFormat` (`noCompile: 0, noRun: 0`).
- `valueKinds` puts Map, Set, Date, a class and a plain object all in "object", and an array in "array" though
  `typeof []` is `'object'`. So keep arms use its overlap, but transforming members are partitioned by JS shape
  (string, array or tuple, Map, Set, object / class / record), and an object guard excludes arrays, and Map, Set and
  Date when such a member is in the union.
- `atomicStructuralGuard` runs the member's validator, which Blocker 1 forbids for a transforming member: shape guards
  are the plain ones (`typeof`, `Array.isArray`, `instanceof Map` / `Set`, the object guard).
- removeUnknownKeys' union arm already reads each member through its own type (a local cast of the union, then
  `castTS` per member): the typed union arms reuse it.
- The resolver noop corpus holds a transforming format under a union (`FmtInUnion`), none under a record, Map or Set:
  added here.
- Owner decisions and part 2's "Handed to part 2b": unchanged, already in this todo. Part 2's "Map: a rebuild of its
  values" is replaced by Blocker 3 (keys too, in place).

### What shipped, where it differs from the plan above

- Shape guards are the plain ones; transforming members are partitioned by JS shape (string, array or tuple, Map,
  Set, object), never by `valueKinds`. A lone shape takes its plain guard; the object guard excludes arrays, and
  Date, Map and Set when such a member is in the union.
- A discriminant tag is read on the raw union, not through a member cast: a scriptc checked cast throws at run time on
  the other member. Members other than strings are read through their own type (`castTS`), with no alias local.
- An accessor TS does not narrow (an index read, a `!`) is read once into a `let` union local; members write their
  new value to it, and it is written back once. scriptc throws on a `!` past a null, and takes no write to a cast, so
  a dependency call writes to the uncast read.
- Bug 30 tripped (probe: in-place record write plus a class method call, `scriptc build --strict --tier static-only`
  reports the methods on the dynamic tier; the same program writing into a literal built in the function is clean).
  So entry 30 gained the capability `RebuildsRecordsAsLiterals`, on for the scriptc target only: an object-literal
  record is rebuilt as a new literal (`const r0:T={}`, values copied through a cast, then written back). A user class
  with an index signature stays in place (its prototype), on the dynamic tier. The scriptc suites run
  `format-transform/Containers` on the scriptc target too (plain build: its loose case thunks would grow a strict pin).
  A strict-suite proof of static class dispatch is not possible there: the shared harness already puts every class on
  the dynamic tier.
- `ReadonlyMap` / `ReadonlySet` are built as non-serializable classes, never as a Map or Set: they stay the identity,
  so no loose trigger is needed for them.
- The noop fixture of the pinned output holds a Map of plain strings.
- Review fixes: a Map or Set is transformed whole before its `clear()`, so a throw leaves it for validation to report
  (router test); a tag is read only when every object member of the union declares it, else the validator pick; a
  mixed index signature goes loose only when its value is written; the scriptc rebuild types its copy only for a
  catch-all string key (any key a pattern does not own is copied as any); `formatShapeOf` lists every kind.
- A suite case input of a Map of records is built as `Map<string, Record<string, string | null>>`: the scriptc binary
  refuses to convert a Map of `{a: string; b: null}` literals into a Map of records (test input only, the generated
  code is fine).
- The property fuzz checks broken outputs (keep arm dropped, first object member always, Map keys skipped, an array
  read as the object, a throw, a non-idempotent write) in the test itself; dropping the keep arm in the emitter was
  also seen to fail R3. The fixture adds `o: {a: Lower} | string[]`.

## Needs from part 2, leaves to part 3

- Needs part 2 merged: the labels (`//mion:visitor TestFamilyEmitters_EveryKindHasARow` on the emitter,
  `//mion:visitor TestNoopPredicates_EveryKindHasARow` on `formatNoopVisitor`), the family grid and the noop table.
  Part 2 pins the format column's union, index signature, record, Map and Set rows as "identity, the format transform
  does not reach inside this shape yet". This part flips each to `code` (grid) and `false` (noop table) and deletes
  the reason. Find them by that reason text.
- A new helper holding a switch on the kind carries a label under part 1's contract: `every-kind <RowTest>` with a
  row in part 2's every-kind helpers table, or `kind-subset`.
- Part 3 (TS row tests) touches none of these files.

## Blockers

**1. Picking a union member before validation.** The transform must not throw on a value valid for the union, must
not transform a value that belongs to a member with no transform (`Lower | 'ADMIN'` given `'ADMIN'`), and cannot use
a transforming member's validator (it refuses the untransformed value). Solution, in this order (an `else if`
chain, at most one arm runs):

1. Keep arms. Each member with no transform whose value kinds overlap a transforming member's (`valueKinds`) is
   tested first with its own validator. A value valid for it stays as is. `null`, `undefined` and other disjoint
   members need no arm.
2. Transforming members, in `SafeUnionChildren` order:
   - alone in its value kind among transforming members: a shape guard only (`typeof v==='string'`,
     `Array.isArray(v)`, `v instanceof Map`, `v instanceof Set`, the object guard for an object, record or user class);
   - strings sharing the kind with another transforming string: transform first, then that member's validator on the
     result; the first that passes wins, else the value stays (strings are immutable, so trying is free);
   - objects sharing the kind with another transforming object: the union's discriminant value when the flat layout
     has one; else that member's validator on the untransformed value (Limits);
   - arrays, tuples, Maps or Sets sharing the kind: that member's validator on the untransformed value (Limits).
3. Non-data members (`isStrippedUnionMember`) are skipped: the transform leaves them alone, as elsewhere.

Tiny examples:

- `Lower | null` → `if(typeof v==='string'){v=v.toLowerCase()}`.
- `Lower | 'ADMIN'` → the literal is tested first, so `'ADMIN'` stays and any other string is lowercased.
- `{kind:'a'; x: Lower} | {kind:'b'; y: Upper}` → picked by `v.kind`.
- `Email<trim> | Phone<strip>` → trim, check as Email; else strip, check as Phone; else unchanged.

Rejected: validator pick for every member (refuses exactly the values sanitize fixes); first-shape-wins with no keep
arm (lowercases `'ADMIN'`, throws on `{kind:'b'}` given member a's transform); transforming every member in turn
(a required key of the wrong member reads `undefined` and throws); per-property pick over the merged property list the
JSON encoders build (more precise for undiscriminated object unions, but it re-does the object member filtering the
object arm owns: statics, methods, no-setter class members); a new warning diagnostic for ambiguous members (a new
diagnostic for a rare shape, past this part's size; can follow if users hit it).

**2. The noop gate would erase the new code.** A union, record, Map or Set the predicate still calls noop is elided
before the emitter runs. Solution: each predicate arm moves in the same commit as its emitter arm: a union is noop
only when every written member is; an index signature when its value is; a Map when key and value are; a Set when its
item is. The emitter partitions union members with the same predicate, so the two cannot disagree. The noop table's
`NoopPredicateAgreement` check and the resolver's soundness corpus catch a predicate left behind.

**3. Records, Map and Set write in place.** Rule: the family writes into the value it is given and returns it.
- Record: `for(const k in v)` over the keys no declared property owns (the JSON mutate loop's key handling, reused),
  writing `v[k]=...`. Values only: a key is never renamed (Limits).
- Map: snapshot the entries, `clear()`, then `set` each back with its key and value transformed (keys may change, and
  a Map visits entries added during its own iteration). Set: snapshot, `clear()`, `add` each item transformed. Same
  Map / Set object, same order. Two keys or items that transform to the same value collapse into one (Limits).
- Rejected: building a new record, Map or Set (a caller relying on the in-place write sees an untouched nested value;
  a class instance with an index signature would lose its prototype); transforming Map values only (a `Map<Email, X>`
  keeps raw keys).

**4. Typed bodies and scriptc.** New suite cases run in the `ts` emit lane and the scriptc lane (zero skips today).
Solution: every new arm has a typed in-place form: the union arms read each member as that member's type (a cast
where the guard does not narrow, `typeof` and the discriminant narrow on their own); Map / Set snapshots are typed
from the declared key, value and item types. Known shapes that cannot be typed reuse existing capabilities: a record
whose declared fields differ from its index signature goes loose through `looseIndexSig` (bug 11), added to the
in-place family's loose triggers; a `typeof` over a cast read follows `CastsTypeofOperand` (bug 20). Bug 30: the
in-place `v[k]=` write of the record arm. The build session builds `Record<string, Lower>` once with
`scriptc build --strict --tier static-only`; if it trips bug 30, the scriptc profile writes the record into a literal
it builds (a new capability on the existing registry entry, comment naming the id at the site), the plain build stays
in place. Any other shape scriptc refuses: a new registry entry with its repro and version, never a silent loose body
or a suite skip without a bug id. Rejected: making every new arm loose (adds dynamic-tier code the scriptc strict
work must then remove).

**5. Diagnostics now reach transform sites.** Keep arms and validator picks call members' validate entries, so
validate's findings for those members reach a `createFormatTransformFn` site (the walker carries a finding to every
site whose function runs the entry). Expected and correct; the nested diagnostics grid must stay green (a reported
throw exists, inline and named agree). Re-check by running `TestNestedDiagCorpus` after stage 2.

**6. A route's pipeline changes.** A sanitized route whose params were noop because of this gap now runs the split
path (decode, transform, validate) instead of the single-pass parse. Intended (it is the fix); listed in the PR.

None found beyond these. Checked: the mock reads the transform only on a format-annotated leaf (no change); no other
caller reads the format transform entries but the router, the client and `createFormatTransformFn`; Date, URL,
Temporal and other built-in classes keep the identity.

## Design

### End state

- `FormatTransformEmitter.EmitVisitor`: the union, index signature and Map / Set arms leave the identity line. The
  object arm emits one key loop for the object's index signatures after its declared members (the index signature
  arm alone covers a signature reached with no parent, as the JSON encoder does). Date, URL, Temporal, native classes,
  literals, enums and every other kind stay the identity.
- `formatNoopVisitor`: the matching arms (Blocker 2), same commit as each emitter arm.
- A small shared piece for the union pick (member partition, keep arms, shape guards), used by the emitter only.
  Its kind switch carries a label (part 1's contract).
- Typed in-place bodies for every new arm; the in-place family's loose triggers gain `looseIndexSig`.
- The emitter's doc comment says what it reaches; no comment or test keeps the old "identity" wording.
- The string formats page says where transforms reach and the union rule.

### Stages, each leaving the tree green

1. Index signature arm and predicate arm, with their Go tests and typed rows.
2. Map / Set arms and predicate arms, with their Go tests and typed rows.
3. Union arm and predicate arm, with their Go tests and typed rows; flip part 2's rows and the old pins.
4. JS: suite cases (js, `ts` emit, scriptc lanes), the router test, the property fuzz.
5. Docs page, then the comment pass and the docs pass, each its own commit.

Generated output changes only on types holding a transforming format under one of these shapes: check with the output
comparison that no other module moves.

## Tests

- Go (`typefunctions`):
  - Part 2's family grid and noop table rows flipped, reason gone; each broken once on purpose and seen to fail.
  - Focused emitter tests, one per rule, pinning the body: `Lower | null`, `Lower | number`, `Lower | 'ADMIN'`
    (keep arm), two transforming strings (transform then check), a discriminated object union, `User | null`, two
    undiscriminated transforming objects (validator pick), a non-data member skipped, a named member (dep call), a
    noop member elided; a record, a record with declared fields of another format (declared keys skipped), a
    template-literal key; `Map<string, Lower>`, `Map<Lower, number>`, `Set<Lower>`, `ReadonlySet` / readonly record
    (loose); a union inside a record inside a Map.
  - Typed body rows (`ts` and `js` text) for each new arm.
  - `TestNoopType_FormatTransform` and `TestFormatTransform_PinnedOutput` updated (the `noop` root gets a Map with no
    transform).
- Resolver corpus: the noop soundness test and the nested diagnostics grid green; add a corpus fixture with a
  transforming format under a union, a record, a Map and a Set if the corpus has none.
- JS suites: cases in the format transform string group (one per shape above, input to expected), so the js, `ts`
  emit and scriptc lanes all run them.
- Router (`rpc-router`, the `sanitizeParams` block): a route whose param is `{email: TrimLowerEmail | null}` gets the
  clean value; a `Record<string, Lower>` param is cleaned; a valid `5` in a `Lower | number` param passes through and a
  second formatted param is still cleaned (no throw aborts the transform).
- No marker API change: the paired `getRunTypeId` rule does not apply.

## Docs

`container/website/content/02.runtypes/03.type-formats/02.string.md`, existing section "Transformation Rules":

- Transforms reach every place a string format can sit: object properties, array items, tuple slots, record values,
  Map keys and values, Set items and union members. Date, URL and other built-in classes are left alone.
- In a union, a value that already fits a member with no transform stays as it is. Otherwise the member it fits by
  shape transforms it; objects with a shared tag property are picked by the tag; two string members that both
  transform: the first whose transformed value passes its own check wins.
- Two object or array members that both transform and share no tag: the one whose check passes before the transform
  wins, so a value valid only once transformed stays as is.
- Record keys are never transformed. Map keys and Set items that transform to the same value keep one entry.

The PR carries the `website` label (a page changed).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The generated function answers differently on random inputs, so a property fuzz is added (fuzzy-testing skill), in
`test/fuzz/type/` next to the "do it twice" test, over the real compiled functions. One fixed type holding every new
shape at depth: `{u: Lower | 'ADMIN' | number | null; d: {kind:'a'; x: Lower} | {kind:'b'; y: TF.Uppercase};
r: Record<string, TrimLowerEmail>; m: Map<Lower, Lower>; s: Set<TF.Uppercase>; n: Array<Lower | null>}`. Random
values from a seeded generator (random strings in both cases with spaces, random member per union slot; not the mock,
which already applies transforms).

- R1, never throws on a value valid for the type.
- R2, twice equals once: `fmt(fmt(x))` deep-equals `fmt(x)` (the router transforms on both ends).
- R3, reference: a small hand-written expected walker for the fixture type, applying the leaf transforms
  (`createFormatTransformFn<Lower>()` and siblings) by the documented union rule, deep-equals `fmt(x)`.
- R4, valid stays valid: `validate(x)` implies `validate(fmt(x))`.
- Negative controls, each seen to fail: drop the keep arm (`'ADMIN'` lowercased, R3), pick the first object member
  always (R1 throws or R3), skip Map keys (R3).
- A clean run over thousands of seeded values; any failure is shrunk and saved as a plain test. Adding a transforming
  leaf to the random type generator is out of scope: its leaves need a JSON Schema twin for the id oracles, and
  transforms have none.

## Out of scope

- Applying transforms inside the fused parse function (single-pass `parse` for sanitized routes): its own todo, which
  will reuse this part's union rule.
- Record key renaming; transforms on number or bigint formats (none exist).
- The visitor labels, grid and tables themselves: part 2. TS row tests: part 3.
- Typing the remaining loose shapes for the strict native build: the scriptc strict work, after this feature.

## Limits

- Two transforming object (or array, Map, Set) members with no shared tag: the member is picked by its check on the
  untransformed value, so a value valid only once transformed (an untrimmed email inside such a member) is not
  transformed; validation then reports it.
- Order among members that both take a value is the union's validate order, which the user does not write; a
  value both accept is valid either way.
- A value of the wrong shape inside a picked member can still throw a `TypeError`, as a lone string leaf does today;
  the router and client catch it and validation reports.
- Map keys or Set items that transform to the same value collapse to one entry.
- Under the scriptc target a record is rebuilt as a new object, so a reference kept to it holds the old values.
- A sanitized route whose params now transform runs the split path, slower than the single-pass parse.

## Done when

- `createFormatTransformFn` and `sanitizeParams` transform strings inside unions, records, Map keys and values and Set
  items, by the rules above; the emitter and `formatNoopVisitor` agree arm by arm.
- Part 2's format rows (union, index signature, record, Map, Set) flipped, their reason gone; the old identity pins
  updated; the contract test passes.
- Go tests, typed body rows, JS suite cases (js, `ts` emit, scriptc lanes with no new skip unless it names a registered
  scriptc bug), the router test and the property fuzz pass; each negative control seen to fail.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm test`, `pnpm run lint`, the scriptc suites lane green.
- Output comparison: only modules of types holding a transforming format under these shapes changed. The PR carries
  `behaviour-change` (planned at open, owner-approved as this part's purpose) and `website`; the same-behaviour job's
  difference list holds only format transform answers on such types.
- The string formats page lists where transforms reach and the union rule.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
