---
type: chore
spec: guidelines
size: feature
status: ready
created: 2026-12-16
---

# Visitor (the giant switch): one pattern for every type walk

## Size

`feature`: a crash fix, then every `RunType` walk in Go and TS moved onto one pattern, area by area. An umbrella:
each part is its own full-plan todo and PR.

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

1. Fix the `atomicMemberExtraProof` crash with a cycle guard. `small`, done (#818):
   `docs/done/visitor-one-pattern-1-crash-guard.md`.
2. Rule docs and the `reflection` arm tables. `medium`, open:
   `docs/todos/visitor-one-pattern-2-rules-and-reflection.md`.
3. typefunctions check walks, and the shared check front door. `complex`, open:
   `docs/todos/visitor-one-pattern-3-check-walks.md`.
4. typefunctions code families, three PRs:
   - 4a. Every `Emit` becomes an `EmitVisitor` switch. `complex`, open:
     `docs/todos/visitor-one-pattern-4a-emit-visitors.md`.
   - 4b. Emitter type tests become family options. `medium`, open:
     `docs/todos/visitor-one-pattern-4b-family-options.md`.
   - 4c. Typed-wire parse and restore become their own visitors (after 4a and 4b). `medium`, open:
     `docs/todos/visitor-one-pattern-4c-typed-wire-walks.md`.
5. `typeprint`, `convert`, `schemadoc`, `jsonsize`. `complex`, blocked on the type naming rework:
   `docs/todos/visitor-one-pattern-5-printers.md`.
6. TS walks, oracles and copied helpers. `complex`, open: `docs/todos/visitor-one-pattern-6-ts.md`.

## Direction

Each part's todo holds its plan. Shared by every part:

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
  `typefunctions.Walker` for code families, `typeprint.Print` for printers (its hooks stay, the 35-method
  `Generator` becomes one switch method per printer), one small `reflection` helper for checks (added in part 3).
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
