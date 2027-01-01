---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-26
---

# An object with a required `never` member accepts any object

## Size

`complex`: a small change in the validator, but it changes what a documented rule means, in Go and in the `DataOnly<T>`
type, and every family that picks a union member follows it.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

No value can have the type `{a: never}`. mion drops the member and keeps an object with no checks, which accepts any
object. In a union that member then accepts what the others refuse.

Reproduced with `mion compile` on 2026-12-26:

```ts
type U = {a: never} | {b: string};
createValidateFn<U>()({b: 123}); // true, should be false
```

| type                                                | value            | today                       | expected |
| --------------------------------------------------- | ---------------- | --------------------------- | -------- |
| `{a: never} \| {b: string}`                         | `{b: 123}`, `{}` | `true`, no validation error | `false`  |
| same, `createJsonParseFn`                           | `{"b":123}`      | gives `{}`                  | throws   |
| `{a: never}`                                        | `{}`, `{a: 1}`   | `true`                      | `false`  |
| `{a: never; c: number}`                             | `{c: 1}`         | `true`                      | `false`  |
| `Record<string, never>`                             | `{a: 1}`         | `true`                      | `false`  |
| `{id: string; n: string} & {id: number; n: string}` | `{n: 'x'}`       | `true`                      | `false`  |

The last row is how it happens by accident: two types that disagree on `id` make `id` a `never`.

Two objects that clash on a literal, `{k: 'x'} & {k: 'y'}`, are `never` as a whole. `validate` accepts every value there
too, `{k: 'x'}` included, and the build reports nothing (run 2026-12-27).

By default the build does report it: the error `data-only-types-non-data` and the warning
`validate-non-data-property-dropped` ("Property `a` is `never`, so it holds no data: `validate` drops it, so this
property is silently not validated"). `mion compile` exits 1 but still writes the functions. With
`onlyDataTypes: false` only the warning is left, and it exits 0.

## Context

- **Cause.** A required property of type `never` is dropped like a method or a symbol. For those, dropping is right:
  the object exists, one member is not data. For `never` the object itself cannot exist. A `never` index signature is
  dropped the same way, so any key passes.
- `DataOnly<T>` has the same rule on purpose: `DataOnly<{a: string; n: never}>` is `{a: string}`, pinned by a type
  test. So today the validator does check `DataOnly<T>`, and a change must move both, or say why they differ.
- Already right, and must stay so:
  - an optional `never` refuses the key: `{a?: never; b: string}` refuses `{a: 1, b: 'x'}`. This is the usual way to
    write "one or the other";
  - `[never]` refuses `[]` and `[1]`; `never[]` accepts only `[]`; `never` at the root refuses everything.
- The JSON schema of `{a: never}` has the property with an empty schema and not as required, so it accepts any object
  too.
- The mocks never pick a union member that can never exist: the build has a mark for such types.
- Two text literals that clash, `{k: 'x'} & {k: 'y'}`, and `{id: string} & {id: number}` are the same case.
- The mock already throws "no value can satisfy it" for these types, and stays so.
- Owner, 2026-12-31: **option a** below. Reason: the type decides, and every function follows it exactly.
- Seen 2027-01-01: for one seed, `createMockDataFn<T>` and `createMockDataFn<DataOnly<T>>` differ for
  `{m0_0: never} & {m1_0: Set<'x'>[]}`. The first throws, the second gives a mock, as `DataOnly<T>` drops the member.

## Direction

| option                                                                                           | for                                                   | against                                                            |
| ------------------------------------------------------------------------------------------------ | ----------------------------------------------------- | ------------------------------------------------------------------ |
| a. An object with a required `never` has no valid value: refused alone, never matched in a union | what TypeScript says, and what `[never]` already does | `DataOnly<T>` must follow; validators that passed now refuse       |
| b. Read it as an optional `never`: the key must be absent                                        | `{c: 1}` still passes `{a: never; c: number}`         | `{}` still passes the union above; accepts what TypeScript refuses |
| c. Only skip such a member in a union                                                            | cures the example, smallest                           | `{a: never}` alone still accepts anything                          |
| d. Keep the behaviour, make the message an error with `onlyDataTypes: false` too                 | no value changes                                      | the function that is written is still wrong                        |

Decided: **a**. When every member of a union is such an object, the union refuses everything.

- The encoders, the decoders, parse, unknown keys and the JSON schema must agree with the validator on such a member. A
  union's member numbers in JSON must not move: the member keeps its place and is never picked.
- The warning's text must then say that no value fits, instead of "not validated".
- Reuse the build's mark for a type that can never exist. One rule decides it.
- If a stored function body changes, the disk cache version goes up: main's value + 1 at merge time.
- The implementer plans the details.

## Limits

- Only a `never` that is written, or that TypeScript works out, is seen. Rules that contradict each other (a minimum
  above the maximum) are not.
- `Record<string, never>` keeps accepting `{}`, which is right: only its keys are refused. `Map<string, never>` already
  accepts only the empty map.

## Docs

The validation guide, new short note: a required `never` member means no value fits, an optional one means the key must
be absent. The diagnostic's text and its generated page change with it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The first table gives its "expected" column, through both call shapes, nested in a property and in an array too.
- The types listed as already right answer as before.
- The release notes name the change.
- `DataOnly<T>` and the validator say the same about a required `never`, pinned by a type test.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
