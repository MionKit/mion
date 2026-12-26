---
type: feature
spec: guidelines
size: feature
status: blocked
created: 2026-12-15
---

# scriptc: strict native build everywhere, no `any` or `unknown`

## Size

feature: a typing contract for generated code, per-kind typing, typed inputs, typed library code, then every test
suite and benchmark on the strict build. Each part at most complex, its own PR and agent.

## Status

Blocked. No part starts before these are fully merged (owner, 2026-12-25):

- The generated code optimisation feature (every open part: fewer bytes, unneeded spaces, hoisting, dropped work,
  types said once, nodes for text). It rewrites the same typed output this work types.
- The visitor contract test feature (every kind switch labelled, every visitor with a row test). The typing contract
  adds new switches over kinds; they must land under that check.
- The generated mock functions feature (one typed mock function per type, the runtime mock walker deleted). Owner
  (2026-12-26): mocking becomes a generated family, planned and built in its own session before this feature; part 7
  is re-planned once it merges.

Each part's build session re-checks its todo against main first: the plans were written before those landed.

## Intent

Full support for `scriptc build --strict --tier static-only` everywhere: every generated function, the run-types
library, every scriptc test suite and every benchmark shard. `--strict` turns scriptc performance warnings (SC6101
hot dynamic function, SC6107 function value adaptation) into build errors; `--tier static-only` keeps constructs with
no static lowering as build errors. Then the strict build is the gate: any boxing (a value falling back to scriptc's
slower runtime-typed objects) fails the build, regressions cannot slip back in, and benchmarks measure the native
fast path instead of the dynamic tier.

The generator must emit every type scriptc needs, for every node kind: parameters, inlined functions in the body
(`ctxFn*`), locals, literals, dependency calls and returned values, plus exact wire types. No `any` and no `unknown`
in generated code, inputs included, so nothing falls back to scriptc's dynamic tier (SC6107, SC6101).

Fix it with a general pattern, not issue by issue. Today every family has a typed path and a "loose" path, and a
node takes the loose path when the generator has no typed form for it. Each loose decision is a missing typed form
for some node kind. Close those per kind, then delete the loose path.

## Context

### Owner rules

- **Nothing stays on the dynamic tier by choice** (2026-12-15). Every `any` / `unknown` slow path the strict build
  finds is removed, in generated code, the library and the test harness. No limit is "parked", "kept dynamic" or
  "by design".
- **The only allowed exception is a real scriptc bug**: an entry in the scriptc upstream bug list
  (`scriptc_workarounds.json` + its repro) with a minimal repro and the scriptc version. Or a test suite whose subject
  is untyped input, pinned with its reason. The owner's note of 2026-12-25 (below) adds an external spec forcing
  `unknown` and an exception the owner listed explicitly. The full list is under "Allowed exceptions" below.
- **Pins only go down** (2026-12-15): no part may raise a strict scriptc pin, move a suite or row to non-strict, or
  skip a strict row. A part that finds new findings types them in the same PR or stops and asks.
- **Sites `--target scriptc` refuses today are in scope**: rest-not-last tuples and test-local classes each get a
  typed form like any other kind. Only a root the user typed `any` / `unknown` has no static form and stays refused.
- **`strategy: 'mutate'` is an explicit exception, refused with an error** (owner, 2026-12-25; changes the rule above
  for mutate only): "User should not be able to pick mutate in compiler options or functions options when target
  scriptc is selected, mion compiler will error in that scenario". Every pick fails `mion compile` under target
  scriptc (a call's `strategy`, a router's `parser`, any later compile option); mutate is typed on the plain typed
  build only (part 3g).
- **Overall goal** (owner note, 2026-12-25): "the overall goal is still no untyped/slow path ... fix almost all types,
  and the exceptions, should be that, exceptions". An exception is one of: a registered scriptc bug with a repro, an
  external spec forcing `unknown` (the Standard Schema input, part 5), or a decision the owner listed explicitly.
- **Generated code has no `any` or `unknown`, inputs included** (2026-12-15). The one hard constraint: untrusted
  input still gets full structural checks on every target.
- **Typing changes annotations and casts only**: the JS behaviour, the wire and the errors stay the same on Node. One
  owner-decided change (2026-12-25, part 7c): `uniqueItems` compares items by the fields their type declares, on
  every target, so on Node extra undeclared keys no longer make two items different ("Should is unique not be working
  already based on type and not runtime values?"). Listed as a behaviour change in its PR and on the collections
  format page.
- **Types on every typed build** (owner, 2026-12-25): each typed form lands on every typed build (emit mode `ts` and
  target scriptc), not only scriptc. Pure function modules too (owner, 2026-12-25): copies and class / enum imports on
  every typed build; only refusals are scriptc-only.
- **No time limit on code generation** (owner, 2026-12-25): render time is a warning signal only; any abnormal time
  is investigated and explained in the PR, never a stop rule.

### Allowed exceptions, the complete list (owner, 2026-12-25 unless dated)

Anything not on this list is typed. Each exception is pinned with its reason where it lives.

1. **A registered scriptc bug with a repro**: an entry in `scriptc_workarounds.json` with a bug number, a minimal
   repro and the scriptc version; a `scriptc-allow` mark names its registry id.
2. **An external spec forcing `unknown`**: only `createStandardSchema`'s `validate(value: unknown)` input (5c, part
   5), the Standard Schema v1 spec. The Standard JSON Schema boundary (`libraryOptions`, the returned document) is
   not an exception: "No, must be typed" (part 7b1).
3. **The native test runner's deep compare** (`isDeepEqual`, behind `toEqual` in scriptc test binaries only, never
   shipped): stays untyped, marked with scriptc bug 7, only if part 6's probe shows it does not slow other code in
   the binary; otherwise the spread is a scriptc bug with a workaround (part 6).
4. **`strategy: 'mutate'` refused under scriptc**: in compiler options or a function's options, `mion compile`
   errors (part 3g). Mutate is typed on the plain typed build only.
5. **`CompactJSONShape<T>` (and `JSONShape<T>`, if part 5b rewrites it) in an installed package**: not rewritten by
   `mion compile`; the typed build fails loudly at the call and the caller casts `as any` (part 5b). Temporary: the
   follow-up `scriptc-installed-packages-typed.md` removes it (owner, 2026-12-25).
6. **User-written `any` / `unknown` refused under scriptc**: a run type root the user typed `any` / `unknown`
   (`marker-scriptc-any-or-unknown`), a class registration whose stated wire is `any` / `unknown` (part 4, 4b), and
   an explicitly written `any` / `unknown` or an untyped parameter in a user pure function (part 7d; built-in pure
   functions exempt). Plain builds keep today's warning or output for these cases.
7. **Test cases whose subject is untyped input** (2026-12-15), pinned with their reason: test cases with a
   user-written `any` / `unknown` type and the four `deserialize` validation forms that rebuild functions from text
   (`new Function`) are left out of the native test build and still run on Node (part 8a).

Not exceptions: code that never runs under scriptc (the `new Function` rebuild, the runtime class registry, noops of
refused roots) is left out of the scriptc build through the run-types `scriptc` import condition (parts 6, 7b1).
Generic wrappers that pick a function family at run time get a typed form (part 7b2).

### Decisions of the tidy-up (owner, 2026-12-25)

- One umbrella for the whole scriptc goal. The earlier separate scriptc todos that are steps of this goal became
  parts below, every fact carried into the part todo. Blocked or independent ones stay flat, under Follow-ups.
- scriptc work starts only after the generated code follow-ups listed in Status.
- Every part was planned up front (`spec: full-plan`), knowing the prerequisites will move code under the plans.
- Splits after planning (2026-12-25): part 1 became 1a (printers answer type nodes) and 1b (audit and contract) when
  the owner chose to widen the shared printer; part 7b became 7b1 (runtime library) and 7b2 (generic wrappers) when
  two owner decisions pushed it past `complex`.
- Part 3f builds the shared "a call returns the generated function's own type" rewrite that part 5b designed; 5b
  reuses it (owner, 2026-12-25, "3f builds it, 5b reuses"). Order stays.

### How generated code is built today

- The code the Go resolver generates for each type is a tree of code nodes, one factory tree per function, printed
  once as JS and once as TypeScript. A type is a node of its own, so it is in the TypeScript print alone. Every
  decision is taken on nodes; nothing reads printed code back.
- Body annotations and the `W_` / `T_` module declarations read the same wire model, so they agree. A node's type
  names a module (`W_x`, narrowed by position like `W_x[number]`) or spells a small atomic type inline.
- Type text is printed by one printer per output, one `PrintVisitor` switch over every kind (`typeprint.Printer`,
  like the wire type printers), following the visitor rule in `ts-go-runtypes/AGENTS.md`.
- Wire types do not come from the encoder's code: an experiment (2026-12-13) replacing `W_` with
  `ReturnType<typeof encoder>` failed to compile, since bodies annotate their own locals with `W_` and no body infers
  a union's merged wire shape.
- Loose bodies need explicit `any`: when the walker's loose gate fires, argument 0 is typed `any` and the nodes say
  `any` themselves (`v?: any`, `const r0: any = {}`). This work shrinks that gate to nothing.
- Lookup types are not the plain signature: dependency lookups are loosened for the mutate families and for the
  error collectors under a scriptc workaround. Under `fixedTuples` an encoder's input and wires differ from
  `T_` / `W_` / `C_`. Each stays a typed choice made when the node is built.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode. Node types follow the same rule.

## Evidence

The audit of where `any` / `unknown` enter generated code lives in part 1b. The per-kind evidence (known gaps, the
union gaps in detail with their typed forms, the body `any`s handed over by the generated code optimisation) lives in
the part 3 todos, each item in the part that types it; parts 4 and 5 hold the sites they own.

## Parts

Each part: plan, build, PR, merge, before the next starts. A part ticks its line here with its PR number.
Sizes are each part todo's own. Every part is `blocked` until the prerequisites in Status merge.

1a. **Printers answer type nodes**: every type printer, converters included, answers type nodes and the views
    bodies need; module text is their print; byte-identical output. `complex`, open.
    `part-1a-printers-answer-type-nodes.md`
1b. **Audit and contract**: every type position asks one contract over the printers; a gap type node carrying a
    reason; no emitter names `any` / `unknown`. `complex`, open. `part-1b-audit-and-contract.md`
2. **Coverage test**: every kind x family x typed profile, read from the code tree, with a pinned gap list both ways.
   `complex`, open. `part-2-coverage-test.md`
3a. **Atomic, arrays and tuples typed**: rest-not-last tuples get a fixed wire, the tuple trim helper goes.
    `complex`, open. `part-3a-atomic-arrays-tuples.md`
3b. **Object shapes typed**: formatted objects, `{}`, readonly and optional members, keyed-write-order, one restored
    object builder. `complex`, open. `part-3b-object-shapes.md`
3c. **Index signatures typed**: mixed index signatures, `patternProperties`, unknown-keys of mixed objects.
    `complex`, open. `part-3c-index-signatures.md`
3d. **Object unions typed**: the merged record, sub-wrapped props, compact object unions. `complex`, open.
    `part-3d-object-unions.md`
3e. **Union arms typed**: typed union arms on every typed build, the typed member guard, parse union locals.
    `complex`, open. `part-3e-union-arms.md`
3f. **Collections and classes typed**: builds the shared "a call returns the generated function's own type" rewrite
    (clone encoder, root agreement), so a class serializer's wire reaches the encoder type; class slots and rebuild,
    test-local classes, Map / Set. `complex`, open. `part-3f-collections-classes.md`
3g. **Mutate typed**: typed on the plain typed build; under scriptc every mutate pick is refused with an error.
    `complex`, open. `part-3g-mutate.md`
4. **Delete the loose path**: loose signatures, the loose gate, the loose fallback, every `"any"` fallback.
   `complex`, open. `part-4-delete-the-loose-path.md`
5. **Typed inputs by default**: `typedInput` removed, validators take `T`, restore and parse take the wire type;
   untrusted input keeps every structural check. Breaking change. `complex`, open.
   `part-5-typed-inputs-by-default.md`
5b. **Compact calls get their wire type**: compact calls join part 3f's rewrite; a public `CompactJSONShape<T>` that
    `mion compile` turns into the generated compact wire type (and `JSONShape<T>` too if part 5 needs it).
    `complex`, open. `part-5b-compact-calls-get-their-wire-type.md`
6. **Typed entry walker and native test runner**: no class method left dynamic. `complex`, open.
   `part-6-typed-entry-walker.md`
7. **Mocking compiles statically**: re-planned once the generated mock functions feature merges (owner, 2026-12-26):
   the runtime walker is gone by then, so what is left is the mocking leftovers (options, registry, Temporal / `URL`).
   The current plan (one shared mock value type) is superseded for the walker. `complex`, needs re-plan.
   `part-7-mocking-compiles-statically.md`
7b1. **Runtime library typed**: rtUtils, the class registry, schema helpers (the Standard JSON Schema boundary
     typed), parse errors; code that never runs under scriptc left out of its build through a `scriptc` import
     condition. `complex`, open. `part-7b1-runtime-library-typed.md`
7b2. **Generic wrappers typed**: `getRTFunction`, markers covering several families and core's route adapter get a
     typed form. `complex`, open. `part-7b2-generic-wrappers-typed.md`
7c. **Generated code stops calling untyped helpers**: a typed cycle walk per type, typed unknown-key scans, typed
    unique items. `complex`, open. `part-7c-generated-code-stops-calling-untyped-helpers.md`
7d. **Pure functions write no `any`**: copy the author's types, import classes and enums by name, else refuse under
    scriptc. May run beside 7b1 and 7b2.
    `complex`, open. `part-7d-pure-functions-write-no-any.md`
8a. **The strict lane and the cast helper**: every suite built strict at its measured pin, batching kept, the one
    cast helper, the native rule for wrong-shaped values, `RunType<T>` compiling. `complex`, open.
    `part-8a-strict-lane-and-cast-helper.md`
8b. **Atomic and format tables strict**, the typed case form in every family's harness. `complex`, open.
    `part-8b-atomic-and-formats.md`
8c. **Array and tuple tables strict**, fixed-tuples and unique items suites included. `complex`, open.
    `part-8c-arrays-and-tuples.md`
8d. **Object, record and recursive tables strict**, every circular guard suite. `complex`, open.
    `part-8d-objects-and-recursive.md`
8e. **Union tables strict.** `complex`, open. `part-8e-unions.md`
8f. **The rest of the tables strict**, the old untyped case form deleted. `complex`, open.
    `part-8f-rest-of-the-tables.md`
8g. **Remaining feature files and close-out**, the guide page, the cast budget at zero. `complex`, open.
    `part-8g-features-and-close-out.md`
9. **Every benchmark shard strict**, numbers re-run, benchmark pages updated. `complex`, open.
   `part-9-every-benchmark-strict.md`
10. **Every scriptc gotcha on the guide page**, after every other part. `medium`, open.
    `part-10-gotchas-on-the-guide-page.md`

## Follow-ups

Flat todos outside the feature's build order, each with what it waits for:

- `scriptc-union-class-arm-target-parity.md`: a registered class's union member index differs between targets (a
  wire bug on main). Waits for nothing; build any time.
- `scriptc-upstream-bug-reports.md`: file the scriptc bugs of the workaround registry upstream. Waits for nothing.
- `scriptc-collection-brand-parity.md`: one collection metadata encoding on every target. Waits for a scriptc release
  fixing the branded collection bug.
- `wire-types-native-leftovers.md`: wire type rows still Node-only or loose under scriptc. Waits for scriptc fixes
  (its class row moved into part 3f).
- `scriptc-router-batch-input-from.md`: batch `inputFrom` wire shape. Waits for scriptc support in `@mionjs/router`.
- `scriptc-installed-packages-typed.md`: installed packages' types reach scriptc as the exact generated types, no
  cast; likely a new architecture for packages (owner, 2026-12-25). Waits for part 5b.

## Direction

The implementer plans each part. Measure first: build rows alone with `--strict --tier static-only` and list every
SC6107 / SC6101 with its generated function (`scriptc coverage --explain-dynamic`). Check `scriptc_workarounds.json`
before choosing a typed form and reuse an existing workaround. Strict pins in `scripts/core/scriptc-suites.mjs` go
down with each part to the measured value.

## Docs

The native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`), existing sections
"Native Fast Path" and "Compiler Limits": remove each limit as its part lands. Benchmark pages refreshed in part 9.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The coverage test passes with an empty gap list, or only gaps naming a listed scriptc bug with a repro.
- No `loose` signature, loose gate or `"any"` fallback left in the generator.
- Every scriptc test suite and benchmark shard builds with `--target scriptc` + `--strict --tier static-only`
  (pinned exceptions only), with no `as any` / `as unknown as` casts in fixtures or harness outside the one helper.
- The strict pins are down to the measured value; benchmarks re-run, every nested / flat pair reported against the
  3x bar relative to Node. A miss is chased to an untyped operation in generated code and fixed; once all code is
  proven typed, a remaining miss is flagged as a finding, not a blocker (owner, 2026-12-25).
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
