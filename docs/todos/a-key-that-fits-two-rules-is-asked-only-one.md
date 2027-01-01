---
type: fix
spec: guidelines
size: complex
status: ready
created: 2027-01-01
---

# A record key that fits two rules is checked against only one of them

## Size

`complex`: validate, errors, parse, the encoders and the mocks read key rules, and some values that pass today are
refused.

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
