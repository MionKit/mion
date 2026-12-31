---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-31
---

# A property two union members share can lose a key one of them declares

## Size

`medium`: one wrong choice in the JSON encoder of object unions, with tests. Some JSON changes.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it next to [`union-unknown-member-claims-date-prop.md`](union-unknown-member-claims-date-prop.md): the same encoder
also picks a wrong member there.

## Intent

```ts
type Optional = {a: {n: string; m?: string}} | {a: {n: string; z: string}; b: string};
type MayBeUndefined = {a: {n: string; m: string | undefined}} | {a: {n: string; z: string}; b: string};
const v = {a: {n: 'x', z: 'z'}, b: 'b'};
```

| Type             | JSON today                               | Right                                                       |
| ---------------- | ---------------------------------------- | ----------------------------------------------------------- |
| `Optional`       | `{"a":{"n":"x"},"b":"b"}`                | `z` kept: `{"a":{"n":"x","z":"z"},"b":"b"}`                 |
| `MayBeUndefined` | `{"a":[0,{"n":"x","m":null}],"b":"b"}`   | `a` written as the second member: `{"a":[1,{"n":"x","z":"z"}],"b":"b"}` |

`v` fits only the second member: the first has no `b`, and its `a` has no `z`. But `a` alone also passes the type of `a`
in the first member, so the encoder writes it as that one and `z` is lost. No error is raised.

## Context

- Ran on main at 122344ce6, on Node and on native (scriptc 0.5.1): same JSON on both.
- The "right" JSON above keeps today's format. If the fix needs another format, say so in the plan.
- The choice is in `ts-go-runtypes/pkg/cachegen/typefunctions/union_member_pick.go`: `pickGuard` adds a test of the whole
  object when `mayTakeValueOf` says another member could own the value.
- Likely causes, not proven. `MayBeUndefined`: `mayAccept` takes `m: string | undefined` as a key that is always there,
  while the validator passes with the key missing. `Optional`: `mayTakeValueOf` returns false for candidates written
  without an index, on the ground that they "differ only by the keys they drop".
- `mayHoldKeysOf` in `union_flat_layout.go` already counts such a key as one that may be missing. Once `mayAccept` does
  too, see if one of the two can go.
- Client and server must write the same.

## Done when

- Both examples keep `z` in the JSON and after decoding, keyed and compact, on Node and native.
- Output-compare shows changes only for unions with such a shared property.
- The release notes name the JSON change.
