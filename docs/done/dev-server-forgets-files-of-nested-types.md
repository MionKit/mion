---
type: fix
spec: guidelines
size: medium
final-size: medium
status: done
created: 2027-01-01
---

# After one edit the dev server forgets the files of nested types

## Size

`medium`: the fix looks small, but it needs a test with a real dev server and must not slow down an edit.

Final: `medium`. About 40 lines, most of the work was in the tests.

## Order

Any time, and early: a stale check in development hides real mistakes. Not breaking.

## Intent

When a type changes, every function built from it is built again.

## Context

Found while building the enum values error, 2027-01-01. Seen in the list of files a call depends on, not yet in a real
Vite run: do that first.

```ts
// size.ts
export interface Size {
  n: number;
}
// a.ts
createValidateFn<{size: Size}>();
```

- The first build of `a.ts` says it depends on `a.ts` and `size.ts`.
- After one edit of any file, it says `a.ts` only. So a change in `size.ts` does not build `a.ts` again, and the old
  function stays.
- Likely cause: `Cache.Rebind` clears `declFiles`, and a type the cache already knows is not read again, so only the
  outermost type gives its files (`serialize.go`, `Rebind` and `assignID`).
- An empty list makes the bundler run everything again. A short list does not, so nobody notices.

## Direction

The list must be complete after an edit, whatever the cache already knows. The implementer plans how, and measures the
time of one edit in a large program before and after.

## Docs

None.

## Done when

- A real dev server test edits one file, then `size.ts`, and the function of `a.ts` follows. It fails on `main`.
- The same for a type nested two levels deep, in a union, a list and a generic.
- The time of one edit does not grow in a way anyone notices: numbers in the PR.
- The simplify-comments pass ran on every touched source file, as its own commit.

## Plan: record the files below a known type (approved 2027-01-01)

Conditions set at approval:

- Tests for a deleted or renamed nested file, and for a type that left the chain: its old file triggers nothing, no error.
- The list of walked types is emptied on every path, pinned by a test.
- The list of a type that holds a DOM or Node type does not flood the watcher.

### Cause

`Rebind` clears the file lists and keeps the known types. A known type returns early from `assignID`, so only the
outermost one gave its files. Real Vite server, 20 positions, one edit and then the type's file: 17 kept the old function.
The same gap was there in a first build: of two nested types with one shape, from two files, only the first file counted.

### Change

- `Computer.ComputeVisited` (`typeid.go`) also returns the types the id walk met for the first time, as written.
- `Cache.recordVisited` (`declfiles.go`) records the files of each of them under the id it already has. Looks up only.
- `Cache.recordNested` also follows the types a node refers to and its id does not hold: alias arguments (`Names<Size>`
  with `{names: keyof T}`), a base without own members, an implemented interface.

### Not taken

- Keeping the file lists over an edit: they can name old paths, and a first build's list was already short.
- Reading known types again in full: dead work.
- A second walk over types: one more walk to keep in step.

### Measured

`packages/run-types`, 360 files with calls: build 15.7 s before, 16.2 s after, close to the noise. One edit 9.1 to 10.0 s
before, 9.1 to 9.9 s after. A call that holds `HTMLElement`, `IncomingMessage`, `Buffer` or `URL` lists 8 to 18 files,
the same after an edit as in the first build.
