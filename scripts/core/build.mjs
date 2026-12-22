// Ensures the Go binaries and the TS package dists the bench and `pnpm test` load match the current source.
//
// Targets (positional):
//   go            mion-bin/mion matches cmd/ + pkg/ (build-id compare).
//   extract       mion-bin/extract-fn-bodies (the serialization bench spawns it), same checks as `go`.
//   linux-go      mion-bin/mion-linux-<arch> matches the host binary —
//                 cross-compiled on macOS, copied on Linux. Used by the bench
//                 container to mount a Linux ELF on the host.
//   linux-extract the same for extract-fn-bodies, so the in-container serialization bench needs no Go.
//   digest        mion-bin/code-digest (the CI gate hashes code files with it), same checks as `go`.
//   marker-dist   packages/run-types/dist is internally consistent
//                 (every .d.ts.map has a matching .d.ts, sentinel files present,
//                 src and the Go index writer not newer than dist). Repairs by wiping tsbuildinfo and
//                 running the package's `build` script — incremental tsc on its
//                 own would trust the corrupt buildinfo and re-skip emit.
//   plugin-dist   packages/devtools/dist, same checks. ONE target since the two
//                 devtools packages merged: the same tsc build now emits the
//                 transform, every bundler entry AND the lint plugin the root
//                 eslint config loads through node (no `source` condition), so a
//                 missing dist means eslint cannot even load its config.
//   uws           packages/bin-uws/.uws-cache holds the host's uWebSockets.js
//                 prebuilt binary (fetched on demand, sha256-verified against
//                 packages/bin-uws/uws-checksums.json by scripts/lib/fetch-uws.mjs).
//   all           go + extract + digest + marker-dist + plugin-dist + uws.
//                 Default when no args given.
//                 NOT linux-go — that's bench-only; the bench script asks for it
//                 explicitly so `pnpm test` doesn't pay the cross-compile cost.
//
// Why the dist checks are paired (sentinel + .d.ts.map / .d.ts pairing): tsc with
// `incremental: true` writes tsconfig.tsbuildinfo recording which inputs produced
// which outputs. If a previous emit was interrupted the cheap .d.ts.map files can
// land without their .d.ts siblings; the buildinfo then memorizes that state and
// every subsequent incremental `tsc` skips emitting the missing .d.ts. Detecting
// the orphan map + wiping the buildinfo forces tsc to emit from scratch.
//
// The stamps (mion-bin/.mion.stamp, .extract-fn-bodies.stamp, .code-digest.stamp, one per macOS linux slot) let the build gate
// ({trustStamp: true}) skip the reference build, a full link, when the inputs digest
// (scripts/lib/go-inputs.mjs) matches, ~100ms.
// The digest needs no Go and no submodule, so a binary restored from the CI cache (`--cache-key`) is
// trusted on a runner without Go. An explicit `miondevx core build` never trusts a stamp, so it still
// catches what the digest cannot see (a hand edit inside third_party/ outside the patches).
//
// Exit codes: 0 = everything up to date or repaired; non-zero = a build itself
// failed (toolchain broken, source error). Staleness alone is never a failure.

import {createHash} from 'node:crypto';
import {cpSync, existsSync, globSync, mkdirSync, readFileSync, readdirSync, renameSync, rmSync, statSync} from 'node:fs';
import {dirname, join} from 'node:path';
import {GO_ROOT, loadEnv, REPO_ROOT} from '../lib/env.mjs';
import {goInputsDigest, readStamp, writeStamp} from '../lib/go-inputs.mjs';
import {mionVersion, versionLdflags} from '../lib/go-stamp.mjs';
import {capture, die, hostGoArch, info, red, reportCliError, run, success, warn, which} from '../lib/proc.mjs';
import {describe, headCommit, patchState, readPin, rel, submoduleInitialised, tsgolintCommit} from '../lib/tsgolint.mjs';

const GO_BIN = join(REPO_ROOT, 'mion-bin/mion');
const GO_STAMP = join(REPO_ROOT, 'mion-bin/.mion.stamp');
// Every Go input mion-bin/mion links; the wasm's list is in scripts/website/playground-wasm-inputs.mjs.
// Includes mion's typescript-go patches: the tsgolint commit cannot see them.
export const RESOLVER_INPUTS = ['ts-go-runtypes/cmd/mion', 'ts-go-runtypes/pkg', 'ts-go-runtypes/go.mod', 'ts-go-runtypes/go.sum', 'ts-go-runtypes/go.work', 'ts-go-runtypes/go.work.sum', 'ts-go-runtypes/patches'];
const GO_PKG = './cmd/mion';
const EXTRACT_PKG = './cmd/extract-fn-bodies';
const EXTRACT_BIN = join(REPO_ROOT, 'mion-bin/extract-fn-bodies');
const EXTRACT_STAMP = join(REPO_ROOT, 'mion-bin/.extract-fn-bodies.stamp');
export const EXTRACT_INPUTS = ['ts-go-runtypes/cmd/extract-fn-bodies', ...RESOLVER_INPUTS.slice(1)];
const CODE_DIGEST_PKG = './cmd/code-digest';
export const CODE_DIGEST_BIN = join(REPO_ROOT, 'mion-bin/code-digest');
const CODE_DIGEST_STAMP = join(REPO_ROOT, 'mion-bin/.code-digest.stamp');
// No pkg/: an edit there must not drop the gate to raw hashing while the tool's cache entry rebuilds.
export const CODE_DIGEST_INPUTS = ['ts-go-runtypes/cmd/code-digest', ...RESOLVER_INPUTS.slice(2)];
const GO_VERSION_FILE = join(GO_ROOT, '.go-version');
const MARKER_PKG_DIR = join(REPO_ROOT, 'packages/run-types');
const PLUGIN_PKG_DIR = join(REPO_ROOT, 'packages/devtools');

// Marker dist sentinels — the .d.ts files whose absence in a "fresh" dist is a
// strong signal that declaration emit was interrupted. markers.d.ts in particular
// is the file the Go marker scanner needs to resolve InjectRunTypeId.
const MARKER_SENTINELS = [join(MARKER_PKG_DIR, 'dist/index.d.ts'), join(MARKER_PKG_DIR, 'dist/markers.d.ts'), join(MARKER_PKG_DIR, 'dist/createRTFunctions.d.ts')];
// The Go files deciding dist/mion-pure-fns/index.json: a dist older than them lacks what the compiler reads there.
const MARKER_INDEX_WRITERS = ['purefnindex/artifact.go', 'purefunctions/signature.go'].map((file) => join(REPO_ROOT, 'ts-go-runtypes/pkg/cachegen', file));
// One sentinel per surface the merged package now emits: the shared root, the
// mion vite preset, and the lint plugin the root eslint config loads through node.
const PLUGIN_SENTINELS = [
  join(PLUGIN_PKG_DIR, 'dist/index.d.ts'),
  join(PLUGIN_PKG_DIR, 'dist/vite/index.js'),
  join(PLUGIN_PKG_DIR, 'dist/lint/index.js'),
];

// Red "* core build: …" to stderr, then a code-only failure (staleness is never a
// failure; a build itself failing IS). Mirrors build.sh's fail().
function fail(msg) {
  console.error(red(`* core build: ${msg}`));
  die('', 1);
}

// ── go ───────────────────────────────────────────────────────────────────────

// The mion version isolates the on-disk RT cache across releases (pkg/constants/version.go).
export function goVersionLdflags() {
  let version = 'dev';
  try {
    version = mionVersion(REPO_ROOT);
  } catch {
    version = 'dev';
  }
  // A fixed length: `--short` grows with the object count, which would move the digest between clones.
  const tsgo = tsgolintCommit().slice(0, 7) || 'dev';
  return versionLdflags(version, tsgo).join(' ');
}

// Read a Go build ID (empty string when the file is absent / unreadable).
const buildId = (bin) => capture('go', ['tool', 'buildid', bin]).stdout.trim();

// Build the reference into a temp file NEXT TO the target (same filesystem, so the
// rename into place is atomic and never hits EXDEV), returning the temp path.
function tempBesideBin(target) {
  return join(dirname(target), `.rt-build-ref-${process.pid}`);
}

// Warn (non-fatal) when the tsgolint submodule has drifted from the declared pin —
// mion-bin/mion would then be built against a NON-pinned typescript-go, which the
// build-id freshness check below CANNOT catch (it compares the binary to whatever
// source is checked out, not to the pin). `pnpm miondevx core ensure-tsgolint` realigns it.
// Non-fatal so it never blocks a legitimate in-progress bump or local experiment.
function checkTsgolintPin() {
  if (!submoduleInitialised()) return;
  const pin = readPin();
  if (!pin) return;
  const head = headCommit();
  if (head === pin.commit || (pin.commit.length < 40 && head.startsWith(pin.commit))) return;
  warn(`tsgolint submodule is at ${describe()} (${head.slice(0, 7)}) but tsgolint.pin.json declares ${pin.ref} (${pin.commit.slice(0, 7)}). mion-bin/mion will build against a NON-pinned typescript-go — run \`pnpm miondevx core ensure-tsgolint\` to realign.`);
}

// The pinned Go, not `go version`: a runner image ships its own Go, which would split one tree into two keys.
export const pinnedGoVersion = () => `go${readFileSync(GO_VERSION_FILE, 'utf8').trim()}`;

export const pendingPatches = (states) => states.filter((state) => !state.endsWith('=applied'));

// Go finds a worktree's git state in the main checkout, so that checkout's commits would change the build ID.
export const GO_BUILD_FLAGS = ['-buildvcs=false'];

// Needs no Go and no checkout: the gitlink pins the commit and its patches, so only UNapplied patches count.
export function goIdentity() {
  const identity = [pinnedGoVersion(), `${process.platform}/${process.arch}`, tsgolintCommit(), ...GO_BUILD_FLAGS];
  if (submoduleInitialised()) identity.push(...pendingPatches(patchState()));
  return identity;
}

// Exported for the build-gate test.
export const resolverDigest = (ldflags = goVersionLdflags()) => goInputsDigest(REPO_ROOT, RESOLVER_INPUTS, [ldflags, ...goIdentity()]);
export const extractDigest = () => goInputsDigest(REPO_ROOT, EXTRACT_INPUTS, goIdentity());
export const codeDigestDigest = () => goInputsDigest(REPO_ROOT, CODE_DIGEST_INPUTS, goIdentity());

// CI cache key for both prebuilt Go binaries; needs no Go and no submodule.
export function goBinCacheKey() {
  const combined = createHash('sha256').update(`${resolverDigest()}\n${extractDigest()}`).digest('hex');
  return `mion-go-bins-${process.platform}-${process.arch}-${combined.slice(0, 32)}`;
}

// code-digest has its own cache entry, the one the gate job restores.
export const codeDigestCacheKey = () => `mion-code-digest-${process.platform}-${process.arch}-${codeDigestDigest().slice(0, 32)}`;

export const readResolverStamp = () => readStamp(GO_STAMP);

// Go is checked only after the stamp, so a trusted cached binary needs no toolchain.
function checkStampedGoBin({bin, stamp, pkg, digest, ldflags, trustStamp, env}) {
  const name = rel(bin);
  const ldArgs = ldflags ? ['-ldflags', ldflags] : [];
  const filled = existsSync(bin) && statSync(bin).size > 0;
  info(`Checking ${name}...`);
  if (trustStamp && filled && readStamp(stamp) === digest) return success(`${name} is up to date (stamp).`);
  if (!which('go')) fail(`Go toolchain not found on PATH (needed to build ${name}).`);
  const localGo = capture('go', ['env', 'GOVERSION']).stdout.trim();
  // The stamp names the pin, so a build with another Go is a binary CI would not make.
  if (localGo && localGo !== pinnedGoVersion()) warn(`building ${name} with ${localGo}, but CI pins ${pinnedGoVersion()} (ts-go-runtypes/.go-version); the result can differ from the CI build.`);
  if (!filled) {
    info(`Building ${name} (missing; may take a moment on a cold cache)...`);
    mkdirSync(dirname(bin), {recursive: true});
    if (run('go', ['build', ...GO_BUILD_FLAGS, ...ldArgs, '-o', bin, pkg], {cwd: GO_ROOT, env}) !== 0) fail('Build failed.');
    writeStamp(stamp, digest);
    return success(`Built ${name}.`);
  }

  // `go list .Stale` is unreliable with `-o` to a custom path, so compare build IDs with a reference build.
  info(`Verifying ${name} matches current source...`);
  const tmpBin = tempBesideBin(bin);
  try {
    if (run('go', ['build', ...GO_BUILD_FLAGS, ...ldArgs, '-o', tmpBin, pkg], {cwd: GO_ROOT, env}) !== 0) fail('Reference build failed.');
    const diskId = buildId(bin);
    const refId = buildId(tmpBin);
    // An unreadable binary on disk is just stale; only the reference must have an ID.
    if (!refId) fail(`Could not read the build ID of the ${name} reference binary.`);
    if (diskId !== refId) {
      info(`Replacing ${name} (stale: build ID mismatch)...`);
      renameSync(tmpBin, bin);
      success(`Built ${name}.`);
    } else {
      success(`${name} is up to date with source.`);
    }
    writeStamp(stamp, digest);
  } finally {
    rmSync(tmpBin, {force: true});
  }
}

function checkGo({trustStamp = false} = {}) {
  checkTsgolintPin();
  const ldflags = goVersionLdflags();
  checkStampedGoBin({bin: GO_BIN, stamp: GO_STAMP, pkg: GO_PKG, digest: resolverDigest(ldflags), ldflags, trustStamp});
}

// ── extract ─────────────────────────────────────────────────────────────────

// Prebuilt so the serialization bench needs no Go toolchain.
function checkExtract({trustStamp = false} = {}) {
  checkStampedGoBin({bin: EXTRACT_BIN, stamp: EXTRACT_STAMP, pkg: EXTRACT_PKG, digest: extractDigest(), ldflags: '', trustStamp});
}

function checkCodeDigest({trustStamp = false} = {}) {
  checkStampedGoBin({bin: CODE_DIGEST_BIN, stamp: CODE_DIGEST_STAMP, pkg: CODE_DIGEST_PKG, digest: codeDigestDigest(), ldflags: '', trustStamp});
}

// ── linux-go / linux-extract ────────────────────────────────────────────────

// The bench container needs a Linux ELF: cross-built on macOS (Mach-O host), a copy under a stable name on Linux.
function checkLinuxCopy({hostBin, check, pkg, ldflags, digest, name, opts}) {
  const goarch = hostGoArch();
  const linuxBin = join(REPO_ROOT, `mion-bin/${name}-linux-${goarch}`);

  // Host binary first, or a stale one is carried forward into the linux slot.
  check(opts);

  if (process.platform === 'darwin') {
    // Reuses the host digest: the cross-build target is always linux/<host arch>.
    const stamp = join(REPO_ROOT, `mion-bin/.${name}-linux-${goarch}.stamp`);
    return checkStampedGoBin({bin: linuxBin, stamp, pkg, digest, ldflags, trustStamp: opts.trustStamp, env: {GOOS: 'linux', GOARCH: goarch}});
  }
  info(`Checking mion-bin/${name}-linux-${goarch}...`);
  if (!existsSync(linuxBin) || statSync(hostBin).mtimeMs > statSync(linuxBin).mtimeMs) {
    cpSync(hostBin, linuxBin, {force: true});
    success(`Synced mion-bin/${name}-linux-${goarch} from ${rel(hostBin)}.`);
  } else {
    success(`mion-bin/${name}-linux-${goarch} is up to date with ${rel(hostBin)}.`);
  }
}

function checkLinuxGo(opts) {
  const ldflags = goVersionLdflags();
  checkLinuxCopy({hostBin: GO_BIN, check: checkGo, pkg: GO_PKG, ldflags, digest: resolverDigest(ldflags), name: 'mion', opts});
}
const checkLinuxExtract = (opts) => checkLinuxCopy({hostBin: EXTRACT_BIN, check: checkExtract, pkg: EXTRACT_PKG, ldflags: '', digest: extractDigest(), name: 'extract-fn-bodies', opts});

// ── marker-dist / plugin-dist ───────────────────────────────────────────────

// True ("stale") if ANY of: the dist dir is missing, any sentinel file is missing,
// any .d.ts.map in dist/ has no matching .d.ts sibling (partial emit), or any file
// under src/, or any of compilerSources, is newer than the dist sentinel index file.
export function distIsStale(distDir, srcDir, sentinels, compilerSources) {
  if (!existsSync(distDir)) return true;
  for (const s of sentinels) if (!existsSync(s)) return true;
  // Orphan .d.ts.map → broken emit, the exact failure mode we keep hitting.
  for (const rel of globSync('**/*.d.ts.map', {cwd: distDir})) {
    if (!existsSync(join(distDir, rel.replace(/\.d\.ts\.map$/, '.d.ts')))) return true;
  }
  // mtime-based source drift; the first sentinel doubles as the freshness anchor.
  const anchor = statSync(sentinels[0]).mtimeMs;
  if (compilerSources.some((source) => statSync(source).mtimeMs > anchor)) return true;
  if (existsSync(srcDir)) {
    for (const rel of globSync('**/*', {cwd: srcDir})) {
      const full = join(srcDir, rel);
      const stat = statSync(full);
      if (stat.isFile() && stat.mtimeMs > anchor) return true;
    }
  }
  return false;
}

function rebuildPkgDist(pkgDir, pkgName, outDirName) {
  // Never trust incremental tsc here: its cache can memorize a half-emitted state and refuse to recover.
  // EVERY tsbuildinfo, not just the default name: `tsc --build` names the file after the config it was given.
  rmSync(join(pkgDir, outDirName), {recursive: true, force: true});
  for (const entry of readdirSync(pkgDir)) {
    if (entry.endsWith('.tsbuildinfo')) rmSync(join(pkgDir, entry), {force: true});
  }
  info(`Rebuilding ${pkgName} ${outDirName}...`);
  if (run('pnpm', ['--filter', pkgName, 'run', 'build']) !== 0) fail(`${pkgName} build failed.`);
}

function checkPkgDist(pkgDir, srcName, sentinels, pkgName, compilerSources = []) {
  const outDirName = 'dist';
  const distDir = join(pkgDir, outDirName);
  const srcDir = join(pkgDir, 'src');
  info(`Checking ${srcName}/${outDirName}...`);
  if (distIsStale(distDir, srcDir, sentinels, compilerSources)) {
    info(`${srcName}/${outDirName} is stale or incomplete - rebuilding clean`);
    rebuildPkgDist(pkgDir, pkgName, outDirName);
    if (distIsStale(distDir, srcDir, sentinels, compilerSources)) fail(`${srcName}/${outDirName} still incomplete after rebuild (build script bug).`);
    success(`Rebuilt ${srcName}/${outDirName}.`);
  } else {
    success(`${srcName}/${outDirName} is up to date.`);
  }
}

const checkMarkerDist = () => checkPkgDist(MARKER_PKG_DIR, 'packages/run-types', MARKER_SENTINELS, '@mionjs/run-types', MARKER_INDEX_WRITERS);
const checkPluginDist = () => checkPkgDist(PLUGIN_PKG_DIR, 'packages/devtools', PLUGIN_SENTINELS, '@mionjs/devtools');

// ── uws ─────────────────────────────────────────────────────────────────────

// The @mionjs/bin-uws loader resolves an on-demand-fetched uWebSockets.js prebuilt
// binary in the dev tree (packages/bin-uws/.uws-cache/). fetch-uws.mjs verifies the
// sha256 of a cached file before trusting it and skips the download when the
// cache is warm, so this is cheap on every pretest run.
function checkUws() {
  info('Checking packages/bin-uws/.uws-cache (uWebSockets.js host binary)...');
  if (run('node', [join(REPO_ROOT, 'scripts/lib/fetch-uws.mjs')]) !== 0) fail('uWebSockets.js binary fetch failed.');
}

// ── dispatch ────────────────────────────────────────────────────────────────

function runTarget(target, opts) {
  switch (target) {
    case 'go': return checkGo(opts);
    case 'extract': return checkExtract(opts);
    case 'digest': return checkCodeDigest(opts);
    case 'linux-go': return checkLinuxGo(opts);
    case 'linux-extract': return checkLinuxExtract(opts);
    // Its build runs mion-bin/mion: an old one writes an old index into a dist that then looks fresh. The stamp will do,
    // so the website's asset step still needs no Go.
    case 'marker-dist': checkGo({trustStamp: true}); return checkMarkerDist();
    case 'plugin-dist': return checkPluginDist();
    case 'uws': return checkUws();
    case 'all': checkGo(opts); checkExtract(opts); checkCodeDigest(opts); checkMarkerDist(); checkPluginDist(); checkUws(); return;
    default: fail(`unknown target '${target}'. Valid: go | extract | digest | linux-go | linux-extract | marker-dist | plugin-dist | uws | all`);
  }
}

// opts.trustStamp: the entry point's gate; an explicit `core build` never sets it.
export function main(args, opts = {}) {
  if (args.includes('--cache-key')) return console.log(goBinCacheKey());
  if (args.includes('--digest-cache-key')) return console.log(codeDigestCacheKey());
  if (args.length === 0) return runTarget('all', opts);
  for (const target of args) runTarget(target, opts);
}

if (import.meta.main) {
  loadEnv();
  try {
    main(process.argv.slice(2));
  } catch (err) {
    reportCliError(err);
  }
}
