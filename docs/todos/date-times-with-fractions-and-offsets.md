---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# Fractions of a second are read wrong, and offsets are ignored

## Size

`complex`, since it is breaking: the time reader has a Go copy and a JavaScript copy, and limits, validators and mocks
all use it.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

`10:00:00.5Z` is half a second past ten. A limit must compare the instants the texts stand for.

## Context

Run on `main`, 2026-12-27:

```ts
// 1. The digits after the dot are read as whole milliseconds: `.5` is 5 ms, not 500.
type Late = TF.StringTime<{format: 'ISO'; min: '10:00:00.100Z'}>;
createValidateFn<Late>()('10:00:00.5Z'); // false, should be true
createValidateFn<Late>()('10:00:00.500Z'); // true

// 2. The offset of a limit is ignored: this is read as 10:00 UTC, not 05:00 UTC.
type Since = TF.Date<{min: '2020-01-01T10:00:00+05:00'}>;
createValidateFn<Since>()(new Date('2020-01-01T06:00:00Z')); // false, should be true
```

- Cause of 1: `Number(secParts[1])` in `formats/datetime/dateTime-pure-fns.ts`. The Go reader of limits has to agree.
- Cause of 2: `isoTimeMs` in `formats/datetime/literals.go` drops the offset **on purpose**: "comparison is
  wall-clock, as on the JS side".
- Owner, 2026-12-31: date limits compare **real moments**, and the offset counts for text formats too.
- Owner, 2026-12-31: a time with an offset and no date compares by its time of day in UTC. `01:00:00+05:00` is
  `20:00:00Z`, so it passes `min: '10:00:00Z'`. The day it falls on does not count.

## Direction

1. Read the digits as a fraction, whatever their number, in both copies. More than three digits: cut to milliseconds.
2. Limits with an offset use it, for `TF.Date`, the Temporal types and the text formats. Values with an offset too.

The implementer plans the details.

## Tests

One shared table of spellings with the expected instant, run against both copies: 1, 2, 3, 6 and 9 digits, `Z`, `+05:00`,
`-05:00`. Mocks of limits with fractions stay valid.

## Docs

The date and time formats page says how a text with an offset compares.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Both examples give the right answer, and the two copies agree on the table.
- Text dates and times with an offset compare by the moment they stand for. The release notes name it.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
