---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# A format limit typed as plain `number` is ignored, with no message

## Size

`complex`: a new build error, which can stop a build that passes today.
Final: the same, plus a two-line type change so an optional `contains` count reaches the check.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Built before the update to scriptc 0.6.1 (owner, 2026-12-31).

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

A build error at the place that uses the type. It names the param and the type it got, and asks for one exact value (the message is under "What shipped").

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

## Owner's answers (2026-12-31)

The owner saw the count: 0 real uses in packages, apps, examples and docs. 12 types would be refused, all of them tests
of the old behaviour.

1. Go on with the build error: yes.
2. `{max?: 5}` is an error too, since it is `5` or nothing. `max: undefined` stays "no limit".
3. Start now, before the update to scriptc 0.6.1.

The orchestrator settled the rest: union params, `minContains` / `maxContains`, a `patternProperties` with no exact keys
and the fields of a `pattern` are refused too, except an optional `message` or `unsafePattern`, which every registered pattern has; the rule covers every param, `mockSamples` and texts included; a user's own
format takes any param; a mistake that has a message already keeps only that one.

## Plan: one check in the params reader (approved 2026-12-31)

1. The reader of a format's params (`typeid/formats.go`) notes each param whose type is not one exact value. A shipped
   format with such a param becomes a refused format, the road that joined formats already use.
2. So each call that names the type reports `format-invalid-params`, in the build and in the editor, and `mion convert`
   leaves the declaration as written.
3. A param set to `undefined` is left out, so `{min: 1; max: undefined}` has the id of `{min: 1}`.
4. A list of unknown length is read as a list, no longer as an object with every array method.
5. `ContainsSlot` (`run-types/src/formats/structural.ts`) keeps the type of the counts, so `{maxContains?: 3}` reaches Go.
6. A call whose argument the literal rule already refused gets no second message.
7. The disk cache goes to version 63.

## What shipped

As planned, plus the pattern fields. The message:
``format-invalid-params: Invalid type-format params: `TF.Number`: `min` is `number`, `max` is `1 | 2`. Write one exact value or leave it out``.

- The fields of a `pattern` were silent too: `{flags: string}`, `{mockSamples: string[]}`. The owner's rule covers them.
- `{min: bigint}` and a date `{min: string}` give this message now instead of their old ones. Only the literal rule of the
  builders, an unreadable pattern and a wrong generator keep their own.
- A list of samples in a variable needs `as const`.
- A member of a type parameter (`max: O['max']`) is refused inside the generic: such a call always dropped the limit.
- In a builder, `TF.number({max: Level.High})` is still refused by the older rule that asks for a literal. The type
  form builds.
- Not here: a whole collection rule object that is a union, and an optional `contains`, `patternProperties` or
  `propertyNames` (the orchestrator, 2026-12-31: its own todo). TypeScript drops those before Go reads the type.
- `TFT.PlainDate<{min: 'tomorrow'}>` is a build error too. A helper let any limit pass that did not start like a date,
  since it could be the text of a wide type. Wide types never get that far now, so the helper is gone.
