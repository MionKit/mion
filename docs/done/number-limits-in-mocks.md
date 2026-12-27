---
type: fix
spec: full-plan
size: small
final-size: small
status: done
created: 2026-12-27
---

# Number and bigint mocks can leave their limits

## Size

`small`: one helper in the number mock and two lines in the bigint one, plus tests.

Final: `small`, as planned.

## Intent

`createMockDataFn<T>()` promises a value `validate<T>` accepts. For some limits it gives values outside them:

| Type | Today, 200 seeds |
| --- | --- |
| `TF.Number<{min: 200000}>`, `{max: -200000}`, `{min: 1e22}`, `{max: -1e22}`, with and without `integer` | 200 invalid: the missing side ends at ±99999 |
| `TF.Number<{gt: 200000; lt: 300000}>` | 200 invalid, same reason |
| `TF.Number<{gt: 5; lt: 5.5}>` | 118 invalid: the limits move by 1 and cross |
| `TF.Number<{min: 5; lt: 5.5}>`, `{gt: 5; max: 5.5}` | 200 invalid, same reason |
| `TF.Number<{gt: 5.5; lt: 7; integer: true}>` | 200 invalid: always 7, only 6 is right |
| `TF.BigInt<{min: 5n; gt: 0n; max: 9n}>` | 83 invalid: `gt` replaces `min` |
| `TF.BigInt<{max: -5n; lt: 0n; min: -9n}>` | 86 invalid: `lt` replaces `max` |

Owner, 2026-12-27: fix them. Seeded values may change only for types that can give a wrong value today.

## Change

- `mockNumberFormat.ts`: when the two ends of the range are crossed, there is no `multipleOf`, and the span drawn today
  leaves the real limits, the draw is made between the real limits.
  - Crossed ends alone are not the test. `{gt: 5; lt: 6}`, `{gt: 99999}`, `{min: 100000; integer: true}` and
    `{min: 200000; multipleOf: 10}` cross too and are always right: they keep every value.
  - A missing side is 199998 away, as in bigint, or as far as the limit itself when that is more: next to 1e22 a smaller
    step is lost in rounding.
  - Plain numbers are drawn 1% in from each end, so an exclusive limit is never drawn.
  - Still one draw, and the range depends on the parameters only, so generated mocks can print it.
- `mockBigIntFormat.ts`: with both `min` and `gt` the higher one counts, with `max` and `lt` the lower one. The build
  refuses the pair unless one of them is 0.

## Tests

- Each type above, as a type and as a builder. The types that must not move keep pinned seeded values.
- A very small gap, `{gt: 5; lt: 5.0000000001}`: every mock is inside.
- Against main: a grid of limits, `integer`, `float` and `multipleOf`. Where all values were valid, the same values and
  number of draws. Where a value fits, every mock is valid.

## Docs

- The mocking guide: with `nonDataTypes` off, a list, a record or an optional tuple slot of a buffer still throws. The
  owner keeps that as it is.
- The parts of the generated mocks that describe these two generators.

## Limits

- `integer: true` with `multipleOf: 1.5` cannot happen: the build refuses it.
- Limits that no value fits (`{gt: 5; lt: 5.5; integer: true}`) still give an invalid mock.
- `{min: 200000; multipleOf: 10}` always gives 200000. Right, so it stays.
- Found, not built: the build does not count a limit of `0`, so `{min: 5; max: 0}` builds and no value can pass it.
- Found, not built: two exclusive limits only a few representable numbers apart, `{gt: 1e16; lt: 1e16 + 4}` or
  `{gt: 5; lt: 5.00000000000002}`, can mock the limit itself. Every mock of these was invalid before.
- Crossed limits that stay as they are, `{gt: 5; lt: 6}`, give the limit itself only for one draw in four billion.
