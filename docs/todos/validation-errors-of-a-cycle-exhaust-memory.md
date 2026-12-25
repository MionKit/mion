---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-25
---

# `createGetValidationErrorsFn` on a value that holds itself eats all memory before it throws

## Size

`medium`: the emitted error function or its runtime helper, their tests, and one docs line.

## Intent

A value that points back to itself is a caller's mistake. It should end in a quick, catchable error, not in a dead
process.

## Context

No prior discussion. Found by `pnpm miondevx core behaviour-compare` with a random seed.

```ts
declare class C0 {p0: {readonly p0: C0; 'a-b': C0; [k: string | symbol]: C0}; kids1: Array<C0>}
const getErrors = createGetValidationErrorsFn<C0>();
getErrors(cyclicValueWithAWrongField);
```

- The walk goes round the cycle until the call stack is full. Each round adds the same errors again, each with its own
  copy of a path that grows every round, so memory grows with the square of the depth.
- Measured on that type: 177 MB with a 100 KB stack, 406 MB at 150, 719 MB at 200, 1123 MB at 250. With Node's default
  stack and heap on a 15 GB machine, the system killed the process after 7 seconds. No `RangeError` was ever thrown.
- Over 800 random types, 123 held a cyclic value: all five forms without `rejectCircularRefs` always ended in a full
  stack. `rejectCircularRefs: true` answers at once. Every other function stays under 15 MB on the same values.
- Seen on the side: `createValidateFn` answers a cycle with a `RangeError` or with `false`, at random. A
  `TF.RegexString` field checks its text in a `try`, which catches the full stack when it fills there.
- JSON text cannot hold a cycle, so a remote caller cannot trigger it. Values built in code can.

## Direction

Open: decide with the owner. Two ways seen, neither tried:

- Cap the depth or the number of errors an error list collects, and stop with a clear error.
- Keep the path as a linked list and copy it only when the list is returned: memory then grows with the depth, not its
  square, and the walk ends in the documented `RangeError`.

## Limits

- The answer for a value without a cycle must not change: `behaviour-compare` has to say `SAME`.
- The check gives cyclic values only to `rejectCircularRefs` functions, so it does not guard this fix: its own tests do.

## Docs

The validation guide lists `rejectCircularRefs` but does not say what happens without it: add it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- A test calls all five forms on a cyclic value in a process with a small heap, and gets an error it can catch.
- `behaviour-compare` says `SAME`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
