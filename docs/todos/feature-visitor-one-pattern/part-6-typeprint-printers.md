---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-17
---

# Visitor part 6: the `typeprint` printers, one `PrintVisitor` per printer

## Size

`complex`: one PR across `typeprint`, `convert` and `cachegen/typefunctions` that replaces an abstraction: the
35-method `typeprint.Generator` becomes `typeprint.Printer`, the four hooks plus one `PrintVisitor` switch per
printer. A pure move: generated output stays byte-identical.

## Status

Blocked on the type naming rework ("Type modules print their children's names directly", part 8 of the generated-code
node tree feature): it rewrites the `Reference` hooks, `ModuleRef` and the type-module printers this part moves.
Build only once it and parts 1 to 5b of this umbrella have merged, and after step 0 ("Before building") refreshed
this plan.

## Problem

Part 6 of the umbrella `docs/todos/feature-visitor-one-pattern/feature.md`, the last one (read it first: the
pattern, the "Every part" rules and the owner decisions live there).

Paths below are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers checked at HEAD
`ab2f061`; none of these files changed since `5c909a5`. The rework will move many of them (step 0).

A walk visits a `RunType` graph and answers per kind. The rule is the visitor (giant switch): one function named
`...Visitor`, one `switch` naming every kind, no `default`, `panic("unreachable")` after it. Two walks here have
another shape, and two one-node helpers hide answers in a fallback.

### 1. `typeprint.Generator`: one method per kind (the textbook visitor the umbrella rules out)

- The interface (`typeprint/typeprint.go:12-54`): 4 hooks (`Reference`, `BackEdge`, `Format`, `Meta`) and 31 kind
  methods.
- `arm` / `arms` (`:56-96`): a positional table of method values in kind order; its length is pinned against
  `reflection.NumKinds` at compile time (`:98-102`).
- `refuseKind` (`:104-107`) answers `TypeParameter`, `Intersection`, `EnumMember`, `Rest`, `Infer` with
  `Unsupported(n)` for every printer: the serializer collapses them before a printer sees them.
- `Print` (`:174`) is the front door: `Deref`, nil → refuse, `Reference` hook, `Enter` / `BackEdge` hook,
  `printCore` (`:197`: `Format` hook, then `dispatch`), `Meta` hook. `PrintMember` (`:213`) calls `dispatch`
  directly for a member, naming its container and index.
- `dispatch` (`:205`) refuses a kind outside `0..len(arms)-1` (a `KindRef` left as is when `Walk.Resolve` is nil;
  every `PrintMember` caller derefs first: `typeprint/shape.go:258,272`, `typeprint/composites.go:107`,
  `convert/printtype.go:92`), then calls `arms[n.Kind](w.Gen, w, n)`.
- `Walk.Gen` (`:125`) is read only inside `typeprint.go` (`:181`, `:186`, `:193`, `:198`, `:209`) and by
  `typeprint_test.go:99`. `NewWalk(gen Generator, ...)` (`:137`) is called at `convert/print.go:58`,
  `tf/json_wire_type.go:40`, `tf/json_compact_wire_type.go:28` and in the tests.

The five printers, each asserting `var _ typeprint.Generator`:

| Printer              | File                          | Assert | Prints                                     |
| -------------------- | ----------------------------- | ------ | ------------------------------------------ |
| `sourceTypeGen`      | `convert/sourcegen.go`        | `:8`   | `mion convert` type target, builder escape |
| `declGen`            | `convert/declgen.go`          | `:8`   | api-types declarations                     |
| `dataOnlyGen`        | `convert/dataonlygen.go`      | `:8`   | `T_<id>` modules (`DataOnly<T>`), bare too |
| `CloneWireTypeGen`   | `tf/json_wire_type.go`        | `:19`  | `W_<id>` modules                           |
| `CompactWireTypeGen` | `tf/json_compact_wire_type.go`| `:18`  | `C_<id>` modules                           |

- The three `convert` printers are built in `convert/generators.go:14-16` and held as `outputGen`
  (`convert/print.go:663-667`: `typeprint.Generator` plus `shape`).
- Bare printing is already an option field: `dataOnlyGen` reads `g.ctx.bare` in its `Format` hook
  (`dataonlygen.go:11`) and `Meta` hook (`:171`), and `collectionSpelling` reads `ctx.bare`
  (`convert/printtype.go:237`, reached from the array and class cases). Set at `convert/printdecl.go:148` from
  `NewTypeModulePrinter(resolve, bare)` (`:444`), whose caller passes `Profile.BareTypeModules()`
  (`compiler/resolver/typemodules.go:75`): on for `--target scriptc` only.
- The wire printers build their own `EmitContext{walker: &Walker{FixedTuples, derefFn}}`
  (`tf/json_wire_type.go:22-36`) and read the encoders' layout calls (`wireUnionOf`, `collectCompactDeclaredSlots`,
  `wireTupleSlotOf`, `holdsUndefined`, `keyMayBeMissing`, `wireCompactKeyed`, `wireIndexSkipped`, `wireShapeOf`).

### 2. `recordAliasWouldCycle`: a closure walk with an if-chain

`typeprint/shape.go:209` decides whether `Record<string, V>` would make a declaration reference itself (TS2456),
which picks between `Record<…>` and the object-literal spelling in `ObjectText` (`:195`). A closure `walk`
(`:211-243`): `Deref`, nil → `false`, `node.ID == w.RootID` → `true`, a `seen` set keyed by `node.ID` (an ID-less
node marks `seen[""]`), then `if Union` → each arm, `if != ObjectLiteral` → `false`, else the object's lone plain
string index value. Every kind but `Union` and `ObjectLiteral` answers `false`, an unresolved `KindRef` included
(nil `Resolve`). Its only pin: `convert/circular_test.go:300` `TestChain_RecursiveIndexPrintsTheLiteralSpelling`.
The umbrella's investigation missed it; no other part claims it, so it is here.

### 3. One-node helpers whose fallback hides answers

Owner rule (umbrella "Owner decisions"): a helper that looks at one node and never visits children lists every
kind (shared `case` lines, `KindRef`, then the panic) and keeps its name when its fallback answers kinds it never
names. Two here do:

- `templateSpanText` (`typeprint/helpers.go:194`): names `String`, `Number`, `BigInt`, `Any`, `Unknown`, `Literal`;
  every other span kind falls out to `return "", false` (no spelling, the template literal refuses). A
  `Literal` whose value is none of string / number / bool falls out the same way.
- `CollectShape`'s member switch (`typeprint/shape.go:74-90`): names `CallSignature`, `MethodSignature`, `Method`
  (kept), `PropertySignature`, `Property` (checked, kept); `default` refuses "object member %q (%s) is not
  convertible yet". `IndexSignature` never reaches it: the branch at `:56-65` takes it first and `continue`s.

### Switches that stay as they are

Plain "is it one of these few kinds?" yes / no questions (owner rule), or switches not on the kind:
`ReferenceWorthy` (`typeprint/helpers.go:68`), `ModuleWorthy` (`:92`), `typeSuffixNeedsParens` (`:100`),
`IsNonDataMember`'s three-kind test (`shape.go:167-170`, yes / no, the rest of its body is not per kind),
`tupleSpellable` (`composites.go:174`, no kind switch), `wireNativeClassText`'s `SubKind` switch
(`tf/json_wire_type.go:203`), `wireTupleMemberText`'s slot-role switch (`:454`). `IsNonDataArm` (`shape.go:182`)
reads `reflection.ValueNonData` (part 1's visitor, public entry unchanged).

## Context

- Owner choices for the umbrella: parts built one at a time by child sessions; part 6 planned now, built once the
  type naming rework has merged ("Plan now, build later"). The half of the old combined printer part that does not
  wait on the rework (convert builders, schemadoc, jsonsize, drizzle, the eager tuple slot walk) was split off as
  part 4 (owner: "Split now").
- Owner decision, umbrella "Owner decisions": "Bare printing is an option field, not its own printer." Asked as:
  the visitor rule says a variant is an option read inside a case, the naming rework says bare should become its
  own printer, which wins? Answer: option field. The umbrella rule: "A variant of the same output (strict, bare,
  fixed tuples) is an option field read inside a `case`."
- Other owner decisions this part applies: kinds with the same answer share one `case` line; a front-door
  pre-answer may run before the switch; check walks that do not fit `reflection.CheckWalk` keep their own guard
  (moving them is the own-guard check walks guidelines todo, not this umbrella).
- The umbrella: the front door for printers is `typeprint.Print`, "its hooks stay, the 35-method `Generator`
  becomes one switch method per printer"; "Done when: ... the `Generator` interface ... gone".
- Root `AGENTS.md`: "A removed thing leaves NO trace": no comment, doc or spec line may name `typeprint.Generator`
  once it is gone (`docs/done/` excluded).

### Decisions taken in this plan (each with its reason)

- **`Printer`, not `Generator`.** The hooks stay, so an interface remains: `typeprint.Printer` = `Reference`,
  `BackEdge`, `Format`, `Meta`, `PrintVisitor(w *Walk, n *reflection.RunType) (string, error)`. Field
  `Walk.Gen` → `Walk.Printer`. `PrintVisitor` ends in `Visitor`, so "the print visitor" finds all five.
- **The `...Gen` printer types become `...Printer`** (owner decision: "Part 6 renames the five `...Gen` printer
  types to `...Printer` in one rename-only commit"). It runs after the fold and the record-alias walk (step 6),
  when the folded files hold few references. `declGen` becomes `declTypePrinter`: it prints the type text inside
  api-types declarations, and `declPrinter` would sit one letter case away from the exported `DeclPrinter`
  (`convert/printdecl.go`). The helpers, files and tests named after "generator" follow in the same commit (list
  in step 6).
- **`dispatch` keeps its range guard.** It is the front door's answer for an unresolved ref, like `Print`'s nil
  check, so no `PrintVisitor` lists `KindRef` (part 2's rule: a visitor behind a front door lists no `KindRef`).
  A kind past `NumKinds` keeps refusing there too: zero behavior change.
- **The five refused kinds move into each printer** as one shared `case` returning `typeprint.Unsupported(n)`, with
  today's comment ("the serializer collapses these before a printer sees them"). Where a printer already refuses
  other kinds with the same answer (`Method`, `MethodSignature`, `CallSignature`, `Parameter` in the wire
  printers), they share that one case, both comments kept.
- **Trivial kinds inline, the rest named.** A kind method that returns a constant or makes one call becomes that
  line in its `case`; a body of several statements becomes a named method `print<Kind>`; kinds with the same
  answer share a case. `shape` and the four hooks stay methods.
- **`ctx.bare` stays where it is**: read in the `Format` / `Meta` hooks and `collectionSpelling`, never a second
  printer (owner decision). No `case` reads it today, and none needs to.
- **Test fakes become a visitor too.** `namingGen` (`typeprint_test.go:236-327`) answers each kind with its name:
  its `PrintVisitor` is one switch over all 36 kinds, so it follows the rule like the real printers. `memberGen`
  (`:329-344`) goes: `namingGen` gets an option field `onProperty func(*Walk, *RunType) (string, error)` read in
  its `KindProperty` case (the option-field pattern), so `PrintMember`'s tests pass a recorder instead of a second
  fake.
- **`recordAliasWouldCycle` keeps its own guard.** On `reflection.CheckWalk[bool]` it would be `Known` = the root
  check, `KeepSeen` true, `OnNil` / `OnReentry` false, except that `CheckWalk` never guards an ID-less node while
  today's walk marks `seen[""]` and answers `false` for every later ID-less node. Changing that is a behavior
  question, not a move, so it keeps its guard (owner decision for check walks that do not fit) and joins the
  own-guard check walks guidelines todo's list (Docs).
- **Closures become methods**: the contract test that follows labels function declarations, so the record-alias
  walk becomes a small state struct with a front-door method and a visitor method.
- **Rejected:** a bare printer of its own (owner decision); keeping the compile-time length pin (no table is
  left; the two printer row tests catch a new kind instead, see Tests); a `default` in any `PrintVisitor`.

No question left open for the owner.

## Plan

### 0. Before building

Preconditions: parts 1 to 5b of this umbrella have merged, and the type naming rework has merged (its spec in
`docs/done/`). Refresh this plan first; it may be stale in these places:

- **The type naming rework** (expected to touch):
  - `typeprint/helpers.go`: `ModuleRef` (`:84`), `DeclRef` (`:13`), `DeclRefKeys` (`:36`), the module key helpers
    (`:50-65`); tests `TestDeclRefs_RoundTrip` (`typeprint_test.go:130`) and
    `TestModuleRef_NestedModuleWorthyNodesOnly` (`:346`).
  - The `Reference` hooks of `dataOnlyGen` (`dataonlygen.go:162`), `CloneWireTypeGen` (`json_wire_type.go:50`) and
    `CompactWireTypeGen` (`json_compact_wire_type.go:37`), and the wire `Text` methods (`:39`, `:27`).
  - "Each generator records its children as it prints them": a new hook or a recorder on `Walk` joins `Printer`'s
    hooks, so "four hooks" becomes the real count. Hooks stay hooks; nothing per kind moves into them.
  - A wire option to print children with value names (for the `W_ = T_` equality): an option field read in the
    `Reference` hook, never a new printer.
  - **Bare.** The rework keeps bare printing one option field, set from one place (owner decision, in its spec
    too). Follow the name it landed under (`ctx.bare` today) in every step below.
  - `convert/printdecl.go` (`NewTypeModulePrinter` `:444`, `TypeModuleText`, the `bare` field `:77`),
    `compiler/resolver/typemodules.go:73-80` (the printers' constructors) and
    `convert/print_coverage_test.go:286-287` (`NewTypeModulePrinter(..., bare)`).
  - Its review-time proof test (placeholder path kept in a test only) must be gone; if it is not, ask.
  - Every `file:line` in `typeprint/`, `convert/*gen.go`, `convert/print.go`, `tf/json_*wire_type*.go`.
- **Part 1** rewrote the visitor rule in `ts-go-runtypes/AGENTS.md` and removed its `typeprint.Generator` line:
  read it, follow it where this plan differs.
- **Part 2** added `reflection.CheckWalk` and renamed the check walks and classifiers the wire printers call
  (`wireShapeOf` and friends keep their names as classifiers): follow its names.
- **Parts 3a-3c** reworked `EmitContext` / `Walker` and moved emitter type tests to family options. The wire
  printers build an `EmitContext` themselves (`json_wire_type.go:32-35`) and read `emit.FixedTuples()`
  (`:445`): adjust the construction and that read to part 3's shape, no other change.
- **Part 4** moved `convert/print.go` (eager tuple slot walk), `printbuilder.go` (`builderExpr` shares
  `ctx.walk`) and drizzle: re-read `outputGen` (`print.go:663`) and `startWalk` (`:57`).
- **New printers**: `grep -rn "typeprint.Generator" ts-go-runtypes/pkg`; each one found gets the same treatment.

Each step below is its own commit, builds, and keeps `go -C ts-go-runtypes test ./pkg/... ./cmd/...` green. Keep the
comment that explains a kind's answer on that kind's `case`.

### 1. Rename only (`refactor(typeprint): Generator is Printer`)

`typeprint.Generator` → `typeprint.Printer` everywhere it is an identifier (interface, `arm`, `arms` entries,
`refuseKind`), field `Walk.Gen` → `Walk.Printer`, `NewWalk`'s `gen Generator` → `printer Printer`; the five
`var _` asserts, `outputGen`'s embed (`convert/print.go:665`), `convert/generators_test.go:12`,
`typeprint_test.go:99`. No other change.

### 2. Each printer gets a `PrintVisitor` (kind methods still in place)

Add to each of the five printers and to `namingGen` one method: one `switch n.Kind` over all 36 kinds, each case
calling the existing kind method, the five `refuseKind` kinds in one case, `panic("unreachable")` after. Not in the
interface yet.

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

### 3. `typeprint`: the hooks plus `PrintVisitor` (`refactor(typeprint): each printer is one PrintVisitor`)

In `typeprint/typeprint.go`:

- `Printer` = `Reference`, `BackEdge`, `Format`, `Meta` (comments kept) plus `PrintVisitor`, commented "spells n's
  kind: one switch over every kind". The 31 kind methods leave the interface.
- Delete `arm`, `arms`, the length pins and `refuseKind` (`:56-107`).
- `dispatch` keeps its range guard and calls the visitor:

  ```go
  // dispatch hands n to the printer's visitor; an unresolved ref has no kind to print.
  func dispatch(w *Walk, n *reflection.RunType) (string, error) {
  	if n.Kind < 0 || n.Kind >= reflection.NumKinds {
  		return "", Unsupported(n)
  	}
  	return w.Printer.PrintVisitor(w, n)
  }
  ```

- Package comment (`:1-2`): each output form is one `Printer` whose `PrintVisitor` is one switch over every kind;
  `Print` is the front door they share.
- Test fakes and the moved rows, same commit (see Tests).

### 4. Fold each printer's kind methods into its switch (one commit per printer)

Inline trivial cases, name the rest, share same-answer cases, delete the kind methods. Check each answer against the
deleted method before deleting it.

- `sourceTypeGen` (`convert/sourcegen.go`): `printClass` (`:87-92`: `nativeClassText`, else `classSpelling`).
  `Enum` (`:74-77`) → `return withErr(g.ctx.enumSpelling(n))`. Shared: `Property` + `PropertySignature`,
  `Method` + `MethodSignature`.
- `declGen` (`convert/declgen.go`): `printLiteral` (`:66-72`, unique symbol), `printClass` (`:91-104`). `Enum`
  (`:78-81`) → `return withErr(g.ctx.declarations.enumRef(n))`. Same shared cases.
- `dataOnlyGen` (`convert/dataonlygen.go`): `printLiteral` (`:70-75`, a symbol widens to `symbol`), `printClass`
  (`:93-101`). Shared: `Property` + `PropertySignature`; `Method`, `MethodSignature`, `CallSignature` and the
  five refused kinds → `typeprint.Unsupported(n)` in one case. `Format` / `Meta` keep their `g.ctx.bare` reads.
- `CloneWireTypeGen` (`tf/json_wire_type.go`): `printClass` (`:194-199`), `printUnion` (`:241-250`). Shared:
  `Symbol`, `Regexp`, `Promise`, `Function` → `return nonDataWire, nil` (delete the `nonData` method `:476`);
  `Void`, `Null`, `Undefined` → `"null"`; `String`, `BigInt` → `"string"` (keep "a bigint travels as its digits"
  as the case comment); `Method`, `MethodSignature`, `CallSignature`, `Parameter` and the five refused kinds →
  `typeprint.Unsupported(n)`; `Property` + `PropertySignature` → `wirePropertyText`.
- `CompactWireTypeGen` (`tf/json_compact_wire_type.go`): `printClass` (`:126-134`), `printObjectLiteral`
  (`:137-142`), `printUnion` (`:163-182`); `positionalText` and `mergedPositionalText` stay. Same shared cases as
  the clone printer.

Sketch of a folded printer:

```go
// PrintVisitor spells n's kind as DataOnly<T>; bare is an option the Format and Meta hooks read.
func (g *dataOnlyGen) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	switch n.Kind {
	case reflection.KindString:
		return "string", nil
	case reflection.KindLiteral:
		return g.printLiteral(n)
	case reflection.KindProperty, reflection.KindPropertySignature:
		return typeprint.DataPropertyText(w, n, n.Readonly)
	case reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature,
		reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// A data shape drops its methods, and a method printed as a type refuses.
		// The serializer collapses the others before a printer sees them.
		return "", typeprint.Unsupported(n)
	// ...every other kind
	}
	panic("unreachable")
}
```

### 5. `recordAliasWouldCycle`: `recordAliasCycleVisitor`

In `typeprint/shape.go`, `recordAliasWouldCycle` keeps its name and signature (caller `:195`).

- Commit A (`refactor(typeprint): the record alias walk is a method`): lift the closure, body unchanged:

  ```go
  // recordCycleWalk asks whether a Record value reaches the printed root through eager positions.
  type recordCycleWalk struct {
  	w       *Walk
  	shapeOf ShapeFunc
  	// seen keeps its own guard: it marks an ID-less node under "", which CheckWalk never guards.
  	seen map[string]bool
  }

  // visit is the front door: deref, nil, the root, then a node seen before.
  func (walk *recordCycleWalk) visit(node *reflection.RunType) bool
  ```

  `visit` holds today's `:213-223` and the if-chain (`:224-242`) as is.
- Commit B (`refactor(typeprint): the record alias walk is one switch`): `visit` ends with
  `return walk.recordAliasCycleVisitor(node)`, one `switch node.Kind`: `KindUnion` → each arm through
  `walk.visit` (today's `:224-230`), `KindObjectLiteral` → the shape and the lone plain index value through
  `walk.visit` (`:235-241`, comment kept), every other kind and `KindRef` (reached with a nil `Resolve`) in one
  case → `false`; `panic("unreachable")` after.

### 6. Rename the printer types (`refactor: the ...Gen printers are ...Printer`)

One rename-only commit, nothing else changed (`git mv` for the files):

- `sourceTypeGen`, `newSourceTypeGen` → `sourceTypePrinter`, `newSourceTypePrinter`.
- `declGen`, `newDeclGen` → `declTypePrinter`, `newDeclTypePrinter`.
- `dataOnlyGen`, `newDataOnlyGen` → `dataOnlyPrinter`, `newDataOnlyPrinter`.
- `CloneWireTypeGen`, `NewCloneWireTypeGen` → `CloneWireTypePrinter`, `NewCloneWireTypePrinter`.
- `CompactWireTypeGen`, `NewCompactWireTypeGen` → `CompactWireTypePrinter`, `NewCompactWireTypePrinter`.
- `outputGen` → `outputPrinter`, the func type `newGen` → `newPrinterFunc`, the field `printContext.gen`
  (`convert/print.go:38`) → `printer`, the field `DeclPrinter.gen` (`convert/printdecl.go:76`) → `newPrinter`.
- Files: `convert/sourcegen.go` → `sourceprinter.go`, `declgen.go` → `decltypeprinter.go`, `dataonlygen.go` →
  `dataonlyprinter.go`, `generators.go` → `printers.go`, `generators_test.go` → `printers_test.go`.
- Tests: `TestGenerators_EmbedNothing` → `TestPrinters_EmbedNothing`; `TestWireTypeGens_*` →
  `TestWireTypePrinters_*`; `TestCloneWireTypeGen_*` → `TestCloneWireTypePrinter_*`; `TestCompactWireTypeGen_*`
  → `TestCompactWireTypePrinter_*`; the test fake `namingGen` → `namingPrinter`.

Callers: `compiler/resolver/typemodules.go:76-78`, `convert/printdecl.go:446`, `convert/print.go:494`, the tests.
`grep -rnE "TypeGens?\b|TypeGen_|declGen|dataOnlyGen|outputGen|newGen|namingGen|TestGenerators" ts-go-runtypes/pkg`
finds none left afterwards (mock and format generators are unrelated).

### 7. Comments (`docs(typeprint): printer, not generator, in comments`)

Every comment that names the interface as "generator" says "printer": `typeprint/typeprint.go:123,136,173,204`,
`typeprint/composites.go:100`, `convert/print.go:37,663`, `convert/printdecl.go:75`, `convert/printers.go:11`,
`convert/printtype.go:84`, `convert/export_test.go:5`, `convert/printers_test.go:10`,
`typeprint_test.go:235`, `tf/json_wire_type_test.go:355`. Find them all with `grep -rni generator` over
`ts-go-runtypes/pkg/typeprint`, `ts-go-runtypes/pkg/convert` and
`ts-go-runtypes/pkg/cachegen/typefunctions/json_*wire_type*`; leave the ones that mean something else ("the
api-types generator" output, mock / format generators).

### 8. One-node helpers list every kind (`refactor(typeprint): one-node helpers name every kind`)

- `templateSpanText`: the `switch kind` lists every kind. The six named cases stay; the `Literal` case ends with an
  explicit `return "", false` (today's fall-out); every other kind and `KindRef` share one case `return "", false`;
  `panic("unreachable")` after. The `!ok` check on `SpanKind` stays before the switch (not a kind test). A raw kind
  number outside the enum (never written by the serializer) panics now, as in part 1.
- `CollectShape`'s member switch: the three method kinds and the two property kinds keep their cases;
  `IndexSignature` (taken by the branch above, comment says so), `KindRef` and every other kind share the refusing
  case with today's message; no `default`, `panic("unreachable")` after. The checks before the switch keep their
  order (the index branch, `@nonEnumerable`, the key check), so every answer is the same.

### 9. Docs commit, then the gate, then the simplify-docs and simplify-comments commits

See Docs and the gate below.

### Byte-identical gate

The umbrella's gate plus one run. Build base (`origin/main` at the branch point) and branch binaries with
`go -C ts-go-runtypes build -buildvcs=false -o <bin> ./cmd/mion`. In `packages/run-types` run each with:

1. `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`;
2. the same with `--tsconfig tsconfig.fixedTuples.json` (the wire printers read fixed tuples);
3. `<bin> compile --tsconfig tsconfig.json --target scriptc --pattern-sample-count 0 --gen-dir <dir>`: the only run
   that prints the bare `T_` modules (`Profile.BareTypeModules()`). The scriptc preset sets emit mode `ts` and fixed
   tuples; with no scriptc entry it builds no native binary (`cli/cli.go:267`). If base fails this run, say so in
   the PR and keep runs 1 and 2.

`diff -r` of each pair is empty. That covers the `T_`, `W_` and `C_` printers. `mion convert` and the api-types
declarations are not in a gen dir: their gate is the Go suite (goldens included) and the devtools convert /
api-types suites in `pnpm test`, all unchanged.

## Tests

No new row tests (umbrella). Rows move, none is dropped. Test and fake names below are today's; step 6 renames
them (`namingGen` → `namingPrinter`, `TestWireTypeGens_*` → `TestWireTypePrinters_*`, ...).

- One-node helpers (step 8): `TestTemplateLiteralText` (`typeprint_test.go:165`), `TestCollectShape_DropsStatics`
  (`:222`) and the convert printer tests stay green unchanged.

- `typeprint/typeprint_test.go`:
  - `TestDispatch_EveryKindReachesItsNamedMethod` (`:48`) pins the `arms` order, which is gone. Rewrite as
    `TestDispatch_EveryKindReachesPrintVisitor`: each kind `0..NumKinds-1` reaches `namingGen.PrintVisitor` and
    prints its name; `KindRef` and `NumKinds` answer a `*Refusal` (the range guard). Keep `kindNames` (`:17`) and
    its count check.
  - `refusedKinds` (`:42`) goes: the refusal moved into each printer. Its rows move to the two printer row tests
    below: `Intersection`, `EnumMember`, `Rest` already have rows there; `TypeParameter`, `Infer` are added.
  - `namingGen` (`:236`): hooks unchanged, one `PrintVisitor` switch over all 36 kinds returning the kind's name
    (`"Never"`, ...), plus the `onProperty` option read in its `KindProperty` case. Comment: "answers every kind
    with its name, so a test sees which case `dispatch` reached".
  - `memberGen` (`:329-344`) goes. `TestPrintMember_NamesContainerAndIndex` (`:93`) and `TestPrint_TypeIsNoMember`
    (`:114`) build `namingGen{onProperty: ...}` with today's recorder body; expected strings unchanged.
  - Every other test keeps its expected strings.
- `convert/print_coverage_test.go` `TestPrinters_PrintOrRefuseEachKind` (`:269`) and `tf/json_wire_type_test.go`
  `TestWireTypeGens_PrintsOrRefusesEachKind` (`:243`): both loop kinds to 255 and skip `FamilyUnknown`, which
  skips `TypeParameter` and `Infer`. Loop `kind < reflection.NumKinds` with no skip, and add the two moved rows:
  refused in `printerKinds` (reason: "the serializer resolves a type parameter / an `infer` before a printer sees
  it") and `same(refused, nil)` in the wire rows. With the compile-time pin gone, these two are what catch a new
  kind: no row → the test fails; a row reaching a printer with no `case` → the panic fails it.
- `convert/generators_test.go` `TestGenerators_EmbedNothing` (`:11`): the slice type becomes `typeprint.Printer`;
  the check stays (an embedded printer would answer kinds through its `PrintVisitor`).
  `tf/json_wire_type_test.go` `TestWireTypeGens_EmbedsNothing` (`:356`) is unchanged.
- Break one case on purpose in a convert printer (drop `KindTemplateLiteral` from `dataOnlyGen`) and in a wire
  printer, watch the row test fail, restore. Break `recordAliasCycleVisitor`'s `KindUnion` case (return `false`),
  watch `TestChain_RecursiveIndexPrintsTheLiteralSpelling` (`convert/circular_test.go:300`, the `Mixed` row) fail,
  restore.
- Must stay green unchanged: `TestCloneWireTypeGen_EveryKind` (`tf/json_wire_type_test.go:46`) and the rest of that
  file, `tf/json_compact_wire_type_test.go`, `convert` `TestPrintersCoverRunType` (`print_coverage_test.go:137`),
  `circular_test.go`, `roundtrip_test.go`, `printdecl*_test.go`, `convert_test.go`, `fuzz_atoms_test.go`, every
  umbrella row test.
- Full gate: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, the byte-identical gate, `pnpm run lint`, then
  `pnpm test` on a bootstrapped host (the devtools convert and api-types suites run the `mion` binary).

## Docs

No website page, no CHANGELOG entry (internal refactor, no output change).

- Agent docs: after part 1 none names `typeprint.Generator`. Confirm with
  `rg -n "typeprint.Generator|one method per kind" -g '*.md' AGENTS.md ts-go-runtypes .agents packages/*/AGENTS.md`;
  any hit says `typeprint.Printer` (hooks plus one `PrintVisitor` switch) or goes.
- Todos (`docs/done/` excluded): `rg -n "typeprint.Generator" docs/todos`. At planning time: the scriptc typed
  generated code feature umbrella (lines 59-60: "one printer per output, one method per kind
  (`typeprint.Generator`, ...)" → "one `typeprint.Printer` per output, its `PrintVisitor` one switch over every
  kind"; line 63 names `TestWireTypeGens_PrintsOrRefusesEachKind`) and the generated-code node tree feature
  umbrella (line 104). Rewrite each hit to the new names. Also `rg -n "TypeGen|WireTypeGens|sourceTypeGen|declGen|
  dataOnlyGen" docs/todos AGENTS.md ts-go-runtypes/AGENTS.md`: `ts-go-runtypes/AGENTS.md` "Copy one" names
  `TestWireTypeGens_PrintsOrRefusesEachKind` → `TestWireTypePrinters_PrintsOrRefusesEachKind`.
- The visitor contract test feature: add `recordAliasCycleVisitor` to its "No row test today" list, and note that
  each printer's `PrintVisitor` (test fake `namingPrinter` included) needs a label naming its row test.
- The own-guard check walks guidelines todo: add `recordAliasCycleVisitor` (`typeprint/shape.go`, seen set marks
  ID-less nodes under `""`) to the walks it assesses.

These may go stale once this part merges: the visitor rule in `ts-go-runtypes/AGENTS.md` (its front-door line
naming `typeprint.Print`, its "copy one" tests) and the umbrella's "Done when" line on the `Generator` interface.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: a pure refactor with no new behavior; the byte-identical gate is the oracle (`convert/fuzz_atoms_test.go`
keeps running in the Go suite).

## Out of scope

- `convert` builders (`builderExpr`), `schemadoc`, `jsonsize`, the drizzle walks and the eager tuple slot walk
  (`selfLandsInEagerTupleSlot`, `convert/print.go`): part 4.
- The rule docs and the `reflection` tables (`ValueNonData`, which `IsNonDataArm` reads): part 1. `CheckWalk`, the
  check walks and the classifiers the wire printers call (`wireShapeOf`, ...): part 2. Code families,
  `EmitContext` / `Walker`, emitter options, typed-wire walks: parts 3a-3c. TS walks: parts 5a, 5b.
- Placeholders, `DeclRef`, `addTypeModules`, how a printer records its children, and the bare spelling itself: the
  type naming rework. This part moves its result, it changes none of it.
- Moving `recordAliasCycleVisitor` onto `CheckWalk`: the own-guard check walks guidelines todo (owner decision).
- `//mion:visitor` labels, the contract test, new row tests: the visitor contract test feature.
- The switches listed in Problem under "Switches that stay as they are": they stay.

## Done when

- `typeprint` has no `Generator`, `arm`, `arms`, length pins or `refuseKind`; `Printer` is the hooks plus
  `PrintVisitor`; `dispatch` keeps its range guard; `Walk.Printer` replaces `Walk.Gen`.
- Each of the five printers has one `PrintVisitor`: one `switch` naming all 36 kinds, same-answer kinds on one
  `case` line, no `default`, `panic("unreachable")` after it, no kind methods left; bare stays an option field.
- `recordAliasCycleVisitor` is one `switch` over every kind plus `KindRef`, behind its own front door method; no
  closure walk left in `typeprint`.
- `TestPrinters_PrintOrRefuseEachKind` and `TestWireTypeGens_PrintsOrRefusesEachKind` loop every kind below
  `NumKinds` with `TypeParameter` and `Infer` rows; every other row listed in Tests still runs; each break on
  purpose was seen failing once.
- The byte-identical gate is empty for all three runs; `go -C ts-go-runtypes test ./pkg/... ./cmd/...`,
  `pnpm run lint` and `pnpm test` (bootstrapped host) are green.
- `templateSpanText` and `CollectShape`'s member switch list every kind plus `KindRef`, no `default`, a panic
  after; same answers.
- The five printers are `sourceTypePrinter`, `declTypePrinter`, `dataOnlyPrinter`, `CloneWireTypePrinter`,
  `CompactWireTypePrinter`, renamed in one rename-only commit; no `...Gen` printer, helper, file or test name left.
- No agent doc, comment or todo names `typeprint.Generator` or a renamed printer or test.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
