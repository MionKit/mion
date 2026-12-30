---
type: chore
spec: guidelines
size: medium
status: ready
created: 2026-12-11
---

# scriptc 0.5.1: report thirty compiler bugs upstream

## Size

medium: one entry per bug in the workaround registry, each a repro run and an upstream issue; no code change.

## Why

Thirty scriptc bugs, each an entry with a `bug` number in `ts-go-runtypes/pkg/target/scriptc_workarounds.json`, with a
standalone repro in `ts-go-runtypes/pkg/target/testdata/scriptc-bugs/NN-<id>.ts`. Twenty-seven force workarounds in
mion; bug 19 has none, mion's emitted code never hits it, and bug 32 has none: no valid value has a `never` slot. Bug
34 (a promise that rejects with an `Error` only) goes with its entry and repro once mocks hold only data (planned on
its own, owner 2026-12-30): skip it, twenty-nine are left then. Bug 21 has none yet: a `--strict` build of a type
holding itself through an array fails. None is filed upstream yet.

## Task

For each bug entry:

1. Build the repro with `node_modules/.bin/scriptc build x.ts -o x`, run `./x`, compare with `node x.ts`.
2. File a scriptc issue with the repro and the entry's `why`. Put the issue url in the entry's `issue`.

Once a scriptc release fixes one, set its `fixed: true`. Its capability then turns off everywhere, and the
registry and contracts tests (`pkg/target/registry_test.go`,
`packages/devtools/test/scriptc-workarounds-contracts.test.ts`) name the sites, pins and guide rows to drop.

## Bug 15: also with no value of the union

Seen in the `features/getRunType` + `features/jsonSchemaClosedness` pair, which share a binary. A
`createJsonSchemaFn<{a: number} | Record<string, string>>()` call in the second crashed the binary at start-up,
before any test, in `scr_dyn_typed_ref_materialize`. Either suite alone passed. The repro shows this smaller trigger.
Once fixed, `jsonSchemaClosedness.test.ts` can take the bare index signature back.

## Bug 33: a Map or Set that holds its own record

The mock of such a type works on Node and throws in a native program. No mion code is needed to see it:

```ts
interface Tree { kids: Map<string, Tree> }
type SameTree = {kids: Map<string, SameTree>};
const loose: unknown = {kids: new Map<string, SameTree>()} as SameTree;
console.log((loose as Tree).kids.size); // Node: 0. Native: throws `expected map<string,record:…> at $.kids, got Map`
```

Both types say the same, but the checked cast wants a map of the second type's own record. Once fixed, `mockRecursion.test.ts` can
expect the same on both.

## Bug 6: upstream fix ready

Fix, not yet upstream: `mapBrandedCollectionIntersection` in scriptc's
`packages/compiler/src/frontend/type-mapper.ts`. An intersection whose other members are all keyed by a `declare`d
unique symbol lowers to the collection itself. Branch `fix/branded-collection-intersection` of `mionkit/scriptc`,
draft MionKit/scriptc#1 (base 0.5.0), with a corpus program and a strict-build test. Upstream pull request text:

> **Compile collections intersected with ambient unique-symbol brands**
>
> An array, tuple, `Set` or `Map` intersected with an object whose members are all keyed by a `declare`d unique
> symbol now compiles as the collection itself. Before, this type had no lowering: each slot became a
> checked-dynamic value (SC6104), and `--strict` refused it (SC2008, SC2009 in generic code). A `declare`d unique
> symbol has no runtime value, so no program can read or write a member keyed by it, and its value type may be any
> type. A string key, a key from a real `Symbol()`, accessors, signatures and class identities keep the refusal.
> Tests: `tests/corpus/branded-collections.ts` (array, readonly array, tuple, `Set`, `Map`, compared with Node) and
> `tests/harness/branded-collections.test.ts` (strict build reports nothing; the refused keys still give SC6104).
