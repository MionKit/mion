---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# The JSON encoder drops a value that no member of a union takes

## Size

`medium`: one place in the encoders, but every strategy and the speed of correct values are at stake.

## Order

The owner has not picked it yet.

## Intent

Data is never lost without a word. The JSON functions expect a valid value and do not validate, so this happens only with
a value the type already refuses.

## Context

Run on `main`, 2027-01-01:

```ts
type Holder = {v: TF.String<{maxLength: 3}>} | {v: Date};
createJsonEncoderFn<Holder>()({v: 'abcd'} as Holder); // '{}', `v` is gone
type Value = Date | TF.Email<{transform: {trim: true}}>;
createJsonEncoderFn<Value>()(' A@B.co ' as Value); // throws
```

So one wrong value throws and the other disappears.

## Direction

Make the first throw like the second. Measure a correct value before and after: it must not get slower. If it does, show
the owner the numbers and a line in the guide instead.

The implementer plans the details.

## Docs

The JSON guide, where it says that encoders do not validate: one line.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Both examples throw in every strategy, on Node and in a native program, through both call shapes.
- The speed of correct values is measured and in the PR.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
