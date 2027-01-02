---
type: fix
spec: guidelines
size: small
status: ready
created: 2027-01-02
---

# The error for a refused record key does not say that the key is wrong

## Size

`small`: the error text, in every function that lists errors. What is accepted stays the same.

## Order

After the breaking release.

## Intent

An error says what is wrong and where.

## Context

Run on `main`, 2027-01-02:

| call                                                                    | message                                       |
| ----------------------------------------------------------------------- | --------------------------------------------- |
| ``createParseFn<Record<`id-${number}`, number>>()({no: 1})``            | `expected never at $, got object`             |
| `createParseFn<Record<TF.String<{maxLength: 2}>, number>>()({long: 1})` | `expected stringFormat at $.long, got string` |

The value at `long` is a number, so "got string" reads as wrong: it is the key that was checked. The first message names
no key at all.

## Direction

- The path names the key, and the message says that the key is refused, and by which rule.
- Look first at what the error list (`createGetValidationErrorsFn`) gives for both, and keep its shape: `path` and
  `expected` are public. A new field is a question for the owner.
- No change for a key that fits.

The implementer plans the details.

## Docs

The validation page, if it shows such an error.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Both messages name the key and say it is the key that is refused, on Node and in a native program.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
