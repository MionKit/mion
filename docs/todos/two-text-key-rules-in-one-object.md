---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# Of two text key rules in one object, only the first is used

## Size

`medium`: a new build error in one place. Breaking for the types it names.

## Order

Part of the one breaking release, after `uppercase-text-types-accept-any-value`. That work makes the first example
build, with a wrong check, so this must ship with it.

## Intent

What mion cannot honour is a build error, never a wrong check (owner, 2026-12-31).

## Context

Found while planning the text types work, 2027-01-01:

```ts
type T = {[k: Uppercase<string>]: number; [k: string]: number | string};
createValidateFn<T>()({ab: 'x'}); // false, should be true: only upper case keys need a number
type S = {[k: string]: number | string; [k: Uppercase<string>]: number};
createValidateFn<S>()({AB: 'x'}); // true, should be false
```

- Two branded string keys (`string & {__brand: 'x'}`) in one object have this bug today.
- mion reads each of these keys as plain text, and no key reaches the second rule (`orderIndexSignatures` in
  `typefunctions/kinds.go`).
- `T` and `S` have the same id, so they share one function: with both in one program, the one read first decides for
  both. The error must fire for both orders.
- Its mocks fail, and its typed output has the same key twice.

## Direction

A build error when an object has two or more key rules that mion reads as plain text and whose values differ. Rules with
the same value type are one rule. Template keys and format keys that are checked stay as they are. The implementer
plans the details.

## Docs

The generated diagnostics page.

## Done when

- The example and the branded one are a build error that names both keys, through both call shapes.
- `{[k: string]: A; [k: number]: B}` and template keys beside a text key build as today.
- The release notes name the new error.
- The simplify-comments pass ran on every touched source file, as its own commit.
