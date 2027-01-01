---
type: chore
spec: guidelines
size: medium
final-size: complex
status: done
created: 2026-12-31
---

# Update scriptc from 0.5.1 to 0.6.1

## Size

`medium`: a version bump, four workarounds that go, and full native suites.

Final: `complex`. 0.6.1 adds three bugs of its own and fixes bug 3 only in part, and the native suites took most of the work.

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

## Plan: 0.6.1 with typed error code (approved 2026-12-31)

`complex`, one PR.

**The update.** `scriptc` goes to 0.6.1 in the root `package.json`, the pre-publish project and the lockfile.

**What goes.** Bugs 1, 15 and 18 leave the registry with their repros, capabilities and code:

- errors lookups name `pth` and `er` with their types, not `...rest: any[]`;
- the compact parse calls `new Date(text)` with no cast;
- `compactWireForm` and `mockIndexKeys` share a binary again, `mockValuesRecord` is back in `mockValues`, and
  `jsonSchemaClosedness` has its bare index signature. The mock samples call `getRunType` directly.

**What stays.**

- Bug 3 is only partly fixed: `{p: {at: {q: [{b: [{x: 0}]}, {b: [{y: 's'}]}]}}}` still throws, which is the shape of a
  document of `Date | string`. The JSON schema builder keeps returning `any`, and the repro shows the case left.
- A mock still writes its index keys one by one. A spread is refused for some record shapes (`SC1090`) and drops keys the
  type does not declare.
- `circular.test.ts` and `mockRegisteredFn.test.ts` keep their rewritten samples: scriptc refuses a `null` cast to a type
  with no null (`SC2018`) and a list of three `MockTypeFn` types (`SC2009`).

**What 0.6.1 breaks.** Three new bugs, each with an entry and a repro:

| bug | what fails | what mion does |
| --- | --- | --- |
| 39 | a plain build skips the check of a cast whose fields are only read into untyped places | nothing: a parser reads its root into a `let`, which is always checked, and uses nested casts in ways that keep the check. Three encoders put the value in a list (`[d0.n]`), which keeps it too (a scan of our suites found none skipped). A guide row |
| 40 | a Date or bigint method on a record's value: `v['a']!.getTime()` | `(v['a'] as Date).getTime()`, types only. A guide row |
| 41 | `instanceof Error` on an `unknown` value makes the function untyped | `isError` casts first: `try { return (value as Error) instanceof Error } catch { return false }` |

- Node runs plain `instanceof Error` there, so no answer and no speed changes. The two mock helpers reach it through the
  runtime object.
- Tried and dropped: a file swapped by a `#is-error` import (every bundler of a user would have to resolve it), a
  `try { throw }` form (up to 23% slower on a failed union arm), and `Error.isError` on Node (it says no to
  `Object.create(Error.prototype)`, which `instanceof` accepts).

**One more bug, in 0.5.1 too (43).** A native program that reads `.constructor` of an untyped value, as `checkUnknowns`
functions do, loses the getters of a class passed as an interface, silently when the key is optional. This update only
moved two suites into one binary, which showed it. `ownNatives` now has its own binary:

```ts
const value: unknown = new Box(); // class Box { title = 'a'; get text() { return 'b'; } }
(value as {title: string; text?: string}).text; // undefined, Node: 'b'
```

**Skips.** Every `no-run` and `no-compile` skip was tried again on 0.6.1: 152 `no-run` and 22 `no-compile` tests now run.
Six skips are new, one cause.

**`mutate` in a native program.** `strategy: 'mutate'` writes the JSON form over the typed field, and 0.6.1 checks that write. Each row ran once on both
versions, built with plain `scriptc build`:

| `mutate` encoder on | 0.5.1 | 0.6.1 |
| --- | --- | --- |
| `Map` / `ReadonlyMap` field, also empty | same as Node | throws |
| `Set` / `ReadonlySet` field, also empty | same as Node | throws |
| union field written with a member number (`Date \| string`, `bigint \| string`, class `\| string`) | same as Node | throws |
| `bigint` field | same as Node | throws |
| a `Map`, `Set`, `bigint` or such a union in a list, tuple, record or nested object | same as Node | throws |
| `undefined` in a required slot (`[number, number \| undefined]`) or a record value | same as Node | throws |
| `Date` field, or `Date` in a list, tuple or record | same as Node | same as Node |
| `Map`, `Set`, `bigint` or union as the whole value | same as Node | same as Node |
| whole `Map` whose values are objects with a `bigint` | throws | throws |
| plain fields; an optional or `null` member left empty | same as Node | same as Node |

- 67 shapes ran: each gave Node's JSON or threw (`expected map<string,f64> at $.m, got array`). None gave wrong JSON.
- `createPrepareForJsonFn` with `mutate`: `Map` and `bigint` ran on 0.5.1 and throw now; `Date` and the union already threw.
- The `mutate` decoder, `parse` and restore functions gave Node's result on both, for `Date`, `bigint`, `Map` and a union.
- With `target: 'scriptc'` nothing changes: `mutate` is already refused at build time. `clone` and `compact` are not hit.
- Six tests are skipped natively for it: `unionNeedsDiscriminator` 1, `parse/Strategies` 1, `optionalTupleSlot` 4. The owner
  approved the throws on 2027-01-01.

**Wrong JSON.** The shared wrong-shape cases gained a record, so a plain and a `target: 'scriptc'` program both refuse it
for an object, a nested object, a list, a record, a Map and a union.

**Strict pins** only go down: `inlineFactoryCalls` 60 to 59, `scriptcStrictMockClass` 61 to 59,
`scriptcStrictMockInvalid` 54 to 53, `scriptcStrictMockRules` 61 to 60.
