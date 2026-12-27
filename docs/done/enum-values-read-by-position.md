---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# Enum values that are not plain literals are read by position

## Size

`complex`: the fix itself is small, but it changes the generated code of every family for such enums, the disk cache
version, and how a format limit is read.

Final: `complex`, as planned.

## Intent

mion must see the same enum values as TypeScript. Today it reads only a plain number or a plain text (`Read = 1`,
`A = 'a'`). For any other value it counts up from the member before, so valid values are refused and wrong ones pass, with no
message. The owner approved the fix on 2026-12-27, in one change with the second bug below.

## Context

Run on `main`, 2026-12-27. The last column is what `validate` accepts:

| enum                                                                     | right values    | accepted today     |
| ------------------------------------------------------------------------ | --------------- | ------------------ |
| `enum Perm {Read = 1, Write = 2, Exec = 4, All = Read \| Write \| Exec}` | 1, 2, 4, 7      | 1, 2, 4, **5**     |
| `enum Shift {A = 1 << 0, B = 1 << 1, C = 1 << 2, D = 1 << 3}`            | 1, 2, 4, 8      | **0**, 1, 2, **3** |
| `enum Neg {Low = -1, Zero, Up}`                                          | -1, 0, 1        | 0, 1, **2**        |
| `enum Next {A = 5 + 5, B}`                                               | 10, 11          | **0, 1**           |
| `enum Frac {A = 0.5, B}`                                                 | 0.5, 1.5        | 0.5, **1**         |
| ``enum Text {A = 'a', B = `${A}b`, C = 'x' + 'y'}``                      | 'a', 'ab', 'xy' | 'a', **0, 1**      |
| the same shapes in an imported or a `const` enum                         |                 | wrong the same way |

- Mocks give the same wrong values: `Perm` mocks give 5, never 7.
- A single member as a type is right: `createValidateFn<Perm.All>()(7)` is `true`. It takes the value from TypeScript.
- The cause: for a whole enum the compiler reads the text of each member itself. The TypeScript checker can give the
  value of any member, as it does for the single member.

**Second bug: an enum member as a format limit is dropped.**

```ts
enum Limits {
  Max = 3,
}
createValidateFn<TF.String<{maxLength: Limits.Max}>>()('abcdefgh'); // true, must be false
createValidateFn<TF.Number<{min: Limits.Max}>>()(1); // true, must be false
```

With the plain `3` both are right. The build gives no message.

- Values TypeScript itself cannot know, `enum E {A = 'abc'.length, B = 1}`: today `A` counts as 0. No value is right
  there. A member with no value after it is a TypeScript error, so only the member itself is unknown.
- No further discussion with the owner.

## Direction

1. Ask the TypeScript checker for the value of every member, plain ones too, and drop the counting done today. One
   source, no second set of rules.
2. Read a format limit that is an enum member as its value. Look at every kind of format parameter: numbers, texts,
   booleans, bigint limits, and members inside a list.
3. A value TypeScript does not know: keep today's behaviour and tell the owner, with a recommendation (a build message, or
   accept any number for that member). Do not build it.

Check every reader of the enum's values: validate, errors, the JSON and binary formats, the JSON schema, mocks,
`mion convert`, and the published types. An enum that is right today must keep its generated text.

The type id may already use the right values. Then stored results of the old code would be found again, so the disk
cache version goes up: main's value + 1 at merge time. The implementer plans the details.

## Limits

- An enum member whose value is only known at run time stays unchecked against its real value.
- NaN (`enum Bad {A = 0 / 0, B = 1}`): the enum's accepted values leave it out, so `validate` and mocks take only 1. A
  lone `Bad.A`, and an enum that holds only NaN, still stop with the internal error in emit mode `ts`.
- Infinity (`enum E {A = 1 / 0, B = 1}`): the value is read right, but the check of a literal Infinity is written as `Inf`
  and throws, also for 1, until `jsLiteralFromAny` writes `1e999`. That is another change, and this one merges after it.
- The JSON answer of the binary spells such members as the texts `"NaN"`, `"Infinity"` and `"-Infinity"`, so a text member
  `'NaN'` looks the same there. A lone literal (`1e999`, `Bad.A`) still fails that answer.
- An enum declared in two files orders its members by position in each file. Two at the same position could swap.

## Docs

Docs: none, because the documented behaviour is what the fix restores.

## Done when

- Every row of the table is right through both call shapes (`getRunTypeId<T>()` and `getRunTypeId(value)`), alone, in a
  property, in a union and as a record key.
- JSON values make the round trip for `Perm.All`, and mocks give every member and nothing else.
- Both format examples refuse the value, and so does a limit in a nested format.
- A cache filled by the old code gives the right answer.
- Enums of plain values generate the same text as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: values from the checker (approved 2026-12-27)

1. `runtype/serialize.go`: every member's value comes from `GetConstantValue`. Counting stays for the two cases TypeScript
   has no value for: `A = 'abc'.length` and a hand-written `declare enum E {A, B}`.
2. Same bug, same fix: the exports of a namespace merged with the enum are no longer taken as members.
   `enum E {A = 9, B = 20}` with `namespace E {export const c = 1}` accepted 21.
3. A format limit, and a route option in the client metadata, is the member's value, not the text `Limits.Max`
   (`comptimeargs/typevalues.go`, `typeid/formats.go`). Such a format has the id of the same format with the plain number.
4. NaN is left out of the enum's accepted values and of its printed type. It stays in the reflected names.
5. `ParamValueText` in `schemadoc/leaf.go` spells an infinite limit `1e999`.
6. The enum printer of `api-types` spells a NaN member `0 / 0`, and the JSON answer no longer fails on one.
7. The disk cache version goes up: enum ids already held the right values, so an old entry would be found again.

Decided with the plan: nothing changes for a lone NaN member, `jsLiteralFromAny` belongs to another change, and a build
warning for a value TypeScript cannot know is the owner's call.
