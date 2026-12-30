---
type: chore
spec: guidelines
size: small
status: ready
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
- The third argument of `mockInstance`, always `[]` and never read. The compiler writes it in every mock of a registered
  class:

  ```ts
  mockInstance(entry, data, [], Reflect.set); // today
  mockInstance(entry, data, Reflect.set); // after
  ```

## Direction

Delete the three draws first. The argument takes two steps, or an owner who accepts one run of the behaviour check
without a comparison: `main` calls it with four arguments until the change is there.

Write the ids again with `pnpm miondevx core codegen all`. The changed call moves the disk cache format up by one.

## Docs

None, no page names them.

## Done when

- No name above is left in the repo, and `pnpm test`, the Go tests and the behaviour check pass.
