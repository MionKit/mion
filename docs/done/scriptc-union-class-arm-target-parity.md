---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-15
---

# Union member index must not depend on the target for registered classes

## Size

complex: one concern, but it adds a generated export and a generated-name kind, and touches the generator, the module
writer and the TypeScript tests. Filed as `small`.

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

## Facts checked on 2026-12-30

- `Tick | Record<string, string>` with `new Tick('x')`: Node writes `[0,{"n":"x"}]` and reads back a `Tick`. Native writes
  `[1,{"n":"x"}]` and reads back a plain object. Same on scriptc 0.6.1.
- `{n: string} | Tick` with the plain value `{n: 'x'}`: Node encodes it, native throws `Value is not an instance of 'Tick'`.
  Part of this todo.
- Owner rule: the same type gives the same result everywhere, Node and native, client and server. The JSON of the Node
  build is the right one and must not change.

## Plan: exact class check on native (approved 2026-12-31)

More cases of the same cause, all in this PR:

| Type                                        | Value           | Node                  | Native before                               |
| ------------------------------------------- | --------------- | --------------------- | ------------------------------------------- |
| `Tick \| Tock` (same shape, registered)     | `new Tock('x')` | `[1,{"n":"x"}]`       | throws `Value is not an instance of 'Tick'` |
| `{a: Tick} \| {a: {n: string; m?: string}}` | `{a: {n: 'x'}}` | `{"a":[0,{"n":"x"}]}` | throws `expected Tick at $, got object`     |
| `{f: string; g?: string} \| Free`           | `{f: 'x'}`      | `[0,{"f":"x"}]`       | throws `not representable in the target union` |

`Free` is not registered: unregistered classes did not all agree either.

1. `class_handler.go`: the handler module `h/<id>` remembers the class passed to register and exports the exact check
   `__rtcsIs_<id>(v: unknown): boolean`, the same test Node does. It answers `boolean`, not `v is T_<id>`: with the
   type guard a subclass value aborts the binary. It is an export of its own because a method on `__rtcs_<id>` costs
   strict findings in every program with that class. The class is not imported as a value: that changes module load order.
2. `codenode/typename.go`, `entrymodules.go`, `typemodules.go`, `module.go`: the new name and its import.
3. `union_flat_layout.go`, `atomicEncodeDispatch`: on native a registered class's exact arm goes first, as on Node, but
   only when an earlier arm could take the instance. Other unions keep their output.
4. `json_prepare_clone.go`: when another member can hold the class's required keys, the class arm copies the declared
   keys as plain data. Merged-property candidates too, keyed and compact. Not for a class with its own `serialize`.

Decisions:

- `Money | {cents: number}` where `Money` has its own `serialize`, with a plain value: native keeps its throw, since the
  typed handler takes a real `Money` only. Documented.
- A registered class nested in a plain value, and `createRemoveUnknownKeysFn` on such a union: not here, own todo.
- No strict pin goes up. A user's affected union gets about 9 to 12 more strict findings: those unions gave wrong data.

Profile reads checked (only `union_flat_layout.go` 314 changes which member is picked): scriptc_walk 49;
scriptc_stringify 35; resolver 305; apigen 425; class_registration 271, 376; scan 854, 1052, 1117; compile 121, 122;
unknownkeys_shared 145; union_flat_layout 314, 766; class_serializer 71; remove_unknown_keys 79, 179, 302, 392, 556;
typed_delegate 15; walker 859, 861, 887, 917, 927, 984, 1009; mock_gaps 44, 46; formattransform 172;
json_composite 168, 249; mock_values 69, 95; typed_wire 761, 926, 1211; typed_wire_union 12; kinds 308, 362;
mock_bounds 200; unique_key 17, 49; emitter 478; json_prepare_clone 549, 926, 931; mock_rules 168, 174.

Tests: Go golden rows for the handler module, a table of unions laid out under both profiles, rows for when each arm is
written; a TypeScript feature test run on Node and native with the expected JSON spelled out, including a subclass value,
an own key named `constructor`, an object without a prototype, and a value encoded before its class is registered.
