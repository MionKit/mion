---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-31
---

# `mion convert` refuses two recursive types of one shape

## Size

`medium`: one area, how the converter names a type that holds itself.

## Order

After the breaking release (owner, 2026-12-31).

## Intent

Two files may each have their own tree type. Both must convert.

## Context

Each example was run on `main`, 2026-12-30.

```ts
// a.ts
interface Tree {
  v: string;
  next?: Tree;
}
export interface Forest {
  first: Tree;
}
// b.ts
interface Node {
  v: string;
  next?: Node;
}
export interface Graph {
  first: Node;
}
// mion convert: `cycle through an unnamed type has no conversion spelling`
```

- Both types have a name. It happens when only the types that contain them are exported.
- mion gives the two one type id, since their shape is the same.

## Direction

Find the name in the file being converted, not in the shared type. If a type has no name there, the refusal stays. The
implementer plans the details.

## Docs

Docs: none, because the types should always have converted.

## Done when

- Both files convert to builders and back, to the same type ids.
- A cycle that has no name is still refused.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
