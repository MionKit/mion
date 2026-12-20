---
type: chore
spec: guidelines
size: medium
status: ready
created: 2026-12-20
---

# API types: stop searching declaration text

## Intent

The repo rule (AGENTS.md, `.agents/docs/code-style.md`) says source code, generated or handwritten, is read and
changed through the AST, never through a regex or text search. `compiler/apitypes` (the `mion api-types` command)
still searches the text of a developer's declaration files in four places. Move each to the AST (or to data the
code already has), with output byte for byte the same.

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
