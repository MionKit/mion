// Shared vitest globalSetup — TEARDOWN only. The runtypes transform writes a
// generated-modules tree under each project's `.mion` genDir during a test
// run; this removes those trees once the run finishes so tests never leave
// generated artifacts behind on disk (the .gitignore entries stay only as a
// safety net for an interrupted run).
//
// It sweeps for dirs named `.mion` / `.mion-*` under the project root
// rather than removing one fixed path, because genDirs also land in nested spots
// (mion devtools test-fixtures, test-server's per-target `.mion-edge` /
// `.mion-cloudflare`, the mock-format-isolation project). The sweep never
// enters build outputs: `.dist/**/.mion` is SHIPPED bundled output, not a
// leftover. Referenced from the ROOT vitest config too — the root project's
// globalSetup initializes on every run, filtered ones included, which covers the
// genDirs that project INITIALIZATION creates for projects that never run a test
// (their own teardowns don't fire).
//
// Vitest runs every project's teardown after the whole run, but a SECOND vitest
// process in the same checkout (a filtered run beside a full one) still reads its
// genDirs then: each process holds a lease, and only the last one alive sweeps.
import {mkdirSync, writeFileSync} from 'node:fs';
import {readdir, rm} from 'node:fs/promises';
import {join} from 'node:path';
import {fileURLToPath} from 'node:url';
import type {TestProject} from 'vitest/node';

// Never recurse into these: huge trees (node_modules, .git, third_party), build
// outputs that legitimately contain a bundled .mion (.dist, dist, build),
// or unrelated container apps.
// This is also why the Go resolver's output dir is `mion-bin/` and NOT
// `.mion-bin/`: the `.mion-*` sweep below deletes such a dir wholesale, so a
// dot-prefixed name would silently remove the built binary after every run.
const SKIP_DIRS = new Set(['node_modules', '.git', '.dist', 'dist', 'build', 'mion-bin', 'third_party', 'container']);
// Recursion bound: a genDir is found as long as its PARENT dir sits at depth <
// MAX_DEPTH. Deepest known parent from the repo root is depth 4
// (packages/run-types/test/mock-format-isolation/.mion).
const MAX_DEPTH = 5;
// Only these generated members of a `.mion` dir are swept, never the folder: a hand-placed file beside them is not ours.
// Per-target `.mion-<target>` dirs are RunTypes-only and go wholesale.
export const RUNTYPES_HALVES = ['types', 'rpc', 'api', 'README.md'];

async function removeGenDirs(dir: string, depth: number, otherRunStarted: () => Promise<boolean>): Promise<void> {
  let entries;
  try {
    entries = await readdir(dir, {withFileTypes: true});
  } catch {
    return; // root vanished mid-walk or unreadable — nothing to clean here
  }
  // A nested `.git` is another checkout (worktree, submodule): its own test runs clean its genDirs.
  if (depth > 0 && entries.some((entry) => entry.name === '.git')) return;
  await Promise.all(
    entries.map(async (entry) => {
      if (!entry.isDirectory()) return; // symlinks are not followed
      if ((entry.name === '.mion' || entry.name.startsWith('.mion-')) && (await otherRunStarted())) return;
      if (entry.name === '.mion') {
        await Promise.all(RUNTYPES_HALVES.map((half) => rm(join(dir, entry.name, half), {recursive: true, force: true})));
        return;
      }
      if (entry.name.startsWith('.mion-')) {
        await rm(join(dir, entry.name), {recursive: true, force: true});
        return;
      }
      if (SKIP_DIRS.has(entry.name) || depth >= MAX_DEPTH) return;
      await removeGenDirs(join(dir, entry.name), depth + 1, otherRunStarted);
    })
  );
}

const SELF = fileURLToPath(import.meta.url);
// Shared by every vitest process in this checkout; node_modules is never swept.
const RUN_LEASES = join(SELF, '../../../node_modules/.cache/mion-vitest-runs');

// Sync, so a config takes it while loading: project servers write their genDirs before any globalSetup runs.
export function holdRunLease(leases: string): void {
  mkdirSync(leases, {recursive: true});
  writeFileSync(join(leases, String(process.pid)), '');
}

function isAlive(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    return (error as NodeJS.ErrnoException).code === 'EPERM';
  }
}

async function otherRunIsLive(leases: string): Promise<boolean> {
  const names = await readdir(leases).catch(() => [] as string[]);
  const live = await Promise.all(
    names.map(async (name) => {
      if (name === String(process.pid)) return false;
      if (isAlive(Number(name))) return true;
      await rm(join(leases, name), {force: true});
      return false;
    })
  );
  return live.includes(true);
}

export function genDirCleanup(leases: string): (project: TestProject) => Promise<() => Promise<void>> {
  return async (project) => {
    holdRunLease(leases);
    const root = project.config.root;
    return async () => {
      // Dropped first, so of two runs ending together at least the later one sweeps.
      await rm(join(leases, String(process.pid)), {force: true});
      // Checked again before each genDir: a run starting mid-walk is already writing its own.
      const otherRunStarted = () => otherRunIsLive(leases);
      if (!(await otherRunStarted())) await removeGenDirs(root, 0, otherRunStarted);
    };
  };
}

// The globalSetup entry for a vitest config: takes this process's lease now and returns this file's path.
export function genDirSweep(): string {
  holdRunLease(RUN_LEASES);
  return SELF;
}

export default genDirCleanup(RUN_LEASES);
