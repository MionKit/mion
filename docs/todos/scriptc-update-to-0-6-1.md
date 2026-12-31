---
type: chore
spec: guidelines
size: medium
status: ready
created: 2026-12-31
---

# Update scriptc from 0.5.1 to 0.6.1

## Size

`medium`: a version bump, four workarounds that go, and full native suites.

## Order

After the two first fixes (`mion convert` refusing a joined template, the mock options). Before the breaking release and
before the scriptc strict feature starts (owner, 2026-12-31). Its own small PR.

## Intent

Run on the newest scriptc and drop the code that only worked around bugs it fixed.

## Context

All 29 repros were run on 0.6.1, 2026-12-30. The full suites were **not**. Four bugs are fixed, the other 25 are the
same:

| bug | what 0.6.1 fixes                                          | what goes                                                 |
| --- | --------------------------------------------------------- | --------------------------------------------------------- |
| 1   | a list passed to an untyped call was copied               | `UntypedErrorCollectors`, its guide row                   |
| 3   | a literal of a recursive JSON type threw                  | `LooseJsonSchemaBuilder`                                  |
| 15  | a record beside a union of a record and an object crashed | the index key detour in the mocks, two solo test binaries |
| 18  | `new Date(text)` was slow when `text` was narrowed        | `CastsDateConstructorArg`                                 |

- The two solo binaries are `compactWireForm` and `mockIndexKeys`. `jsonSchemaClosedness` can take its bare index
  signature back.
- **The cost:** strict findings (SC6107) go up. An encoder and parse program goes from 0 to 3, all in the parse error
  file of run-types. A validator goes from 1 to 4, a mock program from 51 to 53.
- Owner rule: strict pins only go down. So type the parse error file in this PR. What cannot go down is shown to the
  owner.
- 0.6.1 does not fix the collection with a brand (bug 6), so what waits for it keeps waiting.

## Direction

1. Bump the pin. Run every scriptc suite, strict and not, with fixed tuples too.
2. Mark the four bugs fixed in the workaround registry. The registry and contract tests then name what to delete.
3. Run the other repros again, and set 0.6.1 as their version.
4. Correct the lines of the strict feature's plans that call these four bugs open, or name 0.5.1.

The implementer plans the details.

## Docs

The native scriptc guide and the configuration page: the version, and the rows of the fixed bugs go.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every scriptc suite passes on 0.6.1, and no strict pin is higher than before without the owner's yes.
- None of the four workarounds is left in the generator, the library or the tests.
- Every open repro says what 0.6.1 does.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
