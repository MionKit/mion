---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# A union member with an `unknown` property claims a `Date` from a richer member

## Size

`complex`, since some JSON changes: one wrong member choice in the JSON encoder of object unions. Pre-existing, found
while fixing inherited-name optionals.

Final size: `complex`, as planned.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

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
- It happens with no inherited name too: `{a?: unknown} | {c: number; a: Date}` with `{c: 1, a: new Date(0)}` gives
  `a` as text. Unions told apart by a literal are right.
- The JSON of such unions changes.
- Re-check: build `U`, run its JSON encoder and decoder on `v`, compare with the input.
- Check the client package too: client and server must pick the same member.

## Done when

- The example round-trips to `{c: 1, a: Date}`, on server and client.
- A test for it, and output-compare shows only types with such a union change.
- The release notes name the JSON change.
- Both simplification passes run.

## Plan: the member that keeps the most data (approved 2027-01-02)

One rule for both union todos, in every strategy, on client, server and native:

1. Only members the whole value fits count.
2. A member that declares every key the value holds goes before one that would drop a key.
3. Then the narrower type goes first, `unknown` and `any` last. Ties go by id text.

Member numbers in the JSON do not change, only which member is picked.

- **Order** (`reflection/holds_all_of.go`): `HoldsAllOf(one, other)` says that `one` keeps all data of any value both
  accept. `NarrowFirst` sorts by it: again and again the smallest id among the members with no narrower one left.
  The union's try order and the candidates of a shared property use it.
- **Recursive types**: an answer that rests on a question still open is kept only once its whole cycle is finished, so
  the order of asking changes nothing.
- **Key test** (`typefunctions/union_dropped_probe.go`): `loses` = the value holds a key only the other member declares,
  the other drops none this one keeps, and the value fits the other. Key names are read first, the validator of the other
  member runs only when such a key is there. Types where no key can be dropped get no test.
- **Parse**: a member that drops a key waits until the others were tried, each once.
- **Cost**: one key-name test per later member that could keep more, same growth with depth.

### As built, for this todo

- `{a?: unknown} | {c: number; a: Date}` writes `a` as a `Date`, whichever member comes first by id text.
- When two shared properties would put two members in opposite orders, all properties use one member order. Without it
  each property could take its own member, and parse refused the mix.
- A list passes an object type that asks for no key, so the two are now told apart by the whole object.
- Left as it is: a true tie. In `{a: unknown; b: Date} | {a: Date; b: unknown}` each member keeps one `Date`, so the id
  text picks.
