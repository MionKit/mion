---
type: chore
spec: full-plan
size: small
status: ready
created: 2026-12-25
---

# The entry key test reads entryTuple.ts with the TypeScript parser

## Size

`small`: one Go test helper rewritten, no behaviour change.

## Problem

`ts-go-runtypes/pkg/compiler/entrymodules/objectkeys_test.go:16` reads the key arrays of
`packages/run-types/src/runtypes/entryTuple.ts` with a regular expression:

```go
var tsKeyArray = regexp.MustCompile(`(?s)const ([A-Z_]+)(?:: [^=]+)? = \[(.*?)\](?: as const)?;`)
```

`tsKeyArrays` then splits the match on newlines and commas, strips `//` comments by text and trims quotes. Code that
reads source code must use the AST, never a regex or a text search (`.agents/docs/code-style.md`). The regex also
breaks on a `]` inside a comment or string, a `/* */` comment, a double-quoted key or a type annotation holding `=`.

Found while tidying the scriptc todos (2026-12-25).

## Plan

1. Rewrite `tsKeyArrays` with typescript-go's parser, the way `parseModuleNames` does
   (`pkg/compiler/resolver/typemodule_names_test.go:149`):
   `parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: ..., Path: ...}, text, core.ScriptKindTS)`.
2. Walk the top-level `VariableStatement`s. For each declaration whose name is all capitals and whose initializer is
   an array literal (unwrap an `as const` expression), read the elements:
   - a string literal → its text;
   - a spread element whose expression is an identifier → that earlier array's keys (keep the "not declared above it"
     failure);
   - anything else → `t.Fatalf` naming the array and the element kind.
3. Delete `tsKeyArray` and the `regexp` import. `TestObjectKeys_MatchEntryTuple` and its other callers stay as they
   are.

## Tests

- `go -C ts-go-runtypes test ./pkg/compiler/entrymodules/...` passes with the same assertions.
- Check by hand once: a temporary `]` inside a comment in one key array of a scratch copy is still read right (no
  test file for it).

## Done when

- No regular expression reads TypeScript source in `entrymodules` tests; the key arrays come from the AST.
