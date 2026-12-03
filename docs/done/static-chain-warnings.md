---
type: fix
spec: guidelines
status: done
created: 2026-12-03
---

# Chain warnings: static group, static builds only

**Needed first:** the static, strongly typed function emit work (it adds the static group), merged before this landed.

## Intent

The pass that writes the chain data raises four warnings when it cannot read a router's chain from source:
`rpc-chain-routes-unreadable`, `rpc-chain-order-unproven`, `rpc-chain-global-middlewares-unproven`,
`rpc-chain-option-widened` (`ts-go-runtypes/pkg/diagnostics/codes_chain.go`). They fire in every build of an app
that imports the router, but only a static build needs a complete chain: a Node build builds its own chain at
start. Node users get warnings about something that never affects them.

Rule: diagnostics that matter only to static builds live in the static group with the `static-` prefix and appear
only when a static build runs.

## Direction

- Rename to `static-chain-*` (the implementer picks the exact names), family static, area static.
- Report them only in static builds. Other builds still write the same facts into the chain data, silently.
- The planned static router error that refuses an incomplete chain lists these codes as its reasons: update the
  spec of that work, and the native compile plan, to the new names.
- Update every place that names the old codes: catalogs (regenerate), the middleware page, the chain parity tests,
  the diagnostics AGENTS.md. Old names leave no trace.
- Breaking only for anyone matching on the old names: mark it.
- The implementer plans the details.

## Docs

`container/website/content/01.rpc/02.server/02.middleware.md`, existing section on the build-time execution chain:
the warning link and the sentence that says when it shows (static builds only).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The four codes are `static-chain-*` in the static group, and a non-static build of an unreadable chain reports
  none of them; a static build still does (test both).
- Specs, catalogs, docs and tests name only the new codes.
- `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan: as built (approved 2026-12-03)

- Names: `static-chain-routes-unreadable`, `static-chain-order-unproven`, `static-chain-global-middlewares-unproven`,
  `static-chain-option-widened`. Go constants `CodeStaticChain*`, family `FamilyStatic`. Level stays
  `LevelWarning` + `Completeness`: the future static router gate keys on that bit.
- `buildChainFile` (`chaingen.go`) drops the diagnostics unless the emit mode is static. `chain.json` is the same in
  every build: `complete: false` and `unproven[].code` (new names) still written.
- The `rpc-chain` area and the catalog script's "Execution chains" section are gone (no code left in them); the
  static section's description now names chains too. Catalogs and `testdata/slots.json` regenerated.
- `@mion-expect-error` judges the static family only in a static build (`resolver/expecterror.go`): else a default
  build calls a directive naming a `static-chain-*` code unused.
- Tests: `TestChainGen_OnlyAStaticBuildReportsTheCodes` builds one unreadable router in the default and the static
  emit mode: only static reports the four codes, both write the same `chain.json`. The other chain tests build static. `TestChainGen_ExpectErrorIsJudgedOnlyByAStaticBuild` pins the directive rule; the
  parity suite checks a default `mion compile` prints no `static-chain-` code.
- Renamed in the parity suite, `diagnostics/AGENTS.md`, the middleware page, `scriptc-04` spec and the native
  compile plan. Breaking for anyone matching the old names.
