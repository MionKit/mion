---
type: fix
spec: guidelines
size: medium
final-size: medium
status: done
created: 2027-01-01
---

# A user's own type with three certain key names is dropped as binary data

## Size

`medium`: one test in the compiler, breaking for the types it reads wrongly today. Final: `medium`.

## Order

Part of the one breaking release (owner, 2027-01-01), after `built-in-types-known-by-name-only`.

## Intent

The type decides, never a name alone (owner, 2026-12-31).

## Context

Run on `main`, 2027-01-01:

```ts
interface Frame {
  buffer: string;
  byteLength: number;
  byteOffset: number;
}
type T = {n: number; f: Frame};
createJsonEncoderFn<T>()({n: 1, f: frame}); // '{"n":1}': f is gone, the build only warns
createValidateFn<T>()({n: 1, f: 3}); // true
```

mion takes a type with the members `buffer`, `byteLength` and `byteOffset` for a typed array and asks only for their
names. `{f: Frame}` alone is a build error that calls `Frame` not data.

## Direction

Also ask what the members are: `buffer` must be an `ArrayBuffer` or `SharedArrayBuffer`, the other two numbers. The test
still has to catch the real typed arrays, `Buffer` and `DataView`, and the ones a package declares.

## Docs

None.

## Done when

- `Frame` is read by its members in every function, as an interface and a class, through both call shapes.
- Ids and generated code of the real binary types stay byte for byte.
- The release notes name the change.
- The simplify-comments pass ran on every touched source file, as its own commit.

## Plan: assignable, not only named (approved 2027-01-01)

- `IsBinaryViewShape` ([libglobal.go](../../ts-go-runtypes/pkg/cachegen/runtype/typeid/libglobal.go)): after the three
  names match and none is optional, `buffer` must be assignable to the global `ArrayBuffer` or `SharedArrayBuffer` (each
  part of a union), the other two to `number`. `DataOnly` asks the same with `extends ArrayBufferView`.
- `buffer: any` stays binary: TypeScript says it is an `ArrayBufferView`, and `DataOnly` strips it.
- Tests: every real view under an old and a new lib keeps its id, `Frame` and its variants are read by their members in
  both call shapes, `Float16Array`, and the native lane.
- Seeded mocks change for the types read by their members now, and for no other.

## Release notes

Your own type with the keys `buffer`, `byteLength` and `byteOffset` is read by its members. It is binary data only when
`buffer` is an `ArrayBuffer` or `SharedArrayBuffer` and the other two are numbers.
