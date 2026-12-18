---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-17
---

# Visitor part 6: the `typeprint` printers, one `PrintVisitor` per printer

## Size

`complex`: one Go PR across `typeprint`, `convert` and `cachegen/typefunctions` that replaces an abstraction: the
35-method `typeprint.Generator` (4 hooks + 31 kind methods) becomes `typeprint.Printer`, the four hooks plus one
`PrintVisitor` switch per printer. A pure move: generated output stays byte-identical. Not bigger: one interface,
five printers that all change the same way, one small walk and two one-node helpers, all in Go, no wire or API
change.

Final size: `complex`, as planned: one Go PR, the abstraction replaced, net product lines −323.

## Goal

Every printer spells a kind from one `switch` naming every kind (the visitor, giant switch), entered through
`typeprint.Print`; no interface method per kind is left. Done when: see "Done when" at the end.

## Problem

Part 6 of the umbrella `docs/done/feature-visitor-one-pattern/feature.md`, its last part (read it first: the
pattern, the "Every part" rules and the owner decisions live there).

Paths below are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers checked at
`origin/main` `32bc122` (2026-12-18).

A walk visits a `RunType` graph and answers per kind. The rule is the visitor (giant switch): one function named
`...Visitor`, one `switch` naming every kind, no `default`, `panic("unreachable")` after it. The printers are the
one walk still built as the textbook visitor, an interface with one method per kind, which is the shape that
started this whole feature. One small walk beside them is a closure with an if-chain, and two one-node helpers
hide answers in a fallback.

### 1. `typeprint.Generator`: one method per kind

How printing works today (`typeprint/typeprint.go`):

- `Generator` (`:12-54`): 4 hooks (`Reference`, `BackEdge`, `Format`, `Meta`) and 31 kind methods (`Never` ...
  `CallSignature`). 36 kinds exist (`reflection/runtype.go:15-54`, `NumKinds` = 36): 31 methods + 5 refused kinds.
- `arm` / `arms` (`:56-96`): a positional table of method values in kind order. Its length is pinned against
  `reflection.NumKinds` at compile time (`:98-102`), so a new kind fails the build.
- `refuseKind` (`:104-107`) answers `TypeParameter`, `Intersection`, `EnumMember`, `Rest`, `Infer` with
  `Unsupported(n)` for every printer: the serializer collapses them before a printer sees them.
- `Print` (`:174`) is the front door: `Deref`, nil → refuse, `Reference` hook, `Enter` (cycle path) / `BackEdge`
  hook, `printCore` (`:197`: `Format` hook, then `dispatch`), `Meta` hook. `PrintMember` (`:213`) calls `dispatch`
  directly for a member, naming its container and index (callers: `typeprint/shape.go:258,272`,
  `typeprint/composites.go:107`, `convert/printtype.go:92`; each derefs first).
- `dispatch` (`:205`) refuses a kind outside `0..len(arms)-1` (a `KindRef` left as is when `Walk.Resolve` is nil),
  then calls `arms[n.Kind](w.Gen, w, n)`.
- `Walk.Gen` (`:125`) is read only inside `typeprint.go` (`:181`, `:186`, `:193`, `:198`, `:209`) and by
  `typeprint_test.go:99`. `NewWalk(gen Generator, ...)` (`:137`) is called at `convert/print.go:56`,
  `tf/json_wire_type.go:40`, `tf/json_compact_wire_type.go:28`, `convert/eager_tuple_test.go:26` (passes `nil`) and
  in `typeprint_test.go`.

The five printers, each asserting `var _ typeprint.Generator`:

| Printer              | File                           | Assert | Prints                                     |
| -------------------- | ------------------------------ | ------ | ------------------------------------------ |
| `sourceTypeGen`      | `convert/sourcegen.go`         | `:8`   | `mion convert` type target, builder escape |
| `declGen`            | `convert/declgen.go`           | `:8`   | api-types declarations                     |
| `dataOnlyGen`        | `convert/dataonlygen.go`       | `:8`   | `T_<id>` modules (`DataOnly<T>`), plain    |
| `CloneWireTypeGen`   | `tf/json_wire_type.go`         | `:19`  | `W_<id>` modules                           |
| `CompactWireTypeGen` | `tf/json_compact_wire_type.go` | `:18`  | `C_<id>` modules                           |

- The three `convert` printers are built in `convert/generators.go:14-16` and held as `outputGen`
  (`convert/print.go:666-670`: `typeprint.Generator` plus `shape`), in the field `printContext.gen`
  (`convert/print.go:38`), created by `startWalk(gen newGen, ...)` (`:54`). `DeclPrinter.gen`
  (`convert/printdecl.go:76`) holds the constructor: `newDeclGen` (`:87`), or `newDataOnlyGen` for
  `NewTypeModulePrinter` (`:444`).
  `newSourceTypeGen` is passed at `convert/print.go:204,274,492`, `convert/callsites.go:289` and
  `convert/export_test.go:9`.
- `dataOnlyGen` prints plain always, with no option (since #835): its
  `Format` hook spells no brand, its `Meta` hook returns the base, and its array, object and class kinds call the
  unwrapped `typeprint.ArrayText`, `typeprint.ObjectText` and `nativeClassBase`, not the `TF.Formatted*` wrapping
  `typedArrayText` / `typedObjectText` / `nativeClassText` the other two `convert` printers call.
- The wire printers build their own `EmitContext{walker: &Walker{FixedTuples, derefFn}}` (`tf/json_wire_type.go:22-36`,
  already in the shape parts 3a-3c left) and read the encoders' layout calls (`wireUnionOf`,
  `collectCompactDeclaredSlots`, `wireTupleSlotOf`, `holdsUndefined`, `keyMayBeMissing`, `wireCompactKeyed`,
  `wireIndexSkipped`, `wireShapeOf`). `CompactWireTypeGen` reuses the clone printer's `emit` (`:21-24`). Callers:
  `compiler/resolver/typemodules.go:75,77`, `convert/printdecl_typemodule_test.go:178,206`, the `tf` tests.

Kind method bodies, counted at `32bc122` (31 kind methods each, the clone printer also has a one-line `nonData`
helper): 128, 139, 133, 138, 150 lines in the five files, in table order. Most are one `return` line: 13 atom kinds
return a constant in every printer.

### 2. `recordAliasWouldCycle`: a closure walk with an if-chain

`typeprint/shape.go:209` decides whether `Record<string, V>` would make a declaration reference itself (TS2456),
which picks between `Record<…>` and the object-literal spelling in `ObjectText` (caller `:195`). A closure `walk`
(`:211-243`): `Deref`, nil → `false`, `node.ID == w.RootID` → `true`, a visited-ever `seen` set keyed by `node.ID`
(an ID-less node marks `seen[""]`), then `if Union` → each arm, `if != ObjectLiteral` → `false`, else the object's
lone plain string index value. Every kind but `Union` and `ObjectLiteral` answers `false`, an unresolved `KindRef`
included (nil `Resolve`). Pinned by `convert/circular_test.go:300` `TestChain_RecursiveIndexPrintsTheLiteralSpelling`
(rows `Idx`, `Mixed`, `Board`). Owner decision (umbrella, F2 plan review 2026-12-18): it enters through
`reflection.CheckWalk[bool]`, built here.

### 3. One-node helpers whose fallback hides answers

Owner rule (umbrella): a helper that looks at one node and never visits children lists every kind (shared `case`
lines, `KindRef`) and keeps its name when its fallback answers kinds it never names. Two here do:

- `templateSpanText` (`typeprint/helpers.go:195`): names `String`, `Number`, `BigInt`, `Any`, `Unknown`, `Literal`;
  every other span kind falls out to `return "", false` (no spelling, the template literal refuses). A `Literal`
  whose value is none of string / number / bool falls out the same way. Its kind is a number read off the
  template-literal JSON payload (`schemadoc.SpanKind`, `schemadoc/leaf.go:343`, any int becomes a kind), not a
  `RunType` kind.
- `CollectShape`'s member switch (`typeprint/shape.go:74-86`, inside the member loop): names `CallSignature`,
  `MethodSignature`, `Method` (kept), `PropertySignature`, `Property` (checked, kept); `default` refuses "object
  member %q (%s) is not convertible yet". After the switch the loop appends the member. `IndexSignature` never
  reaches it: the branch at `:56-65` takes it and `continue`s. A `KindRef` left by a nil `Resolve` does reach it.

### Switches that stay as they are

Plain "is it one of these few kinds?" yes / no questions (owner rule), or switches not on the kind:
`ReferenceWorthy` (`typeprint/helpers.go:68`), `ModuleWorthy` (`:92`), `typeSuffixNeedsParens` (`:100`),
`IsUserClass` (`:79`), `IsNonDataMember`'s three-kind test (`shape.go:167-170`, yes / no, the rest of its body is
not per kind), `TupleMembers`'s `switch` (`helpers.go:260`, on member flags, not the kind), `tupleSpellable`
(`composites.go:174`, no kind switch), `wireNativeClassText`'s `SubKind` switch (`tf/json_wire_type.go:203`),
`wireTupleMemberText`'s slot-role switch (`:454`), `mergedPositionalText`'s placeholder switch
(`tf/json_compact_wire_type.go:192`). `IsNonDataArm` (`shape.go:182`) reads `reflection.ValueNonData` (part 1's
visitor, public entry unchanged).

## Context

### Owner decisions this part applies

- **Plan on the printers as they are on main** (owner, 2026-12-18, the reason for this rewrite): "refactor those to
  the visitor switch pattern in their current state, no need to wait for any more types updates. we will reupdate
  any types todos after." Part 6 no longer waits for the type naming rework (part 8 of the generated-code node tree
  feature, not started). That part plans on this part's shape afterwards, and follow-up F5 refreshes every todo
  that names the old printer shape.
- Umbrella: the printers' front door is `typeprint.Print`, "its hooks stay, the 35-method `Generator` becomes one
  switch method per printer"; Done when: "the `Generator` interface ... gone".
- "Part 6 renames the five `...Gen` printer types to `...Printer` in one rename-only commit."
- Same-answer kinds share one `case` line. A front-door pre-answer may run before the switch.
- Every check walk that can cycle enters through `reflection.CheckWalk` (F2, plan review 2026-12-18), naming
  "part 6's record alias walk".
- One-node helpers whose fallback answers unnamed kinds list every kind (above).
- Bare printing: moot, `T_<id>` modules print plain always (#835), one form, no option.
- "A part may add an `..._EveryKindHasARow` test only if it surfaces nothing new": this part adds none; it adds rows
  to two existing printer row tests (Tests).
- Root `AGENTS.md`, "A removed thing leaves NO trace": no comment, agent doc or spec line names
  `typeprint.Generator`, a removed `...Gen` name, `arms` or `refuseKind` once gone (`docs/done/` excluded). Todos under
  `docs/todos/` are F5's job, right after this part (owner, 2026-12-18).

### Decisions taken in this plan (each with its reason)

- **`Printer`, not `Generator`.** The hooks stay, so an interface remains: `typeprint.Printer` = `Reference`,
  `BackEdge`, `Format`, `Meta`, `PrintVisitor(w *Walk, n *reflection.RunType) (string, error)`. Field `Walk.Gen` →
  `Walk.Printer`. `PrintVisitor` ends in `Visitor`, so "the print visitor" finds all five.
- **The `...Gen` printer types become `...Printer`** in one rename-only commit, after the fold and the record-alias
  walk, when the folded files hold few references (each kind method's receiver names the type today: 31 lines per
  printer that the fold deletes anyway). `declGen` becomes `declTypePrinter`: it prints the type text inside
  api-types declarations, and `declPrinter` would sit one letter case away from the exported `DeclPrinter`
  (`convert/printdecl.go`). The helpers, files and tests named after "generator" follow in the same commit
  (list in step 6).
- **`dispatch` keeps its range guard** (`n.Kind < 0 || n.Kind >= reflection.NumKinds`). It is the front door's
  answer for an unresolved ref, like `Print`'s nil check, so no `PrintVisitor` lists `KindRef` (part 2's rule: a
  visitor behind a front door lists no `KindRef`). A kind past `NumKinds` keeps refusing there too: zero behaviour
  change, and `Unsupported` → `schemadoc.KindLabel` keeps its out-of-enum line for exactly this caller (part 4).
- **The five refused kinds move into each printer** as one shared `case` returning `typeprint.Unsupported(n)`, with
  today's comment ("the serializer collapses these before a printer sees them"). Where a printer already refuses
  other kinds with the same answer (`Method`, `MethodSignature`, `CallSignature` in `dataOnlyGen`; those three plus
  `Parameter` in both wire printers), they share that one case, both comments kept.
- **Trivial kinds inline, the rest named.** A kind method that is one `return` (a constant or one call) becomes
  that line in its `case`, two-value calls wrapped with the existing `withErr` (`convert/natives.go:11`); a body of
  several statements becomes a named method `print<Kind>` on the printer. `shape`, `positionalText`,
  `mergedPositionalText` and the four hooks stay methods. The clone printer's `nonData` helper goes: its four
  callers share one case `return nonDataWire, nil`, as the compact printer writes it today.
- **`dataOnlyGen` stays plain with no option**: its `Format` / `Meta` hooks keep answering no brand and the base,
  and its array, object and class cases keep calling the unwrapped helpers.
- **Test fakes become a visitor too, with today's expectations.** `namingGen` (`typeprint_test.go:235-327`) gets one
  `PrintVisitor` switch over all 36 kinds: 31 kinds answer their name as today, the five refused kinds share one
  case returning `Unsupported(n)` like every real printer. So `TestDispatch` keeps every expectation it has
  (`refusedKinds` refuse, the rest print their name). `memberGen` (`:329-344`, embeds `namingGen` to override
  `Property`) goes: `namingGen` gets an option field `onProperty func(*Walk, *reflection.RunType) (string, error)`
  read in its `KindProperty` case (the option-field pattern), and the two `PrintMember` tests pass today's recorder
  body there. Expected strings unchanged. The case tests `onProperty != nil`, which `ts-go-runtypes/AGENTS.md:28-29`
  ("never a nil-field check") forbids in product walks: accepted, test-only fake, never in a product printer.
- **`recordAliasWouldCycle` enters through `reflection.CheckWalk[bool]`**: `Resolve` = `w.Deref`, `Known` = the root
  check (`node.ID == w.RootID` → `true`), `KeepSeen` true (today's set is visited-ever), `OnNil` / `OnReentry` false:
  the eager tuple walk's pattern (`convert/print.go:529-536`, F2). Today's order (nil, root, seen) is `Visit`'s
  order (nil, `Known`, guard). `CheckWalk` never guards an ID-less node, while today's walk marks `seen[""]` and
  answers `false` for every later ID-less node: that change lands first, in its own commit with a hand-built-graph
  test, as F2 did for the eager tuple walk and the circular skeleton.
- **Closures become methods**: the contract test that follows this feature labels function declarations, so the
  record-alias walk becomes a small state struct holding the `CheckWalk`, with the root check and the visitor as
  its methods (bound once as method values, never a closure per node; F2's rule).
- **`templateSpanText` keeps `return "", false` after its switch, not a panic.** Changed from the earlier plan
  ("panics now, as in part 1"): its kind is a payload number, and part 4 settled the twin `TemplateSpanSchemaText`
  (`schemadoc/keywords.go:296-334`) the same way, "a panic after its switch would crash on a bad payload number".
  Every kind and `KindRef` is listed; the line after the switch carries the comment "a payload number outside the
  enum", as in the twin.
- **`CollectShape`'s member switch becomes a named helper.** Changed from the earlier plan ("no `default`,
  `panic("unreachable")` after", in place): the switch sits in a loop and its kept cases fall through to the append
  below, so a panic after it would fire on every kept member. Part 4 hit the same shape in `schemadoc` and made
  `keepObjectMember` (`schemadoc/render.go:494-513`). Here: `admitMember(w, n, member, inClass, guardsSpelled)
  error`, nil = keep, else today's refusal; every kind and `KindRef` listed, `IndexSignature` in the refusing case
  with a comment that the index branch above takes it; `panic("unreachable")` after. The loop: `if err :=
  admitMember(...); err != nil { return Shape{}, err }`. The checks before it keep their order (index branch,
  `@nonEnumerable`, key check), so every answer for a kind in the enum is the same. **Two behaviour changes, accepted:**
  a member kind outside the enum (not `KindRef`, not `0..NumKinds-1`) is refused today by the `default`
  (`typeprint/shape.go:85`); after, it hits the panic. Part 4's `keepObjectMember` made the same trade (a member
  switch, `panic("unreachable")` after). Same for `recordAliasCycleVisitor`: a record value of a kind outside the
  enum answered `false` and the printer refused it later; now it hits the panic. No serializer writes such a kind;
  the PR body says so, and a test pins each panic.
- **Gate: two tsconfigs, as parts 2-4 ran it.** Changed from the earlier plan's third `--target scriptc` run: the
  printers read only `RenderOpts.FixedTuples` (`tf/json_wire_type.go:34`); scriptc's other difference, the target
  profile, never reaches a printer (`TestWireTypeGens_PrintsOrRefusesEachKind` runs every row under both profiles
  and asserts the same text, "The wire never depends on the target"), and `tsconfig.fixedTuples.json` covers fixed
  tuples.

### Rejected options (each with why)

- Keep the compile-time length pin: no table is left. The two printer row tests catch a new kind instead (no row →
  fails; a row reaching a printer with no `case` → the panic fails it).
- A `default` in any `PrintVisitor`: the rule.
- One shared helper for the 13 atom kinds (`never`, `string`, ...) called before each printer's switch: a second
  kind dispatch before the switch, which the umbrella rules out; and the wire printers answer `Void`, `Undefined`,
  `BigInt`, `Symbol` differently, so it would need per-printer exceptions.
- A shared base struct the printers embed for common kinds: `TestGenerators_EmbedNothing` /
  `TestWireTypeGens_EmbedsNothing` exist because an embedded printer answers kinds its output never chose.
- Hooks as cases of the switch: they are not per kind (owner: "its hooks stay").
- `namingGen` answering names for the five refused kinds: changes what `TestDispatch` expects.
- The `...Gen` → `...Printer` rename first: every one of the 155 kind-method receivers would be renamed, then
  deleted by the fold; renaming last touches only what survives.
- Updating the todos that name `typeprint.Generator` here: F5 owns them (owner decision above).

### Todo check (against `origin/main` `32bc122`)

Commits on `ts-go-runtypes/pkg` since the earlier plan's last edit (`bab1172`, part of #835):
`git log --oneline bab1172..origin/main -- ts-go-runtypes/pkg` gives `f91ee51` (#835's follow-up: one test line in
`convert/printdecl_plain_test.go`, a test helper, `target/profile.go`) and `4e57b25` (a comment in
`convert/printtype.go`). #835 itself (`a6005d0`, just before `bab1172`) changed `convert/dataonlygen.go`,
`print.go`, `printdecl.go`, `printtype.go` and `typemodules.go`; its effect is folded in below. No line moved in
`typeprint/` or the wire printers.

- **The type naming rework did not happen and is no longer waited for** (owner). The old step 0 and its list of
  rework touch points are gone.
- `typeprint/typeprint.go`: every cited line still matches (`:12-54`, `:56-96`, `:98-102`, `:104-107`, `:125`,
  `:137`, `:174`, `:197`, `:205`, `:213`).
- `dataOnlyGen` after #835 (`convert/dataonlygen.go`): `Literal` `:68-73`, `Class` `:91-99`, `Enum` `:79-81`
  (`typeprint.EnumValues`), `Reference` `:160`; was `:70-75`, `:93-101`, `:162`. Plain with no option, as planned.
- `outputGen` moved to `convert/print.go:666-670` (was `:663-667`). Constructor callers: `print.go:204,274,492`,
  `callsites.go:289` (not in the earlier list), `export_test.go:9`, `printdecl.go:87,444` (was `:446`),
  `typemodules.go:75,77` (was `:76-78`).
- New `NewWalk` caller: `convert/eager_tuple_test.go:26` passes a nil printer (F2's test); it needs no edit.
- The wire printers' `EmitContext` construction (`tf/json_wire_type.go:34`) and `emit.FixedTuples()` read (`:445`)
  are already in parts 3a-3c's shape: no adjustment left.
- The two printer row tests already loop `kind < reflection.NumKinds` (part 1 moved every Go kind loop there); the
  earlier plan's "loop kinds to 255" is stale. Each still skips `FamilyUnknown` (`TypeParameter` and `Infer` inside
  the loop, `reflection/family.go:51`), so those two have no row: unchanged finding.
- The clone printer's `BigInt` method has no comment; the "digits" comment belongs to `wireLiteralText`. The earlier
  plan's "keep 'a bigint travels as its digits' as the case comment" is dropped.
- Part 4 handed nothing more here. F2 (#831) handed `recordAliasWouldCycle` ("part 6 builds it straight onto
  `CheckWalk[bool]`") and settled the ID-less change pattern. Parts 5a, 5b, F1, F3 touched no file here. F4
  (TS-only, not merged yet) touches no file here.
- Two earlier decisions changed (above): `templateSpanText` keeps a line after its switch; `CollectShape`'s member
  switch becomes `admitMember`. One gate run dropped (scriptc). The todos sweep moved to F5.

Re-checked at build start against `origin/main` `6661ec8` (after F4 #839): `git diff 32bc122..6661ec8` over
`typeprint/`, `convert/`, `tf/`, `reflection/`, `schemadoc/`, `resolver/typemodules.go`, `jsonShape.ts` and
`ts-go-runtypes/AGENTS.md` is empty, so every pointer above holds. New since: `compiler/metastrip` (a tsgo syntax
walk, out of scope) and `typeid/metadata_split.go` (no kind switch); neither uses `typeprint`. No change.

### Proof gathered while planning (re-run any of it)

- **The gate is deterministic and covers all three gen-dir printers.** At `32bc122`, built
  `go -C ts-go-runtypes build -buildvcs=false -o <bin> ./cmd/mion` and ran twice in `packages/run-types`:
  `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>` → "compiled 598
  file(s), 10394 cache module(s)", `diff -r` of the two runs empty, 33-36 s each. The gen dir holds `types/t/` 1664
  files (`dataOnlyGen`), `types/w/` 726 (`CloneWireTypeGen`), `types/c/` 439 (`CompactWireTypeGen`). The
  `sourceTypeGen` and `declGen` outputs are not in a gen dir: their gate is the Go suite (goldens included) and the
  devtools convert / api-types suites in `pnpm test`.
- **The record-alias walk in practice** (throwaway counters in `recordAliasWouldCycle`, not committed): both corpus
  compiles (`tsconfig.json`, `tsconfig.fixedTuples.json`) call it 214 times, 16 answer `true` (each a root hit), 198
  `false`; the full Go suite (`go -C ts-go-runtypes test -count=1 ./pkg/... ./cmd/...`, all green) calls it 67
  times, 5 `true` (each a root hit), 62 `false`. In both, no ID-less node, no unresolved `KindRef` and no re-entry
  (seen hit) ever reaches it: the ID-less change (step 5A) moves no answer today.
- **Line count of today's kind methods** (an `awk` over each file at `32bc122`, from each kind method's `func` line
  to its closing brace plus one blank): 128 (`sourcegen.go`), 139 (`declgen.go`), 133 (`dataonlygen.go`), 138
  (`json_wire_type.go`, with `nonData`), 150 (`json_compact_wire_type.go`).
- **Host note:** on a fresh cloud host `go -C ts-go-runtypes test ./pkg/...` failed in `testfixtures` and in many
  `convert` tests ("real marker package unavailable (build packages/run-types dist first)") until the run-types dist
  existed. `pnpm run check:builds` built it (about 10 s); the suite was then green. Run it before the base-line run.

## Blockers

- **The type naming rework rewrites the same hooks** (`Reference`, `ModuleRef`, the type-module printers). Solution:
  owner decision, part 6 goes first on today's code; part 8 of the generated-code node tree plans on `Printer` +
  `PrintVisitor` afterwards (its Context says so), and F5 refreshes the todos. Rejected: waiting (the owner's call).
- **A switch inside `CollectShape`'s loop cannot end in a panic.** Solution: the `admitMember` helper (Decisions).
  Rejected: keeping the `default` (the owner's one-node rule), a panic after the in-loop switch (fires on every kept
  member).
- **A panic after `templateSpanText`'s switch would crash on a malformed payload number.** Solution: keep
  `return "", false` after it, as part 4's twin. Rejected: the panic.
- **The ID-less guard difference in the record-alias walk.** Solution: its own commit and test before the move
  (F2's pattern); the probe shows no ID-less node reaches it in the corpus. A cycle made only of ID-less nodes
  would no longer stop, but every cycle in a serialized graph closes through a `KindRef` sentinel, which carries
  the target's ID (`reflection/runtype.go`, package comment): the same reasoning F2 accepted for the eager tuple
  walk.
- **The refusal of the five collapsed kinds loses its single home** (`refuseKind`). Solution: one shared `case` in
  each printer, pinned by new `TypeParameter` / `Infer` rows in the two printer row tests (the other three kinds have
  rows already). Rejected: keeping a typeprint-level pre-answer for them (a kind test before the switch).

None else found. Checked: no other package implements or names `typeprint.Generator`
(`grep -rn "typeprint.Generator" ts-go-runtypes/pkg ts-go-runtypes/cmd`: the five asserts, `outputGen`,
`generators_test.go`); no shipped JS or wire output reads these Go names; `CheckWalk` needs no change.

## Plan

Branch from `origin/main`. Each step below is its own commit (step 4: one per printer, 4a-4e; step 5: A, B, C).
Keep the comment that explains a kind's answer on that kind's `case`. Case bodies move verbatim.

**Checks after every commit** (from the repo root; `pnpm run check:builds` once first, see Host note). `pnpm run
lint` covers no Go, so the Go lines are separate, as `ci.yml:182,191` runs them:

```sh
pnpm run format && pnpm run lint
test -z "$(cd ts-go-runtypes && gofmt -l cmd pkg)"
(cd ts-go-runtypes && go vet ./cmd/... ./pkg/... && go test -count=1 ./pkg/... ./cmd/...)
```

**Byte gate after every product commit** (3, 4a-4e, 5A-5C, 6, 8; steps 1, 2 and 7 change no output path but may
run it too). Base once, before step 1, while the tree is still `origin/main` at the branch point:

```sh
G=/tmp/part6-gate   # outside the repo
go -C ts-go-runtypes build -buildvcs=false -o $G/base-mion ./cmd/mion
(cd packages/run-types && for c in tsconfig tsconfig.fixedTuples; do
  $G/base-mion compile --tsconfig $c.json --emit-mode ts --pattern-sample-count 0 --gen-dir $G/base-$c; done)
```

After the commit (about 35 s per tsconfig):

```sh
go -C ts-go-runtypes build -buildvcs=false -o $G/mion ./cmd/mion
(cd packages/run-types && for c in tsconfig tsconfig.fixedTuples; do rm -rf $G/branch-$c
  $G/mion compile --tsconfig $c.json --emit-mode ts --pattern-sample-count 0 --gen-dir $G/branch-$c
  diff -r $G/base-$c $G/branch-$c || echo "BYTE GATE FAILED: $c"; done)
```

Any diff stops the build: find the case that answers differently before the next commit. `--pattern-sample-count 0`
because unseeded pattern `mockSamples` re-roll each build by design.

### 1. Rename only (`refactor(typeprint): Generator is Printer`)

`typeprint.Generator` → `typeprint.Printer` everywhere it is an identifier (interface, `arm`, `arms` entries,
`refuseKind`), field `Walk.Gen` → `Walk.Printer`, `NewWalk`'s `gen Generator` → `printer Printer`; the five `var _`
asserts, `outputGen`'s embed (`convert/print.go:668`), `convert/generators_test.go:12`, `typeprint_test.go:99`.
The doc comments of the renamed identifiers follow: `typeprint/typeprint.go:12` ("Generator spells one output
form ..."), `:136` ("... for gen"). Other comments in step 7.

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
- Same commit: `namingGen` drops its kind methods (its `PrintVisitor` answers inline), `memberGen` goes for the
  `onProperty` option, `TestDispatch` renamed and rewritten, the two printer row tests drop their `FamilyUnknown`
  skip and gain `TypeParameter` / `Infer` rows (Tests). Safe to drop: probed at `32bc122` (throwaway, not
  committed), a bare `TypeParameter` and a bare `Infer` node each reach `refuseKind` through `dispatch` in all three
  convert paths the convert row test calls (`NewDeclPrinter(...).TypeToString`,
  `NewTypeModulePrinter(...).TypeModuleText`, `SourceTypeText`), each refused "kind 21 / 34 is not convertible
  yet". The wire rows take the same `Print` → `dispatch` path the `Intersection` / `EnumMember` / `Rest` rows
  already take.

### 4. Fold each printer's kind methods into its switch (one commit per printer)

`refactor(<pkg>): <printer> spells every kind in its PrintVisitor`. Inline trivial cases, name the rest, share
same-answer cases, delete the kind methods. Check each case against the deleted method before deleting it.

- `sourceTypeGen` (`convert/sourcegen.go`): named `printClass` (`:87-92`: `nativeClassText`, else `classSpelling`).
  `Enum` (`:74-77`) → `return withErr(g.ctx.enumSpelling(n))`. Shared: `Property` + `PropertySignature`
  (`typedPropertyText`), `Method` + `MethodSignature` (`methodText`).
- `declGen` (`convert/declgen.go`): named `printLiteral` (`:66-72`, unique symbol), `printClass` (`:91-103`, its
  comment kept). `Enum` (`:78-81`) → `return withErr(g.ctx.declarations.enumRef(n))`. Same shared cases.
- `dataOnlyGen` (`convert/dataonlygen.go`): named `printLiteral` (`:67-73`, comment "widens a unique symbol to
  `symbol`" kept), `printClass` (`:91-99`). Shared: `Property` + `PropertySignature`; `Method`, `MethodSignature`,
  `CallSignature` and the five refused kinds → `typeprint.Unsupported(n)` in one case (comment `:122` kept beside
  the refused-kinds one). `Format` / `Meta` stay plain.
- `CloneWireTypeGen` (`tf/json_wire_type.go`): named `printClass` (`:193-199`), `printUnion` (`:240-250`), comments
  kept. Shared: `Symbol`, `Regexp`, `Promise`, `Function` → `return nonDataWire, nil` (delete `nonData` `:476-478`);
  `Void`, `Null`, `Undefined` → `"null"`; `String`, `BigInt` → `"string"`; `Method`, `MethodSignature`,
  `CallSignature`, `Parameter` and the five refused kinds → `typeprint.Unsupported(n)` (comments `:413`, `:467`
  kept); `Property` + `PropertySignature` → `wirePropertyText`. The `Tuple` (`:430`) and `TupleMember` (`:435-436`)
  comments move onto their cases.
- `CompactWireTypeGen` (`tf/json_compact_wire_type.go`): named `printClass` (`:125-134`), `printObjectLiteral`
  (`:136-142`), `printUnion` (`:161-182`); `positionalText` and `mergedPositionalText` stay. Same shared cases as the
  clone printer.

Sketch of a folded printer:

```go
// PrintVisitor spells n's kind as plain DataOnly<T>: no brand, no metadata.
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

- Commit A (`refactor(typeprint): the record alias walk never guards an ID-less node`): skip the seen set for
  `node.ID == ""`, plus `TestRecordAliasWouldCycle_IDLessNodesAreNeverGuarded`: a hand-built graph whose root's
  index value is a union of two ID-less object arms, the second reaching the root; before: `false`, after: `true`.
  The walk's `RootID` is non-empty (`"root"`): with `""`, every ID-less node counts as the root
  (`node.ID == w.RootID`, `typeprint/shape.go:217`) and the test proves nothing.
- Commit B (`refactor(typeprint): the record alias walk enters through CheckWalk`): lift the closure, the if-chain
  (`:224-242`) unchanged as the `Visitor`:

  ```go
  // recordCycleWalk asks whether a Record value reaches the printed root through eager positions.
  type recordCycleWalk struct {
  	w       *Walk
  	shapeOf ShapeFunc
  	check   reflection.CheckWalk[bool]
  }
  ```

  `recordAliasWouldCycle` builds it (`Resolve: w.Deref`, `Visitor: walk.visit`, `Known: walk.isRoot`, `KeepSeen:
  true`) and returns `walk.check.Visit(value)`; recursion goes through `walk.check.Visit`. The method is `visit`, a
  neutral name: only a visitor's name ends in `Visitor` (`ts-go-runtypes/AGENTS.md:21`), and it is still an if-chain.
- Commit C (`refactor(typeprint): the record alias walk is one switch`): the if-chain becomes one switch and only
  then takes the name `recordAliasCycleVisitor` (rename + switch, nothing else): one `switch node.Kind`:
  `KindUnion` → each arm through `walk.check.Visit` (today's `:224-230`), `KindObjectLiteral` → the shape and the
  lone plain index value through `walk.check.Visit` (`:235-241`, comment kept), every other kind and `KindRef`
  (reached with a nil `Resolve`) in one case → `false`; `panic("unreachable")` after.
- Gate for A, B and C, beside the byte gate: the throwaway answer log (a counter per answer in
  `recordAliasWouldCycle`, as in "Proof"), base vs branch, over the Go suite and both corpus compiles: the same.
  Not committed.

### 6. Rename the printer types (`refactor: the ...Gen printers are ...Printer`)

One rename-only commit, nothing else changed (`git mv` for the files):

- `sourceTypeGen`, `newSourceTypeGen` → `sourceTypePrinter`, `newSourceTypePrinter`.
- `declGen`, `newDeclGen` → `declTypePrinter`, `newDeclTypePrinter`.
- `dataOnlyGen`, `newDataOnlyGen` → `dataOnlyPrinter`, `newDataOnlyPrinter`.
- `CloneWireTypeGen`, `NewCloneWireTypeGen` → `CloneWireTypePrinter`, `NewCloneWireTypePrinter`.
- `CompactWireTypeGen`, `NewCompactWireTypeGen` → `CompactWireTypePrinter`, `NewCompactWireTypePrinter`.
- `outputGen` → `outputPrinter`, the func type `newGen` → `newPrinterFunc`, the field `printContext.gen`
  (`convert/print.go:38`) → `printer`, the field `DeclPrinter.gen` (`convert/printdecl.go:76`) → `newPrinter`,
  `startWalk`'s parameter `gen` → `newPrinter`.
- Files: `convert/sourcegen.go` → `sourceprinter.go`, `declgen.go` → `decltypeprinter.go`, `dataonlygen.go` →
  `dataonlyprinter.go`, `generators.go` → `printers.go`, `generators_test.go` → `printers_test.go`.
- Tests: `TestGenerators_EmbedNothing` → `TestPrinters_EmbedNothing`; `TestWireTypeGens_*` →
  `TestWireTypePrinters_*`; `TestCloneWireTypeGen_*` → `TestCloneWireTypePrinter_*`; `TestCompactWireTypeGen_*` →
  `TestCompactWireTypePrinter_*`; the fake `namingGen` → `namingPrinter`; test locals named `gen` that hold a
  printer (`generators_test.go:12`, `printedWireText`'s `gen` parameter `tf/json_wire_type_test.go:21`) →
  `printer` / `newPrinter`.
- Agent doc, same commit: `ts-go-runtypes/AGENTS.md:34` names `TestWireTypeGens_PrintsOrRefusesEachKind` →
  `TestWireTypePrinters_PrintsOrRefusesEachKind`.

Constructor callers: `compiler/resolver/typemodules.go:75,77`, `convert/printdecl.go:87,444`,
`convert/print.go:204,274,492`, `convert/callsites.go:289`, `convert/export_test.go:9`,
`convert/printdecl_typemodule_test.go:178,206`, the `tf` tests. Field readers: `ctx.gen` at `convert/print.go:55,56`,
`convert/printbuilder.go:203` (`ctx.gen.shape`), `convert/printtype.go:131` (`ctx.gen.shape`),
`convert/printdecl.go:345` (`ctx.gen.shape`); `printer.gen` at `convert/printdecl.go:146` (into `startWalk`). Each
renamed identifier's doc comment renames with it (`convert/generators.go:11,18,21,24`, `convert/print.go:37,666`,
`convert/printdecl.go:75`, `tf/json_wire_type.go:12,21`, `tf/json_compact_wire_type.go:11,20`,
`tf/json_wire_type_test.go:20` (`printedWireText`'s `gen`), `typeprint_test.go:235`). Afterwards
`grep -rnE "TypeGens?\b|TypeGen_|TypeGen\(|declGen|dataOnlyGen|sourceTypeGen|outputGen|newGen\b|namingGen|memberGen|TestGenerators" ts-go-runtypes AGENTS.md .agents packages/*/src`
(excluding `third_party/`) finds none (mock and format generators are unrelated).

### 7. Comments (`docs(typeprint): printer, not generator, in comments`)

Every comment left that names the interface or a printer as "generator" says "printer" (steps 1 and 6 already
renamed the doc comments of renamed identifiers): `typeprint/typeprint.go:1,123,173,204`,
`typeprint/composites.go:100`, `convert/printtype.go:3,29,84`, `convert/export_test.go:5`,
`convert/printers_test.go:10`, `tf/json_wire_type_test.go:355`. One TS comment names a Go method the fold deletes:
`packages/run-types/src/runtypes/jsonShape.ts:631` "twin of json_wire_type.go ObjectLiteral" → "twin of the clone
printer's `KindObjectLiteral` case" (`jsonShape.ts:20` names only the file, which stays). Find them all with
`grep -rni generator ts-go-runtypes/pkg/typeprint ts-go-runtypes/pkg/convert ts-go-runtypes/pkg/cachegen/typefunctions/json_*wire_type*`
and `rg -n "wire_type\.go [A-Z]" packages/*/src`;
leave the ones that mean something else (`convert/print.go:49` "the api-types generator" output, `drizzle.go:1374`
"the manifest generator", `drizzle_test.go:1004`, mock / format generators).

### 8. One-node helpers list every kind (`refactor(typeprint): one-node helpers name every kind`)

- `templateSpanText`: the six named cases stay; the `Literal` case ends with an explicit `return "", false`
  (today's fall-out); every other kind and `KindRef` share one case `return "", false`; after the switch
  `return "", false // a payload number outside the enum` (no panic; Decisions). Mirror
  `schemadoc.TemplateSpanSchemaText`. The `!ok` check on `SpanKind` stays before the switch (not a kind test).
- `CollectShape`'s member switch → `admitMember` (Decisions): the three method kinds `return nil`; the two property
  kinds keep their two checks and `return nil`; `IndexSignature` (comment: the index branch above takes it),
  `KindRef` and every other kind share the refusing case with today's message; `panic("unreachable")` after.

### 9. Docs, gates, passes, finish

Docs (below), then the full gate (Finish), then the simplify-docs commit, then the simplify-comments commit
(`implement-todo` runs both).

## Reuse and new

- Reused: `typeprint.Print` / `PrintMember` / `dispatch` (front door unchanged but for the dispatch target),
  `reflection.CheckWalk` (unchanged; F2's eager tuple walk is the model), `withErr`, every `typeprint` text helper and
  every `convert` / `tf` helper the kind methods call today.
- New: the `PrintVisitor` method on the `Printer` interface (replaces 31 methods: the abstraction this feature
  removes); one `PrintVisitor` per printer; a few `print<Kind>` methods (bodies of today's multi-statement kind
  methods, moved); `recordCycleWalk` (a 3-field state struct, needed because `CheckWalk` binds `Visitor` / `Known` as
  method values, F2's rule); `admitMember` (a switch inside a loop cannot end in a panic); the `onProperty` option on
  the test fake. No new flag, diagnostic, layer or public behaviour.
- Exported names that change (Go only, no stability promise, `ts-go-runtypes/AGENTS.md` "Directory map"):
  `typeprint.Generator` → `Printer`, `Walk.Gen` → `Walk.Printer`, `NewCloneWireTypeGen` / `CloneWireTypeGen` /
  `NewCompactWireTypeGen` / `CompactWireTypeGen` → `...Printer`. Every caller is in this repo.

## History

- Parts 1-5b, F1-F3 of this feature merged (#823-#836); this is the last part. F2 (#831) built the pattern reused in
  step 5; part 4 (#830) settled the two one-node shapes reused in step 8.
- The printers churned before this feature: about 30 commits in `typeprint/` and the two wire printer files between
  2026-12-12 and 2026-12-18 (`git log --since=30.days origin/main -- <these paths>`), mostly wire-type fixes (null for
  undefined, readonly tuples, union member indexes, template keys, compact `C_` modules) and #835 (plain `T_`
  modules, `a6005d0`). Each added tests in `tf/json_wire_type_test.go`, `tf/json_compact_wire_type_test.go`,
  `convert/printdecl_typemodule_test.go`, `convert/printdecl_plain_test.go`. Nothing failed to hold; this part is a
  pure move and those tests stay unchanged, so any slip shows there and in the byte gate.

## Risks

- **Generated output change** (a case answering differently from its deleted method). Checked by: the byte gate on
  both tsconfigs after every product commit (covers `T_` / `W_` / `C_`); the Go suite with goldens and the
  devtools convert / api-types suites (`sourceTypeGen`, `declGen`); the printer row tests (every kind, every printer).
- **A kind with no `case`** panics at run time instead of failing the build (the length pin goes). Checked by: the two
  printer row tests loop every kind below `NumKinds` with no skip after step 3's rows; each break on purpose seen
  failing once.
- **The record-alias answer moves** (ID-less nodes). Checked by: its own commit and test; the answer log, base vs
  branch.
- **Perf**: one interface call per node either way (`arms[k](gen, ...)` calls through the interface; now
  `w.Printer.PrintVisitor` plus a switch, which Go compiles to a jump table). Not a hot path beside the code
  families. Put both `tsconfig.json` compile wall times (median of 5, base vs branch) in the PR, as part 3c did.
- **Wire / API / breaking / scriptc**: none. No JS-visible name changes; Go exports change with every caller in the
  repo.

## Tests

No new row tests (umbrella). Rows move, none is dropped; existing expectations stay. Names below are today's;
step 6 renames them.

- `typeprint/typeprint_test.go`:
  - `TestDispatch_EveryKindReachesItsNamedMethod` (`:48`) pins the `arms` order, which is gone. Rename
    `TestDispatch_EveryKindReachesThePrinter` (step 3). Same assertions: every kind `0..NumKinds-1` prints its
    name through `namingGen.PrintVisitor`, `refusedKinds` (`:42`, kept) refuse. Added: `KindRef` and `NumKinds`
    answer a `*Refusal` (the range guard). Keep `kindNames` (`:17`) and its count check.
  - `namingGen`: hooks unchanged; one `PrintVisitor` switch over all 36 kinds, 31 answering their name, the five
    refused kinds `Unsupported(n)`; the `onProperty` option read in its `KindProperty` case. Comment: "answers every
    kind with its name, so a test sees which case `dispatch` reached".
  - `memberGen` goes. `TestPrintMember_NamesContainerAndIndex` (`:93`) and `TestPrint_TypeIsNoMember` (`:114`) build
    `namingGen{onProperty: ...}` with today's recorder body; expected strings unchanged.
  - New (step 5A): `TestRecordAliasWouldCycle_IDLessNodesAreNeverGuarded` (Plan).
  - Every other test keeps its expected strings: `TestTemplateLiteralText` (`:165`, step 8),
    `TestCollectShape_DropsStatics` (`:222`, step 8), `TestTupleMembers`, `TestModuleRef_NestedModuleWorthyNodesOnly`.
- `convert/print_coverage_test.go` `TestPrinters_PrintOrRefuseEachKind` (`:269`) and `tf/json_wire_type_test.go`
  `TestWireTypeGens_PrintsOrRefusesEachKind` (`:243`): drop the `FamilyUnknown` skip (`:271`, `:318`) and add the
  two missing rows: refused in `printerKinds` (reasons: "the serializer resolves a type parameter before a printer
  sees it", "the serializer resolves an `infer` before a printer sees it"), `same(refused, nil)` in the wire rows.
  Commit with step 3 (the shared `refuseKind` goes there). These two catch a new kind now: no row → the test fails;
  a row reaching a printer with no `case` → the panic fails it.
- `convert/generators_test.go` `TestGenerators_EmbedNothing` (`:11`): the slice type becomes `typeprint.Printer`
  (step 1); the check stays (an embedded printer would answer kinds through its own `PrintVisitor`).
  `TestWireTypeGens_EmbedsNothing` (`tf/json_wire_type_test.go:356`) unchanged but for step 6.
- Break on purpose, watch it fail, restore (not committed): drop `KindTemplateLiteral` from `dataOnlyGen`'s switch
  (convert row test panics / fails); drop `KindRegexp` from `CompactWireTypeGen`'s (wire row test); make
  `recordAliasCycleVisitor`'s `KindUnion` case return `false` (`TestChain_RecursiveIndexPrintsTheLiteralSpelling`,
  `Mixed` row, fails); make `admitMember` keep `KindIndexSignature` (no test should fail: say so in the PR, the
  branch above takes it).
- Must stay green unchanged: `TestCloneWireTypeGen_EveryKind` (`tf/json_wire_type_test.go:46`) and the rest of that
  file, `tf/json_compact_wire_type_test.go`, `convert` `TestPrintersCoverRunType` (`print_coverage_test.go:137`),
  `circular_test.go`, `roundtrip_test.go`, `eager_tuple_test.go`, `printdecl*_test.go`, `convert_test.go`,
  `fuzz_atoms_test.go`, every umbrella row test.
- Go tests may change how they reach renamed code, never what they expect.

## Docs

No website page, no CHANGELOG entry (internal refactor, no output change).

- Agent docs: `ts-go-runtypes/AGENTS.md:34` (step 6). Then confirm none names the old shape:

  ```sh
  rg -n "typeprint.Generator|Generator interface|TypeGens?\b|namingGen" -g '*.md' \
    AGENTS.md ts-go-runtypes .agents packages/*/AGENTS.md
  rg -n "typeprint.Generator|TypeGens?\b|TypeGen_|declGen|dataOnlyGen|sourceTypeGen|wire_type\.go [A-Z]" packages/*/src
  ```

  (excluding `third_party/`). The rule lines "Never one method per kind" (`AGENTS.md:84`,
  `ts-go-runtypes/AGENTS.md:18`) stay: they state the rule, not the old code.
- The visitor contract test feature umbrella: add `recordAliasCycleVisitor` and `admitMember`'s answers to its
  "No row test today" list (no row test loops every kind through them), and note that
  each printer's `PrintVisitor` (fake `namingPrinter` included) gets a label naming its row test
  (`TestPrinters_PrintOrRefuseEachKind`, `TestWireTypePrinters_PrintsOrRefusesEachKind`,
  `TestDispatch_EveryKindReachesThePrinter`).
- Umbrella: tick part 6 `done (#PR)`, record what shipped, move `feature.md` and this todo to
  `docs/done/feature-visitor-one-pattern/` (the last part moves the umbrella, `implement-feature`). F5's line stays
  open there; F5's PR ticks it.
- Not here: other todos that name `typeprint.Generator`, `...Gen` printers, per-kind methods or `arms` (at
  planning: the generated-code node tree umbrella and its type naming part, the scriptc typed generated code
  umbrella). F5 finds and updates them once this merges.

These may go stale once this part merges: the visitor rule in `ts-go-runtypes/AGENTS.md` (its front-door line naming
`typeprint.Print`, its "Copy one" tests).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Not a fuzz candidate: a pure refactor with no new behaviour; the byte-identical gate is the oracle
(`convert/fuzz_atoms_test.go` keeps running in the Go suite).

## Questions

None left. Confirmed at plan review (2026-12-18): `templateSpanText` keeps a line after its switch (part 4's
twin); `CollectShape`'s switch becomes `admitMember` (part 4's `keepObjectMember`); the scriptc gate run is dropped
(the printers never read the profile); part 8's line names part 6 in words, no path.

## Finish

- Byte-identical gate (umbrella "Every part") once more on the final branch, with the commands under Plan; both
  `diff -r` empty. Say in the PR the gen dir holds `types/t`, `types/w`, `types/c` (counts as in Proof).
- The per-commit checks under Plan (format, lint, `gofmt -l` empty, `go vet`, Go tests), then `pnpm test` on a
  bootstrapped host (the devtools convert and api-types suites run the `mion` binary).
- **Net product line target: about −280 lines** (non-test Go under `ts-go-runtypes/pkg`, `git diff --stat` base vs
  branch). Estimate: the five folds about −270 (kind methods 688 lines today, switches with shared cases about 420),
  `typeprint.go` about −80 (31 interface lines, the table, pins and `refuseKind`), the record-alias walk,
  `admitMember` and `templateSpanText` about +35 to +50 (plan review counted −280 to −290 net). **Cap: −200.** A
  net above −200 (fewer than 200 lines removed) means trivial kinds were not inlined or same-answer kinds not
  shared: stop and explain in the PR before asking for review.
- PR body states the two behaviour changes: `admitMember` and `recordAliasCycleVisitor` panic on a kind outside
  the enum, where the old code refused it (Decisions, part 4's `keepObjectMember` precedent).
- `final-size:` in the header, one line under `## Size`, `git mv` this todo into
  `docs/done/feature-visitor-one-pattern/`.

## Out of scope

- `convert` builders (`builderExpr`), `schemadoc`, `jsonsize`, the drizzle walks and the eager tuple slot walk: part
  4 (done).
- The rule docs and the `reflection` tables (`ValueNonData`, which `IsNonDataArm` reads): part 1. `CheckWalk`, the
  check walks and the classifiers the wire printers call (`wireShapeOf`, ...): part 2. Code families,
  `EmitContext` / `Walker`, emitter options, typed-wire walks: parts 3a-3c. TS walks: parts 5a, 5b; F4.
- Placeholders, `DeclRef`, `ModuleRef`, `addTypeModules`, how a printer records its children: the type naming
  rework (part 8 of the generated-code node tree feature), planned on this part's shape afterwards.
- Refreshing other todos that name the old printer shape: follow-up F5 (umbrella `## Follow-ups`), built next.
- `//mion:visitor` labels, the contract test, new row tests: the visitor contract test feature.
- The switches listed in Problem under "Switches that stay as they are".

## What shipped

Built as planned, step by step; every byte gate empty on both tsconfigs, the record-alias answer log the same
(base 67 Go calls + the new test's one, 214 corpus calls, 16 `true`) after 5A, 5B and 5C. Small differences:

- Commit subjects start lower-case (commitlint `subject-case`): step 1 is `rename Generator to Printer`, the wire
  folds say "the clone / compact wire printer".
- The compact printer's refused case carries one comment ("the last five" collapse in the serializer): it had no
  comment on its method kinds before.
- Product lines (non-test Go under `ts-go-runtypes/pkg`): +649 / −972, net −323.
- Breaks on purpose seen failing: `KindTemplateLiteral` dropped from `dataOnlyPrinter` and `KindRegexp` from the
  compact printer panic their row tests; `recordAliasCycleVisitor`'s `KindUnion` answering `false` fails
  `TestChain_RecursiveIndexPrintsTheLiteralSpelling`; `admitMember` keeping `KindIndexSignature` fails nothing, as
  the index branch above takes it.
- Review fixes: the `Walk` field is unexported (`printer`, nothing outside `typeprint` reads it); printer
  receivers are `printer`, not `g`; `recordCycleWalk.printWalk`, not `w`; the dispatch test is
  `TestDispatch_EveryKindReachesThePrinter`; the switch and the rename to `recordAliasCycleVisitor` are two commits.
- Review found a second out-of-enum panic (`recordAliasCycleVisitor`, Decisions) and asked for tests:
  `TestRecordAliasCycleVisitor_EveryKindHasARow` (it surfaced nothing new) and `TestOutOfEnumKind_Panics`.

## Done when

- `typeprint` has no `Generator`, `arm`, `arms`, length pins or `refuseKind`; `Printer` is the four hooks plus
  `PrintVisitor`; `dispatch` keeps its range guard; the unexported `Walk.printer` replaces `Walk.Gen`.
- Each of the five printers has one `PrintVisitor`: one `switch` naming all 36 kinds, same-answer kinds on one
  `case` line, no `default`, `panic("unreachable")` after it, no kind methods left; `dataOnlyPrinter` stays plain
  with no option.
- `recordAliasCycleVisitor` is one `switch` over every kind plus `KindRef`, entered through
  `reflection.CheckWalk[bool]`; no closure walk left in `typeprint`.
- `templateSpanText` lists every kind plus `KindRef` and keeps its out-of-enum line; `admitMember` lists every kind
  plus `KindRef`, no `default`, a panic after; same answers.
- `TestPrinters_PrintOrRefuseEachKind` and `TestWireTypePrinters_PrintsOrRefusesEachKind` loop every kind below
  `NumKinds` with no skip and have `TypeParameter` and `Infer` rows; every other row listed in Tests still runs;
  each break on purpose was seen failing once.
- The five printers are `sourceTypePrinter`, `declTypePrinter`, `dataOnlyPrinter`, `CloneWireTypePrinter`,
  `CompactWireTypePrinter`, renamed in one rename-only commit; no `...Gen` printer, helper, file or test name left.
- No agent doc or source comment names `typeprint.Generator` or a renamed printer or test.
- The byte-identical gate is empty for both tsconfigs; `go -C ts-go-runtypes test ./pkg/... ./cmd/...`,
  `pnpm run lint` and `pnpm test` (bootstrapped host) are green; net product lines at or below −200.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
