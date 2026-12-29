---
type: feature
spec: full-plan
size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 8a: typed `values` replace the mock hook

## Size

`complex`: one breaking PR. TypeScript, plus the error texts in Go. It adds one type, one option check, and replaces every step
of the hook in the walker. Part 8b then generates it.

## Problem

`createMockDataFn` could be steered only by a hook: an object that walks the type with a cursor of the user's own. TypeScript
could not say which field an answer was for, so a wrong type passed the build.

```ts
createMockDataFn<User>(undefined, {values: {age: () => 'old'}}); // now: a build error, `age` is a number
```

## Direction

Owner, 2026-12-29: typed `values`, "only the static type guarantee". No check of an answer's type while mocking, no test mode.

```ts
const mockUser = createMockDataFn<User>(undefined, {
  values: {
    name: ({generate}) => generate('firstName'), // a function answers for the whole field
    age: {min: 18, max: 99},                     // settings for a plain number or Date
    tags: {length: 2, items: () => 'admin'},     // for a list; a Set takes items, a Map keys and values
    address: {zip: () => '28001'},               // for the fields inside an object
  },
});
```

- **A function** gets `{random, generate}` and answers for the whole value. A format's transform still runs on the answer, and the
  counts, `uniqueItems`, `contains` and key rules around it still hold.
- **What you name is there**: an optional field or slot, and a field that may be `null`. `() => undefined` leaves it out.
- **Only a whole answer**: a union of several types, a record, a tuple with a rest, a format on a number or Date, `any`, `unknown`.
- Functions, buffers, promises and other fields that are no data cannot be named.
- Settings go 8 levels deep, then a function answers.
- `values` at the call replace those of the factory, `{}` included: it names nothing, so everything is drawn.
- `min` and `max` give whole steps from `min`. Fractions stay between the two.
- A field whose class is no data, such as `Error`, throws when it is named: its type looks like an object.
- A call with `values` runs the walker until part 8b.

**Wrong settings throw where they are read**: a `length` that is negative or not whole, `min` above `max`, a part that is no
function and no settings, settings that hold themselves. What needs the type throws while mocking, with the field, the value and the
bound in the text: a `length` outside the type's limits, one the rules cannot reach, limits with no value between them.

**An answer for one field never gets round a contradiction** (owner, 2026-12-29):

| Type | An answer for the field |
| --- | --- |
| `{a: string}` with the key rule `'^a$': number`, and `[string]` with `'^0$': number` | throws `no value found for ...` |
| `{a: string}` with names of at least 2 letters, `{a?: string; b: string}` closed to `b` | throws `closed or propertyNames refuses ...` |
| `{a: never; b: string}` | throws, the function is not asked |
| `string[]`, `Set<string>` or `Map<string, number>` that must contain a number | throws, a rule's item is never asked |

- An answer for the **whole** mock is used as given, unless it breaks a count, `uniqueItems` or `closed`. From part 8b on it
  throws for such a type.
- An object that holds itself, `interface Endless {next: Endless}`, is no contradiction: a whole answer works.
- A named list item that matches a `contains` rule is kept while the rule's maximum allows it.

**The other options are checked the same way.** Breaking, each with what it did before:

| Option | Before | Now |
| --- | --- | --- |
| `minNumber` above `maxNumber`, both written | a number threw, a bigint was drawn outside, other types ignored it | throws where it is read |
| `minDate` above `maxDate`, both written | a Date threw, other types ignored it | throws where it is read |
| `minNumber: 20000` alone | a number threw, a bigint was drawn between 10001 and 20000 | both throw when drawn, other types ignore it |
| `arrayLength`, `stringLength`, `symbolLength`, `maxRandomItemsLength`, `maxRandomStringLength`: negative or not whole | drew an empty, rounded or wrong count | throws where it is read |

**Error texts** name the `values` option. Where a rule refuses the key itself no value helps, so that advice is gone there.

## What is lost

Owner, 2026-12-29: accepted for now. The guide names the way around each.

- One rule for many fields: share one function between them.
- Keeping an optional field with a drawn value: `optionalPropertyProbability`.
- Going inside a union of objects, or choosing the item a `contains` rule asks for: answer for the whole value.
- Supplying a function, a symbol, a RegExp, a buffer or a promise; reading the type of a field inside the function.

Going inside a union of objects and supplying values that are no data can be added later without a break. Not built here.

## Out of scope

- Generated code for `values`: part 8b.
- The invalid walker: part 9.

## Done when

- `hook`, its types and its cursor are gone from the code, the docs and the tests.
- Both call shapes have type tests: right and wrong values, names and levels.
- Every table row above is a test, in Node and in a native program.
- A seeded value changes only with `values`, or for a bigint whose limits are the wrong way round.
