---
type: chore
spec: full-plan
size: medium
status: done
created: 2026-12-20
final-size: medium
---

# Generated code as nodes, part 5e: a typed module's run-types imports come from a record, not a word scan

## Size

`medium`: one concern (which run-types types a typed module imports), Go only, generator only. It spans several
packages (the module renderer, the type function emitters, the disk cache, the pure function extraction and its
package artifact), but each change is the same move: record the name where it is written. The mechanism comes from
5c2; this part adds one kind of name to it. Kept its own part after 5c2 (coordinator C17); see Status.

Final size: `medium`, as planned: one move in seven packages plus the build script's stale check, no new node
kind, one list type for text with no tree.

## Status

Part 5e of the `feature-generated-code-ast` umbrella, phase B, the last phase B part in order. Waits for part 4
(every family on nodes, `RTCode` holding only a node), for 5c1 (declaration and reference nodes for
context items, the factory level as one tree) and for 5c2 (type module names as reference nodes, stored in the disk
cache). Plan written against that state at eff0b4c; every fact below checked again on main at a43e1bd, after 5c2.

- Phase B order (C37): 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e.
- Must not run beside: 5c2 (same Entry fields, same cache record), 5f (both edit the module renderer's import lines
  and the resolver's module render), 5d (it holds the former 5g: both edit `purefunctions/typedtext.go`, different
  functions), any 5b1 piece or 5b2 (both edit the dep lookup and pure fn call builders in `emitter.go`). The
  one-part-at-a-time order covers the phase B ones; 5d and 5f run beside part 3, so they land long before this
  part.
- Kept its own `medium` part after 5c2, not folded into it (coordinator C17).

What the build changed against the plan:

- **No scan kept beside the record on the way.** The old scan ran beside the finished record in a throwaway build outside
  the repo instead (as 5c2 did), over the Go suite and the corpus, so nothing had to be added and then deleted.
- **Signature rows hold the name in a field**, not in a list beside the text, so no test compares a row with a list. The
  tree check fails when a name is written as text.
- **Text with no tree** (pure fn typed text, the module renderer, the class handler module) records through one small
  list, `codenode.NameList`: the call that spells a name is the call that records it.
- **An import the checker cannot resolve** no longer counts as a run-types name by its spelling. Before, a user's
  `import type {JsonSchemaDoc} from './gone.ts'` in a pure fn made its module import run-types' own. 0 in the corpus.
- **An older package that ships no sources** is served untyped as planned, and now with one `purefn-artifact-unreadable`
  warning asking to rebuild it. Two builds of one package: the types come from whichever lists its names.
- **An inline registration as a dependency** (`utl.getPureFn(registerPureFn(…, '<id>'))`): only the id is written, so the
  types inside it are neither copied nor imported.
- **A name missing from the import table** stops the build instead of leaving a module without its import.
- **A stale run-types build**: the build script did not see a change of the package index writer, fixed here.
- **Contract tests**: `TestNoRegexpReadsCode` and `TestPrintSites`; neither lists a deleted name.

## Problem

In emitMode `ts` every generated module starts with type-only imports of run-types' own types:

```ts
import type {FnTypeEntry, RTUtils} from '@mionjs/run-types/runtime';
```

Which names to import is decided after the module is finished: the whole module text is split into words with a
regex, and every word that equals one of the 11 known names (`RTValidationError`, `RTValidationErrorPathSegment` from
the package root; `FnTypeEntry`, `JsonSchemaDoc`, `MissingEntry`, `PureFnEntry`, `PureFnId`, `RTUtils`,
`RunTypeBundleEntry`, `RunTypeEntry`, `RunTypeFacadeEntry` from `/runtime`) gets imported.

That breaks the umbrella's rule (no regex or text search over generated code) and is wrong in two ways:

- **Loose.** A property name, a string, a class name in an error message or a user's type name that spells one of
  those words adds an import nothing uses. An unused type import fails `noUnusedLocals`. Seen on main (scratch test,
  deleted): a typed fn entry whose factory is
  `function g(utl: RTUtils){return (v: any) => v.PureFnId === 'JsonSchemaDoc'}` gets
  `import type {FnTypeEntry, JsonSchemaDoc, PureFnId, RTUtils} from '@mionjs/run-types/runtime';`: `PureFnId` (a
  property read) and `JsonSchemaDoc` (a string) are unused. The same holds for a runtype data module whose rows
  carry a user type named `MissingEntry`, or a class handler module for a class with a key `RTUtils`.
- **Costly.** The scan is 0.90% of a `ts` suite build (part 2's profile), the largest single text read in `ts` mode
  after `tsannotate.EmittedFunction`.

## Context

### How the header is built today (main at eff0b4c)

- The module renderer (`compiler/entrymodules`) renders each module from graph entries: runtime fn entries,
  pure fn entries, missing stubs, runtype data bundles and facades, and type modules. For every module except a
  plain type module it calls `withTypedHeader(source, extra, typed)`: outside emitMode `ts` it returns the source;
  in `ts` it collects every identifier-shaped word of `source` with `identifierRE` and writes one
  `import type {…}` line per run-types module, names in the table's order (`runtimeTypeModules`), then the
  ambient `declare const` lines. `identifierRE` is the package's only regex.
- **Where the 11 names are written today** (re-check: search the Go tree, tests excluded, for each name as a
  whole word, outside the name table itself; 18 lines and 19 names on main at a43e1bd, plus the two places that pass
  on a name an author wrote):
  - **The renderer itself.** The typed export's annotation per entry kind (`entryTypes`: `RunTypeEntry`,
    `FnTypeEntry`, `PureFnEntry`, `MissingEntry`, `RunTypeBundleEntry`, `RunTypeFacadeEntry`); the runtype footer's
    `function ini(rtu: RTUtils)` (only when the entry has a footer); the missing stub's `MissingEntry`.
  - **Type function signatures** (`typefunctions/tsmark.go`): the validation errors families' signatures spell
    `RTValidationErrorPathSegment` and `RTValidationError` (plain and typed input variants), the JSON schema family's
    result is `JsonSchemaDoc`. These texts reach the module through the factory's outer type, the inner function's
    parameter and result types, the loose cast, and every dependency lookup type (`utl.getRT<…>`) built from a
    child's signature, including the error collector and never-wire variants.
  - **The factory's `utl` parameter**, `: RTUtils`, in the shared closure types and in the typed delegate.
  - **`as PureFnId`** on a pure fn id: the pure fn call in bodies (`utl.getPureFn<…>('<id>' as PureFnId)`) and the
    custom fn redirect factory (`utl.usePureFn('<key>' as PureFnId)`).
  - **The class handler module** (`h/<id>`, a type module with its own body): `_id?: FnTypeEntry | string`. Its body
    also holds the class name in an error string and the class's keys as property reads, both scan bait.
  - **Pure fns** (`purefunctions`): the typed factory's first parameter gets `: RTUtils` when the fn has
    parameters; each lowered dep id in the typed body gets `as PureFnId`; and the author's own types may name a
    public run-types type, which the type copier and the signature reader keep bare on purpose ("the module imports
    run-types' own public names by their real name"), counting on the header. The signature
    (`export type <binding> = <Sig>`) can name them too.
  - Every name in bodies and signatures sits inside TypeScript-only text (`tsAnn` / `tsAnnIf`), so untyped output
    never holds one.
- **The disk cache stores text only.** A runtime fn entry read from the disk cache (and a JSON composite entry from
  its own cache, same record type) has its tuple text and its refs, nothing else. Today the scan on the finished
  module is the only record of what it names; after this part the record must be in the cache. 5c2 adds its own
  names there and bumps the format version once.
- **Pure fns have three sources of typed text:** the session's own extraction (AST, checker at hand), a package's
  shipped artifact index (`mion-pure-fns/index.json`, rows with `typedCode`, `sig`, `typeImports`, format 1), and a
  fallback that re-extracts a package's shipped sources when its index row has no typed code. Only the artifact
  path carries text without a checker. The artifact module itself is JS (the `both` twin), so its own header is
  empty.
- The scan is exact on today's real inputs: over the comparison inputs (cold and warm, 70,902 typed modules) and the Go
  suite (2,040) it found only names used as types.
- An index row holds a signature in every emit mode, so the new field shows in the index of 13 of the 32 comparison
  runs. The coordinator accepted that one output difference: the comparison lists only those index files, and they are
  byte equal once the field is taken out.
- The table has a second user: the pure fn type copier and signature reader decide with it which names stay bare,
  through `RuntimeTypeName`; the copier also reserves the whole list (`RuntimeTypeNames`).
- Output order of the header does not depend on the scan: lines follow the table, names follow the table. So a
  record with the same set gives the same bytes.

### Decisions that bind this part

- The umbrella's table: `withTypedHeader` and `identifierRE` are replaced by "reference nodes, as for type modules;
  the module renderer adds the names it writes itself".
- Phase B rule: output byte for byte the same, proven by the part 1 comparison tool after the final rebase. Two
  allowed differences: the new field in the pure fn index, and the loose scan's bug, a module that imported a name it
  never uses as a type loses that name (see Blockers).
- Passing facts down by hand (merging a list at every glue line) was rejected by the owner (2026-12-19): the facts
  sit on nodes, and the render collects them.
- Factory-level text (the closure wrapper, the cfn redirect, the typed delegate) stays text through phase A
  (coordinator decision C7); 5c1 turned it into nodes and 5c2 the signatures (C19, C29). A signature's type names are
  leaves of the factory's tree, gathered with the rest by `codenode.TypeNames`.
- The owner's rule: no regex or text search over generated code; the AST for code mion did not write.

### Options rejected

- **Keep the scan, restrict it to TypeScript-only spans.** Still a text search; a user type name inside a type
  annotation still matches.
- **Derive the names from the family tag** (verr means `RTValidationError`, jsc means `JsonSchemaDoc`, every typed
  factory means `RTUtils`). A second source of truth beside the text that writes them; a new signature or a new
  cast silently drifts. The record is made by the code that writes the name.
- **Collect names on the walker as a side list.** Text built and then dropped (an elided child's lookup, a pruned
  context item) would keep its names. Reference nodes drop with their subtree (the umbrella's reason for 5c1).
- **Qualify user-named run-types types in pure fns through an alias import** (`rt.RTValidationError`). Changes
  typed pure fn output; phase B keeps bytes.
- **Re-parse an artifact row's typed code with the TypeScript parser to find the names.** It is text an older mion
  wrote; the umbrella's Done when forbids a re-parse of emitted text deciding an import.
- **Bump the artifact format.** A consumer on an older compiler skips a newer index with a warning: every package
  built after this part would lose its pure fns for them. An added field needs no bump.

## Blockers

- **5c2's record must exist.** The run-types names ride on 5c2's type name leaves and its per-entry record. Solution: this part comes after 5c2; its first stage re-reads 5c2's
  merged design and maps each name source below onto it. 5c2's leaf is `codenode.KindTypeName`, its
  `TypeModule` one value per type module prefix, its names gathered by `codenode.TypeNames` in `factory.slots`: add
  the run-types names as one more module there, not a parallel mechanism. Signature rows and spans with no type module
  name (`RTValidationError[]`, `: RTUtils`) are still plain text.
- **The disk cache must carry the names.** A warm build must import exactly what a cold one does. Solution: the
  runtime fn record (also used by the JSON composite cache) stores the entry's run-types names beside 5c2's names;
  the format version goes up once more with its history line (an older file is a miss, never misread). Checked:
  both cache readers rebuild the entry from that one record type.
- **Pure fn artifact rows have no record.** A package built by mion carries typed code whose names a consumer cannot
  know without reading the text. Solution: each artifact row gains the list of run-types names its typed code and
  signature spell, recorded at extraction. A row from an older compiler has none. Decided (coordinator C17): write the
  field on every typed row (an empty list included), with no artifact format bump, so "absent" means "older compiler";
  such a row takes its typed body from the package's shipped sources (the existing fallback), else ships untyped, as a
  row without typed code does today. Rejected: treat absent as "names nothing" (a typed pure fn naming a run-types
  type would then fail the consumer's type check, "Cannot find name").
- **Output may change where the scan was wrong.** A fixture whose generated text spells one of the 11 names outside
  a type position would lose an unused import. Expected: none in the comparison corpus (the run-types tests that
  name these types do so in pure fn types and in test code, both real uses). Solution (C17): any comparison
  difference must be only a removed unused import name the word scan added; each is listed in the PR with why it
  was unused. Apart from the index field nothing else may change: anything else is a bug in the record.

No other blocker found. Checked: the header's bytes depend only on the name set; untyped output never calls the
header; the renderer knows every name it writes; no marker API change (no paired `getRunTypeId` tests); no visitor
or kind switch changes; the type copier and signature reader already decide each bare run-types name on the AST.

## Design

### End state

- **Run-types names are typed values.** The renderer's table of the 11 names and their modules becomes the only
  place they are spelled. Every writer takes a name from it (a small named type, so a free string cannot be
  recorded) and records it where it writes it.
- **Each entry carries its names.** The graph entry gains a field: the run-types names its own text uses (its
  factory, body and signature for a fn entry; typed code and signature for a pure fn; the module body for a class
  handler). Empty outside emitMode `ts`.
- **The renderer adds its own names** while it writes: the kind annotation of each typed export, `RTUtils` when it
  writes a footer, `MissingEntry` for a stub. A bundle module unions its members' names and its own.
- **The header takes a name set**, not a source. Lines and order as today. `identifierRE`, the word collection and
  the `regexp` import leave the package.
- **Type functions.** Body text that spells a name (the pure fn call cast, a dependency lookup type) does it through
  a leaf, so the name is collected only if it is printed. The factory level (outer signature, inner parameter and result
  types, the loose cast, the `utl` parameter, the redirect cast, the typed delegate) does the same: a signature row
  holds the run-types name as a leaf beside its text, and `codenode.TypeNames` gathers it.
- **Disk cache.** The fn record stores the names; a hit rebuilds them; format version up once, history line added.
- **Pure fns.** The type copier and the signature reader record each public run-types name they keep bare; the typed
  body records `PureFnId` for each typed lowering; the typed factory records `RTUtils` when it annotates the first
  parameter. The extraction entry and the signature carry the names; the artifact row stores them and reads them
  back (Blockers, C17); the source fallback re-extracts and records fresh.
- **Class handler module.** Its builder returns its names with its body; the resolver puts them on the module's
  entry.

### Stages (commits; each green, output unchanged)

1. **Spec check.** Every fact in Context on merged main after 5c2: the writing sites, 5c2's reference kind
   and record, the cache record, the artifact format. Done, folded in above.
2. **Names as values, record on the entry, header from the record, scan gone.** The table becomes typed values; the
   entry gains its field; the renderer adds its own names; the header reads only the record; the word scan is deleted.
3. **Type function writers record.** Signature rows hold their names in a field; factory builders record; body casts and
   lookups become references through 5c2's node. The cache record stores and rebuilds the names (format bump).
4. **Pure fn and class handler writers record.** Extraction, typed factory, artifact row (C17),
   class handler body.
5. **Proof.** The old scan beside the record in a throwaway build outside the repo; the comparison tool after the final
   rebase.

## Tests

- **Loose scan bug fixed** (Go, module renderer): a typed fn entry whose text reads a property and a string spelling
  two of the names imports neither; a runtype bundle whose rows hold a type named `MissingEntry` imports only what
  the module writes; a class handler for a class with a key spelling one of the names. Each seen failing on main.
- **Each writer pinned** (Go): a validation errors fn imports `RTValidationError` and `RTValidationErrorPathSegment`;
  a schema fn imports `JsonSchemaDoc`; a fn calling a pure fn imports `PureFnId`; a redirect entry imports
  `PureFnId`; a typed delegate imports `RTUtils`; a missing stub `MissingEntry`; a footer module `RTUtils`; a typed
  pure fn whose own types name a run-types type imports it; a pure fn with no parameters does not import `RTUtils`.
  Existing typed module tests keep their expected output; their hand-built entries now state their names.
- **Dropped text drops its names** (Go): a hoisted line nothing uses leaves the tree, and its names with it (no real
  module loses its only `RTValidationError` that way: only an errors fn looks up an errors fn).
- **Signature rows spell names in their field** (Go): in every signature row no run-types name is written as text, each
  goes through its field. Seen failing with one name put back in a row's text.
- **Warm equals cold** (Go): a fn entry read back from the disk cache, and a JSON composite entry, render the same
  header as when fresh.
- **Artifact round trip** (Go): an index row written for a typed pure fn naming `RTValidationError` reads back
  with its names, and the consumer module imports it; a row without the field takes its typed body from the package's
  shipped sources, else ships untyped (C17).
- **Contract tests** (Go, permanent, this is the last phase B part): no non-test file under `cachegen` or `compiler`
  imports `regexp`, save the pure function id hash and the npm package name check; and only the listed places turn a
  code tree into text. One of them is still parsed after printing (the typed factory, until phase C).
- **Transitional proof** (outside the repo, as for 5c2): the old scan beside the record over every typed module the Go
  suite and the corpus render, cold and warm; names the scan found outside type positions are listed in the PR.
- JS suites on a bootstrapped host (`pnpm test`), the scriptc strict lane, and the comparison tool's full run after
  the final rebase: warm equal to cold, and nothing different but the new index field (and any listed unused import removal).
- No marker API change: no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because no user-facing behavior changes beyond dropping an unused import, and no page or agent doc describes
how the header is built.

## Fuzzing

The typed emit fuzz (`typedEmitFuzz`) type-checks generated typed modules: a missing name fails it ("Cannot find
name"), an extra one fails it under `noUnusedLocals`. It is the cheap oracle; add two of the 11 names, one
per module, to its key pool so the loose case is reached (more would make the other odd keys rarer).

## Out of scope

- Type module imports (`T_`, `W_`, `C_`, `D_`, handlers): 5c2. Context items: 5c1.
- Import paths (`rtmod:` and friends) spelled at write time: 5f.
- The text searches in `typedtext.go` (`namesNothing`, `isBareArrowParameter`): 5d (which holds the former 5g).
- Signature templates and `tsAnn` spans as typed nodes: parts 6 and 7a to 7k. When a typed node names a run-types
  type, it is the reference this part adds; the record stays the one collection path.
- The ambient `declare const` lines: they come from the pure fn's AST (`TypeofOnlyNames`), not from a scan of
  generated text, and stay.

## Limits

- A package built by an older compiler gives no record for its pure fns' typed code: the typed body comes from its
  shipped sources, else it ships untyped (C17).

## Done when

- No module header is computed from module text: `identifierRE`, the word scan and `regexp` are gone from the
  module renderer.
- Every run-types name a typed module imports is recorded by the code that writes it; a name spelled in a property,
  string or user type name no longer adds an import (tests above, seen failing on main).
- A warm build imports exactly what a cold one does; the cache format version and its history line are updated.
- Every typed pure fn artifact row carries its names (an empty list included), no artifact format bump; older rows
  take the shipped-sources fallback, else ship untyped (C17).
- The old scan ran beside the record outside the repo; the comparison tool's full run after the final rebase shows only
  the new index field (and any listed unused import removal), summary in the PR description; all Go and JS tests and the scriptc
  strict lane pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
