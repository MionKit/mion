---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-27
---

# Other places the build prints wrong for JavaScript

A bell, an unprintable character past U+FFFF, half a character (`'\ud800'`) and an infinite number are right in literals,
enum values, property names, `replace` rules and the validator of a template text. These places are not.

## Order

After the breaking release (owner, 2026-12-31).

## Problem

```ts
type Moment = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'ISO'}; splitChar: '\x07'}>;
createValidateFn<Moment>()('2020-01-01\x0710:00:00Z'); // false, should be true
createValidateFn<Moment>()('2020-01-01a10:00:00Z');    // true, should be false

createValidateFn<TF.Number<{max: 1e999}>>()(5); // throws: Inf is not defined
```

Run and seen in JavaScript:

1. **Date-time `splitChar`.** The date-time emitters and the bound check generator quote it with Go's `strconv.Quote`.
2. **Infinite number bound.** The number printer the format emitters share (`FormatNumber`) writes Go's `+Inf`. In
   `--emit-mode ts` the same type fails with `TS2304: Cannot find name 'Inf'`. The type graph also loses the whole format
   without a message: `getRunType<TF.Number<{max: 1e999}>>().formatAnnotation` is `undefined`, since the annotation writer
   skips a value that JSON refuses.

Items 3 to 7 were run and seen in JavaScript too (2026-12-30). Item 8 was not, so show it failing first:

3. **Credit card `separators`.** The string formats' param printer uses `strconv.Quote`: `separators: '\x07'` accepts `a`.
4. **Character and value lists.** `allowedChars: {val: '\ud800'}` refuses `'\ud800'`: the string formats' own regular
   expression escaper turns it into three U+FFFD.
5. **JSON Schema of a template text.** The pattern of `` `a\udfff${number}` `` holds three U+FFFD, so it refuses the type's
   own value (`EscapeRegexLiteral`).
6. **One shared function for two types.** Two email types whose `replaceAll` differs only in `'\ud800'` and `'\ud801'` share
   the first one's function: the sharing key is JSON, which writes both as U+FFFD (`ParamsKey`).
7. **Format params in the type graph.** `searchValue: '\ud800'` and `mockSamples: ['\ud800']` are three U+FFFD there, and a
   mock reads its samples from it.
8. **Printed TypeScript type of a template text.** `escapeTemplateText` keeps the three raw bytes, which are not valid UTF-8.

## Guidelines

- Quoted text: `jsquote.GoForm` in place of `strconv.Quote`. Regular expressions and raw text: `jsquote.HalfCharacter`, as
  the validator of a template text does.
- Infinite number: `1e999` or `-1e999`, the spelling `schemadoc.FormatNumberLiteral` has.
- The type graph's format params keep the JSON form for everything else.
- Every ordinary text and number keeps its bytes. No new code in a generated function.
- Bump the disk cache version: stored functions hold the wrong text.

## Done when

- The examples above give `true`, `false`, and a validator that accepts 5.
- Each place in the list has a test that fails today.
- The committed suites compile to the same output as before.
