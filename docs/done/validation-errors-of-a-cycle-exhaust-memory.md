---
type: fix
spec: guidelines
size: medium
final-size: medium
status: done
created: 2026-12-25
---

# `createGetValidationErrorsFn` on a value that holds itself eats all memory before it throws

## Size

`medium`: the emitted error function or its runtime helper, their tests, and one docs line.

Final: `medium`. The router, the client and the behaviour check came on top, each a few lines and its own commit.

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
- JSON text cannot hold a cycle, but a remote caller did not need one: a deep value grows the list the same way. On a
  route with `parseFailFast: false` and four required fields, a 17 KB body took 233 MB and a 52 KB body 1.1 GB.

## Direction

Limit the list where its memory comes from: every error copies a path as long as its depth. The helper that builds an
error refuses one more when the path is over 100 long and path length times list length is over one million.

Rejected: keeping the path as a linked list and copying it when the list is returned. It only helps a cycle, a deep
value still returns a list that grows with the square of its depth.

## Limits

- The answer of a value below the limit must not change: `behaviour-compare` has to say `SAME`.
- A value over the limit, with or without a cycle, answers a `RangeError` where a list came back (or the process died).
  The router answers it with `request-nesting-too-deep`.
- A valid value never throws. `contains`, `patternProperties` and `propertyNames` list the errors of an item, then drop
  them: those never count toward the limit.
- The check gives cyclic values only to `rejectCircularRefs` functions, so it does not guard this fix: its own tests do.

## Docs

- The validation guide lists `rejectCircularRefs` but does not say what happens without it: add it, and the limit.
- The router's validation page: one line on `request-nesting-too-deep`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- A test calls all five forms on a cyclic value in a process with a small heap, and gets an error it can catch.
- The router answers a small, very deep body with `request-nesting-too-deep`.
- `behaviour-compare` says `SAME`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: limit the error list by depth (approved 2026-12-25)

- **Limit**: `newRunTypeErr` throws a `RangeError` once `path.length > 100 && path.length * errors.length > 1_000_000`.
- **Dropped errors** (asked after the PR opened): the three checks that try an item hand it a list of its own, marked by
  a nameless first error. The helper keeps one error at most in such a list and never throws for it.
- **Format errors**: go through the same helper, with one optional argument for the `format` detail. Same objects, same
  key order.
- **A full stack is never a verdict**: the regex check and the JSON text check of `contentMediaType` throw a
  `RangeError` instead of answering `false`. The regex check reads the message: V8 reports a stack that fills while it
  reads a new pattern as a `SyntaxError`, and Bun reports a pattern that is too complex as a `RangeError`. Rebuilding a
  class passes a full stack on too. Every other function was checked on the same cyclic values: a `RangeError` each time.
- **Router**: listing errors answers `request-nesting-too-deep` past the limit, and so does a transform that fills the
  stack. Own commit: a badly written `Temporal` value, also a `RangeError`, answers `serialization-error`.
- **Client**: rebuilding the errors of a refused call spread the list into call arguments, which throws on a huge list
  and answered `unexpected-parse-error`. Own commit.
- **Behaviour check**: both helpers changed, so their ids moved and the base binary asked for functions the head no
  longer ships: every type differed. The base is now built with the head's ids. Own commit.
- **Tests**: a child process with a small heap, the limit from both sides, cyclic values in `validate`, the router's
  answers, the emitted format call.
- **Docs**: both validation pages.
- **Fuzzing**: none, it is a fix.
