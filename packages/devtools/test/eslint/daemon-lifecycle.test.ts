// Lint-worker daemon lifecycle tests: MION_DAEMON_IDLE_MS idle eviction, cross-worker MION_MAX_DAEMONS
// LRU cap via BroadcastChannel, and transparent recovery across both spawn-shim and MION_LINT_PRESPAWN=0.

import {chmodSync, readFileSync} from 'node:fs';
import {afterAll, afterEach, beforeEach, describe, expect, it} from 'vitest';
import {LintSession} from '../../src/lint/session.ts';
import {BIN, hasBinary, makeFixtureProject, type FixtureProject} from './fixture.ts';

function isProcessAlive(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    return (error as NodeJS.ErrnoException).code === 'EPERM';
  }
}

async function waitForPidExit(pid: number, timeoutMs = 5_000): Promise<boolean> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (!isProcessAlive(pid)) return true;
    await new Promise((resolve) => setTimeout(resolve, 25));
  }
  return !isProcessAlive(pid);
}

function makePidLoggingResolver(project: FixtureProject): {binary: string; readPids: () => number[]} {
  const logFile = `${project.dir}/pids.log`;
  const binary = project.write(
    'fake-resolver.mjs',
    `#!${process.execPath}
import {appendFileSync} from 'node:fs';
import {createInterface} from 'node:readline';
appendFileSync(${JSON.stringify(logFile)}, String(process.pid) + '\\n');
createInterface({input: process.stdin}).on('line', (line) => {
  const req = JSON.parse(line);
  if (req.op === 'capabilities') {
    console.log(JSON.stringify({capabilities: {extensions: [], ops: [], scanChecks: [], diagnostics: []}}));
    return;
  }
  if (req.op === 'scanFiles') {
    console.log(JSON.stringify({sites: [], diagnostics: []}));
    return;
  }
  console.log(JSON.stringify({}));
});
`
  );
  chmodSync(binary, 0o755);
  const readPids = (): number[] => readFileSync(logFile, 'utf8').trim().split('\n').filter(Boolean).map(Number);
  return {binary, readPids};
}

describe('lint-worker daemon cap and idle timeout', () => {
  const projects: FixtureProject[] = [];
  let savedMaxDaemons: string | undefined;
  let savedIdleMs: string | undefined;
  let savedPrespawn: string | undefined;

  beforeEach(() => {
    savedMaxDaemons = process.env.MION_MAX_DAEMONS;
    savedIdleMs = process.env.MION_DAEMON_IDLE_MS;
    savedPrespawn = process.env.MION_LINT_PRESPAWN;
  });

  afterEach(() => {
    if (savedMaxDaemons === undefined) delete process.env.MION_MAX_DAEMONS;
    else process.env.MION_MAX_DAEMONS = savedMaxDaemons;
    if (savedIdleMs === undefined) delete process.env.MION_DAEMON_IDLE_MS;
    else process.env.MION_DAEMON_IDLE_MS = savedIdleMs;
    if (savedPrespawn === undefined) delete process.env.MION_LINT_PRESPAWN;
    else process.env.MION_LINT_PRESPAWN = savedPrespawn;
  });

  afterAll(() => {
    for (const project of projects) project.cleanup();
  });

  for (const mode of [
    {label: 'spawn-shim (default)', prespawn: undefined},
    {label: 'MION_LINT_PRESPAWN=0', prespawn: '0'},
  ]) {
    it(`evicts an idle lint daemon after MION_DAEMON_IDLE_MS and recovers (${mode.label})`, {timeout: 30_000}, async () => {
      process.env.MION_MAX_DAEMONS = '0';
      process.env.MION_DAEMON_IDLE_MS = '150';
      if (mode.prespawn === undefined) delete process.env.MION_LINT_PRESPAWN;
      else process.env.MION_LINT_PRESPAWN = mode.prespawn;

      const project = makeFixtureProject({'a.ts': 'export const a = 1;', 'b.ts': 'export const b = 2;'});
      projects.push(project);
      const {binary, readPids} = makePidLoggingResolver(project);
      const session = new LintSession();
      try {
        await session.start();
        expect(session.lintFileSync(`${project.dir}/a.ts`, project.read('a.ts'), {binary})).toEqual({diagnostics: []});
        const firstPid = readPids().at(-1)!;
        expect(await waitForPidExit(firstPid)).toBe(true);

        expect(session.lintFileSync(`${project.dir}/b.ts`, project.read('b.ts'), {binary})).toEqual({diagnostics: []});
        const secondPid = readPids().at(-1)!;
        expect(secondPid).not.toBe(firstPid);
      } finally {
        session.dispose();
      }
    });

    it(`enforces MION_MAX_DAEMONS LRU cap across lint workers and recovers (${mode.label})`, {timeout: 30_000}, async () => {
      process.env.MION_MAX_DAEMONS = '2';
      process.env.MION_DAEMON_IDLE_MS = '0';
      if (mode.prespawn === undefined) delete process.env.MION_LINT_PRESPAWN;
      else process.env.MION_LINT_PRESPAWN = mode.prespawn;

      const project = makeFixtureProject({
        'a.ts': 'export const a = 1;',
        'b.ts': 'export const b = 2;',
        'c.ts': 'export const c = 3;',
        'd.ts': 'export const d = 4;',
      });
      projects.push(project);
      const {binary, readPids} = makePidLoggingResolver(project);
      const first = new LintSession();
      const second = new LintSession();
      const third = new LintSession();
      try {
        await Promise.all([first.start(), second.start(), third.start()]);

        expect(first.lintFileSync(`${project.dir}/a.ts`, project.read('a.ts'), {binary})).toEqual({diagnostics: []});
        const firstPid = readPids().at(-1)!;
        expect(second.lintFileSync(`${project.dir}/a.ts`, project.read('a.ts'), {binary})).toEqual({diagnostics: []});
        const secondPid = readPids().at(-1)!;

        // Touch first so second becomes least-recently-used.
        expect(first.lintFileSync(`${project.dir}/b.ts`, project.read('b.ts'), {binary})).toEqual({diagnostics: []});

        expect(third.lintFileSync(`${project.dir}/a.ts`, project.read('a.ts'), {binary})).toEqual({diagnostics: []});
        const thirdPid = readPids().at(-1)!;

        expect(await waitForPidExit(secondPid)).toBe(true);
        expect(isProcessAlive(firstPid)).toBe(true);
        expect(isProcessAlive(thirdPid)).toBe(true);

        // Second recovers transparently and evicts first (now LRU).
        expect(second.lintFileSync(`${project.dir}/c.ts`, project.read('c.ts'), {binary})).toEqual({diagnostics: []});
        const recoveredPid = readPids().at(-1)!;
        expect(recoveredPid).not.toBe(secondPid);
        expect(await waitForPidExit(firstPid)).toBe(true);
        expect(isProcessAlive(recoveredPid)).toBe(true);
        expect(isProcessAlive(thirdPid)).toBe(true);
      } finally {
        first.dispose();
        second.dispose();
        third.dispose();
      }
    });
  }

  it('MION_MAX_DAEMONS=0 disables the cross-worker cap', {timeout: 30_000}, async () => {
    process.env.MION_MAX_DAEMONS = '0';
    process.env.MION_DAEMON_IDLE_MS = '0';
    delete process.env.MION_LINT_PRESPAWN;

    const project = makeFixtureProject({'a.ts': 'export const a = 1;'});
    projects.push(project);
    const {binary, readPids} = makePidLoggingResolver(project);
    const sessions = [new LintSession(), new LintSession(), new LintSession(), new LintSession()];
    try {
      await Promise.all(sessions.map((session) => session.start()));
      const pids: number[] = [];
      for (const session of sessions) {
        expect(session.lintFileSync(`${project.dir}/a.ts`, project.read('a.ts'), {binary})).toEqual({diagnostics: []});
        pids.push(readPids().at(-1)!);
      }
      await new Promise((resolve) => setTimeout(resolve, 150));
      for (const pid of pids) expect(isProcessAlive(pid)).toBe(true);
    } finally {
      for (const session of sessions) session.dispose();
    }
  });

  it('disposing a LintSession releases its pool slot so remaining workers stay alive', {timeout: 30_000}, async () => {
    process.env.MION_MAX_DAEMONS = '2';
    process.env.MION_DAEMON_IDLE_MS = '0';
    delete process.env.MION_LINT_PRESPAWN;

    const project = makeFixtureProject({'a.ts': 'export const a = 1;'});
    projects.push(project);
    const {binary, readPids} = makePidLoggingResolver(project);
    const first = new LintSession();
    const second = new LintSession();
    const third = new LintSession();
    try {
      await Promise.all([first.start(), second.start(), third.start()]);
      expect(first.lintFileSync(`${project.dir}/a.ts`, project.read('a.ts'), {binary})).toEqual({diagnostics: []});
      const firstPid = readPids().at(-1)!;
      expect(second.lintFileSync(`${project.dir}/a.ts`, project.read('a.ts'), {binary})).toEqual({diagnostics: []});
      const secondPid = readPids().at(-1)!;

      first.dispose();
      expect(await waitForPidExit(firstPid)).toBe(true);

      expect(third.lintFileSync(`${project.dir}/a.ts`, project.read('a.ts'), {binary})).toEqual({diagnostics: []});
      await new Promise((resolve) => setTimeout(resolve, 150));
      expect(isProcessAlive(secondPid)).toBe(true);
    } finally {
      first.dispose();
      second.dispose();
      third.dispose();
    }
  });

  it.runIf(hasBinary())('real mion binary recovers transparently after idle eviction', {timeout: 60_000}, async () => {
    process.env.MION_MAX_DAEMONS = '2';
    process.env.MION_DAEMON_IDLE_MS = '200';
    delete process.env.MION_LINT_PRESPAWN;

    const project = makeFixtureProject({
      'tsconfig.json': JSON.stringify({
        compilerOptions: {target: 'ESNext', module: 'NodeNext', moduleResolution: 'NodeNext', noEmit: true},
        include: ['*.ts'],
      }),
      'first.ts': "import {createValidateFn} from '@mionjs/run-types'; export const first = createValidateFn<symbol>();",
      'second.ts': "import {createValidateFn} from '@mionjs/run-types'; export const second = createValidateFn<symbol>();",
    });
    projects.push(project);
    const session = new LintSession();
    const options = {binary: BIN, tsconfig: `${project.dir}/tsconfig.json`};
    try {
      await session.start();
      const first = session.lintFileSync(`${project.dir}/first.ts`, project.read('first.ts'), options);
      expect('diagnostics' in first && first.diagnostics.some((diagnostic) => diagnostic.code === 'validate-symbol-root')).toBe(
        true
      );

      // Wait past MION_DAEMON_IDLE_MS so the Go daemon is evicted.
      await new Promise((resolve) => setTimeout(resolve, 400));

      const second = session.lintFileSync(`${project.dir}/second.ts`, project.read('second.ts'), options);
      expect('diagnostics' in second && second.diagnostics.some((diagnostic) => diagnostic.code === 'validate-symbol-root')).toBe(
        true
      );
    } finally {
      session.dispose();
    }
  });
});
