---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-31
---

# Collection and object rules that their types drop are ignored, with no message

## Size

`complex`: a new build error, and a change to exported types. Breaking.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once).

## Intent

A rule mion cannot read is a build error, for every format. Five spellings of the collection and object rules are
still dropped in silence.

## Context

Run on 2026-12-31, no message for any of them:

```ts
createValidateFn<TF.FormattedArray<string[], {minItems: 1} | {maxItems: 3}>>(); // no limit
createValidateFn<TF.FormattedArray<string[], {contains?: string}>>(); // no rule
createValidateFn<TF.FormattedObject<{a: string}, {patternProperties?: {'^a': string}}>>(); // no rule
createValidateFn<TF.FormattedObject<{a: string}, {propertyNames?: TF.String<{maxLength: 3}>}>>(); // no rule
createValidateFn<TF.FormattedArray<string[], {minContains: 2}>>(); // no rule, there is no `contains` to count
```

- The same shapes on other formats are errors already: `TF.Number<{min: 1} | {max: 3}>`, `TF.Number<{max?: 5}>`,
  and `TF.FormattedArray<string[], {maxItems?: 3}>`.
- Why Go cannot see these: TypeScript drops the rule before Go reads the type
  (`packages/run-types/src/formats/structural.ts`).
  - A union: `CollectionLiteralPart` and `ObjectLiteralPart` map over `keyof P`, and a union has only the keys that all
    its members share, here none.
  - An optional rule: `P extends {contains: infer C}` is false for an optional key, so the rule becomes `unknown`.
  - `minContains` or `maxContains` without `contains`: `CollectionLiteralPart` keeps both keys out, and only
    `contains` brings them back. It affects arrays, sets and maps.
- A builder drops one known option too: `ObjectParamsType` leaves out `additionalOwn`, so
  `RT.object({a: TF.string()}, {minProperties: 1, additionalOwn: ['a']})` ignores it. The type form keeps it.

## Direction

Make the types pass on what was written, so the check in the params reader (`typeid/formats.go`) refuses it with the
same message as the others. No second check. `contains: string | undefined` with a required key stays a valid rule: the
entry may be `undefined`. A count without `contains` needs its own message, such as "`minContains` needs `contains`".

These types run on every formatted collection: measure the type cost (`type-budget`) before and after. The
implementer plans the details.

## Docs

None: the type formats overview already says that every param needs one exact value.

## Done when

- The five examples are build errors, for every collection that takes the rule (arrays, sets, maps, objects), through both call shapes.
- Types that build today keep their ids.
- The type cost stays inside its budget.
- The release notes name the new errors.
- The simplify-comments pass ran on every touched source file, committed on its own.
