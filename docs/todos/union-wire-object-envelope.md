---
type: feature
spec: guidelines
status: blocked
created: 2026-12-04
---

# Union wire format: object envelope in every build

**Needs first:** the removal of the static-only JSON encode / decode generator, merged.

## Intent

The JSON encoders write a union member that needs telling apart as a tuple, `[index, value]` (`-1` for a class
member). scriptc's fast JSON parse cannot read tuples, so a native build needs another form. Instead of a special
format for native builds, every build moves to one object envelope: `{"i": "index", "v": value}`. One wire format,
one logic.

## Direction

- Encoders write `{"i": "<index>", "v": <value>}`, the index as a string (scriptc's fast parse only matches
  string literal discriminants). Clone and mutate strategies both (`ts-go-runtypes/pkg/cachegen/typefunctions/union_flat.go`,
  `json_prepare_clone.go`, `json_prepare.go`). The compact strategy keeps its own positional layout.
- Decoders read the object envelope and keep reading the tuple form forever, so older payloads still decode.
  Most union readers already accept both (`union_flat.go`); merged sub-unions read tuples only today: fix them.
- Unions only. Map entries and route params keep their current form.
- The JSON schema of a union (`typefunctions/json_schema_doc.go`, `packages/run-types/src/standard/jsonSchemaDoc.ts`)
  describes the object envelope.
- Every test that pins the tuple envelope moves to the object form and keeps one case proving the tuple form is
  still read (Go: `union_flat_test.go`, `wire_type_test.go`, `union_flat_layout_test.go`, `json_compat_test.go`,
  `pkg/cachegen/jsonsize/`; JS: `packages/run-types/test/features/unionDecodeAgree.test.ts`,
  `jsonSchemaOutput.proto.test.ts`, `packages/run-types/test/fuzz/value/crossWireOracle.unit.test.ts`,
  `packages/devtools/test/union.test.ts`, `packages/rpc-client/test/`, `packages/core/test/runtypes/`). The
  implementer finds the rest.
- A wire format change: a server and client must both read the object envelope. Mark it as breaking for mixed
  versions in the commit and the changelog. Bump the disk cache format.
- Speed: `pnpm miondevx bench serialization` before and after, numbers in the PR; any slowdown reported to the
  user before merging.
- The implementer plans the details.

## Docs

- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, existing sections "What the JSON Looks
  Like" and "Union Encoding".
- `container/website/content/02.runtypes/02.guide/08.json-schemas.md`, existing section "Unions in the Generated
  Schema".
- `container/website/content/01.rpc/02.server/05.error-handling.md`, existing section "Error Response Format".

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every build writes the object envelope for unions; decoders read both forms (tests for both).
- The JSON schema shows the object envelope.
- Benchmark numbers, before and after, in the PR.
- `pnpm test` and `pnpm run lint` green (scriptc opt-in tests aside).
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
