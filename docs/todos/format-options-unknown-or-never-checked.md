---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-31
---

# A misspelled format option is ignored, and serializers skip the option checks

## Size

`complex`: a new build error, and an existing check at more call sites. Breaking.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

An option mion does not know, or a wrong one, is a build error for every function.

## Context

Each example was run on `main`, 2026-12-30. No message for any of them:

```ts
createValidateFn<TF.String<{maxLenght: 5}>>(); // takes any length
createValidateFn<TF.Number<{max: 5; mni: 1}>>();
createValidateFn<TF.FormattedArray<string[], {maxItems: 5; minItem: 2}>>();

createJsonEncoderFn<TF.Number<{min: 9; max: 1}>>(); // createValidateFn gives `format-invalid-params`
```

- `TF.Number<{mni: 1}>` alone is an error already, from TypeScript (TS2559).
- A bad regular expression is silent at a serializer too.
- Owner, 2026-12-31: both are build errors. What mion cannot honour is never ignored in silence.
- Rejected: doing it in TypeScript, it makes the format types heavier.

## Direction

1. Unknown option: ``unknown option `maxLenght`, did you mean `maxLength`?``, from the one list of options each format
   has. Built-in formats only: a format with the user's own name keeps taking any option.
2. Wrong options: check once per call site, for every function, as the mocks do. One error per type, not one per
   function.

Check our own examples and packages first. The implementer plans the details.

## Docs

The type formats overview: one line. The diagnostics page if a code is added.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every example is a build error, as a type and as a builder, through both call shapes, and named once.
- A user's own format builds with any option.
- The release notes name the new errors.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
