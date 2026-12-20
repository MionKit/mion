---
type: chore
spec: guidelines
size: medium
final-size: medium
status: done
created: 2026-12-20
---

# API types: stop searching declaration text

## Intent

The repo rule (AGENTS.md, `.agents/docs/code-style.md`) says source code, generated or handwritten, is read and
changed through the AST, never through a regex or text search. `compiler/apitypes` (the `mion api-types` command)
still searches the text of a developer's declaration files in four places. Move each to the AST (or to data the
code already has), with output byte for byte the same except where the text search was wrong (see Shipped).

## The four places (found 2026-12-20 on main 439e8e9; re-check)

- `containsWord` / `freeName`: pick a free import name for an `extends` clause by searching the text for the word.
- `insertImports`: decides where to insert import lines by reading lines.
- `Trim`: checks with `strings.Contains` whether the entry already has a reference line.
- `reachedArtifact` (`pkg.go`): searches declaration text for pure function ids with `strings.Contains`.

## Direction

- Names in scope come from the parsed file's identifiers / symbol table, not a word search.
- Import insertion point and existing reference lines come from the parsed statement list and the file's
  reference directives.
- Pure function ids reached by a declaration come from the data the compiler already collected, or from the AST.
- Proof: a before/after dump of every `api-types` output file over the Go suite and the apitypes fuzz lane (the
  output comparison tool does not cover `api-types` output), byte-identical.

## Seams

The feature `generated-code-ast` part 10 also edits `compiler/apitypes` (`outside.go`, `items.go`, `trim.go`): it
keeps type names as data instead of a placeholder. After part 10 the text `containsWord` reads holds no placeholder
keys, so part 10 changes nothing in these four places. Do not run beside part 10 (same files); rebase on whichever
merges first.

## Plan (approved 2026-12-20)

- Reference lines become data (`kind`, `value`); the entry's existing ones come from its `reference` pragmas.
- `render` records where imports go: the line of the first comment or statement after the last reference
  directive, from pragma comment ranges, scanner comment ranges and the line map. `insertImports` splices there.
- Free import names: identifiers of the kept statements outside holes, plus locals already picked.
- Pure fn ids: each shipped declaration parsed, an id reached when it is one of its string literals. Project files
  get the id from tsc's declaration emit; `_outside` files from `typeprint.LiteralText` (`decltypeprinter.go`)
  inside a per-declaration print context. Recording ids per declaration would thread a set through every context,
  which part 10 of `generated-code-ast` rewrites.
- Related fix, own commit: a dropped first statement's JSDoc no longer ships in the file header.
- Proof: env-gated scratch dump (never committed) of `Trim`, `BuildPackage` and `reachedArtifact` output, on
  `origin/main` and on the branch, over the apitypes, cli and resolver Go tests plus the fuzz lane at a fixed seed.

## Shipped

- As planned. A placeholder at the top of a project file always spells `import("…").X` (a use names a class, enum
  or alias, else gets its own alias), so the free-name set needs no placeholder names; the word search's hits on
  placeholder keys were noise.
- The header ends at the first statement's first JSDoc comment range below the reference directives
  (`parser.GetJSDocCommentRanges`); a `/**` header above the directives stays with the file. The JSDoc node's own
  position starts at the file's first comment, a `///` directive included, so it cannot be used.
- Imports go at the line start of the header end when the first statement is kept, so its JSDoc stays on it.
- Output differs from the text search only where the search was wrong, each pinned by a test:
  - a word in a comment renamed an `extends` import (`Money as Money$2`);
  - a reference line written in a comment kept the real one out; a directive spelled with other quotes was repeated;
  - an import put above a header comment turned the `/// <reference>` below it into a comment;
  - a pure fn id inside a comment or a longer string shipped its module;
  - a dropped first statement's JSDoc stayed in the header.
- Proof: every `Trim`, `BuildPackage` and `reachedArtifact` output over the apitypes and cli Go tests plus the fuzz
  lane (seed 12345, 200 iterations), dumped on `origin/main` and on the branch: byte-identical on every shared input
  (459 `Trim`, 2 `BuildPackage`, 2 `reachedArtifact`). Only the new tests add outputs.

## Size

As sized.
