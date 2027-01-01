---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# The dev server keeps some old facts about a type after an edit

## Size

`medium`: three small gaps. Row 1 adds an error to first builds that miss it today.

## Order

After `dev-server-forgets-files-of-nested-types`.

## Intent

An edit in the dev server gives the same result as a fresh build.

## Context

Found while planning that todo, 2027-01-01. `Cache.Rebind` keeps what a known type carries:

| #   | what is kept                                                                                                 | result                                                                                      |
| --- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------- |
| 1   | the `mockSamples` of a format                                                                                | changing them from `['a']` to `['b']` reports `format-sample-conflict` with the old ones    |
| 1b  | same                                                                                                         | `{p: F<['a']>}` and `{q: F<['b']>}` report the conflict in a fresh build, not after an edit |
| 1c  | not the cache: the check reads no list or union                                                              | in a list or a union the conflict is not reported, even in a fresh build                    |
| 2   | the name of a type, and the line where it was first seen                                                     | a renamed type keeps its old name in generated code, two messages can name an old line      |
| 3   | `unplugin.ts`: the base folder of "unknown files, run everything again" is set before Vite's `root` is known | started from another folder, it names wrong paths and does nothing                          |

## Direction

One commit each. Row 1: drop the old samples on an edit first, and only then report in lists and unions, or the fix
invents errors.

## Docs

None.

## Done when

- Each row behaves as a fresh build does, with a test that edits a file.
- The simplify-comments pass ran on every touched source file, as its own commit.
