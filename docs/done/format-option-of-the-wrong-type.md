---
type: fix
spec: guidelines
size: complex
status: done
final-size: complex
created: 2026-12-31
---

# A format option of the wrong type is ignored by the build

## Size

`complex`: a new build error for every built-in format. Breaking. Built with the other half of the plan below, in one PR.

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

## Plan (approved 2026-12-31, as built)

- Each option in `FormatParamsByName` has a type. The unknown option check also refuses a wrong type, in a type and in
  a builder, and once per call. `contentEncoding` and `contentMediaType` take only the values of their TypeScript type.
  An unknown one in a builder gives the general message that the builder does not take these options.
- A TypeScript type test ties the Go list to the public params types: names, types and those values.
- The sample checks that only the mock ran are gone: a refused type draws nothing.
- Samples: the JS side process runs the format's own transform and its own validation code, as the emitters print them.
  A sample valid as written and invalid after the transform is an error naming the sample, the result and the rule.
  This includes `allowedValues`: refused only if the rewritten value is not allowed (`ignoreCase` counts).
  Samples the build generates are not checked. With no JS runtime, or in a wasm build without the host hook: the error
  that says there is no JS runtime.
- Samples written beside a pattern must match it, also when the pattern has samples of its own.
- A sample outside the length limits as written is dropped, also when the transform would fix it. It is an error when
  none is left.
- An empty list of samples counts as not given.
- `splitChar` is one character other than `-`. The option as written was never honoured for any other. A longer one
  accepted some values by accident.
- Not built, each noted for a todo of its own: checks of generated samples, and of `allowedChars` and
  `disallowedChars.mockSamples` against a transform.
