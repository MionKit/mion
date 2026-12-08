---
type: feature
spec: full-plan
status: ready
created: 2026-12-08
---

# GitHub Actions workflow for native multi-arch container image pushes

## Problem

Building and pushing multi-arch (`linux/amd64` + `linux/arm64`) container images from an `amd64` devbox uses
`qemu-aarch64` emulation. Heavy steps (`microdnf` in `drizzle-mysql`, `better-sqlite3` and `typia` in `website`)
take 30 to 120+ minutes under QEMU and risk VM timeouts or restarts.

GitHub Actions provides native `ubuntu-latest` (`amd64`) and `ubuntu-24.04-arm` (`arm64`) runners. Building both
architectures natively in parallel and merging the manifest on GHCR finishes in a few minutes with zero emulation
and works from any environment via `gh workflow run`.

Keep the change minimal: one new workflow file, minimal doc updates, and only the contract/script wiring strictly
needed.

## Plan

1. **Inspect existing image registry & workflows**:
   - Read `scripts/container/image.mjs` to match exact image names (`website`, `e2e`, `mion-bench`, `drizzle-pg`,
     `drizzle-mysql`, `drizzle-sqlite`, `drizzle-cloudflare`), GHCR repo names (`tsrt-website`, `mion-e2e`,
     `mion-bench`, `mion-drizzle-pg`, `mion-drizzle-mysql`, `mion-drizzle-sqlite`, `mion-drizzle-cloudflare`),
     `DEPS_HASH` computation, `org.mionkit.deps-hash` label, and `--provenance=false --sbom=false` flags.
   - Read `.github/workflows/` conventions (pinned action SHAs, `permissions: contents: read` + `packages: write`,
     concurrency, `workflow_dispatch` inputs).
2. **Add `.github/workflows/container-images.yml`**:
   - Trigger: `workflow_dispatch` with:
     - `image` choice input (`all`, `website`, `e2e`, `mion-bench`, `drizzle-pg`, `drizzle-mysql`, `drizzle-sqlite`,
       `drizzle-cloudflare`).
     - `ref` optional or runs on the selected branch/ref (`workflow_dispatch` already runs on the chosen branch).
     - `force` boolean (default `false`): skip images whose current `DEPS_HASH` already matches GHCR on both arches
       unless `force: true`.
   - Job 1 (`plan`): compute target image list and each image's `DEPS_HASH` via node/repo script; check GHCR manifests
     to skip already-matching images unless `force: true`.
   - Job 2 (`build`): matrix over `{image, arch}` where `amd64` runs on `ubuntu-latest` and `arm64` runs on
     `ubuntu-24.04-arm`. Logs in to `ghcr.io` with `GITHUB_TOKEN`, builds natively with `docker buildx` (stripping
     `# syntax=podman` if needed or using podman if available on the runner), pushes per-arch digest (`--push` by
     digest or temporary arch tag).
   - Job 3 (`manifest`): needs `build`; combines the `amd64` and `arm64` digests into the final multi-arch
     `ghcr.io/mionkit/<repo>:latest` manifest (with `docker buildx imagetools create`) and verifies both platforms
     carry the expected `org.mionkit.deps-hash` label.
3. **Docs & contract alignment**:
   - Update `container/AGENTS.md` (and `SETUP.md` if it documents pushing images) with a short note showing how to
     trigger the workflow (`gh workflow run container-images.yml -f image=<name>`).
   - Check `packages/devtools/test/*-contracts.test.ts` so the new workflow passes all repo/workflow contract checks
     (pinned SHAs, permissions, etc.).
4. **Verify**:
   - Run `pnpm run lint`, `pnpm run check-format`, `node scripts/ci/check-tree.mjs`, and devtools contract tests
     single-worker (`--fileParallelism=false --maxWorkers=1`).
   - Run `review-pr` + `comments-simplifier` (if any script edited).

## Done when

- `.github/workflows/container-images.yml` supports `workflow_dispatch` for `all` or any single image, building
  `linux/amd64` on `ubuntu-latest` and `linux/arm64` on `ubuntu-24.04-arm` natively and merging the GHCR manifest.
- Existing `DEPS_HASH` computation and `org.mionkit.deps-hash` label are preserved.
- `container/AGENTS.md` documents the `gh workflow run` command.
- `pnpm run lint`, contract tests, `check-tree`, and CI are green.
