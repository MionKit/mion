---
type: feature
spec: guidelines
status: ready
created: 2026-12-14
---

# registerClassSerializer: an explicit, required wire type

## Why

The wire type of a class with its own serializer is whatever `serialize` returns, read by the compiler at the
registration site. When that return is `any` / `unknown` or can't be read, the wire type is `any` (a warning under
scriptc), and a registration the build can't see still prints the class's declared props. The wire type should
come from the registration itself, stated by the user, never guessed.

## Direction

- Make the wire type `W` explicit and required in `registerClassSerializer` when a `serialize` is given (the handler
  type already has `W`, defaulting to `DataOnly<T>`): `serialize: (v: T) => W` and `deserialize: (data: W) => T`
  both typed by it, `W` a JSON-representable type.
- The compiler takes `W` as the class's W_ / C_ on every target; `any` stays only for a registration that does not
  give it, with the warning.
- Decide how a registration the build can't see is handled (today it prints the declared props) and document it.
- A union tags a named class whenever anything else is tagged, as it could write any JSON kind: with `W` known, the
  union rule (`needsDiscriminator`, `wire_model.go`) can read the class's JSON kinds from it and drop that tag.
- Breaking for registrations without a typed `serialize`: `!` commit, release note, docs and examples updated.

## Done when

- Every registration with `serialize` states its wire type, the W_ / C_ of the class is that type on Node and scriptc,
  and a wire types row per case checks the JSON text against it (tsc, no cast; strict scriptc build).
- simplify-docs + simplify-comments passes, each its own commit.
