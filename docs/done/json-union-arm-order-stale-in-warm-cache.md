---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-26
---

# A warm disk cache keeps the old order of a union, so encoder and decoder disagree

## Size

`small`: one more fact in the disk cache's record of a type, compared on read, plus tests. One area, existing pattern.

Final size: as sized.

## Intent

When the members of a union are written in another order, the next build must not reuse functions made for the old
order. Today it does, and JSON encoded by one function is read back wrong by the other. The data is lost with no error.

Reproduced end to end with `mion compile` on 2026-12-26 (`"incremental": true`, which turns the disk cache on):

```ts
// build 1
type U = {a: Date}[] | {b: bigint}[];
createJsonEncoderFn<U>();

// build 2, same cache: the members are swapped, and a decoder is added
type U = {b: bigint}[] | {a: Date}[];
const encode = createJsonEncoderFn<U>();
const decode = createJsonDecoderFn<U>();
decode(encode([{a: new Date(0)}]));
```

|         | encoded                                   | decoded                          |
| ------- | ----------------------------------------- | -------------------------------- |
| today   | `[0,[{"a":"1970-01-01T00:00:00.000Z"}]]`  | `[{b: undefined}]`, no error     |
| right   | `[1,[{"a":"1970-01-01T00:00:00.000Z"}]]`  | `[{a: 1970-01-01T00:00:00.000Z}]` |

A build with an empty cache gives the right row.

## Context

- Some unions travel as `[index, value]`. The index is the member's place in the union, as the TypeScript checker
  orders it. For types without a name of their own, that order follows their place in the source.
- The type id ignores the order on purpose: `A | B` and `B | A` are one type with one id.
- The disk cache stores each generated function under its type id. An entry also records every type its walk read, by
  id and name. On read, a changed id or name makes the entry a miss. Nothing compares the order of a union's members.
- So a swapped union keeps its old functions. If all of them come from the cache they still agree with each other. As
  soon as one is new (a decoder added, another strategy, a cleared or separate cache), the two sides use different
  numbers.
- Every function family that writes one branch per member is affected, not only the encoder and decoder, in both JSON
  strategies. So are unions of discriminated objects, of plain objects, `Set`, `Map` and index signature types, beside
  arrays. Measured on 120 pairs of members, each in 7 positions with 10 functions: the order changes the output of 17
  pairs, and all 17 were stale on a warm cache.
- Not affected: objects with swapped properties (a property's id holds its place, so the entry already misses), and
  unions whose members the checker always puts in the same order, such as `'x' | 'y' | Date` (checked: no output
  changes on a swap, and every entry is still a hit).
- Owner, 2026-12-26: file it as its own small fix. "A bug fix found on the way is only the smallest fix for that bug."
  Anything more is described to the owner, not built.

## Direction

- The cache's record of a type also holds, for a union, the ids of its members in order. On read, another order is a
  miss, and the function is generated again. It covers every function family, since they share that record.
- Tried on a throwaway copy: the example then gives the right row, and the existing drift tests (warm build equals cold
  build) pass.
- The stored layout changes, so the disk cache version goes up: main's value + 1 at merge time. PR #928 is in flight
  and raises it too: whichever merges second takes the next number. Nothing else is shared with it.
- The implementer plans the details.

Rejected:

- Putting the order into the type id: it changes the id of every union, and makes two equal types different.
- Not caching types that hold a union: slower builds for everyone.
- Sorting the members so that every build numbers them alike: it changes the numbers in JSON that exists today. See
  Limits.

What else could break: no wire format change (an empty cache already gives these numbers), no change in generated text,
no new diagnostic. An unchanged union must still be a hit, or warm builds get slower.

## Tests

- Go, beside the existing drift tests, with both call shapes (`getRunTypeId<T>()` and `getRunTypeId(value)`): build a
  union, swap its members, build again on the same cache. The warm output equals a cold one, for the encoder and the
  decoder, both strategies, plain JS and typed output. The union also sits in a property, an array and a `Map`. Each
  fails before the fix.
- Go: a second build of an unchanged union reads its entries from the cache.
- End to end: the example above, with the real compiler, decodes to what was encoded.

## Limits

**Two programs built apart can still number the members differently.** This fix compares a cache with its own build. It
does not make a client and a server agree. Reproduced on 2026-12-26 with no cache, identical shared files and one type
id:

```ts
// a.ts:  export interface Item {at: Date}
// b.ts:  export interface Item {qty: bigint}
// shared.ts
import type {Item as A} from './a.js';
import type {Item as B} from './b.js';
export type L = A[] | B[];
```

The server imports `shared.ts`. The client imports `b.ts` first, then `shared.ts`. The client sends
`[1,[{"at":"1970-…"}]]`, and the server refuses it: `expected string at $[1][0].qty, got undefined`. The checker
orders two types of the same name by the order their files were loaded in. It needs two members with the same name, or
without one, from different files.

Curing it means one fixed order for every build. That changes the numbers on the wire for unions that work today, so it
is a breaking change and its own decision. **Open, for the owner.**

## Docs

Docs: none, because the documented behavior does not change. The build now does what the page says.

## Done when

- The example decodes to what was encoded, on a warm and on a cold cache.
- The drift tests above pass, and an unchanged union is still read from the cache.
- The disk cache version is main + 1.
- Every existing test passes, with no wire format change.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: member order in NodeRefs (approved 2026-12-26)

- `NodeRef` (`pkg/cachegen/diskcache/format.go`) gains `Members`, a union's member ids in order. `cachedNodeRefs` writes
  it, `nodeRefsLive` compares it (`pkg/cachegen/typefunctions/module.go`). The primitive and the JSON composite caches
  both go through these two, so every family is covered.
- `Children` is stored, not `SafeUnionChildren`: the second is computed from the first plus the members' own shapes,
  which their ids already hold.
- The record was missing this fact because it assumed a type id says everything about a node but its name. The id leaves
  the order of a union out on purpose.
- `FormatVersion` + 1, in its own commit.
- Tests: `TestDiskCacheDrift_UnionOrder_*` and `TestDiskCacheDrift_UnchangedUnionIsRead_*` (static and value), a unit
  test beside the other `NodeRef` ones, and the example above through `mion compile` in `cache-disk.test.ts`.
- Some checks read types without recording them. They only answer yes or no about the whole type, so the order of a
  union cannot change them. The circular guard, which reads types too, never reaches the disk cache.

## Measured

Warm `mion compile --no-emit`, before and after:

| Package            | Warm build, median | Cache content             |
| ------------------ | ------------------ | ------------------------- |
| `private-examples` | 915 ms, 910 ms     | 2,165,515 B, 2,181,525 B  |
| `run-types`        | 7,615 ms, 7,475 ms | 1,022,952 B, 1,041,354 B  |

The 120 pairs above, after the fix: 0 stale.
