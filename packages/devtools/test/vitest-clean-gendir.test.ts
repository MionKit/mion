// The shared vitest teardown (scripts/lib/vitest-clean-gendir.ts) every project
// (and the root config) uses to remove `.mion` genDirs after a run. Two
// behaviors are worth pinning: it must find genDirs NESTED under the root (the
// per-package cleanup it replaced, mion' test/support/global-cleanup.ts,
// resolved one directory short and silently deleted nothing for its whole life),
// and it must NEVER reach into build outputs — `.dist/**/.mion` is shipped
// bundled output, not a leftover.
import {spawn} from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {afterEach, describe, expect, it} from 'vitest';
import type {TestProject} from 'vitest/node';
import {genDirCleanup} from '../../../scripts/lib/vitest-clean-gendir.ts';

const CLEANUP_MODULE = fileURLToPath(new URL('../../../scripts/lib/vitest-clean-gendir.ts', import.meta.url));

const tempDirs: string[] = [];

function makeTempProjectRoot(): string {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-clean-gendir-'));
  tempDirs.push(dir);
  return dir;
}

function seed(root: string, relative: string): string {
  const dir = path.join(root, relative);
  fs.mkdirSync(dir, {recursive: true});
  fs.writeFileSync(path.join(dir, 'marker.js'), 'export const x = 1;\n');
  return dir;
}

function asProject(root: string): TestProject {
  return {config: {root}} as TestProject;
}

// Each test gets its own lease dir, so a real vitest run beside this one never blocks its sweeps.
async function cleanRunTypesGenDirs(project: TestProject): Promise<() => Promise<void>> {
  return genDirCleanup(path.join(makeTempProjectRoot(), 'leases'))(project);
}

afterEach(() => {
  for (const dir of tempDirs.splice(0)) fs.rmSync(dir, {recursive: true, force: true});
});

describe('vitest-clean-gendir teardown', () => {
  it('removes root-level, nested and per-target genDirs, leaving other files alone', async () => {
    const root = makeTempProjectRoot();
    const topLevel = seed(root, '.mion/types');
    const nested = seed(root, 'test-fixtures/ok/.mion/types');
    const perTarget = seed(root, '.mion-edge');
    fs.writeFileSync(path.join(root, 'keep.txt'), 'stays\n');

    const teardown = await cleanRunTypesGenDirs(asProject(root));
    expect(fs.existsSync(topLevel)).toBe(true); // setup phase deletes nothing
    await teardown();

    expect(fs.existsSync(topLevel)).toBe(false);
    expect(fs.existsSync(nested)).toBe(false);
    expect(fs.existsSync(perTarget)).toBe(false);
    expect(fs.existsSync(path.join(root, 'keep.txt'))).toBe(true);
  });

  it('sweeps every generated half of a .mion dir, the rpc batch transport included, never a stranger', async () => {
    const root = makeTempProjectRoot();
    const types = seed(root, '.mion/types');
    const rpc = seed(root, '.mion/rpc');
    fs.writeFileSync(path.join(root, '.mion', 'README.md'), '# RunTypes output\n');
    fs.writeFileSync(path.join(rpc, 'batches.generated.js'), 'export {};\n');
    fs.writeFileSync(path.join(root, '.mion', 'notes.txt'), 'not ours\n');

    await (
      await cleanRunTypesGenDirs(asProject(root))
    )();

    expect(fs.existsSync(types)).toBe(false);
    expect(fs.existsSync(path.join(root, '.mion', 'README.md'))).toBe(false);
    // the resolver regenerates rpc/ on every generate, so nothing depends on it surviving a run
    expect(fs.existsSync(rpc)).toBe(false);
    expect(fs.existsSync(path.join(root, '.mion', 'notes.txt'))).toBe(true);
  });

  it('never reaches into build outputs or dependency trees', async () => {
    const root = makeTempProjectRoot();
    const shippedEsm = seed(root, '.dist/esm/.mion/types');
    const shippedBuild = seed(root, 'build/.mion');
    const dependency = seed(root, 'node_modules/some-pkg/.mion');

    await (
      await cleanRunTypesGenDirs(asProject(root))
    )();

    expect(fs.existsSync(shippedEsm)).toBe(true);
    expect(fs.existsSync(shippedBuild)).toBe(true);
    expect(fs.existsSync(dependency)).toBe(true);
  });

  // A worktree under the repo runs its own tests: sweeping it deletes its genDirs mid-run.
  it('never reaches into another checkout, a worktree or a submodule', async () => {
    const root = makeTempProjectRoot();
    const worktree = path.join(root, '.claude/worktrees/other');
    fs.mkdirSync(worktree, {recursive: true});
    fs.writeFileSync(path.join(worktree, '.git'), 'gitdir: /elsewhere\n');
    const worktreeGenDir = seed(worktree, 'packages/run-types/.mion/types');
    const ownGenDir = seed(root, 'packages/run-types/.mion/types');

    await (
      await cleanRunTypesGenDirs(asProject(root))
    )();

    expect(fs.existsSync(worktreeGenDir)).toBe(true);
    expect(fs.existsSync(ownGenDir)).toBe(false);
  });

  it('is a no-op when nothing was generated', async () => {
    const root = makeTempProjectRoot();
    await expect((await cleanRunTypesGenDirs(asProject(root)))()).resolves.toBeUndefined();
    expect(fs.existsSync(root)).toBe(true);
  });

  // Another vitest process in this checkout (a filtered run beside a full one) is still loading these modules.
  it('leaves the genDirs alone while another run is live, and sweeps once it exits', async () => {
    const root = makeTempProjectRoot();
    const leases = path.join(root, 'leases');
    const types = path.join(root, 'packages/app/.mion/types');
    const otherRun = spawn(
      process.execPath,
      [
        '--input-type=module',
        '-e',
        `const {holdRunLease} = await import(${JSON.stringify(CLEANUP_MODULE)});
holdRunLease(${JSON.stringify(leases)});
console.log('leased');
setInterval(() => {}, 1000);`,
      ],
      {stdio: ['ignore', 'pipe', 'inherit']}
    );
    const exited = new Promise((resolve) => otherRun.on('exit', resolve));
    try {
      await new Promise<void>((resolve, reject) => {
        otherRun.stdout.on('data', (chunk: Buffer) => chunk.toString().includes('leased') && resolve());
        otherRun.on('exit', (code) => reject(new Error(`lease holder exited early (${code})`)));
      });
      // Written after the lease, like a project server writing at config load, long before any globalSetup.
      seed(root, 'packages/app/.mion/types');
      const teardown = await genDirCleanup(leases)(asProject(root));
      await teardown();
      expect(fs.existsSync(types)).toBe(true);
    } finally {
      otherRun.kill();
      await exited;
    }

    await (
      await genDirCleanup(leases)(asProject(root))
    )();
    expect(fs.existsSync(types)).toBe(false);
  });
});
