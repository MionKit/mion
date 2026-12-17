---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-17
---

# Visitor part 5: printers and the other walks outside typefunctions

Part 5 of the `feature-visitor-one-pattern` umbrella.

## Size

`complex`: crosses `typeprint`, `convert`, `schemadoc`, `jsonsize` and the two wire printers in
`cachegen/typefunctions`, and replaces an abstraction: the 35-method `typeprint.Generator` becomes
`typeprint.Printer`, four hooks plus one `PrintVisitor`. A pure refactor: output stays byte-identical.

## Problem

Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`; lines from `1272c62`.

A walk visits a `RunType` graph and answers per kind. The rule is the visitor (giant switch): one
function named `...Visitor`, one `switch` listing every kind, no `default`, `panic("unreachable")`
after it. Five walks here have another shape.

### 1. `typeprint.Generator`: one method per kind

- The interface (`typeprint/typeprint.go:13-54`) has 4 hooks (`Reference`, `BackEdge`, `Format`,
  `Meta`) and 31 kind methods: 35 methods, not 36.
- `arms` (`:59-96`) is a positional table of method values in kind order, its length pinned against
  `reflection.NumKinds` at `:98-102`.
- `refuseKind` (`:105`) answers `TypeParameter`, `Intersection`, `EnumMember`, `Rest`, `Infer` with
  `Unsupported(n)` for every printer: the serializer collapses them before a printer sees them.
- `dispatch` (`:205`) also answers a kind outside `0..NumKinds-1` with `Unsupported(n)` (a `KindRef`
  sentinel handed undereferenced to `PrintMember`, `:213`). `printCore` (`:197`) and `PrintMember`
  call `dispatch`. `Print` (`:174`) is the front door: deref, `Reference`, `Enter` / `BackEdge`,
  `Format`, the kind, `Meta`.

Five printers implement it, each asserting `var _ typeprint.Generator`:

| Printer              | File                              | Assert | Prints                             |
| -------------------- | --------------------------------- | ------ | ---------------------------------- |
| `sourceTypeGen`      | `convert/sourcegen.go`            | `:8`   | `mion convert` type target, escape |
| `declGen`            | `convert/declgen.go`              | `:8`   | api-types declarations             |
| `dataOnlyGen`        | `convert/dataonlygen.go`          | `:8`   | `T_<id>` modules (`DataOnly<T>`)   |
| `CloneWireTypeGen`   | `tf/json_wire_type.go:14`         | `:19`  | `W_<id>` modules                   |
| `CompactWireTypeGen` | `tf/json_compact_wire_type.go:13` | `:18`  | `C_<id>` modules                   |

The three `convert` printers are built in `convert/generators.go:14-16` and held as `outputGen`
(`convert/print.go:664`: `typeprint.Generator` plus `shape`). `dataOnlyGen` reads `ctx.bare` in
`Format` (`dataonlygen.go:11`) and `Meta` (`:171`). Walks start at `convert/print.go:58`,
`tf/json_wire_type.go:40` and `tf/json_compact_wire_type.go:28`. `Walk.Gen` is read only inside
`typeprint.go` (`:181`, `:186`, `:193`, `:198`, `:209`).

### 2. `builderExpr`: the builders target, a switch with a `default`

`(*printContext).builderExpr` (`convert/printbuilder.go:15`) has its own front door: deref, `declRef`
for `TargetBuilders`, `Enter` on the path it shares with the type printer (`ctx.walk`), `TypeMeta` →
`builderEscape`, then the leaf format step (`:40-72`, per annotation, not per kind). The `switch` at
`:73` answers 23 kinds. The other 13 fall through to `return "", unsupportedDiag(node, ctx.decl)`
(`:339`): `Property`, `Method`, `Parameter`, `TypeParameter`, `Intersection`, `TupleMember`,
`EnumMember`, `Rest`, `IndexSignature`, `PropertySignature`, `MethodSignature`, `Infer`,
`CallSignature`.

### 3. The drizzle graph walks: closures, a `default` and an if-chain

Both are closures inside `specFromGraph` (`convert/drizzle.go:1035`), next to the `deref` (`:1037`),
`properties` (`:1045`) and `member` (`:1059`) closures.

- `literalText` (`:1066`): deref, nil → refuse, the `Sql<'text'>` carrier probe (`:1073-1083`, a
  member probe on any node), then a `switch` (`:1084`) over `Literal`, `Undefined`, `Tuple`,
  `ObjectLiteral`. The other 32 kinds reach `drizzleRefuse(decl, "%s: not a literal type (kind %d)",
where, node.Kind)` (`:1122`).
- `entryValueText` (`:1236`), the table-extras walk: an if-chain, `ObjectLiteral` (`:1242`, Sql
  carrier → `literalText`, `{col}` / `{table, col}` references, else members), `Tuple` (`:1281`),
  every other kind → `literalText(node, where)` (`:1296`).
- Neither has a cycle guard. Recorded here, not fixed: the move keeps output identical.

### 4. `schemadoc`'s renderer: a switch with a `default`

`(*docRenderer).exprCore` (`schemadoc/render.go:211`) runs the leaf format step (`:212-233`), then a
`switch` (`:234`) over 26 kinds. The other 10 reach `r.degrade("%s has no document spelling; rendered
as {}", KindLabel(node.Kind))` (`:300`): `Property`, `Parameter`, `TypeParameter`, `Intersection`,
`TupleMember`, `EnumMember`, `Rest`, `IndexSignature`, `PropertySignature`, `Infer`. Its front door is
`expr` (`:172`: resolve, `{$ref: '#'}` / `$defs` on a cycle, `TypeMeta` → `metaText` `:195`, which
calls `exprCore` on a meta-less copy).

### 5. `jsonsize`: a switch with a `default`

`(*walker).walkKind` (`cachegen/jsonsize/jsonsize.go:138`) is the switch; `walk` (`:112`: deref,
`depthCap`, memo, in-flight cycle check) is its front door. Its `default` (`:175`) answers
`TypeParameter` (21), `Rest` (29), `IndexSignature` (31), `Infer` (34), `CallSignature` (35) with
`unbounded(path, "kind <n> has no JSON size rule")`. Only a bounded result reaches generated output
(`cachegen/runtype/entries.go:401`).

### Switches that are not walks: they stay

Subsets of kinds that answer one question about one node, not a walk: `schemadoc/render.go:463`
(plain-literal union arms) and `:511` (object member classification), `jsonsize.go:382-385`, `:453`,
`:509`, `typeprint/shape.go:74`, `:167`, `typeprint/helpers.go:69`, `convert/print.go:735`
(`hasSignatureMembers`), the SubKind switches (`printbuilder.go:130`, `render.go:305`,
`jsonsize.go:535`), and the drizzle spec readers that check one node's kind (`drizzle.go:1131-1352`).
`convert/canonical.go` has no kind switch. `convert/drizzle.go:554` (`literalExprText`) walks tsgo
syntax, not a `RunType`.

## Plan

### 0. Before starting

Blocked until the type naming rework merges. That rework makes the type-module printers write each
child's module name (`T_<id>`, `W_<id>`, `C_<id>`) and record the dependency while printing, instead
of the `\x00t:<id>\x00` placeholder that `compiler/resolver/typemodules.go` scans and replaces. It
edits `typeprint/helpers.go` (`ModuleRef`), the `Reference` hooks of the data-only and wire printers
and `tf/tsmark.go`, and may turn the bare (plain) type-module print, today `ctx.bare`, into its own
printer. Once it has merged:

- Re-read every `file:line` in this todo.
- If the bare print became its own printer, it gets its own `PrintVisitor` like the five printers, and
  the `ctx.bare` reads named here are gone.

This part and part 4 (code families) both edit files under `tf/`, and the planned generated-code
node tree rewrites case bodies: the orchestrator sets the order. This part touches only
`tf/json_wire_type.go`, `tf/json_compact_wire_type.go` and their tests there.

Each step is its own commit, builds, and keeps `go -C ts-go-runtypes test ./pkg/... ./cmd/...` green.
Keep the comment that explains a kind's answer on that kind's `case`.

### 1. Renames only

- `typeprint.Generator` → `typeprint.Printer`; field `Walk.Gen` → `Walk.Printer`; `NewWalk`'s
  `gen Generator` parameter → `printer Printer`. Update the five `var _` asserts, `outputGen`'s embed
  (`convert/print.go:665`), `convert/generators_test.go:12`, and the test fakes.
- `(*walker).walkKind` → `jsonSizeVisitor` (call site `jsonsize.go:131`).
- The printer struct names (`sourceTypeGen`, `CloneWireTypeGen`, ...) stay: the exported ones are used
  by the resolver, and renaming them is churn this part does not need.

### 2. Each printer gets a `PrintVisitor` (Generator still in place)

Add to each of the five printers one method, one `switch` over all 36 kinds, each case calling the
existing kind method, the five refused kinds sharing one case:

```go
func (g *declGen) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	switch n.Kind {
	case reflection.KindNever:
		return g.Never(w, n)
	// ...every kind
	case reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// The serializer collapses these before a printer sees them.
		return "", typeprint.Unsupported(n)
	}
	panic("unreachable")
}
```

### 3. `typeprint`: the hooks plus `PrintVisitor`

In `typeprint/typeprint.go`:

- `Printer` keeps `Reference`, `BackEdge`, `Format`, `Meta` and adds `PrintVisitor(w *Walk, n
*reflection.RunType) (string, error)`; the 31 kind methods leave the interface.
- Delete `arm`, `arms`, the length pins and `refuseKind` (`:56-107`).
- `dispatch` keeps its range guard, so a `KindRef` still refuses and never reaches the panic:

  ```go
  func dispatch(w *Walk, n *reflection.RunType) (string, error) {
  	if n.Kind < 0 || n.Kind >= reflection.NumKinds {
  		return "", Unsupported(n)
  	}
  	return w.Printer.PrintVisitor(w, n)
  }
  ```

- Package comment (`:1-2`): each output form is one `Printer` whose `PrintVisitor` is one switch over
  every kind, and `Print` is the front door they all share.

### 4. Fold each printer's kind methods into its switch

One commit per printer. A method returning a constant or making one call becomes that line in its
`case`; kinds with the same answer share a case; a body of several statements becomes a named method
`print<Kind>`. Then delete the kind methods. `shape` and the four hooks stay methods.

- `sourceTypeGen` (`convert/sourcegen.go`): `printClass` (`nativeClassText`, else `classSpelling`).
  Shared cases: `Property`+`PropertySignature`, `Method`+`MethodSignature`.
- `declGen` (`convert/declgen.go`): `printLiteral` (`:66`, unique symbol), `printClass` (`:91-104`).
  Same shared cases.
- `dataOnlyGen` (`convert/dataonlygen.go`): `printLiteral` (`:70`, a symbol widens to `symbol`),
  `printClass` (`:93-102`). Shared: `Property`+`PropertySignature`; `Method`, `MethodSignature`,
  `CallSignature` → `typeprint.Unsupported(n)`.
- `CloneWireTypeGen` (`tf/json_wire_type.go`): `printClass` (`:194-199`), `printUnion` (`:241-250`).
  Shared: `Symbol`, `Regexp`, `Promise`, `Function` → `g.nonData(n)`; `Void`, `Null`, `Undefined` →
  `"null"`; `Method`, `MethodSignature`, `CallSignature`, `Parameter` → `typeprint.Unsupported(n)`.
- `CompactWireTypeGen` (`tf/json_compact_wire_type.go`): `printClass` (`:126-135`),
  `printObjectLiteral` (`:137-143`), `printUnion` (`:163-183`); `positionalText` and
  `mergedPositionalText` stay. `Regexp`, `Promise`, `Function` → `nonDataWire`.

Check each answer against the deleted method before deleting it, `ctx.bare` reads included.

### 5. Builders: `builderVisitor`

In `convert/printbuilder.go`, `builderExpr` stays the front door up to the leaf format step (`:15-72`)
and ends with `return ctx.builderVisitor(node)`. The `switch` (`:73-338`) moves into
`func (ctx *printContext) builderVisitor(node *reflection.RunType) (string, *Diagnostic)`, with the
`rt` / `tf` closures (`:32-39`). Recursive calls keep calling `builderExpr`. The 13 kinds listed in
Problem share one case returning `unsupportedDiag(node, ctx.decl)`.

It stays off `typeprint.Print`: it shares `ctx.walk` and its path with the type printer, which
`builderEscape` → `escapeTypeText` prints through, so moving it would need a second `Walk` sharing one
path.

### 6. schemadoc: `docVisitor`

In `schemadoc/render.go`, `exprCore` keeps the leaf format step and ends with `return
r.docVisitor(node)`; the switch (`:234-300`) moves into `func (r *docRenderer) docVisitor(node
*reflection.RunType) string`. The 10 kinds listed in Problem share one case returning `r.degrade("%s
has no document spelling; rendered as {}", KindLabel(node.Kind))`. `expr` stays its front door: a
cycle there renders a `$ref`, which `typeprint.Print` does not do.

### 7. jsonsize: no `default`

In `jsonSizeVisitor`, replace `default` (`jsonsize.go:175`) with:

```go
case reflection.KindTypeParameter, reflection.KindRest, reflection.KindIndexSignature,
	reflection.KindInfer, reflection.KindCallSignature:
	return unbounded(path, "kind "+strconv.Itoa(int(rt.Kind))+" has no JSON size rule")
}
panic("unreachable")
```

Fix the `MaxBytes` comment (`:70`, "a kind with no arm is never claimed bounded"): these kinds are
named and unbounded.

### 8. Drizzle: lift the closures, two visitors

The contract test that follows labels function declarations, so a visitor cannot stay a closure. In
`convert/drizzle.go`, add:

```go
// drizzleGraph reads one table declaration's reflected graph.
type drizzleGraph struct {
	resolve  func(id string) *reflection.RunType
	decl     *declaration
	fileInfo *drizzleFileInfo
	deps     drizzleDeps
}
```

- Methods `deref`, `properties`, `member`: the closure bodies at `:1037`, `:1045`, `:1059`.
- `literalText(node, where)`: the front door (deref, nil → refuse, the Sql carrier probe, which stays
  before the switch because it reads the members of any node), then `g.literalVisitor(node, where)`.
- `literalVisitor`: the four cases, plus one case listing the other 32 kinds → `drizzleRefuse(g.decl,
"%s: not a literal type (kind %d)", where, node.Kind)`.
- `entryValueText(node, where)`: deref, nil → refuse, then `g.entryVisitor(node, where)`: one switch,
  `ObjectLiteral` → `g.entryObjectText` (body `:1242-1279`), `Tuple` → `g.entryTupleText`
  (`:1281-1294`), the other 34 kinds in one case → `g.literalText(node, where)`.
- `sqlSpelling` is read from `g.fileInfo.sqlSpelling`.
- In `specFromGraph`: `graph := &drizzleGraph{resolve: resolved.Resolve, decl: decl, fileInfo:
fileInfo, deps: deps}` and `deref, properties, member := graph.deref, graph.properties,
graph.member`, so the rest of its body is unchanged apart from calls to `literalText` and
  `entryValueText`, which become `graph.literalText` and `graph.entryValueText`.

### 9. Gate

The umbrella's byte-identical gate: build base and branch `mion`, run `compile --tsconfig
tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>` in `packages/run-types`, again
with `tsconfig.fixedTuples.json`; `diff -r` must be empty. That compile covers the `T_`, `W_`, `C_`
printers, the `jsc` documents (`schemadoc`) and bounded `jsonsize` results. `mion convert`, the
api-types declarations, the builders and drizzle targets are not in it: their gate is the Go suite
(below), which must pass unchanged, goldens included.

## Tests

No new row tests: they come with the visitor contract test todo. Rows move, none is dropped.

- `typeprint/typeprint_test.go`:
  - `TestDispatch_EveryKindReachesItsNamedMethod` (`:48`) pins the `arms` order, which no longer
    exists. Rewrite it as `TestDispatch_EveryKindReachesPrintVisitor`: each kind `0..NumKinds-1`
    reaches `PrintVisitor` with its node; `KindRef` and `NumKinds` answer a `*Refusal` and never
    reach it. Keep `kindNames` (`:17`) and the `runtype.go` count check.
  - `namingGen` (`:236-327`) → `namingPrinter`: same hooks, a `PrintVisitor` answering the kind's
    name from a `names` slice field (a table lookup in a test fake, not a walk). `memberGen` (`:330`)
    → `memberPrinter`: its `PrintVisitor` answers `KindProperty` as its `Property` does today and the
    rest as `namingPrinter`. Every other test in the file keeps its expected strings.
  - `refusedKinds` (`:43`) goes. Its `TypeParameter` and `Infer` rows move to the printer tests
    below, as their refusal moves into each printer. `Intersection`, `EnumMember`, `Rest` already
    have rows there.
- `convert/print_coverage_test.go` `TestPrinters_PrintOrRefuseEachKind` (`:269`) and
  `tf/json_wire_type_test.go` `TestWireTypeGens_PrintsOrRefusesEachKind` (`:243`): both loop kinds to
  255 and skip `FamilyUnknown`, which today skips `TypeParameter` and `Infer`. Loop to
  `reflection.NumKinds` with no skip, and add the two moved rows: refused in `printerKinds`, with the
  reason ("the serializer resolves a type parameter / an `infer` before a printer sees it"), and
  `same(refused, nil)` in the wire rows. These two tests now catch a new kind: no row fails, a row
  with no `case` panics. That replaces the compile-time length pin on `arms`.
- `convert/generators_test.go` `TestGenerators_EmbedNothing` (`:11`): the slice type becomes
  `typeprint.Printer`; the check stays (an embedded printer would answer its outer's kinds).
  `tf/json_wire_type_test.go` `TestWireTypeGens_EmbedsNothing` (`:356`) is unchanged.
- Unchanged, must stay green: `convert` `TestPrintersCoverRunType` (`print_coverage_test.go:137`),
  `drizzle_test.go`, `roundtrip_test.go`, `printdecl*_test.go`, `convert_test.go`,
  `schemadocprobe_test.go` with `testdata/schemadoc_corpus.golden`; `tf` `TestCloneWireTypeGen_EveryKind`
  (`json_wire_type_test.go:46`) and `json_compact_wire_type_test.go`; `schemadoc/render_test.go`;
  `jsonsize/jsonsize_test.go` (`TestMaxBytes_UnboundedLeaves` `:83`, `TestMaxBytes_VisitsEveryWireSlot`
  `:308`); `compiler/apitypes/outside_test.go:417`.
- No test pins the formerly-defaulted answers of `builderVisitor` (13 kinds), `literalVisitor` (32),
  `docVisitor` (10) or `jsonSizeVisitor` (5). Each case returns exactly the old answer; until the
  contract test adds their row tests, a kind added to `reflection` panics in these four at runtime.

## Docs

Site docs: none, because no output and no user-visible behavior changes. Agent docs:
`ts-go-runtypes/AGENTS.md:25` says "An output = its own `typeprint.Generator`, one method per kind".
If the rules part has not already rewritten it, change it to "its own `typeprint.Printer`: four hooks
and one `PrintVisitor` switch", and name no `Generator` anywhere in agent docs.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Renaming the printer structs (`sourceTypeGen`, `CloneWireTypeGen`, ...).
- Moving `builderExpr`, `docRenderer`, `jsonsize` or the drizzle walks onto `typeprint.Print`: their
  outputs and cycle answers differ (escape, `$ref`, unbounded).
- A cycle guard for the drizzle walks, and any wrong answer a former `default` gave: the visitor
  contract test todo.
- The `//mion:visitor` labels and the row tests for the four non-`typeprint` visitors.
- The non-walk kind subsets listed in Problem.
- The bare type-module print as its own printer: the type naming rework's.
- tsgo syntax walks; code families (part 4), check walks (part 3), `reflection` (part 2), TS (part 6).

## Done when

- `typeprint` has no `Generator`, `arms`, length pins or `refuseKind`; `Printer` is the four hooks
  plus `PrintVisitor`; `dispatch` keeps its range guard.
- Each of the five printers has one `PrintVisitor`: one `switch` naming all 36 kinds, no `default`,
  `panic("unreachable")` after it, and no kind methods left.
- `builderVisitor`, `docVisitor`, `jsonSizeVisitor`, `drizzleGraph.literalVisitor` and
  `drizzleGraph.entryVisitor` are each one `switch` naming every kind, no `default`, a panic after
  it, each formerly-defaulted kind returning its old answer.
- The byte-identical gate is empty for both tsconfigs, and `go -C ts-go-runtypes test ./pkg/...
./cmd/...` is green; every row listed in Tests still runs, `TypeParameter` and `Infer` in their new
  place.
- No agent doc names `typeprint.Generator`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched
  source file, each committed on its own.
