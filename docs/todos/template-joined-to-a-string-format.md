---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# A template joined to a string format follows only one of the two rules

## Size

`complex`: the JSON schema, the mocks, the format rewrites and `mion convert` each need to follow two rules.

## Intent

`` `id-${string}` & TF.String<{maxLength: 6}> `` has two rules: the text starts with `id-`, and it has at most 6
characters. Validate, errors and parse check both. The rest follows one of them.

## Context

Checked on `main`, 2026-12-27:

| part                                              | today                                                                        |
| ------------------------------------------------- | ---------------------------------------------------------------------------- |
| validate, errors, parse                           | right, both rules                                                            |
| mock                                              | **wrong**: 199 of 200 values are invalid                                     |
| JSON schema                                       | only the format's rules, the pattern is missing                              |
| `mion convert --to builders`                      | **wrong, silently**: writes `TF.string({maxLength: 6})`, the pattern is lost |
| a format that rewrites text (`trim`, `lowercase`) | the text is checked, not rewritten                                           |
| a record key                                      | the format is not checked, the same as for a plain string format             |

- The owner chose to stop at validate, errors and parse when the two rules were joined (2026-12-26). This todo holds
  the rest.
- `mion convert` is the worst one: it changes what the user's type accepts and exits as if all went well.

## Direction

1. `mion convert` refuses the type with its usual message instead of losing the pattern. This can land on its own, first.
2. The JSON schema writes both: the pattern of the template next to the format's own rules, joined with `allOf` when the
   format has a pattern too.
3. The mock draws a value that fits both. Simple way: draw from the template with free parts as long as the format
   allows, check the result, draw again a fixed number of times, then throw as it does for a pattern with no sample.
4. The rewrite: decide with the owner. `lowercase` on `` `ID-${string}` `` breaks the template by itself.

The implementer plans the details.

## Limits

Record keys stay as they are for every string format.

## Docs

The page on source conversion, existing section "Shapes That Do Not Convert": one row, if step 1 is a refusal. The page
on JSON schemas, only if the document for this type is described there.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Mocks of the example validate for 2000 seeds.
- The JSON schema refuses `'id-12345678'` and `'zz'`.
- `mion convert` no longer changes what a type accepts without a message.
- The owner decided step 4.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
