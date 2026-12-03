---
type: feature
spec: guidelines
status: blocked
created: 2026-12-03
---

# Static builds: opt in to a slow untyped path instead of a hard error

**Needs first:** the thrown errors work that sends a catch-all `errorData` through scriptc's untyped encode (it
builds the slow-path mechanism this reuses).

## Intent

A static build refuses every `any` / `unknown` with a hard error (`static-data-untyped` and its siblings, all
`LevelError` in `ts-go-runtypes/pkg/diagnostics/codes_static.go`). Some of those types could still work natively:
scriptc runs untyped values on its dynamic path, slower but correct. A user who accepts the slower path for one
type, or a whole project in adoption, should be able to say so and keep building, instead of rewriting the type.

The strict default stays: no opt-in, no untyped code in a static build.

## Direction

- Reuse the existing directives, no new syntax:
  - per site: `@mion-downgrade-error` (keeps printing, stops the halt) or `@mion-expect-error` (removes the
    finding), both in `ts-go-runtypes/pkg/diagnostics/expecterror.go`;
  - project-wide: the `downgradeErrors` option (`downgrade.go`).
- Today a `LevelError` can never be downgraded ("no output to carry on with"). For each static code, decide whether a
  working slow path exists. Those that have one move to `LevelRuntimeError` and, when downgraded, emit code that uses
  scriptc's untyped path for that type only. Codes with no working output (a refused feature, a wrapper slot,
  reflection) stay `LevelError`.
- The slow path stays local: only the downgraded type's functions go untyped; every other type keeps the fast path.
  Note under scriptc that one untyped member sends the whole parsed document down the slow route, so a downgraded
  member slows the whole body it is part of: say so in the diagnostic and the docs.
- The implementer plans the details: which codes qualify, how the emitter switches per type, and the tests proving
  the fast path is untouched for every other type.

## Docs

The diagnostics catalog entries of the codes that become downgradable (generated), and the static build section of
the run-types docs, existing section on what a static build refuses: how to opt in, and the cost.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- A downgraded untyped type builds and runs natively (scriptc opt-in test), same output as Node.
- Without the opt-in, the build still fails as today.
- A test proves types not downgraded keep fully typed, fast-path code.
- `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
