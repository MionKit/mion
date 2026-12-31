---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-15
---

# Union member index must not depend on the target for registered classes

## Size

complex: one concern, but it adds a generated export and a generated-name kind, and touches the generator, the module
writer and the TypeScript tests. Filed as `small`.

Final: complex, about 30 files. A second generated piece came with it: the class's keys copied as plain data.

## Why

The wire never depends on the target. `atomicEncodeDispatch` in
`ts-go-runtypes/pkg/cachegen/typefunctions/union_flat_layout.go` skipped the exact-class arms under scriptc, so a
structural guard could claim a class instance first.

Example: `class Tick { constructor(public n: string) {} }`, registered on both sides, in
`Tick | Record<string, string>`, value `new Tick('x')`:

- node writes `[idxTick, …]`;
- scriptc wrote `[idxRecord, {"n":"x"}]`, so a node decoder rebuilt a plain object, not a `Tick`.

## Direction

Native makes Node's exact-class check, in the same order. Node's JSON does not change.

## Done when

- A test builds `Tick | Record<string, string>` (and a class beside an object literal of the same shape) on node
  and on scriptc and asserts the same wire and the same decoded class.
- No other place where the target profile changes member order. List the profile reads checked.
- Strict scriptc pins do not go up, or any rise is measured and has a comment naming its cause.

## Facts checked on 2026-12-30

- `Tick | Record<string, string>` with `new Tick('x')`: Node writes `[0,{"n":"x"}]` and reads back a `Tick`. Native wrote
  `[1,{"n":"x"}]` and read back a plain object. Same on scriptc 0.6.1.
- `{n: string} | Tick` with the plain value `{n: 'x'}`: Node encodes it, native threw `Value is not an instance of 'Tick'`.
  Part of this todo.
- Owner rule: the same type gives the same result everywhere, Node and native, client and server. The JSON of the Node
  build is the right one and must not change.

## Built: exact class check on native (plan approved 2026-12-31)

More cases of the same cause, all in this PR:

| Type                                        | Value           | Node                  | Native before                               |
| ------------------------------------------- | --------------- | --------------------- | ------------------------------------------- |
| `Tick \| Tock` (same shape, registered)     | `new Tock('x')` | `[1,{"n":"x"}]`       | throws `Value is not an instance of 'Tick'` |
| `{a: Tick} \| {a: {n: string; m?: string}}` | `{a: {n: 'x'}}` | `{"a":[0,{"n":"x"}]}` | throws `expected Tick at $, got object`     |
| `{f: string; g?: string} \| Free`           | `{f: 'x'}`      | `[0,{"f":"x"}]`       | throws `not representable in the target union` |
| `Gap \| Tick`, `Gap` has `m: string \| undefined` | `new Tick('x')` | `[1,{"n":"x"}]` | throws `Value is not an instance of 'Gap'` |

`Free` is not registered: unregistered classes did not all agree either.

1. `class_handler.go`: the handler module `h/<id>` remembers the class passed to register and exports the exact check
   `__rtcsIs_<id>(v: unknown): boolean`, the same test Node does. It answers `boolean`, not `v is T_<id>`: a false
   answer would type a subclass instance as not being the class. It is an export of its own because a method on
   `__rtcs_<id>` costs strict findings in every program with that class. The class is not imported as a value: that
   changes module load order.
2. `constants.go`, `codenode/typename.go`, `class_serializer.go`, `entrymodules.go`, `typemodules.go`, `module.go`: the
   new name and its import.
3. `union_flat_layout.go`, `atomicEncodeDispatch`: on native a registered class's exact arm goes first, as on Node, but
   only when an earlier arm could take the instance. Other unions keep their output. Not in the bundled routes' client:
   it is plain JS and imports no handler module.
4. `json_prepare_clone.go`, `dataReadCode`: when another member's plain value could reach the class arm, the arm copies
   the declared keys as plain data. Merged-property candidates too, keyed and compact, unless a discriminant picks them.
   For user classes only, not `Date` and the like, and not for a class with its own `serialize`. Registry entry
   `plain-value-read-as-class`.
5. A class key that may be `undefined` counts as one that may be missing, as the validators do.

Decisions:

- `Money | {cents: number}` where `Money` has its own `serialize`, with a plain value: native keeps its throw, since the
  typed handler takes a real `Money` only. Documented.
- A registered class nested in a plain value, a list or a tuple, and `createRemoveUnknownKeysFn` on such a union: not
  here, own todo.
- No strict pin goes up. A user's affected union gets about 9 to 12 more strict findings: those unions gave wrong data.

Profile reads checked, all the non-test ones: `apigen.go`, `class_serializer.go`, `emitter.go`, `formattransform.go`,
`json_composite.go`, `json_prepare_clone.go`, `kinds.go`, `mock_bounds.go`, `mock_rules.go`, `mock_values.go`,
`remove_unknown_keys.go`, `typed_delegate.go`, `typed_wire.go`, `typed_wire_union.go`, `union_flat_layout.go`,
`unique_key.go`, `unknownkeys_shared.go`, `walker.go`. Only the read in `atomicEncodeDispatch` changed which member is
picked. The new one in `takesPlainValues` changes how a member is read.

Tests: Go golden rows for the handler module, a table of unions laid out under both profiles, rows for when each arm is
written; a TypeScript feature test run on Node and native with the expected JSON spelled out, including a subclass value,
an own key named `constructor`, an object without a prototype, and a value encoded before its class is registered.
