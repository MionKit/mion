---
type: feature
spec: full-plan
status: ready
created: 2026-12-04
---

# Tuple serialization: fixed length, a short marker for a missing optional, rest as one last array

## Problem

This todo is about **serialization only**: the JSON a tuple turns into, and the JSON it is read back from. That
covers tuples inside user data and a route's params, which mion encodes as a tuple. What the values look like in
memory does not change: a handler still receives `(ctx, n, ...names)`, and a decoded `[number, ...string[]]` is
still a flat array. Validation, format transforms, the handler call and every other non-JSON family stay as they
are.

Today a tuple's JSON length depends on the value. Two things make it vary:

- **Missing optional items are cut off the end.** `[number, string?]` holding `[1]` goes out as `[1]`, and
  holding `[1, undefined]` it goes out as `[1,null]`.
- **Rest items are spread flat after the fixed items.** `[number, ...string[]]` holding `[1, 'a', 'b']` goes out
  as `[1,"a","b"]`.

mion is getting ready for native builds (scriptc, an ahead-of-time TypeScript compiler), and scriptc 0.4.17 sets
the rules. This change has no scriptc dependency: it is plain mion work. What we measured:

- A fixed-length tuple type with no optional or rest item parses and runs fully typed natively.
  `JSON.parse('[1,null,[2,3]]') as [number, string | null, number[]]` works.
- A shorter array is refused by the typed parse:
  `Uncaught TypeError: expected array of length 3 at $, got array`. Node reads it fine.
- A tuple type with an optional or rest item has no typed native form at all.

So the target is a JSON array whose length is fixed by the type, whatever the value:

| Tuple type | Value | JSON today | JSON after |
|---|---|---|---|
| `[number, string]` | `[1, 'a']` | `[1,"a"]` | `[1,"a"]` (unchanged) |
| `[number, string?]` | `[1]` | `[1]` | `[1,0]` |
| `[number, string?]` | `[1, undefined]` | `[1,null]` | `[1,0]` |
| `[number, string?, boolean?]` | `[1, undefined, true]` | `[1,null,true]` | `[1,0,true]` |
| `[number, (number \| string)?]` | `[1]` | `[1]` | `[1,null]` |
| `[string, (number \| null)?]` | `["a", null]` | `["a",null]` | `["a",null]` (stays `null`, a missing one is `false`) |
| `[number, ...string[]]` | `[1, 'a', 'b']` | `[1,"a","b"]` | `[1,["a","b"]]` |
| `[number, ...string[]]` | `[1]` | `[1]` | `[1,[]]` |
| `[number, string?, ...Date[]]` | `[1]` | `[1]` | `[1,0,[]]` |
| params of `(ctx, id: number, note?: string)` | `getUser(7)` | `{"users/getUser":[7]}` | `{"users/getUser":[7,0]}` |
| params of `(ctx, id: number, ...tags: string[])` | `tag(7, 'a', 'b')` | `[7,"a","b"]` | `[7,["a","b"]]` |
| params of `(ctx, ...ids: number[])` | `del(1, 2)` | `[1,2]` | `[1,2]` (unchanged, see below) |

## Rules (user decisions)

1. **Full length, always.** Every declared slot is written. Never shortened, also when trailing slots are empty.
   The JSON length of a tuple is `fixed items + optional items + (1 if it has a rest)`.
2. **A missing optional item is a one-value marker, picked per slot from its type.** JSON has no
   `undefined`. The marker is the first of `0`, `null`, `false` that the slot's encoded value can never be, so
   the decoder can always tell "missing" from a real value. This is the rule compact objects already use for a
   missing slot (`compact_placeholder.go`: `compactWireClasses`, `firstFreePlaceholder`): reuse those helpers,
   do not write a second copy. `0` (1 byte) wins for any slot that cannot hold a number, which is most of them;
   `null` (4 bytes) when the slot can hold a number; `false` when it can hold a number and `null`. When the slot
   can hold all three, the marker is `null` and a present `null` reads back as missing: the same rule as compact
   objects, pinned by a test. Decoding turns the marker back into `undefined`.
3. **A rest item is ONE array in the last slot.** `[]` when the value has no rest items.
4. **Only the new form is written and read.** No decoder code reads today's short or flat forms. A breaking wire
   change is fine: client and server always run the same mion version and the same generated code, so there is
   no old client to keep working. The router refuses a params array of the wrong length (see Router below). For a tuple
   nested inside user data, decoders follow the existing rule "convert only the exact wire form, leave anything
   else for validation to refuse" (`json_restore.go:41`, `bigint_wire.go:29`).
5. **A params type that is a plain array stays a plain array.** `(ctx, ...ids: number[])` gives a params type of
   `number[]`, not a tuple (`HandlerParams`, `packages/rpc-router/src/types/handlers.ts:44`). An array is not a
   tuple and keeps writing its items flat. Only a rest that FOLLOWS other items is nested.
6. **The in-memory value never changes shape.** Encoders read the flat value, decoders give back the flat value.

## Where the missing-slot marker is used today (verified on main)

The marker rule (rule 2) already exists, for the `compact` strategy only. Today a tuple uses `null` in every
strategy. The tuple work reuses these helpers and must not copy them:

| Piece | Where | What it does |
|---|---|---|
| The rule | `ts-go-runtypes/pkg/cachegen/typefunctions/compact_placeholder.go:7-8` | "holds the first of `0`, `null`, `false` the slot's ENCODED value can never be" |
| What a slot can hold | `compact_placeholder.go:22` `compactWireClasses` (literals `:68`, enums `:84`, objects `:97`, classes `:107`, unions `:115`) | a bitset of number / null / boolean; unsure answers all three |
| Pick the marker | `compact_placeholder.go:125` `firstFreePlaceholder` | `0`, else `null`, else `false`; none free gives `null` with `ok=false` |
| Union merged slots | `compact_placeholder.go:139` `mergedSlotPlaceholder` | the same for a union's merged object slot |
| Compact object, encode | `json_compact.go:204` (pick), `:239` and `:242` (write `accessor === undefined ? <marker> : expr`) | a missing optional property |
| Compact object, decode | `json_compact_restore.go:186-187` | `if (v[i] === <marker>) v[i] = undefined`, before any child transform |
| Compact union merged slot | `union_flat_compact.go:72,79` (pick, stored in `FlatMergedProp.Placeholder`, `union_flat_layout.go:84-85`), `json_prepare_clone.go:722,841-842` (write), `json_restore_clone.go:325` (read) | a merged property a member lacks |
| JSON size | `ts-go-runtypes/pkg/cachegen/jsonsize/jsonsize.go:464-477` `positionalMergedBytes` | counts a slot as `max(value, boolBytes)`, `false` being the widest marker |
| Docs | `container/website/content/01.rpc/02.server/07.json-round-trip.md`, section "Compact Payloads" | "A missing optional property is sent as the first of `0`, `null` or `false` its type cannot hold" |

After this change tuples use it in every strategy (clone, mutate, compact). Tuple slots are positional in every
strategy, so the marker is safe everywhere. Name the helpers for what they now do (they are no longer
compact-only), e.g. `compact_placeholder.go` → `absent_marker.go`, in their own commit; no old name kept.

## How tuples reach the encoders today (verified on main)

The reflection graph (`ts-go-runtypes/pkg/cachegen/runtype/serialize.go:870-922`, `projectTuple`) gives every
tuple element a `KindTupleMember` node with a `Position`:

- `Optional: true` for an optional element (`:906`), with the `| undefined` taken off its child (`:886-887`).
- `Flags: ["rest"]` for a rest element (`:909-910`). Its `Child` is the ELEMENT type, not an array.
  `isRestTupleMember` (`typefunctions/kinds.go:30-36`) reads that flag.
- `Flags: ["variadic"]` for a generic spread (`:912-913`). Out of scope (see below).
- `reflection.KindRest` is declared but never created by the Go side. Code that tests `Kind == KindRest` never
  matches (see JSON size below).

Six cache families write or read a tuple's JSON form. They live in `ts-go-runtypes/pkg/cachegen/typefunctions/`:

| Family | Role | Tuple code | What it does with a tuple today |
|---|---|---|---|
| `prepareForJsonMutate` (pj) | encode, in place | `json_prepare.go:343-397` | optional: `if (v[i] === undefined) {if (v.length > i) v[i] = null}` (`:389`), so a missing trailing slot stays missing; rest: `emitElementLoop` from its position (`:374-376`) |
| `restoreFromJsonMutate` (rj) | decode, in place | `json_restore.go:234-286` | optional: `if (v[i] === null) {v[i] = undefined}` (`:278`); rest: `emitElementLoop` (`:265-267`) |
| `prepareForJsonClone` (pjs) | encode, new value | `json_prepare_clone.go:550-620` | builds `[e0, (v[1] === undefined ? null : e1), ...v.slice(pos).map(...)]` (`:576-596`), then `trimTuple(tuple, v.length)` cuts it back to the value's length (`:605-620`) |
| `restoreFromJsonClone` (rjs) | decode | `json_restore_clone.go:69-77` | rj's tuple arm inside `if (Array.isArray(v))` |
| `compactForJson` (cj) | encode | `json_compact.go:115-116,141` | pjs's tuple arm |
| `compactFromJson` (cjr) | decode | `json_compact_restore.go:116-120` | rj's tuple arms, no `Array.isArray` guard at tuple level |

The shared element walk is `emitElementLoop` (`json_shared.go:66-83`):
`if (Array.isArray(v)) {for (let i = start; i < v.length; i++) {...}}`.

A family is skipped entirely when its "noop" check says the type needs no work. Then the value goes straight to
`JSON.stringify` / `JSON.parse` (`packages/run-types/src/runtypes/entryTuple.ts:343-344,388-393,579-596`; the
composite bodies in `json_composite.go:257-291`; the noop short form `:146-154`). The checks for tuples:

- pj / rj: `jsonNoopRecursive` (`noop_types.go:226-245`). An optional member is never noop, but a rest member is
  noop when its element is. So `[number, ...string[]]` is noop today and goes out flat.
- pjs / cj: `isNoopForPrepareJsonSafe` → `isExtraProof` (`noop_types.go:421-425`), whose tuple arm is
  `extraProofRecursive` (`json_prepare_clone.go:503-514`). It ignores both optional and rest. So
  `[number, string?]` with plain items is noop for clone today, and JSON.stringify writes `[1]`.
- cjr: `compactFromJsonNoopRecursive` (`noop_types.go:660-675`). rjs: `restoreJsonSafeNoopRecursive`
  (`noop_types.go:774-788`). Both: optional never noop, rest follows its element.
- `isJsonCompatible` (`json_compat.go:82-94`) ignores optional and rest. It is the only input to whether a union
  is written raw or wrapped in its `[index, value]` envelope (`union_flat_layout.go:193,326-345`).
- `atomicMemberExtraProof` (`union_flat_layout.go:290-312`) walks a tuple's members for the union dispatch chain.

How a route's params use these (`packages/core/src/constants.ts:81-107`, `PARSE_MODES`):

| Route strategy | encode | decode |
|---|---|---|
| `clone` (default) | pjs | rjs |
| `mutate`, `mutateStrict` | pj | rj |
| `compact` | cj | cjr |

Routes call the value-level families directly; the caller owns `JSON.stringify` / `JSON.parse`. The params type
is `PublicApi.types.params` (`rpc-router/src/types/publicMethods.ts:98-111`), compiled like any other type
(`ts-go-runtypes/pkg/compiler/apimeta/tree.go:200`, `pkg/compiler/resolver/apigen.go:631-656,727-729`).

## What shipped, where it differs from the plan

- **One marker helper, no strategy argument.** `absentMarkerOf` / `AbsentMarker` (`absent_marker.go`) serve every
  strategy: clone and mutate keep an object an object, compact makes it an array, and neither is one of `0`,
  `null`, `false`, so the encoded classes are the same in all three.
- **Leading and middle rests are unsupported by design (user decision).** The build refuses `[...A[], B]` and
  `[A, ...B[], C]` at the marker call with `marker-tuple-rest-not-last` (LevelError, no function built), for every
  family, the root and any nested position included (`compiler/resolver/tuple_rest_walk.go`). The JSON emitters
  handle a trailing rest only. Validation of such tuples refused every value on main; the refusal replaces it.
- **`tsTuple.rest` is an index** (`{optional: number[], rest?: number}`), not `true`: the slot it names is the last.
- **The schema admits all three markers on an optional slot** in the test-only proto emitter; the real renderer
  writes the slot's own marker (`{anyOf: [schema, {const: marker}]}`).
- **`JSONShape` drops tuple labels.** Keeping them cost more than it gave.
- **The marker reaches JS through a new reflection row slot 22, `absent`**, on optional tuple members, computed in
  Go by `AbsentMarker`. Core builds `paramsWireLength` and `paramsAbsent` (an object keyed by slot, since an array's
  holes would turn into `null` in JSON) from it; the router copies both and `paramsRest` to the client.
- **The client sends its metadata piggyback as `[ids, 0]`** when the middleware's row is unknown: `mode` is
  optional and `0` is its marker. With the row known it passes `[ids]` and the serializer writes the marker; the
  no-metadata-yet body lays out every method whose row is known the same way (`toParamsWireLayout`).
- **Two bugs found on the way, fixed here, own commits:** the batch mapping cache key lacked the param position
  (two mappings into two params of one route shared one step), and `tupleBytes` sized a rest by a kind nothing
  creates.
- **Step 9 (mutate resend), user decision: not a bug.** A mutate encoder consumes the caller's data by design and
  only the first round has to work. The client encodes `params.slice()`, so the top-level rest fold and a top-level
  union are written once on a retry (pinned by a client test). A union nested in the caller's objects is still
  wrapped again on a retry: accepted, no deep copy, no docs.
- **A tuple decoder checks the fixed length (user decision), not the router.** rj, rjs and cjr, root and nested,
  throw a typed `[mion]` error on an array of another length or a rest slot that is not an array, like the union
  decoder, for a tuple with an optional or rest item. A tuple with neither is its own JSON: its decoder stays noop and
  validation refuses another length, as on main. The router maps a params decoder's throw to `serialization-error`.
- **A first send of rest params is refused by `mionFetchMetadata` (user decision).** A flat body like `[1, [5, 6]]`
  for `(first: number, ...items: unknown[])` has the folded form's length, so the decoder can not tell them apart.
  For each id it is asked rows for whose params have a rest, the middleware stops the call with
  `serialization-error`, its rows in `errorData.metadata`; the client installs them and resends once with the
  encoder. A first send that omits an optional fails the decoder's length check and is resent once: accepted.
- **Batch placeholder: option A (user decision).** A root params slot that can not hold `null` and needs encoding
  passes a batch mapping's `null` through, in every strategy, so the other params still encode. The client encodes
  a known route on an early send too, and a mapped param skips the local type check its placeholder would fail.

### Why fixed length, and when to remove it

Fixed length (the decoder length check, the rest refusal in `mionFetchMetadata`, the first-send resend for a
missing optional) exists only to match scriptc's typed parse, which refuses tuples with optional or rest items.
Remove it once scriptc supports non-fixed tuples.

### Considered and parked (first sends)

- **Params as an object, not a tuple** (`[number, boolean, ...others: string[]]` sent as
  `{0: number, 1: boolean, others: string[]}`). scriptc supports interfaces (it maps tuples to interfaces inside).
  Pros: a missing optional is a missing key, no marker, and a first send can write index keys without metadata.
  Cons: a first send still can't build the rest (the client proxy only has positional args), so rest routes still
  resend; bodies grow by the keys; a second wire format beside user tuples. Turning the object back into an array
  on the server is cheap (folded into the generated decoder).
- **Server-side conversion of a first send's raw params in `mionFetchMetadata`**: rejected. scriptc's typed parse
  refuses the raw body before any conversion could run.
- **A per-route shape table** (wire length, rest position, markers) bundled for fetch-mode clients would let a first
  send write the fixed form. Parked: it costs bundle size.
- **The round-trip fuzz oracle treats a missing array item as `undefined`**: a decoded tuple holds an absent optional
  as an `undefined` slot (`[a]` decodes to `[a, undefined]`). Every lane skips a type whose optional tuple slot can
  hold a number, `null` and a boolean (no free marker).
- **HTTP fuzz: a new in-process lane, SH-TUPLE**, counts handler runs; `tuple.rest-not-array` expects `any`, since a
  lone value can still be a valid rest item for validation.

## Plan

### 1. Encoders write the fixed form

**Clone and compact encode** (`emitTuplePrepareForJsonClone`, `json_prepare_clone.go:550-611`):

- Optional slot: `(v[i] === undefined ? <marker> : expr)`, `<marker>` from
  `firstFreePlaceholder(compactWireClasses(member.Child, ...))`, the way `json_compact.go:204` does for compact
  object slots.
- Rest slot: replace the flat spread `...v.slice(pos).map(fn)` with one array element `v.slice(pos).map(fn)`.
  When the element needs no work, write `v.slice(pos)`: a copy is required anyway, because it is a new slot.
- Delete the `trimTuple` call and `trimTupleFn` (`:605-620`). The literal already lists every slot.
- The `isExtraProof` shortcut (`:554-556`) must not fire for a tuple that has an optional or rest member: see
  step 3.
- Today the loop `break`s after the first rest member (`:584`). Keep that, and put the rest array last.

```js
// [number, string?, ...Date[]] after the change (clone)
[v[0], (v[1] === undefined ? 0 : v[1]), v.slice(2)]
```

**Mutate encode** (`emitTuplePrepareForJson` / `emitTupleMemberPrepareForJson`, `json_prepare.go:343-397`):

- Optional slot: `if (v[i] === undefined) v[i] = <marker>`, same marker, with no length guard. Writing past the end grows the
  array, which is the point.
- Rest slot: after the element loop, put the tail into one slot: `v[pos] = v.splice(pos)`. That works for an
  empty tail too (`v.splice(pos)` gives `[]`).
- Order matters. The tuple arm emits the fixed and optional members first, then the rest. The optional marker
  fill must run before the rest is folded, or `v.splice(pos)` would see a short array. Make
  `emitTuplePrepareForJson` emit the rest member last, after the loop over the others, not inside it.
- The element loop for the rest must still run on the flat items (before the fold), so its accessor stays
  `v[i]`.
- **Mutate encodes are not safe to run twice.** Folding the rest twice gives `[1,[["a","b"]]]`. See
  "Client resend under mutate" below: that must be settled before this lands.

**Root and union cases.** A tuple at the root, inside an object, inside an array, inside a Map/Set and as a union
member all go through the same arms. Check each with a test (see Tests).

### 2. Decoders read the fixed form

Shared by rj, rjs and cjr (`emitTupleRestoreFromJson` / `emitTupleMemberRestoreFromJson`,
`json_restore.go:234-286`):

- Optional slot: `if (v[i] === <marker>) v[i] = undefined`, the same marker the encoder picked (one Go helper
  gives both sides the marker, so they cannot drift).
- Rest slot: unfold only the exact form. With `n` = the JSON length:

  ```js
  if (v.length === n && Array.isArray(v[n - 1])) {const r = v.pop(); /* element restore over r */ v.push(...r)}
  ```

  For a long rest, `push(...r)` can exceed the engine's argument limit. Use a loop
  (`for (let i = 0; i < r.length; i++) v.push(r[i])`) instead. Run the element restore on `r` before copying it
  back, with `emitElementLoop` over `r` from 0.
- Anything that is not the exact form is left alone, for validation to refuse. That is the existing decoder rule.
- Put the whole tuple arm inside `if (Array.isArray(v))` for cjr too, like rjs already does
  (`json_restore_clone.go:69-77`). Otherwise a non-array reaches `v.pop()` and throws a raw TypeError.
- The decoded value is full length: `[1]` encodes to `[1,0]` and decodes to `[1, undefined]`. No trim of
  trailing `undefined` slots: validation accepts `v[i] === undefined` for an optional (`validate.go:685-689`), and
  vitest's `toEqual` treats `[1]` and `[1, undefined]` as equal (`toStrictEqual` does not). Round-trip tests that
  use `toStrictEqual` on optional tuples switch to `toEqual` or expect the full-length value.

### 3. Noop and compatibility checks

A tuple that has an optional or a rest member now always needs work in every JSON family:

- `jsonNoopRecursive` tuple-member arm (`noop_types.go:234-245`): `if rt.Optional || isRestTupleMember(rt)
  return false`.
- `compactFromJsonNoopRecursive` (`noop_types.go:668-675`) and `restoreJsonSafeNoopRecursive`
  (`noop_types.go:782-788`): same.
- `extraProofRecursive` tuple-member arm (`json_prepare_clone.go:509-514`): return false for an optional or rest
  member. This also stops pjs from sharing such a tuple by reference. Check the other callers of `isExtraProof`
  still behave: `emitArrayPrepareForJsonClone` (`:533-547`), `atomicMemberExtraProof`
  (`union_flat_layout.go:290-312`), the union layout's `AtomicsExtraProof`.
- `isJsonCompatible` tuple-member arm (`json_compat.go:90-94`): false for an optional or rest member. The JSON
  form now differs from the value, so a union holding such a tuple must use the `[index, value]` envelope. This
  changes the JSON of those unions too: name it in the PR.
- `NoopPredicateAgreement` (`noop_types.go:846`) and its test compare each check with what the emitter really
  produces. Run them: they catch a check that was missed.

### 4. JSON size bound

`tupleBytes` (`ts-go-runtypes/pkg/cachegen/jsonsize/jsonsize.go:331-366`) feeds `paramsJsonMaxBytes` and so the
router's body limit (`packages/rpc-router/src/lib/bodyLimit.ts:15-42`).

- **Existing bug, fix here:** it tests `member.Kind == reflection.KindRest` (`:343`), which never matches, so a
  rest member is walked as one element through the generic arm (`:167`). A tuple with a rest is then BOUNDED at
  one rest item, and the router's body limit can refuse a valid request with several rest items. The only rest
  test (`jsonsize_test.go:139-145`) builds a fake `KindRest` node. Detect the rest by its flag, like
  `isRestTupleMember`, and take the array rule (`arrayBytes`, `:309-322`): unbounded unless the rest carries
  `maxItems`. Add a test that builds the node the way `projectTuple` does, and a router test that sends a
  request with many rest items under the computed limit.
- New form: the rest slot keeps its own brackets (`+2`) and counts as one member for commas. Remove the
  "spliced in" correction (`:348-350`). Optional members count as present. The marker can be LONGER than every
  value the slot holds (`false`, 5 bytes, for a `0 | null` slot of at most 4), so an optional slot costs
  `max(value bound, marker length)`. Reuse the
  compact rule (`positionalMergedBytes`, `jsonsize.go:464-477`: `max(size, boolBytes)`) or compute the slot's real
  marker; one helper for both.
- Delete the unreachable `KindRest` arm (`:169-170`) if nothing else creates that kind.

### 5. JSON schema

The JSON schema describes the JSON, not the value (see the website table "What the JSON Decodes To": a union is
its `[index, value]` pair, a Map its pairs). So the tuple schema follows the new form.

`tupleText` (`ts-go-runtypes/pkg/schemadoc/render.go:654-716`) today writes `prefixItems` (required, then
optional), `minItems` = required count, `items: <rest>` or `items: false`. New output for
`[a: number, b?: string, ...c: Date[]]`:

```js
{type: 'array',
 prefixItems: [{type: 'number'}, {anyOf: [{type: 'string'}, {const: 0}]}, {type: 'array', items: <Date>}],
 minItems: 3, items: false, tsLabels: ['a', 'b', 'c'], tsTuple: {optional: [1], rest: 2}}
```

- `minItems` = full JSON length; always `items: false`.
- An optional slot is its schema OR `{const: <marker>}`.
- The rest is one `prefixItems` entry, `{type: 'array', items: <element>}`.
- A new dialect keyword is needed so a reader can rebuild the TypeScript tuple (an optional slot and a
  `T | 0` slot look the same in plain schema, and so do a rest and a trailing array slot). Name it in one
  place with the others: `packages/run-types/src/standard/jsonSchemaDoc.ts:28` (the keyword list) and the
  website keyword table. Shipped as `tsTuple: {optional: number[], rest?: number}`: the rest's index, since a rest
  can sit anywhere.
- The "interleaved optional" degrade (`:688-692`) stays.
- **Existing mismatch, fix here:** `functionText` (`:744-781`) gives up on optional or rest parameters
  (`render.go:752-755`), but the website says "optional parameters, rest parameters and parameter names all
  work" (`08.json-schemas.md:220`). Make `functionText` reuse `tupleText` for its params, so both work.

### 6. `JSONShape`, the TypeScript type of the JSON

`packages/run-types/src/runtypes/jsonShape.ts`:

- `:126` maps tuples and arrays with one homomorphic mapped type, so `?` and the flat rest survive. Split tuples
  from arrays (`number extends T['length']` is true for an array or a tuple with a rest) and add a tuple helper:

  ```ts
  // sketch: required stays, optional becomes `X | marker` (no `?`), a trailing rest becomes one array slot
  // marker: the first of 0, null, false not assignable to the slot's JSONShape (type twin of firstFreePlaceholder)
  type JSONShapeMarker<J> = 0 extends J ? (null extends J ? (false extends J ? null : false) : null) : 0;
  type JSONShapeTuple<T extends readonly unknown[], D extends number> =
    T extends readonly [] ? [] :
    T extends readonly [infer H, ...infer R] ? [JSONShapeArraySlot<H, D>, ...JSONShapeTuple<R, D>] :
    T extends readonly [(infer H)?, ...infer R] ? [JSONShape<H, D> | JSONShapeMarker<JSONShape<H, D>>, ...JSONShapeTuple<R, D>] :
    T extends readonly (infer E)[] ? [JSONShapeArraySlot<E, D>[]] : never;
  ```

  Labels are lost in the sketch; keep them if it can be done cheaply, otherwise accept unlabeled slots and say
  so. A plain array (`number[]`) keeps today's `JSONShapeArraySlot<E>[]`.
- Update the comment at `:65` ("the array keeps its length").
- Type cost: run the type budget (`packages/private-type-budget`) before and after; the tuple recursion must not
  blow the instantiation count for long tuples.

### 7. Router

`packages/rpc-router/src/dispatch.ts`:

- `deserializeBodyParamsOrThrow` (`:286-324`): after the `Array.isArray` check, refuse a params array whose
  length is not the params JSON length, with the same `serialization-error` FatalError and a message like
  `params must have N items`. Only when the params type is a tuple. A missing key still returns `EMPTY_PARAMS`
  (`:292`) and validation refuses missing required params as today.
- Why refuse here and not leave it to validation: the client's early send, before it has the route's metadata
  (`serializeJSonBodyOptimistic`, `rpc-client/src/lib/serializer.ts:66-78`), writes the raw arguments. A route
  with an optional or rest param then gets a short or flat array. Refusing it with `serialization-error` makes
  the client fetch metadata and resend with the real encoder (`failedOnWire`,
  `rpc-client/src/middlewares/fetchMetadata.ts:33-39,105-108`). Without the refusal, a flat rest whose element
  type is itself an array or `unknown` could decode to a wrong value that passes validation.
- The router needs the params JSON length. `getParamsFromRunType` (`packages/core/src/runtypes/mionAdapter.ts:
  271-287`) already gives `paramsCount` (one entry per member, rest included, `:330-335`) for a tuple, and a
  single `{optional, rest}` entry when the params type is not a tuple (a bare rest array or a union of tuples,
  `:274`). Add one field, set only for a tuple root: `paramsWireLength = paramsCount`
  (`mionAdapter.ts:92-111`, `packages/core/src/types/method.types.ts:22-29`). Do not reuse `paramsCount`
  directly: it is also `1` for the non-tuple case.
- Headers middlewares (`runHeadersMiddleware`, `dispatch.ts:221-238`): the params tuple excludes the headers
  subset (`HeaderHandlerParams`, `handlers.ts:60`), so the same check applies to the body params.
- GET queries decode the same JSON from `?data=` (`lib/queryBody.ts:16-25`): covered by the same function.

**Batches** (`packages/rpc-router/src/batches.ts`). A batch mapping writes a value produced by one route into a
param of another route, into the target's raw JSON params before they are decoded (`:413-415`):
`targetParams[mapping.paramIndex] = mappedValue`.

- `paramIndex` is the argument position at the call site (client `subRequest.ts:33-41`, Go
  `ts-go-runtypes/pkg/compiler/requestbatch/mappings.go:57-91`). Keep it that way: it is not a wire index.
- Translate it when writing: when the target has a rest and `paramIndex >= restPos` (`restPos =
  paramsWireLength - 1`), write `targetParams[restPos][paramIndex - restPos]`, creating `[]` there if missing.
- The range check (`:291-305`) and the Go mirror (`mappings.go:214-260`, `batch.go:272-278`) stay.

### 8. Client

`packages/rpc-client/src/lib/serializer.ts`:

- `stringifyHandlerParams` (`:81-96`):
  - `if (json.encode.isNoop) return JSON.stringify(params)` (`:84`): after step 3 a tuple with an optional or
    rest is never noop, so this line only sees fixed tuples. Keep it.
  - The fallback `JSON.stringify(params, wireFormReplacer)` (`:87` with local validation off and a wrong-typed
    value, `:91-94` when the encoder throws on a batch mapping's `null` placeholder) writes the raw arguments.
    Make it write the fixed form: put each optional slot's marker in a missing slot up to the fixed length, fold
    the rest tail into one array. Put that in one small helper used by both fallbacks. It needs
    `paramsWireLength`, `paramsRest` and the per-slot markers on the client. The markers come from Go (the same
    helper as the encoders), carried with the method's metadata (e.g. a `paramsAbsent` list on the method rows,
    `apigen.go:740-800`): never recomputed in JS.
- **Existing gap, fix here:** `paramsRest` never reaches the client. `getSerializableMethod`
  (`packages/rpc-router/src/lib/remoteMethods.ts:65-98`) copies `paramsCount` and `paramNames` only. Add
  `paramsRest` and the new `paramsWireLength`, and their rows in the Go method modules if the client reads them
  from there (`apigen.go:740-800`).
- The batch mapping placeholder (`subRequest.ts:33-41`): the helper places the `null` at the translated
  position, like the router (step 7).
- `serializeJSonBodyOptimistic` (`:66-78`) stays: the router refuses a wrong length and the client resends.
- `packages/rpc-client/src/batch.ts:66-73` (`pickBatchId` keyed by `paramIndex`): unchanged, the index stays the
  argument position.

### 9. Client resend under mutate (settled: top-level copy only, see What shipped)

A `mutate` route's encoder changes the caller's objects in place. The client keeps `subRequest.params` and
encodes them again on a resend (stale metadata, `fetchMetadata.ts:109-116`). Folding a rest twice gives
`[1,[["a"]]]`, and a union inside mutate params is already wrapped twice today.

- First write a failing client test: a `mutate` route with a rest param and a union param, a first send with
  stale stored metadata, then the resend. Confirm whether params are encoded twice.
- If they are: encode a copy, never `subRequest.params` itself. A shallow copy of the params array fixes the
  rest fold at the top level, not tuples and unions nested inside the caller's objects. If a deep fix is needed,
  stop and ask the user.

### 10. Disk cache

`ts-go-runtypes/pkg/cachegen/diskcache/format.go:44`: bump `FormatVersion`, one line of history, as each wire
change does.

## Tests

Each family gets its tuple cases in the existing suite order (atomic, arrays, objects, recursive, unions). Every
case asserts the exact JSON and the round-trip back to the value.

**Go** (`ts-go-runtypes/pkg/cachegen/typefunctions/`, emitted-code and run tests):

- Per encode/decode family (pj/rj, pjs/rjs, cj/cjr): `[A, B]`, `[A, B?]` holding `[a]` and `[a, undefined]`,
  `[A, B?, C?]` holding `[a, undefined, c]`, `[A, ...B[]]` with zero, one and many rest items, `[A, B?, ...C[]]`
  holding `[a]`, a rest whose element needs a transform (`...Date[]`, `...bigint[]`), a rest whose element is an
  array (`...string[][]`), a tuple nested in an object, in an array, in a Map value, as a union member, and at
  the root.
- Marker choice per slot type: `string?` → `0`; `number?` → `null`; `(number | null)?` → `false`;
  `(number | null | boolean)?` → `null`, and a present `null` reads back as `undefined` (pin it). `[string,
  (string | null)?]` holding `["a", null]` now keeps its `null` (today it is lost): pin that too.
- Encoder and decoder of every family use the same marker for the same slot (one test over all families).
- The existing compact marker tests keep passing unchanged after the helpers move
  (`cachegen/typefunctions/compact_placeholder_test.go`, `union_flat_compact_test.go`).
- Decoders leave a wrong form alone: a short array, a flat rest, a rest slot that is not an array, a non-array.
- Noop checks: `[number, ...string[]]` and `[number, string?]` are no longer noop in any JSON family;
  `[number, string]` still is. `NoopPredicateAgreement` passes.
- `isJsonCompatible`: false for a tuple with an optional or rest; the union `[number, ...string[]] | string`
  uses the envelope.
- JSON size: the flag-based rest (built like `projectTuple`) is unbounded without `maxItems` and bounded with
  it; the nested form's bytes are exact for a filled sample.
- JSON schema (`pkg/schemadoc`): the three tuple shapes above, a labeled tuple, and a function with optional and
  rest params.
- Leading or middle rest (`[...string[], number]`): pin today's behavior with a test first. If any family writes
  or reads it wrong, fix it here; if it is unsupported by design, make sure the build says so.

**JS** (`packages/run-types/test/`):

- `suites/serialization/Tuples.ts` and `Functions.ts`: update expected JSON, add the cases above.
- `features/compactWireForm.test.ts`: compact tuples.
- `features/jsonSchemaDialectSpec.test.ts` (`:338-378`, `TS-LABELS` and the function rule): new tuple schema and
  the new keyword.
- `test/types/jsonShape*.test.ts`: the `JSONShape` of each tuple shape above.
- `test/fuzz/roundtrip/*`: run all lanes. Make the tuple generator (`test/fuzz/core/typeGen.ts`) produce
  optional and rest tuples if it does not.

**Router** (`packages/rpc-router/test/`):

- A route with an optional param called with and without it, a rest param with 0, 1 and many items, an optional
  then a rest, a bare rest (`...ids: number[]`), a headers middleware with an optional param, for each strategy
  (clone, mutate, mutateStrict, compact).
- A wrong-length params array returns `serialization-error`. A missing params key still returns the validation
  error it returns today.
- Batches: a mapping into a fixed param, into an optional param, into the first and a later rest item.
- Body limit: many rest items under the computed bound pass (the jsonsize fix).

**Client** (`packages/rpc-client/test/`):

- Bodies are written in the fixed form on the encoder path, on both fallbacks and with a batch placeholder.
- An early send (no metadata) to a rest route is refused and resent with the encoder; the call succeeds.
- The mutate resend test from step 9.

**Platforms and end to end**: the platform adapters' tests that send params bodies, the HTTP fuzz runner
(`packages/private-test-router-fuzz/test/fuzz/security/httpFuzzRunner.ts`), and the pre-publish e2e suites. Update
every hand-written body for a route with optional or rest params.

Full list of files that pin today's form: see "Files to update" below.

## Files to update

Tests and fixtures that pin today's short or flat form (found by a full search; plain fixed-params bodies need
no change and are not listed).

**Go**

- `cachegen/typefunctions/json_prepare_clone_literal_test.go:138-148` (`TestPrepareForJsonClone_OptionalTupleTrimsInPlace`,
  asserts `trimTuple(...)`): rewrite for the full literal, assert no `trimTuple`.
- No Go test asserts the mutate optional arm, the clone rest spread or the restore `null` arm today: add them
  (Tests above).
- `cachegen/jsonsize/jsonsize_test.go:139-145` ("tuple with rest", flat byte sum and the fake `KindRest` node).
- `convert/testdata/schemadoc_corpus.golden:43-46` (`OptPair`, `WithRest`): regenerate with
  `MION_UPDATE_GOLDEN=1` (`convert/schemadocprobe_test.go`), review the diff.
- `compiler/requestbatch/batches_test.go:550-556`: `paramIndex` stays the argument position; keep, and add a
  router-side test for the translation.

**run-types** (`packages/run-types/test/`)

- `suites/serialization/OptionalUnionEncoding.test.ts:62-86`: every expected string (`'["a"]'`,
  `'{"t":["a"]}'`, `'[["a","1",true],["b"],["c","2"]]'`, the test named "a short tuple stays short").
- `features/jsonShapeWire.test.ts:99-110` ("short tuples stay short").
- `types/jsonShape.test.ts:88-90` (`[string, (string | null)?]`); add rest cases, there are none.
- `features/jsonDecodeArrayGuard.test.ts:16,28,53,60-67` (flat rest wire and compact rest slot).
- `features/jsonSchemaOutput.proto.test.ts:126-135` and its test-only emitter `features/jsonSchemaOutput.proto.ts:341-364`.
- Round-trip suites that must keep passing: `suites/serialization/Tuples.ts` (`tuple_with_optional`,
  `tuple_rest_parameter`, `tuple_circular`), `CircularRefs.ts:85-127,233-261`, `Functions.ts:64,115-116`.
- `fuzz/core/typeGen.ts:1303-1313` (`genTuple`): fixed tuples only today, so no fuzz lane ever made an optional
  or rest tuple. Add both, with labels on and off.
- `fuzz/security/attackDictionary.ts:345-355` (`tuple.short`, `tuple.long`, `tuple.rest-overflow`): rewrite
  `rest-overflow` for the nested slot, add "rest slot not an array".

**Router, client, core**

- `rpc-client/test/client.spec.ts:1023-1036`: `restTags('a','b')` sent as `['a','b']` (middleware rest: check
  whether its params type is a tuple; a bare rest stays flat). `countIds(1,2,3)` is a bare rest: stays flat.
  Fixtures `private-test-server/src/test-server.ts:353-354`, `rpc-client/test/lib/parity.ts:115`.
- `rpc-router/test/maxBodySize.spec.ts:116-123` (`restIds`, bare rest): unchanged form; add a
  `first, ...rest` case for the jsonsize fix.
- `rpc-router/test/batches.spec.ts:955-981` (`firstAndRest` body `[1, 2]`, expects `[1, 2, 7]`): new body
  `[1,[2]]`, the mapping lands in the rest slot.
- Short bodies to make full length:
  - `rpc-router/test/middlewares/fetchMetadata.spec.ts:470,535,585,665,704` (`mode` omitted).
  - `rpc-router/test/middlewares/syncRoutes.spec.ts:136` (`bye: ['Ana']`).
  - `rpc-router/test/dispatch.spec.ts:266-286` (`allOptional`, `oneRequired`), `:1052` (`loose`), `:1076`
    (`valueOf`): check each against the new length check; an absent key stays allowed.
  - `core/test/runtypes/mionAdapter.spec.ts:121,146-148,174,423` (`savePet` decodes a one-item array).
  - `platform-vercel/test/devServer.spec.ts:120` (`{getDate: []}` for `getDate(dataPoint?)`).
  - `rpc-client/test/lib/serializer.compact.spec.ts:81-94` (`describeEvent` without `note`).
- Platform tests call `getDate(ctx, dataPoint?)` with one item, already full length: aws, bun, cloudflare,
  gcloud, node, uws, vercel suites. Run them; no edit expected. `platform-node/test/mionHttp.spec.ts:96` sends
  `{}`: still allowed.
- Optional-param fixtures in `private-test-server/src/test-server.ts` (`:198,213,220,263,292,300,344,352,432,
  571`): the client writes them; run the suites that use them.
- `private-test-router-fuzz/test/fuzz/security/httpFuzzRunner.ts`: add the attacks from Fuzzing; `:132`
  `session(token?)` gets a valid body with and without the token.

**End to end**

- `container/pre-publish-e2e/mion-consumer/src/server/server.ts:32` (`greet(name, greeting?)`, compact) and
  `src/tests/compact.spec.ts:64` (`greet('World')`): passes through the client; run it.
- Hand-built bodies in `container/pre-publish-e2e/mion-bun/test/e2e.test.ts:44,54` and
  `mion-consumer/edge/test/edge.spec.ts:34,42`: fixed params, run only.

## Fuzzing

- Round-trip lanes already cover random types: they are the oracle (`decode(encode(v))` deep-equals `v`, and
  `JSON.parse(encode(v)).length` equals the fixed length for every tuple). Add that length check to the tuple
  lane.
- HTTP fuzz: add attacks for a too-short params array, a too-long one, a rest slot that is not an array and
  `null` in a required slot, each expecting a 4xx error and never a handler call.

## Benchmarks

Before and after, numbers in the PR, any slowdown reported to the user before merging:

- `pnpm exec vitest bench --project router dispatch` (`packages/rpc-router/src/routes/dispatch.bench.ts`).
- `pnpm miondevx bench serialization`.

Expected costs: a marker (usually 1 byte) per missing optional, one array per rest, and `[number, ...string[]]` losing its noop
shortcut.

## Docs

- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, existing section "What the JSON Looks
  Like" (line 32 says "`undefined` in an array or tuple becomes `null`, so the positions stay the same"): a
  tuple is always full length, a missing optional is a short marker (`0`, or `null` / `false` when the slot can
  hold a number), a rest is one array in the last slot. Small
  example.
- `container/website/content/02.runtypes/02.guide/08.json-schemas.md`: the keyword table (the new tuple
  keyword), the "What the JSON Decodes To" table (a tuple row), "Tuple Slot Names" (the new schema), "Function
  Signatures" (now true for optional and rest params).
- `container/website/content/01.rpc/02.server/07.json-round-trip.md`, existing section "Compact Payloads": the
  marker line now covers tuple slots too, and say it applies to tuples in every strategy (state it once on the
  runtypes page above and link to it from here, not twice).
- `container/website/content/01.rpc/02.server/03.call-context.md`, existing sections "Request and Response
  Format" and "Request Body Safety": the params array is full length, a missing optional as its marker, rest as one last
  array; a wrong length is refused.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- The handler call (`executable.handler(context, ...params)`, `dispatch.ts:240-248`). Calling handlers without
  spreading an untyped array is a separate change.
- Validation, `validationErrors`, `formatTransform`, `removeUnknownKeys`, mocking: they work on the value, which
  does not change.
- Union `[index, value]` envelopes and Map `[key, value]` pairs: fixed-length tuples already, no change.
- Generic spreads (`Flags: ["variadic"]`): resolved types only.
- Reading today's forms: client and server share one version, nothing sends them.

## Done when

- Every JSON encoder writes tuples at full length, a missing optional as its slot's marker, rest as one last array; every decoder
  reads that form back to the same flat value.
- A tuple decoder with an optional or rest item refuses an array of the wrong length; batch mappings into rest params
  land in the rest slot.
- The client writes the fixed form on every path, `paramsRest` and `paramsWireLength` reach it.
- JSON size bound (rest bug fixed), JSON schema (function params fixed) and `JSONShape` match the new form.
- The mutate resend question is settled with a test.
- Disk cache version bumped. Marked as a breaking wire change (`feat(run-types)!:`).
- Benchmarks before and after in the PR. `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
