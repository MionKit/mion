---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-02
---

# Parse and decode differ on a key that holds only `undefined`

## Size

`medium`: one rule for a missing key, in three strategies and in parse and decode.

## Order

After the breaking release. If the plan changes what a valid value decodes to, the owner decides first.

## Intent

Same type, same result everywhere (owner, 2026-12-31): `createJsonParseFn` gives what decode and then validate give.

## Context

Found by the parse fuzz lane with 2,500 rounds, 2027-01-01. CI runs 60 rounds, which did not meet it. Older than the
rewrites in parse, which only changed when it was found.

1. `{p0: undefined}` with the `clone` strategy, for the JSON `[]`: parse refuses it, decode and then validate take it.
2. A missing key whose type is `undefined`: one of the two writes the key back as `undefined`, the other leaves it out.
   Which one does what depends on the type.
3. A `T | undefined` key inside a union, in all three strategies (found 2027-01-02):

   ```ts
   type U = {id: string | undefined; a: string} | {a: number};
   // {id: undefined, a: 's'} is written as {"a":"s"}: decode reads it, parse throws `expected union at $, got object`
   ```

   Without the union it works. Run again after the union member work, 2027-01-02: still so, in all three strategies.
4. The same with `any` beside it, in all three strategies:

   ```ts
   type U = {c?: string} | {c?: any; id: string | undefined};
   // {id: undefined, c: 5} is written as {"c":5}: decode reads it, parse throws `expected union at $, got object`
   ```

5. An empty list beside a tuple whose slot takes `undefined`, in `clone` and `compact`. Parse and decode agree, but the
   value comes back changed; `mutate` keeps it:

   ```ts
   type U = {b?: unknown[]} | {b: [unknown | null]; id: string};
   // {b: []} is written as {"b":[null]}, and comes back as {b: [null]}
   ```
6. Two parse strategies differ when an `overrideValidate` refuses one member of a union:

   ```ts
   type Small = {id: string}; type Big = {id: string; more: string};
   overrideValidate<Big>((v): v is Big => v?.more === 'ok');
   // Small | Big, {id: 'i', more: 'no'}: parse gives {id: 'i'} with clone, {id: 'i', more: 'no'} with compact
   ```

   Right: both drop `more`. Add it to `test/suites/overrides/UnionMemberPick.ts`.

## Direction

Run them first, for `clone`, `compact` and `mutate`. Likely rules: a list is not an object (case 1, so decode is wrong),
and a key that may hold `undefined` is never written for a missing one. The implementer plans the details.

## Docs

None.

## Done when

- Cases 1 to 4 give one answer in parse and in decode with validate, in each strategy, through both call shapes.
- Case 5 comes back as `{b: []}` in each strategy.
- Case 6 gives `{id: 'i'}` in `clone` and `compact`.
- The parse fuzz lane passes with 2,500 rounds on three seeds.
- The simplify-comments pass ran on every touched source file, as its own commit.
