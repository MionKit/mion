---
type: fix
spec: guidelines
size: small
status: done
created: 2026-12-15
final-size: medium
---

# scriptc: rebuild class instances with typed property writes

## Intent

Decoding a registered class without its own `deserialize` handler rebuilds the instance through the shared helper
`deserializeClass` (`packages/run-types/src/runtypes/classSerializerRegistry.ts`, around line 249): it casts the
instance to `Record<string, unknown>` and writes each declared key by name (`target[key] = value`).

Under scriptc 0.5.1 one computed-key write on an untyped object makes every class method call in the program run on
the dynamic tier, not only this function (scriptc bug 30, filed by the strict test work with a repro). That is why,
for example, every `MockRandom` method is dynamic. One line of library code slows every class in every program that
decodes a class.

Fix it with typed writes, generated per class: the emitted decode body builds the instance itself
(`const r = new Cls(); r.a = data.a; ...`) with each property written by its declared name, so no computed-key write
exists. `deserializeClass` keeps the registered `deserialize` path and the constructor error. A global fix: the
strict test work rebases on it (owner, 2026-12-15).

## Direction

- Measure first: a strict scriptc build of a suite with a class (and one with `MockRandom`) on main, counting dynamic
  functions; check that removing the computed-key write alone removes the program-wide effect.
- Emit the typed rebuild through the existing class emitters (one place, the same for every family that decodes a
  class: clone decode, compact decode, restore, mutate). Same behaviour: the rebuild is driven by the type, never by
  the keys on the wire, an undeclared key (an own `__proto__` included) never touches the instance, and the
  data-class-constructor-failed error stays.
- Remove the `scriptc-allow` marks in `deserializeClass` that the change makes unneeded; record bug 30 in
  `ts-go-runtypes/pkg/target/scriptc_workarounds.json` as the reason for the typed rebuild.
- Same JS behaviour and wire on Node.

## Done when

- No computed-key write on an instance in the class rebuild path, and no write-form trigger of the program-wide effect
  left in the runtime (class rebuild, entry relations, mock walkers); no strict scriptc pin rises.
- The kept strict build of `features/scriptcStrictClassSerializer` plus one `MockRandom` call drops from 262 to
  261 dynamic functions (before/after in the PR). `MockRandom` stays dynamic there: the untyped entry walker and
  the native test runner still cause it, see the follow-up todo.
- Tests: Go emit test for the typed rebuild per family; class round-trip tests on Node and scriptc pass, including
  the undeclared-key and constructor-failure cases.

## Plan: typed rebuild in the emitted decode (approved 2026-12-15)

- Dynamic functions on main (`scriptc coverage --explain-dynamic`): a probe with `MockRandom`, a class with a method
  and `deserializeClass` has 71. Without just the computed write: 41 (every `MockRandom` method static). Without the
  key loop: 14. `features/scriptcStrictClassSerializer` stays at 210 (its classes have no methods).
- One emitter, `classRebuild` in `class_serializer.go`, used by the restore wrapper (mutate, clone, compact, typed wire)
  and the parse wrapper: `if (cs.deserialize) v = cs.deserialize(v); else {const i = utl.newClassInstance(cs);
  if (v.a !== undefined) i.a = v.a; v = i}`. Same declared writable keys as the scriptc typed handler.
- `deserializeClass` becomes `newClassInstance` (bare `new cls()`, constructor error kept), no key loop.
- Bug 30 entry + repro taken from the strict test work.
- Tests: Go emit test per family; Node round trips per family (undeclared key, own `__proto__`, constructor failure)
  and one row per registry case (none, serialize only, deserialize only, both, neither).

## What shipped

- `classRebuild` in `class_serializer.go` emits the typed rebuild for every decode family (restore mutate, clone,
  compact, typed wire, parse); the structural decode runs only without a custom `serialize`, the rebuild once.
- `newClassInstance` replaces `deserializeClass`; the typed instance is declared `any` in typed output.
- The scriptc typed handler (`h/<id>`) now throws the data-class-constructor-failed error too; the original error is its `cause`, not part of the message.
- The class rebuild's write was not the only trigger: probes showed a computed write, `Object.assign`, `Reflect.set` or
  `Object.defineProperty` into any object not built as a `{}` literal in the same function has the program-wide
  effect. Fixed in the same PR: `wireBundleRelations` and `runTypeEntryFromRecord` write each field by name, the mock
  walkers fill only literals they build, and `injectInvalid` copies the containers on the corrupted path instead of
  writing into the mock (input left as is, off-path subtrees shared, same random draws, so seeded mocks are unchanged).
- `MockOptions.parentObj` is gone (public type change): it handed the walker an outside record to write into.
- Found on the way, scriptc bug 31 (`const-tuple-index-order`): an `as const` list of 11+ items read by a variable
  index returns the wrong item. Main stayed right, as its computed write read the same wrong key on both sides; the
  named-write `switch` needs the real key, so `RUN_TYPE_REL_KEYS` is now a typed array. New strict suite
  `features/bundleRelations` checks the fields.
- With the class rebuild's marks gone, scriptc reports its shared untyped-object helpers at the `tupleToRecord` write
  (a local literal, not a trigger), so that line keeps a `scriptc-allow SC6107` mark and no pin rises.
- Even with every write trigger gone, `MockRandom` stays dynamic in a program that calls a factory: a bisect points
  at the untyped entry walker (`initFromTuple`) and the native test runner. Those went to their own todo.
- Tests: `class_rebuild_test.go`, `classRebuild.test.ts` (Node only: scriptc copies the instance into the data-only
  return), new strict suite `features/scriptcStrictClassRebuild` (undeclared keys, constructor failure).

## Size

medium: a second emitter site (the scriptc handler), the other write triggers, scriptc bug 31 and two new strict
suites on top of the planned small change.
