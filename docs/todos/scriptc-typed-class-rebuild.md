---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-15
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

- No computed-key write on an instance in the class rebuild path; the strict build's dynamic count drops by the
  program-wide effect (before/after in the PR), and no strict scriptc pin rises.
- Tests: Go emit test for the typed rebuild per family; class round-trip tests on Node and scriptc pass, including
  the undeclared-key and constructor-failure cases.
