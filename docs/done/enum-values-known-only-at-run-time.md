---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# An enum value TypeScript cannot know is read as a number, with no message

## Size

`complex`: a new build error, which can stop a build that passes today. The code around it is small.

Final size: `complex`, as sized.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it before that release. It does not wait for the scriptc update.

## Intent

TypeScript allows an enum member whose value is only known when the program runs. mion then guesses a number, and
says nothing.

## Context

Run on `main`, 2026-12-27:

```ts
enum Size {
  Word = 'abc'.length,
  One = 1,
}
createValidateFn<Size>()(3); // false, but 3 is the value of Size.Word
createValidateFn<Size>()(0); // true, but no member is 0
```

- mion counts such a member by its position, so the first one is 0.
- The same count is the usual right answer for a hand-written `declare enum Level {Low, High}`, where TypeScript gives no
  value either. Keep it there.
- One more shape stops a TypeScript build with an internal error that asks the user to report a bug: a member that is
  not a number, used alone as a type.

```ts
enum Bad {
  A = 0 / 0,
  B = 1,
}
createValidateFn<Bad.A>(); // emitMode 'ts': Internal error, the type cannot be written
```

- A brand on such a member gives a wrong message: `createValidateFn<Size.Word & {__brand: 'x'}>()` lists number methods
  (`toFixed` and others), not the cause.
- Owner, 2026-12-31: **a build error** (option b below), not a warning: what mion cannot honour is a build error.

## Direction

| option                                                              | for                                   | against                              |
| ------------------------------------------------------------------- | ------------------------------------- | ------------------------------------ |
| a. A build warning that names the member and asks for a plain value | the user learns of it, nothing breaks | the wrong check stays until they act |
| b. A build error                                                    | no wrong check can ship               | stops builds that pass today         |
| c. Accept any number for that member                                | valid values pass                     | weakens the check with no message    |

Decided: **b**, for the three shapes. The error names the member and asks for a plain value. The implementer plans the
details.

## Limits

Such an enum cannot be used whole until its member has a plain value. `Exclude<Size, Size.Word>` builds.

## Docs

The diagnostics page lists the new message.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Each shape is that build error, once per member, with the place in the source. No internal error, no list of methods.
- The release notes name the new error.
- `declare enum Level {Low, High}` builds with no message and accepts 0 and 1.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: each member's value, or an error (approved 2027-01-01)

1. One function gives each member's value, or says it has none. It counts only where TypeScript leaves a `declare enum`
   member open: from 0, or from the number before it, so `{A = 0.5, M}` gives 1.5.
2. A counted member used alone, in a union or branded is its number: `Level.Low` is `0`, also in the type id.
3. A member without a value, or `NaN`, is an enum without values, also under a brand.
4. The error `data-enum-value-unknown`, at each call, once per member, with the member's place as the second location.
5. No error where no function reads the member: a method, a symbol key, a brand's own object, `Record<Size, ...>` keys,
   `Exclude<Size, Size.Word>`.
6. A matching `mion convert` message, tests, the docs section "Enum Values".

Decided with it: a generated `.d.ts` loses a run-time value (`{Word = 'abc'.length}` becomes `{Word}`) and cannot be told
from a hand-written one, so it is counted and the docs say so. An `Infinity` member keeps building.

## What shipped

The plan, plus:

- A dev server runs a file again when a const that an enum value is read from changes in another file.
- The message names the way out for an enum of a package: `Exclude<Size, Size.Word>`.
- With the error lowered to a warning, a function accepts only the members with a known value.
- No cache version change: every type whose function changed has a new id. One exception changes no check: an enum
  declared in two files can list its values in another order, which only a mock with `enumIndex` shows.
- Two enums of the same name and values share one type, so the error points to both declarations.
- `string & {of: Level.Low}` is a brand, as `string & {of: 0}` is.

Speed, 50 enums of 200 members, one scan, before and after: known values 51 to 59 ms and 53 to 55 ms, `declare enum`
68 to 73 ms and 46 to 47 ms. In a union with `null`: 88 to 93 ms and 88 to 99 ms, 40 to 48 ms and 42 to 48 ms.
