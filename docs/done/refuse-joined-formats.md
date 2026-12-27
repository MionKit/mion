---
type: fix
spec: guidelines
size: complex
status: done
final-size: complex
created: 2026-12-27
---

# Refuse two formats on one value

## Size

`complex`: a new build error for types that build today, in both twins that read a joined type, plus code that goes away.

Final: `complex`. Shipped code +202 / -162, comments included, in Go and types, no new visitor, no new diagnostic code, no cache version bump.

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

Owner, later: "we should be able to spot repeated and incongruent props, but in any way we should follow typescript behaviour".
TypeScript makes a member with two values `never`, so one param with two different values is an error too, also in a joined
member: `{a: TF.Number<{min: 5}>} & {a: TF.Number<{min: 8}>}`. It built before, and the stricter value won in silence.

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
| `TF.Int8 & TF.Number<{min: 5}>`                       | builds, the stricter limit counts. Now refused                      |
| `TF.Positive & TF.Number<{gt: 5}>`                    | builds, both limits are checked                                     |
| `{a: TF.Number<{min: 1}>} & {a: TF.Number<{max: 5}>}` | builds, both limits are checked                                     |
| `TF.Number<{min: 5} & {min: 6}>`                      | builds, and **checks no limit**: 5 passes                           |
| `TF.String<{maxLength: 3} & {maxLength: 5}>`          | builds, and **checks no limit**: 8 characters pass                  |
| `TF.Number<{min: 1; gt: 5}>`                          | refused, documented ("Use one or the other per edge")               |
| `TF.Number<{min: 0; gt: 5}>`                          | builds, the stricter limit counts, and stays so                     |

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
5. **The pair rule stays as it is.** It does not see a 0, so `{min: 0; gt: 5}` builds and the stricter limit counts.
6. The merge code stays only as far as joined members need it: params of one family add up, and two different values for one
   param are an error. Picking the stricter value is gone.
7. The `contains` message: `TF.FormattedArray<string[], {contains: string; maxContains: 0}>` says "`minContains` cannot be
   greater than `maxContains`", though only `maxContains` was written. Say that `minContains` is 1 by default, and to
   write `minContains: 0` for none.

The implementer plans the details.

## Limits

- **A join of one family with different params still builds**, direct or not: `TF.Number<{min: 1}> & TF.Number<{max: 5}>`. TypeScript
  hands the build the same type for `{a: A & B}` and `{a: A} & {a: B}`, so refusing one refuses the other.
  Two `contains` on two joined lists keep both rules for the same reason.
- **Presets carry params**, so `TF.Int8 & TF.Number<{min: 5}>` and `TF.Email & TF.Email<{maxLength: 20}>` have two values for one param.
- **Both names of one limit count as one param**: `TF.Number<{max: 8; maximum: 5}>` is refused, the second was dropped in silence before.
- `TF.Int8 & TF.Number<{gt: 5}>` keeps the pair rule's message, which names a `min` the user did not write.
- **A param written twice in a list, Set or Map format**, `TF.FormattedArray<string[], {minItems: 1} & {minItems: 2}>`, is `never` in
  TypeScript, with no trace left for the build: the validator refuses every value, as before. Leaving a trace made each
  `RT.array` with params cost more to type check (99 to 106), past its budget.
- `{contains: string} & {contains: number}` in one list format arrives as `contains: never`, the same as a written `never`: it
  builds, and refuses every list.
- `[TF.Email] & [TF.UUIDv4]` stays `never`, as every tuple join that no value fits.
- `TF.Email[] & TF.UUIDv4[]` crashed. It now gives the error, and also the notes about list methods that any joined list gives.
- A param written twice is named only when TypeScript keeps the name: `{min: 5} & {min: 6}` says "one param", two different `pattern`
  say "`pattern`".
- A call that downgrades the error gets a function that checks only the base type.

## Traps

- One format can carry its rules in more than one hidden member: `FormattedArray<string[], {contains: 'a'; maxItems: 2}>`
  is one format and must build. Count the formats written, not the members.
- The id twin (`typeid`) and the emitter must refuse the same types.
- `formatLimits.test.ts` and `format_limits_test.go` pin `TF.Positive & TF.Number<{gt: 5}>` and `bigInt({min: 5n, gt: 0n})`
  as valid, from the fix that made both limits count. They stay valid.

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

- No join of formats crashes the build, and every join that does not merge is a normal error (a tuple join that no value fits stays `never`).
- No param written twice is dropped in silence.
- Every join in the section on objects and unions that works today still works.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: one refused format, reported by each call (approved 2026-12-27)

1. **A refused format** (`reflection.RefusedFormat`) takes the place of the crash. `MergeFormatAnnotations` returns it, with the reason,
   when two formats differ or a param has two values. Both twins call that function, so they refuse the same types. The reason sits in the
   params, so a refused type never shares an id with one that builds.
2. `FormatAnnotationFromType` returns it too when TypeScript turned the params, or one of them, into `never`.
3. `siteFormatDiagnostics`, which already checked each mock call, reports a refused format at every call that names the
   type, with the member that holds it. Calls that check nothing (`getRunTypeId`, the JSON encoder) report only this, never another wrong
   param. The code is the existing `format-invalid-params`.
4. `mion convert` refuses the type with the same message and leaves the declaration as it is.
5. The object formats left no trace of a param written twice: their type now passes `never` on. No type budget went up.
6. The `contains` message says `minContains` is 1 when not written.

7. Two values for one param are an error (added after the approval, see the owner's words above). `mergeParamValue`,
   `leastCommonMultiple` and `greatestCommonDivisor` are gone.

Left out of the plan: merging `min` with `gt`, and the pair rule on a 0.
