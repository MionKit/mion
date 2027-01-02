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

Two questions, in this order:

1. **Members of one kind: the full check decides, as today.** Only the rule tells them apart (owner, 2027-01-02), and parse
   then checks the value against the member the JSON names. Run on `main`, 2027-01-02, must stay as it is:
   ```ts
   type Short = TF.String<{maxLength: 3}>;
   type Long = TF.String<{minLength: 7}>;
   // {t: Short; a?: string} | {t: Long; b?: string}, and Short | Long alone
   type List = TF.FormattedArray<(string | Date)[], {maxItems: 1}> | TF.FormattedArray<(number | Date)[], {minItems: 2}>;
   // [date] is written as [0,…] and [date, date] as [1,…]: by kind alone both members fit both values
   ```
2. **The kind decides when no member takes the value, or when no other member has that kind.** `'abcd'` in `Short | Date` is
   the text member. Among several members of its kind, the first one by the fixed order that keeps all its keys.

- A right value is written exactly as today, and not slower. Measure both, and the size of the code.
- A value of no member's kind (only after a cast) behaves as today.
- Read first why the full check is there: the done specs on union members and on lost keys.

The implementer plans the details.

## Docs

The JSON guide, where it says that encoders do not validate: one line.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Both examples are written with all their data in every strategy, on Node and in a native program, through both call
  shapes, and the JSON of every right value is the same as before.
- The examples of step 1 are tests, on the boundary of each rule.
- The speed of correct values is measured and in the PR.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
