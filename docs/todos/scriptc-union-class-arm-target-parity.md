---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-15
---

# Union member index must not depend on the target for registered classes

## Size

small: one dispatch function in the Go generator plus a cross-target test.

## Why

The wire never depends on the target. In `ts-go-runtypes/pkg/cachegen/typefunctions/union_flat_layout.go`,
`atomicEncodeDispatch` skips the exact-constructor class arms when
`m.ClassName == "" || ctx.Profile().StaticClassHandlers()`. Under scriptc a structural guard can then claim a
class instance first.

Example: `class Tick { constructor(public n: string) {} }`, registered on both sides, in
`Tick | Record<string, string>`, value `new Tick('x')`:

- node writes `[idxTick, …]`;
- scriptc writes `[idxRecord, {"n":"x"}]`, so a node decoder rebuilds a plain object, not a `Tick`.

On main since unions were always paired. Found while reviewing the collision-only union tagging work.

## Direction

- Both targets pick the same member for a registered class. For example, scriptc puts registered class arms
  first with a check it can compile (`instanceof` on the imported class, or the typed registry module), matching
  node's order.
- If scriptc cannot express that check, node matches scriptc's choice, or the union is refused at build time
  with a clear marker. The wire never silently differs.
- Unregistered classes stay structural on both targets: check that they already agree.

## Done when

- A test builds `Tick | Record<string, string>` (and a class beside an object literal of the same shape) on node
  and on scriptc and asserts the same wire and the same decoded class.
- No other place where the target profile changes member order. List the profile reads checked.
- Strict scriptc pins do not go up, or any rise is measured and has a comment naming its cause.
