---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-27
---

# scriptc: three small differences from the JavaScript build

## Size

`small`: three separate small cases. If one needs a change in scriptc itself, file it there and keep the rest.

## Intent

The same code must give the same answer in a native build (scriptc) and in JavaScript. Three cases do not.

## Context

Seen while building the mock functions and the branded texts, 2026-12-27. Not run again for this todo, so check them first:

| code                                                           | JavaScript  | scriptc              |
| -------------------------------------------------------------- | ----------- | -------------------- |
| `createMockDataFn<symbol>()()`                                 | a symbol    | no value             |
| `createMockDataFn<Color>()({mock: {enumIndex: 9}})`, 2 members | `undefined` | throws               |
| ``type Id = `id-${string}` & {unit?: ['kg']}``                 | builds      | build error `SC2009` |

- Row 1: the public type of a mock is the data-only version of the type, and for a symbol that is `never`. A native build
  trusts the type, so it drops the value.
- Row 2: `undefined` is not a member of the enum either. Throwing is the better answer.
- Row 3: a brand whose mark holds a tuple. `` `id-${string}` & {__brand: 'x'} `` builds, and so does
  `string & {unit?: ['kg']}`.
- No prior discussion.

## Direction

| row | recommended                                                                                           |
| --- | ----------------------------------------------------------------------------------------------------- |
| 1   | nothing in code. A type that is only a symbol has no data, say so in the native guide                 |
| 2   | throw a clear range error in JavaScript too. This is a small breaking change, the owner confirms it   |
| 3   | make a small example with no mion code, and report it to scriptc. Until then list it as a known limit |

The implementer plans the details.

## Limits

Row 1 stays different on purpose.

## Docs

The native scriptc guide page, existing table of known limits: rows 1 and 3.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Row 2 gives the same error in both builds, with a test in both.
- Rows 1 and 3 are in the guide, and row 3 is reported.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
