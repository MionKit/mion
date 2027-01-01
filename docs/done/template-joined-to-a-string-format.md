---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# A template joined to a string format follows only one of the two rules

## Size

`complex`: the JSON schema, the mocks and the format rewrites each need to follow two rules, and there is a new build
error.

Final: as sized.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

`` `id-${string}` & TF.String<{maxLength: 6}> `` has two rules: the text starts with `id-`, and it has at most 6
characters. Validate, errors and parse check both. The rest follows one of them.

## Context

Checked on `main`, 2026-12-27:

| part                                              | today                                                                  |
| ------------------------------------------------- | ---------------------------------------------------------------------- |
| validate, errors, parse                           | right, both rules                                                      |
| mock                                              | throws, 200 of 200: "its rules cannot be read, or no value meets them" |
| JSON schema                                       | only the format's rules, the pattern is missing                        |
| a format that rewrites text (`trim`, `lowercase`) | the text is checked, not rewritten                                     |
| a record key                                      | right, both rules, the mock as well                                    |

- The owner chose to stop at validate, errors and parse when the two rules were joined (2026-12-26). This todo holds
  the rest.
- `mion convert` refuses such a type. That is not this todo.
- `mion api-types` fails on such a type from another library, run on 2026-12-31. A type the project declares is fine.

  ```ts
  // node_modules/lib-user/index.d.ts, used by a route
  export type LibUser = {id: `id-${string}` & TF.String<{maxLength: 6}>};
  // the copy in _outside/ is printed as TF.String<{maxLength: 6}>: the pattern is gone, a wider type
  // exit code 1: "the trimmed declarations do not type-check on their own: the API's type ids changed at …"
  ```

  The id check stops the wrong package, with a message no user can act on. The printer of these copies drops the
  template, and a literal joined to a format goes through the same code. It should print both rules. Refusing in that
  printer instead would keep the import of the library, with a warning.
- Owner, 2026-12-31: a rewrite that would break the template is a build error, any other rewrite is done.
  `lowercase` on `` `ID-${string}` `` breaks it, `trim` on `` `id-${string}` `` does not.

## Direction

1. The JSON schema writes both: the pattern of the template next to the format's own rules, joined with `allOf` when the
   format has a pattern too.
2. The mock draws a value that fits both. Simple way: draw from the template with free parts as long as the format
   allows, check the result, draw again a fixed number of times, then throw as it does for a pattern with no sample.
3. The copy of a library type in `mion api-types` prints the template and the format, joined with `&`.
4. The rewrite: check it against the fixed parts of the template at build time. It would change one → build error.
   Else the text is rewritten, as for a plain string format.

The implementer plans the details.

## Limits

Record keys stay as they are for every string format.

## Docs

The string formats page, existing part on transforms: one line on the build error. The page on JSON schemas, only if the
document for this type is described there.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Mocks of the example validate for 2000 seeds.
- `mion api-types` builds a package whose library type is the example, with the same id on both sides.
- The JSON schema refuses `'id-12345678'` and `'zz'`.
- `lowercase` on `` `ID-${string}` `` is a build error, `trim` on `` `id-${string}` `` is applied. The release notes
  name both.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: both rules everywhere (approved 2027-01-01)

1. JSON schema: the template's `pattern` and `tsTemplate` beside the format's keywords, under `allOf` when the format
   has a pattern too. A literal joined to a format keeps its `const`. The text of a record key does not change.
2. Mock: the draw record keys use already (`mockFittedText`): format and template take turns, and the text must fit
   both. None of 2000 fits: it throws. A literal draws itself.
3. Rewrite: a template joined to a format is rewritten like a plain string. Validate and parse never rewrite.
4. Build errors (`format-invalid-params`) at every call whose type has the join as a value, never for a record key:
   - a rewrite that can change a fixed text or a `${number}`. Each step is judged alone, the case changes together. It
     may refuse a rewrite that happens to fit, and never lets a breaking one pass (a fuzz runs the real rewrite).
   - rules that contradict the template: fixed text longer than `maxLength` or `length`, a fixed character the format
     refuses, no `allowedValues` entry that fits.
5. `mion api-types` prints both, joined with `&`. Literals and record keys too. A number or a bigint joined to a format gets the same fix as a string literal in
   the JSON schema, the mock and this printer.

Left out, because it is a new rule for another type: the format of a literal. Validate does not check it
(`'abc' & TF.String<{maxLength: 2}>` accepts `'abc'`), its rewrite is not run, and neither build error looks at it.
