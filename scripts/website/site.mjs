// site.mjs — RUN the isolated (podman) docs-website environment. Port of the former
// scripts/website/site.sh. The image lifecycle lives in scripts/container/image.mjs
// (imported here for `ensure`); this module only RUNS the site in that shared image.
//
// The site folder (app/ content/ public/ server/ + config) and the layers (mion's, plus another site's own)
// are bind-mounted so edits hot-reload; node_modules come from the image. You cannot run
// the site on the host.
//
// WHICH site: the `website.config.json` found by walking up from the working directory, else
// this checkout's own (site-config.mjs). Build output lands at `<site>/.output`.
//
// Commands: dev [--isAgent] | build | generate | smoke | verify-docs | shell.
// TTY commands (dev/build/generate/shell) run podman with stdio inherited so SIGINT
// (Ctrl-C) reaches the container via the shared process group and --rm cleans up.
// smoke/verify-docs boot a detached server and probe it FROM INSIDE the container
// (podman exec + the image's own node fetch), removing the container on
// exit/SIGINT/SIGTERM. The in-container `sh -c '…'` blocks stay shell (they run
// inside the Linux container, which always has sh).

import {existsSync, globSync, mkdirSync, readFileSync, realpathSync, renameSync, rmSync, statSync} from 'node:fs';
import {createServer} from 'node:net';
import {dirname, join} from 'node:path';
import {ensureImage} from '../container/image.mjs';
import {loadEnv, REPO_ROOT} from '../lib/env.mjs';
import {requireEngine} from '../lib/engine.mjs';
import {capture, die, note, reportCliError, run, sleep, warn} from '../lib/proc.mjs';
import {CONFIG_FILE, loadSite, outputDir} from './site-config.mjs';

// Source directories of the SITE bind-mounted into /app (host is the source of truth).
const MOUNT_DIRS = ['app', 'sites', 'content', 'public', 'server', 'scripts', 'tests'];
// Config files bind-mounted into /app (first-party, NOT baked into the image).
const MOUNT_FILES = ['nuxt.config.ts', 'content.config.ts', 'tsconfig.json', 'eslint.config.mjs'];
// Where the layers sit in the container: under /app, so they resolve packages from /app/node_modules.
const LAYERS_MOUNT = '/app/site-layers';
const BENCH_DATA_MOUNT = '/bench-data';

// Env-dependent config, read fresh (matches lib.sh + site.sh's var block).
function config(env = process.env) {
  const site = loadSite(env);
  const containerBase = site.containerBase;
  // macOS bind mounts deliver no native fs events; Linux does.
  let poll = env.MION_WEBSITE_POLL;
  if (poll === undefined || poll === '') poll = process.platform === 'darwin' ? '1' : '0';
  return {
    site,
    engine: env.MION_WEBSITE_ENGINE || 'podman',
    image: env.MION_WEBSITE_IMAGE || 'tsrt-website:dev',
    containerBase,
    mountOpts: env.MION_WEBSITE_MOUNT_OPTS || '',
    port: env.MION_WEBSITE_PORT || '3000',
    agentPort: env.MION_WEBSITE_AGENT_PORT || '3100',
    agentIdle: env.MION_WEBSITE_AGENT_IDLE_SECONDS || '300',
    poll,
    runNetwork: env.MION_WEBSITE_RUN_NETWORK || '',
    repoContext: site.repoContext,
    skipPlayground: env.MION_WEBSITE_SKIP_PLAYGROUND === '1',
    notes: env.MION_WEBSITE_NOTES === '1',
    smokeTimeout: env.MION_WEBSITE_SMOKE_TIMEOUT || '',
    // Named volumes: .nuxt (scaffolding), .data (Nuxt Content SQLite), node_modules/.cache (vite/nitro).
    volNuxt: `${containerBase}-nuxt`,
    volData: `${containerBase}-data`,
    volCache: `${containerBase}-cache`,
  };
}

// The repo folders the example tool reads, outermost only: a folder inside another listed one rides its mount.
// An inlined document brings its folder: a single-file mount serves the stale file after an editor's save-by-rename.
export function contextDirs(examples) {
  const docDirs = Object.values(examples.importableDocs).map((doc) => dirname(doc)).filter((dir) => dir !== '.');
  const dirs = [...new Set([...examples.readRoots, ...examples.exampleDirs, ...examples.packages.map((pkg) => pkg.dir), ...docDirs])];
  return dirs.filter((dir) => !dirs.some((other) => other !== dir && (dir + '/').startsWith(other + '/')));
}

// The bind-mount + named-volume `-v …` args for `run`.
export function mountArgs(cfg) {
  const {site} = cfg;
  const siteDir = site.siteDir;
  const args = [];
  for (const dir of MOUNT_DIRS) {
    if (existsSync(join(siteDir, dir))) args.push('-v', `${join(siteDir, dir)}:/app/${dir}${cfg.mountOpts}`);
  }
  for (const file of MOUNT_FILES) {
    if (existsSync(join(siteDir, file))) args.push('-v', `${join(siteDir, file)}:/app/${file}:ro${cfg.mountOpts}`);
  }
  // The shared layer reads the example tool's values from here.
  args.push('-v', `${site.configPath}:/app/${CONFIG_FILE}:ro${cfg.mountOpts}`);
  if (site.isMion) {
    args.push('-v', `${site.layersDir}:${LAYERS_MOUNT}${cfg.mountOpts}`);
  } else {
    // Another repo's site: mion's shared read-only (never mion-io), its own layers side by side with it.
    args.push('-v', `${join(site.layersDir, 'shared')}:${LAYERS_MOUNT}/shared:ro${cfg.mountOpts}`);
    for (const layer of site.siteLayers) args.push('-v', `${layer.dir}:${LAYERS_MOUNT}/${layer.name}${cfg.mountOpts}`);
  }
  // Mount only configured folders under /repo-context (MION_REPO_ROOT), never the repo root.
  const context = (rel) => `/repo-context/${rel}`;
  for (const dir of contextDirs(site.examples)) {
    if (existsSync(join(cfg.repoContext, dir))) args.push('-v', `${join(cfg.repoContext, dir)}:${context(dir)}:ro${cfg.mountOpts}`);
  }
  // A document at the repo root has no folder to bring: it is mounted alone.
  for (const doc of Object.values(site.examples.importableDocs)) {
    if (dirname(doc) === '.' && existsSync(join(cfg.repoContext, doc))) args.push('-v', `${join(cfg.repoContext, doc)}:${context(doc)}:ro${cfg.mountOpts}`);
  }
  // One dir per third-party package the twoslash VFS needs, never node_modules itself.
  for (const dep of site.examples.externalDeps) {
    const depDir = join(cfg.repoContext, 'node_modules', dep);
    if (existsSync(depDir)) args.push('-v', `${realpathSync(depDir)}:/repo-context/node_modules/${dep}:ro${cfg.mountOpts}`);
  }
  if (site.benchData) args.push('-v', `${site.benchData}:${BENCH_DATA_MOUNT}:ro${cfg.mountOpts}`);
  args.push('-v', `${cfg.volNuxt}:/app/.nuxt`);
  args.push('-v', `${cfg.volData}:/app/.data`);
  args.push('-v', `${cfg.volCache}:/app/node_modules/.cache`);
  return args;
}

const netArgs = (cfg) => (cfg.runNetwork ? [`--network=${cfg.runNetwork}`] : []);
// Host networking drops `-p`, so there the server listens on the host port itself.
export const serverPorts = (cfg, hostPort) =>
  cfg.runNetwork === 'host' ? {publish: [], listen: hostPort} : {publish: ['-p', `${hostPort}:3000`], listen: '3000'};
const nuxtDev = (listen) => ['pnpm', 'exec', 'nuxt', 'dev', '--host', '0.0.0.0', '--port', listen];
// On the host network nuxt silently moves to another port when its own is busy, so refuse a busy one first.
async function assertPortFree(cfg, port) {
  if (cfg.runNetwork !== 'host') return;
  const free = await new Promise((done) => {
    const server = createServer().once('error', () => done(false));
    server.listen(Number(port), '0.0.0.0', () => server.close(() => done(true)));
  });
  if (!free) die(`site: port ${port} is in use (MION_WEBSITE_RUN_NETWORK=host serves on it directly)`);
}
// MION_REPO_ROOT feeds the resolvers; MION_WEBSITE_LAYERS is what a site's nuxt.config.ts extends.
export const envArgs = (cfg) => [
  '-e', 'MION_REPO_ROOT=/repo-context',
  '-e', `MION_WEBSITE_LAYERS=${LAYERS_MOUNT}`,
  // Node's fetch honors the HTTPS_PROXY podman forwards only with this; off the host network a loopback proxy is unreachable.
  ...(cfg.runNetwork === 'host' ? ['-e', 'NODE_USE_ENV_PROXY=1'] : []),
  ...(cfg.site.benchData ? ['-e', `MION_WEBSITE_BENCH_DATA=${BENCH_DATA_MOUNT}`] : []),
  ...(cfg.notes ? ['-e', 'MION_WEBSITE_NOTES=1'] : []),
];
// CHOKIDAR_USEPOLLING (read by nuxt.config.ts) switches watchers to polling — the
// only reliable mode over a bind mount that delivers no native fs events.
const pollArgs = (cfg) => (cfg.poll === '1' ? ['-e', 'CHOKIDAR_USEPOLLING=true'] : []);

// The rpc home page renders type hovers from the @mionjs/* built .d.ts
// (server/api/twoslash.post.ts mounts them into its virtual filesystem). Without
// those dists every hover card on that page renders an error instead, and the
// build still exits 0 — so build them before serving. nx caches the whole thing, so
// this is a no-op once warm. Warn rather than die: a hover-less page is worth
// looking at, a hard stop is not.
export function ensureMionDists() {
  // Every @mionjs package EXCEPT test-server, whose build bundles the edge/cloudflare
  // workers — minutes of work the docs site has no use for. (examples' build is a noop.)
  const args = ['--filter', '@mionjs/*', '--filter', '!@mionjs/test-server', 'run', 'build'];
  if (run('pnpm', args, {cwd: REPO_ROOT}) !== 0) {
    warn('building the @mionjs dists failed - the mion home page will render type-hover errors (see output above).');
  }
}

// Another repo's site builds its packages itself. Without built types every hover card of that
// package renders an error and the build still exits 0, so say it before the build starts.
function warnUnbuiltPackages(cfg) {
  for (const pkg of cfg.site.examples.packages) {
    const manifestPath = join(cfg.repoContext, pkg.dir, 'package.json');
    if (!existsSync(manifestPath)) {
      warn(`${pkg.name}: no package.json under ${pkg.dir} - its hover cards will render errors.`);
      continue;
    }
    const types = rootTypesEntry(JSON.parse(readFileSync(manifestPath, 'utf8')));
    if (typeof types !== 'string' || !existsSync(join(cfg.repoContext, pkg.dir, types))) {
      warn(`${pkg.name}: no built types under ${pkg.dir} - build it first, or its hover cards will render errors.`);
    }
  }
}

// The root declaration file a manifest points TypeScript at. A `types` object holds conditions: `default` is plain TS's.
export function rootTypesEntry(manifest) {
  const root = manifest.exports?.['.'];
  const rootTypes = typeof root?.types === 'object' ? root.types.default : root?.types;
  return typeof root === 'string' ? root : (rootTypes ?? manifest.types);
}

// build-playground.mjs is staleness-gated and needs no Go while the wasm stamp matches, so always run it.
function ensurePlayground(cfg) {
  if (cfg.skipPlayground) return note('MION_WEBSITE_SKIP_PLAYGROUND=1 - skipping playground assets');
  if (run('node', [join(REPO_ROOT, 'container/website/site-layers/mion-io/scripts/build-playground.mjs')]) !== 0) {
    warn('playground build failed - the site will run but /playground will 404 (see output above; needs Go + bootstrapped submodule, SETUP.md).');
  }
}

// Remove a container by name, swallowing "no such container".
const rmContainer = (cfg, name) => capture(cfg.engine, ['rm', '-f', name]);

async function cmdDev(cfg, args) {
  let isAgent = false;
  for (const arg of args) {
    if (arg === '--isAgent' || arg === '--is-agent') isAgent = true;
    else die(`site: dev: unknown option '${arg}' (only --isAgent is supported)`);
  }
  ensureImage();
  const margs = mountArgs(cfg);
  const pargs = pollArgs(cfg);
  const nargs = netArgs(cfg);
  const eargs = envArgs(cfg);
  if (isAgent) return cmdDevAgent(cfg, margs, pargs, nargs, eargs);

  // --rm cleans up on a clean exit; an ungraceful kill leaves the named container
  // behind and the next run collides. Remove any stale one first (user container only).
  rmContainer(cfg, `${cfg.containerBase}-dev`);
  await assertPortFree(cfg, cfg.port);
  note(`dev server at http://localhost:${cfg.port}  (Ctrl-C to stop)`);
  const {publish, listen} = serverPorts(cfg, cfg.port);
  const code = run(cfg.engine, ['run', '--rm', '-it', '--init', '--name', `${cfg.containerBase}-dev`, ...publish, ...nargs, ...margs, ...pargs, ...eargs, '-e', 'NODE_ENV=development', '-w', '/app', cfg.image, ...nuxtDev(listen)]);
  if (code !== 0) die('', code);
}

// The in-container watchdog: stop nuxt once the heartbeat file (bumped per request
// by server/middleware/agent-heartbeat.ts) goes stale. Runs inside the Linux
// container, so it stays shell.
const AGENT_WATCHDOG = `
      hb="$MION_AGENT_HEARTBEAT"; idle="\${MION_AGENT_IDLE_SECONDS:-300}"
      touch "$hb"
      pnpm exec nuxt dev --host 0.0.0.0 --port "$MION_AGENT_PORT" &
      nuxt_pid=$!
      while kill -0 "$nuxt_pid" 2>/dev/null; do
        sleep 30
        last=$(stat -c %Y "$hb" 2>/dev/null || echo 0)
        now=$(date +%s)
        if [ $((now - last)) -ge "$idle" ]; then
          echo "agent: idle \${idle}s with no requests, stopping nuxt"
          kill "$nuxt_pid" 2>/dev/null || true
          break
        fi
      done
      wait "$nuxt_pid" 2>/dev/null || true
    `;

// The detached agent run's argv; `extra` = network, mount, poll and env args.
export function agentRunArgs(cfg, extra) {
  const {publish, listen} = serverPorts(cfg, cfg.agentPort);
  return ['run', '-d', '--rm', '--init', '--name', `${cfg.containerBase}-agent`, ...publish, ...extra, '-e', 'NODE_ENV=development', '-e', 'MION_AGENT=1', '-e', `MION_AGENT_PORT=${listen}`, '-e', 'MION_AGENT_HEARTBEAT=/tmp/agent-heartbeat', '-e', `MION_AGENT_IDLE_SECONDS=${cfg.agentIdle}`, '-w', '/app', cfg.image, 'sh', '-c', AGENT_WATCHDOG];
}

async function cmdDevAgent(cfg, margs, pargs, nargs, eargs) {
  const cname = `${cfg.containerBase}-agent`;
  rmContainer(cfg, cname);
  await assertPortFree(cfg, cfg.agentPort);
  note(`agent dev server at http://localhost:${cfg.agentPort}  (detached; self-stops after ${cfg.agentIdle}s idle)`);
  // Detached; discard the printed container id (stdout), keep stderr.
  run(cfg.engine, agentRunArgs(cfg, [...nargs, ...margs, ...pargs, ...eargs]), {stdio: ['inherit', 'ignore', 'inherit']});
  note(`started detached as '${cname}'. Logs: ${cfg.engine} logs -f ${cname}   Stop early: ${cfg.engine} stop ${cname}`);
}

// `nuxt build`/`nuxt generate` transform first-party .ts through Vite's esbuild,
// whose tsconfck resolves the bind-mounted tsconfig.json -> `extends:
// ./.nuxt/tsconfig.json`. On a FRESH .nuxt volume (every CI run) that file doesn't
// exist yet, so the build dies with `TSConfckParseError: failed to resolve
// "extends":"./.nuxt/tsconfig.json"`. `nuxt prepare` writes the .nuxt scaffolding
// (tsconfig.json included) up front, so the extends target exists before the build.
// The standard Nuxt `postinstall: nuxt prepare` never runs here (deps are baked into
// the image, first-party config is bind-mounted at run time); locally it's masked
// because the persistent .nuxt named volume was populated by an earlier `nuxt dev`.
const PREPARE = 'pnpm exec nuxt prepare';

const BUILD_SCRIPT = `${PREPARE} && pnpm exec nuxt build`;
const GENERATE_SCRIPT = `${PREPARE} \\
      && pnpm exec nuxt generate \\
      && node ${LAYERS_MOUNT}/shared/scripts/embed-panel-highlights.mjs /app/.output/public`;

// Build/generate into the container's OWN /app/.output, then `podman cp` it to the
// host - NOT a bind mount. A bind-mounted .output fails two ways: nitro rmdir's
// /app/.output while finalizing (EBUSY on a mount point), AND a rootless bind mount
// does not reliably write the container's output back to the host (CI produced an
// empty host .output that broke the artifact upload + the Cloudflare deploy, though
// it worked on the macOS podman-machine VM). `podman cp` copies deterministically
// and maps ownership to the host user. The container is NAMED + non-`--rm` so cp can
// read it afterwards; the mem bump keeps the client build off the ~2GB default heap.
function buildAndCopyOut(cfg, cname, script) {
  const margs = mountArgs(cfg);
  const nargs = netArgs(cfg);
  const eargs = envArgs(cfg);
  const hostOut = outputDir();
  // podman cp is used in its `<dir> <parent>` form (below), which always lands the
  // copy as `<parent>/.output`. Stage it in an empty parent beside the target, then
  // rename the result into place.
  const staging = join(cfg.site.siteDir, '.output-staging');
  const engine = (args) => run(cfg.engine, args);
  rmContainer(cfg, cname); // drop any stale container from an ungraceful prior exit
  const code = engine(['run', '--init', '--name', cname, ...nargs, ...margs, ...eargs, '-e', 'NODE_ENV=production', '-e', 'NODE_OPTIONS=--max-old-space-size=6144', '-w', '/app', cfg.image, 'sh', '-c', script]);
  if (code === 0) {
    // Copy the whole /app/.output dir into the staging parent. Use the plain
    // `podman cp <dir> <parent>` form: the `<dir>/.` CONTENTS form silently
    // copied nothing under CI's rootless podman 4.9.3 (worked on the macOS VM's 5.8.3).
    rmSync(hostOut, {recursive: true, force: true});
    rmSync(staging, {recursive: true, force: true});
    mkdirSync(staging, {recursive: true});
    if (engine(['cp', `${cname}:/app/.output`, staging]) !== 0) {
      rmContainer(cfg, cname);
      die('site: podman cp of /app/.output to the host failed');
    }
    renameSync(join(staging, '.output'), hostOut);
    rmSync(staging, {recursive: true, force: true});
    const files = existsSync(hostOut) ? globSync('**/*', {cwd: hostOut}).length : 0;
    if (files > 0) note(`copied build output -> ${hostOut} (${files} entries)`);
    // Warn (don't die): the build itself succeeded, which is what the gate checks. An
    // empty extraction still fails the DEPLOY's Cloudflare upload downstream, loudly.
    else warn(`podman cp left ${hostOut} EMPTY - rootless container->host extraction failed (the build succeeded)`);
  }
  rmContainer(cfg, cname);
  if (code !== 0) die('', code);
}

function cmdBuild(cfg) {
  ensureImage();
  note(`production build -> ${outputDir()}`);
  return buildAndCopyOut(cfg, `${cfg.containerBase}-build`, BUILD_SCRIPT);
}

function cmdGenerate(cfg) {
  ensureImage();
  note(`static prerender -> ${join(outputDir(), 'public')}`);
  return buildAndCopyOut(cfg, `${cfg.containerBase}-generate`, GENERATE_SCRIPT);
}

// The build.mjs entry: build (`build` = SSR, `generate` = static). Skips the
// dist/playground pre-stages main() runs: build.mjs stages them itself up front.
export function buildSite(target) {
  const cfg = config();
  requireEngine(cfg.engine);
  mkdirSync(outputDir(), {recursive: true});
  return target === 'build' ? cmdBuild(cfg) : cmdGenerate(cfg);
}

// Register container cleanup on exit / SIGINT / SIGTERM (the `trap … EXIT INT TERM`
// replacement). Returns a function that performs (idempotent) cleanup on demand.
function withCleanup(cfg, cname) {
  let cleaned = false;
  const cleanup = () => {
    if (cleaned) return;
    cleaned = true;
    capture(cfg.engine, ['rm', '-f', cname]);
  };
  process.on('exit', cleanup);
  process.on('SIGINT', () => {
    cleanup();
    process.exit(130);
  });
  process.on('SIGTERM', () => {
    cleanup();
    process.exit(143);
  });
  return cleanup;
}

// The detached dev server run's argv for smoke + verify-docs; `extra` = network, mount, poll and env args.
export function devServerRunArgs(cfg, cname, extra) {
  const {publish, listen} = serverPorts(cfg, cfg.port);
  return {listen, args: ['run', '-d', '--init', '--name', cname, ...publish, ...extra, '-e', 'NODE_ENV=development', '-w', '/app', cfg.image, ...nuxtDev(listen)]};
}

// Start it detached and return the port nuxt listens on inside the container.
async function startDevServer(cfg, cname) {
  await assertPortFree(cfg, cfg.port);
  const {listen, args} = devServerRunArgs(cfg, cname, [...netArgs(cfg), ...mountArgs(cfg), ...pollArgs(cfg), ...envArgs(cfg)]);
  if (run(cfg.engine, args, {stdio: ['inherit', 'ignore', 'inherit']}) !== 0) die('site: podman run failed');
  return listen;
}

async function cmdSmoke(cfg) {
  ensureImage();
  const cname = `${cfg.containerBase}-smoke`;
  const timeoutS = Number(cfg.smokeTimeout || '90');
  note(`smoke: starting dev server in background (${cname})`);
  rmContainer(cfg, cname);
  const listen = await startDevServer(cfg, cname);
  const cleanup = withCleanup(cfg, cname);

  note(`smoke: probing / inside the container for HTTP 200 (timeout ${timeoutS}s; host port ${cfg.port} stays reachable)`);
  const deadline = Date.now() + timeoutS * 1000;
  let title = '';
  let lastStatus = null;
  while (Date.now() < deadline) {
    const res = containerHttp(cfg, cname, listen, '/');
    if (res && res.status === 200 && res.body.includes('<title>')) {
      title = res.body.match(/<title>[^<]*<\/title>/)?.[0] ?? '';
      break;
    }
    // A non-200 means the server is up but the render failed - name the status
    // instead of looking identical to "not up yet" (a 500 here once hid a real
    // SSR crash behind a bare timeout).
    if (res && res.status !== lastStatus) {
      lastStatus = res.status;
      note(`smoke: server answered HTTP ${res.status}, waiting for 200`);
    }
    await sleep(2000);
  }

  if (title) {
    note(`smoke: PASS  ${title}`);
    capture(cfg.engine, ['stop', '--time', '1', cname]);
    cleanup();
    return;
  }
  console.error(`==> smoke: FAIL (no 200 from the in-container probe within ${timeoutS}s${lastStatus ? `; last status ${lastStatus}` : ''})`);
  console.error('==> last 40 lines of container logs:');
  run(cfg.engine, ['logs', '--tail', '40', cname], {stdio: ['inherit', 'inherit', 'inherit']});
  capture(cfg.engine, ['stop', '--time', '1', cname]);
  cleanup();
  die('', 1);
}

// Probe the dev server FROM INSIDE the container (podman exec + the image's own
// node fetch). Host-side polling through the published port broke when the CI
// runner image rolled to 20260729+: rootless podman stopped forwarding
// localhost:<port>, so the server sat healthy inside while every host poll died
// silently and the smoke went red with a green container. The smoke asserts "the
// server renders a page", not "the runner forwards ports", so the probe rides the
// container's own loopback; the -p publish stays for humans browsing the mapped
// port. Returns {status, body} once HTTP reached the server, else null (server
// not up yet / exec failed). Pass `body` to POST it as JSON.
export const probeEnv = (port, path, body) => ['-e', `MION_PROBE_PORT=${port}`, '-e', `MION_PROBE_PATH=${path}`, '-e', `MION_PROBE_BODY=${body ? JSON.stringify(body) : ''}`];

function containerHttp(cfg, cname, port, path, body) {
  const script = [
    `const body = process.env.MION_PROBE_BODY;`,
    `const res = await fetch('http://127.0.0.1:' + process.env.MION_PROBE_PORT + process.env.MION_PROBE_PATH, body ? {method: 'POST', headers: {'content-type': 'application/json'}, body} : {}).catch(() => null);`,
    `if (!res) process.exit(7);`,
    `process.stdout.write(res.status + '\\n' + (await res.text()));`,
  ].join('\n');
  const result = capture(cfg.engine, ['exec', ...probeEnv(port, path, body), cname, 'node', '--input-type=module', '-e', script]);
  if (result.status !== 0) return null;
  const nl = result.stdout.indexOf('\n');
  const status = nl === -1 ? NaN : Number(result.stdout.slice(0, nl));
  if (!Number.isFinite(status)) return null;
  return {status, body: result.stdout.slice(nl + 1)};
}

// Examples the pages render via ::twoslash-code, in page order.
export function homeTwoslashPaths(site) {
  const contentDir = join(site.siteDir, 'content');
  const pages = globSync('**/*.md', {cwd: contentDir}).sort();
  const isExample = (path) => site.examples.exampleDirs.some((dir) => path.startsWith(`${dir}/`));
  return pages.flatMap((page) =>
    [...readFileSync(join(contentDir, page), 'utf8').matchAll(/^\s*path:\s*(\S+\.ts)\s*$/gm)].map((match) => match[1]).filter(isExample)
  );
}

async function cmdVerifyDocs(cfg) {
  ensureImage();
  const cname = `${cfg.containerBase}-verify`;
  const timeoutS = Number(cfg.smokeTimeout || '120');
  // Pick a real example file from the mounted context for the endpoint checks.
  const exampleDir = cfg.site.examples.exampleDirs[0];
  if (!exampleDir) die(`site: ${cfg.site.configPath} lists no examples.exampleDirs - nothing to verify`);
  const examples = globSync('**/*.ts', {cwd: join(cfg.repoContext, exampleDir)});
  if (examples.length === 0) die(`site: no examples found under ${join(cfg.repoContext, exampleDir)} - run 'pnpm miondevx website check' after building packages`);
  const relpath = `${exampleDir}/${examples[0]}`;
  note(`verify-docs: example = ${relpath}`);

  rmContainer(cfg, cname);
  const listen = await startDevServer(cfg, cname);
  const cleanup = withCleanup(cfg, cname);

  note(`verify-docs: waiting for the dev server (in-container probe, timeout ${timeoutS}s)`);
  const deadline = Date.now() + timeoutS * 1000;
  let up = false;
  while (Date.now() < deadline) {
    const res = containerHttp(cfg, cname, listen, '/');
    if (res && res.status === 200) {
      up = true;
      break;
    }
    await sleep(2000);
  }
  if (!up) {
    run(cfg.engine, ['logs', '--tail', '40', cname], {stdio: ['inherit', 'inherit', 'inherit']});
    cleanup();
    die('site: dev server never came up');
  }

  // POST JSON in-container; true if the 2xx body includes `needle`.
  const postIncludes = (path, body, needle) => {
    const res = containerHttp(cfg, cname, listen, path, body);
    return res !== null && res.status >= 200 && res.status < 300 && res.body.includes(needle);
  };

  let fails = 0;
  // 1. twoslash endpoint renders hovers from the mounted packages' .d.ts: every card
  //    the landing pages embed (the five on the rpc landing page; with no card at all
  //    it falls back to the example above). A card imports the packages the
  //    reader sees documented, so it is the mount list this actually proves. The
  //    endpoint answers 500 on a compiler error (an unresolved import included), and
  //    2xx-with-no-markup is the same failure with the noise stripped.
  const cards = homeTwoslashPaths(cfg.site);
  for (const card of cards.length > 0 ? cards : [relpath]) {
    if (postIncludes('/api/twoslash', {path: card, hoverMode: 'explicit'}, 'twoslash')) console.log(`  PASS  twoslash: rendered annotations for ${card}`);
    else (console.error(`  FAIL  twoslash: no annotation markup for ${card}`), (fails = 1));
  }
  // 2. file read (the resolver code-import uses) returns code from the context.
  if (postIncludes('/api/read-file', {path: relpath}, '"code"')) console.log(`  PASS  code read: ${relpath}`);
  else (console.error(`  FAIL  code read: ${relpath}`), (fails = 1));
  // 3. security boundary: a path escaping the example folders is rejected (403).
  const code = containerHttp(cfg, cname, listen, '/api/read-file', {path: `${exampleDir}/../../package.json`})?.status ?? 0;
  if (code === 403) console.log('  PASS  security: path outside the example folders rejected (403)');
  else (console.error(`  FAIL  security: expected 403, got ${code}`), (fails = 1));
  // 4. homepage server-renders twoslash markup (full SSR path).
  const home = containerHttp(cfg, cname, listen, '/');
  if (home && home.status === 200 && home.body.includes('twoslash')) console.log('  PASS  homepage: twoslash markup present in SSR HTML');
  else console.error('  WARN  homepage: no twoslash markup (homepage may not use ::twoslash-code)');

  cleanup();
  if (fails === 0) return void note('verify-docs: PASS');
  die('site: verify-docs: FAIL');
}

function cmdShell(cfg) {
  ensureImage();
  const margs = mountArgs(cfg);
  const nargs = netArgs(cfg);
  const eargs = envArgs(cfg);
  const code = run(cfg.engine, ['run', '--rm', '-it', '--init', '--name', `${cfg.containerBase}-shell`, ...serverPorts(cfg, cfg.port).publish, ...nargs, ...margs, ...eargs, '-w', '/app', cfg.image, 'bash']);
  if (code !== 0) die('', code);
}

export async function main(args) {
  const cfg = config();
  requireEngine(cfg.engine);
  mkdirSync(outputDir(), {recursive: true});
  const cmd = args[0];
  // Ensure the playground bundle is staged for every command that serves the site.
  if (['dev', 'build', 'generate', 'smoke', 'verify-docs'].includes(cmd)) {
    if (cfg.site.isMion) {
      ensureMionDists();
      ensurePlayground(cfg);
    } else {
      warnUnbuiltPackages(cfg);
    }
  }
  switch (cmd) {
    case 'dev': return cmdDev(cfg, args.slice(1));
    case 'build': return cmdBuild(cfg);
    case 'generate': return cmdGenerate(cfg);
    case 'smoke': return cmdSmoke(cfg);
    case 'verify-docs': return cmdVerifyDocs(cfg);
    case 'shell': return cmdShell(cfg);
    default: die(`site: unknown command '${cmd ?? ''}'. Try: dev | build | generate | smoke | verify-docs | shell  (image lifecycle: pnpm miondevx container build-image|ensure|login|push|pull|lock|clean)`);
  }
}

if (import.meta.main) {
  loadEnv();
  try {
    await main(process.argv.slice(2));
  } catch (err) {
    reportCliError(err);
  }
}
