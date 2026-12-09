---
type: chore
spec: guidelines
status: ready
created: 2026-12-09
---

# Cache typia container layers and runtime benchmark bundles

## Intent

1. `.github/workflows/container-images.yml` builds every image from a cold runner with no BuildKit cache, so any
   unrelated `website` image edit recompiles `typia`'s Go `@ttsc` plugin from scratch.
2. Runtime validation benchmarks (`container/benchmarks/competitors/typia/esbuild.config.mjs`) re-run `@ttsc/unplugin`
   and `esbuild` over `cases.ts` / `parseCases.ts` on every run even when neither the benchmark cases nor `typia` /
   `ttsc` versions changed.

## Direction

- **Workflow BuildKit cache**: Add `type=gha` BuildKit cache (`--cache-from` / `--cache-to`) per image and arch in
  `.github/workflows/container-images.yml` so unchanged layers (including the `typia` Go plugin warm-up) are reused
  across image rebuilds.
- **Runtime benchmark bundle cache**: In `container/benchmarks/competitors/typia/esbuild.config.mjs` (or the bench
  runner), hash the typia benchmark inputs (`cases.ts`, `parseCases.ts`, `main.ts`, `parseMain.ts`, `tsconfig.json`,
  `esbuild.config.mjs`, `strip-predicates.mjs`, `shared/`, and installed `typia`/`ttsc` versions) and reuse the built
  `dist/` bundle when the hash matches (supporting a force-rebuild flag / env var to bypass cache).
- **Never cache `compiletime`**: `container/benchmarks/compiletime/compiletime.mjs` measures compilation speed and
  must always compile fresh.
- Keep changes minimal. The implementer plans the details.

## Docs

Update `container/benchmarks/README.md` only if a new cache-bypass knob is added. No website page changes needed.

## Done when

- `.github/workflows/container-images.yml` uses per-image/arch BuildKit cache (`type=gha`).
- `typia` runtime benchmark skips rebuilding `dist/` when its input hash matches, and rebuilds when any input or
  `typia`/`ttsc` version changes.
- `compiletime` benchmarks remain uncached.
- Tests, `pnpm run lint`, `check-tree`, and CI are green.
