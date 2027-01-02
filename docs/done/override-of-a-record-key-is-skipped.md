---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2027-01-02
---

# An override of a record key type is skipped

## Intent

The owner decided: a user's override always runs, in every case. On the key type of a record it runs only when that
type has a `TF` format.

## Context

Seen by running each call, 2027-01-02.

```ts
type Id = string & {readonly __brand: 'Id'};
overrideValidate<Id>((v): v is Id => v === 'ok');
createValidateFn<Id>()('no');                            // false
createValidateFn<Map<Id, number>>()(new Map([['no', 1]])); // false
createValidateFn<Record<Id, number>>()({no: 1});         // true, want false
createValidateFn<Record<TF.String<{maxLength: 17}>, number>>()({no: 1}); // false when that format is overridden
```

- Skipped for a plain `string` or `number` key and for a template key, in `Record` and in an index signature: validate,
  validation errors, parse (every strategy), `removeUnknownKeys`, and the pick of a union member.
- `overrideFormatTransform` on such a key is skipped too. On a `TF` key it already refuses a key it would change.
- `overrideGetValidationErrors` runs only for a key that the format or `overrideValidate` refuses, a `TF` key included.
  At the root and on a `Map` key it always runs.
- `overrideParse` never runs on a record key: a key is never rewritten.
- `Record<'a' | 'b', T>` holds two named properties for TypeScript, so there is no key type to ask about.

## Direction

- The key check already calls overrides. Two early returns skip a key type with no format: `keyFormatOf` in
  `index_key_format.go` and `asksKeyFormat` in `key_rules.go`. `keyCheckName` reads the format's name, so it needs the
  case without one.
- A type with no override keeps the same generated code.
- The output changes, so the cache version goes up.

## Done when

- Each skipped call above runs the override, on Node and in a native program, for a brand, a number and a template key.
- The pure functions guide says what an override of a key type does.

## As built

- The two early returns now look at overrides too. Cache version 88.
- The errors override runs for each key that fits its rule, also when a second rule of the same value hides it, and for
  a key the only rule refuses. Exception: text that is not a number never reaches an override of a number key.
- With several rules, a key that none takes answers `never`.
- A template key must fit its template and the override, so a looser override does not widen a record. At the root and
  on a `Map` key it does.
- `overrideParse` still never runs on a key, and a key that `overrideFormatTransform` would change is refused.
- `overrideValidate<string>` now checks the keys of every `Record<string, T>` too.
- A mock holds only keys the override takes. Needed keys that are never drawn throw.
