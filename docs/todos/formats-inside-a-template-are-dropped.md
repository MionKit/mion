---
type: fix
spec: guidelines
size: medium
status: blocked
created: 2027-01-01
---

# A format inside a template loses its rules with no message

## Size

`medium`: a build error is small; checking the format inside the text is bigger and may be a new feature.

## Order

Blocked: the owner picks an option. After `branded-templates-inside-other-types`. Breaking, so best in the one breaking
release.

## Intent

What mion cannot honour is a build error, never silently ignored (owner, 2026-12-31).

## Context

Found while planning the text types work, 2027-01-01:

```ts
createValidateFn<`x-${TF.Email}`>()('x-zz'); // true: the email rule is gone
createValidateFn<`x-${TF.Int8}`>()('x-999'); // true: the limits are gone
createValidateFn<`x-${string & {a: string}}`>(); // builds, but no value is both a text and an object
```

- mion keeps only the base of the placeholder: any text, or any number.
- A plain brand (`string & {__brand: 'x'}`) has no rule to lose, so it stays fine.
- The third line is a build error everywhere else since the object joins work.

## Direction

| option                                      | for                            | against                               |
| ------------------------------------------- | ------------------------------ | ------------------------------------- |
| a. A build error for a format with rules    | small, no rule lost in silence | stops builds that pass today          |
| b. Check the format on its part of the text | the type is followed fully     | two free parts make the split unclear |

Recommended: **a**. The third line is a build error in both.

## Docs

The string formats page, one line, and the generated diagnostics page.

## Done when

- Each example is a build error that names the format or the object, through both call shapes.
- A plain brand in a template builds.
- The simplify passes ran on every touched page and source file, each committed on its own.
