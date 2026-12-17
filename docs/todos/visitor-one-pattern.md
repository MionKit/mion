---
type: chore
spec: full-plan
size: feature
status: ready
created: 2026-12-16
---

# Visitor (the giant switch): one pattern for every type walk

## Size

`feature`: a crash fix, then every `RunType` walk in Go and TS moved onto one pattern, area by area. One PR per
part.

## Problem

A "walk" visits every node of a type graph (a `RunType` tree, with refs and cycles) and answers per kind.
Today there are five ways to write one: the `typeprint` Generator (an interface with one method per kind, 5
printers), the code families (one big `switch` in `Emit`, 13 families), about 29 hand-written recursive kind
switches, 2 per-kind function tables in `reflection`, and kind switches or if-chains in TS. None of them uses a
background worker.

Pick one and name it: the **visitor**, written "visitor (giant switch)" in the rule so either word finds it. In
this repo a visitor is one function with one big `switch` on the kind, simple kinds handled inside the `case`. It
is never an interface with one method per kind (the textbook visitor, today's `Generator`). The rule says so in
one line, because that textbook meaning is what an agent reaches for first.

Every visitor's name ends in `Visitor`, so "the validate visitor" finds `ValidateEmitter.EmitVisitor` with one
search, no doc needed: `EmitVisitor` (every code family), `formatNoopVisitor`, `printVisitor`, `mockVisitor` in
TS. No other function name ends in `Visitor` (types for tsgo syntax walks, like `ast.Visitor`, are out of scope).

It is the kind `switch`. It was the original rule (Oct 2026: "one switch per walk, one arm per kind"), the 13
code families already use it, it is the fastest (cheap checks: 9.1 against 11.6 ns per node for a method table in
Go; in TS a switch calling named functions matches an inline one, a lookup by kind is slowest), it reads in one
place, and a trivial kind stays one line inside its `case`. The cost of the other choices was measured too:
moving everything to method-per-kind interfaces touches about 9,000 lines of family code and adds about 900
one-line methods.

Found by the investigation, fixed or removed here:

- A real crash: `type T = T[]; type U = T | number;` stack-overflows the resolver for 6 families (encoder,
  decoder, parse, removeUnknownKeys, prepareForJson, restoreFromJson). `atomicMemberExtraProof`
  (`cachegen/typefunctions/union_flat_layout.go:461`) recurses with no cycle guard. Also `T[][]` and
  `[T, number?]`.
- About 20 `default` branches absorb new kinds. The move lists each kind with the answer the `default` gave;
  wrong answers are for the contract test todo to catch.
- 18 walks dispatch twice (a helper re-tests kinds before the main switch); `ParseEmitter.Emit` runs a whole
  second walk (`emitTypedWireParseKind`, `typed_wire.go:550`) that pokes the walker's stack directly.
- Modes are picked by type tests on the emitter (`ctx.ChecksUnknownKeys()`, `keepsNestedNonData()`, 22 call
  sites) instead of a plain option.
- The TS fuzz oracles copy `unwrap`, `isRestMember`, `isOpaqueValueType` up to three times each.

This todo is the move only: same output, no new row tests, no labels. Adding the `//mion:visitor` labels, the
contract test and the missing `..._EveryKindHasARow` tests is its own todo, "Visitor contract test", started
after this one merges. New tests can surface new bugs; keeping them out of the move keeps each move PR a pure
refactor.

## Parts

1. Fix the `atomicMemberExtraProof` crash with a cycle guard. `small`, done (this PR).
2. Rule docs and the `reflection` arm tables. `medium`, open.
3. typefunctions check walks. `complex`, open.
4. typefunctions code families. `complex`, open.
5. `typeprint`, `convert`, `schemadoc`, `jsonsize`. `complex`, open.
6. TS walks, oracles and copied helpers. `medium`, open.

## Plan

### The pattern: a visitor (giant switch)

- A walk is one function named `...Visitor` whose body is one `switch n.Kind`. It lists every kind, has no
  `default`, and a trivial kind answers inline; a non-trivial one calls a named function (TS-style:
  `emitObjectValidate`, `printUnion`). Return type is free per walk: a string today, a code node once generated
  code becomes a node tree, a bool for checks.

  ```go
  func (e ValidateEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
  	switch rt.Kind {
  	case reflection.KindString:
  		return RTCode{Code: "typeof " + ctx.Vλl + " === 'string'", Type: CodeE}
  	case reflection.KindObjectLiteral:
  		return emitObjectValidate(rt, ctx)
  	// ...every kind
  	}
  	panic("unreachable")
  }
  ```

- A switch over a few kinds that is not a walk (`isObjectLikeKind`) stays as it is, and its name does not end in
  `Visitor`.
- Each part renames the walks it moves to `...Visitor` (the `Emitter.Emit` method becomes `EmitVisitor`). A
  rename is a pure rename: no other change in the same commit.
- Every walk enters a node through a shared front door that resolves refs and guards cycles:
  `typefunctions.Walker` for code families, `typeprint.Print` for printers (its hooks stay, the 36-method
  `Generator` becomes one switch method per printer), one small `reflection` helper for checks.
- A variant of the same output (strict, bare, fixed tuples) is an option field read inside a `case`. A different
  output is its own walk. Never a type test on the emitter, never a second kind dispatch before the switch.

### Order with other work

- The planned generated-code node tree rewrites case bodies in place. With a switch, no dispatch change is
  needed for it. Parts 4 and 5 touch the same lines: the orchestrator sets the order.
- Part 5 changes `typeprint`: start it once the type naming rework in `typeprint` / `resolver/typemodules.go` /
  `tsmark.go` has merged.

### Every part

Paths below are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers are from
`5c909a5`: confirm each before editing.

- **Renames first.** Each walk's rename to `...Visitor` is its own commit, with no other change.
- **Each formerly-defaulted kind** gets its own `case` returning exactly what the default returned, wrong or not;
  then `panic("unreachable")` after the switch.

### Part 1: the crash (done)

`atomicMemberExtraProof` (`tf/union_flat_layout.go:461`) followed `Array` / `TupleMember` children and `Tuple`
members with no guard, so `type T = T[]; type U = T | number`, `T[][]` and `[T, number?]` overflowed the stack in
every family that lays out the union (`buildFlatLayoutOnce`, and the noop predicates through
`unionMemberHidesKey`). It now calls `atomicExtraProofRecursive` with a path-scoped `onPath` set: a node already
on the path answers `false`, the safe answer `extraProofRecursive` gives on re-entry. Path-scoped, not
walk-scoped, so a repeated sibling (`[string[], string[]]`) still answers `true`.

### Part 2: rule docs and `reflection`

Docs (`scripts/ci/check-tree.mjs:190`: ≤ 100 lines, ≤ 120 chars):

- `ts-go-runtypes/AGENTS.md:16-35` (99 lines, 1 free): heading "⚠️ Every walk is a visitor (the giant switch)".
  Lines 21-27 become: one `...Visitor` function, one `switch` listing every kind, no `default`, trivial kinds
  inline, never an interface with one method per kind; front doors `Walker.compileNode`, `typeprint.Print`,
  `reflection.CheckWalk`; a variant is an option field, never a type test. Drop the `Generator` sentence (:25)
  and the models line (:23-24). Keep :28-35. Same length or shorter.
- Root `AGENTS.md`, "Where things live" (:73-90): one line, "Type walks, the visitor (giant switch)", linking it.
- `reflection/AGENTS.md:18-23`: the three "stays per-kind" exceptions become visitors
  (`nonDataPositionsVisitor`, `valueNonDataVisitor`, the typefunctions predicates).
- `.agents/docs/code-style.md`: one line pointing at the rule for Go; TS form `default: kind satisfies never`.
- No agent doc may still describe a visitor as `Generator` or method-per-kind (only `ts-go-runtypes/AGENTS.md:25`
  does today). Over the limit → compact-agent-docs skill.

Code:

- `reflection/nondata_positions.go:148` `nonDataPositionArm(kind) (fn, ok)` →
  `nonDataPositionsVisitor(walk, node, path, level) (descended bool)`: same 36 rows, leaf rows return `false`. Its
  caller `visitChildren` (:122) keeps the cycle bookkeeping (:126-145) around the call.
- `reflection/value_nondata.go:50` `valueNonDataArm` → `valueNonDataVisitor(walk, node) NonData`; the memo and
  cycle code in `value()` (:32-47) stays the front door.
- Tests adapt, same rows: `nondata_positions_test.go:8,36` call the visitor per kind and read `descended` instead
  of `fn == nil`; `value_nondata_test.go:46` calls the visitor per kind.
- New `reflection/checkwalk.go`: `CheckWalk[T]{Resolve, OnReentry T}` with
  `Visit(node, visitor func(*RunType) T) T`, resolving refs and answering `OnReentry` for an ID already on the path.
  Part 3's checks hand-roll this today (9 copies).

### Part 3: typefunctions check walks

Each walk: renamed, entered through `reflection.CheckWalk` (facts memo stays in its top-level wrapper), every kind
listed. `isStrippedUnionMember` is a verdict of another walk (`ValueNonData`), not a kind dispatch: it stays as a
front-door step, `stripNonData`.

| Walk | Becomes | Kinds the default absorbed → answer |
|---|---|---|
| `restoreKeyGuardRecursive` `tf/noop_types.go:96` | `restoreKeyGuardVisitor` | 27 others → `false` |
| `jsonNoopRecursive` `tf/noop_types.go:181` | `jsonNoopVisitor` | Never, Void, Symbol, BigInt, Regexp, Method, Function, Parameter, Promise, TypeParameter, EnumMember, Rest, MethodSignature, Infer, CallSignature → `false` |
| `formatNoopRecursive` `tf/noop_types.go:449` | `formatNoopVisitor` | 28 others → `true` |
| `compactFromJsonNoopRecursive` `tf/noop_types.go:607` | `compactFromJsonNoopVisitor` | jsonNoop's 15 + Undefined → `false` |
| `restoreJsonSafeNoopRecursive` `tf/noop_types.go:719` | `restoreJsonSafeNoopVisitor` | same 16 → `false` |
| `removeUnknownKeysNoopRecursive` `tf/remove_unknown_keys.go:670` | `removeUnknownKeysNoopVisitor` | 27 → `true`; the pre-switch `sharedValueSlot` (:685) moves into the cases `NonDataOf` can flag |
| `jsonCompatRecursive` `tf/json_compat.go:31` | `jsonCompatVisitor` | Never, Symbol, Regexp, Method, Function, Parameter, Promise, TypeParameter, EnumMember, Rest, MethodSignature, Infer, CallSignature → `false` |
| `extraProofRecursive` `tf/json_prepare_clone.go:594` + `atomicMemberExtraProof` | one `extraProofVisitor`, option `atomic` | 25 → `false`. The atomic variant's fallback to `isExtraProof` (a second dispatch) goes: Any / Unknown / Object answer `opts.atomic`; `atomic` passes only through Array / Tuple / TupleMember, as today; one fact key per option |
| `acceptsNull` `tf/json_shared.go:118` | `acceptsNullVisitor` | 32 → `false`; the pointer-keyed `seen` becomes the front door |
| `encodedWireClasses` `tf/absent_marker.go:25` | `encodedWireClassesVisitor` | Never, Symbol, Regexp, Method, Function, Promise, MethodSignature, CallSignature → `wireAll` |
| `jsonKindsOf` `tf/wire_model.go:144` | `jsonKindsVisitor` (switches on wire shape) | wireNever, wireNonData, wireNone → `0`; the pre-switch `isNamedUserClass` (:149) moves into the object shape case |
| `(*uniqueKeyGen).key` `tf/unique_key.go:134` | `uniqueKeyVisitor` | 21 → refuse; its `visiting` guard stays (it refuses, never answers a value) |
| `eachChildPosition` `tf/circular_skeleton.go:141` | `circularChildVisitor` | 24 → no child |
| `canReadAsPair`, `mayBeNumber` `tf/plain_call_gate.go:47,115` | `readAsPairVisitor`, `mayBeNumberVisitor` | 30 → `false` each |
| `baseShapeKeyWalk` `tf/parse_union_group.go:45` | `baseShapeKeyVisitor` | already 36 rows; the literal `default` (:126) goes |

Also: the comment at `tf/noop_types.go:389` claims Undefined is a noop while the switch answers `false`; fix the
comment, and leave the answer to the contract test todo. Non-recursive classifiers (`isNoopForPrepareJsonSafe`,
`wireShapeOf`, `rawJsonKinds`, `isNoopForValidate`, `jsonWireSupports`, …) are not walks: they stay.

### Part 4: typefunctions code families

- `Emitter.Emit` (`tf/emitter.go:49`) → `EmitVisitor`, with its one call site (`tf/walker.go:704`).
- Validate (`tf/validate.go:119`) and ValidationErrors (`tf/validationerrors.go:57`): the switch of
  `emitKindDefault` (:358 / :241) moves into `EmitVisitor`. Parameter, TypeParameter, Intersection, EnumMember,
  Rest and Infer get `CodeNS` cases. The format / contains / patternProps splices become a `FamilySpec.After`
  hook that `Walker.dispatch` runs; Parse's `applyParsePostConstraints` (`tf/parse.go:127`) does the same.
- Prepare, Restore, PrepareClone, CompactFor, CompactFrom (`tf/json_prepare.go:45`, `tf/json_restore.go:43`,
  `tf/json_prepare_clone.go:66`, `tf/json_compact.go:58`, `tf/json_compact_restore.go:56`): Parameter,
  TypeParameter, EnumMember, Rest, Infer → `CodeNS` cases.
- RestoreFromJsonClone (`tf/json_restore_clone.go:56`): list every kind; the kinds it handed to
  `RestoreFromJsonEmitter{}.Emit` (:86) call that emitter's named functions directly, class subkinds included.
- RemoveUnknownKeys (`tf/remove_unknown_keys.go:69`): the 30 kinds of `default:` (:120) → `CodeS ""`;
  `sharedValueSlot` (:75) moves into the cases `NonDataOf` can flag.
- FormatTransform (`tf/formattransform.go:54`): 28 kinds → `CodeS ""`.
- Parse (`tf/parse.go:78`): `emitParseKind`'s switch (:237) becomes `EmitVisitor`'s; its `default` (Parameter,
  TypeParameter, EnumMember, Rest, Infer) becomes `CodeNS` cases.
- JsonSchemaDoc, ClassSerializerReg: render once at the root; their `EmitVisitor` is one line (the schema walk is
  part 5).
- Modes become `FamilySpec.Options`, set per row in `tf/families.go` and read from the walker:
  `ChecksUnknownKeys` (`tf/emitter.go:184`; read at `tf/validate_strict.go:39`, `tf/validationerrors.go:884`,
  `tf/parse.go:387`, `tf/parse_union.go:329`, `tf/typed_wire.go:921`), `ChecksUnionMemberKeys`
  (`tf/emitter.go:205`; `tf/validate.go:692`, `tf/parse_union.go:27,331`, `tf/validationerrors.go:886`,
  `tf/typed_wire_union.go:12`), `keepsNestedNonData` (`tf/emitter.go:194`; `tf/wire_model.go:763`,
  `tf/union_strip.go:35,72`), `DiagCodeFor` (`tf/emitter.go:455`), `usesWireCircularSkeleton`
  (`tf/module.go:627`), the `RemoveUnknownKeysEmitter` tests (`tf/walker.go:632`, `tf/module.go:662`), and the
  `FamilyTag` string checks (`tf/json_prepare_clone.go:303,321,542`, `tf/typed_wire.go:62,84,92`,
  `tf/walker.go:828,835`, `tf/parse_union_group.go:14`). `StrictUnknownKeys`, `UnionMemberKeys` and the
  `…StrictEmitter` / `…UnionKeysEmitter` embeddings go: one base emitter plus options.
- Capability interfaces type-tested on the emitter (`NoopTypePredicate`, `CircularGuardReactor`,
  `LeafDiagCodeProvider`, `depCallPather`; `tf/walker.go:562,628,676,695`, `tf/module.go:656,683`) become
  `Emitter` methods, implemented explicitly by every emitter.
- Typed wire: `emitTypedWireParseKind` (`tf/typed_wire.go:550`, default → 13 kinds) → `typedWireParseVisitor`;
  `emitTypedWireRestore` (:187, default → 14 kinds) → `typedWireRestoreVisitor`. `Walker.dispatch` picks the
  typed visitor when `TypedInput()` is set, which removes the pre-switch tests at `tf/parse.go:82`,
  `tf/json_restore_clone.go:60`, `tf/json_compact_restore.go:60`. The hand-driven stack in
  `compileTypedWireParseChild` (:463-480), `emitTypedWireUnionParseArms` (`tf/typed_wire_union.go:134`),
  `typedObjectRestoreArms` (:270), `emitTypedWireLooseFallback` (`tf/typed_wire.go:142-162`) and `emitParseBase`
  (`tf/parse_union_group.go:312`) goes through a new front-door call, `ctx.CompileChildAs(rt, accessor, opts)`.
- Risk: `compileTypedWireParseChild` skips the gates `compileNode` runs (IsUnsupported latch, `refusesAllSkipped`,
  `handleCodeInterpolation`, Supports / noop). If routing it through the front door changes output, that call site
  keeps its path and the change is filed as its own fix.
- Perf: `go test -bench` on `tf` before and after.

### Part 5: `typeprint`, `convert`, `schemadoc`, `jsonsize`

- `typeprint.Generator` (`typeprint/typeprint.go:13-54`, 35 methods) → `typeprint.Printer`: the hooks
  `Reference`, `BackEdge`, `Format`, `Meta` plus `PrintVisitor(w *Walk, n *RunType) Result`. The `arms` table
  (:59-102) and `dispatch` (:205) go; `printCore` and `PrintMember` call `PrintVisitor`.
- Five printers each fold their per-kind methods into one switch, non-trivial cases calling the old bodies as
  named functions, and list the 5 kinds `refuseKind` covered (TypeParameter, Intersection, EnumMember, Rest,
  Infer): `sourceTypeGen` (`convert/sourcegen.go`), `declGen` (`convert/declgen.go`), `dataOnlyGen`
  (`convert/dataonlygen.go`), `CloneWireTypeGen` (`tf/json_wire_type.go:19`), `CompactWireTypeGen`
  (`tf/json_compact_wire_type.go:18`). `outputGen` (`convert/print.go:664`) embeds `Printer`; `ctx.bare` stays an
  option read in Format / Meta.
- `builderExpr` (`convert/printbuilder.go:15`) → `builderVisitor`: 13 kinds → `unsupportedDiag`. The leaf format
  step before the switch (:40-72) is per format, not per kind: it stays.
- The drizzle `literalText` closure (`convert/drizzle.go:1066`) → top-level `drizzleLiteralVisitor`: every other
  kind → `drizzleRefuse`.
- `docRenderer.exprCore` (`schemadoc/render.go:211`) → `docVisitor`: Property, Parameter, TypeParameter,
  Intersection, TupleMember, EnumMember, Rest, IndexSignature, PropertySignature, Infer → `degrade`.
- `walker.walkKind` (`cachegen/jsonsize/jsonsize.go:138`) → `jsonSizeVisitor`: each defaulted kind →
  `unbounded(...)`.
- The canonical key (`convert/canonical.go`) has no kind switch: it stays.
- `typeprint/typeprint_test.go:48` checks each printer's rows through `PrintVisitor`; the printer coverage tests
  stay.

### Part 6: TS

- `RunType.kind` is `unknown` (`packages/run-types/src/runtypes/types.ts:74`), so a switch on it cannot be
  exhaustive. Each visitor narrows: `const kind = rt.kind as RunTypeKindValue`
  (`src/go-generated/runTypeKind.generated.ts:66`, `ref: -1` included) and ends in
  `default: { kind satisfies never; throw … }`.
- `mockKindSwitch` (`packages/run-types/src/mocking/mockType.ts:201`) → `mockVisitor`; `typeParameter`, `infer`,
  `ref` get cases throwing the same "not yet supported" error. The `getMockingFunction(kind)` lookup (:217) is the
  user-registered mock hook: it stays before the switch.
- `matches` (`src/mocking/childMatch.ts:22`) → `childMatchVisitor`; the rest → `childMatchError`.
- `literalValueOf` (`packages/drizzle-orm/src/fromType.ts:45`, an if-chain) → `literalValueVisitor`; the rest →
  `fail`.
- `getHeaderNamesFromRunType` (`packages/core/src/runtypes/mionAdapter.ts:419`, an if-chain) →
  `headerNamesVisitor`.
- The docs example `describe` (`private-examples/src/guide/runtype-walk.ts:12`) → `describeVisitor`.
- Test oracles → visitors, each defaulted kind keeping its answer: `invalidForKind`
  (`test/fuzz/value/invalidValue.ts:54`), `cloneNode` (`test/fuzz/cloning/referenceClone.ts:81`), `walkBody`
  (`test/features/jsonSchemaOutput.proto.ts:424`).
- The copied helpers are test-only: `unwrap`, `isRestMember`, `isOpaqueValueType`, `FUNCTION_LIKE_KINDS` in
  `test/fuzz/cloning/extrasValue.ts:18-74`, `test/fuzz/value/unknownKeyPositions.ts:77-136`,
  `test/fuzz/value/invalidValue.ts:158` move to a new `test/fuzz/core/runTypeNodes.ts`. Two differ and keep their
  behaviour: `invalidValue.ts:255` `isRestMember` has no `'rest'` flag check (stays local, renamed `isRestKind`);
  `referenceClone.ts:143` adds a symbol-literal clause (calls the shared one, keeps that clause).

## Tests

Every part:

- **Byte-identical gate.** Build the base and branch binaries (`go build -buildvcs=false -o <bin> ./cmd/mion`). In
  `packages/run-types`, run both with
  `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>` (and again with
  `tsconfig.fixedTuples.json`). `diff -r` must be empty. `--pattern-sample-count 0` is needed because unseeded
  pattern `mockSamples` re-roll each build by design (`constants.go:605`). `go -C ts-go-runtypes test ./pkg/...
  ./cmd/...` stays green, golden fixtures included.
- **Row tests keep running.** Eleven `_EveryKindHasARow` tests: `cmd/code-digest/walk_coverage_test.go:9`;
  `tf/nondata_agreement_test.go:133`, `tf/wire_model_test.go:12,172`, `tf/absent_marker_test.go:98`,
  `tf/parse_union_test.go:870`, `tf/parse_recursive_test.go:327`, `tf/plain_call_gate_test.go:139,161`;
  `reflection/value_nondata_test.go:46`, `reflection/nondata_positions_test.go:8`. Six more under other names:
  `tf/unique_key_test.go:159`, `tf/json_wire_type_test.go:46,243`, `tf/typed_wire_test.go:21`,
  `compiler/apitypes/outside_test.go:417`, `compiler/routerrules/drizzlevisitor_test.go:16`. A part may change
  how a test reaches its walk, never drop a row.
- No new row tests: they come with the visitor contract test todo.

Part 1 (in `tf/union_flat_layout_test.go`): `TestFamilies_RecursiveArrayUnionCompiles` runs the three shapes
through `Collect` for every `Families` row; `TestAtomicMemberExtraProof_CycleTerminates` calls the function
directly; `TestAtomicMemberExtraProof_RepeatedSiblingStaysTrue` pins `[string[], string[]]`. Gate: generated
output identical.

## Docs

None, because no user-facing behaviour or page changes. The contributor rules change in part 2.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Kind-blind graph questions keep `reflection.WalkGraph` with a callback. A callback that switches on kind
  becomes a visitor.
- tsgo checker-type and syntax walks (serializer, `typeid`, `apitypes`, `marker`, purity) walk tsgo's own trees.
  They keep `ForEachChild` + one switch. Their one found bug (`apitypes/ids.go:52`, no cycle guard)
  is fixed in the contract test todo.

## Done when

- Every Go and TS walk over kinds is named `...Visitor` and is one `switch` with every kind and no `default`; no
  walk dispatches twice or type tests the emitter; the `Generator` interface and the `reflection` function
  tables are gone.
- Every TS walk over kinds fails typecheck on a missing kind.
- The `type T = T[]` crash is fixed and tested in every family, all three shapes.
- Generated output byte-identical at every part, except that fix.
- `AGENTS.md` (root) and `ts-go-runtypes/AGENTS.md` name one pattern, the visitor (giant switch); no agent doc
  describes a visitor as a method-per-kind interface or a `Generator` any more.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
