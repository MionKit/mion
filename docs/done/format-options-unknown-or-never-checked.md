---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-31
---

# A misspelled format option is ignored, and serializers skip the option checks

## Size

`complex`: a new build error, and an existing check at more call sites. Breaking.

Final: `complex`, as planned.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Built before the update to scriptc 0.6.1, at the orchestrating session's request.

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
2. Wrong options: check at every call site, for every function, as the mocks did. One error per type and call, not one
   per function.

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

## Plan: one list of options, one check at every call (approved 2026-12-31)

1. One Go list of the options of each built-in format, nested: `pkg/schemadoc/format_params.go`. `GenericParamKeys` and
   the generated `FormatSampledParams` are gone. Two tables still name options and are tied to the list by a Go test:
   the error samples (`formats/errorkeys.go`) and the converter's collection table. `mockParamFits` and `ruleKeys` in the
   mock code still name options and are not tied: they hold value types the list does not have. A type test ties the TypeScript
   params, nested ones included, to the list. `KNOWN_PARAMS` in the mocks is tied to the params by its own type.
2. Unknown option in a type: found in the one params reader (`typeid/formats.go`, `typeid/unknown_options.go`). The type
   becomes a refused format, with ``unknown option `maxLenght`, did you mean `maxLength`?``. No close name: the message
   lists the options. Nested options are named by path (`allowedValues.vals`). Several mistakes in one type share one
   message that names them all: unknown ones, values that are not one exact value, and params written twice. Two
   spellings of one bound, or limits no value fits, show up after those are fixed.
3. `run-types/src/formats/structural.ts` passes unknown options of arrays, sets, maps and objects on to Go. The type
   cost went down (array 475 to 469, record 517 to 511, object 661 to 655).
4. Unknown option in a builder, or in `registerFormatPattern`: found at the builder call
   (`resolver/builder_options.go`), because TypeScript drops the options there before Go reads the type.
   Same list, code and message. An argument the literal rule refuses keeps only that message.
   Options that land in the place of the builder's id are an error too, because none of them would count:
   `TF.domain({maxLength: 100, maxParts: 2})`, `TF.int8({min: 1})`, `TF.string({maxLength: 'x'})`. An unknown name wins
   over this message.
5. Wrong options: `siteFormatDiagnostics` (`resolver/format_site_checks.go`) runs for every call, not only mocks. Each type
   is checked once per session, and again after a file changes.
6. A pattern `source` or `generator` that is not one exact value is an error at a serializer too, by the same check.

Decided with the owner's stand-in:

- A project that only encodes can now see "no JavaScript runtime" or "cannot generate samples" for its patterns,
  as at a validator.
- An option of the wrong type in a type (`TF.String<{maxLength: 'x'}>`) is not part of this: the list has no types yet, and the code that
  knows them is in the mocks, which another change was editing. `minContains` without `contains` is not either: the type
  drops it for the same reason as the other lost collection rules. Both are open todos.

Differences from the plan:

- The error for options a builder does not take, found by the review. The build lost them all in silence.
- A swapped pair of letters counts as one typo, so `mni` suggests `min`. The compare moved to its own small package,
  `pkg/closest`, shared with the function key hints.
- The disk cache version stays: entries of valid types are the same, and these checks never read the cache.
