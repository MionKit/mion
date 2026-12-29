---
type: fix
spec: guidelines
size: complex
status: blocked
created: 2026-12-26
---

# An invalid mock must hold a value that no member of the type accepts

**Do not build this as is.** It is an investigation. It waits for two things: the generated functions for invalid mocks must
be merged, and the owner must answer the questions below. Until both, an agent that picks it up only investigates and
reports.

## Size

`complex`: the build decides more about each type, the generated code changes, and one option throws where a value comes
back today. The owner's answers may make it smaller.

## Intent

`createMockDataFn<T>()({mock: {invalid: true}})` gives a valid mock with one value replaced by a wrong one, "to get a value
that fails validation" (the mocking guide). People use it to test that their validator, decoder or error handling refuses
bad data. For some unions the wrong value is accepted, so such a test checks nothing, or fails for no visible reason:

```ts
type Json = string | number | boolean | null | Json[] | {[key: string]: Json};
createMockDataFn<Json>()({mock: {seed, invalid: true}}); // 123, a valid Json, for every seed
```

Find out for which types a wrong value exists, for which it never can, and what `invalid: true` does then.

## Context

### What the owner said (2026-12-26)

- A wrong value for a union must be wrong for ALL its members. That is not always possible.
- `any` and `unknown`, and unions that contain them, never have one.
- So it is its own investigation. The generated invalid mocks keep the list of wrong values used until then.
- Adding one more value to the list (a bigint) was proposed and not taken: it does not answer the question.

### What the owner said (2026-12-29)

- A type with no wrong value should be a build error (a dev error) where the build can tell: "if we can emit a dev error that
  would be great". An `any` / `unknown` in the type is the easy case, others may be too complicated to find.
- General rule for mocks: what goes wrong while mocking throws, the same in Node and in native programs. So question 1 is
  answered: throw, and report it at build time when `invalid: true` is written as a literal where the mock is created. The
  same type mocked without `invalid` stays fine.

### How the wrong value is picked

- One place in the valid mock is chosen (the whole value, a nested object or array, or a leaf). The value there is replaced.
- A plain type has a fixed wrong value: a string gets `123`, a number `'not-a-number'`, an object `'not-an-object'`.
- A union gets the first of six candidates that no member takes: `'rt-invalid'`, `1234.5`, `true`, `{rtInvalid: true}`, `[]`,
  `null`. "Takes" looks at the member's **kind** only: an email member takes every string, `{a: string}` takes every object.
- When members take all six, the replacement only differs in `typeof` from the valid value. It can fit another member.

### Measured (2026-12-26, 400 seeds, default options, the validator of the same type)

| Type                                                                     | "Invalid" mocks that are valid | Example                | Candidates the validator refuses    |
| ------------------------------------------------------------------------ | ------------------------------ | ---------------------- | ----------------------------------- |
| `any`, `string \| unknown`                                               | 100%                           | `'hello'`              | none                                |
| `Json` above                                                             | 100%                           | `123`                  | none                                |
| `string \| number \| boolean \| object`                                  | 100%                           | `[]`                   | `null`                              |
| `string \| number \| boolean \| object \| null`                          | 100%                           | `[]`                   | none                                |
| `string \| number \| boolean \| null \| {a: string} \| string[]`         | 78%                            | `123`                  | `{rtInvalid: true}`                 |
| `string \| number \| boolean \| null \| {a: string} \| [number, number]` | 77%                            | `123`                  | `{rtInvalid: true}`, `[]`           |
| `UUIDv4 \| number \| boolean \| null \| {a: string} \| string[]`         | 14%                            | `123`                  | `'rt-invalid'`, `{rtInvalid: true}` |
| the same with `Email`, or `` `id-${number}` ``                           | 14%                            | `123`                  | `'rt-invalid'`, `{rtInvalid: true}` |
| `{a: string; j: Json}`                                                   | 48%                            | `j` still a `Json`     | the whole object can be replaced    |
| `{j?: Json}`                                                             | 86%                            | `{j: 'not-an-object'}` | the whole object can be replaced    |
| `'on' \| 'off'`                                                          | 0%                             |                        | all six                             |

Values outside the six, given to the validators of the unions above (not `any` / `unknown`):

- `1n`, `NaN`, a symbol and a function are refused by all of them. `undefined` too, but not for an optional property.
- A union with a bigint, an `undefined`, a `{[key: string]: unknown}` and an `unknown[]` member still refuses `NaN`, a
  symbol, a function, a `Map` and an invalid `Date`.
- None of them survives JSON: `JSON.stringify` throws on `1n`, turns `NaN` into `null`, and drops `undefined`, a symbol and
  a function from an object. For `Json` it cannot be otherwise: every value JSON can carry is a valid `Json`.

Re-check: mock each type with `invalid: true` over the seeds, run `createValidateFn` of the same type on the result.

### Groups of types

1. **Never**: `any`, `unknown`, and unions with them (TypeScript folds those into `any` or `unknown`). Inside an object
   the object itself can still be replaced.
2. **Always, known from the kind**: plain types, literals, enums, arrays, objects, native classes, and unions that leave
   one of the six kinds free. This is most types, and it works.
3. **A wrong value exists, but only the content shows it.** The kind says "taken", the validator says no:
   - formats and template literals: `'rt-invalid'` is a string, not a UUID. Not sure for a pattern the user wrote;
   - object members: `{rtInvalid: true}` lacks the required `a`. Not for `{a?: string}` or a record of anything;
   - tuples: `[]` lacks required slots. Not for a list, where `[]` is always valid.
4. **Only values JSON cannot carry**: `Json`, and unions that take every kind.
5. **A break inside a member of the union.** Changing one property can turn the value into another member:
   - `{k: 'a'; v: string} | {k: 'b'; v: number}`: safe when the member is found by `k`, and `k` gets a value no member has;
   - `{v: string} | {v: number}`: a wrong `v` for one member is right for the other (85% valid before the generated
     functions). They replace such a value whole: right, but the wrong part is never inside;
   - `{a: string} | {a: string; b: number}`: breaking `b` leaves a valid first member.

### What the build can tell

- It knows every member with its shape, literals, formats and required properties. So groups 1 and 2 are certain, and so are
  the object and tuple cases of group 3.
- For a format it knows the rule, but it cannot run the user's own code (a registered format function, a replaced
  validator). A pattern can be tried, if the build's regular expressions agree with JavaScript's.
- `invalid` is an option read at run time, on the factory or on each call. The build sees it only when it is written as a
  literal, so a build warning can never be complete.

## Direction

The implementer investigates first, with the generated functions as they are then, and reports. Points to settle:

**A. How to find a value no member accepts.**

1. Keep the kind check, add candidates. Small, but group 3 stays wrong for no reason, and it is the option not taken.
2. **Recommended: a finer check at build time.** For each candidate and member ask "can this member accept it?", with the
   answers yes, no, not sure. Required properties, required slots, literals and formats answer no. "Not sure" counts
   as yes. The first candidate that every member refuses is printed. No code is added to the app, and nothing runs
   at mock time.
3. Run the validator on each candidate at mock time. Always right, user code included. But every mock site then carries a
   validator, and the wrong value can differ between two versions of a format function.

**B. When only values JSON cannot carry are left** (group 4).

1. **Recommended: use one, as the last choice**: `1n` before `NaN`. It fails loudly in `JSON.stringify`, while `NaN` turns
   into a `null` that may be valid again. The guide says so.
2. Treat such a type as having no wrong value.

**C. When a place has no wrong value.**

1. **Recommended: skip that place** and break another one, as is done for an `any` property. `{a: string; j: unknown}` breaks
   `a`, or is replaced whole.

**D. When the whole type has none** (`any`, or `Json` with option B2).

1. **Recommended: throw a clear error** at the call: "this type accepts every value, so it has no invalid mock". A test
   that needs an invalid value then says why it cannot have one. It is a breaking change: today a valid value comes back.
2. Return the valid value and warn once in the console. Nothing breaks, but the warning is easy to miss.
3. Return the valid value and only write it in the guide. That is what happens today.

**E. Breaks inside untagged object unions** (group 5): keep replacing them whole, or also break a property when the build
shows that no member accepts the result. Recommended: keep it whole. It is correct, and the check has to be repeated for
every property at every depth.

Constraints:

- The proof is the validator: every invalid mock of the test types and of the random types in the fuzz lanes must be
  refused, with no list of excused unions. Only types in group 1 stay out.
- Seeded `invalid: true` mocks change for the unions listed. The owner must agree: list them with the old and the new value.
  Valid mocks never change.
- Generated code stays typed: no `any` / `unknown` in the TypeScript output. A new kind check in the Go resolver is a
  visitor with its row test.

### Questions for the owner

1. Answered (2026-12-29): a type with no wrong value throws, plus a build error where the build sees `invalid: true`.
2. May the last choice be a value JSON cannot carry, `1n` first (recommended: yes)?
3. Is the finer check at build time worth it (recommended: yes), or should those unions stay as they are and be listed in
   the guide?

## Limits

- `any` and `unknown` never get an invalid mock.
- A validator the user replaced, or a format function the user registered, can accept any value. The build cannot see it.
- A wrong value for `Json` cannot be sent as JSON, so it cannot test a JSON decoder.

## Docs

The mocking guide (`container/website/content/02.runtypes/02.guide/07.mocking.md`), existing section "Generating Invalid
Data": which types have no invalid value, what happens then, and when the wrong value cannot be written as JSON.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The owner answered the three questions, and the answers are written here.
- Every type in the measured table gives an invalid mock its validator refuses, or does what the owner chose for a type
  with no wrong value.
- The fuzz lanes check it on random types, with no excused unions.
- The guide says what the code does.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
