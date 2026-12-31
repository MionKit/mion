---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# A format limit typed as plain `number` is ignored, with no message

## Size

`complex`: a new build error, which can stop a build that passes today.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

mion reads a limit from its type, so it needs one exact value. When the type is wider, the limit is dropped and the
validator accepts values the user meant to refuse. Nobody is told.

## Context

Run on `main`, 2026-12-27:

```ts
createValidateFn<TF.Number<{min: number; max: 3}>>()(-9); // true, `min` is never checked
createValidateFn<TF.String<{maxLength: number}>>()('x'.repeat(50)); // true
createValidateFn<TF.Number<{max: 1 | 2}>>()(9); // true

const wide: number = 3;
createValidateFn(TF.number({max: wide}))(9); // true
```

- Also ignored: `{integer: boolean}`, `{multipleOf: number}`, `{length: number}`, `{minItems: number}`,
  `{allowedValues: {val: string[]}}`.
- Already stopped, by other messages: a bigint limit (`{min: bigint}`, "not a decimal integer"), a date limit
  (`{min: string}`, "not a valid YYYY-MM-DD value"), and a builder given a variable that holds the whole object
  (`const p = {max: 3} as {max: number}; TF.number(p)`, `marker-comptime-arg-widened-const`).
- Right today and must stay right: an enum member (`{max: Level.High}`), and a helper type used with a value:

```ts
type AtMost<Max extends number> = TF.Number<{max: Max}>;
createValidateFn<AtMost<3>>()(9); // false
```

- The same helper used with no value, `AtMost<number>`, ignores the limit. Some users may rely on that to say "no limit".
- Found while checking the params of every format. The owner approved a todo for a build error on 2026-12-27.
- Owner, 2026-12-31: a build error, since what mion cannot honour is never ignored in silence. **First count how many
  of our own types it would stop, and show the owner.** Nothing is built before that.

## Direction

A build error at the place that uses the type. It names the param and the type it got, and asks for one exact value:
``FormatNumber: `min` is `number`, write one value (`min: 5`) or leave it out``.

- One check for every format and param, next to the other param checks, not one per format.
- It covers unions of values (`1 | 2`), `boolean` and lists too.
- `undefined` counts as "not set", so a helper type keeps a way to say "no limit".
- The existing messages for bigint, dates and builders stay, or become this one if that is less code.

**First step:** count the types it would refuse in the tests, examples, docs and packages, show the owner the number
and any that look like a real use, and wait. The implementer plans the details.

## Limits

Inside a generic function, where the value is not known yet, nothing is checked until the type is used with a value.

## Docs

The type formats overview: a limit must be one exact value. The diagnostics page if a new code is added.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The owner saw the count before the build.
- Every ignored row above is a build error, as a type and as a builder.
- The two rows that are right today still build and give the same answers.
- The release notes name the new error.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
