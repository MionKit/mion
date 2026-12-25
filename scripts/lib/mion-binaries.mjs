// The base and head `mion` binaries for `core output-compare` and `core behaviour-compare`.
import {spawnSync} from 'node:child_process';
import {chmodSync, copyFileSync, existsSync, mkdirSync, readdirSync, renameSync, rmSync, statSync, symlinkSync} from 'node:fs';
import {dirname, join, relative} from 'node:path';
import {GO_BUILD_FLAGS, RESOLVER_INPUTS, goIdentity, goVersionLdflags} from '../core/build.mjs';
import {REPO_ROOT} from './env.mjs';
import {goInputsDigest} from './go-inputs.mjs';
import {acquireLock, baseBinaryKey, binariesToPrune, mionPatchesProblem, tsgolintProblem} from './output-compare.mjs';
import {capture} from './proc.mjs';
import {TSGOLINT, tsgolintCommit} from './tsgolint.mjs';

export const CACHE = join(REPO_ROOT, 'node_modules/.cache/mion-compare');
const HEAD_BIN = join(REPO_ROOT, 'mion-bin/mion');
const MION_PATCHES_DIR = 'ts-go-runtypes/patches';
const PURE_FN_IDS = 'ts-go-runtypes/pkg/cachegen/purefnids/ids.generated.go';
const KEPT_BINARIES = 3;

export class BinaryError extends Error {}

/** No usable base: another pinned compiler, other patches, or one that does not build or run. */
export class NoBaseError extends BinaryError {}

function git(args) {
  const result = capture('git', args);
  if (result.status !== 0) throw new BinaryError(`git ${args.join(' ')} failed: ${result.stderr.trim()}`);
  return result.stdout.trim();
}

function treeId(base, path) {
  const result = capture('git', ['rev-parse', `${base}:${path}`]);
  return result.status === 0 ? result.stdout.trim() : 'missing';
}

export const mergeBase = (base) => git(['merge-base', base, 'HEAD']);

/** One tool at a time: the base is built in one shared folder. */
export function lockCache() {
  mkdirSync(CACHE, {recursive: true});
  const path = join(CACHE, 'lock');
  const lock = acquireLock(path);
  if (!lock.acquired) throw new BinaryError(`a base against head compare is already running (pid ${lock.holder}) on this checkout`);
  const release = () => rmSync(path, {force: true});
  process.on('exit', release);
  return () => {
    process.off('exit', release);
    release();
  };
}

/** Copied once: a sibling session may rebuild mion-bin/mion while the runs go. */
export function copyHead(target) {
  if (!existsSync(HEAD_BIN)) throw new BinaryError(`${relative(REPO_ROOT, HEAD_BIN)} is missing: run \`pnpm miondevx core build\``);
  mkdirSync(dirname(target), {recursive: true});
  copyFileSync(HEAD_BIN, target);
  chmodSync(target, 0o755);
  return target;
}

function checkBase(base) {
  const problem =
    tsgolintProblem(git(['rev-parse', `${base}:ts-go-runtypes/third_party/tsgolint`]), tsgolintCommit()) ??
    mionPatchesProblem(treeId(base, MION_PATCHES_DIR), treeId('HEAD', MION_PATCHES_DIR));
  if (problem) throw new NoBaseError(problem);
}

/** Both sides run on the head's run-types, which ships a changed built-in pure fn under its new id only. */
export function takeHeadPureFnIds(baseSrc) {
  const target = join(baseSrc, PURE_FN_IDS);
  if (existsSync(target)) copyFileSync(join(REPO_ROOT, PURE_FN_IDS), target);
}

/** Same ldflags as the head build, so a version.json bump between base and head moves no type id. */
export function buildBase(base) {
  checkBase(base);
  const ldflags = goVersionLdflags();
  const treeIds = RESOLVER_INPUTS.map((path) => [path, treeId(base, path)]);
  // The base links this checkout's applied mion patches and pure fn ids, so their bytes join the key.
  const key = baseBinaryKey({treeIds, identity: [ldflags, ...goIdentity(), goInputsDigest(REPO_ROOT, [MION_PATCHES_DIR, PURE_FN_IDS])]});
  const bin = join(CACHE, 'bin', key, 'mion');
  if (existsSync(bin)) {
    console.log(`   base binary ${key} (cached)`);
    return bin;
  }
  // One stable folder: Go's build cache keys on it, so the next base rebuilds only what changed.
  const src = join(CACHE, 'base-src');
  const goRoot = join(src, 'ts-go-runtypes');
  rmSync(goRoot, {recursive: true, force: true});
  mkdirSync(src, {recursive: true});
  const present = treeIds.filter(([, id]) => id !== 'missing').map(([path]) => path);
  const archive = spawnSync('git', ['archive', '--format=tar', base, '--', ...present], {cwd: REPO_ROOT, maxBuffer: 1024 ** 3});
  if (archive.status !== 0) throw new BinaryError(`git archive ${base} failed: ${archive.stderr}`);
  const untar = spawnSync('tar', ['-x', '-C', src], {input: archive.stdout});
  if (untar.status !== 0) throw new BinaryError(`extracting the base tree failed: ${untar.stderr}`);
  takeHeadPureFnIds(src);
  mkdirSync(join(goRoot, 'third_party'), {recursive: true});
  symlinkSync(TSGOLINT, join(goRoot, 'third_party/tsgolint'));
  console.log(`   building base binary ${key} (minutes on a cold Go cache)...`);
  const started = Date.now();
  const tmp = `${bin}.tmp`;
  mkdirSync(dirname(bin), {recursive: true});
  const build = spawnSync('go', ['build', ...GO_BUILD_FLAGS, '-ldflags', ldflags, '-o', tmp, './cmd/mion'], {cwd: goRoot, stdio: 'inherit'});
  if (build.status !== 0) throw new NoBaseError('building the base binary failed');
  renameSync(tmp, bin);
  console.log(`   built in ${Math.round((Date.now() - started) / 1000)} s`);
  pruneBinaries(key);
  return bin;
}

function pruneBinaries(current) {
  const dir = join(CACHE, 'bin');
  const binaries = readdirSync(dir)
    .filter((name) => !name.startsWith('head'))
    .map((name) => ({name, time: statSync(join(dir, name)).mtimeMs}));
  for (const name of binariesToPrune(binaries, current, KEPT_BINARIES)) rmSync(join(dir, name), {recursive: true, force: true});
}
