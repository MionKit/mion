---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# An `undefined` optional tuple slot comes back as `null`

## Size

`complex`, since it is breaking: one rule in the JSON decoder and in parse, for each kind of slot, plus the disk cache
version.

Final size: `complex`, as planned.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

What the JSON encoder writes, the decoder must read back as a valid value. For an optional tuple slot that holds
`undefined` it gives `null`, which the type does not allow.

## Context

Run on `main`, 2026-12-27, default options:

```ts
type Pair = [number, number?];
const json = createJsonEncoderFn<Pair>()([0, undefined]); // '[0,null]', right
const back = createJsonDecoderFn<Pair>()(json); // [0, null]
createValidateFn<Pair>()(back); // false
```

| slot                                           | decoder                   | `createJsonParseFn`                |
| ---------------------------------------------- | ------------------------- | ---------------------------------- |
| `number?`, `string?`, `boolean?`, `'x'?`       | **`null`, invalid**       | `undefined`, right                 |
| `(string \| number)?`                          | **`null`, invalid**       | `undefined`, right                 |
| `Date?`, `{a: number}?`, `number \| undefined` | `undefined`, right        | `undefined`, right                 |
| `(number \| null)?` holding `undefined`        | `null`, valid but changed | `undefined`, right                 |
| `(number \| null)?` holding `null`             | `null`, right             | **`undefined`**, valid but changed |

- The guide says that `undefined` in a tuple is written as `null` so the positions stay the same. That part is meant.
- The decoder leaves plain JSON kinds alone, since they need no change. An optional slot does need one: `null` back to
  `undefined`.
- It is easy to meet: mocks put `undefined` in an absent optional slot. A tuple that is simply shorter, `[0]`, works.
- With the `fixedTuples` option a missing item has its own stand-in value. Not checked here.
- 90 of 200 mocks of `Pair` fail `validate` after a round trip. The default decoder and `compact` are wrong, `mutate`
  and `createJsonParseFn` are right. Optional route params are fine (all checked 2026-12-30).
- Not checked: a route with `parser: 'compact'`, and a tuple that a route returns, read by the client.
- Owner, 2026-12-31: an empty slot decodes to `undefined`. `null` stays `null` where the type allows it, the same in the
  decoder and in parse. This changes what parse gives for `(number | null)?` holding `null`.

## Direction

1. In the decoder, an optional slot whose type does not hold `null` turns `null` into `undefined`, the same rule the
   parse function follows. Use one rule for both, not two.
2. `(number | null)?`: JSON cannot tell the two apart. `null` stays `null` in both, since it is what the
   JSON says. Parse changes for it.
3. Check every JSON strategy, a slot in a nested tuple, and the two cases listed as not checked.

Speed matters here: tuples with no optional slot must keep the same code. The disk cache version goes up, main's
value + 1 at merge time. The implementer plans the details.

## Limits

Without `fixedTuples`, `undefined` in a slot that also allows `null` cannot come back as `undefined`. With it, only a slot that
also holds a number and a boolean cannot.

## Docs

The page on the JSON round trip, existing list of what changes on the way: one line on the optional slot.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every invalid row above gives `undefined`, through both call shapes, in JavaScript and in a scriptc build.
- `(number | null)?` holding `null` gives `null` in the decoder and in parse. The release notes name it.
- The round trip fuzz test draws tuples with `undefined` in an optional slot.
- Code of tuples with no optional slot is unchanged.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: one rule for the optional slot (approved 2026-12-31)

One answer on the wire model, read by every decoder and by parse:

```go
slot.RestoresAbsent = slot.Absent != "null" || !acceptsNull(member.Child, ctx)
```

- True: the stand-in (`null`, or with `fixedTuples` the first free one) reads back as `undefined`. False: the slot holds
  `null`, which stays, with `fixedTuples` too.
- The clone, mutate and compact decoders and parse read it. The typed readers report the change, so their code is no
  longer dropped as "nothing to do", which was the bug.
- A union member with such a slot is rebuilt where the JSON is read as is, like a member with a dropped `any` key. What
  the encoders write does not change.
- Tests: every row above and unions, nested tuples and lists, each strategy, both wire modes, both call shapes, JavaScript
  and scriptc; a param and a returned tuple through the router and client in each parser; the round trip fuzz draws
  `undefined` in an optional slot and skips no tuple.
- Disk cache version 65 (64 is taken by the scriptc 0.6.1 update).
