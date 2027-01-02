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

   Without the union it works. The union member work may fix it on the way: run it first.

## Direction

Run them first, for `clone`, `compact` and `mutate`. Likely rules: a list is not an object (case 1, so decode is wrong),
and a key that may hold `undefined` is never written for a missing one. The implementer plans the details.

## Docs

None.

## Done when

- All three cases give one answer in parse and in decode with validate, in each strategy, through both call shapes.
- The parse fuzz lane passes with 2,500 rounds on three seeds.
- The simplify-comments pass ran on every touched source file, as its own commit.
