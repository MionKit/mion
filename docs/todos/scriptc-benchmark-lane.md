---
type: feature
spec: full-plan
status: blocked
created: 2026-12-02
---

# Add a `mion.scriptc` lane to the server benchmark, with memory as a first-class metric

Part 7 of the native compile plan: [the general plan](../scriptc-native-compile-plan.md), "Work split" item 7.
Paths are from the repo root. `bench/` means `container/mion-bench/`. `driver` means
`scripts/website/bench-data/mion-bench.mjs`. `run.mjs` means `bench/harness/run.mjs`.

**Blocked until** the platform part of the general plan is merged (work split item 5). This spec uses these
things from it, by the names that work gives them:

- the native adapter package `@mionjs/platform-scriptc` and its start function `startScriptcServer`;
- the bench entry `bench/apps/mion/server-scriptc.ts` and `bench/apps/mion/tsconfig.native.json` (the app
  tsconfig with `outDir: "dist/native-src"`), both added by that work;
- the build recipe, three commands, which turn the `bench/apps/mion` routes into ONE executable,
  `dist/server-scriptc`, with the same answers as the `mion` node lane:
  1. `mion compile --emit-mode static --tsconfig tsconfig.native.json` (rewritten sources, typed functions, the
     generated static router, into `dist/native-src`);
  2. the gate: `scriptc coverage dist/native-src/server-scriptc.ts --tier static-only --fail-on blockers` exits 0
     AND the report has no `in dynamic tier` line;
  3. `scriptc build dist/native-src/server-scriptc.ts -o dist/server-scriptc --tier static-only` plus the
     published flags of Plan step 3.

This spec covers only the benchmark side. It does not write the adapter, the recipe or any generated router file.

A native build is fully typed (general plan, "The strict rule"): no `any`, no `unknown`, the gate above always
on. The bench models already are (`bench/shared/models.ts`), and the platform work's test fails the build if
that changes.

## Problem

The goal of the native build is **memory**, not speed. Today the benchmark cannot show it:

- No lane runs a native binary. The harness can only start `node <file>` or `bun <file>`.
- The only memory number on the site is `maxMem`: the highest of a few once-per-second samples, rounded to whole
  MB. A 3 MB server reads "3" next to a 108 MB one, and a short spike between two samples is missed.
- Nothing measures memory at rest, memory after the load, startup time or the size of what you deploy. Those are
  the numbers where a native binary is expected to differ most.

Rough numbers from this investigation (a tiny `node:http` echo server, NOT mion, scriptc 0.4.17, one run each),
only to show the scale the charts must handle:

| | scriptc binary | bun 1.4 | node 26 |
| --- | --- | --- | --- |
| Time to first good response | 3 ms | 24 ms | 50 ms |
| RSS at rest | 2.6 MB | 24.8 MB | 62.6 MB |
| RSS after 26k requests | 3.7 MB | 47.9 MB | 83.3 MB |
| Threads in the process | 1 | 9 to 10 | 7 |
| Executable | 777 KB, dynamic, needs glibc | n/a | n/a |

## How a lane works today

### Defined

- One row per lane in `bench/shared/apps.mjs:19-154`. Fields: `name`, `label`, `family`, `dir`, `entry`, `runtime`,
  `router`, `validation`, `versionOf`, `description`, optional `wire` and `twinOf`.
- `runtime` is both the label the page prints and the command that is spawned.
- The four mion lanes share one project, `dir: 'mion'` (`apps.mjs:20-69`).
- Suites: `bench/shared/suites.mjs:21-45` (hello-world `GET /hello`, light `POST /updateSimpleUser`, heavy
  `POST /updateUser`) and the sweep `suites.mjs:51-58` (heavy route at four sizes).
- mion lanes send a JSON array of arguments, other lanes the bare object (`suites.mjs:16-19`).

### Built

- The image is deps only (`bench/Containerfile:14-20`). One pnpm project per app, each a `COPY` plus install layer
  (`Containerfile:107-151`). No lockfile: every layer runs `pnpm install --no-frozen-lockfile`.
- The driver builds the mion dists on the host (`driver:121-134`), then runs `vite build` inside the container
  (`driver:221-226`, script at `bench/_deps/mion/package.json:5-7`).
- `bench/apps/mion/vite.config.ts:36-43` lists one input per lane. `emptyOutDir: true` (`vite.config.ts:31`) wipes
  `dist/` first.
- `dist/` is mounted read-write from the host so it survives between containers (`driver:152-157`). App sources
  are mounted read-only, file by file (`driver:141-150`). Harness files are mounted ONE BY ONE (`driver:160-165`).
- Workspace packages are mounted into `apps/mion/node_modules` from the list at `driver:67-78`.

### Started and checked

- One `--rm --init` container per round (`driver:214-218`, `driver:232-236`).
- `run.mjs:326-331` runs `spawn(app.runtime, [app.entry])` with `cwd` = the app dir, `MION_BENCH_PORT` and
  `NODE_ENV=production`.
- Ready = a TCP connect works, polled every 100 ms for up to 30 s (`run.mjs:76-88`). A server that exits first is
  reported as itself (`run.mjs:337-344`).
- Correctness gate, before any load:
  - `verify` (`run.mjs:97-129`): one real request, HTTP 2xx, JSON, mion envelope keyed by route id, the id sent
    comes back.
  - `verifyRejects` (`run.mjs:141-152`): the same body with the id replaced by the string `"not-a-number"`
    (`bench/harness/wire.mjs:27`) must get a non-2xx answer. Skipped for `/hello`.
- Stop: `server.kill('SIGTERM')`, no wait (`run.mjs:442`). The `--init` container reaps what is left.

### Measured

- Warm-up load, then the measured load, both with wrk (`run.mjs:356-362`, `run.mjs:228-294`).
- Any non-2xx or socket error in the measured window fails the round and deletes its record (`run.mjs:424-439`).
- Rounds: 4 of 5 s, 3 of 10 s for the 4 MB size, 2 s warm-up, server restarted every round
  (`bench/shared/rounds.mjs:17-25`). The driver merges rounds into the median (`rounds.mjs:73-107`, `driver:242-275`).

### What a record holds today

`run.mjs:372-415`. Per round:

| Field | What | Reaches the site |
| --- | --- | --- |
| `requests`, `latency`, `throughput` | from wrk | yes |
| `maxMem`, `memSeries`, `maxCpu`, `cpuSeries` | `pidusage` on the ONE server pid, every second, measured window only (`run.mjs:183-206`) | `maxMem`, `maxCpu` drawn. `memSeries` is copied (`scripts/website/bench-data/gen-servers-docs.mjs:56`) but no component reads it |
| `peakRss` | `VmHWM` of the server pid, bytes, read once after the load (`run.mjs:368`, `bench/harness/gc-trace.mjs:88-97`). Counts from process start, so it includes startup and warm-up | no: `toRow` drops it (`gen-servers-docs.mjs:37-60`). Only `gcprobe` prints it (`driver:390-400`) |
| `gc` | V8 trace, node only, only with `--gc` (`run.mjs:320`) | no |
| `version`, `runtimeVersion`, `runtime` | `run.mjs:160-180`. `runtimeVersion` knows node and bun only | yes |
| `bytes`, `rounds`, `spread`, `env` | body bytes, per-round rates, machine | yes |

Not recorded anywhere: startup time, memory at rest, memory after the load, artifact size, child processes.

### Rendered

- `gen-servers-docs.mjs` writes `container/website/site-layers/mion-io/public/bench-data/servers-<suite>/index.json`
  (git-ignored, `container/website/.gitignore:57`).
- `container/website/site-layers/shared/app/components/content/ServerBenchBars.vue` draws one metric per chart. Its
  metric list is `ServerBenchBars.vue:27-34`. A row with no number for the metric is silently left out
  (`ServerBenchBars.vue:81`).
- `HomeBenchTable.vue:39-45` shows the five fastest rows by requests per second.
- Pages: `container/website/content/03.benchmarks/02.rpc/01.hello-world.md` to `04.payload-sizes.md`, the intro
  `03.benchmarks/01.introduction/01.mion-benchmarks.md:51-76`, the root `content/index.md:114` and
  `content/01.rpc/01.introduction/01.about-mion-rpc.md:234`.
- Deploy gate: `scripts/website/check-static.mjs:313-367` checks rows and rounds. It does not check metric names.
- A failed lane fails the whole website benchmark run (`driver:361-368`), and so the deploy.

## Findings from this investigation

Each was checked by running scriptc 0.4.17 on Linux x64 in a scratch folder.

1. **The linker must be clang.** scriptc's toolchain file says `linker = clang`. With `SCRIPTC_LINKER=gcc` or `cc`
   the link fails: `unrecognized command-line option '-target'`. With no linker: `SC3004 spawnSync ... ENOENT`.
2. **The install needs its postinstall script.** `scriptc@0.4.17` has
   `"postinstall": "node scripts/install-native.mjs"`. It copies the native CLI into `node_modules/scriptc/bin` and
   writes a toolchain file with relative paths. The bench policy blocks all install scripts except esbuild
   (`bench/_deps/pnpm-workspace.yaml:8-9`).
3. **It is big.** x64: `@scriptc/cli-linux-x64-gnu` 201 MB, `@scriptc/runtime-linux-x64-gnu` 281 MB,
   `@scriptc/llvm-linux-x64-gnu` 60 MB, plus a 106 MB copy of the CLI made by the postinstall. About 650 MB.
   arm64 packages exist and are about the same size.
4. **It is too new for the release-age rule.** 0.4.17 was published 2026-11-26. The bench policy refuses versions
   younger than 30 days (`_deps/pnpm-workspace.yaml:13`). Every `@scriptc/*` package has the same date.
5. **Versions are exact all the way down.** `scriptc` pins its platform packages exactly, and those pin llvm and
   runtime exactly. So one exact pin in a manifest fixes the whole toolchain even with no lockfile.
6. **Build flags that matter**: `--optimization <release|dev|speed>` (default `release`), `--strip`,
   `--no-keep-llvm` (default keeps a `.ll` file beside the output), `--define process.env.NAME=value`.
   `--static` is refused for any program that uses `node:http` on glibc.
7. **Temp files go beside the output.** scriptc makes `.scriptc-native-XXXX/` in the folder of `-o`. That folder
   must be writable.
8. **The binary is a plain process**: one thread, no children, reads `process.env`, exits on SIGTERM in about 7 ms.
   The harness stop step needs no change.
9. **Startup needs a fine clock.** The 100 ms readiness poll (`run.mjs:85`) cannot time a 3 ms start. A raw socket
   poll every 1 ms gave stable numbers (table above). Node's `fetch` added 60 to 180 ms of its own on first use.
10. **The current reject check cannot prove mion validates.** `"not-a-number"` in a number slot is a wrong
    layout: natively scriptc's typed parse refuses it before any mion validator runs (general plan,
    "`JSON.parse(x) as T`"), and the static router answers error type `typed-parse-error`, status 422. The node
    lanes answer `validation-error` for the same body. So a native lane that skipped every mion validator would
    still pass `verifyRejects`.
11. Stale text found on the way, fixed in this work (see Docs): the `gcprobe --lanes` help says
    `default mion,mion.bun` (`scripts/lib/devx-registry.mjs:291`) but the code default has three lanes (`driver:386`).
    `bench/README.md:134` and `Containerfile:86` say "three of the ten lanes". `SETUP.md:194` says the sweep is
    "mion adapters only". `docs/WEBSITE-DOCGEN.md:36` names `servers-hello-world` for the home table, the page
    uses `servers-heavy-validation`.

## Plan

### 1. Lane row for a self-running executable

`bench/shared/apps.mjs`, after `mion.compact`:

```js
{
  name: 'mion.scriptc',
  label: 'mion.scriptc',
  family: 'mion',
  dir: 'mion',
  entry: 'dist/server-scriptc', // the executable itself
  runtime: 'scriptc', // label only
  native: true, // spawn the entry, not `<runtime> <entry>`
  buildInfo: 'dist/server-scriptc.build.json',
  experimental: true,
  router: true,
  validation: true,
  versionOf: '@mionjs/platform-scriptc',
  wrongLayoutError: 'typed-parse-error', // what the wrong-type reject check must get back, see step 6
  description: 'mion compiled to a native binary by scriptc (experimental), automatic validation and serialization',
}
```

- Add to the header comment (`apps.mjs:8-17`) what `native`, `buildInfo`, `experimental` and `wrongLayoutError`
  mean. `wrongLayoutError` is optional: a mion family row without it expects `validation-error`. Check each
  existing mion lane once (the compact one decodes another wire) and write the name it really answers into its
  row when it is not that default.
- Add `export function serverCommand(app, appDir, {traceGc = false} = {})` in the same file. Pure. Returns
  `{command, args}`: native gives `{command: join(appDir, app.entry), args: []}`, others give today's
  `{command: app.runtime, args: traceGc ? ['--trace-gc-nvp', app.entry] : [app.entry]}`.
- `family: 'mion'` keeps the mion wire and the envelope check (`suites.mjs:16-19`, `run.mjs:115`).
- Not a `twinOf` lane: it is drawn on every chart like `mion.bun`.

### 2. Image: scriptc and clang

`bench/Containerfile` and `bench/_deps/`:

- New manifest `bench/_deps/scriptc/package.json`: private, `"type": "module"`, one dependency `"scriptc"` pinned
  to the SAME exact version as the scriptc folder of the platform work
  (`container/native-e2e/_deps/scriptc/package.json`). Two manifests, because the bench image installs from its
  own `_deps/` tree; one version, held equal by a contract test (Tests). Exact pin per `packages/AGENTS.md`
  ("All dependencies exact-pinned") and `savePrefix: ''` (`_deps/pnpm-workspace.yaml:22`).
- `bench/_deps/pnpm-workspace.yaml:8-9`: add `scriptc: true` to `allowBuilds`, with a comment like the esbuild
  one: its postinstall copies the native CLI of this platform, no download (finding 2).
- Release age (finding 4): if the pinned version is younger than 30 days on the day of the image build, add
  `scriptc@<v>` and each resolved `@scriptc/*@<v>` to `minimumReleaseAgeExclude` with a dated comment, the same
  form as `_deps/pnpm-workspace.yaml:14-16`. If it is older, add nothing.
- New Containerfile layers, placed after the wrk layer (`Containerfile:94-97`) and before the harness layer
  (`Containerfile:107`), so a framework bump never rebuilds 650 MB:
  1. `apt-get install -y --no-install-recommends clang`, then `clang --version`. Same shape as the wrk layer.
     A comment says why clang and not the gcc already in the base (finding 1).
  2. `COPY _deps/pnpm-workspace.yaml _deps/.npmrc /mion-bench/tools/scriptc/`,
     `COPY _deps/scriptc/package.json ...`, `pnpm install --no-frozen-lockfile`, then
     `/mion-bench/tools/scriptc/node_modules/.bin/scriptc --version` so a broken install fails the image build.
  3. `ENV PATH=/mion-bench/tools/scriptc/node_modules/.bin:$PATH`.
- `tools/`, not `apps/`: it is a build tool, not a lane. The mion app project stays small and cached on its own.
- Nothing else to do for the deps hash: it already covers the Containerfile and every file under `_deps/`
  (`scripts/container/image.mjs:312-336`).
- Runs stay offline: the toolchain is baked, and scriptc needed no network to build in the probe.
- Image size: record the size before and after (`podman image inspect --format '{{.Size}}'`) in the PR text.
  Expect about +650 MB per arch for scriptc plus clang.
- The image must be built for both arches and pushed BEFORE the PR merges: the deploy pulls it and never builds it
  (`.github/workflows/website-deploy.yml:147-152`, `container/AGENTS.md:15-18`, `container/AGENTS.md:36-47`).

### 3. Build step and its order

- `driver:67-78`: add `@mionjs/platform-scriptc` to `MION_PACKAGES` so it is mounted and `resolveVersion`
  (`run.mjs:160-167`) can read its version. `driver:141-150`: mount `server-scriptc.ts` and
  `tsconfig.native.json` with the other app sources.
- New `bench/harness/build-native.mjs` (runs in the container, mounted like the other harness files, see step 9):
  1. runs the three recipe commands of the platform work, in `apps/mion`: `mion compile --emit-mode static
     --tsconfig tsconfig.native.json`, the gate on `dist/native-src/server-scriptc.ts` (non-zero exit OR an
     `in dynamic tier` line in the report fails the build, with the report printed), then `scriptc build … -o
     dist/server-scriptc`. `mion compile` is the devtools CLI the vite build already uses in the container;
     check its Go binary is reachable there the same way.
  2. runs `scriptc --version` and `clang --version`,
  3. writes `apps/mion/dist/server-scriptc.build.json`:
     `{compiler: 'scriptc', version, flags: [...], linker, bytes}`. `flags` are the exact options passed to
     `scriptc build`. `bytes` is the size of the executable.
  The platform work has a host command that runs the same three steps (`pnpm miondevx native build`). It is not
  in the image, so this file repeats them. A contract test keeps the two flag lists equal (Tests).
- Flags for published numbers: `--tier static-only` (always, it is the strict rule), `--optimization release`
  (the scriptc default, what a user gets), `--no-keep-llvm`, no `--strip`. Whatever is used is read from `flags`
  and printed, never typed into a page.
- `driver:221-226` `buildMionApp`: after the vite build succeeds, run `node harness/build-native.mjs` in a second
  container call and `die` with its own message on failure. Order matters: vite empties `dist/` first
  (`vite.config.ts:31`), so the native build must come second, and `dist/native-src` is rebuilt each time. Every
  command that measures already calls
  `buildMionApp` (`driver:281`, `292`, `305`, `325`, `363`, `508`, `573`), so the binary is always fresh.
- `dist/` is already writable, git-ignored (`bench/.gitignore:3`) and removed by `clean` (`driver:538-542`).
  scriptc's temp folder lands there too (finding 7).
- The entry must be an ES module and the tsconfig strict: both already true (`_deps/mion/package.json:4`,
  `bench/apps/mion/tsconfig.json:6`).
- The binary must read `MION_BENCH_PORT` and accept 10 MB bodies like the other entries
  (`bench/apps/mion/config.ts:5`, `config.ts:11`), or the sweep fails at 4 MB. `server-scriptc.ts` imports the
  same `config.ts` and passes both to `startScriptcServer({port, maxBodySize})`.

### 4. Harness: spawn, version, ready, stop

`run.mjs`:

- `run.mjs:326`: `const {command, args} = serverCommand(app, appDir, {traceGc})`, then `spawn(command, args, ...)`.
  `traceGc` stays node only (`run.mjs:320`), so the native lane gets no V8 flag.
- Before spawning a native lane: if the entry or the build info file is missing, throw
  `mion.scriptc: dist/server-scriptc is missing, run 'pnpm miondevx bench servers build'`.
- `run.mjs:173-180` `runtimeVersion`: move to a pure `runtimeVersionOf(app, {nodeVersion, exec, readJson})` in
  `apps.mjs`. Native lanes return `build.version` from the build info file. node and bun keep today's logic.
- Ready check: replaced by the startup timer of step 5. The "exited during startup" race stays (`run.mjs:337-344`).
- Stop: unchanged (finding 8).
- Record (`run.mjs:372-415`): add `experimental: app.experimental`, `build` (the build info object, native lanes
  only) and the fields of step 5.

### 5. Memory, startup and size for ALL lanes

Same code path for every lane. No lane-specific measuring.

New pure module `bench/harness/process-stats.mjs` (reader injected, like `readPeakRss` today):

- `readStatus(pid, readFile)`: parses `/proc/<pid>/status` into `{rss, peak, threads}` from `VmRSS`, `VmHWM`
  (kB to bytes) and `Threads`. `null` when the file is gone.
- `processTree(pid, readFile)`: the pid plus every descendant, walking `/proc/<pid>/task/<tid>/children`.
- `treeStats(pid, readFile)`: `{rss, peak, processes, threads}`. `rss` and `peak` are sums over the tree.
  A summed `peak` is an upper bound when there is more than one process (the peaks may not happen together).
  Say so in a comment. No lane forks today, so `processes` is 1 everywhere, and the record proves it.
- Move `readPeakRss` out of `gc-trace.mjs:84-97` into this file. Update `run.mjs:25` and
  `packages/devtools/test/gc-trace.test.ts:10`. `gc-trace.mjs` keeps only the GC trace.

New pure module `bench/harness/startup.mjs`:

- `firstResponse({host, port, path: '/hello', startedAt, timeoutMs: 30000, isExited})`: opens a raw socket every
  1 ms, sends `GET /hello HTTP/1.1` with `Connection: close`, resolves with the milliseconds since `startedAt`
  when the status line is 2xx. Every lane serves `/hello` (it is the hello-world suite). Throws on timeout or when
  `isExited()` turns true. Uses `process.hrtime.bigint()`, never `fetch` (finding 9).

One round, in order (`run.mjs` main):

| Step | Field | How |
| --- | --- | --- |
| spawn, then `firstResponse` | `startupMs` | spawn to first 2xx on `GET /hello`, replaces `waitForPort` |
| wait 100 ms | `idleRss` | `treeStats().rss`, before any body is sent |
| `verify`, both reject checks | | step 6 |
| warm-up, measured load | `maxMem`, `maxCpu`, wrk numbers | unchanged |
| right after the load | `peakRss`, `processes`, `serverThreads` | `treeStats()`: `peak`, `processes`, `threads`. `peakRss` keeps its name and unit |
| wait 500 ms | `afterRss` | `treeStats().rss` |
| stat files | `artifact` | below |

- Both waits are named constants at the top of `run.mjs` with a one-line why. Cost: 0.6 s per round, about 3
  minutes on a full website run.
- `idleRss` and `startupMs` do not depend on the suite. They are still measured every round and each dataset
  publishes its own median.
- `artifact: {appBytes, runtimeBytes}`, bytes of what you ship to run the lane:
  - native lane: `appBytes` = the executable, `runtimeBytes` = 0. It still needs the system C library.
  - other mion lanes: `appBytes` = the entry bundle plus every chunk it imports inside `dist/`
    (`vite.config.ts:44` names them), plus any native addon file the lane loads. `runtimeBytes` = the `node` or
    `bun` binary (`process.execPath`, `which bun`).
  - competitor lanes: `artifact` left out. Their app is a `node_modules` tree, and adding it up would compare
    package layout, not servers.
  - The import walk is a pure helper `bundleBytes(entry, readFile, sizeOf)` in `process-stats.mjs`.

`bench/shared/rounds.mjs:73-107` `mergeRounds`: median of `startupMs`, `idleRss`, `afterRss`, each `null` unless
every round has it, the same rule as `peakRss` at `rounds.mjs:92`. `artifact`, `build`, `experimental`,
`processes`, `serverThreads` are copied from the typical round (`rounds.mjs:84`).

`bench/aggregate.mjs:29-38`: add `Peak (MB)`, `Idle (MB)`, `Startup (ms)` columns and print memory with one
decimal. The compare table (`aggregate.mjs:78-104`) gets peak before and after.

`gcprobe` needs no change: `--lanes mion.scriptc` already works like a bun lane, peak memory and rate only
(`driver:390-400`). Different job: `gcprobe` compares two builds of mion, these metrics compare servers.

### 6. Correctness gate that proves the mion validators run

Finding 10. There are two reject checks, and each has a known answer per lane:

| Check | Body | Node and bun mion lanes | `mion.scriptc` |
| --- | --- | --- | --- |
| wrong type (`verifyRejects`, exists today) | the id replaced by `"not-a-number"`: a wrong layout | 422, `x-rpc-error: validation-error` | 422, `x-rpc-error: typed-parse-error`: the native typed parse refused it. This is the accepted difference from Node of every native build |
| wrong value (new) | a value of the right JSON kind that the model does not allow: a wrong literal, an invalid date | 422, `x-rpc-error: validation-error` | 422, `x-rpc-error: validation-error`: only a mion validator can refuse it |

- `verifyRejects` keeps "any non-2xx" for competitor lanes. For a mion family lane it also reads the
  `x-rpc-error` response header and compares it with the lane's `wrongLayoutError` (default `validation-error`).
  So a native lane that stopped using the typed parse, or a node lane that started to answer differently, fails
  the gate with both names printed.
- The new check, below, is the one that proves the validators run.

- `bench/harness/wire.mjs`: `wrongValueBody(body, token, replacement)`. Replaces one exact string token. Throws
  when the token is missing or appears twice, like `bodyTemplate` (`wire.mjs:15-24`). Works on plain and compact
  bodies because it cuts on the value, not on a key.
- `bench/shared/suites.mjs`: an optional `wrongValue` per suite.
  - heavy and the sweep: `{token: '"user"', replacement: '"not-a-role"', lanes: 'all'}`. `role` is a literal union
    in every lane's schema (`bench/shared/models.ts:25`, `bench/shared/zod-schemas.mjs:74`,
    `bench/apps/fastify/server.mjs:61`, `bench/apps/elysia/server-bun.mjs:44`).
  - light: `{token: '"2024-01-15T10:30:00.000Z"', replacement: '"not-a-date"', lanes: 'mion'}`. Only the mion
    family is asked: fastify and elysia treat dates as plain strings (`fastify/server.mjs:98`,
    `elysia/server-bun.mjs:65`). mion rejects an invalid Date
    (`ts-go-runtypes/pkg/cachegen/typefunctions/validate.go:416-420`).
- `run.mjs`: `verifyRejectsWrongValue(app, suite, sample)` after `verifyRejects` (`run.mjs:352`). A 2xx answer
  throws `<app>: accepted a value its model does not allow (...)`. For a mion family lane the `x-rpc-error`
  header must be `validation-error`, on every lane, native included: any other type throws too. Update the log
  line at `run.mjs:353`.
- Why this proves it for the native lane: scriptc's typed parse accepts any string for a literal union and for a
  date (general plan, "NOT checked"), so it cannot answer `typed-parse-error` here. Only the mion validator can
  refuse these two bodies, and its answer is `validation-error`, the same bytes as the node lane.
- The expected error names live in one pure helper, `expectedRejects(app)` in `apps.mjs`, so the table above is
  tested on the host.
- The lane must pass all four suites to be published. No per-suite skip.

### 7. Site data

`scripts/website/bench-data/gen-servers-docs.mjs:37-60` `toRow`. New row fields, named apart from the record's
because the unit changes:

| Row field | From | Unit |
| --- | --- | --- |
| `peakMem` | `peakRss` | MB, one decimal |
| `idleMem` | `idleRss` | MB, one decimal |
| `afterMem` | `afterRss` | MB, one decimal |
| `startup` | `startupMs` | ms, one decimal |
| `artifactSize` | `artifact.appBytes + artifact.runtimeBytes` | bytes, `null` without `artifact` |
| `build` | `build` | `{compiler, version, flags}` or `null` |
| `experimental` | `experimental` | boolean |

- `maxMem` rounds to one decimal too (`gen-servers-docs.mjs:52`), so a small server does not read as a whole MB.
- Drop `memSeries` from the row (`gen-servers-docs.mjs:56`): nothing reads it. No test reads it off a row
  (`packages/devtools/test/mion-bench-rounds.test.ts:182` checks the merged record, which keeps it).

### 8. Site components and the deploy gate

- Move the metric table out of `ServerBenchBars.vue:27-34` into
  `container/website/site-layers/shared/app/utils/serverBenchRows.js` as `SERVER_METRICS` (plain JS, host tests
  and the gate can import it, see `serverBenchRows.js:2`). Add: `peakMem` "Peak memory", `idleMem` "Memory at
  rest", `afterMem` "Memory after load" (MB, lower is better, 1 digit), `startup` "Startup time" (ms, lower, 1
  digit), `artifactSize` "Deployable size" (bytes, lower). `maxMem` gets 1 digit.
- `ServerBenchBars.vue`: `MetricKey` (`:9`) and `Row` (`:36-56`) from the shared table. `detail()` (`:96-103`)
  adds `experimental` when the row says so. `about()` (`:107-108`) adds `Built with scriptc build <flags>.` from
  `row.build`. `artifactSize` formats like `bytes` (`:88-91`).
- `HomeBenchTable.vue:39-45`: leave experimental rows out of the home summary. Add `hideExperimental(rows)` next to
  `visibleRows` in `serverBenchRows.js` and use it there only.
- `scripts/website/check-static.mjs`:
  - a chart whose `metric` is not in `SERVER_METRICS` fails (today a typo renders "not generated yet", `:93-97`,
    `:423-427`),
  - new `metricProblem(rows, metric)` next to `roundsProblem` (`:313-323`): for every metric a page draws, every
    visible row must have a number, except `artifactSize`, which only mion family rows must have. This is what
    stops a lane from vanishing from a memory chart (`ServerBenchBars.vue:81`).
- `container/website/site-layers/shared/app/components/AGENTS.md`: one line on the shared metric table and the
  experimental filter.

### 9. Mounts and small fixes

- `driver:160-165`: mount `harness/process-stats.mjs`, `harness/startup.mjs` and `harness/build-native.mjs`. A
  harness file that is not mounted does not exist in the container.
- `bench/README.md` "Adding an app" and the contract tests assume a lane entry is a source file or a vite bundle.
  Both get the native case (Tests).
- Finding 11: fix the four stale lines in the same PR.

## Tests

All in `packages/devtools/test/`, project `devtools-core` (`*.test.ts`, no plugin). `run.mjs` cannot be imported
on the host (it runs `main()` and imports `pidusage`), so every new rule lives in a pure module and is tested there.

- New `mion-bench-process-stats.test.ts`:
  - `readStatus`: real-looking status text gives bytes and threads, a missing file gives `null`, a missing field
    gives `null` for that field. Move the three `readPeakRss` cases from `gc-trace.test.ts:93-110` here.
  - `processTree` and `treeStats` with a fake `/proc`: one process, a parent with two children, a child that
    exits between the list and the read (skipped, no throw).
  - `bundleBytes`: entry plus two chunks, a shared chunk counted once, an import outside `dist/` ignored.
- New `mion-bench-startup.test.ts`: `firstResponse` against a real local `node:http` server that starts
  listening after 50 ms (result is at least 50 ms and well under the timeout), a server that answers 500 first and
  200 later, a timeout, and `isExited` turning true.
- `mion-bench-wire.test.ts`:
  - `wrongValueBody` on the plain, mion and compact bodies of both models, the missing token and the doubled token.
  - each suite's `wrongValue` token is found exactly once in a freshly built body (so a payload edit cannot
    silently turn the check off).
  - the zod schemas of `bench/shared/zod-schemas.mjs` reject the heavy wrong-value body (the file already loads
    them, `mion-bench-wire.test.ts:154-170`).
  - `toRow` (`:98-119`): the new fields, MB rounding with one decimal, `artifactSize` `null` without `artifact`,
    no `memSeries`.
- `mion-bench-rounds.test.ts`:
  - `round()` fixture (`:142-158`) gains the new fields.
  - `mergeRounds` (`:160-199`): medians of `startupMs`, `idleRss`, `afterRss`, and `null` when one round lacks it.
  - `metricProblem` beside the `roundsProblem` cases (`:201-218`): a row with no `peakMem` is named, a competitor
    row with no `artifactSize` is fine, an unknown metric is named.
- New cases for `expectedRejects`: a node mion lane expects `validation-error` twice, the native lane expects
  `typed-parse-error` then `validation-error`, a competitor lane expects no error name.
- New cases for `serverCommand` and `runtimeVersionOf` (same file as the other `apps.mjs` cases,
  `mion-bench-wire.test.ts:84-96`): node, bun, node with the GC flag, native (absolute path, no args, version from
  the build info, `null` when the file is missing).
- `repo-contracts.test.ts`, block "mion server benchmarks stay wired end to end" (`:1568`):
  - `:1609-1617` today requires every mion entry to match `dist/<name>.mjs` and be a vite input. Split it: native
    lanes are checked against `build-native.mjs` instead (it names the same output path and build info path).
  - new: `_deps/scriptc/package.json` exists, pins `scriptc` to an exact `x.y.z`, has its `COPY` and install layer
    in the Containerfile, `allowBuilds` lists `scriptc`, and the Containerfile installs `clang`. Model: the
    harness and wrk cases at `:1635-1649`.
  - new: the three new harness files are mounted by the driver. Model: `:1651-1657`.
  - new: `build-native.mjs` runs after the vite build in `buildMionApp` (index of the two calls in the driver text).
  - new: every native lane has `runtime`, `buildInfo`, `experimental` and `wrongLayoutError`, and its
    `versionOf` is in `MION_PACKAGES`.
  - new: the scriptc version in `bench/_deps/scriptc/package.json` equals the one in
    `container/native-e2e/_deps/scriptc/package.json`.
  - new: `build-native.mjs` runs the gate before `scriptc build`, passes `--tier static-only` to both, names no
    `--fail-on dynamic` flag, and its build flags equal the ones the host native build command uses.
  - new: both reject checks sit before the first `load(` call in `run.mjs`. Model: the gate-order case at
    `:2015-2026`.
  - `:1721-1731`: `HomeBenchTable` uses `hideExperimental`.
- In the container, not in `pnpm test` (it needs the image): `pnpm miondevx bench servers one mion.scriptc --quick`
  and `pnpm miondevx bench servers sweep mion.scriptc --quick` both pass the gate. Then break it on purpose once:
  point the lane at a hand-made binary that does the typed parse and calls the handler with no validator, and
  see the wrong-type check still pass and the wrong-value check fail the round. Write the result in the PR text.

## Docs

Website pages must not use the words "lane", "honest", "pin", "carry" or "land"
(`.agents/docs/website-writing.md`). Say "server" or "row". No hand-written numbers or versions on a page
(`repo-contracts.test.ts:2028-2040`): versions and flags come from the data.

- `container/website/content/03.benchmarks/02.rpc/01.hello-world.md`: existing chart list. "Max Memory" (`:23-25`)
  becomes "Peak Memory" (`metric="peakMem"`). New charts under it: "Memory at Rest" (`idleMem`), "Memory After
  Load" (`afterMem`), "Startup Time" (`startup`), "Deployable Size" (`artifactSize`). This page holds the three
  that do not depend on the request.
- `02.light-validation.md` and `03.heavy-validation.md`: existing chart list. "Max Memory" (`:23-25` in both)
  becomes "Peak Memory", plus "Memory After Load".
- `04.payload-sizes.md`: one "Peak memory" chart per size, under each requests chart (`:15`, `:25`, `:35`, `:45`).
- New page `container/website/content/03.benchmarks/02.rpc/05.native-binary.md`, title "Native Binary". It is a
  new job no page covers: what the `mion.scriptc` row is. Sections:
  - what it is: the same routes compiled to one executable with scriptc, no JavaScript engine, experimental;
  - what it validates: the mion validators run on every request, on top of the compiler's own typed parse. A
    body with the wrong layout is refused by the typed parse and answered with its own error type, where the
    other servers answer a validation error;
  - fully typed: the build refuses any `any` or `unknown`, so nothing in the binary runs in the compiler's slow
    tier;
  - how memory and startup are measured: the five numbers of Plan step 5 in one table, measured the same way for
    every server;
  - limits: Linux, needs the system C library, one thread, scriptc is experimental, default optimization (the
    flags are shown in the row's tooltip).
  Each of the four pages above links to it once.
- `03.benchmarks/01.introduction/01.mion-benchmarks.md`: existing section "RPC: requests per second" (`:54`) names
  the servers, no change unless the native row should be named. Existing section "RPC: max memory" (`:66-76`):
  title, text and `metric` move to peak memory.
- `container/mion-bench/README.md`: intro lane list (`:5-7`), "What runs where" table (`:38-43`: scriptc and clang
  in the image, the native build), new section for the native lane (row fields, build order, build info file),
  "Correctness comes before speed" (`:84-97`: the wrong-value check), a new "What is measured" table with the
  five numbers and how each is read, "Comparing memory: gcprobe" (`:196-236`: one line on how it differs),
  "Adding an app" (`:269-275`), and the lane count at `:134`.
- `container/mion-bench/Containerfile:86`: the lane count in the wrk comment.
- `container/AGENTS.md:92-93`: add the native lane to the list of what `mion-bench` measures.
- `SETUP.md:172` (image content), `:193` (lane names), `:194` (the sweep runs every app).
- `docs/WEBSITE-DOCGEN.md:36`: the home table dataset name.
- `scripts/lib/devx-registry.mjs:291`: the `--lanes` default text. `:295`: the `build` summary names the native
  build too.
- `docs/scriptc-native-compile-plan.md`: mark item 7 done and replace the rough "Measured" table with a pointer
  to the published charts.
- No new env var, so `.agents/docs/env-vars.md`, `scripts/lib/env.mjs` and `.env.sample` do not change.

Could go stale once this merges: the "Measured" table of the general plan, and any text that says the benchmark
runs on node and bun only.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Not a candidate. No parser, codec or generated code is added. The new helpers are two string cuts and a `/proc`
reader, and table tests cover their whole input space. The correctness gate itself is the oracle for the lane:
it compares the binary's answers with what the node lane must answer.

## Open questions

Each has a recommended answer. The plan follows the recommendation.

1. **Should a failing native lane fail the website deploy?** Today any failed lane does (`driver:367`).
   Recommended: yes, no special case. The compiler version is fixed in the image, so only a mion change can break
   it, and a row that goes missing without noise is what the contract tests exist to stop.
2. **Keep "Max memory" (`maxMem`) on the pages?** Recommended: no. Draw `peakMem` (the kernel's own high-water
   mark) and keep `maxMem` only in the harness record and the console table.
3. **Show the native row on the home page summary?** With the rough numbers it could be the top row.
   Recommended: no while it is experimental (`hideExperimental`). It shows on every benchmark page.
4. **`--optimization release` or `speed` for the published numbers?** Recommended: `release`, the default a user
   gets. `speed` makes a bigger binary and can be tried later as a twin row.
5. **`allowBuilds: scriptc` or an explicit `RUN node node_modules/scriptc/scripts/install-native.mjs`?**
   Recommended: `allowBuilds`, the way the file already lets esbuild run (`_deps/pnpm-workspace.yaml:7-9`).
6. **Artifact size for competitors?** Recommended: leave it out, mion family only (Plan step 5).
7. **Own "Native Binary" page, or a note on each page?** Recommended: own page, the fairness notes are said once.
8. **Is clang in the base image?** Not checked (the image was not pulled). The plan installs it either way and
   prints its version.
9. **Entry file and recipe names.** Settled with the platform work: entry `server-scriptc.ts`, tsconfig
   `tsconfig.native.json`, outDir `dist/native-src`, binary `dist/server-scriptc`, adapter
   `@mionjs/platform-scriptc`, start function `startScriptcServer`. If that work lands with other names, use its
   names in the lane row, `build-native.mjs` and the tests.
10. **Settle times (100 ms, 500 ms).** Recommended: start with these, look at the spread of `idleRss` and
    `afterRss` across rounds on the first full run, raise only if they move more than the 10% tolerance.

## Out of scope

- The native adapter, the build recipe, the generated router files and the `scriptc coverage` CI gate.
- Bun precompiled binaries, the compact wire on the native lane, batches, `GET ?data=` bodies.
- Making the binary faster or smaller: profile-guided builds, `--target-cpu`, `--strip`, a musl static build.
- Removing `typeof` checks the typed parse already did.
- A memory split beyond RSS (anonymous against file pages, PSS, cgroup numbers).
- Enforcing a tolerance on the memory or startup numbers.
- Running the native lane on macOS or Windows.
- Changing how `gcprobe` works.

## Done when

- `pnpm miondevx bench servers` runs `mion.scriptc` through hello-world, light and heavy validation, and
  `bench servers sweep` through all four sizes, with zero failed requests.
- The lane passes `verify`, the wrong-type reject check (answered `typed-parse-error`) and the wrong-value
  reject check (answered `validation-error`), and the on-purpose broken build fails the wrong-value check.
- The binary is built only after the gate passed: `--tier static-only --fail-on blockers`, no `in dynamic tier`
  line.
- Every lane's record holds `startupMs`, `idleRss`, `peakRss`, `afterRss`, `processes` and `serverThreads`, and
  the mion lanes hold `artifact`. The native lane's record holds `build` with the `scriptc --version` text and
  the exact flags.
- The site rows hold the new fields, the pages draw them, and `pnpm miondevx website check --static` fails on an
  unknown metric or a row with no number.
- The image has scriptc at one exact version and clang, builds for amd64 and arm64, is pushed, and the PR text
  gives its size before and after.
- The new unit tests and contract tests pass, and `pnpm run lint` is clean.
- The docs listed above are updated, with the fairness notes on the "Native Binary" page.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
