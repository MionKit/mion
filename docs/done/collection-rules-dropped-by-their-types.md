---
type: fix
spec: guidelines
size: complex
final-size: complex
status: ready
created: 2026-12-31
---

# Collection and object rules that their types drop are ignored, with no message

## Size

`complex`: a new build error, and a change to exported types. Breaking.

Final size: `complex`, as planned.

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

## Plan: pass on the bag as written (approved 2026-12-31)

Built with the other todo of the same pull request.


### Change

1. `packages/run-types/src/formats/structural.ts`: the exported types pass on the whole bag. The builder types unwrap
   `RunType<X>` per key, with no key list.
2. `typeid/collection_options.go`: sorts the keys of a collection bag. What a slot carries leaves the params, so the id
   stays. An optional rule or a count without `contains` is refused on the road every other param uses.
3. Both collapse files: a bag that only holds such keys still counts as "rules lifted".
4. `resolver/builder_options.go`: the first argument is the options only for a builder of exactly two parameters.

### Collections: the five examples + the rest (ran, exact messages)
| written | message |
|---|---|
| `{minItems:1} \| {maxItems:3}` | `TF.FormattedArray`: the params object is `{ minItems: 1; } \| { maxItems: 3; }`. Write one exact value or leave it out |
| `{contains?: string}` | `contains` is `string \| undefined`. Write one exact value or leave it out |
| `{patternProperties?: {'^a': string}}` | `patternProperties` is `{ '^a': string; } \| undefined`. … |
| `{propertyNames?: TF.String<{maxLength:3}>}` | `propertyNames` is `String<{ maxLength: 3; }, never> \| undefined`. … |
| `{minContains: 2}` (also `maxContains`, Set, Map, builders) | `minContains` needs `contains` |
| `RT.object({a}, {minProperties:1, additionalOwn:['a']})` | builds, `additionalOwn` now arrives |
`{contains: string | undefined}` with a required key still builds with the same id. The builders give the same messages with a cast bag. A union bag prints as written.

### Type cost (type-budget: fixed / each further use)
| | before | after | budget |
|---|---|---|---|
| `RT.array(x,{minItems})` | 469 / 99 | 259 / 73 | 469 / 99 |
| `RT.array(x,{contains,minContains})` | 488 / 113 | 281 / 90 | |
| `RT.record(x,{minProperties})` | 511 / 118 | 288 / 87 | 511 / 118 |
| `RT.object(c,{minProperties})` | 655 / 194 | 432 / 163 | 655 / 194 |
| `RT.object(c,{patternProperties})` | 709 / 245 | 485 / 202 | |
| `FormattedArray<…,{minItems}>` | 78 / 22 | 24 / 10 | |
| `FormattedSet` / `FormattedMap` | 219 / 21, 235 / 21 | 165 / 9, 181 / 9 | |
| `FormattedObject {minProperties}` | 93 / 32 | 42 / 20 | |
Cheaper everywhere. The budgets get lowered to the new numbers. `tsc` on all of run-types (type tests included): clean.

### Ids stay
Ran: 51 types and builder calls before and after (lists, tuples, sets, maps, objects, records, nested, `Readonly`, recursive). All ids equal, except:
- `{contains: A} | {contains: B}`: built as a union of two lists by accident, now refused like every union bag (Q4).
- A recursive list with an EMPTY bag, `interface T {kids: TF.FormattedArray<T[], {}>}`: new id, same behaviour.
- A hand-written `string[] & TF.StructuralBrand<'formattedArray', {}>`: now the id of `string[]`. One converter test pins the old text.
The PR gets a table test with the ids written down.

## What shipped

- As planned. The final types unwrap a `RunType` per union part: `{maxProperties: undefined}` in a builder would else
  read as `unknown`.
- `contains` whose own type has no value is refused too, unless `minContains: 0`. `contains: number` on a `string[]`
  still builds.
- Two ids of working types move: a recursive list with an empty bag, and a hand-written
  `string[] & TF.StructuralBrand<'formattedArray', {}>`, which is now `string[]`. A `Readonly` around two nested formatted objects with different `propertyNames` used to refuse
  every key, and is now a build error.
- Refused too: a union, an optional key or `| undefined` inside `patternProperties`, and `| undefined` in
  `propertyNames`. An option set to `undefined` in a builder asks for nothing.
- Type cost ended lower than the plan: `RT.array(x, {minItems})` 274 / 73, `RT.record` 296 / 83, `RT.object` 440 / 159.
  The budgets were lowered.
- Docs changed after all: one line and one note in the collections page.
