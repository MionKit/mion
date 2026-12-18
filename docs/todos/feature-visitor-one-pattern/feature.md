---
type: chore
spec: guidelines
size: feature
status: ready
created: 2026-12-16
---

# Visitor (the giant switch): one pattern for every type walk

## Size

`feature`: every `RunType` walk in Go and TS moved onto one pattern, area by area. An umbrella: each part is its
own full-plan todo and PR.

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

- A real crash, **already fixed (#818)**: `type T = T[]; type U = T | number;` (also `T[][]` and `[T, number?]`)
  stack-overflowed the resolver for 6 families (encoder, decoder, parse, removeUnknownKeys, prepareForJson,
  restoreFromJson), because `atomicMemberExtraProof` (`cachegen/typefunctions/union_flat_layout.go`) recursed with
  no cycle guard. It now goes through `atomicExtraProofVisitor` with a path-scoped `onPath` set: a node already
  on the path answers `false` (the safe answer, as `extraProofVisitor` gives on re-entry); path-scoped, so a
  repeated sibling (`[string[], string[]]`) still answers `true`. `tf/union_flat_layout_test.go` runs the three
  shapes through every family. When part 2 moves this walk, the guard moves into its front door.
- About 20 `default` branches absorb new kinds. The move lists each kind with the answer the `default` gave;
  wrong answers are for the contract test todo to catch.
- 18 walks dispatch twice (a helper re-tests kinds before the main switch); `ParseEmitter.Emit` runs a whole
  second walk (`emitTypedWireParseKind`, `typed_wire.go:550`) that pokes the walker's stack directly.
- Modes are picked by type tests on the emitter (`ctx.ChecksUnknownKeys()`, `keepsNestedNonData()`, 27 call
  sites) instead of a plain option.
- The TS fuzz oracles copy `unwrap`, `isRestMember`, `isOpaqueValueType` up to three times each.

This todo is the move only: same output, no new row tests, no labels. Adding the `//mion:visitor` labels, the
contract test and the missing `..._EveryKindHasARow` tests is its own todo, "Visitor contract test", started
after this one merges. New tests can surface new bugs; keeping them out of the move keeps each move PR a pure
refactor.

## Parts

Sizes and any further split are set when each part is planned (`complex` at most per part). Built in this order.

1. Rule docs and the `reflection` arm tables. `medium`, done (#823),
   [part-1](../../done/feature-visitor-one-pattern/part-1-rule-docs-and-reflection-tables.md)
2. typefunctions check walks, and the shared check front door. `complex`, done (#824),
   [part-2](../../done/feature-visitor-one-pattern/part-2-check-walks-and-front-door.md)
3a. Every code family `Emit` becomes an `EmitVisitor` switch listing every kind; checks added after the switch
    move to an `EmitConstraints` step. `complex`, done (#825),
    [part-3a](../../done/feature-visitor-one-pattern/part-3a-emit-visitor-switches.md)
3b. Emitter type tests become family options. `complex`, done (#826),
    [part-3b](../../done/feature-visitor-one-pattern/part-3b-emitter-options.md)
3c. Typed-wire parse and restore become their own visitors. `complex`, done (#827),
    [part-3c](../../done/feature-visitor-one-pattern/part-3c-typed-wire-visitors.md)
4. `convert` builders, `schemadoc`, `jsonsize`, drizzle walks, the eager tuple slot walk (none need the type naming
   rework). `complex`, done (#830),
   [part-4](../../done/feature-visitor-one-pattern/part-4-converters-and-docs-walks.md)
5a. Shipped TS walks (run-types mocking, core, drizzle-orm) and the guide example. `complex`, done (#832),
    [part-5a](../../done/feature-visitor-one-pattern/part-5a-shipped-ts-walks.md)
5b. TS fuzz and test oracles, copied helpers. `medium`, done (#834), [part-5b](../../done/feature-visitor-one-pattern/part-5b-ts-fuzz-oracles.md)
6. `typeprint` printers: the `Generator` becomes one `PrintVisitor` per printer, planned on the printers as they
   are on main. `complex`, ready, [part-6](part-6-typeprint-printers.md)

## Follow-ups

Own todos the owner asked for while planning, outside this feature. Each is built in the queue, after the part it
waits for and after any later part that edits the same files:

`1 → 2 → 3a → 3b → 3c → F1 → 4 → F2 → 5a → 5b → F3 → F4 → 6 → F5`

- F1. Family short-name checks onto `FamilyOptions`: done (#829),
  [visitor-family-tag-checks](../../done/visitor-family-tag-checks.md).
- F2. Walks that keep their own cycle guard onto one front door: done (#831),
  [visitor-check-walks-one-front-door](../../done/visitor-check-walks-one-front-door.md).
- F3. Fuzz type generator `shape.kind` switches: done (#836),
  [visitor-fuzz-shape-walks](../../done/visitor-fuzz-shape-walks.md).
- F4. TS visitors throw on an unknown kind at run time: done (#839),
  [visitor-ts-default-throw](../../done/visitor-ts-default-throw.md).
- F5. Refresh the todos that name the old printer shape (`typeprint.Generator`, `...Gen` printers, per-kind
  methods, `arms`): `visitor-refresh-types-todos.md`. Waits for 6.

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
  `Generator` becomes one switch method per printer), one small `reflection` helper for checks (added in part 2).
- A variant of the same output (strict, fixed tuples) is an option field read inside a `case`. A different
  output is its own walk. Never a type test on the emitter, never a second kind dispatch before the switch.

### Owner decisions (planning, 2026-12-17)

- A front-door pre-answer over the whole subtree (the non-data verdict, a memo) may run before the switch: it is
  not a kind dispatch.
- Formerly-defaulted kinds with the same answer share one `case` line.
- Checks a family adds after its switch (format, contains, patternProperties, propertyNames) move to one
  `EmitConstraints` step the walker runs after `EmitVisitor`. Part 3a reports to the owner first if this changes
  the walker's architecture beyond that one step.
- Root-only families (classSerializerReg, jsonSchema) visit no nodes: a named exception, no switch.
- TS walks keep today's runtime fallback in their `default: { kind satisfies never; ... }`. Throwing instead is
  its own guidelines todo.
- Every check walk that can cycle enters through `reflection.CheckWalk` (F2, plan review 2026-12-18): baseShapeKey,
  the circular skeleton edges, the eager tuple walk (one per tuple side), part 6's record alias walk.
  `jsonKindsVisitor` is the exception: no guard; recursion ends in `unionKindsInProgress`.
- Bare printing is an option field, not its own printer. Moot since `T_<id>` modules print plain always: one form,
  no option.
- A helper that looks at one node and never visits children: if its fallback gives an answer for kinds it never
  names, it lists every kind (shared `case` lines, `KindRef`, then the panic) and keeps its name. A plain "is it one
  of these few kinds?" yes/no stays as it is.
- A switch on a number read off a payload (not a `RunType` field) keeps an out-of-enum line after the switch
  instead of the panic: a bad payload number must not crash (`TemplateSpanSchemaText`, `templateSpanText`).
- Family short-name checks (`w.FamilyTag == "pjs"`) are not part of 3b: their own guidelines todo.
- Switches over the fuzz type generator's own `shape.kind` are not part of this feature: their own guidelines todo.
- Part 6 renames the five `...Gen` printer types to `...Printer` in one rename-only commit.
- Part 6 plans on the printers as they are on main, no wait for the type naming rework (2026-12-18): "refactor
  those to the visitor switch pattern in their current state, no need to wait for any more types updates. we will
  reupdate any types todos after." F5 is that update.
- Part 5a converts core's `getHeaderNamesFromRunType` (public name kept, calls an internal `headerNamesVisitor`).
- A part may add an `..._EveryKindHasARow` test for a switch it touches only if it surfaces nothing new; an issue it
  surfaces that the refactor did not cause: drop the test, report it, the visitor contract test todo owns it.

### Order with other work

- The planned generated-code node tree rewrites case bodies in place. With a switch, no dispatch change is
  needed for it. Parts 3a-3c and 6 touch the same lines: the orchestrator sets the order.
- Part 6 changes `typeprint` before the type naming rework (owner decision above); the rework then plans on part
  6's `Printer` + `PrintVisitor` shape.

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
- The `type T = T[]` crash stays fixed (#818) and tested in every family, all three shapes.
- Generated output byte-identical at every part.
- `AGENTS.md` (root) and `ts-go-runtypes/AGENTS.md` name one pattern, the visitor (giant switch); no agent doc
  describes a visitor as a method-per-kind interface or a `Generator` any more.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
