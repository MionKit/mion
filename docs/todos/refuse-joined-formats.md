---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# Refuse two formats on one value

## Size

`complex`: a new build error for types that build today, in both twins that read a joined type, plus code that goes away.

## Intent

A value has one format, and each param is written once. Every param of a format goes in its own `<{...}>`, so joining two
formats adds nothing. Today some joins merge, some crash the build, and a param written twice is dropped in silence.

Owner, 2026-12-27: "I don't think we should support joined formats [...] no reason to join two formats, that should be
considered an error, same thing when any format has the same param twice".

Later the same day: "joining objects or unions is a separate issue [...] maybe should work". So this todo is only about
formats joined **directly** (`TF.A & TF.B`), and it is built after `date-bounds-leftovers-2`, which edits the same files.

## Joined objects and unions keep working

Run on `main` (24 joins; validate, mocks, JSON, JSON schema): 18 work everywhere, such as
`{a: TF.Number<{min: 1}>} & {a: TF.Number<{max: 5}>}` and `(TF.Email | number) & TF.Email`. They must still build. The rest:

- `(TF.Email | TF.UUIDv4) & TF.Email`, and `{a: TF.Email} & {a: TF.UUIDv4}`: the compiler **crashes**. TypeScript turns the first into
  `TF.Email | (TF.UUIDv4 & TF.Email)`. This must become a normal build error: no type may crash the compiler.
- Members that are two lists or two Maps, `{a: TF.Email[]} & {a: string[]}`, and members no value fits: a build error. The
  owner is fine with these errors (2026-12-27), nothing to do.

A joined member reaches the build as `TF.A & TF.B` too. Telling it from a direct join is the first thing to plan.

## Context

Run on `main`, 2026-12-27:

| type                                                  | today                                                               |
| ----------------------------------------------------- | ------------------------------------------------------------------- |
| `TF.Email<{maxLength: 20}>`                           | right, and the way to write it                                      |
| `TF.Email & TF.String<{maxLength: 20}>`               | the compiler **crashes** with a stack trace                         |
| `TF.DateFuture & TF.Date<{min: 'now+P1D'}>`           | the same crash                                                      |
| `{a: TF.Email} & {a: TF.UUIDv4}`                      | the same crash: the join of two objects joins their members         |
| `TF.Int8 & TF.Number<{gt: 5}>`                        | refused, with a message about `min` and `gt` the user did not write |
| `TF.Int8 & TF.Number<{min: 5}>`                       | builds, the stricter limit counts                                   |
| `TF.Positive & TF.Number<{gt: 5}>`                    | builds, both limits are checked                                     |
| `{a: TF.Number<{min: 1}>} & {a: TF.Number<{max: 5}>}` | builds, both limits are checked                                     |
| `TF.Number<{min: 5} & {min: 6}>`                      | builds, and **checks no limit**: 5 passes                           |
| `TF.String<{maxLength: 3} & {maxLength: 5}>`          | builds, and **checks no limit**: 8 characters pass                  |
| `TF.Number<{min: 1; gt: 5}>`                          | refused, documented ("Use one or the other per edge")               |
| `TF.Number<{min: 0; gt: 5}>`                          | builds: the pair rule does not see a 0                              |

- The crash is a `panic` in `runtype/intersection_collapse.go`, when `MergeFormatAnnotations` (`typeid/formats.go`)
  cannot merge. The merge was made for `allOf` in JSON schemas read into types. mion only writes schemas now.
- In the last two "checks no limit" rows TypeScript turns the params into `never`. `TF.Number<never>` builds the same way.

## Direction

1. **Two different formats on one value are a normal build error**, at the call that uses the type. It names the
   type or member and both formats, and says what to do: "`TF.Email` and `TF.String` are joined on one value. Write one
   format with all its params, for example `TF.Email<{maxLength: 20}>`".
2. The same rule for every format: numbers, strings, dates, Temporal, lists, objects, native classes.
3. **The same format with the same params twice is fine**: `{id: TF.UUIDv4} & {id: TF.UUIDv4}` is normal TypeScript.
   So are a format joined with its plain type (`{a: TF.Email} & {a: string}`) and with a brand.
4. **Params that are `never` are a build error** that says a param has two values.
5. **The pair rule stays**, and sees a 0 too: `{min: 0; gt: 5}` is refused like `{min: 1; gt: 5}`. Same for `max` / `lt`,
   bigints and dates.
6. The merge code stays only as far as joined members need it.
7. The `contains` message: `TF.FormattedArray<string[], {contains: string; maxContains: 0}>` says "`minContains` cannot be
   greater than `maxContains`", though only `maxContains` was written. Say that `minContains` is 1 by default, and to
   write `minContains: 0` for none.

The implementer plans the details.

## Limits

- **Two `contains` on one list are lost.** `contains 'a'` joined with `contains 'b'` is the only way to say "holds both"
  today, and `jsonSchemaAgreement.test.ts` tests it. A param cannot be written twice, so it becomes an error. The same
  test joins two `propertyNames`, which one format can say: `TF.String<{minLength: 2; maxLength: 3}>`.
- Presets without params (`TF.Int8`, `TF.Positive`, `TF.DateFuture`, `TF.UUIDv4`) cannot take one more limit. The
  message for them shows the general format: `TF.Number<{integer: true; gt: 5; max: 127}>`.

## Traps

- One format can carry its rules in more than one hidden member: `FormattedArray<string[], {contains: 'a'; maxItems: 2}>`
  is one format and must build. Count the formats written, not the members.
- The id twin (`typeid`) and the emitter must refuse the same types.
- `formatLimits.test.ts` and `format_limits_test.go` pin `TF.Positive & TF.Number<{gt: 5}>` and `bigInt({min: 5n, gt: 0n})`
  as valid, from the fix that made both limits count. They become error rows.

Before building, run the check over all tests, examples and docs, and show the owner every type it refuses.

## Tests

The table above as rows, in types and in builders, each with its message, and one join per format family. Rows that must keep building:
the three of point 3 and the `contains` with `maxItems` one. One row in a child position (list item, optional member).

## Docs

`03.type-formats/01.overview.md`: one format per value, all params inside it. `05.date-time.md` keeps its line about
`min` / `gt`. The diagnostics page, for the new message.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- No join of formats crashes the build, and no direct join merges.
- No param written twice is dropped in silence.
- Every join in the section on objects and unions that works today still works.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
