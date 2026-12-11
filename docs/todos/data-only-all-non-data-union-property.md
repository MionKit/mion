---
type: fix
spec: guidelines
status: ready
created: 2026-12-11
---

# A property whose union has no data arm is dropped, as `DataOnly<T>` drops it

## Intent

`DataOnly<{x: ArrayBufferLike; y: number}>` is `{y: number}`: every arm of `ArrayBuffer | SharedArrayBuffer` is
stripped, the union projects to `never`, and a property that projects to `never` is dropped. The Go side
disagrees. `reflection.NonDataOf` (`ts-go-runtypes/pkg/reflection/nondata.go`) calls the union `Data`, so the
property stays; the value-type printer then drops every arm and prints `x: never`.

Result under `--target scriptc`: the decoder for that object does not compile.

```
.mion/types/Ky89_<id>.ts - error SC0001: Type 'any' is not assignable to type 'never'.
  ... let p0 = v.x; p0 = Ky89_<id>.fn(p0); const r0: T_<id> = {x: p0, y: v.y}; ...
```

The js target builds, but the functions for `x` call a union decoder that can only throw.

## Direction

The implementer plans the details. Make `NonDataOf` (or the member filter every family shares) treat a union
whose every arm is non-data as non-data, so the property is dropped in every family, the printers included, the
same way a `symbol` property is. Check which `-non-data-property-dropped` / `-union-member-dropped`
diagnostic each family then reports, and that a union with at least one data arm keeps its current behavior.

## Docs

None, because the documented `DataOnly<T>` contract already says this property is dropped; the change makes
the generated functions match it.

## Done when

- `{x: ArrayBufferLike; y: number}` validates, encodes, decodes and parses as `{y: number}` on both
  `getRunTypeId` call shapes, and its scriptc decoder compiles under the strict build.
- The simplify-comments pass ran on every touched source file, committed on its own.
