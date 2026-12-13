---
type: fix
spec: guidelines
status: ready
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

## Direction

- Check first, change logic last (owner): most of this should already work. Before touching any emitter, build the
  kind × position × family table below from what the compiler does today (diagnostics, generated code, a run of the
  generated function on empty and non-empty data), for every family, not only the JSON clone encoder checked above.
  Send the table to the orchestrator for the owner. Then the fixes are what the table shows: new diagnostic codes
  for clarity, and behaviour tweaks only where a row is wrong. Each logic change is named in the PR.

- A parity test, non-data kind × position (property, optional property, index signature value, union arm, root,
  array / Set item, Map key / value, tuple slot, optional tuple slot, nested in a property), for every family
  (validate, errors, JSON encode / decode / parse, compact, unknown keys): the emitter's skip-or-throw decision
  must follow the rule above, and `DataOnly<T>` must give the same shape (the `dataonly.compile.test.ts` harness
  already compiles `DataOnly`).
- One Go predicate decides "this member's value cannot be serialized" (recursively, through arrays, tuples, Set,
  Map, nested objects), used by every family and by the wire type printer; `DataOnly<T>` mirrors it. The member is
  dropped with the existing `*-property-dropped` diagnostic.
- Skipped members never reach `W_<id>` or `T_<id>`-derived wire code. An always-throw function gets one typed
  signature in every target (for example `(v: never)` / returns `never`), no `any` fallback; drop `nonDataNull`.
- Docs: the DataOnly / non-data section of the run-types guide states the rule and the table above.

Coordinate with the wire-shape model todo (it owns the wire type; this todo owns the skip-or-throw decision).

## Done when

- The parity test passes for all kinds, positions and families; members holding non-data are dropped, only roots throw.
- `DataOnly<T>` gives the same shape as the emitter, apart from the documented gaps above (`private`/`protected` members).
- No target-specific printing of non-data nodes; no `any` signature on an always-throw function.
- Levels: dev-error (never `LevelError`); new codes for the all-skipped object / record / class / union cases, each message
  naming the type, the dropped members or arms and why.
- simplify-docs and simplify-comments passes, each its own commit.

## Shipped (owner-approved plan, 2026-12-13)

The check table showed every serializer and validator family agreeing; the wrong rows were a property or union arm
holding non-data deeper inside (factory threw, or wrote `b: {}`), and roots left with nothing (encoded `{}`).

- `reflection.ValueNonData` (`pkg/reflection/value_nondata.go`): the deep check next to `NonDataOf`. An array, Set,
  Map, tuple slot passes its non-data up; an object, record or class whose every member drops for its value, or a
  union whose every arm does, is `NonDataAllSkipped`. A written `{}`, an empty interface, an all-optional data
  interface, a `never` member and a cycle stay data. `NonDataOf` and `DataOnly<T>` do not change.
- `isStrippedUnionMember`, the shared index-signature skip and the wire type printer read it, so a property, index
  signature value or union arm holding non-data deeper inside is dropped and left out of `W_<id>`.
  `removeUnknownKeys` keeps the leaf check (`KeepsNestedNonData`): unchanged, as approved (Q2).
- New dev-error root codes `*-all-members-skipped-root` (validate, validationErrors, JSON encode mutate/clone,
  decode). The message names the type and each dropped member or arm with why.
- The `*-non-data-property-dropped` notes gained a `{reason}` slot (`holds a symbol`, `has type \`Blob\``) (Q1).
- Q3: `DataOnly<T>` keeps `b: never[]`, `b: {}`, `Record<string, never>` where the functions drop `b`. Documented
  in the JSON guide, pinned in `dataonly.compile.test.ts`, and a named exception of the D4 fuzz oracle.
- Q4 (owner): methods get no special handling. An object or class with only methods (or function-typed
  properties, which reflect as methods) is all-skipped: a root error, a dropped property. A class with data fields
  plus methods keeps its data fields.
- Not in this PR (owner): the 8-level depth limit of `NonDataPositions`.
- Typed output (C4): a dropped member no longer reaches an always-throw child, so the parent's typed function takes
  its `W_<id>` with no `unknown`. The scriptc `null` printing of a non-data root node stays as approved.
