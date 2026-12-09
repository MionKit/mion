// Kept apart from esbuild.config.mjs, which imports the bench-only toolchain at load, so a host test can import it.
import {createHash} from 'node:crypto';
import {existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import path from 'node:path';

const TYPIA_INPUT_FILES = [
  'cases.ts',
  'parseCases.ts',
  'main.ts',
  'parseMain.ts',
  'tsconfig.json',
  'esbuild.config.mjs',
  'strip-predicates.mjs',
  'build-cache.mjs',
  'package.json',
];
const TYPIA_TRACKED_PACKAGES = ['typia', 'ttsc', '@ttsc/unplugin', 'typescript', 'esbuild'];
const DIST_OUTPUTS = ['run.mjs', 'parse.mjs'];
const HASH_FILE = '.build-hash';

function walkSortedFiles(rootDir, currentDir = rootDir) {
  const files = [];
  for (const entry of readdirSync(currentDir, {withFileTypes: true})) {
    const full = path.join(currentDir, entry.name);
    if (entry.isDirectory()) files.push(...walkSortedFiles(rootDir, full));
    else if (entry.isFile()) files.push(path.relative(rootDir, full).split(path.sep).join('/'));
  }
  return files.sort();
}

function readPackageVersion(typiaDir, packageName) {
  const pkgFile = path.join(typiaDir, 'node_modules', ...packageName.split('/'), 'package.json');
  if (!existsSync(pkgFile)) return 'missing';
  try {
    return JSON.parse(readFileSync(pkgFile, 'utf8')).version ?? 'unknown';
  } catch {
    return 'unreadable';
  }
}

export function computeTypiaBuildHash(typiaDir) {
  const hash = createHash('sha256');
  const feedFile = (label, filePath) => {
    if (!existsSync(filePath)) {
      hash.update(`missing:${label}\0`);
      return;
    }
    hash.update(`file:${label}\0`);
    hash.update(readFileSync(filePath));
    hash.update('\0');
  };

  for (const rel of TYPIA_INPUT_FILES) feedFile(rel, path.join(typiaDir, rel));
  feedFile('../../tsconfig.base.json', path.resolve(typiaDir, '../../tsconfig.base.json'));

  const sharedDir = path.resolve(typiaDir, '../../shared');
  if (existsSync(sharedDir)) {
    for (const rel of walkSortedFiles(sharedDir)) feedFile(`shared/${rel}`, path.join(sharedDir, rel));
  } else {
    hash.update('missing:shared\0');
  }

  for (const pkg of TYPIA_TRACKED_PACKAGES) hash.update(`pkg:${pkg}=${readPackageVersion(typiaDir, pkg)}\0`);
  return hash.digest('hex');
}

export function checkTypiaBuildCache(typiaDir, {force = false} = {}) {
  const hash = computeTypiaBuildHash(typiaDir);
  if (force) return {hit: false, hash};
  const distDir = path.join(typiaDir, 'dist');
  const hashPath = path.join(distDir, HASH_FILE);
  if (!existsSync(hashPath)) return {hit: false, hash};
  if (readFileSync(hashPath, 'utf8').trim() !== hash) return {hit: false, hash};
  const outputsPresent = DIST_OUTPUTS.every((file) => existsSync(path.join(distDir, file)));
  return {hit: outputsPresent, hash};
}

export function clearTypiaBuildHash(typiaDir) {
  rmSync(path.join(typiaDir, 'dist', HASH_FILE), {force: true});
}

export function writeTypiaBuildHash(typiaDir, hash) {
  const distDir = path.join(typiaDir, 'dist');
  mkdirSync(distDir, {recursive: true});
  writeFileSync(path.join(distDir, HASH_FILE), `${hash}\n`);
}
