---
type: chore
spec: guidelines
status: done
created: 2026-12-09
---

# Cache typia container layers and runtime benchmark bundles

## Intent

1. `.github/workflows/container-images.yml` already caches BuildKit layers per image and arch via Blacksmith's
   `useblacksmith/setup-docker-builder@v2` sticky-disk builder (`cache-key: container-images-${{ matrix.target }}-${{ matrix.arch }}`,
   added in commit `81b78c5d`), so unchanged layers (including `typia`'s Go `@ttsc` plugin warm-up) are already
   reused across image rebuilds.
2. Runtime validation benchmarks (`container/benchmarks/competitors/typia/esbuild.config.mjs`) re-run `@ttsc/unplugin`
   and `esbuild` over `cases.ts` / `parseCases.ts` on every run even when neither the benchmark cases nor `typia` /
   `ttsc` versions changed.

## Direction

- **Workflow BuildKit cache**: Keep the existing per-image/arch Blacksmith sticky-disk builder in
  `.github/workflows/container-images.yml` untouched (no redundant `type=gha` export needed).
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

- `.github/workflows/container-images.yml` uses per-image/arch BuildKit cache (already satisfied by
  `useblacksmith/setup-docker-builder@v2` with `cache-key: container-images-${{ matrix.target }}-${{ matrix.arch }}`
  from commit `81b78c5d`, left untouched per Option A).
- `typia` runtime benchmark skips rebuilding `dist/` when its input hash matches, and rebuilds when any input or
  `typia`/`ttsc` version changes (or when bypassed via `MION_VALIDATION_BENCH_NO_CACHE=1` / `--force`).
- `compiletime` benchmarks remain uncached.
- Tests, `pnpm run lint`, `check-tree`, and CI are green.

## Plan: cache typia runtime bundles (approved 2026-12-09)

- **Workflow BuildKit cache (Option A)**: `.github/workflows/container-images.yml` already configures
  `useblacksmith/setup-docker-builder@v2` with `cache-key: container-images-${{ matrix.target }}-${{ matrix.arch }}`
  (added in commit `81b78c5d`), persisting BuildKit layers and `--mount=type=cache` per image/arch on Blacksmith
  sticky disks without consuming GitHub's 10 GB Actions cache. Leave `.github/workflows/container-images.yml`
  untouched.
- **Runtime bundle cache**:
  - Add `container/benchmarks/competitors/typia/build-cache.mjs` (Node built-ins only, host-testable) hashing
    `cases.ts`, `parseCases.ts`, `main.ts`, `parseMain.ts`, `tsconfig.json`, `esbuild.config.mjs`,
    `strip-predicates.mjs`, `build-cache.mjs`, `package.json`, `../../tsconfig.base.json`, all files under
    `../../shared/`, and installed `node_modules/<pkg>/package.json` versions (`typia`, `ttsc`, `@ttsc/unplugin`,
    `typescript`, `esbuild`).
  - Wire `checkTypiaBuildCache` / `writeTypiaBuildHash` into `if (isMain)` in
    `container/benchmarks/competitors/typia/esbuild.config.mjs`, skipping rebuild on cache hit when `dist/run.mjs`
    and `dist/parse.mjs` exist, and supporting bypass via `--force` or `MION_VALIDATION_BENCH_NO_CACHE=1`.
  - Forward `MION_VALIDATION_BENCH_NO_CACHE` in `scripts/website/bench-data/bench.mjs`, register it in
    `scripts/lib/env.mjs` (`scope: 'dev'`), mirror it in `.env.sample`, and document it in
    `container/benchmarks/README.md`.
  - Leave `container/benchmarks/compiletime/compiletime.mjs` untouched (uncached).
- **Tests**: Add unit tests in `packages/devtools/test/bench-fairness.test.ts` covering hash determinism,
  invalidation on source/shared/tsconfig/package-version changes, missing `dist/` outputs, and `force` bypass.

