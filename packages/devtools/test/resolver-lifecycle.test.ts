// Resolver lifecycle hardening — the buildEnd close race and its two fixes:
//   - MessageTransport.close() DRAINS: a request already on the wire gets its
//     real response instead of rejecting with "resolver exited"; only new
//     requests are refused.
//   - ResolverClient respawns once and replays a request interrupted by an
//     UNEXPECTED child death (external kill, host teardown race); an
//     intentional close never respawns.
//   - The unplugin closes the shared resolver only when the LAST plugin
//     container tears down (vite runs one container per environment over one
//     plugin instance), so a sibling container's buildEnd never kills the
//     child under in-flight work.
import {afterEach, beforeEach, describe, expect, it} from 'vitest';
import path from 'node:path';
import os from 'node:os';
import fs from 'node:fs';
import {ResolverClient} from '../src/core/resolver-client.ts';
import runtypesRollup from '../src/runtypes/rollup.ts';
import {
  BARE_CWD,
  BIN,
  callHook,
  createMarkerProject,
  hasBinary,
  MARKER_PACKAGE_OVERLAY,
  waitFor,
  writeMarkerPackage,
} from './helpers/inline.ts';

const register = hasBinary() ? it : it.skip;

// Marker coverage rule: both getRunTypeId call shapes — static (caller
// supplies T) and reflection (T inferred from the value).
const USER_SRC = `import {getRunTypeId} from '@mionjs/run-types';
interface User {name: string; age: number}
export const staticId = getRunTypeId<User>();
const aUser: User = {name: 'ada', age: 36};
export const valueId = getRunTypeId(aUser);
`;

function inlineClient(): ResolverClient {
  return new ResolverClient(BIN, BARE_CWD, '', {
    inlineSources: {...MARKER_PACKAGE_OVERLAY, 'user.ts': USER_SRC},
  });
}

// Proves a drained/retried response is a full scan result, not a partial.
function expectBothShapesScanned(sites: Array<{file?: string; id?: string}>): void {
  const userSites = sites.filter((site) => site.file === 'user.ts');
  expect(userSites.length).toBe(2);
  expect(userSites[0]!.id).toBeTruthy();
  expect(userSites[0]!.id).toBe(userSites[1]!.id);
}

describe('resolver lifecycle: drain on close', () => {
  register('close() with a request in flight drains it to a real response', async () => {
    const client = inlineClient();
    // The request is written to the wire synchronously; the response needs
    // event-loop turns, so close() below is guaranteed to land mid-flight.
    const pending = client.scanFiles(['user.ts']);
    client.close();
    const result = await pending;
    expectBothShapesScanned(result.sites);
  });

  register('after an intentional close, new requests fail fast and nothing respawns', async () => {
    const client = inlineClient();
    const before = await client.scanFiles(['user.ts']);
    expectBothShapesScanned(before.sites);
    const pid = client.pid;
    client.close();
    await expect(client.scanFiles(['user.ts'])).rejects.toThrow('resolver is closed');
    expect(client.pid).toBe(pid);
  });
});

describe('resolver lifecycle: respawn-retry on unexpected child death', () => {
  register('a request issued after a silent child death respawns and succeeds', async () => {
    const client = inlineClient();
    const healthy = await client.scanFiles(['user.ts']);
    expectBothShapesScanned(healthy.sites);
    const oldPid = client.pid!;
    process.kill(oldPid, 'SIGKILL');
    // Let the 'exit' event mark the transport closed so the next request
    // exercises the closed-transport respawn path (the "resolver is closed"
    // cascade seen in CI).
    await new Promise((resolve) => setTimeout(resolve, 200));
    const recovered = await client.scanFiles(['user.ts']);
    expectBothShapesScanned(recovered.sites);
    expect(client.pid).toBeDefined();
    expect(client.pid).not.toBe(oldPid);
    client.close();
  });

  register('a request in flight when the child dies is replayed on the fresh child', async () => {
    const client = inlineClient();
    // Kill while the scan (program build, tens of ms) is on the wire. If the
    // response somehow wins the race the test still passes — the assertion is
    // that the caller NEVER observes "resolver exited".
    const pending = client.scanFiles(['user.ts']);
    process.kill(client.pid!, 'SIGKILL');
    const result = await pending;
    expectBothShapesScanned(result.sites);
    client.close();
  });
});

describe('resolver lifecycle: a child that exits with an error is reported, not respawned', () => {
  let dir = '';
  beforeEach(() => {
    dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-fatal-exit-'));
    fs.writeFileSync(path.join(dir, 'tsconfig.json'), JSON.stringify({extends: './missing-base.json'}));
  });
  afterEach(() => fs.rmSync(dir, {recursive: true, force: true}));

  register('a broken tsconfig surfaces the child error and never prints the respawn warning', async () => {
    const warnings: string[] = [];
    const originalError = console.error;
    console.error = (...args: unknown[]) => warnings.push(args.join(' '));
    try {
      const client = new ResolverClient(BIN, dir, 'tsconfig.json');
      const pid = client.pid;
      await expect(client.scanFiles(['user.ts'])).rejects.toThrow(/resolver exited \(code 1\): .*missing-base\.json/s);
      // a later request still names the real error instead of "resolver is closed"
      await expect(client.scanFiles(['user.ts'])).rejects.toThrow(/missing-base\.json/);
      expect(client.pid).toBe(pid);
      client.close();
    } finally {
      console.error = originalError;
    }
    expect(warnings.filter((line) => line.includes('respawned'))).toEqual([]);
  });
});

describe('resolver lifecycle: a crashing child (exit 2, a Go panic) is still respawned', () => {
  let dir = '';
  beforeEach(() => {
    dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-crash-exit-'));
  });
  afterEach(() => fs.rmSync(dir, {recursive: true, force: true}));

  (process.platform === 'win32' ? it.skip : register)(
    'the first spawn exits 2, the respawned real resolver answers',
    async () => {
      const wrapper = path.join(dir, 'crash-once.sh');
      const marker = path.join(dir, 'crashed');
      fs.writeFileSync(
        wrapper,
        `#!/bin/sh\nif [ ! -f '${marker}' ]; then touch '${marker}'; echo 'panic: boom' >&2; exit 2; fi\nexec '${BIN}' "$@"\n`
      );
      fs.chmodSync(wrapper, 0o755);
      const originalError = console.error;
      console.error = () => {};
      try {
        const client = new ResolverClient(wrapper, BARE_CWD, '', {
          inlineSources: {...MARKER_PACKAGE_OVERLAY, 'user.ts': USER_SRC},
        });
        const result = await client.scanFiles(['user.ts']);
        expectBothShapesScanned(result.sites);
        client.close();
      } finally {
        console.error = originalError;
      }
    }
  );
});

// Plugin-level lifecycle: two containers over one plugin instance (the vite
// client + ssr environment shape). Driven through the rollup adapter like the
// other plugin suites — the hooks are the shared unplugin factory's.
describe('resolver lifecycle: plugin refcounts containers', () => {
  let FIXTURE_DIR = '';

  const TSCONFIG = JSON.stringify({
    compilerOptions: {
      target: 'ES2022',
      module: 'ESNext',
      moduleResolution: 'bundler',
      strict: true,
      skipLibCheck: true,
      types: [],
    },
    include: ['*.ts'],
  });

  const ctx = {
    error(message: string): never {
      throw new Error(message);
    },
    warn(): void {},
  };

  beforeEach(() => {
    FIXTURE_DIR = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-lifecycle-'));
    fs.writeFileSync(path.join(FIXTURE_DIR, 'tsconfig.json'), TSCONFIG);
    writeMarkerPackage(FIXTURE_DIR);
    fs.writeFileSync(path.join(FIXTURE_DIR, 'user.ts'), USER_SRC);
  });
  afterEach(() => fs.rmSync(FIXTURE_DIR, {recursive: true, force: true}));

  register('first buildEnd keeps the shared resolver alive; last buildEnd closes it', async () => {
    const plugin = runtypesRollup({
      binary: BIN,
      cwd: FIXTURE_DIR,
      tsconfig: 'tsconfig.json',
      genDir: path.join(FIXTURE_DIR, '.mion'),
    }) as any;

    // Two containers start over the same plugin instance.
    await callHook(plugin.buildStart, ctx);
    await callHook(plugin.buildStart, ctx);

    // Container A tears down — the old behaviour closed the child right here.
    await callHook(plugin.buildEnd, ctx);

    // Container B still transforms through the shared resolver.
    const survived = (await callHook(plugin.transform, ctx, USER_SRC, path.join(FIXTURE_DIR, 'user.ts'))) as {
      code: string;
    } | null;
    expect(survived, 'transform after a sibling buildEnd must still be served').not.toBeNull();
    expect(survived!.code).toContain('__rt_');

    // Container B tears down — NOW the resolver closes and transforms stop.
    await callHook(plugin.buildEnd, ctx);
    const closed = (await callHook(plugin.transform, ctx, USER_SRC, path.join(FIXTURE_DIR, 'user.ts'))) as {
      code: string;
    } | null;
    expect(closed, 'transform after the last buildEnd must be inert').toBeNull();
  });
});

function isProcessAlive(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

async function waitForPidExit(pid: number, timeoutMs = 3000): Promise<boolean> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (!isProcessAlive(pid)) return true;
    await new Promise((resolve) => setTimeout(resolve, 25));
  }
  return !isProcessAlive(pid);
}

// One structure, two spellings: the resolver names it after the spelling its session met first. The whole-program
// generate meets the anonymous one in anon.ts first; a fresh child asked about named.ts alone meets `Record` first.
// So a respawned child must replay the generate before the next request, or its answers (and code) differ.
const ANON_STATIC_SRC = `import {getRunTypeId} from '@mionjs/run-types';
export const anonId = getRunTypeId<{[key: string]: string}>();
`;
const NAMED_STATIC_SRC = `import {getRunTypeId} from '@mionjs/run-types';
export const namedId = getRunTypeId<Record<string, string>>();
`;
const ANON_VALUE_SRC = `import {getRunTypeId} from '@mionjs/run-types';
const tags: {[key: string]: string} = {};
export const anonId = getRunTypeId(tags);
`;
const NAMED_VALUE_SRC = `import {getRunTypeId} from '@mionjs/run-types';
const tags: Record<string, string> = {};
export const namedId = getRunTypeId(tags);
`;

// A disk project holding both spellings, with a client that already ran its generate.
async function withGeneratedProject(
  anonSrc: string,
  namedSrc: string,
  fn: (client: ResolverClient, dir: string) => Promise<void>
): Promise<void> {
  const dir = createMarkerProject('rt-respawn-');
  fs.writeFileSync(path.join(dir, 'anon.ts'), anonSrc);
  fs.writeFileSync(path.join(dir, 'named.ts'), namedSrc);
  const client = new ResolverClient(BIN, dir, path.join(dir, 'tsconfig.json'));
  try {
    await client.generate();
    await fn(client, dir);
  } finally {
    client.close();
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

async function namedSite(client: ResolverClient) {
  const result = await client.scanFiles(['named.ts'], {includeRunTypes: true});
  const [site] = result.sites.filter((entry) => entry.file === 'named.ts');
  return {id: site!.id, typeName: result.runTypes?.find((runType) => runType.id === site!.id)?.typeName};
}

// The named.ts site before and after an idle eviction of a client that generated.
async function namesAcrossEviction(anonSrc: string, namedSrc: string) {
  process.env.MION_MAX_DAEMONS = '0';
  process.env.MION_DAEMON_IDLE_MS = '150';
  let names: {before: Awaited<ReturnType<typeof namedSite>>; after: Awaited<ReturnType<typeof namedSite>>} | undefined;
  await withGeneratedProject(anonSrc, namedSrc, async (client) => {
    const before = await namedSite(client);
    const evictedPid = client.pid!;
    expect(await waitForPidExit(evictedPid)).toBe(true);
    const after = await namedSite(client);
    expect(client.pid).not.toBe(evictedPid);
    names = {before, after};
  });
  return names!;
}

describe('resolver lifecycle: LRU daemon cap and idle timeout', () => {
  let savedMaxDaemons: string | undefined;
  let savedIdleMs: string | undefined;

  beforeEach(() => {
    savedMaxDaemons = process.env.MION_MAX_DAEMONS;
    savedIdleMs = process.env.MION_DAEMON_IDLE_MS;
  });

  afterEach(() => {
    if (savedMaxDaemons === undefined) delete process.env.MION_MAX_DAEMONS;
    else process.env.MION_MAX_DAEMONS = savedMaxDaemons;
    if (savedIdleMs === undefined) delete process.env.MION_DAEMON_IDLE_MS;
    else process.env.MION_DAEMON_IDLE_MS = savedIdleMs;
  });

  register(
    'LRU eviction closes the oldest idle daemon when MION_MAX_DAEMONS is exceeded and respawns it silently on reuse',
    async () => {
      process.env.MION_MAX_DAEMONS = '2';
      process.env.MION_DAEMON_IDLE_MS = '0';
      const warnings: string[] = [];
      const originalError = console.error;
      console.error = (...args: unknown[]) => warnings.push(args.join(' '));
      const clients: ResolverClient[] = [];
      try {
        const first = inlineClient();
        const second = inlineClient();
        clients.push(first, second);
        const firstPid = first.pid!;
        const secondPid = second.pid!;

        // Touch first so second becomes least-recently-used.
        expectBothShapesScanned((await first.scanFiles(['user.ts'])).sites);

        const third = inlineClient();
        clients.push(third);
        expect(await waitForPidExit(secondPid)).toBe(true);
        expect(isProcessAlive(firstPid)).toBe(true);
        expect(isProcessAlive(third.pid!)).toBe(true);

        const recovered = await second.scanFiles(['user.ts']);
        expectBothShapesScanned(recovered.sites);
        expect(second.pid).toBeDefined();
        expect(second.pid).not.toBe(secondPid);
        expect(warnings.filter((line) => line.includes('respawned'))).toEqual([]);
      } finally {
        console.error = originalError;
        for (const client of clients) client.close();
      }
    }
  );

  register('idle timeout closes an idle stateless daemon and respawns it silently on the next request', async () => {
    process.env.MION_MAX_DAEMONS = '0';
    process.env.MION_DAEMON_IDLE_MS = '150';
    const warnings: string[] = [];
    const originalError = console.error;
    console.error = (...args: unknown[]) => warnings.push(args.join(' '));
    const client = inlineClient();
    try {
      const initialPid = client.pid!;
      expectBothShapesScanned((await client.scanFiles(['user.ts'])).sites);
      expect(await waitForPidExit(initialPid)).toBe(true);

      const afterIdle = await client.scanFiles(['user.ts']);
      expectBothShapesScanned(afterIdle.sites);
      expect(client.pid).toBeDefined();
      expect(client.pid).not.toBe(initialPid);
      expect(warnings.filter((line) => line.includes('respawned'))).toEqual([]);
    } finally {
      console.error = originalError;
      client.close();
    }
  });

  register('serverMode clients are never evicted so their setSources state stays intact', async () => {
    process.env.MION_MAX_DAEMONS = '1';
    process.env.MION_DAEMON_IDLE_MS = '100';
    const server = new ResolverClient(BIN, BARE_CWD, '', {serverMode: true});
    const clients: ResolverClient[] = [server];
    try {
      const serverPid = server.pid!;
      await server.setSources({...MARKER_PACKAGE_OVERLAY, 'user.ts': USER_SRC});

      const extra = inlineClient();
      clients.push(extra);
      await new Promise((resolve) => setTimeout(resolve, 200));
      expect(isProcessAlive(serverPid)).toBe(true);
      expectBothShapesScanned((await server.scanFiles(['user.ts'])).sites);
    } finally {
      for (const client of clients) client.close();
    }
  });

  register('repeated eviction and respawn cycles (>3) do not consume respawnsLeft or warn', async () => {
    process.env.MION_MAX_DAEMONS = '1';
    process.env.MION_DAEMON_IDLE_MS = '0';
    const warnings: string[] = [];
    const originalError = console.error;
    console.error = (...args: unknown[]) => warnings.push(args.join(' '));
    const first = inlineClient();
    const second = inlineClient();
    try {
      for (let cycle = 0; cycle < 4; cycle++) {
        expectBothShapesScanned((await first.scanFiles(['user.ts'])).sites);
        const firstPid = first.pid!;
        expectBothShapesScanned((await second.scanFiles(['user.ts'])).sites);
        expect(await waitForPidExit(firstPid)).toBe(true);
      }
      expectBothShapesScanned((await first.scanFiles(['user.ts'])).sites);
      expect(warnings.filter((line) => line.includes('respawned'))).toEqual([]);
    } finally {
      console.error = originalError;
      first.close();
      second.close();
    }
  });

  register('MION_MAX_DAEMONS=0 disables the cap and keeps more than the default 3 daemons alive', async () => {
    process.env.MION_MAX_DAEMONS = '0';
    process.env.MION_DAEMON_IDLE_MS = '0';
    const clients = [inlineClient(), inlineClient(), inlineClient(), inlineClient()];
    try {
      await new Promise((resolve) => setTimeout(resolve, 100));
      for (const client of clients) {
        expect(isProcessAlive(client.pid!)).toBe(true);
      }
    } finally {
      for (const client of clients) client.close();
    }
  });

  register('invalid MION_MAX_DAEMONS values fall back to the default cap of 3', async () => {
    process.env.MION_DAEMON_IDLE_MS = '0';
    for (const invalid of ['-1', 'abc', '1.5']) {
      process.env.MION_MAX_DAEMONS = invalid;
      const clients = [inlineClient(), inlineClient(), inlineClient(), inlineClient()];
      try {
        expect(await waitForPidExit(clients[0]!.pid!)).toBe(true);
        expect(isProcessAlive(clients[1]!.pid!)).toBe(true);
        expect(isProcessAlive(clients[2]!.pid!)).toBe(true);
        expect(isProcessAlive(clients[3]!.pid!)).toBe(true);
      } finally {
        for (const client of clients) client.close();
      }
    }
  });
  register(
    'static getRunTypeId<T>(): an evicted child replays the generate, so a two-spelling type keeps its name',
    async () => {
      const {before, after} = await namesAcrossEviction(ANON_STATIC_SRC, NAMED_STATIC_SRC);
      expect(before.typeName).toBeUndefined();
      expect(after).toEqual(before);
    },
    60_000
  );

  register(
    'value-first getRunTypeId(value): an evicted child replays the generate, so a two-spelling type keeps its name',
    async () => {
      const {before, after} = await namesAcrossEviction(ANON_VALUE_SRC, NAMED_VALUE_SRC);
      expect(before.typeName).toBeUndefined();
      expect(after).toEqual(before);
      // Both call shapes resolve to the one entry.
      expect(after.id).toBe((await namesAcrossEviction(ANON_STATIC_SRC, NAMED_STATIC_SRC)).after.id);
    },
    60_000
  );

  register(
    'a child respawned after a crash replays the generate too',
    async () => {
      process.env.MION_DAEMON_IDLE_MS = '0';
      const originalError = console.error;
      console.error = () => {};
      try {
        await withGeneratedProject(ANON_STATIC_SRC, NAMED_STATIC_SRC, async (client) => {
          const before = await namedSite(client);
          const crashedPid = client.pid!;
          process.kill(crashedPid, 'SIGKILL');
          expect(await waitForPidExit(crashedPid)).toBe(true);
          expect(await namedSite(client)).toEqual(before);
        });
      } finally {
        console.error = originalError;
      }
    },
    60_000
  );

  register(
    'a respawn woken by a generate, or after a reset, sends no extra generate',
    async () => {
      process.env.MION_MAX_DAEMONS = '0';
      process.env.MION_DAEMON_IDLE_MS = '150';
      await withGeneratedProject(ANON_STATIC_SRC, NAMED_STATIC_SRC, async (client) => {
        let pid = client.pid!;
        expect(await waitForPidExit(pid)).toBe(true);
        await client.generate();
        expect(client.wireStats().requests).toBe(1);

        await client.reset();
        pid = client.pid!;
        expect(await waitForPidExit(pid)).toBe(true);
        await client.scanFiles(['named.ts']);
        expect(client.wireStats().requests).toBe(1);
      });
    },
    60_000
  );

  register(
    'a respawn woken by setSources replays the generate over that overlay, not before it',
    async () => {
      process.env.MION_MAX_DAEMONS = '0';
      process.env.MION_DAEMON_IDLE_MS = '150';
      await withGeneratedProject(ANON_STATIC_SRC, NAMED_STATIC_SRC, async (client, dir) => {
        const pid = client.pid!;
        expect(await waitForPidExit(pid)).toBe(true);
        // Only in the overlay, like a Vue SFC script: a replay run before it would render no module for its type.
        await client.setSources({
          'overlay.ts': `import {getRunTypeId} from '@mionjs/run-types';\nexport const id = getRunTypeId<{onlyInOverlay: boolean}>();\n`,
        });
        const genDir = path.join(dir, '.mion');
        const rendersOverlayType = (): boolean =>
          fs.existsSync(genDir) &&
          fs
            .readdirSync(genDir, {recursive: true, withFileTypes: true})
            .some(
              (entry) =>
                entry.isFile() && fs.readFileSync(path.join(entry.parentPath, entry.name), 'utf8').includes('onlyInOverlay')
            );
        await waitFor(rendersOverlayType, 'the replayed generate to render the overlay type', 20_000);
        // Queued behind the replay, so the child is done writing before the project is removed.
        await client.scanFiles(['overlay.ts']);
      });
    },
    60_000
  );
});
