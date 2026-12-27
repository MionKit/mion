---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-27
---

# A union member with an `unknown` property claims a `Date` from a richer member

## Size

`small`: one wrong member choice in the JSON encoder of object unions. Pre-existing, found while fixing
inherited-name optionals.

## Intent

```ts
type U = {a?: unknown} | {c: number; a: Date; toString?: string};
const v: U = {c: 1, a: new Date(0)};
// encode then decode:
// today: a is the string '1970-01-01T00:00:00.000Z', toString reads the inherited function
// right: a is a Date, toString reads undefined (the second member matches, it has the required c)
```

The encoder treats the value as the first member, the one with `a?: unknown`, because `unknown` accepts the `Date`.
So `a` goes out as plain JSON and the decoder has no reason to turn it back into a `Date`. The second member is the
better match: it has the required `c` and types `a` exactly.

## Context

- Same result on main before the inherited-name restore work: it is not caused by it.
- Re-check: build `U`, run its JSON encoder and decoder on `v`, compare with the input.
- Check the client package too: client and server must pick the same member.

## Direction

The member choice must prefer a member whose required keys all appear in the value over one that only matches
through `unknown` / `any` properties. Smallest fix in the union member choice; types with no such union keep
byte-identical output. The implementer plans the details.

## Done when

- The example round-trips to `{c: 1, a: Date}`, on server and client.
- A test for it, and output-compare shows only types with such a union change.
- Both simplification passes run.
