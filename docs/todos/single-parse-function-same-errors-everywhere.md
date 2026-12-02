---
type: feature
spec: guidelines
status: ready
created: 2026-12-02
---

# One parse function: JSON text to checked value, same errors in every build

## Intent

Today a request body goes through separate steps: `JSON.parse`, restore from JSON, then validate. A native build
(scriptc) adds a fourth voice: its typed `JSON.parse(x) as T` rejects a wrong layout by itself, with its own wording
and a single path, before any mion validator runs. So the same bad body gives different errors in a native build and
in a JS build. For now the native error only carries a marker that tells a client "this was a parse error, not a
validation error".

Wanted: one `parse` function per type, in the spirit of zod's `parse`. It takes the JSON text, checks the type right
after the JSON step, and returns the restored value or fails fast with one error. A parse problem and a validation
problem come out of the same function, in the same shape, and that shape is the same under scriptc, Node and Bun.

This is complex work. The implementer plans it in full before building.

## Direction

- One generated function per type that joins parse, restore and validate. Fail fast: stop at the first problem,
  return one error. The full error list stays available through the existing validation errors family for callers
  that want every problem.
- One error shape for every runtime: same type name, same path format, same expected-type wording. Decide who owns
  the wording. Either mion catches scriptc's typed parse error and rewrites it into mion's shape, or the native build
  parses to `unknown` and mion's own typed checks produce the error. Measure both for memory and speed before
  choosing; memory is the goal of native builds.
- The router uses it for request bodies in static (native) builds first, then in JS builds, so both lanes answer the
  same bytes for the same bad body. The parse-error marker added for native builds goes away once the errors match,
  with no trace left of it.
- Also a public run-types factory, next to the existing validate and JSON decoder factories, with the same marker
  and injection rules as the other families.
- Keep "decode before validate": a restore arm converts only the exact wire form, and validation runs on the
  restored value.
- Wire shapes come from the printed JSON wire types. Union envelopes and their exceptions must be handled exactly
  as the encoders write them.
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
- The router uses it for request bodies, and the native-only parse-error marker is gone.
- Paired per-run-type tests, the cross-runtime parity test and the fuzz lane pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
