---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-31
---

# Wrong sample values and an empty `splitChar` give invalid mocks

## Size

`complex`: new build errors in the format option checks. Breaking.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

A sample the user wrote must be a valid value, else the build says so.

## Context

Each example was run on `main`, 2026-12-30.

| type                                                                            | today                       | right                      |
| ------------------------------------------------------------------------------- | --------------------------- | -------------------------- |
| `TF.String<{minLength: 3; mockSamples: ['  x  ']; transform: {trim: true}}>`    | mocks `'x'`, 200 of 200     | build error                |
| `maxLength: 3`, sample `'aaa'`, a transform that writes `bbb` for `a`           | mocks `'bbbaa'`             | build error                |
| `TF.String<{mockSamples: []; pattern: {source: '^a+$'; mockSamples: ['aaa']}}>` | the mock always throws      | uses the pattern's samples |
| `TF.StringDateTime<{…; splitChar: ''}>`                                         | `'3530-03-2423:21:59.630Z'` | build error                |

- `splitChar`: the validator reads `''` as `T`, the mock as nothing.
- Owner, 2026-12-31: bad sample values are a build error.

## Direction

1. Run the format's transform on each sample at build time, then check the result against the format's limits.
2. An empty list of samples counts as not given.
3. `splitChar: ''` is a build error.

The implementer plans the details.

## Docs

The string and date format pages, existing parts on `mockSamples` and `splitChar`: one line each.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Each row gives its right result, as a type and as a builder.
- The release notes name the new errors.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan (approved 2026-12-31, built as one change with the option types)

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
