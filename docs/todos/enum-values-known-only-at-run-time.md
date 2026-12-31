---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# An enum value TypeScript cannot know is read as a number, with no message

## Size

`complex`: a new build error, which can stop a build that passes today. The code around it is small.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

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

Such an enum cannot be used until its member has a plain value.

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
