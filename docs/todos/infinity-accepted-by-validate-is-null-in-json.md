---
type: fix
spec: guidelines
size: small
status: ready
created: 2027-01-01
---

# A number that validate accepts is written as `null`

## Size

`small`: one option of validate, or one line in its docs.

## Order

Any time. The owner picks the way with the plan.

## Intent

Same type, same result everywhere (owner, 2026-12-31).

## Context

Run on `main`, 2027-01-01:

```ts
createValidateFn<{n: number}>(undefined, {numberMode: 'typeof'})({n: Infinity}); // true
createJsonEncoderFn<{n: number}>()({n: Infinity}); // '{"n":null}'
createJsonDecoderFn<{n: number}>()('{"n":null}'); // {n: null}: the number is lost, no message
createJsonParseFn<{n: number}>()('{"n":null}'); // throws: expected number at $.n
```

Only with `numberMode: 'typeof'`. Without it validate refuses `Infinity`.

## Direction

| way                                                   | for             | against                              |
| ----------------------------------------------------- | --------------- | ------------------------------------ |
| a. the option's docs say JSON cannot hold such values | nothing to slow | the loss stays silent                |
| b. the encoder throws on them                         | no silent loss  | a check per number, for every caller |

Recommended: **a**: the user asked for the looser check, and the default is right.

## Docs

The validate guide, the part on `numberMode`.

## Done when

- The chosen way is documented, and pinned with a test.
- The simplify-docs pass ran on the touched page, as its own commit.
