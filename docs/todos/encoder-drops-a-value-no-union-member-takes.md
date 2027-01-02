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

Picked by the owner on 2027-01-02, before the breaking release. After the change that checks a shared property of a
union once: same code.

## Intent

Encoding never fails and never loses data because a value breaks a format rule (owner, 2027-01-02). It runs after the
route and every middleware, so no server code can handle an error there. Without a union the value is written as it is:
`{v: TF.String<{maxLength: 3}>}` with `{v: 'abcd'}` gives `{"v":"abcd"}`. A union must do the same.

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

- The encoder asks which member a value is, not if it is valid. Here: is it a text, is it a `Date`.
- A format rule stays in that question only where it is needed to tell two members apart that are written differently.
- A right value is written exactly as today, and not slower. Measure both, and the size of the code.
- A value of no member's kind (only after a cast) behaves as today.

The implementer plans the details.

## Docs

The JSON guide, where it says that encoders do not validate: one line.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Both examples are written with all their data in every strategy, on Node and in a native program, through both call
  shapes, and the JSON of every right value is the same as before.
- The speed of correct values is measured and in the PR.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
