---
type: chore
spec: guidelines
status: ready
created: 2026-12-11
---

# scriptc 0.5.1: report fourteen compiler bugs upstream

## Why

All fourteen forced workarounds in mion's typed output. Each repro below is a standalone file. Build with
`node_modules/.bin/scriptc build x.ts -o x`, run `./x`, compare with `node x.ts`. File each as a scriptc issue with
the repro, then drop the matching mion workaround once a scriptc release fixes it.

## 1. A typed array passed to an untyped function is silently copied

A typed function value read from an `any` holder runs behind a checked wrapper. The wrapper copies typed array
arguments, so the callee's writes never reach the caller's array. `--strict` reports only SC6107 (dynamic tier);
there is no SC6001 (copying conversion) or SC6007 at the call.

```ts
const holder: any = {fn: (list: any) => { list.push(1); }};
const typed = holder as {fn: (list: number[]) => void};
const list: number[] = [];
typed.fn(list);
console.log(list.length); // node: 1, scriptc binary: 0
```

Expected: the binary prints 1, or the build reports the copy (SC6001 at least, an error under `--strict`).

mion workarounds:

- `errorCollectorTags` in `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go`: validation error lookups (`verr`,
  `vest`, `veuk`) pass `pth` / `er` untyped. Guarded by the native `overrides` and `features/validationErrorPaths`
  suites and the typed-validation bench's `nested_order` case.
- Circular JSON encoders keep an `any` root in `json_composite.go`: a copied root breaks the identity cycle guard.
  Guarded by the native `serialization/CircularGuard` suite.

## 2. No lowering for members of a string branded with a tuple parameter

A string intersected with an object whose (optional) property holds a tuple loses its stdlib lowering. Arrays of
objects holding such a string lose `.length` when read through a property chain. mion's generated `T_<id>` types
spell a preset like `TF.Lowercase` as `TF.String<{mockSamples: [...]; ...}>`, so they hit this.

```ts
type L = string & {__p?: ['a']};
function low(v: {h: L}): string { return v.h.toLowerCase(); } // SC2020: 'L.toLowerCase' has no scriptc lowering
function count(v: {m: {h: L}[]}): number { return v.m.length; } // SC2020: '{ h: L; }[].length' has no lowering
console.log(low({h: 'AB' as L}), count({m: []}));
```

The same code compiles when the tuple becomes an object (`{__p?: {s: 1}}`), when the array is a local
(`const m = v.m; m.length`), or when it is a top-level parameter (`function count(m: {h: L}[])`).

mion workarounds:

- `Member.handle` in `packages/run-types/test/features/scriptcStrictFastPath.test.ts` is a
  `TF.String<{transform: {lowercase: true; trim: true}}>`. Restore it to `TF.Lowercase` (array member with a `mockSamples` tuple) once
  scriptc is fixed, so the nested typed test covers this case again.
- Typed format transforms read a branded member as `(v.x as string)` in
  `ts-go-runtypes/pkg/cachegen/typefunctions/formattransform.go`.

## 3. An object literal typed as a recursive JSON union throws at run time

Node runs this fine. The binary builds and then throws.

```ts
type V = string | number | boolean | null | V[] | {[key: string]: V};
type Doc = {[key: string]: V};
function make(): Doc {
  return {p: {at: {anyOf: [{prefixItems: [{x: 0}, {y: 's'}]}]}}};
}
console.log(JSON.stringify(make()));
// binary: Uncaught TypeError: a '{ [key: string]: (...)[] | boolean | number | null | ... | string }' value is not
// representable in the target union (a value narrowed or asserted past it still held it)
```

The same literal returned from a function typed `any`, then assigned to `Doc`, works. So does the same shape with
other key names (`{p: {a: {b: [{c: [{x: 0}, {y: 's'}]}]}}}`).

mion workaround:

- The `jsc` row in `tsmark.go` is loose: the schema body returns `any` and the factory casts it to
  `() => JsonSchemaDoc`. Guarded by the native `features/jsonSchemaUnionWire` suite.

## 4. A typed `JSON.parse` or cast never checks a spread tuple

`JSON.parse(s) as W` checks every other slot's shape and throws a `TypeError` on a mismatch. A tuple with a rest
member is accepted as is: an object, or items of the wrong kind. Code that reads it later fails far from the cause
(`expected Date at $, got number` in mion's clone decoder).

```ts
type W = {rest: [string, ...number[]]};
const w = JSON.parse('{"rest":{"length":3}}') as W; // binary: no TypeError
console.log(Array.isArray(w.rest as unknown)); // binary: false
const v = JSON.parse('{"rest":["a","b"]}') as W; // binary: no TypeError
console.log(typeof (v.rest[1] as unknown)); // binary: string, in a slot typed number
```

Expected: a `TypeError` like every other slot (`expected array at $.rest, got object`).

mion workaround:

- `reachesSpreadTuple` in `json_composite.go` and `typed_delegate.go`: without fixed tuples, a wire that reaches a
  spread tuple is read untyped (no `as W_<id>`). Guarded by `TestRenderSpreadTuple_SkipsTypedWire` and the native
  `features/jsonDecodeArrayGuard` suite (`rest` case).

## 5. A mapped type over a generic parameter does not compile inside the generic body

`scriptc build --strict --tier static-only x.ts` fails. Node runs it fine, and so does a plain `scriptc build` (it
only warns `SC6104`). Instantiated with `<Point>`, `Shape<T>` is the record `{x: number}`, which compiles anywhere else.

```ts
type Shape<T> = {[K in keyof T]: T[K]};
type Handler<T> = {serialize?: (instance: T) => Shape<T>; deserialize?: (data: Shape<T>) => T};
const store = new Map<unknown, unknown>();
function register<T>(cls: new () => T, handler?: Handler<T>): void;
function register<T>(cls: new () => T, handler: {deserialize: (data: Shape<T>) => T}): void;
function register<T>(cls: new () => T, handler?: Handler<T>): void {
  store.set(cls, handler?.deserialize as ((data: Shape<T>) => T) | undefined);
}
class Point {
  x = 0;
}
register(Point, {deserialize: (data) => Object.assign(new Point(), {x: data.x})});
console.log(store.size);
// error SC2009: values of type '((data: Shape<T>) => T) | undefined' cannot be compiled: ... its parameter 'data'
// has type 'Shape<T>', which does not compile (instantiating 'register' with <Point>)
```

mion workaround:

- `registerClassSerializer` in `packages/run-types/src/runtypes/classSerializerRegistry.ts` has an untyped
  implementation body. Under `--target scriptc` the build rewrites each call to a typed generated register function,
  so that body never runs in a native binary.

## 6. An array, `Set` or `Map` intersected with a brand does not compile

A collection intersected with an object of optional symbol-keyed members fails SC2008, and every function taking it
fails SC2009. `// scriptc-allow SC2009` does not help. A branded `string` compiles, and so does a brand on the element.

```ts
declare const brand: unique symbol;
type Unique = number[] & {readonly [brand]?: {uniqueItems: true}};
// scriptc-allow SC2009
function count(list: Unique): number { return list.length; } // SC2008: this intersection resolves to no runtime shape
console.log(count([1, 2]));
```

mion workaround:

- `#collection-brand` in `packages/run-types/package.json`: its `scriptc` condition gives `TF.FormattedArray`,
  `TF.FormattedSet` and `TF.FormattedMap` no brand, so only scriptc sees the bare collection. Guarded by
  `TestBuild_UniqueItemsCompileStatically_*` in `ts-go-runtypes/pkg/scriptcbuild/build_test.go` and the
  brand assertions in `packages/run-types/test/types/structural.test.ts`.
- The scriptc guide's "Waiting on scriptc Fixes" table has a `TF.Formatted*` row for it; drop it with the workaround.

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

## 7. A recursive union with a `Set` or `Map` arm does not compile

```ts
type V = string | number | Set<V> | Map<string, V> | V[];
function size(v: V): number { return Array.isArray(v) ? v.length : 0; } // SC2009
console.log(size([1, 'a']));
```

The same union without the `Set` and `Map` arms compiles.

## 8. A `Date` method called on an array element has no lowering

```ts
function first(v: Date[]): number { return v[0].getTime(); } // SC2020: 'Date' ... has no scriptc lowering yet
console.log(first([new Date(1)]));
```

`v[0]!.getTime()`, `(v[0] as Date).getTime()` and a typed local or parameter all compile.

mion workaround:

- `depValExpr` in `ts-go-runtypes/pkg/cachegen/typefunctions/emitter.go` adds the `!` to the `Date` checks of
  `{typedInput: true}` validators. Guarded by `TestTypedInput_DateInArrayAssertsTheElement`.

## 9. A typed `Set` of a recursive union, passed from untyped code, throws

```ts
type Item = string | number | {readonly [key: string]: Item};
function count(items: ReadonlySet<Item>): number { return items.size; }
const holder: any = {count};
console.log(holder.count(new Set([1, 'a'])));
// binary: Uncaught TypeError: expected set<union:...> at $[0], got Set   (node: 2)
```

`ReadonlySet<string | number>` works. An array of objects holding such a `Set` throws the same way.

mion workaround:

- The `uniqueItems` and canonical JSON pure functions in `packages/run-types/src/runtypes/pure-fns-utils.ts`
  take `unknown`: pure functions are always called from untyped code. Under `target: 'scriptc'` the generated
  `uniqueItems` check is typed per item type instead, so it only reaches them for untyped items.

## 10. A record keyed by a template literal does not compile under `--strict`

Plain `scriptc build` accepts it; `--strict --tier static-only` refuses the type outright (SC2006), so even a
function that only reads it cannot be typed.

```ts
const r: Record<`id_${string}`, number> = {};
r['id_a'] = 1;
console.log(Object.keys(r).length);
// --strict: error SC2006: values of type 'Record<`id_${string}`, number>' cannot be compiled:
// this index signature is outside the supported shape
```

mion workaround:

- `Walker.useLooseInner` (`hasTemplateKeyedIndexSig`) keeps every JSON and unknown-keys function that reaches such
  a record untyped, so it runs on the dynamic tier instead of failing the build.

## 11. A keyed write into an object with declared fields and an index signature does not compile

Any build, strict or not, refuses the write when a declared field's type differs from the index signature's value.

```ts
type Row = {a: string; [key: string]: number | string};
const src: Row = {a: 'x', b: 2};
const out: Row = {a: src.a};
for (const k in src) {
  if (k === 'a') continue;
  out[k] = src[k]!;
}
console.log(Object.keys(out).length); // node: 2
// error SC1090: dynamic keyed writes to '{ a: string; [key: string]: number | string }' (a declared field's
// type cannot take the index signature's value at runtime) is not supported yet
```

mion workaround:

- `Walker.useLooseInner` (`hasMixedIndexSigObject`) keeps every JSON and unknown-keys function that reaches such
  an object untyped, so it runs on the dynamic tier instead of failing the build.

## 12. A data type an optional function member flowed into cannot be stringified

Once a value whose type has an optional function member flows into a function-free data type, the data type's
layout gains a function slot. Any `JSON.stringify` of that data type, or of one holding it, then fails the build,
even a fresh literal.

```ts
interface Data {id: string; note?: string}
interface WithFn extends Data {make?: () => unknown}
const list: Data[] = [{id: 'x', make: () => 1} as WithFn];
const plain: Data = {id: list[0]!.id};
console.log(JSON.stringify(plain)); // node: {"id":"x"}
// error SC3001: the LLVM backend does not support this construct yet (jsonStringify:func): JSON.stringify
// reaching a value of type func()=>dyn
```

Expected: the build passes and prints `{"id":"x"}`. `(JSON.stringify as (x: unknown) => string)(plain)` builds.

The same error comes from an inline annotation (`const w: {id: string; make?: () => unknown}` passed as `Data`),
an optional method, a `Partial<>` field, a function argument, a `push`, an assignment, a double cast through
`unknown`, a generic function returning its `T extends Data` argument as `Data`, and a flow in two steps
(`WithFn` into an anonymous `{id: string; note?: string}[]`, that array's element into `Data`). A required function member,
a class field, a spread copy, or a flow through `unknown` and a type guard builds fine.

mion workaround:

- `jsonCompositeBody` in `ts-go-runtypes/pkg/cachegen/typefunctions/json_composite.go`: a typed JSON encoder calls
  `JSON.stringify` through a TS-only `(x: unknown) => string` cast, which costs about 40% of encode speed.
- `ts-go-runtypes/pkg/compiler/resolver/scriptc_stringify.go` limits the cast to encoded types such a flow reaches,
  so plain data types keep full speed. Guarded by `TestScriptcStringifyCast` and the native
  `features/compiledFnDataWire` suite, which encodes `CompiledFnData` built from `CompiledTypeFn` entries.
- Once scriptc fixes this, delete `scriptc_stringify.go`, the `PlainStringifyIDs` render option and the cast.

## 13. A tuple with an optional element cannot hold a value

```ts
type T = [string, number?];
const t: T = ['a'];
console.log(t.length); // node: 1
// --strict --tier static-only: error SC2001: values of type 'T' cannot be compiled yet
// error SC2004: uses of 't' inherit the blocker on its declaration
```

Expected: the build passes and prints `1`. Without `--strict` it builds with warning SC6104 and holds `t` as a
checked dynamic value.

mion workaround:

- `ts-go-runtypes/pkg/cachegen/typefunctions/typed_wire.go`: a decoded tuple with an optional or rest element is
  never cast to its `T_<id>`; it stays untyped. Guarded by `TestTypedWire_OptionalRestTupleDecodesUntyped`.
- Once scriptc fixes this, cast the decoded tuple to `T_<id>` like any other tuple.

## 14. A typed `Set` or `Map` cannot be passed where `ReadonlySet<unknown>` is expected

```ts
function count(s: ReadonlySet<unknown>): number { return s.size; }
console.log(count(new Set<number>([1, 2]))); // node: 2
// error SC1090: 'Set<number>' values where 'Set<unknown>' is expected is not supported yet
```

Same for a `Map` passed where `ReadonlyMap<unknown, unknown>` is expected. An array works: `number[]` into
`unknown[]` passes a live view of the same array. A `Set<unknown>` slot has another memory layout than `Set<number>`,
so scriptc could only pass a copy, which differs from Node once the callee keeps the set or the caller changes it.
The fix is a live view of a typed `Set` / `Map` in a dynamic slot, as arrays have.

Workaround: cross through `unknown`, which builds and runs: `count(set as unknown as ReadonlySet<unknown>)`.

mion workaround:

- `ts-go-runtypes/pkg/cachegen/typefunctions/unique_key.go`: under `--target scriptc` the shared helper takes an
  `unknown` copy of a typed `Set` or `Map`. The Node-target native lane keeps the no-compile pins of
  `features/uniqueItemsDeepCollections` and `features/uniqueItemsFallback` in `scripts/core/scriptc-suites.mjs`.
- Once scriptc fixes this, drop those pins and the `Set` / `Map` `uniqueItems` row of the scriptc guide's
  "Waiting on scriptc Fixes" table.

