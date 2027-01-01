---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# A format on a record's keys is never checked

## Size

`complex`: a check per key in every family that walks an index signature, the mock's keys, the JSON schema, and the disk
cache version. Breaking: data with wrong keys starts to fail.

Final size: `complex`, as planned.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

`Record<TF.Email, number>` says that every key is an email. Today any key passes, with no message.

## Context

Run on `main`, 2026-12-27:

```ts
createValidateFn<Record<TF.Email, number>>()({nope: 1}); // true
createGetValidationErrorsFn<Record<TF.Email, number>>()({nope: 1}); // []
createParseFn<Record<TF.Email, number>>()({nope: 1}); // {nope: 1}
```

| type                                               | a wrong key                                         |
| -------------------------------------------------- | --------------------------------------------------- |
| `Record<TF.Email, number>`, same for `UUIDv4`      | **passes**                                          |
| `Record<TF.String<{maxLength: 3}>, string>`        | **passes**                                          |
| `Record<TF.Int8, number>`, key `5000`              | **passes**                                          |
| `Record<TF.Lowercase, string>`, key `ABC`          | **passes**, and the format transform leaves the key |
| ``Record<`id-${number}`, number>``                 | refused, right                                      |
| `Record<number, number>`, key `abc`                | refused, right                                      |
| `Map<TF.Email, number>`                            | refused, right                                      |
| `TF.FormattedObject<…, {propertyNames: TF.Email}>` | refused, right                                      |

- The mocks write `key0`, `key1` for all of them, so a mock becomes invalid the day the check exists.
- `propertyNames` checks **every** key. An index signature must check only the keys that are not declared:
  `{id: number; [k: TF.Email]: number}` has to accept `id`.
- Owner, 2026-12-27: yes to this todo.
- Owner, 2026-12-31: the keys are checked, never rewritten. `Record<TF.Lowercase, string>` refuses `{ABC: 'x'}` and
  does not turn it into `{abc: 'x'}`: two keys could become one and lose a value.

## Direction

1. A key with a format is checked by the format's own check, the one `Map` keys and `propertyNames` use. No second copy.
2. It holds for every family that reads an index signature: `validate`, the errors, parse, the JSON functions,
   unknown keys. Follow what each does today with a template literal key that does not match, and add no new rule.
3. The error of a wrong key names the format, as `Map` does, not `never`.
4. Mocks draw keys that fit the format. Two equal keys: draw again a few times, then leave the item out.
5. The JSON schema states the key format, if it does not yet. Not checked here.

Speed matters: a record whose key has no format keeps the same code. The disk cache version goes up, main's value + 1 at
merge time. The implementer plans the details.

## Limits

- A format transform never changes a key.
- Seeded mocks of these types change.

## Tests

A shared validation case for each row above, declared properties next to the index signature included, through both call
shapes. The fuzz generator draws a format on index keys, so mock, validate and round trip are checked on them.

## Docs

The structural formats page, "Object Key Options": one line saying that a format on a record's key works too, next to
`propertyNames`, with what each one checks.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every row of the table refuses the wrong key, in JavaScript and in a scriptc build.
- Mocks of these types are valid.
- The release notes name the change.
- Records with no key format keep the same generated code.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: the one key guard learns the key's format (approved 2026-12-31)

Every function that reads an index signature already asks `indexSignatureKeyGuard` whether a key belongs to it. The guard
now also runs the key type's format:

```ts
Record<TF.Email, number>        // the format's own check on the key
Record<TF.Int8, number>         // the key is a number text, and the check runs on its number
Record<TF.Lowercase, number>    // a key its transform would change is refused
Record<TF.Email | 'all', number> // declared names are never asked
```

- A wrong key does what a template literal key that does not match does in each function, and its error names the format.
  Two or more formats and none fits: `never`.
- A signature with a format is read before a plain `string` or `number` one, so the key picks the value's type and the
  member of a union.
- The JSON encoders and decoders ask only where two signatures do different work. A lone formatted record keeps its code.
- A format mion does not know, and a plain brand, change no code.
- An `overrideValidate` or `overrideFormatTransform` on the key type is called.
- Mocks draw a key with the key type's mock, try 5 times, then leave the item out; an unreachable `minProperties` throws.
- The JSON schema says string key formats with `propertyNames` and warns about what it cannot say.
- A `patternProperties` entry takes its keys before the format is asked, in every function.

Not built natively: two formatted keys in one type (`{[k: TF.Email]: Date; [k: TF.UUIDv4]: bigint}`). The build writes both
as `[k: string]`, which scriptc refuses.
