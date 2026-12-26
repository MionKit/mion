# ts-go-runtypes (the Go resolver)

Side-channel type resolver behind `RunTypes/*`. JS packages are the only public surface.

- Compiler-driven: reaches tsgo's checker via the `oxc-project/tsgolint` shim, answers call-site type queries.
- Go ≥ 1.26 (enforced by [go.mod](go.mod)). Tests: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`.

## Test seam with JS

- Vite plugin tests spawn `mion-bin/mion` → MUST be built before `pnpm test` (root `pretest` does it).
  See [SETUP.md → Build](../SETUP.md#build). After a Go edit: rebuild it before re-running JS plugin tests.
- Go-only tests need no binary, but DO read built marker dist `packages/run-types/dist`; `check:builds` covers both.

## ⚠️ Every walk over kinds is a visitor (giant switch), and a test proves it reaches every node

- Visitor = ONE function named `...Visitor`, its body one `switch` on the kind: every kind, no `default`,
  `panic("unreachable")` after. Never an interface with one method per kind (the textbook visitor).
- Trivial kind → inside its `case`; kinds sharing an answer share one `case` line. Others → a named fn, TS-style
  (`emitObjectValidate`, `valueOfUnion`). Model: `valueNonDataVisitor` (pkg/reflection/value_nondata.go).
- Only a visitor's name ends in `Visitor`. No switch rule: a yes/no "one of these few kinds?" (`isObjectLikeKind`),
  a root-only family visiting no node (classSerializerReg, jsonSchema), tsgo trees (`ForEachChild` + one switch).
- One-node helper whose fallback answers kinds it never names → lists every kind (shared `case` lines), same name.
- Each node enters through its front door (resolves refs, guards cycles, may pre-answer the whole subtree, e.g.
  non-data): `typefunctions.Walker` (runs `EmitVisitor`, then the family's `EmitConstraints`: format, contains, key
  patterns), `typeprint.Print`, `reflection.CheckWalk` (checks; `jsonKindsVisitor` is the exception: no guard;
  recursion ends in `unionKindsOf`). No kind test before the switch.
- A variant (strict, bare, fixed tuples) → an option field read inside a `case`. Another output → its own
  visitor. Never a type test on the emitter, never a nil-field check.
- Kind-blind graph question → `reflection.WalkGraph` / `EachRefSlot` callback; one switching on kind = a visitor.
  Never a hand-picked `range node.Children`: [walk rule](pkg/reflection/AGENTS.md).
- Coverage test per walk: loops every kind, fails on a kind with no row (arm, refused, walked through) or a wrong row.
- Copy one: `TestPrinters_PrintOrRefuseEachKind` + `TestPrintersCoverRunType` (convert),
  `TestWireTypePrinters_PrintsOrRefusesEachKind` + `TestFamilyEmitters_EveryKindHasARow` (typefunctions),
  `TestNoopPredicates_EveryKindHasARow` (a check walk, typefunctions),
  `TestOutside_EveryTypeNodeKindHasARow` (apitypes), `TestEachRefSlot_CoversEveryChildSlot` (reflection).
- Break one row on purpose, watch the test fail, then trust it.
- TS walk: a `describe('<walk> every kind has a row')` (run-types: `expectKindRows`, `test/util/kindRows.ts`).
  [visitor-rows-contracts](../packages/devtools/test/visitor-rows-contracts.test.ts) fails a `...Visitor` without
  one; an exemption says what the walk is.
- Label = last line of the doc comment: `//mion:visitor <RowTest>` (a `...Visitor`), `//mion:every-kind <RowTest>`
  (one-node helper listing every kind), `//mion:kind-subset` (only some kinds, `default` allowed).
- Every switch on RunType kinds outside tests needs a label. In a `_test.go` file (test fake): optional, checked if set.
- `visitor` / `every-kind`: every kind, no `default`; the named `Test…` loops to `NumKinds` and reaches the function
  (its name, receiver type or the entry building its walk). Each `…_EveryKindHasARow` is named by a label.
- Package with a kind switch or a `...Visitor` → calls `visitorcontract.Check` from a test
  ([visitorcontract](pkg/testfixtures/visitorcontract/)). Its module guard fails a package that skips it.

## Directory map

- [cmd/](cmd/): resolver binary (`mion`, a few lines over [pkg/cli](pkg/cli/)), WASM twin (`mion-wasm`),
  `gen-*` / `extract-*` codegen commands (shared helpers: [pkg/codegen](pkg/codegen/)): fn-hashes, diag-catalog,
  ts-constants, builtin-purefn ids, run-type-kind, type-formats, plugin-keys, sourcerewrite-fixtures, fn-bodies.
- [pkg/](pkg/): pipeline packages (below). Our only writable Go tree besides `cmd/`. Importable by another module,
  with no stability promise across mion versions: a binary built on mion pins a tag.
- `go build` outputs ignored ([.gitignore](.gitignore)): extensionless file at module root or in `cmd/<x>/` = binary.
  Run every command from source (`go run ./cmd/<x>`). A committed binary fails the `check:tree` sweep.
- ⚠️ [third_party/](third_party/): `oxc-project/tsgolint` submodule (nests `microsoft/typescript-go`). OFF-LIMITS.
  - Never edit anything under it, tsgolint's `patches/` included. An approved change = a file in [patches/](patches/).
  - `git submodule update` discards local edits. `.gitmodules` `ignore = dirty` hides them from `git status`.
  - Pin bump = separate intentional commit on the submodule pointer. Link or shim test fails → `checker_shim.go`.
  - Change seems required → STOP, surface it. [Patching tsgolint](../SETUP.md#patching-tsgolints-typescript-go).
- [compiler/](pkg/compiler/): source transformers (program, marker, builders, comptimeargs, resolver,
  sourcerewrite, entrymodules, importpath, batchcompile).
- [cachegen/](pkg/cachegen/): cache generation (runtype, typefunctions, purefunctions, purefnindex, purefnids,
  operations, diskcache, hashid).
- [cli/](pkg/cli/): the `mion` command line (verbs, flags, the tsconfig plugin reader), `cli.Main`.
- [diagnostics/](pkg/diagnostics/): diagnostic catalog, one row per code with its text, shared by resolver and lint.
- [reflection/](pkg/reflection/): canonical RunType reflection model every stage shares
  (kinds, subkinds, families, schema checks, temporal registry, ref-slot walking).
- [protocol/](pkg/protocol/): Go ⇄ JS wire envelope (ops, Request/Response, scan sites, Site demand).
- Auxiliary, small, no cross-package state: `constants`, `jsquote`, `loops`, `testfixtures` (F1..F17), `textpos`.

## Area rules

- Whole-type rules: [reflection/AGENTS.md](pkg/reflection/AGENTS.md). Read before a rule over a whole type.
- Extension points (`cli.Main`, `cli.Extension`): [cli/AGENTS.md](pkg/cli/AGENTS.md). Read before adding a table or row.
- ⚠️ Pure fn id = SHIPPED body hash: [purefunctions/AGENTS.md](pkg/cachegen/purefunctions/AGENTS.md).
  Read before changing what an id is made of: ruled-out alternatives + counterexamples live there.
- Pure fns from installed packages: [purefnindex/AGENTS.md](pkg/cachegen/purefnindex/AGENTS.md).
  Read before touching the `mion-pure-fns/` artifact lane.
- JSON decoder guards, format error keys: [typefunctions/AGENTS.md](pkg/cachegen/typefunctions/AGENTS.md).
  Read before adding a decoder arm, format or format param.
- Diagnostic Levels: [diagnostics/AGENTS.md](pkg/diagnostics/AGENTS.md). Read before picking a code's Level.
- Platform classes, `URL`, readonly: [typeid/AGENTS.md](pkg/cachegen/runtype/typeid/AGENTS.md).
  Read before changing what counts as data or what enters a type id.
- Installed package types: [compiler/AGENTS.md](pkg/compiler/AGENTS.md). Read before reusing shipped ids or code.
- New or changed diagnostic or emit arm → run [add-diagnostic](../.agents/skills/add-diagnostic/SKILL.md).

## Marker test coverage rule

Every marker API test, Go ([pkg/](pkg/)) AND JS plugin ([packages/devtools/test/](../packages/devtools/test/)):
- MUST cover both `getRunTypeId` call shapes: static `getRunTypeId<T>()` (caller supplies T, no value)
  AND reflection `getRunTypeId(value)` (T inferred from the value).
- Paired tests, not parameterized. Natural shape per intent: `getRunTypeId<string>()` vs
  `const s: string = 'hello'; getRunTypeId(s);`. Both resolve to the same cache entry for equivalent T.
- ≥1 paired test per suite asserts hash equivalence of the two forms
  (`TestAtomic_FormEquivalence` in [atomic_test.go](pkg/compiler/resolver/atomic_test.go)).
