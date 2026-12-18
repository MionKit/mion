---
type: chore
spec: full-plan
size: complex
status: ready
created: 2026-12-17
---

# Visitor (giant switch), part 4: convert builders, schemadoc, jsonsize, drizzle walks, eager tuple slot walk

Part 4 of the `feature-visitor-one-pattern` umbrella (`feature.md` in this folder: read it first, the pattern, the
"Every part" rules and the owner decisions live there).

## Size

`complex`: one Go PR across three areas (`convert`, `schemadoc`, `cachegen/jsonsize`), six walks moved onto the
visitor shape, three one-node helpers listing every kind, one new helper type (`drizzleGraph`), and one bug fix
(a recursive literal in a drizzle table type runs the process out of memory) that adds a refusal. Generated output
stays byte-identical.

## Problem

A walk visits a `RunType` graph and answers per kind. The rule is the visitor (giant switch): one function named
`...Visitor`, one `switch` naming every kind, no `default`, `panic("unreachable")` after it, entered through a front
door that resolves refs and guards cycles. Six walks here have another shape:

1. `builderExpr` (convert, builders target): a switch with a fall-through.
2. `docRenderer.exprCore` (schemadoc): a switch with a fall-through.
3. `walker.walkKind` (jsonsize): a switch with a `default`.
4. `literalText` (drizzle, type form → builders): a closure, a switch with a fall-through, no cycle guard.
5. `entryValueText` (drizzle table extras): a closure, an if-chain, no cycle guard.
6. `selfLandsInEagerTupleSlot` (convert): a closure walk, an if-chain, and a helper (`unionArms`) that re-tests the
   kind before the walk's own test (a second dispatch).

Walks 4 and 5 crash on a recursive literal type (verified, see Context): a real bug, fixed here.

Three one-node helpers in `schemadoc` (they look at one node, never visit children) answer, through a fallback,
for kinds they never name: `KindLabel`, `TemplateSpanSchemaText` and the object member switch in `objectText`.
Owner rule (umbrella "Owner decisions"): such a helper lists every kind, keeps its name; a plain few-kinds yes/no
stays.

Preconditions: parts 1 to 3c have merged (umbrella order). Part 1 is the only real dependency: it writes the rule
in `ts-go-runtypes/AGENTS.md` that this part follows. Parts 2 to 3c touch none of this part's files.

## Context

### Where things are

Paths relative to `ts-go-runtypes/pkg/`. Line numbers verified at HEAD `ab2f061` (nothing under `pkg/` changed
since `481433e`). Re-read each before editing. Kinds: `reflection/runtype.go:15-51` (36 kinds, `KindNever` ..
`KindCallSignature`); `KindRef` (-1) is the ref sentinel.

1. **`builderExpr`** `convert/printbuilder.go:15`. Front door: `ctx.walk.Deref` (`:16`), nil → refuse (`:17-19`),
   `declRef` for `TargetBuilders` (`:20-22`), `ctx.walk.Enter` on the path it shares with the type printer
   (`:23-27`), `TypeMeta` → `builderEscape` (`:28-31`). Then the `rt` / `tf` closures (`:32-39`), the leaf format
   step (`:40-72`, per format annotation, not per kind), the `switch` (`:73`) naming 23 kinds. The other 13 fall
   through to `return "", unsupportedDiag(node, ctx.decl)` (`:339`): `Property`, `Method`, `Parameter`,
   `TypeParameter`, `Intersection`, `TupleMember`, `EnumMember`, `Rest`, `IndexSignature`, `PropertySignature`,
   `MethodSignature`, `Infer`, `CallSignature`. `Walk.Deref` (`typeprint/typeprint.go:142`) leaves a `KindRef`
   untouched when `Resolve` is nil, so a `KindRef` can reach the switch and gets the same fall-through. Callers:
   `convert/print.go:239`, `convert/callsites.go:307`; recursive calls inside the switch.
2. **`exprCore`** `schemadoc/render.go:211`. Front door is `expr` (`:172`: `resolve`, nil → degrade, `{$ref: '#'}`
   / `$defs` on a cycle, `TypeMeta` → `metaText` `:195`, which calls `exprCore` on a meta-less copy). `exprCore`
   runs the leaf format step (`:212-233`), then the `switch` (`:234`) over 26 kinds. The other 10 reach
   `r.degrade("%s has no document spelling; rendered as {}", KindLabel(node.Kind))` (`:300`): `Property`,
   `Parameter`, `TypeParameter`, `Intersection`, `TupleMember`, `EnumMember`, `Rest`, `IndexSignature`,
   `PropertySignature`, `Infer`. `resolve` (`:154`) leaves a `KindRef` untouched when `deref` is nil: same
   fall-through. Callers: `tf/json_schema_doc.go:36` (the jsonSchema family, a root-only named exception of part
   3a, unchanged here) and `convert/schemadocprobe.go:42`.
3. **`walkKind`** `cachegen/jsonsize/jsonsize.go:138`. Front door `walk` (`:112`: deref, `depthCap`, memo,
   in-flight cycle check) is its only caller (`:131`). `default` (`:175`) answers `TypeParameter`, `Rest`,
   `IndexSignature`, `Infer`, `CallSignature` with `unbounded(path, "kind <n> has no JSON size rule")`. `deref`
   (`:95`) always replaces a `KindRef` (nil when missing), so no `KindRef` reaches the switch. `MaxBytes` (`:72`)
   answers a root `undefined` / `void` before the walk (`:75`): a root-only encoder envelope (`[null]`), not a
   per-node dispatch; it stays. The `MaxBytes` comment (`:70`) says "a kind with no arm is never claimed bounded".
   Only a bounded result reaches generated output (`cachegen/runtype/entries.go:401`, root slot 21, on by default).
4. **`literalText`** closure inside `specFromGraph` (`convert/drizzle.go:1035`), next to the `deref` (`:1037`),
   `properties` (`:1045`) and `member` (`:1058`) closures and `sqlSpelling` (`:1036`). Body (`:1067`): deref, nil →
   refuse, the `Sql<'text'>` carrier probe (`:1072-1083`, a member probe on any node, not a kind test), then a
   `switch` (`:1084`) over `Literal`, `Undefined`, `Tuple`, `ObjectLiteral`. The other 32 kinds reach
   `drizzleRefuse(decl, "%s: not a literal type (kind %d)", where, node.Kind)` (`:1122`). `deref` always replaces a
   `KindRef`. Called from the column props (`:1174`, `:1203`, `:1222`) and from `entryValueText`.
5. **`entryValueText`** closure (`:1237`), the table-extras walk: deref, nil → refuse, then an if-chain:
   `ObjectLiteral` (`:1242-1279`: Sql carrier → `literalText`, `{col}` → `t.<key>`, `{table, col}` →
   `tableRef(...)`, else members), `Tuple` (`:1281-1294`), every other kind → `literalText(node, where)` (`:1296`).
   Called from `:1325`, `:1346`.
6. **`selfLandsInEagerTupleSlot`** `convert/print.go:542`: a closure `walk(node, crossedTuple)`: deref, root check
   (`node.ID == RootID && crossedTuple` → true), a seen set keyed by ID plus `"!"` when `crossedTuple`, then
   `ctx.unionArms` (`:508`, returns unless the node is a `Union`: the second dispatch), then
   `if found || node.Kind != KindTuple { return found }` (`:568`), then the tuple's slots
   (`typeprint.TupleMembers`) with `crossedTuple` true. Every kind but `Union` / `Tuple` answers false; a `KindRef`
   left by a nil `Resolve` answers false too. `unionArms` has no other caller. Callers: `eagerTupleCycleDiag`
   (`:521`), reached from `print.go:253` and `callsites.go:312`. Pinned by `convert/circular_test.go`
   (`TestCircular_TupleSlotCycleConvertsLazyPair` `:244`, `TestCircular_TupleSlotBehindDeferredContainerConverts`
   `:279`, `TestChain_EscapeOnCycleConvertsLazyPair` `:323`).

### One-node helpers whose fallback answers for unnamed kinds

- **`KindLabel`** `schemadoc/leaf.go:280`: a map built per call naming 24 kinds plus `KindRef`; any other kind gets
  `fmt.Sprintf("kind %d", kind)`: `Property`, `Method`, `Parameter`, `TypeParameter`, `TupleMember`, `EnumMember`,
  `Rest`, `IndexSignature`, `PropertySignature`, `MethodSignature`, `Infer`, `CallSignature` (12). Callers:
  `schemadoc/render.go:267,300,516`, `typeprint/typeprint.go:120` (`Unsupported`, also reached by typeprint's
  dispatch range guard with an int outside the enum), `typeprint/shape.go:85`.
- **`TemplateSpanSchemaText`** `schemadoc/keywords.go:296` (switch `:301`): `String`, `Number`, `BigInt`, `Literal`
  (an inner switch on the literal's Go type that falls out for any other value); every other kind falls to
  `return "", false` (`:322`), which makes the caller (`render.go:854`) warn and keep the pattern only.
- **The member switch in `objectText`** `schemadoc/render.go:511`: `CallSignature`, `MethodSignature`, `Method` →
  skip silently (not data); `PropertySignature`, `Property` → spelled below the switch; `default` → warn "object
  member %q (%s) has no document spelling and was dropped" and skip. `IndexSignature` is handled before it
  (`:502`) and never reaches it; a `KindRef` left by a nil `deref` does.

### The drizzle crash (verified at planning)

A type-form drizzle table converted `--to builders` whose column option or table entry holds a recursive type
never stops. Probed through real sources (`setupDrizzleConvert`, pg), `convert.Options{Target: TargetBuilders}`:

```ts
type R = readonly [1, R];
type O = {a: O};
export type UsersTable = DZ.PgTable<'users', {id: DZ.Integer<{primaryKey: true; default: [R]}>}, [], {}>;
// also: default: [O]; extras [DZ.TableEntry<'check', ['chk', R]>]; extras [DZ.TableEntry<'check', ['chk', O]>]
export const users = DZ.tableFromType<UsersTable>();
```

All four shapes recurse without end (stack: `specFromGraph.func4` = `literalText`, `func5` = `entryValueText`). The
`where` string grows each level, so the process runs out of memory (killed by the kernel after ~8 s, 16 GB host)
before the stack limit. Run the failing test under a memory cap: `go test -c` the package, then run the binary in a
subshell with `ulimit -v 8000000`.

### Decisions (each with its reason)

- **Own front doors.** None of these walks moves onto `typeprint.Print` or part 2's `reflection.CheckWalk`: their
  cycle answers differ (escape diagnostic, `$ref`, unbounded, refusal, false under a flag-keyed seen set).
  `builderExpr` shares `ctx.walk`'s path with the type printer (`builderEscape` prints through it). The eager tuple
  walk's seen key carries `crossedTuple` and it pre-answers at the root, so `CheckWalk` (ID key) does not fit. Owner
  decision (umbrella): check walks that do not fit `CheckWalk` keep their own guard; moving them is its own
  guidelines todo.
- **The leaf format step stays in front of the switch** (`builderExpr`, `exprCore`): it reads the format
  annotation of any kind, not the kind. Same for the drizzle Sql carrier probe: it reads members of any node.
  Moving the probe into the `ObjectLiteral` case would change the answer for any other kind carrying that member, so
  it is not a pure move. (The TS twin probes only objects; no reachable difference, since `Sql` is an interface.)
- **The jsonsize root envelope stays** (`MaxBytes` `:75`): a different output at the root only.
- **One-node helpers stay plain yes/no where they are**: `render.go:463` (is this union arm a plain literal?),
  `hasSignatureMembers`, `IsRegExpNode`, `isMergeableKind`, the jsonsize member tests (`jsonsize.go:382-385`,
  `:453`, `:509`: is it an index signature / a data property?), the drizzle spec readers' `Kind != KindLiteral`
  tests. The three helpers above give a real answer per kind (a label, a spelling, a member role), so they list
  every kind.
- **`KindLabel` keeps a line after its switch** for an int outside the enum (`fmt.Sprintf("kind %d", kind)`), not a
  panic: typeprint's dispatch range guard refuses such an int with `Unsupported`, which calls `KindLabel`; a panic
  would turn that refusal into a crash. Every real kind and `KindRef` is listed.
- **The member switch becomes a named helper** (`objectMemberRole`), because a switch inside a loop whose
  `Property` case falls through to the code below cannot end in a panic.
- **Closures become methods**: the visitor contract test that follows this feature labels function declarations.
  Drizzle: a small `drizzleGraph` type holds what the closures captured. Eager tuple: a small `eagerTupleWalk` type
  holds the seen set, so no map is threaded through signatures (as part 2 does for check walks).
- **Names**: `builderVisitor`, `docVisitor`, `jsonSizeVisitor`, `literalValueVisitor`, `entryValueVisitor`,
  `eagerTupleSlotVisitor`. `literalValueVisitor` matches the TS twin's name in part 5a (`fromType.ts`
  `literalValueOf` → `literalValueVisitor`), so one search finds both. Front doors keep their names
  (`builderExpr`, `expr` / `exprCore`, `walk`, `literalText`, `entryValueText`, `selfLandsInEagerTupleSlot`).
- **Formerly-defaulted kinds** (umbrella rule), each listed with exactly the old answer, same-answer kinds on one
  `case` line (owner decision). `KindRef` is listed where the front door can hand one over (builders, schemadoc,
  eager tuple: a nil `Resolve` leaves it), as part 1 does; not where `deref` always replaces it (jsonsize, drizzle).
  An int outside the enum, never produced by the resolver, now panics instead.
- **The drizzle guard is path-scoped** (like the #818 fix): a node already on the current path refuses; a
  non-recursive alias used twice as siblings (`[P, P]`) still prints. One `onPath` set on `drizzleGraph`, shared by
  both drizzle walks. When the entry walk hands a node to the literal walk (`ObjectLiteral` Sql carrier, every other
  kind), it calls the literal walk past its guard (`literalNode`), because that node is already on the path.
- **The fix is related work** (root `AGENTS.md`: fixed in the same PR, own commit, own test). Commit type `fix`,
  so git-cliff lists it in `CHANGELOG.md`.

No owner conversation behind this part beyond the umbrella's direction and its "Owner decisions" (the split of the
old part 4 into this part and part 6 included).

### Todo check (against `origin/main` `87e0ce1`, plan approved 2026-12-18)

- No commit touched `convert/`, `schemadoc/`, `cachegen/jsonsize/`, `typeprint/` or the drizzle pages since this
  todo; every cited line still matches.
- Part 1 handed "convert builders (`DeclPrinter`, `expandClassDecl`)" here. Neither walks kinds itself:
  `expandClassDecl` → `classBody` prints through typeprint's declaration printer (part 6), and `printdecl.go`'s
  switches are over `DeclKind`. Nothing added.
- `TemplateSpanSchemaText`'s kind is read off the template-literal JSON payload (`SpanKind`), not a `RunType`. A
  panic after its switch would crash on a bad payload number, so it keeps `return "", false` after the switch, like
  `KindLabel`'s out-of-enum line.
- Approval changes (orchestrator review): one drizzle walk, not two (the entry walk is the literal walk plus the
  `{col}` / `{table, col}` spellings, an `entry` flag read inside the `ObjectLiteral` / `Tuple` cases), so one
  path-scoped guard in its one front door and no `literalNode`; `exprCore` is renamed `docVisitor` (format step kept
  at its top as a pre-answer) instead of extracted; the object member switch becomes
  `(*docRenderer).keepObjectMember(member) bool` (no new type); net product target ≤ +90 lines.

## Plan

Branch from `origin/main`. Each step its own commit, Conventional, builds, and keeps
`go -C ts-go-runtypes test ./pkg/convert/... ./pkg/schemadoc/... ./pkg/cachegen/jsonsize/...` green. Case bodies
move verbatim; the comment that explains a kind's answer stays on that kind's `case`.

### 1. Rename only

`refactor(jsonsize): rename walkKind to jsonSizeVisitor`: `(*walker).walkKind` → `jsonSizeVisitor`
(`jsonsize.go:131,138`). Nothing else in the commit. The other five visitors are new functions extracted from a
front door (steps 2 to 6), not renames.

### 2. Builders: `builderVisitor`

- Commit A, extract: `rt` / `tf` closures (`:32-39`) become methods `ctx.rtCall(call)` / `ctx.tfCall(call)` (same
  bodies; used by the format step and the switch). The switch (`:73-339`, fall-through `return` included) moves
  unchanged into `func (ctx *printContext) builderVisitor(node *reflection.RunType) (string, *Diagnostic)`.
  `builderExpr` keeps the front door and the format step (`:15-72`) and ends with `return ctx.builderVisitor(node)`.
  Recursive calls keep calling `builderExpr`.
- Commit B, list every kind: one case for the 13 kinds above plus `reflection.KindRef` returning
  `"", unsupportedDiag(node, ctx.decl)`; drop the fall-through `return`; `panic("unreachable")` after the switch.

### 3. schemadoc: `docVisitor`

- Commit A: the switch (`render.go:234-300`, fall-through included) moves unchanged into
  `func (r *docRenderer) docVisitor(node *reflection.RunType) string`; `exprCore` keeps the format step and ends with
  `return r.docVisitor(node)`. `expr` stays the front door; `metaText` keeps calling `exprCore`.
- Commit B: one case for the 10 kinds plus `KindRef` returning
  `r.degrade("%s has no document spelling; rendered as {}", KindLabel(node.Kind))`, the panic after.

### 4. jsonsize: no `default`

In `jsonSizeVisitor`, the `default` (`:175`) becomes `case reflection.KindTypeParameter, reflection.KindRest,
reflection.KindIndexSignature, reflection.KindInfer, reflection.KindCallSignature:` with the same
`unbounded(path, "kind "+strconv.Itoa(int(rt.Kind))+" has no JSON size rule")`, then `panic("unreachable")`. Fix the
`MaxBytes` comment (`:70`): every kind has a case; these five answer unbounded.

### 5. Drizzle: two visitors, then the cycle guard

Commit A, lift the closures unchanged (`refactor(convert): lift the drizzle graph readers out of specFromGraph`):

```go
// drizzleGraph reads one table declaration's reflected graph.
type drizzleGraph struct {
	resolve  func(id string) *reflection.RunType
	decl     *declaration
	fileInfo *drizzleFileInfo
	deps     drizzleDeps
}
```

- Methods `deref`, `properties`, `member`, `literalText(node, where)`, `entryValueText(node, where)`: the closure
  bodies at `:1037`, `:1045`, `:1058`, `:1067`, `:1237`. `sqlSpelling` reads `g.fileInfo.sqlSpelling`.
- In `specFromGraph`: `graph := &drizzleGraph{resolve: resolved.Resolve, decl: decl, fileInfo: fileInfo, deps:
  deps}`, then `deref, properties, member := graph.deref, graph.properties, graph.member`, so its body changes only
  where it calls `literalText` / `entryValueText` (`graph.literalText`, `graph.entryValueText`).

Commit B, the visitors (`refactor(convert): the drizzle literal and entry walks are visitors`):

- `literalText` keeps deref, nil → refuse, the Sql carrier probe, then `return g.literalValueVisitor(node, where)`.
- `literalValueVisitor`: the four cases as today, plus one case listing the other 32 kinds →
  `"", drizzleRefuse(g.decl, "%s: not a literal type (kind %d)", where, node.Kind)`; the panic.
- `entryValueText`: deref, nil → refuse, then `return g.entryValueVisitor(node, where)`.
- `entryValueVisitor`: `ObjectLiteral` → `g.entryObjectText(node, where)` (body `:1242-1279`), `Tuple` →
  `g.entryTupleText(node, where)` (body `:1281-1294`), the other 34 kinds in one case →
  `g.literalText(node, where)`; the panic.

Commit C, the fix (`fix(convert): refuse a recursive literal in a drizzle table type instead of running out of
memory`). Failing test first:

- `TestDrizzle_RecursiveLiteralRefuses` in `convert/drizzle_test.go`, `eachDialect`, type form →
  `convert.Options{Target: convert.TargetBuilders}`, through `convertDrizzleOne`. Rows: the four shapes in Context
  (column `default: [R]`, `default: [O]`, extras entry `['chk', R]`, `['chk', O]`), each expecting
  `expectRefusal(t, diags, output, "a recursive type has no literal spelling")` and the declaration left as
  written. One more row, a non-recursive alias used twice (`type P = readonly [1, 2]`, `default: [[P, P]]`),
  converts with no diagnostic and prints `default: [[[1, 2], [1, 2]]]` (checked at planning; the guard is
  path-scoped). Watch the recursive rows fail under the memory cap.
- Guard: `onPath map[string]bool` on `drizzleGraph` (allocated in `specFromGraph`). In both front doors, after the
  nil check: a node with an `ID` already on the path →
  `"", drizzleRefuse(g.decl, "%s: a recursive type has no literal spelling", where)`; else mark it and
  `defer delete`. `literalText` becomes deref, nil, guard, `return g.literalNode(node, where)`; `literalNode` = the
  Sql carrier probe + `g.literalValueVisitor(node, where)`. The entry walk's two hand-offs (the Sql carrier in
  `entryObjectText`, the shared case in `entryValueVisitor`) call `g.literalNode`, not `literalText` (the node is
  already on the path).
- Output for every other table is unchanged (`drizzle_test.go`, `TestFuzz_DrizzleRoundTrip` green).

### 6. Eager tuple walk: `eagerTupleSlotVisitor`

- Commit A, lift unchanged: `type eagerTupleWalk struct { ctx *printContext; seen map[string]bool }` with the
  closure body as method `visit(node, crossedTuple bool) bool` (still calling `ctx.unionArms`).
  `selfLandsInEagerTupleSlot` builds the walk and returns `walk.visit(root, false)`.
- Commit B: `visit` keeps deref, nil → false, the root check and the flag-keyed seen set, then
  `return walk.eagerTupleSlotVisitor(node, crossedTuple)`:

  ```go
  func (walk *eagerTupleWalk) eagerTupleSlotVisitor(node *reflection.RunType, crossedTuple bool) bool {
  	switch node.Kind {
  	case reflection.KindUnion:
  		// Resolution distributes over a union, so an arm never hides a self-reference.
  		for _, armRef := range node.Children {
  			if walk.visit(armRef, crossedTuple) {
  				return true
  			}
  		}
  		return false
  	case reflection.KindTuple:
  		// today's slot loop (print.go:571-584), walk.visit(slot, true)
  	case reflection.KindNever, /* ...the other 34 kinds */ reflection.KindRef:
  		return false
  	}
  	panic("unreachable")
  }
  ```

  Same answers: `unionArms` derefed each arm and skipped nil; `visit` derefs and answers false on nil. Delete
  `unionArms` (keep its comment on the `Union` case).

### 7. schemadoc one-node helpers list every kind

One commit (`refactor(schemadoc): one-node kind helpers list every kind`). Same output, warning texts included.

- `KindLabel`: the map becomes one `switch kind` (no per-call map): today's 25 labels, plus one case for the 12
  unnamed kinds → `fmt.Sprintf("kind %d", kind)`; after the switch the same `return fmt.Sprintf("kind %d", kind)`
  for an int outside the enum (Decisions).
- `TemplateSpanSchemaText`: the `Literal` case ends with an explicit `return "", false` (its inner switch falls
  out today); one case for the other 32 kinds plus `KindRef` → `"", false`; `panic("unreachable")` after.
- `objectText`: a helper next to it,

  ```go
  // objectMemberRole says how an object member reaches the document.
  func objectMemberRole(kind reflection.ReflectionKind) memberRole {
  	switch kind {
  	case reflection.KindCallSignature, reflection.KindMethodSignature, reflection.KindMethod:
  		return memberOffWire // not data: never on the wire
  	case reflection.KindPropertySignature, reflection.KindProperty:
  		return memberSpelled
  	case reflection.KindNever, /* ...the other 30 kinds, IndexSignature included */ reflection.KindRef:
  		return memberUnspelled
  	}
  	panic("unreachable")
  }
  ```

  with `type memberRole int` and the three constants. In the loop: `switch objectMemberRole(member.Kind)`:
  `memberOffWire` → `continue`; `memberUnspelled` → the same `r.warn(...)` and `continue`; `memberSpelled` → falls
  to the code below, as today.

### 8. Gates, then the passes

- Byte-identical gate (umbrella): build base and branch `mion` (`go -C ts-go-runtypes build -buildvcs=false -o
  <bin> ./cmd/mion`); in `packages/run-types` run each with
  `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`, again with
  `tsconfig.fixedTuples.json`; `diff -r` of each pair empty. This covers `jsonsize` (root slot 21) and, if the gen
  dir holds JSON schema documents (grep it for `rtFormat` or `$defs`), `schemadoc`; say in the PR which it holds.
  Convert, builders, drizzle and the eager tuple walk are not in the gen dir: their gate is the Go suite (goldens
  included) and `pnpm test` (the devtools convert suites run the `mion` binary).
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm run lint`, `pnpm run format`, then `pnpm test` on a
  bootstrapped host.
- The website sentence (Docs), the simplify-docs commit, the simplify-comments commit.

## Tests

No new row tests (umbrella: they come with the visitor contract test). The one new test is step 5's fix test,
`TestDrizzle_RecursiveLiteralRefuses` (every dialect, four recursive rows plus the repeated-sibling row).

Must stay green, unchanged:

- `convert`: `drizzle_test.go` (incl. `TestFuzz_DrizzleRoundTrip`), `drizzlemodnames_test.go`, `circular_test.go`
  (the eager tuple walk), `print_coverage_test.go`, `roundtrip_test.go`, `convert_test.go`, `printdecl*_test.go`,
  `schemadocprobe_test.go` with `testdata/schemadoc_corpus.golden`.
- `schemadoc/render_test.go`, `schemadoc/leaf_test.go`; `cachegen/jsonsize/jsonsize_test.go`
  (`TestMaxBytes_UnboundedLeaves` `:83`, `TestMaxBytes_VisitsEveryWireSlot` `:308`, which calls `walker.walk`).
- Every row test the umbrella lists (none reaches these walks; `compiler/routerrules/drizzlevisitor_test.go:16`
  checks a tsgo syntax walk, not a drizzle `RunType` walk).

No test pins the formerly-defaulted answers of `builderVisitor` (13 + `KindRef`), `docVisitor` (10 + `KindRef`),
`jsonSizeVisitor` (5), `literalValueVisitor` (32), `entryValueVisitor` (34) or `eagerTupleSlotVisitor`
(34 + `KindRef`), nor of the three schemadoc helpers (step 7). Each returns exactly the old answer; a kind left
out panics at run time until the contract test adds their rows. `schemadoc/render_test.go`
`TestRender_SymbolKeyedMembersDrop` and the schemadoc golden corpus cover the member roles that occur.

## Docs

- Website: `container/website/content/02.runtypes/04.drizzle-orm/07.migrate-an-existing-schema.md`, existing section
  "Converting to Pure Types", last paragraph ("Some tables have no type spelling, ..."): one short sentence that
  with `--to builders`, a table type whose column option or table entry holds a recursive type is reported and left
  as written. Follow `.agents/docs/website-writing.md`.
- Code comments: the `MaxBytes` comment (step 4); `unionArms`' comment moves onto the `Union` case (step 6).
- No agent doc names these walks today (`rg -n "builderExpr|literalText|entryValueText|walkKind|exprCore|
  selfLandsInEagerTupleSlot|unionArms" -g '*.md'`, `docs/done/` and `third_party/` excluded: only the visitor
  contract test umbrella's list of walks with no row test). No CHANGELOG edit: git-cliff writes it from the `fix`
  commit.
- Could go stale once this merges: that list in the visitor contract test umbrella (`builderExpr`, drizzle
  `literalText`, `RenderDocumentWire` → `builderVisitor`, `literalValueVisitor`, `docVisitor`).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None new: a move with one refusal fix. `TestFuzz_DrizzleRoundTrip` keeps running; the byte-identical gate is the
oracle for the move.

## Out of scope

- `typeprint`: the `Generator` interface, its five printers (`sourceTypeGen`, `declGen`, `dataOnlyGen`,
  `CloneWireTypeGen`, `CompactWireTypeGen`), one `PrintVisitor` per printer, the bare print as an option field:
  part 6.
- The TS drizzle twin (`packages/drizzle-orm/src/fromType.ts` `literalValueOf`, which also has no cycle guard) and
  every other shipped TS walk: part 5a. TS fuzz and test oracles: part 5b.
- Code families, `EmitConstraints`, emitter options, typed-wire visitors: parts 3a to 3c. The root-only jsonSchema
  family (`tf/json_schema_doc.go`), which calls `schemadoc`: part 3a's named exception, unchanged here.
- Moving these own-guard walks onto a shared front door: the owner's own guidelines todo (umbrella "Owner
  decisions"), not a part of this umbrella.
- Any wrong answer a former fall-through gave, `//mion:visitor` labels, row tests for these visitors: the visitor
  contract test (after this umbrella).
- Not walks and plain few-kinds yes/no, they stay: `schemadoc/render.go:463` (plain-literal union arm),
  `jsonsize.go:382-385`, `:453`, `:509`, `isMergeableKind`, `convert/print.go:733` (`hasSignatureMembers`),
  `IsRegExpNode` (`schemadoc/leaf.go:212`), the drizzle spec readers that test one node's kind
  (`drizzle.go:1131-1352`). Also staying: the `SubKind` switches (`printbuilder.go:130`, `render.go:305`,
  `jsonsize.go:535`), `DeclKind` methods (`printdecl.go:34,45`, already exhaustive, not `RunType` kinds),
  `printdecl.go:364` / `:418` (declaration kinds), `convert/canonical.go` (kind-blind).
- The member switch in `typeprint/shape.go:85` (same shape as `objectText`'s): part 6.
  tsgo syntax walks: `drizzle.go:554` (`literalExprText`), `callsites.go:127`, `set.go`,
  `compiler/routerrules/drizzle.go`.

## Done when

- `builderVisitor`, `docVisitor`, `jsonSizeVisitor`, `drizzleGraph.literalValueVisitor`,
  `drizzleGraph.entryValueVisitor` and `eagerTupleWalk.eagerTupleSlotVisitor` are each one `switch` naming every kind
  (plus `KindRef` where listed above), no `default`, `panic("unreachable")` after, each formerly-defaulted kind
  returning its old answer; no closure walk is left in `specFromGraph` or `selfLandsInEagerTupleSlot`; `unionArms`
  is gone; the `walkKind` rename landed as its own commit.
- `KindLabel`, `TemplateSpanSchemaText` and `objectMemberRole` list every kind plus `KindRef`, keep their old
  answers (warning texts byte-identical); `KindLabel` keeps its out-of-enum line, the other two panic.
- A recursive literal in a drizzle table type refuses with "a recursive type has no literal spelling" in every
  dialect, `TestDrizzle_RecursiveLiteralRefuses` green, in its own `fix` commit.
- Byte-identical gate empty for both tsconfigs; `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm run lint` and
  `pnpm test` green on a bootstrapped host.
- The website sentence is in.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
