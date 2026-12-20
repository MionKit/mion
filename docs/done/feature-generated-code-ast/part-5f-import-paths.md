---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 5f: import paths are spelled when a file is written

## Size

`complex`: one PR that crosses areas: the module renderer, the source rewrite, the resolver's write paths, the
`mion compile` lanes, the wire protocol (one field changes shape) and the program loader (the second compile program
must not see the gen dir). No emitter family and no node type is touched.

Final: complex, as planned: one new package and one new program loader view, across the renderer, the source
rewrite, the resolver, the wire field and both compile lanes.

## Status

Done. Part 5f of the `feature-generated-code-ast` umbrella (phase B: nothing reads generated text back). Waits only for
part 1 (done, #858): the output comparison tool is its proof. It reads no node and touches no file under
`cachegen/typefunctions`, so it does not need phase A (parts 3x and 4) and runs beside part 3, not inside the phase B
order: it shares no file with any part 3 todo, part 4 or part 10. It shares `compiler/entrymodules/entrymodules.go`
(import line rendering) with 5c2 (type module imports) and 5e (the word scan in the typed header), so it must not run
beside those two; run beside part 3, it lands long before them. Independent of 5a1, 5a2, the 5b1 pieces, 5b2, 5c1a to
5c1c and 5d (5d, which holds the former 5g, touches `purefunctions/typedtext.go` and `purefnindex/artifact.go`; this
part touches `purefunctions/signature.go` and `module.go`). Stays one `complex` PR (coordinator C24).

## Todo check (2026-12-20)

No change: no commit on `main` since this plan (77389cb). Re-checked on `main`: the five regexes and their callers
(generate, batch transport, bundled API, pure fn artifact, the plugin's two modes, both compile lanes);
`Program.CommonSourceDirectory()` is public (the shim's `Program` is a type alias); the `tspath` shim has
`ResolvePath` and `GetRelativePathFromDirectory`. The new package is `pkg/compiler/importpath`; the hide option is
`program.Options.Hidden`, a file system view beside the overlay one.

## Problem

mion writes an import with a fake path first, then searches the finished text with regexes to swap in the real path.
Five regexes in the resolver's `relimports.go` do it:

| Fake path               | Where it is written                                                       | Becomes                    |
| ----------------------- | ------------------------------------------------------------------------- | -------------------------- |
| `from 'rtmod:/<b>.js'`  | generated modules (each dep, type module), the line added to a dev file   | `<outDir>/types/<b><ext>`  |
| `from 'rtsrc:/<abs>'`   | a typed pure fn module importing the developer's types (emitMode `ts`)    | path from that module      |
| `import 'rtrpc:/<f>'`   | appended to a file that creates the router                                | `<outDir>/rpc/<f>`         |
| `from 'rtapi:/<b>.js'`  | the line added to a file with a bundled API call                          | `<outDir>/api/<b>.js`      |
| `import 'rtapi:/<b>.js'`| appended to a file calling `initClient`                                   | `<outDir>/api/<b>.js`      |

What goes wrong:

- **A developer's own text is changed.** In the plugin's `'go'` transform mode, and in both `mion compile` lanes,
  the regexes run over the whole file, not just mion's line. A developer string `"from 'rtmod:/x.js'"` is rewritten.
  The `mion compile` TypeScript lane even runs them over files mion never rewrote.
- **The regexes only know one quote style and one syntax.** A project path holding a `'` is broken today: the
  module is written with `jsquote.Single` (`'rtsrc:/home/o\'neil/x.ts'`) and the `[^']+` capture stops at the escaped
  quote. A `mion compile` with CommonJS output keeps `require('rtmod:/x.js')` unrewritten, since the regex wants
  `from '`; Node cannot load it.
- **It is the pattern the umbrella removes**: the writer knew the import target and threw it away as text.

Who notices: nobody in the corpus today (no fixture hits the three cases above). The fix is structural: the import
target stays data until the file it goes into is written, and is spelled once, right.

## Context

### How it works today

- **Generated modules.** The module renderer (`entrymodules.RenderGrouped`) writes every import with a fake path:
  a dep entry or a type module as `rtmod:/<basename>.js`, a typed pure fn's developer type as `rtsrc:/<abs path>`
  (the signature reader stores it as `TypeImport.Spec`, a string). The same render serves two consumers:
  - **The wire** (`OpDump`, `OpScanFiles` with `IncludeEntryModules`): the fake paths stay. Hosts with no files
    (the playground, the fuzz harness, devtools tests) serve modules by those ids. This spelling is legitimate and
    stays: it is the virtual spelling, not a placeholder, once nothing replaces it.
  - **Disk.** Four writers relativize after rendering: generate (under `<genDir>/types`, both regexes), the batch
    transport (under `<genDir>/rpc`, both), the bundled API (under `<genDir>/api/types`, `rtmod` only) and the pure fn
    artifact (`mion-pure-fns/`, `rtmod` only). A module's deps are siblings under the same root, so
    `rtmod:/x` from module `fns/val` becomes `../x<ext>` (plain path arithmetic). A type source becomes relative to
    the module's own directory; one that cannot be related stays absolute.
- **The line added to a developer's file.** The source rewrite (`sourcerewrite`) builds one import block, a single
  physical line (the source map relies on it), from the sites' entry modules and the replacements' `ImportFrom`
  (pure fns `rtmod:/pf/…`, class handlers `rtmod:/h/<id>.js`, bundled API sites `rtapi:/s/<id>.js`). Statements are
  sorted by their fake specifier. Two more lines are appended by replacements as plain `Text`: the batch import
  (`import 'rtrpc:/…'`) and the API lane import (`import 'rtapi:/lane.js'`). Then three lanes:
  - **Plugin (`transformRelative`, always on in the devtools plugin).** The rewritten file is what the bundler loads
    in place of the source, so paths are relative to the source file. `'edits'` mode relativizes the import block
    only; `'go'` mode the whole rewritten file. The two appended lines are already spelled when built (they check
    the same option).
  - **Virtual (`transformRelative` off, not compile)**: tests, the inline test lane, the transform-wire bench. Fake
    paths go out as they are.
  - **`mion compile`.** Transform runs with `transformRelative` off. The JS lane overlays the rewritten files into a
    second program, lets tsgo emit, then relativizes every emitted `.js` against its output path (known only after
    emit). The TypeScript lane writes each project source to `<outDir>/<path below the source root>` and relativizes
    every one of them, rewritten or not.
- **The relative-path helpers themselves are plain path arithmetic**, no text search: from a user file to
  `<genDir>/types|rpc|api`, between siblings of one root, `./` prefixing (careful with dot folders: `.mion/x.js` is
  bare until prefixed). Some write paths already spell directly with them: the bundled API's method and site
  modules, the batch table module, and the class registration type import.

### Facts gathered (each with how to re-check)

- **Sort order is by the fake specifier.** The import block sorts statements by specifier, so the order must keep
  using the fake spelling as its key. Spelled paths sort the same in every case we found (`rtapi` < `rtmod` like
  `…/api/` < `…/types/`), but "the same by construction" beats "the same by luck": sort on the virtual spelling,
  print the spelled one. Re-check: the block builder in `sourcerewrite/transform.go` sorts `bySpecifier` keys.
- **Pure fn type-import lines sort by text, but the alias decides.** Each line is
  `import type * as <alias> from '<spec>'`, one per alias, so the alias (`T$<hash>`) orders them and the spelling never
  does.
- **A type alias is a hash of the fake spelling.** `TypeAlias("rtsrc:/<abs>#<public>")` names the namespace import in
  the module and in the signature text. The alias must keep that exact key or every typed pure fn module changes.
  Re-check: `aliasSpec` in `purefunctions/signature.go`; `signature_test.go` asserts the key.
- **The bundled API and the pure fn artifact never hold a type source import.** The bundled API render forces
  `EmitFunctions` (no typed signature) and the artifact renders untyped, so no `rtsrc:` reaches them today. Giving
  them the same on-disk speller as generate changes no byte. Re-check: `apigen.go` sets `renderOpts.EmitMode`;
  `render.go` calls `RenderGrouped(…, false)`.
- **The pure fn artifact index stores public package specifiers only** (`ArtifactTypeImport.Spec` is
  `TypeImport.Public`), and no disk cache row stores a signature. No `FormatVersion` bump.
- **No consumer reads `Replacement.importFrom` from the wire.** `protocol.ts` declares it; only
  `pure-fns-cache.test.ts` asserts on it. The sourcerewrite golden fixtures (`testdata/*.json`, made by
  `cmd/gen-sourcerewrite-fixtures`) carry it as JSON and are read back by Go tests.
- **The typed header's word scan sees import lines.** `withTypedHeader` scans the whole module text, imports
  included. Today it sees fake paths; after this part, spelled ones. A relative path keeps every word of the target
  except the directories shared with the module's own path, so the scan can only differ when such a shared directory
  is named like a run-types type (`/home/RTUtils/…`). Not in any corpus; 5e removes the scan.
- **Output comparison covers `mion compile` (both lanes) and the generated modules, every emit mode, not the plugin
  lane.** The plugin lane is proven by the devtools tests that pin relative import blocks (transform modes,
  module mode, the vite builds for batches and bundled API) plus the Go transform tests. Re-check:
  `.agents/docs/output-compare.md`; `scripts/core/output-compare.mjs` runs `mion compile` with `outDir: ./out`,
  gen dir outside the program.

### Decisions this plan relies on

- The owner's rule: no regex or text search to read or change source code, generated or handwritten.
- Phase B rule: output byte for byte the same; part 1's tool is the proof, full run after the final rebase.
- Umbrella: "imports kept as data, the path spelled when the file is written". The same module is served with its
  virtual paths on the wire, so a module's imports stay data until the render knows where it goes.
- Umbrella, left open for this part: "`mion compile` writes relative to the output file, known only after tsgo's
  emit in the JS lane. Find the output path first, or keep the import as data across the emit." Settled below:
  find the output path first.

## Blockers

1. **The output path of the compile JS lane is known only after emit.** Solution: compute it before the transform
   with tsgo's own rule: `outDir` plus the file's path below the program's common source directory, beside the
   source when `outDir` is unset. The first program gives both (`Program.CommonSourceDirectory()` is a public method
   of the shimmed program type; the path helpers `ResolvePath` and `GetRelativePathFromDirectory` are in the
   `tspath` shim). No patch: tsgo's `outputpaths` package is not shimmed and is not needed. A guard after emit: every
   rewritten file's predicted output path (compared without extension) must be among the emitted files, else an
   internal error naming both paths. A wrong guess then fails loud instead of writing a wrong relative path.
   Found while building: with a tsconfig, tsgo's common source directory is `rootDir`, else the config's own
   directory, whatever files the program loads. So the first program's answer always holds for the second.
   Also found: the guard checks only sources tsgo emits (not a declaration file, not an installed package's file, not
   JS under `noEmitForJsFiles`), and does not run under `emitDeclarationOnly`.
   Rejected:
   - Keep the fake path across emit, then edit the emitted JS through its AST (find import declarations whose
     specifier is a fake path). It keeps a placeholder in the pipeline, re-parses every rewritten output, and still
     misses CommonJS (`require`) unless it grows a second shape.
   - Locate the import line in the emitted JS through tsgo's source map. Source maps can be off, and it is
     position surgery on text.
   - Re-implement tsgo's common-directory logic in mion. The program already computes it.
2. **The second compile program would now resolve the spelled path.** Today the overlaid program sees
   `rtmod:/x.js`, which never resolves. A real relative path, spelled for the output location but resolved from the
   source location, often lands on the real gen file (`src/a.ts` → `dist/a.js`, spelled `../.mion/types/x.js`, read
   from `src/` it is `.mion/types/x.js`, which exists). Then:
   - with `allowJs`, tsgo pulls the gen modules into the program; outside `rootDir`, tsgo then skips the whole emit.
   A `.ts` module left in the gen dir by an earlier `ts`-mode build cannot do this: generate prunes the other
   extension in `types`, `rpc` and `api` before the transform runs.
   Solution: the second program does not see any file under the gen dir that the first program did not load. A
   program loader option hides them (file exists, read and directory listing answer as if absent). The second
   program then loads exactly the files it loads today, and the spelled imports stay unresolved, as the fake ones are.
   Files the first program loads from the gen dir stay visible, and so do the config's own root files under it (a
   tsconfig `include` matching a non-dot gen dir lists the modules a fresh build just wrote, which the first program
   never saw), so that case keeps today's output too. Only code files (TS and JS extensions) are hidden: a
   `package.json` under the gen dir stays readable, even with the gen dir set to the project itself. Rejected: `noResolve` (drops files reached only by import); checking file sets
   and failing (breaks `allowJs` projects that work today).
3. **`Replacement.ImportFrom` is a string on the wire and in golden fixtures.** It must become data (root: types or
   api, plus the basename). Solution: a small target type with its own JSON object form
   (`{"root": "types", "path": "pf/@acme/app/a/foo"}`); fixtures regenerated by their generator command (their
   expected code does not change, they use the virtual spelling); `protocol.ts`'s field type and the one devtools test
   follow. Rejected: marshal the target to its fake string and parse it back on decode. That is reading a placeholder
   back, the thing this part removes.
4. **The type alias hash.** Solution in the facts above: `TypeImport` keeps the target as data (a project file path, or
   a package specifier) and the alias keeps its old key, built from the virtual spelling.
5. **Wire modules must keep their bytes.** Solution: the renderer takes the speller as a parameter; wire callers pass
   the virtual one. Nothing on the wire changes except `importFrom`'s shape (blocker 3).
6. **Two inputs change on purpose, outside the corpus.** A developer's own text holding a fake path is no longer
   rewritten (the umbrella's Done when asks exactly this), and a project path with a quote is now spelled and quoted
   correctly. CommonJS output of `mion compile` gets the real path instead of `rtmod:/`. Each gets a test. Accepted
   (coordinator C24), see the end of Design.

No other blocker found. Checked: no emitter body writes a fake path (only the renderer, the source rewrite, the
pure fn and class handler replacements, the bundled API replacements and the two appended lines do); no disk cache
row holds a specifier; the devtools plugin has no JS-side path rewriting (only the generated constants); the WASM
binary and the playground use the virtual lane.

## Design

### End state

- **An import target is data.** A small leaf package (no mion dependency but `constants`) owns:
  - the target: which root (`types`, `rpc`, `api`) and the path below it; a project source file for a typed pure fn's
    type import;
  - its virtual spelling (`rtmod:/…`, `rtrpc:/…`, `rtapi:/…`, `rtsrc:/…`), used by the wire, by the virtual lane and as
    the sort and hash key;
  - the relative-path helpers moved from `relimports.go` unchanged (the arithmetic, the `./` prefix, the fallbacks);
  - two spellers: **virtual**, and **on disk** (given the root directory a module is written into and the module
    extension). A per-file speller for a developer's file: **at a path** (the file's written location, the gen dir
    and the extension), falling back to the virtual spelling exactly where today's code keeps the fake path (paths
    that cannot be related).
  `protocol` uses the target type for `Replacement.ImportFrom`.
- **The module renderer takes a speller.** Every import line it writes (dep entries, type modules, class data and
  handler modules, typed pure fn type imports) asks the speller. `TypeImport` holds the target, not text.
  `collectEntryModules` passes it through. Wire callers pass virtual; generate passes on disk at `<genDir>/types`, the
  batch transport at `<genDir>/rpc`, the bundled API at `<genDir>/api/types` (extension `.js`, as today), the pure fn
  artifact with `.js`.
- **The import block takes a speller.** The source rewrite keys statements by the target's virtual spelling (dedupe
  and sort, unchanged) and prints the spelled path. The two appended lines (batch, API lane) are built with the same
  per-file speller.
- **The session knows where each rewritten file is written.** Three cases, chosen once per session:
  - `transformRelative` (the plugin): at the source file itself;
  - a written-location function given in-process by `mion compile` (`resolver.Options.WrittenAt`, Go only, no CLI
    flag): at the mapped output path;
  - neither: virtual.
  The existing `--transform-relative` flag and option stay as they are.
- **`mion compile`** gives the resolver the written-location function before `resolver.New`:
  - TypeScript lane: `<outDir>/<path below the source root>` (the same two directories it already computes before
    the scan). It then writes every source as the transform returned it, or untouched; no pass over any text.
  - JS lane: tsgo's rule (blocker 1), from the first program. The second program hides the gen dir files the first
    did not load (blocker 2). The emitted `.js` is written as tsgo returns it. The guard checks predicted paths.
- **Gone:** the five regexes, `relativizeModuleImports`, `relativizeTypeSources`, `relativizeUserImports`,
  `RelativizeUserImports` and `relimports.go` itself; the "relativize later" branches in the compile lanes and the
  two `TransformRelative` checks in the appended-line builders (they ask the speller). The resolver no longer imports
  `regexp`.
- **Comments and constants follow**: the scheme constants describe a virtual spelling for hosts that serve modules
  by id, not something "the resolver relativizes"; the same for `apimeta`'s replacements comment, the
  `sourcerewrite` edits comment, the protocol's `ImportBlock` comment, `resolver-client.ts`'s `transformRelative`
  comment (batchcompile is no longer a virtual lane), the compile package doc, and `purefnindex/AGENTS.md`'s
  "relativized" line. The TS constants file is regenerated by its generator if its header comment changes.

### Stages (each leaves the tree working)

1. **The target package**: type, virtual spelling, spellers, the moved path helpers. Port today's
   `relimports_test.go` cases to the spellers (siblings, dot folders, `.ts` extension, a file beside the output root,
   an unrelatable type source staying absolute).
2. **Generated modules spelled at render.** Renderer and `TypeImport` take data; the four disk writers and the wire
   callers pass their speller; the two module regexes and their functions go. Quick comparison
   (`--quick`) must say SAME.
3. **The developer-file line spelled at build.** `Replacement.ImportFrom` becomes a target (JSON object, fixtures
   regenerated, `protocol.ts` and the devtools test follow); the import block and the appended lines use the
   session's per-file speller; the plugin's two relativize calls go.
4. **`mion compile`.** Written-location function for both lanes; the hidden gen dir for the second program; the guard;
   `RelativizeUserImports`, its three regexes and `relimports.go` go.
5. **Contract test, comments, docs.** A Go test parses the non-test files of `compiler/resolver`,
   `compiler/sourcerewrite`, `compiler/batchcompile` and the new package (imports only) and fails if one imports
   `regexp`. The umbrella's final contract test extends this list later (`typefunctions`, `entrymodules` once 5e
   lands). Then the full output comparison after the final rebase, pasted in the PR.

### Decided (coordinator C24)

The outside-the-corpus changes in blocker 6 are accepted, all three: a fake path in a developer's own text is no
longer rewritten, a project path with a `'` is spelled right, and the CommonJS compile gets the real path. Each is
named in the PR. They only touch inputs that are broken or surprising today (a developer's text rewritten by mion, a
quote in a path producing a broken import, CommonJS output pointing at `rtmod:/`), the corpus stays byte for byte the
same, and each gets a test that pins the new behavior.

## Tests

- **Go unit, the target package**: each speller per root; the virtual spelling equals today's constants
  concatenation; on-disk sibling paths (`fns/val` → `../t/x.ts`), dot-folder gen dir (`./.mion/types/x.js`), a user
  file beside the output root, the unrelatable fallback (virtual for user files, absolute for type sources), a project
  path with a `'` quoted correctly, and quoted so at each writer (import block, API lane import, batch import).
- **Go, renderer**: one typed pure fn module rendered virtual and on disk; the alias identical in both; the type
  import is relative from the module's directory.
- **Go, source rewrite**: the import block with the virtual speller equals the golden fixtures as regenerated (no
  `expectedCode` changes); with an at-path speller, block order equals the virtual block's order (mixed `types` and
  `api` targets, a `pf/` bundle next to a plain entry).
- **Go, resolver transform**: `'go'` and `'edits'` modes produce the same spelled block; a developer string holding
  `"from 'rtmod:/x.js'"` comes out unchanged in `'go'` mode (fails today).
- **Go, `mion compile`** (existing compile test harness):
  - JS lane with `outDir` and a source root at the same depth: emitted import paths equal today's (pin the
    current string first, then convert); a developer string holding a fake path comes out unchanged; a twin with
    the reflection call shape;
  - JS lane with `allowJs: true` and `rootDir: "src"`: no gen module emitted, output layout unchanged (fails with the
    hiding removed: tsgo skips the emit);
  - JS lane whose tsconfig includes a non-dot gen dir: on a fresh build the modules generate wrote are still emitted
    (fails when the config's own root files are hidden);
  - TypeScript lane: a source mion did not rewrite is written byte for byte as read, even holding a fake path (the
    existing TypeScript tree test's untouched file);
  - CommonJS output gets a real path in `require(…)` (C24);
  - the guard: a wrong prediction fails with both paths named (a unit test of the check); a rewritten file of an
    installed package, which tsgo never emits, is not checked.
- **Go, hidden view**: listing, existence, read, `Stat` and `WalkDir` answer as if hidden files were absent; a
  `package.json` stays readable.
- **Go, bundled API**: the modules written under `api/` import no virtual spelling.
- **Go, contract**: no `regexp` import in the packages listed in stage 5.
- **devtools**: the existing transform-mode, module-mode, batch and bundled API build tests pass unchanged (plugin
  lane proof); `pure-fns-cache.test.ts` reads the new `importFrom` shape.
- **Output comparison**: full run after the final rebase: `SAME`, every emit mode, both compile lanes, warm equal cold.
- No marker API change; the compile import-path test still pairs both `getRunTypeId` call shapes.

## Docs

Docs: none, because output and user-facing behavior stay the same (the three outside-corpus cases are fixes with no
page describing the old behavior). Only source comments and one package `AGENTS.md` line change (Design).

## Fuzzing

None: a chore. The cheap oracle exists already as the output comparison (old vs new generator, same inputs).

## Out of scope

- The word scan in the typed module header (`withTypedHeader`): part 5e.
- Which type modules a function imports (the `*RefsIn` scans): part 5c2.
- Text read back by the pure fn signature on the artifact side (`artifactSignature` replaces alias text in a
  signature with `strings.ReplaceAll`): not a path; it joins 5d (coordinator C24).
- Type names written as placeholders in source conversion and API types: part 10.
- Making `mion compile` support CommonJS in general (anything beyond spelling the path): nobody; only the path is in
  scope.
- Class registration type imports, the bundled API method and site modules, the batch table: already spelled
  directly; they only move to the shared helpers.

## Limits

- The virtual spelling stays on the wire and in the virtual lane: hosts that serve modules by id need it. It is a
  spelling now, never replaced afterward.
- The compile JS lane predicts tsgo's output path; a tsgo change to that rule fails the guard (loud), it never writes a
  wrong path.
- Files the first compile program loads from inside the gen dir, and the config's own root files there, stay visible
  to the second one, as today; a project that includes its own gen dir in its sources keeps today's (odd) emit of
  those files.

## Done when

- No regex, `strings` search or other text scan spells an import path anywhere: generated modules, the line added to a
  developer's file, both `mion compile` lanes. `relimports.go` and its five regexes are gone, and the contract test
  pins `regexp` out of `compiler/resolver`, `compiler/sourcerewrite`, `compiler/batchcompile` and the new package.
- A developer's file is changed only where mion edits it: a developer's own text holding a fake path survives every
  lane.
- The wire still carries the virtual spelling for modules; `importFrom` is data.
- The second compile program loads the same files as today; the `allowJs` and included-gen-dir tests pin it.
- The full output comparison says `SAME` after the final rebase; devtools tests pass unchanged except the
  `importFrom` shape.
- The three accepted changes of blocker 6 (C24) are in place, each with a test and named in the PR.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
