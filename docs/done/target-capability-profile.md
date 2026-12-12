---
type: chore
spec: guidelines
status: done
created: 2026-12-12
---

# Target capability profile and one registry of scriptc workarounds

## Intent

Emitters stop asking "is the target scriptc?". They ask about capabilities ("can compare a constructor
statically", "needs an unknown cast around `JSON.stringify` for this flow", "can compile a branded collection").
One profile per target answers them, decided once. Each capability that exists because of a scriptc limit names its
upstream bug, so the scriptc workarounds live in one registry. When a scriptc release fixes a bug, flipping one
entry removes the workaround everywhere, and the docs and test pins that depend on it can be checked.

Architectural refactor. Plain JS output stays byte-identical. Typed output stays identical unless a step says why.

## Why (evidence)

- `ctx.Scriptc()` is read at about 15 sites in 9 files (`class_serializer.go`, `emitter.go`, `json_prepare_clone.go`,
  `kinds.go`, `remove_unknown_keys.go`, `typed_wire.go`, `typed_wire_union.go`, `union_flat_layout.go`,
  `unique_key.go`, `unknownkeys_shared.go`); typed-mode checks at about 64 sites in 19 files. Each emitter decides
  alone what scriptc can do, and nothing records why the branch exists or when it can go.
- Scriptc workarounds are spread out with no single home: the `JSON.stringify` cast and its flow analysis
  (`scriptc_stringify.go`, `PlainStringifyIDs`), the `#collection-brand` package import, the `checkUnknowns`
  key-count fast path gate (`countFastPathN`), the class registration call-site rewrite, `scriptc-allow` comments
  in emitted code and in run-types sources (about 166 in 15 files), and more.
- The scriptc upstream bug list (`docs/todos/scriptc-upstream-bug-reports.md`) and the guide's "Waiting on scriptc
  Fixes" table list the bugs, but nothing ties an entry to the code that works around it.

## Direction

- Inventory every target or mode branch in `ts-go-runtypes/pkg` (`Scriptc()`, `Typed`, typed input, `fixedTuples`,
  emit mode) and every scriptc workaround in Go, run-types sources and package `imports`. For each: what it
  decides, why, and which upstream bug, if any.
- Design the profile: a Go type built once per compile from target and options, carried on the context, with one
  method per capability. A registry of workarounds, each with its upstream bug number, the capability it sets, and
  where its pins and docs lines are.
- Replace the branches with capability reads, family by family; byte-identical plain JS after each step.
- A check (Go test or script) that every registry entry matches a bug list entry and, if users can hit it, a line in
  the guide's "Waiting on scriptc Fixes" table, and the reverse.
- Mode combinations that cannot happen are rejected where the profile is built, not checked in emitters.
- Coordinate with the wire-shape model todo (scriptc-only wire choices are capabilities the model reads).

## Architectural decisions

Every design decision (capability names, where the profile lives, what stays a mode flag and what becomes a
capability, registry format) is sent to the orchestrator as it is taken, for the owner, and recorded in this spec.

## Done when

- No emitter reads the target directly; capabilities only.
- Every scriptc workaround is in the registry, tied to its bug entry and docs line, and the check runs in CI.
- Plain JS byte-identical; strict pins only go down.
- simplify-docs and simplify-comments passes, each its own commit.

## Plan: capability profile (approved 2026-12-12)

```text

== 1. Inventory summary (grouped) ==

Where the target flows today: cli (--target, defaults emit-mode ts + fixed-tuples, validateTargetConfig rejects scriptc without ts or fixedTuples)
-> resolver.Options.Target -> RenderOpts.Scriptc (render.go:49) -> Walker.Scriptc -> ctx.Scriptc().
Also: diskcache fingerprint (Scriptc input, v16), batchcompile RecordGeneratedModules, 5 direct Target.IsScriptc() reads in the resolver,
CloneWireTypeGen.nonDataNull. Typed = EmitMode.EmitsTypes(); never derived from target. typedInput = a per-call variant option, not a compile option.

A. Scriptc target, by design (no upstream bug; scriptc's static model):
 A1 class handlers: registry branch dropped, typed h/<id> handler ser/des: class_serializer.go (5 sites), parse.go:378-401, typed_wire.go:215,227,841,861,
    remove_unknown_keys.go:88,552 (no untyped Object.create), noop_types.go:290,293, union_flat_layout.go:251, json_restore_clone.go:174 (D_<id>),
    walker.go:874 returnsRegisteredClass, module.go:591 cache bypass, resolver class_registration.go:250,328 + scan.go:851, typemodules h/ modules.
 A2 data-only values (a T_<id> holds no non-data member or stray key): kinds.go:263 rawKeyCopy, remove_unknown_keys.go:154,274,378,
    typed_wire.go:1154,1161, json_prepare_clone.go:403,812, json_wire_type.go:38/338 (non-data prints null: scriptc cannot spell never).
 A3 typed union arms per member + undiscriminated diagnostic: union_flat_layout.go:593, json_prepare_clone.go:883,897, typed_wire_union.go:12,16,
    walker.go:751,758,790,800 (useLooseInner union roots), remove_unknown_keys.go:525 (?. does not narrow).
 A4 typed delegate (plain wire entry -> its typed-input sibling, one checked cast): typed_delegate.go:14, module.go:198.
 A5 native speed: unknownkeys_shared.go:181 countFastPathN off (dynamic v.constructor compare slower than the key scan).
 A6 typed uniqueItems check instead of the pure fn: unique_key.go:16, formats/structural/arrayformat.go.
 A7 resolver guardrails: scan.go:791,943 any/unknown refusal (scriptc_walk.go:49), scan.go:1092 mutate refusal, typemodules.go:124 unprintable wire diag,
    batchcompile RecordGeneratedModules (maps native findings to calls).

B. Upstream bug workarounds (14 bugs in the bug list), with Go sites:
 #1 typed array copied into untyped fn: tsmark.go errorCollectorTags/keyLookupTypeOf (untyped pth/er), json_composite.go circular any root. Keyed on TypedInput/Typed today.
 #2 tuple-branded string members: emitter.go:490 formatValExpr, formattransform.go:61-64. (+ test Member.handle)
 #3 recursive JSON union literal: tsmark.go:196 jsc row loose.
 #4 typed JSON.parse skips spread tuples: walker.go:749, json_composite.go:143, typed_delegate.go:17, json_restore_clone.go:129 (all `!FixedTuples && reachesSpreadTuple`).
 #5 generic mapped type: run-types classSerializerRegistry.ts untyped body (JS only, no Go site besides A1 rewrite).
 #6 branded collections: package.json #collection-brand scriptc condition (JS only).
 #7 recursive union with Set/Map arm: no workaround (listed only).
 #8 Date method on element: emitter.go:482 depValExpr `!`.
 #9 typed Set of recursive union from untyped: pure-fns-utils.ts `unknown` params (JS) + A6.
 #10 template-keyed records: kinds.go hasTemplateKeyedIndexSig, walker.go useLooseInner, json_composite.go:128, json_prepare_clone.go:384, json_restore_clone.go:155.
 #11 mixed index sig keyed writes: kinds.go hasMixedIndexSigObject / untypedIndexTarget, same readers as #10.
 #12 SC3001 stringify of function-tainted data: json_composite.go:165,352, resolver scriptc_stringify.go (whole file), dispatch.go:688, PlainStringifyIDs. Keyed on Typed, not target.
 #13 optional/rest tuple value: typed_wire.go:672, walker.go:776.
 #14 Set<T> as ReadonlySet<unknown>: unique_key.go:35.
 Note: #1, #4, #12, #13 (and others) apply to ALL typed output, not only target scriptc, because typed output is what scriptc builds
 (the Node-target native lane compiles it).

C. Typed / FixedTuples / TypedInput mode branches (~236 rows in typefunctions, ~45 in resolver):
 - Typed: ~150 rows, almost all tsAnn/tsMark spans (stripped from JS). NOTE: their `as X` casts are run-time checks under scriptc.
 - FixedTuples: ~45 rows, all real wire-shape choices (json_prepare*, json_restore*, parse, noop, kinds, json_shared, schema doc, runtype ids).
 - TypedInput: validators = signature only; rjs/prs/prst/pruk = the W->T non-mutating decode path (every target).
 - Scriptc workarounds keyed on Typed instead of target: castStringify (#12), typed pureFnFetch (emitter.go:364), redirect fixed arity (override.go:71).

D. JS-side workarounds (no Go flag): 166 scriptc-allow lines in 15 run-types files (SC6107 x153, SC6001 x13, SC6101 x2; untyped overload
   bodies, dynamic-by-design helpers, copying casts), scriptc export conditions (ship src), #collection-brand (#6), classSerializerRegistry (#5),
   pure-fns-utils unknown (#9), rpc fetchMetadata fixed-length (#13), test Member.handle (#2), build-time allow injection in scriptc-suites.mjs and scriptc-bench.mjs.
   None carries a bug reference. Pins in scriptc-suites.mjs carry free-text reasons, no bug ids.

E. Findings while inventorying (fixed in this PR):
 E1 apigen.go:432 client mirror forces EmitFunctions but keeps Scriptc + ClassRegistrations: Scriptc=true, Typed=false, a mix the CLI rejects.
    The client mirror then renders scriptc-only bodies (no class registry branch) as untyped JS. I will check if this is a real bug; if so, the
    mirror gets the js profile (named typed/scriptc-only output change, plain JS target unchanged) with its own test. Will report before doing it.
 E2 json_prepare_clone.go:690 skipNull is dead (only reached with !FixedTuples, passesNullPlaceholder needs FixedTuples). Removed, own commit, byte-identical.

== 2. Design ==

Package: new `ts-go-runtypes/pkg/target` (leaf package; imports constants only).

  type Profile struct { /* unexported: target, typed, fixedTuples, fixed bug set */ }
  func New(t constants.Target, emit constants.EmitMode, fixedTuples bool) (Profile, error)
    - rejects scriptc without emit ts, scriptc without fixedTuples (moves the rule from cli validateTargetConfig; the CLI keeps its user message by calling New).
    - zero Profile = js target, untyped: unit tests and hand-built walkers keep today's behavior.
  One method per capability. Built once per session in resolver (Options -> Session.profile), carried on RenderOpts.Profile -> Walker.profile -> ctx.Profile().
  Disk fingerprint hashes Profile.Key() (target + set of active workarounds) instead of the Scriptc bool -> v17. Flipping a workaround moves the cache dir.

What stays a mode flag (not a capability):
  - EmitMode / Typed: output format (annotations). tsAnn stays. Not a capability.
  - FixedTuples: a wire format users pick; salts type ids. Stays a flag. Wire-shape branches keep reading ctx.FixedTuples() (the wire-shape model todo owns them).
  - typedInput: per-call variant option. Stays.
  - InlineMode, MaxUnknownKeys, JSEngine: untouched.
What becomes a capability: every A and B site above. Target itself is read only in pkg/target, cli (flags/validation), scriptcbuild/native build runner.

Capability methods (true = "do this"), naming = what the emitter does, so the wire-shape model can read them:
 Target design (scope: target scriptc):
  StaticClassHandlers()      A1  class arms call typed h/<id> handlers, no runtime registry branch, rewrite registerClassSerializer calls
  DataOnlyValues()           A2  drop non-data members and stray keys; non-data wire prints null; unmatched index key throws
  TypedUnionArms()           A3  per-member typed union encode/decode, undiscriminated-union diagnostic
  TypedDecodeDelegates()     A4  plain wire-side decoder delegates to its typed-input sibling
  KeyCountFastPath()         A5  `countEnumKeys(v) === N` fast path (true on js, false on scriptc)
  TypedUniqueItems()         A6  inline typed uniqueItems check (with typedInput)
  RefusesDynamicRoots()      A7  marker-scriptc-any-or-unknown
  RefusesMutateStrategy()    A7  marker-scriptc-mutate-strategy
  ReportsUnprintableWire()   A7
  RecordsGeneratedModules()  A7
 Upstream bug workarounds (scope: typed output, i.e. Typed on, any target; each true while the bug is open):
  UntypedErrorCollectors()        #1
  CastsBrandedStringReads()       #2
  LooseJsonSchemaBuilder()        #3
  UntypedSpreadTupleDecode()      #4  (still also gated by !FixedTuples at the site: it is the wire that has the spread)
  NonNullIndexedDates()           #8  (check during build: if the `!` is also needed by noUncheckedIndexedAccess, the site keeps it unconditionally and #8 has no Go site; reported)
  LooseTemplateKeyedRecords()     #10
  LooseMixedIndexSignatures()     #11
  CastsStringify()                #12 (scriptc_stringify.go flow analysis runs only when this is on)
  UntypedOptionalRestTuples()     #13
  CopiesTypedCollectionsToUnknown() #14
  #5, #6, #7, #9 have no Go site: registry entries point at their JS/package sites only.
 (Names may get shorter in review; any rename is reported.)

Registry (one home): `ts-go-runtypes/pkg/target/scriptc_workarounds.json`, go:embed'ed. One entry per upstream bug and per design limit:
  { "id": "stringify-function-tainted-data",       // stable slug
    "bug": 12,                                     // null for design limits (group A)
    "capability": "CastsStringify",                // Go method it drives, or null (JS-only workaround)
    "scope": "typed" | "scriptc",
    "fixed": false,                                // flip to true when a scriptc release fixes it -> capability off everywhere
    "repro": "pkg/target/testdata/scriptc-bugs/12-stringify-function-tainted-data.ts",
    "sites": ["packages/run-types/package.json#collection-brand", ...],  // non-Go sites (Go sites are found by the capability)
    "pins": ["scripts/core/scriptc-suites.mjs:features/uniqueItemsFallback"],  // test pins that go once fixed
    "guide": "`uniqueItems` on a `Set` or `Map` does not build with the Node target." }  // exact "Fails today" cell, or null when not user-visible
  Profile reads `fixed` -> a fixed bug's capability flips, so "flip one entry" removes the workaround everywhere.

Tie to the bug list: AGENTS.md forbids any file naming a docs/todos/ doc, and the bug list todo moves to docs/done once filed. So the durable
bug home becomes the repro files: each of the 14 repros moves from the bug list into
`ts-go-runtypes/pkg/target/testdata/scriptc-bugs/NN-slug.ts` (header comment: title, expected vs actual). The bug list todo keeps the filing
task and points at the registry + repro files (a todo may name other files). When filed, the entry gets `"issue": "<url>"`.

Guide: every registry entry with scope a user can hit gets exactly one row in "Waiting on scriptc Fixes"; rows today: #14, #6. I will add rows
for #1 (shared arrays), #2 (.length on branded member arrays), #10/#11 (index-signature codecs run dynamic) and #4/#13 where user visible, moving
them out of the "Compiler Limits" table so each fact lives once. Exact row list sent before editing the page.

CI check (both directions, two halves):
  - Go `pkg/target/registry_test.go` (go-suite lane): every capability method has one registry entry and the reverse; every bug entry has its
    repro file and every repro file has an entry; bug numbers unique; New rejects the invalid combos.
  - JS `packages/devtools/test/scriptc-workarounds-contracts.test.ts` (js-static lane, runs every *contracts* test; its inputs include container/ and
    scripts/): every `guide` string is a row of the guide table and every row is claimed by one entry; every `pins` suite exists in scriptc-suites.mjs
    with a nonzero pin; every `sites` file exists (and the package.json import key exists).
  - Pin reasons in scriptc-suites.mjs: NO_COMPILE_REASONS / noCompileReason strings that cite a bug get the registry id appended (text only, pins unchanged).

== 3. Steps (each its own commit; plain JS byte-identical after each) ==
 1. pkg/target: Profile, New, registry JSON + embed, repro files, Go registry test. CLI validateTargetConfig calls target.New.
 2. Plumb: resolver Session.profile, RenderOpts.Profile, Walker.profile, ctx.Profile(); fingerprint v17 from Profile.Key().
 3. Families, one commit each: A1 class handlers; A2 data-only; A3 unions; A4 delegates; A5+A6 unknown keys/uniqueItems; B json composite
    (#4,#10,#11,#12,#13); B emitter helpers (#1,#2,#3,#8,#14); A7 resolver guardrails.
 4. Delete RenderOpts.Scriptc, Walker.Scriptc, ctx.Scriptc(), fingerprint Scriptc. A Go test (AST scan) fails if any file outside pkg/target and pkg/cli
    calls Target.IsScriptc() or reads a Target field: "no emitter reads the target directly" enforced.
 5. E1 + E2 fixes with tests.
 6. JS contracts test, guide table rows, bug list todo pointing at the registry, typefunctions/AGENTS.md + architecture.md lines on the profile.
 7. Gate: Go tests, pnpm test, scriptc-suites full (pins only go down; any change in counts reported), lint, format.
 8. Byte-identity proof: generate modules on main and branch for the plain, ts-emit and fixedTuples vitest configs and the scriptc-suites copies
    (--keep), diff trees, report counts. Typed output expected identical too (no step plans a typed change except E1, which I report first).
 9. Spec reconciled + recorded decisions, git mv to docs/done. review-pr, docs + comments simplifier passes (own commits), PR with CI labels, green.

Tests: Go unit tests for Profile/New/registry; per-family the existing golden/emit tests must stay green unchanged (that is the byte proof at unit
level); one test per capability flip showing the workaround leaves when its entry is `fixed` (table test over the registry: build a Profile with the
bug fixed, emit the guarded case, assert the workaround text is gone). Marker API untouched, so the paired-shape rule does not apply.
Docs: guide page "Waiting on scriptc Fixes" (existing section) + Compiler Limits rows moved; checked with dev --agent + website-browser.
Fuzzing: not a candidate (refactor, no new behavior).

== 4. Coordination ==
Files other sessions are editing that I must touch: walker.go (useLooseInner, Scriptc field, union root probes), parse.go (class serializer wrap),
json_restore_clone.go (restoreObjectTypeRef, canTypeRestoreShape), typed_delegate.go (delegate gate), scriptc-suites.mjs (reason text only).
I will do steps 1-2 and the families that avoid them first, then those files last, after their PRs merge, and tell you before editing each.
Wire-shape model: FixedTuples stays a flag it owns; every scriptc-only wire choice (A2 non-data null, A4 delegates, #4, #13) is a Profile method it can read.

```

Owner answers: repros move to `ts-go-runtypes/pkg/target/testdata/scriptc-bugs/` and the bug list keeps only the filing task;
typed-scoped workarounds apply to every typed build; bug-caused rows move from Compiler Limits to "Waiting on scriptc Fixes".
Code comments at each site name the registry id, not a bug number.

## Decisions while building

- Scope `all` joins `scriptc` and `typed`: spread-tuple-parse-unchecked, template-keyed-record and
  mixed-index-signature-write shape plain JS today, so they apply to every build.
- `BuildsNative()` is a target feature, not a workaround: no registry entry. It replaces the planned
  `ReportsUnprintableWire()` and `RecordsGeneratedModules()`, which were the same question.
- #8 (date-method-on-element) has no Go site: the `!` noUncheckedIndexedAccess needs already avoids the bug, so no
  `NonNullIndexedDates()`.
- `ForPlainFunctions()` renders the bundled client mirror: plain JS factories that keep the target's workarounds,
  so the mirror speaks the build's wire. Owner direction: the wire must not depend on the target (wire-shape model).
  After it, `ForPlainFunctions()` shrinks to emit-only capabilities. `shapesWire` marks the one workaround that
  changes the wire today: data-only-values. The wire-shape model and the non-data todo remove that flag.
- Static signature tables (error collectors, JSON schema fn) read typed-scope capabilities once from a
  package-level typed profile. Known limit: `WithFixed` cannot flip them per render. The typed code builder should
  carry the profile so that package-level profile goes away.
- `untypedSpreadWire` and `looseIndexSig` pair a capability with its shape check.
- Plain-JS byte identity keeps `(v)` brackets on a branded string read with typed input; only ` as string` is gated.
- typed_delegate.go's spread-tuple check is unreachable today (typed-decode-delegates needs scriptc, which needs
  fixed tuples). Kept behind its capability, since the wire-shape model may decouple fixed tuples.
- The short-tuple encoder's null skip needed fixed tuples on a path that never has them: removed.
- `resolver.NewServer` keeps no error return: options come validated, so it uses `target.MustNew`.
- Fixed-flip tests cover every emit-side capability but the two static signature tables above: emit rows for
  walker workarounds, render rows for composite, delegate and class lookups. The two resolver guardrails
  (`RefusesDynamicRoots()`, `RefusesMutateStrategy()`) are design limits with their own marker tests. The registry test proves every
  capability closes when fixed, and the AST test proves only the target readers read the target.
- `KeyCountFastPath()` shipped inverted as `SkipsKeyCountFastPath()`: every capability reads true when the
  workaround is on, so `WithFixed` turns them all off the same way.
- A JSON site names its key as `<file>:<key>`, so the contracts test checks the key, not just the file.
