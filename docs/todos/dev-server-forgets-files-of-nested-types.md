---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# After one edit the dev server forgets the files of nested types

## Size

`medium`: the fix looks small, but it needs a test with a real dev server and must not slow down an edit.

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
