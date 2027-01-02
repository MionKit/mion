---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-31
---

# A `contains` rule that no item of the list can meet builds with no message

## Size

`small`: one more question in a check that exists. Breaking: such a type stops building.
Final: small, as planned.

## Order

The owner decided on 2027-01-02: build it for the one breaking release. What mion cannot honour is a build error.
After `object-joined-with-a-primitive`, which refuses a `contains` whose
own type has no value.

## Intent

A list type with no valid value is a mistake of its author. The build can say so.

## Context

```ts
createValidateFn<TF.FormattedArray<string[], {contains: number}>>(); // builds, and refuses every list
```

- The items are texts and one of them must be a number, so no list is valid. The mock throws "no value can satisfy it".
- `contains: never` has the same effect, and is a build error with the todo above.
- About four mock tests use such a type on purpose. They would have to change.

## Direction

Ask only for kinds that can be told apart for sure (text, number, bigint, boolean, literals). When in doubt, build.
`minContains: 0` stays fine.

## Docs

The generated diagnostics page.

## Done when

- The example is a build error, for lists, sets and maps.
- A `contains` that some item can meet never is.
- The simplify-comments pass ran on every touched source file, as its own commit.

## Plan: one more question in the check (approved 2027-01-02)

- `ContainsNoValue` (`typefunctions/invalid_params.go`) also asks if one entry can be of the `contains` type. The
  answer is the one behind the mock's "no value can satisfy it" (`mock_impossible.go`), so the two agree.
- The error is `format-invalid-params`, at every call: "no entry can match `contains`, so no value passes. Write a
  type an entry can have, or `minContains: 0`".
- Refused: text, number, bigint, boolean, `null`, `undefined`, literals and enums of different kinds; an object, a
  list or a built-in against one of them. For lists, tuples, Sets, and each half of a Map's `[key, value]` pair.
- Builds, as before: the same kind (`'a'[]` with `contains: 'b'`, an email with a UUID), two object types, `unknown`,
  `any`, `{}`, `object`, a union with one member that fits, a tuple with a rest, and `minContains: 0`.
- Builds too: a count the entries cannot reach (`[string, number]` with two numbers asked). It is another question.
- An `overrideValidate` on the list, the entry type or the `contains` type builds: it may take any value. An object of
  the user's own that holds such a list still reports it, and so does `contains: never` on a list with its own
  validator.
- A type with another params mistake keeps only that message.
- `mion` reads no JSON schema, so no schema of a user can stop building.
- Measured on every package: 26 calls stop, all in five test files, which mark each call as expected.
