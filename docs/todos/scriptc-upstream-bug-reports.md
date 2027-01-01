---
type: chore
spec: guidelines
size: medium
status: ready
created: 2026-12-11
---

# scriptc: report twenty-nine compiler bugs upstream

## Size

medium: one entry per bug in the workaround registry, each a repro run and an upstream issue; no code change.

## Why

The registry (`ts-go-runtypes/pkg/target/scriptc_workarounds.json`) has twenty-nine bugs with a number, each with a
repro in `ts-go-runtypes/pkg/target/testdata/scriptc-bugs/NN-<id>.ts`. All were run on scriptc 0.6.1, 2026-12-30:

- **Fixed by 0.6.1, not to report:** 1, 3, 15, 18. Their workarounds go with the update of our scriptc version.
- **The same on 0.6.1:** the other twenty-five. Nothing is filed upstream yet.
- **Four new ones**, with no entry and no repro file yet (below).

## Task

1. Add an entry and a repro for each new bug. If the repro headers still say 0.5.1, change them to 0.6.1.
2. For each bug, build the repro with `node_modules/.bin/scriptc build x.ts -o x`, run `./x`, compare with `node x.ts`.
3. File them in the order below, one issue per bug, with the repro and the entry's `why`. Put the url in the entry's
   `issue`.

Once a scriptc release fixes one, set its `fixed: true`. Its capability then turns off everywhere, and the
registry and contracts tests (`pkg/target/registry_test.go`,
`packages/devtools/test/scriptc-workarounds-contracts.test.ts`) name the sites, pins and guide rows to drop.

## Order of filing

| group                                             | bugs                                                                      |
| ------------------------------------------------- | ------------------------------------------------------------------------- |
| A. wrong result or crash, and the build says nothing | 31, lost default (new), value that points at itself (new), 16, 4, 17, 37, 38 |
| B. a cast throws on a good value                  | 33, 36, 9, 32                                                             |
| C. a type is refused                              | 13, 21, 7, 6 (as a pull request), 2, 10, 5, 35, `URL[]` (new), `Temporal` (new) |
| D. an operation is refused                        | 14, 11, 12, 20, 19, 8                                                     |
| E. slow code for no reason                        | 30                                                                        |

If that is too many issues: A one by one, then one issue each for B, C and D.

- Where: `github.com/vercel-labs/scriptc`. It has no issue template. It asks that text written by an AI follows its
  `technical-writer` skill. Pull requests go to the `canary` branch.
- The owner files them: a session has no access to that repository.

## The four new bugs

**Lost default** (`unknown`, `object`, `unknown[]` and `object[]` members):

```ts
type Options = {list: unknown[]; name: string};
const defaults: Options = {list: [1, 2], name: 'x'};
const options: Partial<Options> = {name: 'y'};
({...defaults, ...options}).list; // Node: [1, 2]. Native: gone
```

**A value that points at itself**, read through `unknown`. A mock with `{values: () => endless}` alone crashes too:

```ts
interface Endless {next: Endless}
type Same = {next: Same};
class EndlessNode {
  next: Endless;
  constructor() { this.next = this; }
}
const endless: Endless = new EndlessNode();
const answers: unknown = {root: () => endless};
typeof (answers as {root: () => Same}).root(); // Node: 'object'. Native: SIGSEGV
```

**A list of `URL`** does not build: `const list: URL[] = [new URL('https://a.b/c')]`.

**`Temporal`** does not build: `Temporal.Instant.from('2020-01-01T00:00:00Z')`.

Seen 2027-01-01, not in the registry yet: a type with two branded string keys does not build natively, at the user's own
call (`SC2009`, "parameter 'value' has type 'Two', which does not compile"). TypeScript accepts it:

```ts
type Two = {[k: string & {a: 1}]: Date; [k: string & {b: 1}]: bigint};
```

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
