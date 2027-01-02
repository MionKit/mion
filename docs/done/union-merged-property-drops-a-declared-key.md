---
type: fix
spec: guidelines
size: medium
final-size: complex
status: done
created: 2026-12-31
---

# A property two union members share can lose a key one of them declares

## Size

`medium`: one wrong choice in the JSON encoder of object unions, with tests. Some JSON changes.

Final size: `complex`: it needed the order and the key test of the other todo.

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
- Causes. `MayBeUndefined`: `mayAccept` took `m: string | undefined` as a key that is always there, while the validator
  passes with the key missing. `Optional`: `mayTakeValueOf` returned false for candidates written without an index.
- Client and server must write the same.

## Done when

- Both examples keep `z` in the JSON and after decoding, keyed and compact, on Node and native.
- Output-compare shows changes only for unions with such a shared property.
- The release notes name the JSON change.

## Plan (approved 2027-01-02)

1. Only members the whole value fits count.
2. A member that declares every key the value holds goes before one that would drop a key.
3. Then the narrower type goes first, `unknown` and `any` last. Ties go by id text.

Same rule and same code as [`union-unknown-member-claims-date-prop.md`](union-unknown-member-claims-date-prop.md), which
has the details.

### As built, for this todo

- Both examples keep `z` in all strategies, in the JSON and after decode and parse. The JSON format is today's.
- `mayAccept` no longer takes `m: X | undefined` as a key that is always there. `mayHoldKeysOf` stays: it also answers
  for a shape with an index signature, where `mayAccept` is unsure.
- The nested case `{p: {id}} | {p: {id; email}}` keeps `email`.
- The `roundtrip` fuzz lane draws unions of objects with shared keys and checks that no key is lost.
- Left as it is: a value that no member declares whole is written as one member.
- Two lists need no test of the whole object when no other property is shared: an empty list is written alike as each.
- Left as it is: in a recursive type the key test looks at one round of the recursion.
- The key test has one function per pair of types, so types that share parts keep a small module.
