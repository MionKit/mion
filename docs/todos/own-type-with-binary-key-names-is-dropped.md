---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# A user's own type with three certain key names is dropped as binary data

## Size

`medium`: one test in the compiler, breaking for the types it reads wrongly today.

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
