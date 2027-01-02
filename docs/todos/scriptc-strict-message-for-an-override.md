---
type: fix
spec: guidelines
size: small
status: ready
created: 2027-01-02
---

# A strict native build with an override fails with an unclear message

## Size

`small`: one message of the scriptc target, about 50 to 80 lines with tests.

## Order

With the scriptc strict feature (`feature-scriptc-strict-everywhere/`), which starts when the owner says so.

## Intent

A clear error when something does not work in strict native (owner, 2026-12).

## Context

A program that calls any `overrideX` (`overrideValidate`, `overrideParse` and so on) builds and runs natively, but not
with `scriptc build --strict`. scriptc then reports SC6107 in a wrapper that mion wrote, so the user sees a file and a
function they never wrote, and nothing says "override".

The native guide already says that functions calling an override do not pass `--strict`.

## Direction

- First see if the feature's typed override (the override redirect, parts 1b and 4) makes the call pass strict. Then no
  message is needed, and this todo is dropped.
- Else: a message from `--target scriptc` at the `overrideX` call, which names the type and says that `--strict`
  refuses it. A plain build keeps working, so it is no error there.

The implementer plans the details.

## Docs

The native scriptc page, its line on overrides.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- A strict build of a program with an override passes, or mion's own message names the override.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
