---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-27
---

# scriptc: a small difference from the JavaScript build

## Size

`small`: one case, most likely a change in scriptc itself.

## Intent

The same code must give the same answer in a native build (scriptc) and in JavaScript. One case does not.

## Context

Seen while building the branded texts, 2026-12-27. Not run again for this todo, so check it first:

| code                                                           | JavaScript  | scriptc              |
| -------------------------------------------------------------- | ----------- | -------------------- |
| ``type Id = `id-${string}` & {unit?: ['kg']}``                 | builds      | build error `SC2009` |

- A brand whose mark holds a tuple. `` `id-${string}` & {__brand: 'x'} `` builds, and so does
  `string & {unit?: ['kg']}`.
- No prior discussion.

## Direction

Make a small example with no mion code, and report it to scriptc. Until then list it as a known limit.

The implementer plans the details.

## Docs

The native scriptc guide page, existing table of known limits: the case.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The case is in the guide, and reported.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
