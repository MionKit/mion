---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-31
---

# A format option of the wrong type is ignored by the build

## Size

`complex`: a new build error for every built-in format. Breaking.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once).

## Intent

A format option whose value has the wrong type is a build error, like an unknown option.

## Context

```ts
createValidateFn<TF.String<{maxLength: 'x'}>>(); // no limit
createValidateFn<TF.Number<{integer: 'yes'}>>();
```

- TypeScript refuses both. The build and the editor plugin say nothing, and Vite does not check types.
- Only the type form is open. A builder is an error already: `TF.string({maxLength: 'x'})` says that the builder does
  not take these options.
- An unknown option and a value that is not one exact value (`{max: number}`) are errors already.
- mion has one Go list of the options of each built-in format, nested: `FormatParamsByName` in
  `ts-go-runtypes/pkg/schemadoc/format_params.go`. It holds names only.
- `mockParamFits` in `ts-go-runtypes/pkg/cachegen/typefunctions/formats/mock_params.go` knows the type of most options,
  to keep a wrong value out of a mock. That is a second place that knows about options.
- Owner, 2026-12-31: what mion cannot honour is a build error, never ignored in silence.

## Direction

Give each option in `FormatParamsByName` its type, and check it where the unknown options are found
(`typeid/unknown_options.go`), so the message names the option, in a type and in a builder. Keep one list: `mockParamFits` reads the
types from it, or goes if nothing can reach it any more. A format with the user's own name keeps taking anything.
The implementer plans the details.

## Docs

The type formats overview: extend the line about unknown params.

## Done when

- Both examples are build errors, through both call shapes, and named once. The builder form names the option too.
- Every built-in format has a test for an option of the wrong type.
- The types of the options live in one place.
- The release notes name the new error.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan (approved 2026-12-31, built as one change with the sample and `splitChar` checks)

- Each option in `FormatParamsByName` gets a type. The unknown option check also refuses a wrong type, in a type and in
  a builder, and once per call. `contentEncoding` and `contentMediaType` take only the values of their TypeScript type.
- A TypeScript type test ties the Go list to the public params types: names, types and those values.
- `mockParamFits` and the sample checks that only the mock ran go: a refused type draws nothing.
- Samples: the JS side process runs the format's own transform and its own validation code, as the emitters print them.
  A sample valid as written and invalid after the transform is an error naming the sample, the result and the rule.
  This includes `allowedValues`: refused only if the rewritten value is not allowed (`ignoreCase` counts).
  Samples the build generates are not checked. With no JS runtime: the error a pattern gives already.
- A sample outside the limits as written stays an error, also when the transform would fix it.
- An empty list of samples counts as not given.
- `splitChar` is one character other than `-`: any other never matched a value.
- Not built: checks of generated samples, and of `allowedChars` against a transform.
