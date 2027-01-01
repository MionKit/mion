// env.mjs — the ONE place that loads the repo-root .env and defines the env-var
// registry. loadEnv() is called once at the miondevx.mjs entry point (and by each leaf's
// direct-invocation footer, idempotently); REGISTRY is the single source of truth
// for every env var the project consumes. Folds the old scripts/env/registry.sh
// (shell load + rt_env_registry table) and scripts/env/load.mjs (the JS loader)
// into one module, so there is no more shell/JS load-path duplication.
//
// .env is DEV-ONLY: it is git-ignored (so it is never in a CI checkout), and we
// also skip loading it when CI is set — belt and suspenders, so a stray .env can
// never affect GitHub Actions. process.loadEnvFile does NOT override an
// already-set var, so a real inline env or CI env always wins and .env fills gaps
// only (a deliberate change from the old shell `set -a; . .env`, which overrode).

import {existsSync} from 'node:fs';
import {dirname, join} from 'node:path';
import {fileURLToPath} from 'node:url';

export const REPO_ROOT = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

// The Go tree lives under ts-go-runtypes/ (cmd/, pkg/, third_party/, go.*).
// Every `go`/`gofmt` invocation runs with cwd: GO_ROOT so the `./cmd/...` and
// `./pkg/...` package specs resolve; binary output stays under REPO_ROOT/bin.
export const GO_ROOT = join(REPO_ROOT, 'ts-go-runtypes');


let loaded = false;
// Load the repo-root .env into process.env (dev only), once. No-op when CI is set
// or .env is absent; safe to call from anywhere (miondevx.mjs and every leaf footer).
export function loadEnv() {
  if (loaded) return;
  loaded = true;
  const envFile = join(REPO_ROOT, '.env');
  if (!process.env.CI && existsSync(envFile)) process.loadEnvFile(envFile);
}

// The registry: the SINGLE SOURCE OF TRUTH for every env var the project consumes
// (scripts, containers, CI, tests). env/check.mjs reports it; .env.sample mirrors
// the user-settable rows only (dev + secret). Every NEW env var MUST be added here.
//   scope  dev      = local knob with a default (set in .env to override)
//          secret   = a credential: set in .env to run the step from LOCAL, or as a
//                     GitHub repo/Environment secret when the step runs in CI
//          internal = set by the scripts themselves (container paths / plumbing);
//                     documented for reference, NEVER put in .env (setting it breaks runs)
//   task   the operation that needs it       |  '-' = optional knob (has a default)
// Project-owned vars are prefixed MION_; external/standard names (GHCR_*, NPM_TOKEN,
// CLOUDFLARE_*, CI) keep their conventional spelling so the tools that read them work.
export const REGISTRY = [
  // — secrets (credentials: .env locally, GitHub secrets in CI) —
  {name: 'GHCR_PAT', scope: 'secret', task: 'push-image', desc: 'GitHub PAT for the shared images: write:packages to PUSH from local (pnpm miondevx container push, via .env) AND read:packages to PULL the private images in CI - the release gate / post-publish / website-deploy pass the GitHub secret to the pull-shared-image action, because tsrt-e2e is a private package the repo GITHUB_TOKEN is denied'},
  {name: 'NPM_TOKEN', scope: 'secret', task: 'publish-npm', desc: 'npm automation/granular token, used both by the LOCAL interactive publish (scripts/release/publish.mjs, via .env) AND the CI stage-publish (publish.yml, via the GitHub secret written to ~/.npmrc)'},
  {name: 'CLOUDFLARE_API_TOKEN', scope: 'secret', task: 'deploy-website', desc: 'Cloudflare Pages: Edit token; .env for a local deploy, a GitHub secret in CI'},
  {name: 'CLOUDFLARE_ACCOUNT_ID', scope: 'secret', task: 'deploy-website', desc: 'Cloudflare account id; .env for a local deploy, a GitHub secret in CI'},

  // — deploy config (non-secret) —
  {name: 'CLOUDFLARE_PAGES_PROJECT', scope: 'dev', task: 'deploy-website', desc: 'Cloudflare Pages project name for the docs site mion.io (default mion); .env for a local deploy, a GitHub repo variable in CI'},

  // — GHCR coordinates (defaults already target this repo) —
  {name: 'GHCR_OWNER', scope: 'dev', task: '-', desc: 'GHCR namespace (default mionkit)'},
  {name: 'GHCR_USER', scope: 'dev', task: '-', desc: 'GHCR login user (cosmetic; the PAT authenticates; default M-jerez)'},
  {name: 'GHCR_REGISTRY', scope: 'dev', task: '-', desc: 'GHCR registry host (default ghcr.io)'},

  // — image source toggles (opt out of the GHCR pull; build/use a local image) —
  {name: 'MION_WEBSITE_USE_LOCAL', scope: 'dev', task: '-', desc: 'Build the shared image locally instead of pulling from GHCR'},
  {name: 'MION_VALIDATION_BENCH_USE_LOCAL', scope: 'dev', task: '-', desc: 'Build the shared image locally for benchmark runs'},

  // — docs website knobs (scripts/website/site.mjs, scripts/container/image.mjs) —
  {name: 'MION_WEBSITE_ENGINE', scope: 'dev', task: '-', desc: 'Container engine (default podman)'},
  {name: 'MION_WEBSITE_IMAGE', scope: 'dev', task: '-', desc: 'Local image tag (default tsrt-website:dev)'},
  {name: 'MION_WEBSITE_CONTAINER', scope: 'dev', task: '-', desc: 'Container name prefix (default: `container` in website.config.json, else <repo folder>-website)'},
  {name: 'MION_WEBSITE_PORT', scope: 'dev', task: '-', desc: 'Dev server host port (default 3000)'},
  {name: 'MION_WEBSITE_AGENT_PORT', scope: 'dev', task: '-', desc: 'Agent-mode host port (default 3100)'},
  {name: 'MION_WEBSITE_AGENT_IDLE_SECONDS', scope: 'dev', task: '-', desc: 'Agent-mode idle self-stop seconds (default 300)'},
  {name: 'MION_WEBSITE_POLL', scope: 'dev', task: '-', desc: 'Force fs polling for watchers (default 1 on macOS, 0 on Linux)'},
  {name: 'MION_WEBSITE_REPO_CONTEXT', scope: 'dev', task: '-', desc: 'Host checkout whose code the docs show, for code-import/twoslash (default: the repo holding website.config.json)'},
  {name: 'MION_WEBSITE_NOTES', scope: 'dev', task: '-', desc: 'Set to 1 to add the review notes tool to the site (same as --notes). Off by default'},
  {name: 'MION_WEBSITE_SKIP_PLAYGROUND', scope: 'dev', task: '-', desc: 'Skip auto-building the /playground bundle on run'},
  {name: 'MION_WEBSITE_MOUNT_OPTS', scope: 'dev', task: '-', desc: 'Extra bind-mount opts, e.g. ":z" on SELinux'},
  {name: 'MION_WEBSITE_RUN_NETWORK', scope: 'dev', task: '-', desc: 'podman run network (e.g. "host" behind a proxy; then servers listen on the host port itself)'},
  {name: 'MION_WEBSITE_BUILD_NETWORK', scope: 'dev', task: '-', desc: 'podman build network (e.g. "host" behind a proxy)'},
  {name: 'MION_WEBSITE_BASE_IMAGE', scope: 'dev', task: '-', desc: 'Node base image (default node:26.15.1-bookworm); mirror for air-gapped builds'},
  {name: 'MION_WEBSITE_PNPM_VERSION', scope: 'dev', task: '-', desc: 'Override the pnpm version baked into the image'},
  {name: 'MION_WEBSITE_CA_CERT', scope: 'dev', task: '-', desc: 'File/dir of extra CA certs to trust in the image (corporate/MITM proxy). Used at BUILD time (baked) and at RUN time (mounted + NODE_EXTRA_CA_CERTS) so a PULLED image can still reach TLS endpoints, e.g. the e2e verdaccio uplink to npmjs'},
  {name: 'MION_WEBSITE_REMOTE_IMAGE', scope: 'dev', task: '-', desc: 'GHCR ref to pull (default ghcr.io/$GHCR_OWNER/tsrt-website:latest)'},
  {name: 'MION_WEBSITE_SMOKE_TIMEOUT', scope: 'dev', task: '-', desc: 'Seconds to wait for the smoke/verify server (default 90/120)'},

  // — benchmark knobs (scripts/website/bench-data/bench.mjs) —
  {name: 'MION_VALIDATION_BENCH_ENGINE', scope: 'dev', task: '-', desc: 'Container engine (default podman)'},
  {name: 'MION_VALIDATION_BENCH_IMAGE', scope: 'dev', task: '-', desc: 'Local image tag (default tsrt-website:dev)'},
  {name: 'MION_VALIDATION_BENCH_CONTAINER', scope: 'dev', task: '-', desc: 'Container name prefix (default tsrt-bench)'},
  {name: 'MION_VALIDATION_BENCH_NO_TYPIA', scope: 'dev', task: '-', desc: 'Skip the typia competitor lane'},
  {name: 'MION_VALIDATION_BENCH_NO_CACHE', scope: 'dev', task: '-', desc: 'Set to 1 to force rebuilding cached competitor bundles (e.g. typia dist/)'},
  {name: 'MION_VALIDATION_BENCH_QUICK', scope: 'dev', task: '-', desc: 'Fast/preview benchmark numbers (noisy)'},
  {name: 'MION_VALIDATION_BENCH_NO_TIMING', scope: 'dev', task: '-', desc: 'Correctness-only run (no timing)'},
  {name: 'MION_VALIDATION_BENCH_TIME_MS', scope: 'dev', task: '-', desc: 'Per-cell timing window in ms, per round (default 50)'},
  {name: 'MION_VALIDATION_BENCH_ROUNDS', scope: 'dev', task: '-', desc: 'Interleaved rounds per competitor; each case publishes the median (default 3)'},
  {name: 'MION_VALIDATION_BENCH_BUN', scope: 'dev', task: '-', desc: "Set to 0 to skip the benchmarks' bun runtime lane (default: on). The lane re-runs each competitor's already-built dist/run.mjs under bun, which is what exercises the JavaScriptCore branch of countEnumKeys"},
  {name: 'MION_VALIDATION_BENCH_SKIP_GROUPS', scope: 'internal', task: '-', desc: 'Comma-separated case GROUPS recorded as not-supported instead of run, for runtime capability gaps (the bun lane sets DATETIME: bun ships no Temporal). Set by bench.mjs; listed in each result JSON as skippedGroups'},
  {name: 'MION_VALIDATION_BENCH_CASE', scope: 'dev', task: '-', desc: 'Restrict a run to matching case names (inspection)'},
  {name: 'MION_VALIDATION_BENCH_DUMP', scope: 'dev', task: '-', desc: 'Print typecost probe sources (debug)'},
  {name: 'MION_VALIDATION_BENCH_SERIALIZATION_OUT', scope: 'dev', task: '-', desc: 'Serialization bench output dir (default container/website/site-layers/mion-io/public/bench-data)'},
  {name: 'MION_COMPILETIME_N', scope: 'dev', task: '-', desc: 'Compile-time bench repeat count (default 5)'},
  {name: 'MION_COMPILETIME_COMPETITORS', scope: 'dev', task: '-', desc: 'Libraries to measure compile time for (default "mion typia")'},
  {name: 'MION_TRANSFORM_WIRE_N', scope: 'dev', task: '-', desc: 'Transform-wire bench per-cell repeat count (default 5)'},
  {name: 'MION_VALIDATION_BENCH_DOCDATA', scope: 'dev', task: '-', desc: 'Host dir to publish benchmark JSON into (default .docdata)'},
  {name: 'MION_VALIDATION_BENCH_REMOTE_IMAGE', scope: 'dev', task: '-', desc: 'GHCR ref to pull (default ghcr.io/$GHCR_OWNER/tsrt-website:latest)'},
  {name: 'MION_VALIDATION_BENCH_MOUNT_OPTS', scope: 'dev', task: '-', desc: 'Extra bind-mount opts, e.g. ":z" on SELinux'},
  {name: 'MION_VALIDATION_BENCH_RUN_NETWORK', scope: 'dev', task: '-', desc: 'podman run network (e.g. "host" behind a proxy)'},
  {name: 'MION_VALIDATION_BENCH_BUILD_NETWORK', scope: 'dev', task: '-', desc: 'podman build network, forwarded to the image build'},
  {name: 'MION_VALIDATION_BENCH_BASE_IMAGE', scope: 'dev', task: '-', desc: 'Node base image, forwarded to the image build'},
  {name: 'MION_VALIDATION_BENCH_PNPM_VERSION', scope: 'dev', task: '-', desc: 'pnpm version, forwarded to the image build'},
  {name: 'MION_VALIDATION_BENCH_CA_CERT', scope: 'dev', task: '-', desc: 'Extra CA certs, forwarded to the image build'},

  // — engine-branch tripwire (scripts/website/bench-data/engine-perf-check.mjs) —
  {name: 'MION_VALIDATION_BENCH_ENGINE_ASSERT', scope: 'dev', task: '-', desc: "Set to 1 to make the engine-perf check FAIL on an inverted countEnumKeys counter instead of only reporting it (website-deploy.yml sets 0 while the arm64 numbers are unmeasured). NOT the same knob as MION_VALIDATION_BENCH_ENGINE, which picks the container engine"},
  {name: 'MION_VALIDATION_BENCH_ENGINE_MARGIN', scope: 'dev', task: '-', desc: 'How much faster the selected counter must be before the engine-perf check calls the pick wrong (default 1.15)'},
  {name: 'MION_VALIDATION_BENCH_ENGINE_ITERS', scope: 'dev', task: '-', desc: 'Iterations per engine-perf-check measurement (default 2000000)'},

  // — mion HTTP server benchmarks (`miondevx bench servers`, scripts/website/bench-data/mion-bench.mjs).
  //   Their own image (mion-bench), so their own knobs; the MION_VALIDATION_BENCH_* set above drives
  //   the validation benchmarks in tsrt-website and the two never share a container. —
  {name: 'MION_BENCH_ENGINE', scope: 'dev', task: '-', desc: 'Container engine for the server benchmarks (default podman)'},
  {name: 'MION_BENCH_IMAGE', scope: 'dev', task: '-', desc: 'Local image tag (default mion-bench:dev)'},
  {name: 'MION_BENCH_REMOTE_IMAGE', scope: 'dev', task: '-', desc: 'GHCR ref to pull (default ghcr.io/$GHCR_OWNER/mion-bench:latest)'},
  {name: 'MION_BENCH_USE_LOCAL', scope: 'dev', task: '-', desc: 'Build the mion-bench image locally instead of pulling it from GHCR'},
  {name: 'MION_BENCH_QUICK', scope: 'dev', task: '-', desc: 'One short round per lane for a dev loop. The numbers are noisy and must never be published'},
  {name: 'MION_BENCH_ROUNDS', scope: 'dev', task: '-', desc: 'Interleaved rounds per lane; the median is published (default 4, 3 on the ~4 MB payload)'},
  {name: 'MION_BENCH_DURATION', scope: 'dev', task: '-', desc: 'Seconds of measured load per round, for every lane (default 5, 10 on the ~4 MB payload); gcprobe windows too (default 20)'},
  {name: 'MION_BENCH_WARMUP', scope: 'dev', task: '-', desc: 'Seconds of warm-up load before every round, so JIT warm-up never lands in the numbers; each round restarts the server (default 2, gcprobe 5)'},
  {name: 'MION_BENCH_CONNECTIONS', scope: 'dev', task: '-', desc: 'Concurrent connections wrk opens (default 100)'},
  {name: 'MION_BENCH_PIPELINING', scope: 'dev', task: '-', desc: 'Requests pipelined per connection (default 1)'},
  {name: 'MION_BENCH_TIMEOUT', scope: 'dev', task: '-', desc: 'Seconds wrk waits for a response before counting the request as a timeout (default 60)'},
  {name: 'MION_BENCH_THREADS', scope: 'dev', task: '-', desc: 'wrk load-generator threads; the server needs cores too (default half the cores, capped at 8)'},
  {name: 'MION_BENCH_TOLERANCE', scope: 'dev', task: '-', desc: 'Percent spread allowed between the rounds of one lane: a run warns past it, `bench servers repeat` fails (default 10)'},
  {name: 'MION_BENCH_INFLIGHT_BUDGET', scope: 'dev', task: '-', desc: 'Ceiling on request-body bytes in flight; caps connections on the big payload-sweep sizes (default 100 MiB)'},
  {name: 'MION_BENCH_PORT', scope: 'dev', task: '-', desc: 'Port the benchmarked server listens on inside the container (default 3000)'},
  {name: 'MION_BENCH_DOCDATA', scope: 'dev', task: '-', desc: 'Host dir to publish server-benchmark JSON into (default .docdata)'},
  {name: 'MION_BENCH_MOUNT_OPTS', scope: 'dev', task: '-', desc: 'Extra bind-mount opts, e.g. ":z" on SELinux'},
  {name: 'MION_BENCH_RUN_NETWORK', scope: 'dev', task: '-', desc: 'podman run network for the server benchmarks'},
  {name: 'MION_PR_NUMBER', scope: 'internal', task: '-', desc: "Set by the ci-lanes action from the pull_request event: the PR whose live labels it reads (empty off a PR)"},
  {name: 'MION_PR_LABELS', scope: 'internal', task: '-', desc: "Set by the ci-lanes action: the PR's live labels as JSON, recorded in the decision a newer run compares against"},
  {name: 'MION_LANES', scope: 'internal', task: '-', desc: "Set on each CI job a lane waiter guards: the waiter's re-decided lane verdict when it ran, else the gate's"},
  {name: 'MION_WATCH', scope: 'internal', task: '-', desc: 'Set on the go-checks and js-static CI jobs: the supersede.mjs --watch prefix that stops a step once a newer run re-runs its lane'},
  {name: 'MION_TAKEN_OVER', scope: 'internal', task: '-', desc: 'Set by supersede.mjs --watch in a CI job: the lanes a newer run took over, whose steps then skip and save no marker'},
  {name: 'MION_LANE_DECISION', scope: 'internal', task: '-', desc: "Set by the lane-wait workflow: the gate's verdict JSON, whose deferred lanes it waits for"},
  {name: 'MION_BENCH_RESULTS_DIR', scope: 'internal', task: '-', desc: 'In-container results dir for the server benchmarks (passed via -e)'},
  {name: 'MION_BENCH_HOST_CPU', scope: 'internal', task: '-', desc: 'Host CPU model captured into the server-benchmark metadata (the container cannot read it; passed via -e)'},
  {name: 'MION_BENCH_WRK_JOB', scope: 'internal', task: '-', desc: 'Dir holding the request-body template wrk.lua stamps a fresh id into (set by the harness per run)'},
  {name: 'MION_BENCH_WRK_REPORT', scope: 'internal', task: '-', desc: 'File wrk.lua writes its result JSON to (set by the harness per run)'},

  // — fuzz test knobs (the harness; `miondevx core fuzz <lane> [--quick|--soak]`
  //   sets them per lane from the FUZZ registry in scripts/miondevx.mjs) —
  {name: 'MION_FUZZ_SEED', scope: 'dev', task: '-', desc: 'Fuzz PRNG seed (default: derived from the package version + lane; the grouped log fuzz in packages/devtools defaults to 1)'},
  {name: 'MION_FUZZ_ITER', scope: 'dev', task: '-', desc: 'fuzz sweep iteration count (the grouped log fuzz in packages/devtools reads it as its run count, default 2000) — drives both convert lanes (Go sweeps default 6, the CLI twin 5), apiids (default 5), apitypes (default 8) and unionorder (default 10)'},
  {name: 'MION_FUZZ_SOAK_MS', scope: 'dev', task: '-', desc: 'value fuzz soak duration in ms'},
  {name: 'MION_FUZZ_TYPES_SOAK_MS', scope: 'dev', task: '-', desc: 'type fuzz soak duration in ms'},
  {name: 'MION_FUZZ_JSONSIZE_SOAK_MS', scope: 'dev', task: '-', desc: 'JSON size bound fuzz (jsonMaxBytes vs the serializer) soak duration in ms'},
  {name: 'MION_FUZZ_TYPEDEMIT_SOAK_MS', scope: 'dev', task: '-', desc: 'typed emit fuzz (emitMode ts vs both) soak duration in ms'},
  {name: 'MION_FUZZ_TYPEDEMIT_TYPE_SEEDS', scope: 'dev', task: '-', desc: 'typed emit fuzz: comma-separated type seeds to replay alone (the seed=… of a violation), in place of the seeded run'},
  {name: 'MION_FUZZ_ROUNDTRIP_SOAK_MS', scope: 'dev', task: '-', desc: 'round-trip fuzz soak duration in ms'},
  {name: 'MION_FUZZ_ELISION_SOAK_MS', scope: 'dev', task: '-', desc: 'elision form-equivalence fuzz soak duration in ms'},
  {name: 'MION_FUZZ_NONDATA_SOAK_MS', scope: 'dev', task: '-', desc: 'non-data type fuzz soak duration in ms'},
  {name: 'MION_FUZZ_CLONE_SOAK_MS', scope: 'dev', task: '-', desc: 'clone fuzz soak duration in ms'},
  {name: 'MION_FUZZ_SECJSON_SOAK_MS', scope: 'dev', task: '-', desc: 'security fuzz (JSON decoders + parse) soak duration in ms'},
  {name: 'MION_FUZZ_SECFORMAT_SOAK_MS', scope: 'dev', task: '-', desc: 'security fuzz (format validators + patterns) soak duration in ms'},
  {name: 'MION_FUZZ_SECGEN_SOAK_MS', scope: 'dev', task: '-', desc: 'security fuzz (generated-code corpus scan) soak duration in ms'},
  {name: 'MION_FUZZ_SECHTTP_SOAK_MS', scope: 'dev', task: '-', desc: 'security fuzz (hostile requests at the mion router + node adapter) soak duration in ms'},
  {name: 'MION_FUZZ_VALUE_ROUNDS', scope: 'dev', task: '-', desc: 'value fuzz round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_TYPES_ROUNDS', scope: 'dev', task: '-', desc: 'type fuzz round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_NONDATA_ROUNDS', scope: 'dev', task: '-', desc: 'non-data type fuzz round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_CLONE_ROUNDS', scope: 'dev', task: '-', desc: 'clone fuzz round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_ROUNDTRIP_ROUNDS', scope: 'dev', task: '-', desc: 'round-trip fuzz round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_ELISION_ROUNDS', scope: 'dev', task: '-', desc: 'elision form-equivalence fuzz round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_JSONSIZE_ROUNDS', scope: 'dev', task: '-', desc: 'JSON size bound fuzz round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_TYPEDEMIT_ROUNDS', scope: 'dev', task: '-', desc: 'typed emit fuzz (default 30) round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_SECJSON_ROUNDS', scope: 'dev', task: '-', desc: 'security fuzz (JSON decoders + parse) round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_SECFORMAT_ROUNDS', scope: 'dev', task: '-', desc: 'security fuzz (format validators + patterns) round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_SECGEN_ROUNDS', scope: 'dev', task: '-', desc: 'security fuzz (generated-code corpus scan) round count, the --quick tier (exclusive with its soak duration)'},
  {name: 'MION_FUZZ_SECHTTP_ROUNDS', scope: 'dev', task: '-', desc: 'security fuzz (hostile requests at the mion router + node adapter) round count, the --quick tier (exclusive with its soak duration)'},

  // — resolver knobs (the mion Go binary) —
  {name: 'MION_DIAG_GRID_FULL', scope: 'dev', task: '-', desc: "set to 1 to run TestNestedDiagCorpus's value call shapes too (main pushes and the release gate do; PRs run the static half)"},
  {name: 'MION_CACHE_DIR', scope: 'dev', task: '-', desc: 'Internal disk-cache override (tests/power users): path forces it on there, "" forces it off, unset follows the tsconfig incremental/composite setting'},
  {name: 'MION_STRIP_METADATA', scope: 'internal', task: '-', desc: 'set to 1 by the scriptc suites: `mion compile` strips format brands and type metadata from the written sources on the Node target too (`--target scriptc` always strips)'},
  {name: 'MION_BIN', scope: 'dev', task: '-', desc: "Path to the resolver binary @mionjs/bin-compiler's getExePath() should use, overriding an installed @mionkit/pro-bin-compiler launcher and the platform package (and the in-repo dev binary) for BOTH the bundler and lint lanes. Must name an executable file or the lookup throws. Its version folds into every typeId, so an override of a different version yields caches that diverge from a normal install"},
  {name: 'MION_JS_RUNTIME', scope: 'dev', task: '-', desc: 'Path to the node/bun the resolver runs format-pattern checks on, consulted when no --js-runtime flag is passed (the bundler/lint plugins always pass their own process.execPath, so this matters for direct binary use: go-daemon/compile by hand). Unset: the binary probes PATH for node, then bun'},
  {name: 'MION_MAX_DAEMONS', scope: 'dev', task: '-', desc: 'Maximum concurrent live `mion go-daemon` child processes kept by ResolverClient or lint workers in one Node process before LRU-evicting idle daemons (default 3; 0 disables the cap)'},
  {name: 'MION_DAEMON_IDLE_MS', scope: 'dev', task: '-', desc: 'Idle timeout in milliseconds before ResolverClient or a lint worker closes an idle `mion go-daemon` child process so it does not linger in RAM (default 30000; 0 disables)'},

  // — build/release knobs —
  {name: 'MION_NPM_PROVENANCE', scope: 'dev', task: 'publish-npm', desc: 'Attach npm provenance on the CI stage-publish (default off). Needs a PUBLIC repo — npm refuses provenance from a private source repo; set the CI repo variable to 1 once this repo is public'},
  {name: 'MION_ALLOW_UNVERIFIED_PUBLISH', scope: 'dev', task: 'publish-npm', desc: 'Set to 1 to publish tarballs with no e2e receipt (scripts/release/receipt.mjs receiptOptOut, the env twin of --no-receipt). The receipt is what makes "e2e passed" a checkable precondition rather than a convention, so this is an escape hatch for a broken gate, never a normal step'},
  {name: 'MION_UPDATE_GOLDEN', scope: 'dev', task: '-', desc: 'Set to 1 to REWRITE a golden corpus instead of failing on drift: the schema documents (ts-go-runtypes/pkg/convert/schemadocprobe_test.go) the diagnostic slot order (ts-go-runtypes/pkg/diagnostics/catalog_test.go rewrites testdata/slots.json) and the grouped log (pkg/diagnostics/grouped_test.go rewrites testdata/grouped/cases.json, packages/devtools/test/grouped-log.fuzz.test.ts rewrites testdata/grouped/random.json). Only after an INTENTIONAL change: the corpus is what catches an accidental one'},

  // — lint knobs (the @mionjs/devtools OXlint/ESLint plugin) —
  {name: 'MION_LINT_PRESPAWN', scope: 'dev', task: '-', desc: "Set 0 to skip the lint plugin's load-time resolver pre-spawn (small hosts)"},

  // — Next.js / Turbopack adapter knobs (@mionjs/devtools/runtypes/next) —
  {name: 'MION_NEXT_DEBUG', scope: 'dev', task: '-', desc: "Set 1 to trace the Next broker: owner election, buildStart, each absorbed edit batch, each stamp change. Turbopack gives the adapter no plugin log of its own, so a misbehaving dev loop is otherwise opaque"},

  // — pre-publish e2e knobs (scripts/release/e2e.mjs + the fixture) —
  {name: 'MION_E2E_BINARY', scope: 'dev', task: '-', desc: 'Override the RunTypes plugin binary for the e2e apps (host iteration; unset in-container / in CI to test the published @mionjs/bin-compiler launcher). The lint lanes take no binary option, so their spawners forward it as MION_BIN'},

  // — alignment-audit knobs (scripts/website/bench-data/bench.mjs audit + the harness) —
  {name: 'MION_AUDIT_OUT_DIR', scope: 'dev', task: '-', desc: 'Audit output dir (default the results dir)'},
  {name: 'MION_AUDIT_TSX', scope: 'dev', task: '-', desc: 'Path to the tsx runner for the host-side audit collector'},

  // — mion framework knobs (MION_*) —
  {name: 'GENERATE_ROUTER_SPEC', scope: 'dev', task: '-', desc: "Set to 'true' to make @mionjs/router expose its public routes data (the router spec). Read at runtime by the router, so it keeps its unprefixed name: renaming it would break every consumer that already sets it"},
  {name: 'UWS_HTTP_MAX_HEADERS_SIZE', scope: 'dev', task: '-', desc: "uWebSockets.js' own limit in bytes for a request's line and headers, read once when its binary loads. @mionjs/platform-uws sets it from its maxHeaderSize option (8 KB) unless you set it first"},
  {name: 'MION_UWS_BINARY_DIR', scope: 'dev', task: '-', desc: "Directory holding a uWebSockets.js native binary (uws_<platform>_<arch>_<abi>.node) that @mionjs/bin-uws loads INSTEAD of the fetched cache / the @mionjs/native-uws-* optional dependency — the escape hatch for air-gapped installs, vendored copies, or self-built binaries for an unsupported Node ABI"},

  // — internal / protocol vars: set by the scripts (container paths, plumbing). DO NOT set in .env —
  {name: 'MION_BINARY', scope: 'internal', task: '-', desc: 'Resolver binary the mion competitor lanes inside the tsrt-website image use (container/benchmarks/competitors/mion/vite.config.ts, compiletime.mjs, transform-wire.mjs). Defaults to the bin/mion the image already carries; the bench scripts pass a path when they run against a specific build'},
  {name: 'MION_PROBE_PATH', scope: 'internal', task: '-', desc: 'Route the website smoke probe fetches inside the container (passed via -e by scripts/website/site.mjs, which runs the fetch in-container because the dev server is not published to the host)'},
  {name: 'MION_PROBE_PORT', scope: 'internal', task: '-', desc: 'Port the website smoke probe fetches inside the container: 3000, or the host port under host networking (the twin of MION_PROBE_PATH, passed via -e by scripts/website/site.mjs)'},
  {name: 'MION_PROBE_BODY', scope: 'internal', task: '-', desc: 'JSON body the website smoke probe POSTs; empty means GET (the twin of MION_PROBE_PATH, passed via -e by scripts/website/site.mjs)'},
  {name: 'MION_CFGFAIL_DIR', scope: 'internal', task: '-', desc: "Config dir the re-exec'd child of ts-go-runtypes/pkg/cli/config_test.go reads. The test proves a config failure exits non-zero, which only a real child process can show, so the parent hands it the fixture dir this way"},
  {name: 'MION_PPROFEXIT_DIR', scope: 'internal', task: '-', desc: "Project dir the re-exec'd child of ts-go-runtypes/pkg/cli/profiling_test.go compiles, proving a compile that exits 1 still writes its CPU profile (set by the parent, never by hand)"},
  {name: 'MION_SCRIPTC_CLI_DIR', scope: 'internal', task: '-', desc: "Project dir the re-exec'd child of ts-go-runtypes/pkg/cli/scriptc_test.go compiles with a fake scriptc, proving a scriptc finding fails the compile (set by the parent, never by hand)"},
  {name: 'MION_TEST_PORT', scope: 'internal', task: '-', desc: 'Default port the mion test server entry listens on when the caller names none (read by packages/private-test-server/src/test-server.ts and the e2e mion consumer server; defaults to 8076). Nothing is spawned: the client tests pass their port to startTestServer() directly'},
  {name: 'MION_TEST_SERVER_AUTO_START', scope: 'internal', task: '-', desc: "Set to 'true' to make the test-server entry start a server when the module is IMPORTED. Opt-in: importing it never starts one otherwise. Used by the compiled-server e2e lane and by the middleware-mode e2e spec, which loads the entry through a vite dev server"},

  {name: 'MION_DRIZZLE_DIALECT', scope: 'internal', task: '-', desc: 'Which lane the drizzle-e2e run is (pg | mysql | sqlite | d1 | durable; the last two are the Cloudflare storage drivers, not dialects); read by container/drizzle-e2e/shared/run-suite.mjs, passed in via -e by scripts/release/drizzle-e2e.mjs'},
  {name: 'MION_DRIZZLE_VERSION', scope: 'internal', task: '-', desc: '@mionjs/bin-compiler version the drizzle-e2e lane installs from its verdaccio (the lockstep line; it is what carries the drizzle-migrate translator into the container)'},
  {name: 'MION_DRIZZLE_DIALECT_VERSIONS', scope: 'internal', task: '-', desc: 'JSON map of each @mionjs/drizzle-orm-<dialect>-core version (pg, mysql, sqlite) the drizzle-e2e lane installs; the dialect packages version apart from @mionjs/drizzle-orm. Passed in via -e by scripts/release/drizzle-e2e.mjs'},
  {name: 'MION_DRIZZLE_PKG_VERSION', scope: 'internal', task: '-', desc: '@mionjs/drizzle-orm version the drizzle-e2e lane installs. Its OWN drizzle-aligned line, not the lockstep one, which is why it is a separate variable'},
  {name: 'MION_DRIZZLE_ORM_VERSION', scope: 'internal', task: '-', desc: 'drizzle-orm version the drizzle-e2e lane names in its install, read from drizzle-suites.pin.json. Named explicitly because npm reads the pnpm-installed copy the image bakes as `undefined` and then fails the slim packages optional peer against it'},
  {name: 'MION_DRIZZLE_TYPE_PASS', scope: 'internal', task: '-', desc: "Whether the drizzle-e2e lane runs its type-road pass (1 = yes, the default; 0 = builders road only). Set to 0 by `pnpm miondevx release drizzle-e2e --skip-types`, which halves the suite runs while iterating on the builders half"},
  {name: 'MION_DRIZZLE_IMAGE', scope: 'internal', task: '-', desc: 'The drizzle-e2e.yml job env naming the image a lane pulls: the dialect, or `cloudflare` for the d1 and durable drivers, which share one image'},
  {name: 'MION_DRIZZLE_REGISTRY', scope: 'internal', task: '-', desc: 'Registry the drizzle-e2e lane installs the packages under test from (the in-container verdaccio on 127.0.0.1:4873)'},
  {name: 'MION_DRIZZLE_VERDACCIO_CONFIG', scope: 'internal', task: '-', desc: "verdaccio config path inside a drizzle-e2e container, read by drizzle-serve.sh (default /etc/verdaccio/config.yaml). scripts/release/drizzle-e2e.mjs points it at the bind-mounted /drizzle-src/registry/verdaccio.yaml so a config tweak needs no image rebuild"},
  {name: 'PG_CONNECTION_STRING', scope: 'internal', task: '-', desc: "How drizzle's own pg suite reaches its database. The drizzle-e2e lane sets it to the container's own postgres, which is what makes the lane free of docker-in-docker (the suite falls back to its createDockerDB() helper only when this is unset). Drizzle-owned name, so no MION_ prefix"},
  {name: 'MYSQL_CONNECTION_STRING', scope: 'internal', task: '-', desc: "How drizzle's own mysql suite reaches its database; the mysql twin of PG_CONNECTION_STRING. Drizzle-owned name, so no MION_ prefix"},
  {name: 'SQLITE_DB_PATH', scope: 'internal', task: '-', desc: "The database FILE drizzle's own sqlite suite opens (its own default is :memory:). Drizzle-owned name, so no MION_ prefix"},
  {name: 'MION_DRIZZLE_MINIFLARE_DIR', scope: 'internal', task: '-', desc: "Where miniflare persists the D1 database and the Durable Object SQL storage for one tree of the Cloudflare drizzle-e2e lanes. run-suite.mjs gives the control, builders and types trees one each, which is how those lanes get the isolation the server lanes get from a separate database"},
  {name: 'MION_DRIZZLE_HOME', scope: 'internal', task: '-', desc: "Overrides the drizzle-e2e install root (/drizzle-e2e) for container/drizzle-e2e/shared/runners/durable-worker.mjs, so the Durable Objects harness can be smoke-tested on the host against .cache/drizzle-suites/<tag>-translated with no container"},
  {name: 'MION_DRIZZLE_SHARED', scope: 'internal', task: '-', desc: 'Overrides the mounted shared-assets dir (/drizzle-src) for durable-worker.mjs; the host twin of MION_DRIZZLE_HOME'},

  {name: 'MION_E2E_VERSION', scope: 'internal', task: '-', desc: 'type-system package version the e2e matrix installs (passed into the registry container via -e by scripts/release/e2e.mjs)'},
  {name: 'MION_E2E_REGISTRY', scope: 'internal', task: '-', desc: 'Registry the e2e lanes install the type-system and framework packages from (in-container verdaccio for pre-publish; registry.npmjs.org for the post-publish npm backend; passed into the container via -e by scripts/release/e2e.mjs)'},
  {name: 'MION_E2E_MION_VERSION', scope: 'internal', task: '-', desc: '@mionjs/* version the mion consumer lanes install. Read from the framework packages\' own package.json files (which must agree with each other and with version.json), passed into the container via -e by scripts/release/e2e.mjs'},
  {name: 'MION_E2E_MION_PKGS', scope: 'internal', task: '-', desc: 'Space-separated <name>@<version> install list for the mion consumer lane: the lockstep @mionjs/* packages at MION_E2E_MION_VERSION plus @mionjs/drizzle-orm and the @mionjs/drizzle-orm-*-core packages at their own drizzle-aligned versions (passed into the container via -e by scripts/release/e2e.mjs)'},
  {name: 'MION_E2E_VERDACCIO_CONFIG', scope: 'internal', task: '-', desc: "verdaccio config path inside the e2e registry container, read by e2e-serve.sh (default /etc/verdaccio/config.yaml). scripts/container/image.mjs sets it to /e2e-src/registry/verdaccio.yaml so the repo's config (with the '@mionjs/*' local-only rule) overrides the one baked into the pulled image without a republish"},
  {name: 'MION_AUDIT_ALIGNMENT', scope: 'internal', task: '-', desc: 'Bench mode flag: emit alignment records instead of timing (set by rt bench audit)'},
  {name: 'MION_REPO_ROOT', scope: 'internal', task: '-', desc: 'In-container repo-context mount point (passed via -e)'},
  {name: 'MION_WEBSITE_LAYERS', scope: 'internal', task: '-', desc: "In-container folder of the website layers (/app/site-layers), read by a site's nuxt.config.ts `extends` (passed via -e)"},
  {name: 'MION_WEBSITE_BENCH_DATA', scope: 'internal', task: '-', desc: 'In-container mount of the `benchData` folder from website.config.json, served at /bench-data (passed via -e)'},
  {name: 'MION_AGENT', scope: 'internal', task: '-', desc: 'Agent-mode flag inside the container (passed via -e)'},
  {name: 'MION_AGENT_HEARTBEAT', scope: 'internal', task: '-', desc: 'Agent heartbeat file path inside the container (passed via -e)'},
  {name: 'MION_AGENT_PORT', scope: 'internal', task: '-', desc: 'Port the agent watchdog starts nuxt on inside the container (passed via -e)'},
  {name: 'MION_AGENT_IDLE_SECONDS', scope: 'internal', task: '-', desc: 'Agent idle window inside the container (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_RESULTS_DIR', scope: 'internal', task: '-', desc: 'In-container benchmark results dir (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_ROUND', scope: 'internal', task: '-', desc: 'Which round a competitor process measures; its result goes to results/rounds/ (set by bench.mjs per run)'},
  {name: 'MION_VALIDATION_BENCH_HOST_CPU', scope: 'internal', task: '-', desc: 'Host CPU model captured into env.json (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_REPO_ROOT', scope: 'internal', task: '-', desc: 'Serialization-bench repo root (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_VITE_ROOT', scope: 'internal', task: '-', desc: 'Serialization-bench vite root (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_PACKAGE_ROOT', scope: 'internal', task: '-', desc: 'Serialization-bench marker package root (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_RT_OUTDIR', scope: 'internal', task: '-', desc: 'Serialization-bench resolver output dir (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_BIN', scope: 'internal', task: '-', desc: 'Serialization-bench resolver binary path (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_PLUGIN_ENTRY', scope: 'internal', task: '-', desc: 'Serialization-bench vite plugin entry (passed via -e)'},
  {name: 'MION_EXTRACT_BIN', scope: 'internal', task: '-', desc: 'Serialization-bench fn-body extractor path (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_OUT_DIR', scope: 'internal', task: '-', desc: 'Serialization-bench output dir (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_SSR_NOEXTERNAL', scope: 'internal', task: '-', desc: 'Serialization-bench vite ssr.noExternal list (passed via -e)'},
  {name: 'MION_VALIDATION_BENCH_CACHE_DIR', scope: 'internal', task: '-', desc: "Serialization-bench resolver cache dir / false (passed via -e; forwarded to the binary's MION_CACHE_DIR)"},
];
