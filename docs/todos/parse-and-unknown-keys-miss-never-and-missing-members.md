---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# Parse and unknown keys do not follow the type for `never` and missing members

## Size

`medium`: five small fixes. Breaking for values that passed by mistake.

## Order

Part of the one breaking release, after `validate-object-with-a-never-member`, which touches the same code.

## Intent

The type decides, and every function follows it exactly (owner, 2026-12-31).

## Context

Found while planning objects with a required `never`, 2027-01-01, on `main`:

| #   | type and call                                                                | today                                                                                                       | right                                                            |
| --- | ---------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| 1   | `createParseFn<{a?: never; b: string}>()({a: 1, b: 'x'})`                    | `{b: 'x', a: undefined}`, and `validate` refuses the input                                                  | throws, as `validate` refuses                                    |
| 2   | `never[]`                                                                    | `validate` takes `[]`; parse is a build error and always throws                                             | parse gives `[]`                                                 |
| 3   | unknown keys written as `undefined`, for a value with a declared key missing | writes the missing key as `undefined`; a missing nested object throws `Cannot read properties of undefined` | touches only keys that are there, never throws                   |
| 4   | two classes that clash on a private name, joined with `&`                    | TypeScript says `never`, `validate` takes any object                                                        | refused, like a literal clash                                    |
| 5   | `createJsonEncoderFn<1e999>()(Infinity)`, an enum member that is `1 / 0` too | `null`, which `validate` then refuses                                                                       | a build error for the JSON functions, as JSON has no such number |

- Row 1 loses data in silence.
- Row 4: no member is `never`, so the rule for a `never` member does not see it. Skip it if it needs more than a few
  lines: very rare.

## Direction

One commit each. The implementer plans the details, and says first what each unknown keys function promises for a value
that is not valid.

## Docs

None, unless the page on unknown keys says something else than row 3.

## Done when

- Each row gives its "right" column, through both call shapes, with a test that fails on `main`.
- The release notes name rows 1 and 2.
- The simplify-comments pass ran on every touched source file, as its own commit.
