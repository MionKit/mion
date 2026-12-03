---
type: feature
spec: guidelines
status: blocked
created: 2026-12-02
---

# One parse function: JSON text to checked value, same errors in every build

**Blocked until** the generated static router and the native binary (the platform adapter work) are merged: the
cross-runtime parity test needs both.

## Intent

Today a request body goes through separate steps: `JSON.parse`, restore from JSON, then validate. A native build
(scriptc) adds a fourth voice: its typed `JSON.parse(x) as T` rejects a wrong layout by itself, with its own wording
and a single path, before any mion validator runs. So the same bad body gives different errors in a native build and
in a JS build. For now the native answer has its own error type, `typed-parse-error`, which tells a client "the
typed parse refused the layout, no validator ran". It covers a wrong primitive, a missing required param key, a
member sent as `null` or as neither an object nor an array, a missing required member and a missing required
header. Node answers `validation-error` or `serialization-error` for the same body. The user accepted that
difference for now.

Wanted: one `parse` function per type, in the spirit of zod's `parse`. It takes the JSON text, checks the type right
after the JSON step, and returns the restored value or fails fast with one error. A parse problem and a validation
problem come out of the same function, in the same shape, and that shape is the same under scriptc, Node and Bun.

This is complex work. The implementer plans it in full before building.

## Direction

- One generated function per type that joins parse, restore and validate. Fail fast: stop at the first problem,
  return one error. The full error list stays available through the existing validation errors family for callers
  that want every problem.
- One error shape for every runtime: same type name, same path format, same expected-type wording. Decide who owns
  the wording. Either mion catches scriptc's typed parse error and rewrites it into mion's shape, or a generated,
  fully typed reader walks the JSON text itself and produces mion's error with no `JSON.parse` in between. Measure
  both for memory and speed before choosing; memory is the goal of native builds.
- **Fully typed, like every native build.** No `any` and no `unknown` in what this work generates or adds to the
  static path. A parse into an untyped value and checks on it afterwards is NOT an option: it runs in scriptc's
  slow tier and the native gate refuses it (`scriptc coverage --tier static-only --fail-on blockers`, and no
  `in dynamic tier` line in the report). The only place a value may get its type from outside stays the typed
  `JSON.parse(text) as <parse type>`, or the typed reader that replaces it.
- The router uses it for request bodies in static (native) builds first, then in JS builds, so both lanes answer the
  same bytes for the same bad body. The `typed-parse-error` type added for native builds (in core, in the router's
  shared error texts, in the client's error union and its "failed on the wire" list, in the docs) goes away once
  the errors match, with no trace left of it.
- It starts after the generated static router and the native binary exist: the cross-runtime parity test needs
  both.
- Also a public run-types factory, next to the existing validate and JSON decoder factories, with the same marker
  and injection rules as the other families.
- Keep "decode before validate": a restore arm converts only the exact wire form, and validation runs on the
  restored value.
- Wire shapes come from the printed JSON wire types: the exact form for what is written, the fully typed parse
  form for what is read. Union envelopes and their exceptions must be handled exactly as the encoders write them.
  A bigint travels only as a string. Client and server are always the same build.
- It keeps what static builds refuse today (types with no typed parse form, the `mutate` and `compact`
  strategies) unless it brings a proven typed form for one of them.
- Where the typed parse already proved a primitive kind, the joined function can skip the matching `typeof` check
  in native builds. Only when a test proves the errors stay the same.
- Tests: one paired test per run type, a parity test that feeds the same valid and invalid documents to a JS build
  and a native build and compares the errors byte for byte, and a fuzz lane over generated types and broken
  documents. Follow the fuzzy-testing skill and the marker test coverage rule.
- Any new build error or warning follows the add-diagnostic skill.

## Docs

`container/website/content/02.runtypes/`: the validation and JSON round trip guides, new section for the parse
function and its error shape. `container/website/content/` router pages that describe request errors: existing
section on validation errors, updated for the single error shape.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- One generated parse function per type takes JSON text and returns the restored, validated value or one error.
- The same invalid document gives the same error, byte for byte, in a scriptc binary and under Node.
- The router uses it for request bodies, and the native-only `typed-parse-error` type is gone from code, tests
  and docs.
- Nothing it generates or adds to the static path holds `any` or `unknown`, and the native gate passes with a
  dynamic tier count of 0.
- Paired per-run-type tests, the cross-runtime parity test and the fuzz lane pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
