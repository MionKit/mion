---
type: fix
spec: guidelines
size: complex
final-size: complex
status: ready
created: 2027-01-01
---

# A record key that fits two rules is checked against only one of them

## Size

`complex`: validate, errors, parse, the encoders and the mocks read key rules, and some values that pass today are
refused.
Final: complex. One order for the key rules, one more case of an existing build error, no joined rule.

## Order

Part of the one breaking release, after `two-text-key-rules-in-one-object`.

## Intent

The type decides, and every function follows it exactly. Same type, same result everywhere (owner, 2026-12-31).

## Context

Found while planning the text key rules, 2027-01-01, on `main`:

```ts
type T = {[k: `id-${string}`]: number | string; [k: `${string}-1`]: number};
createValidateFn<T>()({'id-1': 'x'}); // true, should be false: the key fits both rules
```

- TypeScript asks for both rules. mion asks only the first written.
- Both orders of the two rules share one id, so one function: the type the build reads first decides for both.
- The same for two formats that overlap, and for a template beside the same template with a format.
- A joined record hides the wider rule: `Record<string, number> & Record<number, number | string>` accepts
  `{1: 'x'}`. Only a join can write this: in one object TypeScript makes the narrower rule fit the wider one.
- Two rules that mion reads as plain text are a build error, done in `two-text-key-rules-in-one-object`.

## Direction

A key must pass every rule it fits. Where one rule's value already fits the other's, as in any single object with a
narrow and a wide key, keep today's code: no record gets slower for nothing. Two rules that write a value differently in
JSON (a `Date` and a `string`) have no value that fits both: say in the plan what each function does, and if a build
error is the better answer there. The implementer plans the details.

`patternProperties` keep their rule: the pattern decides alone.

## Docs

The collections page, if it says which rule a key follows.

## Done when

- The examples are right in every function, in both written orders, through both call shapes, each with a test that
  fails on `main`.
- Generated code of records with one rule, or with a narrow and a wide one, stays byte for byte.
- The release notes name the values that are refused now.
- The simplify-docs and simplify-comments passes ran, each as its own commit.

## Plan: the narrower value goes first (approved 2027-01-01)

For two rules whose keys can overlap:

1. One value fits the other: the rule with the narrower value is asked first, even when its key is the wider one.
2. The same when one value is only plainly assignable to the other, in one direction.
3. Else the build error `data-key-rules-conflict`, which names both keys and both values.

Ties go by key id, so both written orders give one function. A pair in a circle is an error too. Keys never overlap when
their fixed start or end differs, or when they are two exact formats (an email is no uuid). Cache version 79.

## As built

- `OrderKeyRules` and `KeysOverlap` (`schemadoc/key_overlap.go`) hold the rule. The functions, the mocks, the error and the
  JSON schema all use them. Which value fits which comes from the checker, kept on the internal `WrittenRule`.
- A rule that no key reaches is dropped. So `Record<string, number> & Record<number, number | string>` is read as numbers.
- `{[k: number]: {a: number}; [k: string]: {a: number; b?: string}}` refuses `{1: {a: 1, b: 5}}`, as TypeScript does.
- Typed output of a joined record with a wider number key did not compile. Its text key now prints both values.
- The id of an object holds which value fits which, unless it is the usual case, a value that fits the one of the text key.
  `Uppercase<string>` has the id of `string` but fits other values, so one id could mean two orders.
- Mocks and JSON schemas list the rules in the same order. Seeded mocks of a type with two or more key rules can change.
- Downgraded to a warning, the error leaves today's function in the new order: a shared key follows one rule.

Not covered:

- Two values that each fit the other, such as `{a; b?}` and `{a; c?}`: the rule of the narrowest key is asked alone.
- `{a: number}` beside `Record<string, number>`: the first counts as the narrower one.
- A type read from a written `{…}` value: TypeScript does not count its missing optional fields.
- A value TypeScript takes but does not call a subtype, such as `{kind: 'a'}` beside `{kind: string; note?: string}`: the
  first counts as the narrower one, so `note` is neither checked nor kept under a key both rules take.
- A pair mion cannot judge counts as overlapping: two versions of a uuid, a template beside a format, or two templates with
  the same start and end, such as `a${number}` and `a${number}b${number}`.
