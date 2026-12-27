---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# Enum values that are not plain literals are read by position

## Size

`complex`: the fix itself is small, but it changes the generated code of every family for such enums, the disk cache
version, and how a format limit is read.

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

An enum member whose value is only known at run time stays unchecked against its real value.

## Docs

Docs: none, because the documented behaviour is what the fix restores.

## Done when

- Every row of the table is right through both call shapes (`getRunTypeId<T>()` and `getRunTypeId(value)`), alone, in a
  property, in a union and as a record key.
- JSON and binary values make the round trip for `Perm.All`, and mocks give every member and nothing else.
- Both format examples refuse the value, and so does a limit in a nested format.
- A cache filled by the old code gives the right answer.
- Enums of plain values generate the same text as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
