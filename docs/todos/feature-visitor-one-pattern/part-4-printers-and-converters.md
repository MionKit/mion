---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-17
---

# Visitor (giant switch): the type printers, convert, schemadoc and jsonsize

Part 4 of the `feature-visitor-one-pattern` umbrella.

## Status

Blocked: waits on the type naming rework (part 8 of the generated-code node tree feature), which changes
`typeprint` and the type-module printers. Build only after it and parts 1-3 have merged, and after "Before
building" below.

## Size

`complex`: one PR across `typeprint`, `convert`, `schemadoc`, `jsonsize` and the two wire printers in
`cachegen/typefunctions`, and it replaces an abstraction: the 35-method `typeprint.Generator` becomes
`typeprint.Printer`, four hooks plus one `PrintVisitor` switch. A pure move: generated output stays byte-identical,
apart from one crash path (step 10) if it is reachable.

## Problem

Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers checked at
`481433e`; every file here is unchanged since `5c909a5`. Re-read each before editing (see "Before building").

A walk visits a `RunType` graph and answers per kind. The rule is the visitor (giant switch): one function named
`...Visitor`, one `switch` naming every kind, no `default`, `panic("unreachable")` after it. Seven walks here have
another shape.

### 1. `typeprint.Generator`: one method per kind

- The interface (`typeprint/typeprint.go:13-54`): 4 hooks (`Reference`, `BackEdge`, `Format`, `Meta`) and 31 kind
  methods, 35 in all.
- `arms` (`:59-96`): a positional table of method values in kind order, its length pinned against
  `reflection.NumKinds` (`:99-102`).
- `refuseKind` (`:105`) answers `TypeParameter`, `Intersection`, `EnumMember`, `Rest`, `Infer` with
  `Unsupported(n)` for every printer: the serializer collapses them before a printer sees them.
- `dispatch` (`:205`) also refuses a kind outside `0..NumKinds-1` (a `KindRef` sentinel handed undereferenced to
  `PrintMember`, `:213`). `printCore` (`:197`) and `PrintMember` call `dispatch`.
- `Print` (`:174`) is the front door: deref, `Reference`, `Enter` / `BackEdge`, `Format`, the kind, `Meta`.
  `Walk.Gen` (`:125`) is read only inside `typeprint.go` (`:181`, `:186`, `:193`, `:198`, `:209`).

Five printers implement it, each asserting `var _ typeprint.Generator`:

| Printer              | File                              | Assert | Prints                             |
| -------------------- | --------------------------------- | ------ | ---------------------------------- |
| `sourceTypeGen`      | `convert/sourcegen.go`            | `:8`   | `mion convert` type target, escape |
| `declGen`            | `convert/declgen.go`              | `:8`   | api-types declarations             |
| `dataOnlyGen`        | `convert/dataonlygen.go`          | `:8`   | `T_<id>` modules (`DataOnly<T>`)   |
| `CloneWireTypeGen`   | `tf/json_wire_type.go:14`         | `:19`  | `W_<id>` modules                   |
| `CompactWireTypeGen` | `tf/json_compact_wire_type.go:13` | `:18`  | `C_<id>` modules                   |

- The three `convert` printers are built in `convert/generators.go:14-16` and held as `outputGen`
  (`convert/print.go:664-667`: `typeprint.Generator` plus `shape`).
- `dataOnlyGen` reads `ctx.bare` in `Format` (`dataonlygen.go:11`) and `Meta` (`:171`); `printtype.go:237` reads it
  too. It is set at `printdecl.go:148` / `:447`.
- Walks start at `convert/print.go:58`, `tf/json_wire_type.go:40`, `tf/json_compact_wire_type.go:28`.
- The wire printers build their own `EmitContext{walker: &Walker{FixedTuples, derefFn}}`
  (`tf/json_wire_type.go:32-35`) and read the encoders' layout calls (`wireUnionOf`, `collectCompactDeclaredSlots`,
  `wireTupleSlotOf`, `holdsUndefined`, `wireCompactKeyed`).

### 2. `builderExpr`: the builders target, a switch with a fall-through

`(*printContext).builderExpr` (`convert/printbuilder.go:15`) is its own front door: deref, `declRef` for
`TargetBuilders`, `Enter` on the path it shares with the type printer (`ctx.walk`), `TypeMeta` → `builderEscape`,
then the leaf format step (`:40-72`, per format annotation, not per kind). The `switch` at `:73` names 23 kinds. The
other 13 fall through to `return "", unsupportedDiag(node, ctx.decl)` (`:339`): `Property`, `Method`, `Parameter`,
`TypeParameter`, `Intersection`, `TupleMember`, `EnumMember`, `Rest`, `IndexSignature`, `PropertySignature`,
`MethodSignature`, `Infer`, `CallSignature`.

### 3. The drizzle graph walks: closures, a fall-through and an if-chain

Both are closures inside `specFromGraph` (`convert/drizzle.go:1035`), next to the `deref` (`:1037`), `properties`
(`:1045`) and `member` (`:1058`) closures and `sqlSpelling` (`:1036`).

- `literalText` (`:1067`): deref, nil → refuse, the `Sql<'text'>` carrier probe (`:1072-1083`, a member probe on
  any node), then a `switch` (`:1084`) over `Literal`, `Undefined`, `Tuple`, `ObjectLiteral`. The other 32 kinds
  reach `drizzleRefuse(decl, "%s: not a literal type (kind %d)", where, node.Kind)` (`:1122`).
- `entryValueText` (`:1237`), the table-extras walk: an if-chain. `ObjectLiteral` (`:1242`: Sql carrier →
  `literalText`, `{col}` / `{table, col}` references, else members), `Tuple` (`:1281`), every other kind →
  `literalText(node, where)` (`:1296`).
- Neither has a cycle guard (step 10).

### 4. `schemadoc`'s renderer: a switch with a fall-through

`(*docRenderer).exprCore` (`schemadoc/render.go:211`) runs the leaf format step (`:212-233`), then a `switch`
(`:234`) over 26 kinds. The other 10 reach `r.degrade("%s has no document spelling; rendered as {}",
KindLabel(node.Kind))` (`:300`): `Property`, `Parameter`, `TypeParameter`, `Intersection`, `TupleMember`,
`EnumMember`, `Rest`, `IndexSignature`, `PropertySignature`, `Infer`. Its front door is `expr` (`:172`: resolve,
`{$ref: '#'}` / `$defs` on a cycle, `TypeMeta` → `metaText` `:195`, which calls `exprCore` on a meta-less copy).
Callers: `tf/json_schema_doc.go:36` (the JsonSchemaDoc family) and `convert/schemadocprobe.go:42`.

### 5. `jsonsize`: a switch with a `default`

`(*walker).walkKind` (`cachegen/jsonsize/jsonsize.go:138`) is the switch; `walk` (`:112`: deref, `depthCap`, memo,
in-flight cycle check) is its front door and only caller (`:131`). Its `default` (`:175`) answers `TypeParameter`,
`Rest`, `IndexSignature`, `Infer`, `CallSignature` with `unbounded(path, "kind <n> has no JSON size rule")`. Only a
bounded result reaches generated output (`cachegen/runtype/entries.go:401`). The `MaxBytes` comment (`:70`) says "a
kind with no arm is never claimed bounded".

### 6. `selfLandsInEagerTupleSlot`: a closure walk with an if-chain and a helper that re-tests the kind

`(*printContext).selfLandsInEagerTupleSlot` (`convert/print.go:542`) walks a closure: deref, root check, a seen set
keyed by id plus the `crossedTuple` flag, then `ctx.unionArms` (`:508`, which itself returns unless the node is a
`Union`: a second dispatch) and `if node.Kind != KindTuple` (`:568`). Every other kind answers `false`. `unionArms`
has no other caller. Callers: `eagerTupleCycleDiag` (`:521`), reached from `print.go:253` and `callsites.go:312`.
Pinned by `convert/circular_test.go`. The earlier investigation missed this walk; it is in scope here.

### Switches that are not walks: they stay

One question about one node, not a walk, so no `Visitor` name: `schemadoc/render.go:463` (plain-literal union arms),
`:511` (object member classification), `schemadoc/keywords.go:302` and `typeprint/helpers.go:201` (index key kind),
`jsonsize.go:382-385`, `:453`, `:509`, `typeprint/shape.go:74`, `:167`, `typeprint/helpers.go:69`
(`ReferenceWorthy`), `convert/print.go:736` (`hasSignatureMembers`), the `SubKind` switches (`printbuilder.go:130`,
`render.go:305`, `jsonsize.go:535`), the `KindLabel` table (`schemadoc/leaf.go:282`), the drizzle spec readers
that check one node's kind (`drizzle.go:1131-1352`), and `printdecl.go:364` / `:418` (declaration kinds).
`convert/canonical.go` is a kind-blind copy with one `Union` sort test (`:101`): no per-kind answer, it stays.
`convert/drizzle.go:554` (`literalExprText`), `callsites.go:127` and `set.go` walk tsgo syntax, not a `RunType`.

## Context

- Investigated from the umbrella only; no prior discussion of this part. An earlier plan of this part was written
  against older code and removed when the umbrella was renumbered; this todo re-checks every pointer at HEAD and
  adds the eager-tuple walk it missed.
- Owner's choices for the umbrella: parts built one at a time by child sessions; this part planned now and built
  once the type naming rework has merged.
- Decided in this plan (each a choice the owner sees):
  - **`Printer`, not `Generator`.** The umbrella's done-when removes the `Generator` interface; the four hooks stay,
    so an interface remains. Named `typeprint.Printer`: hooks plus `PrintVisitor`. Field `Walk.Gen` →
    `Walk.Printer`.
  - **Printer struct names stay** (`sourceTypeGen`, `CloneWireTypeGen`, ...): the exported ones are used by the
    resolver; renaming is churn this move does not need. Test names (`TestGenerators_EmbedNothing`,
    `TestWireTypeGens_*`) stay too.
  - **Own front doors for the non-printer walks.** `builderExpr`, `docRenderer.expr`, `jsonsize.walk`, the drizzle
    `literalText` / `entryValueText` and the eager-tuple walk keep their own front door. Their cycle answers differ
    from `typeprint.Print` (escape diagnostic, `$ref`, unbounded, refusal, `false` with a flag-keyed seen set).
    `builderExpr` shares `ctx.walk`'s path with the type printer (`builderEscape` → `escapeTypeText` prints through
    it), so moving it onto `Print` would need a second `Walk` sharing one path. Part 2's check front door was
    considered for the eager-tuple walk: its seen key carries the `crossedTuple` flag, so it keeps its own.
  - **Closures become methods.** The contract test that follows labels function declarations, so a visitor cannot
    stay a closure (drizzle, eager tuple).
  - **Formerly-defaulted kinds.** The umbrella says each gets "its own `case`". Read here as: each kind is named in
    a `case`, with exactly the old answer; kinds with one shared answer share one case list (32 kinds in the drizzle
    literal walk). Open to the owner (below).
  - **`ctx.bare` stays an option field** read inside `Format` / `Meta` / `printtype.go:237`, as the umbrella says a
    variant (strict, bare, fixed tuples) is. The naming rework says the bare print should become its own printer:
    whatever has merged wins (see "Before building").
- Open, for the owner:
  - Bare print: umbrella (option field) or naming rework (own printer)? Recommended: option field.
  - The formerly-defaulted reading above. Recommended: shared case list.
  - Split: steps 6-11 do not wait on the naming rework. Recommended: keep one PR; if the rework is still open when
    part 3 merges, the owner may take steps 6-11 out as their own part and build them first.

## Plan

### 0. Before building

Preconditions: parts 1, 2 and 3 have merged, and the type naming rework (part 8 of the generated-code node tree
feature: type modules print their children's names directly, no `\x00t:<id>\x00` placeholder scanned and replaced by
`compiler/resolver/typemodules.go`) has merged.

Refresh this plan first; it may be stale in these places:

- **The naming rework** edits `typeprint/helpers.go` (`ModuleRef` `:84`, `DeclRef` `:13`), the `Reference` hooks
  of `dataOnlyGen` (`dataonlygen.go:162`), `CloneWireTypeGen` (`json_wire_type.go:50`) and `CompactWireTypeGen`
  (`json_compact_wire_type.go:37`), their `Text` methods (`:39`, `:27`), `convert/printdecl.go` and
  `typeprint_test.go` (`TestModuleRef_NestedModuleWorthyNodesOnly` `:346`). Check:
  - the hook set: a hook added (e.g. one recording a child dependency) or changed joins `Printer`'s hooks, so
    "four hooks" becomes the real count;
  - the bare print: if it became its own printer, it gets its own `PrintVisitor` like the five, and the `ctx.bare`
    reads named here are gone; `NewTypeModulePrinter`'s signature in the coverage test may change;
  - a wire printer option to print children with value names (for the `W_ = T_` equality) is an option field, read
    in the `Reference` hook, never in a `case`;
  - every `file:line` in `convert/`, `tf/json_*wire_type.go` and `typeprint/`.
- **Part 3** reworks `EmitContext` / `Walker` and moves emitter type tests to family options. The wire printers
  build an `EmitContext` themselves (`json_wire_type.go:32-35`) and call the layout helpers listed in Problem:
  adjust the construction to part 3's shape, no other change.
- **Part 2** may rename or wrap `reflection.ValueNonData` (read by `typeprint.IsNonDataArm`, `typeprint/shape.go`)
  and adds the check front door: follow its names.
- **Part 1** rewrote the visitor rule in `ts-go-runtypes/AGENTS.md`: read it, follow it where this plan differs.
- **New printers**: `grep -rn "typeprint.Generator" ts-go-runtypes/pkg` for any printer added since; each gets the
  same treatment.

Each step is its own commit, builds, and keeps `go -C ts-go-runtypes test ./pkg/... ./cmd/...` green. Keep the
comment that explains a kind's answer on that kind's `case`. Renames are pure renames.

### 1. Renames only

- `typeprint.Generator` → `typeprint.Printer`; field `Walk.Gen` → `Walk.Printer`; `NewWalk`'s `gen Generator`
  parameter → `printer Printer`. Update the five `var _` asserts, `outputGen`'s embed (`convert/print.go:665`),
  `convert/generators_test.go:12`, and the test fakes in `typeprint_test.go`.
- `(*walker).walkKind` → `jsonSizeVisitor` (call site `jsonsize.go:131`).

### 2. Each printer gets a `PrintVisitor` (the kind methods still in place)

Add to each printer one method, one `switch` over all 36 kinds, each case calling the existing kind method, the five
kinds `refuseKind` answered sharing one case:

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

Same for the test fakes `namingGen` / `memberGen` (renamed in step 3).

### 3. `typeprint`: the hooks plus `PrintVisitor`

In `typeprint/typeprint.go`:

- `Printer` keeps `Reference`, `BackEdge`, `Format`, `Meta` and adds `PrintVisitor(w *Walk, n *reflection.RunType)
  (string, error)`; the 31 kind methods leave the interface.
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

- Package comment (`:1-2`): each output form is one `Printer` whose `PrintVisitor` is one switch over every kind;
  `Print` is the front door they share.
- Test fakes: `namingGen` (`typeprint_test.go:236-327`) → `namingPrinter`, same hooks, `PrintVisitor` answering
  the kind's name from a `names` slice field (a lookup in a test fake, not a walk). `memberGen` (`:329`) →
  `memberPrinter`: its own `PrintVisitor` answers `KindProperty` as its `Property` does today, every other kind as
  `namingPrinter`; it stops embedding (the embed would answer kinds for it).

### 4. Fold each printer's kind methods into its switch

One commit per printer. A method returning a constant or making one call becomes that line in its `case`; kinds with
the same answer share a case; a body of several statements becomes a named method `print<Kind>`. Then delete the
kind methods. `shape` and the hooks stay methods.

- `sourceTypeGen` (`convert/sourcegen.go`): `printClass` (`:87-92`: `nativeClassText`, else `classSpelling`). Shared
  cases: `Property`+`PropertySignature`, `Method`+`MethodSignature`. `Enum` (`:74-77`) → `withErr(...)` inline.
- `declGen` (`convert/declgen.go`): `printLiteral` (`:66-72`, unique symbol), `printClass` (`:91-104`). `Enum`
  inline. Same shared cases.
- `dataOnlyGen` (`convert/dataonlygen.go`): `printLiteral` (`:70-75`, a symbol widens to `symbol`), `printClass`
  (`:93-101`). Shared: `Property`+`PropertySignature`; `Method`, `MethodSignature`, `CallSignature` →
  `typeprint.Unsupported(n)`.
- `CloneWireTypeGen` (`tf/json_wire_type.go`): `printClass` (`:194-199`), `printUnion` (`:241-250`). Shared:
  `Symbol`, `Regexp`, `Promise`, `Function` → `g.nonData(n)`; `Void`, `Null`, `Undefined` → `"null"`; `Method`,
  `MethodSignature`, `CallSignature`, `Parameter` → `typeprint.Unsupported(n)`; `Property`+`PropertySignature`.
- `CompactWireTypeGen` (`tf/json_compact_wire_type.go`): `printClass` (`:126-134`), `printObjectLiteral`
  (`:137-142`), `printUnion` (`:163-182`); `positionalText` and `mergedPositionalText` stay. `Symbol`, `Regexp`,
  `Promise`, `Function` → `nonDataWire`; the rest shared as in the clone printer.

Check each answer against the deleted method before deleting it, `ctx.bare` reads included.

### 5. `outputGen`

`outputGen` (`convert/print.go:664`) embeds `typeprint.Printer` plus `shape`; its comment says "printer".
`generators.go` comments that say "generator" for the interface follow the new name.

### 6. Builders: `builderVisitor`

In `convert/printbuilder.go`, `builderExpr` stays the front door up to the leaf format step (`:15-72`) and ends with
`return ctx.builderVisitor(node)`. Commit A moves the `switch` (`:73-339`, fall-through included) unchanged into
`func (ctx *printContext) builderVisitor(node *reflection.RunType) (string, *Diagnostic)` with the `rt` / `tf`
closures (`:32-39`). Commit B names the 13 kinds in one case returning `unsupportedDiag(node, ctx.decl)` and adds the
panic. Recursive calls keep calling `builderExpr`.

### 7. schemadoc: `docVisitor`

In `schemadoc/render.go`, `exprCore` keeps the leaf format step and ends with `return r.docVisitor(node)`. Commit A
moves the switch (`:234-300`) into `func (r *docRenderer) docVisitor(node *reflection.RunType) string`; commit B names
the 10 kinds in one case returning `r.degrade("%s has no document spelling; rendered as {}",
KindLabel(node.Kind))`. `expr` stays the front door.

### 8. jsonsize: no `default`

In `jsonSizeVisitor`, replace `default` (`jsonsize.go:175`) with a case naming `TypeParameter`, `Rest`,
`IndexSignature`, `Infer`, `CallSignature`, same `unbounded(...)` text, then `panic("unreachable")`. Fix the
`MaxBytes` comment (`:70`): these kinds are named and unbounded.

### 9. Drizzle: lift the closures, two visitors

In `convert/drizzle.go`, add:

```go
// drizzleGraph reads one table declaration's reflected graph.
type drizzleGraph struct {
	resolve  func(id string) *reflection.RunType
	decl     *declaration
	fileInfo *drizzleFileInfo
	deps     drizzleDeps
}
```

- Methods `deref`, `properties`, `member`: the closure bodies at `:1037`, `:1045`, `:1058`.
- `literalText(node, where)`: the front door (deref, nil → refuse, the Sql carrier probe, which stays before the
  switch because it reads the members of any node), then `g.literalVisitor(node, where)`.
- `literalVisitor`: the four cases, plus one case listing the other 32 kinds → `drizzleRefuse(g.decl, "%s: not a
  literal type (kind %d)", where, node.Kind)`.
- `entryValueText(node, where)`: deref, nil → refuse, then `g.entryVisitor(node, where)`: `ObjectLiteral` →
  `g.entryObjectText` (body `:1242-1279`), `Tuple` → `g.entryTupleText` (`:1281-1294`), the other 34 kinds in one
  case → `g.literalText(node, where)`.
- `sqlSpelling` is read from `g.fileInfo.sqlSpelling`.
- In `specFromGraph`: `graph := &drizzleGraph{...}`, then `deref, properties, member := graph.deref,
  graph.properties, graph.member`, so the rest of its body changes only where it calls `literalText` /
  `entryValueText`.

Commit A lifts the closures unchanged; commit B turns the switch and the if-chain into the two visitors.

### 10. Drizzle: the missing cycle guard (a fix, only if reachable)

Neither drizzle walk guards cycles, so a recursive literal type in a table's extras or a column default would
recurse until the stack overflows. First write the failing test through real source (`drizzle_test.go` style, every
dialect): a table whose extras or default holds a self-referencing type (`type R = readonly [1, R]`, `{a: R}`).

- It crashes → add a path set to `drizzleGraph` in both front doors; a node already on the path refuses with
  `drizzleRefuse(decl, "%s: a recursive type has no literal spelling", where)`. Own commit with
  `TestDrizzle_RecursiveLiteralRefuses`. Output elsewhere is unchanged.
- The type layer never lets it reach the walk → no guard; one comment on `literalText` says why.

The TS twin (`packages/drizzle-orm/src/fromType.ts`) is part 5's; if the Go walk needed the guard, say so in this
PR's description for part 5.

### 11. The eager-tuple walk: `eagerTupleSlotVisitor`

In `convert/print.go`: commit A lifts the closure into a method `selfInEagerTupleSlot(node, crossedTuple, seen)`
(the front door: deref, root check, flag-keyed seen set), unchanged. Commit B adds
`eagerTupleSlotVisitor(node, crossedTuple, seen) bool`: `Union` → each arm through the front door (the
`unionArms` body, inlined; `unionArms` is deleted), `Tuple` → its slots as today, every other kind in one case →
`false` (today the closure returns `found` for any non-tuple, `false` unless it is a union).
`selfLandsInEagerTupleSlot`
calls the front door from the root.

### 12. Gate

The umbrella's byte-identical gate: build base and branch `mion` (`go build -buildvcs=false -o <bin> ./cmd/mion`),
run `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>` in
`packages/run-types`, again with `tsconfig.fixedTuples.json`, and once more with `--target scriptc` (the only run
that prints the bare `T_` modules; confirm it runs without a scriptc entry, else say so in the PR). `diff -r` empty for
each. That covers the `T_`, `W_`, `C_` printers, the JSON schema documents (`schemadoc`) and bounded `jsonsize`
results. `mion convert`, the api-types declarations, builders and drizzle are not in it: their gate is the Go suite,
which must pass unchanged, goldens included.

## Tests

No new row tests: they come with the visitor contract test feature. Rows move, none is dropped. The one new test is
step 10's, a fix.

- `typeprint/typeprint_test.go`:
  - `TestDispatch_EveryKindReachesItsNamedMethod` (`:48`) pins the `arms` order, which no longer exists. Rewrite as
    `TestDispatch_EveryKindReachesPrintVisitor`: each kind `0..NumKinds-1` reaches `PrintVisitor` with its node;
    `KindRef` and `NumKinds` answer a `*Refusal` and never reach it. Keep `kindNames` (`:17`) and its count check.
  - `refusedKinds` (`:42`) goes: the refusal moves into each printer. Its rows move: `Intersection`, `EnumMember`,
    `Rest` already have rows in both printer tests below; `TypeParameter` and `Infer` are added there.
  - Every other test in the file keeps its expected strings.
- `convert/print_coverage_test.go` `TestPrinters_PrintOrRefuseEachKind` (`:269`) and `tf/json_wire_type_test.go`
  `TestWireTypeGens_PrintsOrRefusesEachKind` (`:243`): both loop kinds to 255 and skip `FamilyUnknown`, which today
  skips `TypeParameter` and `Infer`. Loop to `reflection.NumKinds` with no skip and add the two moved rows: refused in
  `printerKinds` with the reason ("the serializer resolves a type parameter / an `infer` before a printer sees it"),
  and `same(refused, nil)` in the wire rows. These two tests now catch a new kind (no row fails, a row with no `case`
  panics), replacing the compile-time length pin on `arms`.
- `convert/generators_test.go` `TestGenerators_EmbedNothing` (`:11`): the slice type becomes `typeprint.Printer`;
  the check stays. `tf/json_wire_type_test.go` `TestWireTypeGens_EmbedsNothing` (`:356`) is unchanged.
- Unchanged, must stay green: `convert` `TestPrintersCoverRunType` (`print_coverage_test.go:137`), `drizzle_test.go`,
  `circular_test.go`, `roundtrip_test.go`, `printdecl*_test.go`, `convert_test.go`, `schemadocprobe_test.go` with
  `testdata/schemadoc_corpus.golden`; `tf` `TestCloneWireTypeGen_EveryKind` (`json_wire_type_test.go:46`) and
  `json_compact_wire_type_test.go`; `schemadoc/render_test.go`; `jsonsize/jsonsize_test.go`
  (`TestMaxBytes_UnboundedLeaves` `:83`, `TestMaxBytes_VisitsEveryWireSlot` `:308`); every umbrella row test,
  `compiler/apitypes/outside_test.go:417` included.
- No test pins the formerly-defaulted answers of `builderVisitor` (13 kinds), `literalVisitor` (32), `entryVisitor`
  (34), `docVisitor` (10), `jsonSizeVisitor` (5) or `eagerTupleSlotVisitor` (34). Each case returns exactly the old
  answer; until the contract test adds their row tests, a new kind panics there at runtime.
- `pnpm test` on a bootstrapped host before the PR (the devtools convert and api-types suites run the `mion` binary).

## Docs

Site docs: none, because no output and no user-visible behavior changes.

Agent docs and specs: no agent doc or todo may still name `typeprint.Generator` once it is gone. Grep the repo
(`grep -rn "typeprint.Generator" --include=*.md .`, `docs/done/` excluded) and change each hit to
`typeprint.Printer` (four hooks and one `PrintVisitor` switch), or drop it. At planning time:
`ts-go-runtypes/AGENTS.md:25` (part 1 may already have rewritten it) and one line each in the scriptc typed
generated code feature umbrella and the generated-code node tree feature umbrella.

These may go stale once this part merges: the visitor rule in `ts-go-runtypes/AGENTS.md` (its models and "copy
one" tests), and the visitor contract test feature's list of walks with no row test (`builderExpr`, drizzle
`literalText`, `RenderDocumentWire`: their switches become `builderVisitor`, `literalVisitor`, `docVisitor`).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Renaming the printer structs (`sourceTypeGen`, `CloneWireTypeGen`, ...).
- Moving `builderExpr`, `docRenderer`, `jsonsize`, the drizzle walks or the eager-tuple walk onto `typeprint.Print`:
  their outputs and cycle answers differ.
- Any wrong answer a former `default` gave, the `//mion:visitor` labels, and the row tests for the non-`typeprint`
  visitors: the visitor contract test feature.
- The non-walk kind subsets listed in Problem; tsgo syntax walks.
- The `reflection` tables and rule docs (part 1), check walks (part 2), code families and typed-wire walks (part 3),
  TS walks including drizzle's `fromType.ts` (part 5).

## Done when

- `typeprint` has no `Generator`, `arms`, length pins or `refuseKind`; `Printer` is the hooks plus `PrintVisitor`;
  `dispatch` keeps its range guard.
- Each printer (five, or six if the naming rework made the bare print its own) has one `PrintVisitor`: one `switch`
  naming all 36 kinds, no `default`, `panic("unreachable")` after it, no kind methods left.
- `builderVisitor`, `docVisitor`, `jsonSizeVisitor`, `drizzleGraph.literalVisitor`, `drizzleGraph.entryVisitor` and
  `eagerTupleSlotVisitor` are each one `switch` naming every kind, no `default`, a panic after it, each
  formerly-defaulted kind returning its old answer; `unionArms` is gone.
- The drizzle cycle question is answered: a guard with its test, or a comment saying why none is needed.
- The byte-identical gate is empty for all three runs; `go -C ts-go-runtypes test ./pkg/... ./cmd/...` is green;
  every row listed in Tests still runs, `TypeParameter` and `Infer` in their new place.
- No agent doc or todo names `typeprint.Generator`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
