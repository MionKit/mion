---
type: fix
spec: guidelines
status: ready
created: 2026-12-13
---

# mion's tsconfig plugin entry is not inherited through `extends`

## Intent

The Go side reads the `mion` entry of `compilerOptions.plugins` from the named tsconfig file only
(`ts-go-runtypes/pkg/cli/config.go`: `parseTsconfig`, `mionPluginEntry`, `resolveBuildPlugin`). TypeScript inherits
`compilerOptions.plugins` through `extends`, so a project that keeps its mion entry (genDir, markers, levels,
downgradeErrors, onlyDataTypes, ...) in a base tsconfig silently builds with the defaults.

Seen in this repo: `container/benchmarks/compiletime/compiletime.mjs` writes a probe tsconfig that extends
`competitors/mion/tsconfig.json`, and the `onlyDataTypes: false` there was not read. The probe restates the entry
as a workaround.

## Direction

- Follow `extends` (a string or an array; relative paths and package specifiers) the way TypeScript merges
  `compilerOptions`: the nearest file that sets `plugins` wins, and a child's array replaces the parent's.
- Every reader of the plugin entry goes through the one search (`mionPluginEntry` and its callers), so all keys
  inherit the same way. Guard against `extends` cycles and missing files (today a missing tsconfig means defaults).
- Check whether the TS side (devtools, the language-service plugin) already resolves `extends`, and keep both in step.
- Once it works, drop the restated plugin entry in `compiletime.mjs`.
- The implementer plans the details.

## Docs

The configuration page (`container/website/content/02.runtypes/01.introduction/04.configuration.md`), existing section on the tsconfig plugin
entry: say that the entry is inherited through `extends`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- A Go test: a plugin entry in a base tsconfig reaches the build through `extends` (string and array forms), a
  child's `plugins` replaces it, and a cycle or missing base falls back the same way a missing tsconfig does.
- `compiletime.mjs` no longer restates the entry and the compile-time bench still runs.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
