---
type: fix
spec: guidelines
status: ready
created: 2026-12-11
---

# scriptc: typed uniqueItems and canonical JSON helpers

## Intent

The `uniqueItems` checks (`_uniqueArrayItems`, `_uniqueSetMembers`, `_uniqueMapEntries`) and `_canonicalJson`
(`packages/run-types/src/runtypes/pure-fns-utils.ts`) take `unknown` and walk any value, so under
`mion compile --target scriptc` they run on scriptc's slower dynamic tier and carry a hand-written
`// scriptc-allow SC6107`. Typing them generically does not help: a pure function is always called through
`utl.getPureFn`, and scriptc compiles a generic helper reached that way on the dynamic tier. The generator knows
the item type at each call site, so a per-type typed check can run statically.

## Direction

- The call sites are `uniqueItemsCheck` (`ts-go-runtypes/pkg/cachegen/typefunctions/formats/structural/arrayformat.go:98`,
  `:118`) and the `uniquePureFn` rows of `collectionformat.go:38-40`.
- Under `target: 'scriptc'`, emit a typed per-type comparison instead of the shared helper: for atomic items a
  typed `Set`-based check, for object items a typed canonical key built from the item's declared fields
  (`T_<id>` holds declared keys only). Node output and pure-function ids stay unchanged, or the per-type form
  is the same JS on both targets; probe which keeps Node behavior identical, never a silent change.
- Today `TF.FormattedArray` does not compile at all under the strict build (SC2009 on a branded array member),
  so a strict test of `uniqueItems` needs that fixed or probed first; record what is found.
- The implementer plans the details; measure with `scriptc coverage --explain-dynamic` before and after.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": drop
`uniqueItems` and canonical JSON from the dynamic-by-design line once they are static.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- `uniqueItems` on arrays, `Set` and `Map`, and canonical JSON, run statically under `target: 'scriptc'` with the
  same results as Node; their `// scriptc-allow` comments are gone.
- No strict pin rises; Go tests pass; CI green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
