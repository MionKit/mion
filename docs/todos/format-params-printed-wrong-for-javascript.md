---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-27
---

# Format params the build prints wrong for JavaScript

## Problem

```ts
type Moment = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'ISO'}; splitChar: '\x07'}>;
createValidateFn<Moment>()('2020-01-01\x0710:00:00Z'); // false, should be true
createValidateFn<Moment>()('2020-01-01a10:00:00Z');    // true, should be false

createValidateFn<TF.Number<{max: 1e999}>>()(5); // throws: Inf is not defined
```

1. **Date-time `splitChar`.** The date-time format emitters and the bound check generator quote it with Go's
   `strconv.Quote`, whose `\a`, `\U000e0067` and half characters JavaScript reads as other texts.
2. **Infinite number bound.** The number printer the format emitters share (`FormatNumber`) writes Go's `+Inf`. In
   `--emit-mode ts` the same type fails with `TS2304: Cannot find name 'Inf'`. The type graph also loses the whole format
   without a message: `getRunType<TF.Number<{max: 1e999}>>().formatAnnotation` is `undefined`, since the annotation writer
   skips a value that JSON refuses.

## Guidelines

- `splitChar`: `jsquote.GoForm` in place of `strconv.Quote`. Every ordinary text keeps its bytes.
- Bound: `1e999` or `-1e999`, the spelling `schemadoc.FormatNumberLiteral` has. Every other number keeps its bytes.
- The annotation in the type graph keeps the bound, written as a JavaScript literal and not as JSON.
- Bump the disk cache version: a stored validator holds the wrong text.

## Done when

- The examples above give `true`, `false`, and a validator that accepts 5.
- The type graph holds the infinite bound.
- The committed suites compile to the same output as before.
