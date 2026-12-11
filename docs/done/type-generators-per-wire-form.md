---
type: chore
spec: full-plan
status: done
created: 2026-12-11
---

# One TS type generator per output, one method per kind

Line pointers are as of `119f77a`. An open PR (scriptc wire types: `flagsWireNonDataNull`, `NonDataAsNull`,
`addTypeModules(..., opts typefunctions.RenderOpts)`) edits `convert/printtype.go`, `print.go`, `printdecl.go` and
`resolver/typemodules.go`. If it merged, re-check every pointer first and fold its flag into the clone wire generator
(step 6).

**Depends on** PR #735 (typed pure-function modules for native scriptc builds): start only after it merges. It
touches no printer file (`convert/`, `printFlags`, `T_` / `W_` spellings are unchanged) and adds no printer flag. Keep
what it adds:

- Pure-function modules (`<genDir>/types/pf/**`) are NOT printed from run types: `purefunctions/typedtext.go`
  copies the author's TS text, so do not route them through a new generator.
- `entrymodules.RuntimeTypeNames()` (from `runtimeTypeModules`) is the one list of run-types type names a typed
  module may import, shared by the typed module header and `typedtext.go`. A generator that changes that header keeps
  the list in one place.
- Pinned by `purefunctions/typedtext_test.go`, `TestMarker_BuiltinsShipTheirTypes` (`purefnindex_test.go`) and
  `packages/run-types/test/features/typedPureFnModules.integration.test.ts` (every typed module passes the strictest
  type check). They must pass unchanged.

## Problem

Every printed TypeScript type comes out of one walk: `typeExprCore` (`ts-go-runtypes/pkg/convert/printtype.go:167-513`),
one `switch node.Kind`, entered through `typeExpr` (`:76-127`: references, `flagsReferenceChildren` placeholders,
cycle guard, metadata intersection). Each output is a set of bit flags (`printFlags`, `convert/print.go:68-86`)
checked inside the arms:

| Output | Built by | Flags |
| --- | --- | --- |
| `mion convert` type target, builders escape text | `printDecl` (`print.go:273`), `escapeTypeText` (`print.go:565`) | none, plus the `Set` table and `selfName` |
| `mion api-types` | `NewDeclPrinter` (`printdecl.go:81`), used by `compiler/apitypes/outside.go:77` | DeclareNamedTypes, DeclareUniqueSymbols, NonEnumerableTag, SortMembers |
| `T_<id>` modules | `NewTypeModulePrinter` (`printdecl.go:521`) | ReferenceChildren, DataOnly, SortMembers |
| `W_<id>` clone wire modules | `NewWireTypeModulePrinter` (`printdecl.go:528`) | the T flags plus JsonWire, plus `schemadoc.WireHooks` |

Three costs:

- **The wire type can drift from its encoder.** The encoder's decisions reach the printer only through
  `schemadoc.WireHooks` (`schemadoc/render.go:75-82`: `UnionLayout`, `FixedTuples`, `AbsentMarker`), built by
  `typefunctions.WireHooksFor` (`cachegen/typefunctions/json_schema_doc.go:41-67`). Anything the encoder changes
  that no hook carries (Map as entries, bigint as string, Void as `undefined`, which members drop) is a second,
  hand-kept copy in `printtype.go`.
- **A new kind or output is only caught by tests.** `TestPrinters_EveryKindHasAnArm` and `TestPrintersCoverRunType`
  (`convert/print_coverage_test.go:138`, `:270`) are the only guard. Each new output adds `if jsonWire` style branches to
  many arms.
- **The next output has no clean slot.** The compact wire type `C_<id>` (objects as positional tuples) would be one
  more flag and more hooks.

Function code already avoids this: one `Emitter` per family (`cachegen/typefunctions/emitter.go:24-71`) driven by one
`Walker` (`walker.go:564`, `:619`).

## Plan

### The interface

New leaf package `ts-go-runtypes/pkg/typeprint`, importing only `reflection` and `schemadoc` (which already holds
the shared text helpers `convert/schemadoc_aliases.go` re-exports). No checker, no tsgo `scanner`, so both `convert`
and `cachegen/typefunctions` import it. `typefunctions` does not import `convert` today; keep it that way.

```go
// One method per reflection kind: a generator missing one does not compile.
type Generator interface {
	Reference(w *Walk, n *reflection.RunType) (text string, isRef bool, err error) // name, placeholder or self
	BackEdge(w *Walk, n *reflection.RunType) (string, error)                    // a cycle no Reference closed
	Format(w *Walk, n *reflection.RunType) (text string, isFormat bool, err error)
	Meta(w *Walk, n *reflection.RunType, base string) (string, error)

	Never(w *Walk, n *reflection.RunType) (string, error)
	Any(w *Walk, n *reflection.RunType) (string, error)
	// ... one per kind in reflection/runtype.go:16-51, iota order, member kinds included:
	// Property, PropertySignature, Method, MethodSignature, CallSignature, IndexSignature, TupleMember, Parameter.
}
```

- **Missing method = build error.** Each generator file has `var _ typeprint.Generator = (*cloneWireGen)(nil)`.
- **No embedding.** An embedded base generator would hand a new kind the base spelling silently (the wire printing
  `bigint`). Shared spellings are free functions in `typeprint`; each generator's method is a one-line call. A test
  fails on any anonymous field in a generator struct (`reflect.StructField.Anonymous`).
- **The dispatch is total at compile time.** One positional table of method expressions in iota order,
  `[...]arm{Generator.Never, Generator.Any, ...}`. Intersection, EnumMember, Rest, TypeParameter and Infer get an
  explicit `refuseKind` entry (they are refused today: `print_coverage_test.go:247-249`, default arm
  `printtype.go:512`). Add an exported sentinel `NumKinds` as the last entry of the iota block in
  `reflection/runtype.go:15-52`, so it moves with every appended kind. `cmd/gen-run-type-kind` copies every name
  of that block into the TS mirrors (`parseConsts`, `gen.go:226`, filters by type, not prefix), so teach it to skip
  `NumKinds` and keep its sync test green. Pin the length both ways:
  `var _ [len(arms) - int(reflection.NumKinds)]struct{}` and the reverse. A new kind then fails to build until the table and every generator have it.
- **Order is pinned by a test.** The compiler cannot check the table order: a test sends a bare node of each kind
  through a recording generator and asserts the called method is the kind's name (`KindTuple` → `Tuple`).
- **`typeprint.Print(w, n)` is the single entry**, replacing `typeExpr`: deref, `Reference`, enter (`BackEdge` when
  already on the path), `Format`, the table, `Meta`.

`Walk` holds what every output shares today in `printContext` (`print.go:31-66`): `resolve` / deref, the `walking`
path with `enter` (`print.go:90-103`) and `innerCycle`, `rootID`, the format import needs (TF, TFT, TypeFormat),
plus the generator. Move with it: placeholders `DeclRef` / `ReplaceDeclRefs` / `DeclRefKeys` (`printdecl.go:92-132`)
and the module keys (`:499-509`); `wrapForSuffix`, `readonlyPrefix`, `templateLiteralText`, `tupleMembers`
(`print.go:595`), `structuralParts`; a raw `Members(w, node)` (deref, statics dropped, no filtering). Each
generator filters members itself (DataOnly drops, wire drops, sort), so no mode leaks back into shared code.
Callers switch to the new names directly, no alias left behind.

### The generators

| Generator | Lives in | Replaces | Notes |
| --- | --- | --- | --- |
| `sourceTypeGen` | `convert` | flag-less `printContext` | `mion convert` type target and builders escape text |
| `declGen` | `convert` | `NewDeclPrinter` flags | `mion api-types`; keeps `scanner.IsValidIdentifier` uses (`printdecl.go:207`, `:345`, `:374`) |
| `dataOnlyGen` | `convert` | `NewTypeModulePrinter` flags | `T_<id>`, same projection as the DataOnly functions |
| `cloneWireGen` | `cachegen/typefunctions`, beside `json_prepare_clone.go` | `NewWireTypeModulePrinter` + `WireHooksFor` | `W_<id>`; calls `buildFlatLayout` (`union_flat_layout.go:120`) and `absentMarkerOf` (`absent_marker.go:126`) itself |

`cloneWireGen` takes the same render options as the clone encoder (`FixedTuples`, and the scriptc option once that
PR is in) through the same `EmitContext` shape `WireHooksFor` builds today (`json_schema_doc.go:42-54`), so the type
and the encoder read one decision. Its bodies that copy `dataOnlyGen` call the same free functions, which keeps
the `W_ == T_` alias check in `typemodules.go:102-115` working.

### How recursion closes

Each output keeps its policy, now one method each:

- **`sourceTypeGen.Reference`** = `declRef` (`print.go:115-169`): a self back-edge prints `selfName`, another
  declaration prints its name; inside escape text (`selfName` empty) a back-edge refuses and sets `escapeCycle`, which
  makes `printDecl` fall back to the lazy pair (`print.go:312`, `printLazyPair` `:345`). `reaches`,
  `recordAliasWouldCycle` (`printtype.go:39`) and `selfLandsInEagerTupleSlot` stay in `convert`.
- **`declGen.Reference`** = `aliasRef` + `isRecursiveShape` (`printdecl.go:197`, `:232`): a recursive shape becomes a
  named alias declaration; classes and enums close by name (`classRef`, `enumRef`). `TypeToString` still clears
  `rootID` for a recursive root (`printdecl.go:172`).
- **`dataOnlyGen` / `cloneWireGen` `.Reference`** = the reference-children placeholder (`printtype.go:84-89`): every
  node below the root that gets its own module (`typeModuleWorthy`, `printdecl.go:512`) prints as `t:<id>` /
  `w:<id>`, so recursion closes through module imports. A cycle through a platform `Map` / `Set` with no module
  node stays refused, as today.
- **`BackEdge`** everywhere = `anonymousCycleDiag` (`print.go:107`).

### Migration order

Each step is its own commit, keeps every test below green, and changes no output byte.

0. **Differential test first** (temporary, in `compiler/resolver`, which imports both `convert` and `typefunctions`).
   Before the change, snapshot the old printer as a frozen copy under `_test.go`; print every case with old and new
   for all four outputs, `fixedTuples` on and off, real encoder decisions. Compare text, diagnostics, import needs,
   the `DeclPrinter` declaration `order` (it drives the `$n` suffixes from `claim`), `escapeCycle`, `innerCycle`.
   Cases: `testfixtures` F1..F17, the sources of `convert/circular_test.go` and `convert/roundtrip_test.go`, and the
   `randomDeclFile` generator (`convert/printdecl_fuzz_test.go`) plus the atom generator
   (`convert/fuzz_atoms_test.go`) over their seeds.
1. **Create `typeprint`**: interface, `Walk`, table, the order / no-embedding / length checks, moved helpers. During
   migration `printContext` holds one `Generator` chosen once from its flags; `typeExprCore` calls the generator for
   migrated kinds and keeps its old arm for the rest. The printers take the generator in their constructors
   (`NewWireTypeModulePrinter(resolve, gen)`), so `convert` never imports `typefunctions`.
2. **Atoms**: Never to Undefined, Regexp, Literal, TemplateLiteral, Enum.
3. **Array, Promise, Class natives** (Date, URL, Map, Set, Temporal, RegExp, non-serializable).
4. **Objects, classes, members** (riskiest: DataOnly drops, wire drops, declaration modifiers and accessors,
   `objectMembers` `print.go:850-947`, `isNonDataMember` `:1033`, index signatures `printtype.go:821-852`).
5. **Tuples and functions**: `cloneWireGen.Tuple` calls `absentMarkerOf` directly (was `wireFixedTupleText`,
   `printtype.go:515-538`).
6. **Unions**: `cloneWireGen.Union` calls `buildFlatLayout` directly (was `UnionLayout` hook +
   `wireUnionEnvelopeText`, `printtype.go:373-377`, `:540-595`).
7. **Recursion and the entry**: `Reference`, `BackEdge`, `Format`, `Meta`; `typeExpr` becomes `typeprint.Print`.
8. **Move the wire generator** to `typefunctions`; `resolver/typemodules.go:12-13` builds it with
   `typefunctions.NewCloneWireTypeGen(resolve, opts)`.
9. **Delete** what is listed below, then the differential test and its frozen copy.

Byte parity is the goal for `mion convert` and `mion api-types`. A difference the differential test finds is either
a bug in the new code or a bug in the old one: for the second, fix it in its own commit with its own test, name it
in the PR, and update the frozen copy in that same commit. None is known today.

### What gets deleted

- `printFlags` and every flag (`print.go:68-86`, and `flagsWireNonDataNull` if merged), `printContext.flags` /
  `wireHooks` (`print.go:62`, `:65`), `DeclPrinter.flags` / `wireHooks` (`printdecl.go:76-77`), `NonDataAsNull`.
- `WireHooksFor` (`json_schema_doc.go:41-55`), `wireFixedTupleText`, `wireUnionEnvelopeText`, `wireMergedPropText`.
- The kind half of `TestPrinters_EveryKindHasAnArm` (`print_coverage_test.go:270`): the compiler now proves an arm
  exists. Keep a per-output table of which kinds print and which refuse: that is behavior, not coverage.

What stays:

- `TestPrintersCoverRunType`: it covers `RunType` fields, not kinds.
- `schemadoc.WireHooks` and `UnionWireLayout`, still used by the JSON-Schema document (`json_schema_doc.go:36`,
  `wireHooksForContext` `:57`) and `convert/schemadocprobe.go:42`.
- The builders printer (`printbuilder.go`): its own dispatch, a value printer, not a type.

`ts-go-runtypes/AGENTS.md` "Every Go walk is a visitor": the line "A mode = a flag checked inside an arm ... Model:
`printFlags`" becomes "An output = its own `typeprint.Generator`, one method per kind"; update the model list
(`typeExprCore` → `typeprint.Print`) and the coverage-test list.

### How `C_<id>` plugs in afterwards

The compact work adds `compactWireGen` beside `json_compact.go`, reading `collectCompactDeclaredSlots`
(`json_compact.go:173`), `absentMarkerOf` and `buildCompactFlatLayout` / `compactPositionalNeedsEnvelope`
(`union_flat_compact.go:68`, `:90`). Its `ObjectLiteral` and `Class` methods print the positional tuple, `Union`
the compact layout, every other method calls the same free function as `cloneWireGen`. Its `Reference` prints `c:<id>`
placeholders. No new flag, no new hook. Not part of this change.

## Tests

- New, in `typeprint`: table order test, length both ways (compile time), no-embedding test, one test per
  shared helper moved.
- Temporary differential test (step 0), removed in step 9.
- Kept green at every step, unchanged:
  - `convert`: `TestPrinters_EveryKindHasAnArm` (until step 9 reshapes it), `TestPrintersCoverRunType`,
    `TestDeclPrinter_*` (`printdecl_test.go`), `TestTypeModulePrinter_*` and `TestWireTypeModulePrinter_*`
    (`printdecl_typemodule_test.go:73-273`), `TestChain_*` (`roundtrip_test.go`), `circular_test.go`,
    `TestFuzz_DeclPrint`, `TestFuzz_AtomChain`, the schema-document corpus golden (`convert/testdata`).
  - `compiler/apitypes`: `TestOutside_*`, `parity_test.go` (`assertIDParity`), `TestFuzz_ApiTypesTrim`.
  - `compiler/resolver`: `TestTypedEmit_*` (`typed_emit_test.go:228-363`).
  - JS: `pnpm test`, including `packages/run-types/test/fuzz/type/typedEmitFuzz.*` and the convert lane
    `packages/run-types/test/fuzz/convert/convertFuzz.integration.test.ts`.
- New wire test, in `typefunctions`: for each union shape and tuple shape in `json_tuple_wire_test.go` /
  `union_flat_layout_test.go`, the `W_<id>` text and the encoder's output come from the same layout call.

## Docs

None on the website, because no printed type or generated module changes. Agent docs: the
`ts-go-runtypes/AGENTS.md` rule rewording above.

## Fuzzing

The differential test is the oracle: old printer vs new over the existing fuzz generators (`randomDeclFile`, the atom
generator), all four outputs. Run it long once before step 9 (`MION_FUZZ_ITER=2000`, several `MION_FUZZ_SEED`
values) and record the seeds and count in this spec. Any mismatch is a step-0 rule case.

## Out of scope

- The compact `C_<id>` generator itself.
- Turning the JSON-Schema document renderer (`schemadoc/render.go`) or the builders printer into a `Generator`.
- Any change to what a type prints: a behavior change found here is a bug fix commit, not a redesign.

## Done when

- Four generators behind `typeprint.Generator`; a missing kind method or a new reflection kind fails to build.
- No `printFlags`, no `WireHooksFor`; the wire generator sits beside the clone encoder and reads its layout directly.
- `mion convert`, `mion api-types`, `T_<id>` and `W_<id>` output byte-identical (or each difference named as a fixed
  bug), the differential test passed a long soak and is deleted, every test above green, CI green.
- `ts-go-runtypes/AGENTS.md` describes the new rule.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Outcome

Built on `claude/type-generators-per-wire-form`, one commit per step.

Differential result per step (temporary recorder over every `setupConvert` source in `convert` tests, all four
outputs, wire with `fixedTuples` and scriptc on and off; 378 recorded sets compared against the step-0 baseline):

| Step | Result |
| --- | --- |
| 1 typeprint package | identical |
| 2 atoms, literals, template literals, enums, format brands | identical |
| 3 arrays, promises, native classes | identical |
| 4 objects, class bodies, members | identical |
| 5 tuples, functions, their members | identical |
| 6 unions; the flagged kind switch removed | identical |
| 7 Reference, BackEdge, Meta per generator | identical |
| 8 wire generator moved to `typefunctions` | identical |
| 9 flags and `WireHooksFor` deleted | identical (recorded before the recorder was deleted) |

Long soak: `TestFuzz_DeclPrint` and `TestFuzz_AtomChain` at `MION_FUZZ_ITER=2000`, the recorder on, a test binary
built on `main` against one built after step 9. Seed 101: all 9995 recorded sets identical. Seed 202: the `main`
run stopped at its time limit after 7768 sets; every set both runs recorded is identical (1877 sets). Seed 303
was not run: one seed takes about an hour per binary on the build host.

Deviations from the plan:

- The differential test is a recorder (env `MION_PRINT_PARITY`) in `convert`, diffed against a baseline recorded on
  `main`, not a frozen copy in `compiler/resolver`: same oracle, no copy of the old printer to keep compiling.
- `Format` moved with the atoms (step 2), not step 7: a kind leaving the flagged switch would have skipped it.
- `typeprint.Print` clears the member container, so a member kind reached as a type still refuses. Container rules
  (admit, sort, wire readonly drop, index widening) live in each generator's `shape` method.
- `typeExpr` stays as a two-line adapter turning a `typeprint` refusal into a `convert` diagnostic.
- The data-shape helpers both `T_` and `W_` print through (`CollectShape`, `ObjectText`, `MemberTexts`,
  `DataPropertyText`, `ClassDataText`, `TupleText`, `UnionText`) live in `typeprint` (`shape.go`, `composites.go`),
  so the `W_ == T_` alias check keeps working. `CollectShape` replaces the planned raw `Members`.
- `recordAliasWouldCycle` moved into `typeprint` (`shape.go`) with the object text that asks it, instead of
  staying in `convert`. `structuralParts` stayed in `convert`: the builders printer shares it and it returns
  `convert` diagnostics.
- The wire generator is `typefunctions.CloneWireTypeGen` (exported: the resolver builds it). The scriptc PR had
  merged: its `flagsWireNonDataNull` became the generator's `nonDataNull`, set from `RenderOpts.Scriptc`.
- The wire flags and `NewWireTypeModulePrinter` went in step 8, as nothing read them once the generator moved.
- `printFlags` became a generator constructor each printer passes to `startWalk`. The kind half of
  `TestPrinters_EveryKindHasAnArm` became `TestPrinters_PrintOrRefuseEachKind`; the wire twin is
  `TestCloneWireTypeGen_PrintsOrRefusesEachKind`.
- `TestPrinters_PrintOrRefuseEachKind` checks the `mion convert` type generator too, through a test-only
  `SourceTypeText` (`convert/export_test.go`).
- Wire tests built on fake `WireHooks` were replaced by tests over the real `buildFlatLayout` and `absentMarkerOf`
  (`typefunctions/json_wire_type_test.go`).

Finding, filed in this PR as `docs/todos/static-member-id-unstable.md`: a static class member's type id differs
between runs (the recorder skipped static nodes to stay deterministic).
