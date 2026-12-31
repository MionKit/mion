---
type: chore
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-30
---

# Delete three mock draws that nothing calls

## Size

`small`: a deletion in one library folder and one Go line, with the ids written again.

## Intent

A mock holds only data, so nothing draws a symbol, a `RegExp` or a function anymore. Their code should go too.

## Context

These stayed because the behaviour check builds the compiler of `main` against the library of the branch. As long as the
compiler of `main` names them, deleting them makes that check fail. Once `main` no longer names them, nothing holds them.

- `mockFunction` in `packages/run-types/src/mocking/mockDraw-pure-fns.ts`.
- `mockSymbol` and `mockRegExp` in `packages/run-types/src/mocking/mockRandomDraws-pure-fns.ts`, with their types
  `SymbolDraw` and `RegExpDraw`.

## Direction

Delete the three draws and write the ids again with `pnpm miondevx core codegen all`.

## Docs

None, no page names them.

## Done when

- No name above is left in the repo, and `pnpm test`, the Go tests and the behaviour check pass.

## What shipped with it

The behaviour check mocks `T` again, no longer `DataOnly<T>`. `DataOnly<T>` writes a type that holds itself out 12 levels
deep, so its mock had 700000 parts instead of a few hundred, and the check hung on it. No type runs without mocks anymore.
