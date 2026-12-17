---
type: chore
spec: full-plan
size: complex
status: ready
created: 2026-12-17
---

# Visitor one pattern, part 4a: every code family's `Emit` becomes one `EmitVisitor` switch

Part 4a of the `feature-visitor-one-pattern` umbrella.

## Size

`complex`: it changes the `Emitter` interface (a rename plus one new method, `AfterVisit`) and touches all 13 family
emitters in `cachegen/typefunctions`. It is a pure refactor: generated output must stay byte-identical.

## Problem

A "code family" is one generated function kind (validate, parse, prepareForJson, ...). Each family is an `Emitter`
whose `Emit` method answers one node of a `RunType` graph. The `Walker` resolves refs, guards cycles, recurses, and
calls `Emit` once per inlined node. The umbrella picks one shape for every walk, the "visitor (giant switch)": a
function named `...Visitor` whose body is one `switch` on the kind. It lists every kind, has no `default`, and
answers a trivial kind inline or calls a named function for a non-trivial one. The 13 families are close but not
there:

- **Name.** The method is `Emit`, so a search for "the validate visitor" finds nothing.
- **Defaults.** 13 walks end in a `default:` or a trailing `return` after the switch, which absorbs any kind not
  listed. A new kind then compiles silently to whatever that fallback says.
- **Second dispatch.** Four walks dispatch before their real switch. Validate and validationErrors call a helper
  that holds it (`emitKindDefault`). Parse calls `emitParseKind`. restoreFromJsonClone hands every kind it does not
  list to another family's `Emit`. removeUnknownKeys classifies the node as non-data before its switch.

This todo moves every family onto the visitor shape. Same output byte for byte, no new row tests, no labels (those
come with the visitor contract test todo, after the umbrella). Two related clean-ups are separate PRs: emitter type
tests becoming plain family options, and the typed-wire walks under `{typedInput: true}`.

## Plan

Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers are from `1272c62`:
confirm each before editing. The 36 kinds are `reflection.KindNever` to `KindCallSignature`
(`reflection/runtype.go:16-51`). Each numbered step is its own commit; run the gate (below) after each one.

### 1. Rename `Emit` to `EmitVisitor` (pure rename commit)

- The interface method `tf/emitter.go:49`, and its doc comment at `:22-25` and `:46-48` ("one `switch rt.Kind`
  inside Emit").
- The 13 implementations: `tf/validate.go:119`, `tf/validationerrors.go:57`, `tf/json_prepare.go:45`,
  `tf/json_restore.go:43`, `tf/json_prepare_clone.go:66`, `tf/json_restore_clone.go:56`, `tf/json_compact.go:58`,
  `tf/json_compact_restore.go:56`, `tf/remove_unknown_keys.go:69`, `tf/formattransform.go:54`, `tf/parse.go:78`,
  `tf/json_schema_doc.go:35`, `tf/class_serializer_reg.go:33`.
- The two callers: `tf/walker.go:704` (`Walker.dispatch`) and `tf/json_restore_clone.go:86`. No test calls `Emit`.

### 2. Splices after the switch move to an `AfterVisit` method

Validate, validationErrors and parse run their switch in a helper, then splice format / contains /
patternProperties / propertyNames checks onto the result. The switch moves into `EmitVisitor`; the splices move to
a new `Emitter` method. `Walker.dispatch` calls it right after `EmitVisitor`, with the same `emitCtx`, only on the
inline path (the dependency-call path never called `Emit` either):

```go
// AfterVisit adds the node-level checks a kind switch cannot own (format, contains, pattern keys).
AfterVisit(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode
```

- Validate: the switch of `emitKindDefault` (`tf/validate.go:358`, switch at `:363`) becomes `EmitVisitor`'s body,
  `nil` guard first. The tail of today's `Emit` (`:120-211`) becomes `AfterVisit`, verbatim.
- ValidationErrors: the same with `emitKindDefault` (`tf/validationerrors.go:241`) and the `Emit` tail (`:58-184`).
- Parse: `emitParseKind` (`tf/parse.go:235`, switch at `:237`) becomes `ParseEmitter.EmitVisitor`, and
  `applyParsePostConstraints` (`:127`) becomes the body of `AfterVisit`. `emitParseKind` takes a `strategy` and a
  `compileChild` today. The strategy is `ParseEmitter.strategy`; the child compiler becomes a new plain field,
  `ParseEmitter.baseChildren bool` (`compileParseBaseChild(e.strategy)` when set, else `compileParseChild`).
  `emitParseBase` (`tf/parse_union_group.go:312`, call at `:318`) then calls
  `ParseEmitter{strategy: strategy, baseChildren: true}.EmitVisitor(rt, ctx, CodeS)` with `ctx.Vλl` swapped as
  today. It skips `AfterVisit`, exactly as it skips `applyParsePostConstraints` today.
- The other 10 emitters implement `AfterVisit` as `return base`.
- The typed-wire branches at the top of `Emit` (`tf/parse.go:82`, `tf/json_restore_clone.go:60`,
  `tf/json_compact_restore.go:60`) stay where they are, as the first statement of `EmitVisitor`. Moving them is a
  separate PR.

### 3. restoreFromJsonClone lists every kind

`tf/json_restore_clone.go:64` lists 5 kinds and hands the other 31 to `RestoreFromJsonEmitter{}.Emit` (`:86`).
Class subkinds other than None / Map / Set fall out of the inner switch (`:70-75`) into the same hand-off.

- Move the `KindClass` arm of `RestoreFromJsonEmitter` (`tf/json_restore.go:80-98`) into a named function,
  `emitClassRestoreFromJson(rt, ctx, v)`, called by both visitors (pure move).
- The clone visitor's `KindClass` case: None and Map / Set as today, then `return emitClassRestoreFromJson(...)`.
- Every other kind gets its own case with the answer `RestoreFromJsonEmitter` gives it (`tf/json_restore.go:50-142`):
  - Any, Unknown, Null, String, Number, Boolean, Object, Enum, Intersection, TemplateLiteral: `CodeS ""`.
  - Never, Symbol, Regexp, Promise, Function, Method, MethodSignature, CallSignature: `CodeNS`.
  - Undefined, Void: `undefinedAssign(v, ctx)`, `CodeE`. BigInt: `bigintRestoreCode(v, ctx)`, `CodeE`.
  - Property, PropertySignature: `emitPropertyRestoreFromJson`. IndexSignature:
    `emitIndexSignatureRestoreFromJson`. TupleMember: `emitTupleMemberRestoreFromJson`. Literal:
    `emitLiteralRestoreFromJson`.
  - Parameter, TypeParameter, EnumMember, Rest, Infer: `CodeNS` (the restore switch's own trailing return).

### 4. removeUnknownKeys lists every kind, no pre-switch classification

- `sharedValueSlot` (`tf/remove_unknown_keys.go:75`, defined at `:128`) classifies the node with `nonDataOf`
  before the switch. `reflection.NonDataOf` (`reflection/nondata.go:25`) can flag Function, Method,
  MethodSignature, CallSignature (function); Promise, Regexp (opaque); Class with `SubKindNonSerializable`;
  ObjectLiteral with a call signature; Union via `unionNonData`. Those cases start with the share-or-refuse check
  (a small `emitter.shareNonData(rt, ctx) (RTCode, bool)` holding today's `:75-80` body); no other case does.
  Diagnostics fire in the same order: the check still runs before anything else for that node.
- The 30 kinds of `default:` (`:120-122`) get explicit cases returning `CodeS ""`: Never, Any, Unknown, Void,
  Object, String, Number, Boolean, Symbol, BigInt, Null, Undefined, Regexp, Literal, TemplateLiteral, Property,
  Method, Function, Parameter, Promise, TypeParameter, Enum, Intersection, TupleMember, EnumMember, Rest,
  PropertySignature, MethodSignature, Infer, CallSignature (the function and opaque ones after their check).

### 5. Every formerly-defaulted kind gets its own case

Each kind returns exactly what the fallback returned, wrong or not; then `panic("unreachable")` after the switch.
Every case ends in its own `return` (today all do, except the restoreFromJsonClone class arm fixed in step 3).
Wrong answers are for the visitor contract test todo to catch, not this one.

- Validate (fallback `tf/validate.go:547`): Parameter, TypeParameter, Intersection, EnumMember, Rest, Infer:
  `CodeNS`.
- ValidationErrors (fallback `tf/validationerrors.go:440`): the same six: `CodeNS`.
- Parse (`default:` `tf/parse.go:308`): Parameter, TypeParameter, EnumMember, Rest, Infer: `CodeNS`.
- prepareForJson (`tf/json_prepare.go:155`), restoreFromJson (`tf/json_restore.go:144`), prepareForJsonClone
  (`tf/json_prepare_clone.go:159`), compactForJson (`tf/json_compact.go:144`), compactFromJson
  (`tf/json_compact_restore.go:148`): Parameter, TypeParameter, EnumMember, Rest, Infer: `CodeNS`.
- formatTransform (fallback `tf/formattransform.go:91`): 28 kinds, `CodeS ""` (identity): Never, Any, Unknown,
  Void, Object, Number, Boolean, Symbol, BigInt, Null, Undefined, Regexp, Literal, TemplateLiteral, Method,
  Function, Parameter, Promise, TypeParameter, Enum, Union, Intersection, EnumMember, Rest, IndexSignature,
  MethodSignature, Infer, CallSignature.
- jsonSchema and classSerializerReg render whole at the root and never recurse: their `EmitVisitor` stays one
  line with no switch, with a comment saying so. The schema walk itself is the umbrella's printers part.
- The `if rt == nil` guard at the top of each visitor stays (`compileNode` already filters `nil`).

### The gate (every step)

- Build base and branch: `go build -buildvcs=false -o <bin> ./cmd/mion` in `ts-go-runtypes`.
- In `packages/run-types`, run each with `<bin> compile --tsconfig tsconfig.json --emit-mode ts
--pattern-sample-count 0 --gen-dir <dir>`, then again with `tsconfig.fixedTuples.json`. `diff -r` must be empty.
  `--pattern-sample-count 0` stops unseeded pattern `mockSamples` re-rolling per build.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...` green, golden fixtures included.
- Speed: `tf/` has no Go benchmarks. Time the `tsconfig.json` compile 5 times on base and branch and put both
  medians in the PR. `AfterVisit` adds one interface call per inlined node: expect noise.

## Tests

No new tests: the gate is the test, and new row tests come with the visitor contract test todo. No test calls
`Emit`, `emitKindDefault` or `emitParseKind` directly, so no test changes. These row tests keep running unchanged:
`tf/nondata_agreement_test.go:133`, `tf/wire_model_test.go:12,172`, `tf/absent_marker_test.go:98`,
`tf/parse_union_test.go:870`, `tf/parse_recursive_test.go:327`, `tf/plain_call_gate_test.go:139,161`,
`tf/unique_key_test.go:159`, `tf/json_wire_type_test.go:46,243`, `tf/typed_wire_test.go:21`, and
`compiler/resolver/noop_predicate_test.go` over every family.

## Docs

None, because no site page or example changes. The agent rule docs that name the visitor belong to the umbrella's
rule-docs part. Code comments that describe `Emit` or `emitKindDefault` are rewritten in the step that changes them.

## Out of scope

- Emitter type tests (`ctx.ChecksUnknownKeys()` and friends, the strict / union-keys emitter types): a separate PR
  turns them into family options.
- The typed-wire walks (`emitTypedWireParseKind`, `emitTypedWireRestore`) and their branch at the top of
  `EmitVisitor`: a separate PR.
- `FamilyTag` string compares and type tests on `formats` emitters (`formats.ParamValidator`,
  `formats.FormatTransformer`).
- Check walks in `tf/` (noop predicates, `jsonKindsOf`, `wireShapeOf`, ...) and the schema walk behind jsonSchema:
  other umbrella parts.
- `//mion:visitor` labels, the contract test, new `_EveryKindHasARow` tests: the visitor contract test todo.
- The generated-code node tree: it rewrites case bodies in place; the orchestrator orders it against this PR.

## Done when

- Every family's walk is `EmitVisitor`: one `switch` over all 36 kinds, no `default`, `panic("unreachable")` after
  it. The exceptions are jsonSchema and classSerializerReg (root-only, no switch), with a comment saying so.
- `emitKindDefault` (validate, validationErrors), `emitParseKind`, the restoreFromJsonClone hand-off and the
  pre-switch `sharedValueSlot` call are gone; the post-switch splices live in `AfterVisit`.
- Generated output byte-identical to the base for both tsconfigs at every commit; Go tests green.
- The simplify-comments pass ran on every touched source file, committed on its own (no page touched).
