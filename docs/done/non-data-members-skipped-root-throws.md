---
type: fix
spec: guidelines
status: done
created: 2026-12-12
---

# Non-data types: skip every member that cannot be serialized, runtime error only at the root

## Intent

One rule for every value that cannot be serialized (binary buffers and views, symbols, `RegExp`, functions,
promises), owner decision:

- Any member that can be skipped is skipped when its value cannot be serialized: a property, an index signature
  value, a union arm. "Cannot be serialized" includes a value that only contains non-data in a position that cannot
  be skipped: `{b: SharedArrayBuffer[]}`, `{b: [number, SharedArrayBuffer]}`, `{b: Map<string, () => void>}` all drop
  `b`. Skipped members are left out of the wire type
  `W_<id>` entirely, never written as `null` or anything else.
- An object, record or class whose every member was skipped this way is itself non-data (a type the user wrote with
  no members, `{}`, is not): as a member it is skipped too, at the root it is a root error. So
  `{b: {c: Set<SharedArrayBuffer>}}` and `Record<string, SharedArrayBuffer>` at the root are runtime errors, and
  `{a: number; b: {c: Set<SharedArrayBuffer>}}` drops `b`.
- The same for a union whose every arm was skipped (`SharedArrayBuffer | (() => void)`, `RegExp | {c: Set<symbol>}`):
  it is non-data, skipped as a member, a runtime error at the root. A union left with one arm is that arm.
- Each "everything was skipped" case gets its own diagnostic code (dev-error level, per family like the existing
  `*-non-data-root` codes), separate from the plain non-data root. Its message explains the issue clearly: which type
  (the user's name for it, never an internal one like `NonSerializableClass`), that every member / arm was dropped
  because none can be serialized, and which members / arms and why (for example "`b`: `SharedArrayBuffer[]`, binary
  buffers are not data"), and where it sits (root, or the property it makes skippable). Register the codes with
  `add-diagnostic`.
- Only when nothing is left to skip, the root itself (`SharedArrayBuffer`, `SharedArrayBuffer[]`, `Set<…>`,
  `[number, SharedArrayBuffer]`), the compiler reports it at the dev-error level (runtime-error until the dev-error todo lands; the build
  reports it, the dev keeps working), and the generated function explicitly throws.

Never `LevelError`: the dev keeps working. These are dev-errors (owner definition, in
`ts-go-runtypes/pkg/diagnostics/AGENTS.md`: the fix is a change to the code the user wrote). `DataOnly<T>` must give the same result: today it
keeps `b: never[]` / `Set<never>` / a `never` tuple slot for such properties, so it changes too.

## Why (evidence)

Checked with a scriptc compile of `createJsonEncoderFn<...>()` (same diagnostics on the js target):

- Property `{a: number; b?: SharedArrayBuffer}`: `b` dropped (info). Union arm `number | SharedArrayBuffer`: arm dropped
  (info). Matches `DataOnly`.
- Root `SharedArrayBuffer`, `SharedArrayBuffer[]`, `Set<…>`, `Map<string, …>`, `[number, SharedArrayBuffer]`,
  `[number, SharedArrayBuffer?]`: `*-non-data-root` at runtime-error level. Correct.
- Wrong today, worse than it looks: `{a: number; b: SharedArrayBuffer[]}` and `Record<string, SharedArrayBuffer>`
  neither skip nor fail. The outer encoder is emitted normally and maps `b` / every record value through the
  `SharedArrayBuffer` sub-function, which is an always-throw module; its `json-prepare-clone-non-data-root` diagnostic
  is about that sub-module (it names `NonSerializableClass`, not the user's type). So the call works when `b` is
  empty or the record has no keys and throws otherwise: data-dependent. `DataOnly` keeps `b: never[]` / `Set<never>`,
  so both change (ask the owner before touching `DataOnly`: it was reviewed carefully; change it only for a proper
  bug). `isNonWireMember` (`json_wire_type.go`) only drops a function-valued or symbol-keyed index
  signature.
- The always-throw functions are typed differently per target: under scriptc `CloneWireTypeGen.nonData` prints the
  non-data node as `null` (`nonDataNull: opts.Scriptc`); in the typed TS output of other targets the wire does not
  print and the function falls back to `v: any` (seen as `Set<SharedArrayBuffer>` in the typed-emit soak).

- `DataOnly` keeps platform classes it does not name (`Error`, `Blob`, `File`, ...: "unlisted classes keep their data
  shape", `dataOnly.ts`), while the emitter treats them as `SubKindNonSerializable` (skipped or a root error). This
  is by design, owner decision: listing every platform class in `DataOnly` would grow without end and make type
  checking expensive. Do NOT change `DataOnly` for it. Rule: anything `DataOnly` does not explicitly name as data is
  non-data for the emitter; the `onlyDataTypes` flag reports it. Only change `DataOnly` for a proper bug, with the
  owner's OK.
- What the encoders emit today is the reviewed, intended wire and wins over `DataOnly` (owner, 2026-12-13).
  `DataOnly` is a type-level approximation that can't match every runtime behaviour. Example: `private` and
  `protected` class members are written (as `JSON.stringify` does) and are data on the wire, but `DataOnly` omits
  them (`keyof` skips non-public members). `#private` fields are not written. Do not drop `private`/`protected`
  members, and do not count a gap like this as a mismatch the parity test must close.

## Done when (as shipped)

- A property, index signature value or union arm whose value holds no data, at any depth, is dropped with the
  family's drop note; only roots throw. `{}`, an empty interface and an all-optional data interface stay data.
- An object, record, class or union with nothing left is dropped as a member and throws at the root with its own
  dev-error code. `DataOnly<T>` is unchanged; its gaps are documented and are named exceptions of the D4 fuzz oracle.
- Remainder (parity matrix test, a `never` signature for always-throw functions): split into
  `docs/todos/non-data-parity-matrix-and-never-signature.md`. The `NonDataPositions` depth is
  `docs/todos/data-only-depth-limit-dev-error.md`.

## Shipped (owner-approved plan, 2026-12-13)

The check table showed every serializer and validator family agreeing; the wrong rows were a property or union arm
holding non-data deeper inside (factory threw, or wrote `b: {}`), and roots left with nothing (encoded `{}`).

- `reflection.ValueNonData` (`pkg/reflection/value_nondata.go`): the deep check built on `NonDataOf` leaves. An
  array, Set, Map, tuple slot passes its non-data up; an object, record or class whose every member drops for its
  value, or a union whose every arm does, is `NonDataAllSkipped`. A `never` member and a cycle stay data. Verdicts
  are cached per walk. `NonDataOf` and `DataOnly<T>` do not change.
- `isStrippedUnionMember`, the shared index-signature skip and the wire type printer read it, so such a member is
  dropped and left out of `W_<id>` and `T_<id>`.
- Mutate encoder: every dropped value `JSON.stringify` would still write (a Promise, a RegExp, an array, a Set, an
  all-skipped object) is `delete`d from the live object, also in an index signature. A member dropped for its name
  (symbol key, `__proto__`) is never deleted.
- `removeUnknownKeys` keeps the leaf check for what it copies (Q2): a value holding non-data inside is still shared.
  One logic change: since `T_<id>` leaves such a member out, the JS output drops the `T_` annotation, and under scriptc
  (data-only values) the copy leaves the member out.
- New dev-error root codes `*-all-members-skipped-root` (validate, validationErrors, JSON encode mutate / clone,
  decode). The message names the type and each dropped member or arm with why.
- The `*-non-data-property-dropped` notes gained a `{reason}` slot (`holds a symbol`, `has type \`Blob\``) (Q1).
- Q3: `DataOnly<T>` keeps `b: never[]`, `b: {}`, `Record<string, never>` where the functions drop `b`. Documented
  in the JSON guide, pinned in `dataonly.compile.test.ts`, and a named exception of the D4 fuzz oracle.
- Q4 (owner): methods get no special handling. An object or class with only methods (or function-typed
  properties, which reflect as methods) is all-skipped: a root error, a dropped property. A class with data fields
  plus methods keeps its data fields. A library class outside the tsconfig `types` (`EventEmitter` with
  `types: []`) is read member by member, so it follows the same rule.
- A reached always-throw entry now reports its own notes too, as when the same type is inlined, so both inline
  modes report the same codes.
- Typed output (C4): a dropped member no longer reaches an always-throw child, so the parent's typed function takes
  its `W_<id>` with no `unknown`. A non-data node still prints as `null` on every target.
- Disk cache format 29.
