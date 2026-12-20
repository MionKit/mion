---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# API types keep each printed declaration's name as data until the file is written

## Size

complex: crosses the declaration printer (`convert`), the api-types trimmer (`compiler/apitypes`) and `typeprint`,
changes how the declaration printer reports what it names, and changes some bytes of `mion api-types` output (kinds
the owner accepted, 2026-12-20).

Final: complex, as planned: the same three packages, plus two bugs found and fixed on the way (see Shipped).

## Status

Part 10 of the `feature-generated-code-ast` umbrella, independent group. Waits for part 9 only (done, #855). Independent
of parts 1–8: it shares no file with phases A–C (they live in `typefunctions`, `compiler/resolver`,
`compiler/entrymodules` and `purefunctions`; this part touches `convert`'s declaration printer, `compiler/apitypes` and
three helpers in `typeprint/helpers.go` none of them use). It runs beside them (coordinator's decision, 2026-12-20:
part 10 beside the one-at-a-time phase A order, no shared files). Planned in the second wave (the owner's call,
2026-12-20). Measured on main at 439e8e9; checked again on main at c9f40eb (no commit since touches `convert`,
`typeprint` or `compiler/apitypes`; every fact below holds).

Owner's decision (2026-12-20): accept the three api-types output changes of blocker 4 (union arm order by final
name, no parens around a bare recursive alias, declaration order by first reach) and drop the namespace re-indent of
blocker 5 (whitespace only).

## Problem

`mion api-types` builds a types-only package for an API's clients. A type the API takes from another package
(`geo`'s `Address`, a class `Money`, an enum `Role`) is printed from its reflected type into `_outside/<pkg>.d.ts`, and
each use in the developer's declaration files is cut and replaced by a reference to it.

The final name of a printed declaration depends on the file that writes it:

```ts
// in index.d.ts
export interface Order { total: import("./_outside/geo.js").Money; ship: import("./_outside/geo.js").Address }
// in _outside/geo.d.ts, the same declarations, named bare, or `Money$2` / `NS.Money` on a clash
export type Address = {city: string; street: string};
```

So it is not known when the type is printed. Today the printer writes a hidden placeholder, `\x00c:<id>\x00`, and the
trimmer later scans every text for placeholders, twice: once to learn which declarations a text names (`DeclRefKeys`),
once to replace each with its per-file spelling (`ReplaceDeclRefs`), over the developer's whole rendered file too.
That is the text scan the umbrella removes everywhere. Part 9 removed the same placeholder from type modules, where the
name was known at print time; here it is not, which is why these two users were left.

## Context

### How it works today

- **The declaration printer** (`convert.DeclPrinter`, `printdecl.go` + `decltypeprinter.go`). Its only non-test user is
  api-types. The `mion convert` source printer and the type-module printer never write a placeholder. Five hooks
  write one, each under a key that also names the collected declaration:
  - a recursive shape: alias `a:<id>`, printed as `export type <Name> = …;`
  - a user class: `c:<id>`, printed as `export declare class …` with its members
  - an enum: `e:<id>`, with its members
  - a platform class: `b:<id>`, never printed; spelled where the platform declares it
  - a unique symbol used as a key or a `typeof`: `s:<name>`, declared in each file that spells it
  Each declaration is printed once, on first use, in its own print context; its `Body` text holds placeholders for
  the declarations it names directly.
- **The trimmer** (`compiler/apitypes/outside.go`), in three steps:
  1. Marking (repeats until nothing new is kept): each outside type use in a kept statement is printed. If the printed
     text is exactly one placeholder of a declaration that ships as its own statement, the use points at it; else the
     trimmer makes a use alias `u:<id>` whose body is the printed text. The use becomes a hole in the file: its leading
     trivia plus a placeholder, keyed `h|<key>` for an `extends` clause. Then `placeOutside` walks every key reached
     from the holes and from each body (`DeclRefKeys`) and decides each declaration's home file.
  2. The project files render, holes written as their placeholder text.
  3. `renderOutside`: per home file, the declarations (plus every unique symbol a body names, found by
     `DeclRefKeys`) are laid out (`LayoutDecls`: free names, `MakeUniqueName`, a namespace on a clash); each project
     file's `extends` keys are found by `DeclRefKeys` over its whole text and get an import under a free local name;
     then `ReplaceDeclRefs` spells every placeholder in every project file and every home statement.
- **The same key data already exists**: every hole holds exactly one key (a use is either one declaration or its
  `u:` alias), and the printer knows every key at the moment it writes the placeholder.

### Facts checked (re-check with a grep for `DeclRef` over `ts-go-runtypes/pkg`)

- Placeholder writes: 5 in the declaration printer (the five hooks above), 1 in the trimmer (the hole).
- Placeholder reads: the "is the use one declaration" test (`strings.Trim(text, "\x00")` then compare), 4 key scans
  (holes and bodies when walking reached keys, bodies for unique symbols, a project file's text for `extends` keys),
  2 replace passes (project files, home statements). Tests: the typeprint round-trip test, and the convert test helper
  that prints standalone declarations (it spells with `ReplaceDeclRefs`).
- `api-types` output is not in the output comparison tool's corpus (`pnpm miondevx core output-compare --list`:
  run-types, rpc-router, rpc-client, Go fixtures). The proof here is the Go suite, the apitypes fuzz lane and a
  before/after dump.
- Text decisions that see the placeholder today, not the name (the same two part 9 found):
  - union arms sort by text (`schemadoc.SortArms`); a placeholder starts with `\x00`, so a declaration name always
    sorts first, ordered by key.
  - `WrapForSuffix` skips parens before `[]`, `?` or a rest only for a plain name; a placeholder is not one, so an array
    of a recursive union alias prints `(Tree)[]`.
  - Member order is by reflected name (`Shape.SortMembers`), not text: a symbol key does not move.
- The order declarations are written in a home file follows the reached-keys walk, which reads each body's keys in
  text order, that is placeholder-sorted order. Alias names that clash get `$2`, `$3` in that order.
- A class or enum renamed on a clash is wrapped in `export declare namespace NS { … }` and re-indented by replacing
  every newline of its printed statement (`LayoutDecls`): a text rewrite of mion's own output.

### Rules that apply

- The owner's rule (2026-12-19): never a regex or text search to read or change source code, generated or
  handwritten; use the AST. The rest of the umbrella's rules hold: nothing scans emitted text back.
- A removed thing leaves no trace: `DeclRef`, `DeclRefKeys`, `ReplaceDeclRefs`, the `h|` key prefix and the
  typeprint round-trip test go with no shim, comment or test naming them.

## Blockers

**1. The name is not known at print time.** The home file depends on `placeOutside`, which needs the keys printing
reaches, and the spelling depends on which file writes the reference.
Solution: print twice. The first print (marking) only learns: which declarations a print names, and whether a use is
exactly one declaration. Text is not kept. Once homes and layouts are fixed, every hole and every home statement is
printed again with a spelling function for the file it goes in, so each hook writes the final name directly.
Rejected:
- A structured text (pieces of text and references) out of `typeprint`: every printer and helper returns strings,
  and the union sort and the parens check need the final spelling anyway. A rewrite of typeprint for one user.
- Fix the names before printing: homes and layout come from what printing reaches; circular.
- A unique token per key replaced by exact match: still a placeholder and a replace pass.

**2. "Is this use one declaration?" reads the text.** Solution: the printer answers it. When a hook answers for the
very node being printed (the root), the print notes that key; the use is that declaration when nothing was added
around it (no metadata intersection, no type arguments as on a platform class): the printed result is exactly what
the hook returned. Pins: a class, an enum and a recursive alias used directly point at the declaration; a class with
metadata, a platform class with arguments and an object holding a class become a `u:` alias, as today.

**3. Which keys a text names is read from the text.** Solution: each print context records the keys its hooks
answer, in first print use, deduplicated, like part 9's recorded modules. A declaration keeps the keys its own body
names; a nested declaration's body is its own context, so its keys stay with it (same as today, where a body holds
only its direct placeholders). A hole holds its key and an `extends` flag as fields, so `h|` goes. The project file
render reports the holes it actually writes, in order (a hole inside a statement that is not rendered is not seen
today either), and the `extends` imports are made from that list.

**4. Byte changes in `mion api-types` output.** Spelling at print time moves three things, all typed output of the
api-types package only, same types, same ids:
- union arms that name a printed declaration sort by their spelled name (`Address | Point | string` where today the
  names come first ordered by key). The same body can sort differently in two files, since `import("…").X` and `X`
  differ.
- an array, optional or rest of a recursive union or function alias written bare in its own file loses its parens
  (`Tree[]`); `import("…").Tree` is not a plain name and keeps them.
- declarations inside one `_outside` file are written in the order printing first reached them, no longer in
  placeholder-sorted order; an alias that clashes may get its `$n` suffix in that order. Any order that comes from
  the final text would differ per file; print order does not.
Owner's decision (2026-12-20): accepted, as for part 9 on 2026-12-19. Rejected: keeping today's bytes, which would
mean re-creating placeholder sort order on purpose.

**5. The namespace re-indent rewrites printed text.** Solution: the namespace wrapper writes the inner statement as
printed, with no added indent. Whitespace only, and only for a printed class or enum whose name clashes in its file.
Rejected: an indent-aware class printer: member text carries its own newlines (`@nonEnumerable` and accessor JSDoc
tag lines), so every member printer would need the indent; a large change for whitespace. Owner's decision
(2026-12-20): drop the indent.

**6. Second print cost.** Each reached declaration body and each hole is printed twice. `mion api-types` is a one-shot
command, the bodies are what ships, and the first print skips nothing it does today. No benchmark exists for it; the
build session compares the apitypes Go package's test time before and after, and reports it.

**7. A second print must not change the printer's state.** Declarations are collected on first use, names claimed
once, refused declarations remembered: the second print finds every key already done and adds none. Guard it: the
second print of anything adds no declaration (a test, and an internal error if it ever does). The use alias's body
and a recursive root (printed as its alias) take the same entry the first print took.

## Design

End state:

- **Declaration printer.** Prints with a spelling function chosen by the caller; each of the five hooks records its
  key on the current print and returns `spell(key)`. With no spelling given (the convert tests, the printer coverage
  test), a declaration is named by its own name. A print reports its text, the keys it named directly, and the key it
  is exactly, if any. A collected declaration keeps its node, kind, name and the keys its body names; its statement is
  printed on demand under a given name with a given spelling (alias and class bodies print again; an enum body names
  nothing). `LayoutDecls` only places and names declarations (spelling and namespace); statements are printed later
  for the file. `DeclRef`, `DeclRefKeys` and `ReplaceDeclRefs` leave `typeprint`.
- **Trimmer.** Marking prints each use once to learn its keys and whether it is one declaration, and stores the hole
  as data (leading trivia, key, `extends` or not). The reached-keys walk reads hole keys and declaration keys. A
  project file renders as its text with the holes it writes listed in order; after layout, the `extends` imports come
  from that list, each hole is spelled for its file, and each home statement is printed with its home's spelling.
  The unique symbols a home declares come from its declarations' keys. A key with no declaration keeps today's
  `unknown` answer only if a test can reach it; else it goes.

Stages, each leaving the tree green:

1. The printer records the keys each print names and answers "exactly one declaration"; the trimmer reads keys from
   that data and holes become data, still spelled through the placeholder. No output change.
2. Print with a spelling function: holes and home statements are printed in the render step; the placeholder, its
   three helpers, the `h|` prefix and the round-trip test go; the convert test helper spells by layout. The accepted
   byte changes of blocker 4 appear here, each pinned.
3. The namespace wrapper stops re-indenting (blocker 5), pinned.
4. Proof: a before/after dump (blocker 4), comments pass.

## Tests

Go unit, no marker API involved.

- convert: a print records the keys it names directly, in first print use, without a nested body's keys; "exactly
  one declaration" for a class, an enum and a recursive alias used directly, not for a class with metadata, a
  platform class with arguments or an object holding a class; the spelling passed is what the text holds; a second
  print adds no declaration; the standalone-file round trip (`assertDeclIDs`) keeps every id.
- convert, pins for the byte changes: a union naming two declarations sorts by spelled name; an array of a recursive
  union alias spelled bare has no parens, spelled `import("…").X` it has them; a namespace-wrapped class is written
  unindented.
- apitypes: the outside tests stay green as written (they check content, the package type-checks and ids hold); add
  one where a home file's body names two declarations in an order that differs from sorted text, pinning print order,
  if one can be built; else the dump shows it.
- The apitypes fuzz lane (`pnpm miondevx core fuzz apitypes --quick`; nothing unreached ships, re-trims are no-ops,
  ids hold) and `go test ./pkg/convert/ ./pkg/compiler/apitypes/ ./pkg/typeprint/`.

Proof (in the PR, not committed): dump every `Output.Files` of the apitypes Go suite and the fuzz lane at a fixed
seed, before and after; each difference falls into one accepted kind (arm order, parens, declaration order or its
`$n`, namespace indent), counted per kind as part 9 did. If `mion api-types` runs locally on the e2e fixture
(`container/pre-publish-e2e/mion-api-types`), add it to the dump.

## Shipped

The plan above, with these differences:

- Stages 2 and 3 landed as one commit: the namespace wrapper had no reason to re-indent once statements print on
  demand.
- The API: `DeclPrinter.Print(node, spell)` returns a `Printed` (text, `Refs`, `Exact`); `Printed.Alias` makes the
  use alias; `Spell` is the spelling function; `Statement(placed, spell)` prints a home statement; `PlacedDecl` drops
  its statement and keeps the declaration, its spelling, name and namespace; `PlacedDecl.Binding` gives what another
  file imports, so an `extends` of a namespaced class binds the namespace without reading the spelling back. A
  spelled print that reaches a key the first print did not collect, a unique symbol included, returns an internal
  error.
- No holes list: the layout runs before the project files render, each hole is spelled as it is written, and the
  `extends` imports are collected as those spellings are made.
- Finding, fixed with its own test: a class refused while printing its body (a bad format on a member) left the
  declarations collected inside that body naming its key; they shipped as `unknown`, a changed id. A refusal now
  also refuses, recursively, every collected declaration whose `Refs` name the refused key.
- With that, the `unknown` answer for a key with no declaration is unreachable (a refused key takes every
  declaration naming it along, and a spelled print reaching an uncollected key is the internal error above), so it
  went.
- Finding, fixed with its own test (wrong on main too): an `extends` of an outside alias of a mion class wrote
  `import {} from './_outside/.js'` and `extends import("@mionjs/core").RpcError`. It now imports the class from its
  package.
- No api-types test pins declaration order: the TypeScript union lists an interface or alias before the class, the
  same order placeholder keys sorted in, so no input made the two orders differ. The order is pinned at the convert
  level: a union of five classes names them in first use, which their keys do not sort into.

Proof: every `Output.Files` of the apitypes Go suite plus the fuzz lane at `MION_FUZZ_SEED=12345`,
`MION_FUZZ_ITER=60`, dumped on main and on the branch, in the same checkout.

| Inputs | With `_outside` | Changed | Arm order | Parens | Declaration order or `$n` | Namespace indent |
| ------ | --------------- | ------- | --------- | ------ | ------------------------- | ---------------- |
| 191    | 130             | 1       | 1         | 0      | 0                         | 0                |

The one change: `typeof brand | typeof Symbol.iterator` became `typeof Symbol.iterator | typeof brand` (29 bytes, one
line). The two new `extends` tests are inputs main lacks, left out of the count. The other kinds are pinned by the
convert tests only. The e2e fixture (`container/pre-publish-e2e/mion-api-types`) needs a registry and containers,
so it was not dumped.

Time of `go test ./pkg/compiler/apitypes/ -count=1`, alternating, same checkout: main 30.4 / 30.2 / 31.4 s, branch
29.1 / 30.3 / 31.5 s. The second print costs nothing measurable.

## Docs

None, because the package's types and ids stay the same and the api-types page's example
(`_outside/geo-lib.d.ts`) does not change.

## Fuzzing

The existing apitypes lane is the oracle: printed declarations keep their ids, re-trims are no-ops, the package
type-checks. No new lane.

## Out of scope

- Type modules: part 9 (done).
- Function bodies and their type imports: phases A–C (parts 3–8).
- Other text searches over a developer's declaration files in api-types, not about type names: already moved to the AST
  before this part was built (`apitypes-no-text-search`, in `docs/done/`): an `extends` import's free name comes from
  the kept identifiers (`renderedNames`), the import spot and reference lines from the parsed file.

## Limits

- The second print costs time on `mion api-types` (blocker 6); not measured beyond the Go suite.
- Union arm order still comes from text, now the final text: the same declaration body can list arms in a different
  order in two files. Same types.

## Done when

- No placeholder: `typeprint` has no `DeclRef`, `DeclRefKeys` or `ReplaceDeclRefs`; no code in `convert` or
  `compiler/apitypes` writes or reads one; holes and declarations hold their keys as data.
- The namespace wrapper rewrites no printed text.
- The only byte changes in api-types output are the kinds the owner accepted on 2026-12-20 (arm order, parens,
  declaration order or its `$n`, namespace indent), each pinned by a test, and the dump shows nothing else.

- `go test ./pkg/convert/ ./pkg/compiler/apitypes/ ./pkg/typeprint/` and the apitypes fuzz lane pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
