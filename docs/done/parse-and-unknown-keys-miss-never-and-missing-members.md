---
type: fix
spec: guidelines
size: complex
status: done
created: 2027-01-01
final-size: complex
---

# Parse and unknown keys do not follow the type for `never` and missing members

## Size

`complex`: first sized `medium`, as five small fixes. The plan raised it: breaking changes and one new diagnostic.
Final: complex, as the plan sized it.

## Order

Part of the one breaking release, after `validate-object-with-a-never-member`, which touches the same code.

## Intent

The type decides, and every function follows it exactly (owner, 2026-12-31).

## Context

Found while planning objects with a required `never`, 2027-01-01, on `main`:

| #   | type and call                                                                | today                                                                                                       | right                                                            |
| --- | ---------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| 1   | `createParseFn<{a?: never; b: string}>()({a: 1, b: 'x'})`                    | `{b: 'x', a: undefined}`, and `validate` refuses the input                                                  | throws, as `validate` refuses                                    |
| 2   | `never[]`                                                                    | `validate` takes `[]`; parse is a build error and always throws                                             | parse gives `[]`                                                 |
| 3   | unknown keys written as `undefined`, for a value with a declared key missing | writes the missing key as `undefined`; a missing nested object throws `Cannot read properties of undefined` | touches only keys that are there, never throws                   |
| 4   | two classes that clash on a private name, joined with `&`                    | TypeScript says `never`, `validate` takes any object                                                        | refused, like a literal clash                                    |
| 5   | `createJsonEncoderFn<1e999>()(Infinity)`, an enum member that is `1 / 0` too | `null`, which `validate` then refuses                                                                       | a build error for the JSON functions, as JSON has no such number |

- Row 1 loses data in silence.
- Row 4: no member is `never`, so the rule for a `never` member does not see it. Skip it if it needs more than a few
  lines: very rare.

## Direction

One commit each. The implementer plans the details, and says first what each unknown keys function promises for a value
that is not valid.

## Docs

None, unless the page on unknown keys says something else than row 3.

## Done when

- Each row gives its "right" column, through both call shapes, with a test that fails on `main`.
- The release notes name rows 1 and 2.
- The simplify-comments pass ran on every touched source file, as its own commit.

## Plan: parse, unknown keys and JSON follow the type (approved 2027-01-01)

Row 4 is left out: too rare for more than a few lines. Nobody is asked to build it.

**What each function promises**

- `createRemoveUnknownKeysFn` never throws, and `validate` answers the same before and after it: a wrong value comes back
  as it is. That differs from the "touches only keys that are there" of row 3: the copy still writes a declared required
  key that is missing as `undefined`, which `validate` refuses too. Not promised: a record key no signature
  takes is dropped as an unknown key, a value that contains itself overflows as in `validate`, and a class getter is left
  to the prototype, so a plain object that holds its own key of that name loses it, as before. A normal object costs up to about 1 ns more.
- The clone and compact encoders still throw on a missing nested object: they take valid values only.

**What shipped**

- **Row 1**: every `undefined` and `void` takes nothing else, in `createParseFn` and `createJsonParseFn`, in every
  strategy. `null` is refused in an object key, and kept where the encoders write it for `undefined`: lists, tuples,
  `Map`, `Set`, compact slots, and a key whose type is a union. The root takes `null` and `[null]`.
- **Row 2**: `never[]`, `Map<K, never>`, `Set<never>` and a `...never[]` rest work in encode, decode and parse. Parse says
  `expected never at $[0]` for an item. A root `never` stays a build error.
- **Row 5**: `json-infinite-value`, an error at each call of a JSON function: encoder, decoder, `createJsonParseFn`,
  `createPrepareForJsonFn`, `createRestoreFromJsonFn`, `createJsonSchemaFn`, and `createStandardSchema`, which carries the
  JSON schema. It names the enum member and proposes `Exclude<Size, Size.Big>`. None where the user's own override runs.
- **Typed output**: a key that only holds `undefined` is in the JSON type as `a?: undefined`, so the native build refuses
  `{"a":1}` too. It says `expected null`, as its own JSON reader does.
- **Release notes**: written from the breaking commits at the next release.
- **Disk cache** version 70.
- **Tests**: `neverMember.test.ts`, `removeUnknownKeysMembers.test.ts`, `infiniteLiteral.test.ts`, `infinite_values_test.go`,
  and the promise of row 3 as a property in the clone fuzz lane.
