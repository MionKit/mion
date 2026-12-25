// MION_WEBSITE_RUN_NETWORK=host (behind a proxy) drops every `-p`, so container servers listen on the host port.

import {describe, it, expect} from 'vitest';
import {mkdtempSync, rmSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {dirname, join, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
// @ts-expect-error — a plain .mjs repo script, no types.
import {agentRunArgs, devServerRunArgs, envArgs, probeEnv, serverPorts} from '../../../scripts/website/site.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {buildInContainer} from '../../../scripts/website/site.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {loadSite} from '../../../scripts/website/site-config.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {startRegistry} from '../../../scripts/container/image.mjs';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const agentCfg = (runNetwork: string) => ({
  runNetwork,
  agentPort: '3100',
  agentIdle: '300',
  containerBase: 'tsrt-website',
  image: 'tsrt-website:dev',
});

describe('website server port', () => {
  it('publishes the host port to 3000 on the default network', () => {
    expect(serverPorts({runNetwork: ''}, '4000')).toEqual({publish: ['-p', '4000:3000'], listen: '3000'});
    expect(serverPorts({runNetwork: 'slirp4netns'}, '4000')).toEqual({publish: ['-p', '4000:3000'], listen: '3000'});
  });

  it('listens on the host port itself under host networking', () => {
    expect(serverPorts({runNetwork: 'host'}, '4000')).toEqual({publish: [], listen: '4000'});
  });

  it('serves the agent on 3100 under host networking, never 3000', () => {
    const args = agentRunArgs(agentCfg('host'), ['--network=host']) as string[];
    expect(args).not.toContain('-p');
    expect(args).toContain('MION_AGENT_PORT=3100');
    expect(args.join(' ')).not.toMatch(/\b3000\b/);
  });

  it('maps the agent 3100 to 3000 on the default network', () => {
    const args = agentRunArgs(agentCfg(''), []) as string[];
    expect(args.slice(args.indexOf('-p'), args.indexOf('-p') + 2)).toEqual(['-p', '3100:3000']);
    expect(args).toContain('MION_AGENT_PORT=3000');
  });
});

describe('website smoke server port', () => {
  const cfg = (runNetwork: string) => ({runNetwork, port: '3000', image: 'tsrt-website:dev'});

  it('serves and probes on the host port under host networking', () => {
    const {listen, args} = devServerRunArgs(cfg('host'), 'smoke', ['--network=host']);
    expect(args).not.toContain('-p');
    expect(args.slice(-2)).toEqual(['--port', '3000']);
    expect(probeEnv(listen, '/')).toContain('MION_PROBE_PORT=3000');
    const custom = devServerRunArgs({...cfg('host'), port: '4000'}, 'smoke', []);
    expect(custom.args.slice(-2)).toEqual(['--port', '4000']);
    expect(probeEnv(custom.listen, '/')).toContain('MION_PROBE_PORT=4000');
  });

  it('publishes the host port to 3000 and probes 3000 on the default network', () => {
    const {listen, args} = devServerRunArgs({...cfg(''), port: '4000'}, 'smoke', []);
    expect(args.slice(args.indexOf('-p'), args.indexOf('-p') + 2)).toEqual(['-p', '4000:3000']);
    expect(args.slice(-2)).toEqual(['--port', '3000']);
    expect(probeEnv(listen, '/')).toContain('MION_PROBE_PORT=3000');
  });
});

describe('website build', () => {
  const build = (failing?: string) => {
    const calls: string[][] = [];
    const engine = (args: string[]) => {
      calls.push(args);
      return args[0] === failing ? 3 : 0;
    };
    const result = buildInContainer(engine, {
      cname: 'site-build',
      runFlags: ['-e', 'NODE_ENV=production'],
      image: 'tsrt-website:dev',
      script: 'nuxt build',
      staging: '/out',
    });
    return {result, verbs: calls.map((args) => args[0]), calls};
  };

  it('copies the output out of a container that still runs', () => {
    const {result, verbs, calls} = build();
    expect(verbs).toEqual(['run', 'exec', 'cp']);
    expect(calls[0]).toContain('-d');
    expect(calls[0]).not.toContain('nuxt build');
    expect(calls[1]?.at(-1)).toBe('nuxt build');
    expect(calls[2]).toEqual(['cp', 'site-build:/app/.output', '/out']);
    expect(result).toEqual({code: 0, copied: true});
  });

  it('reports a failed start, build or copy, and copies nothing after a failed build', () => {
    expect(build('run')).toMatchObject({result: {code: 3, copied: false}, verbs: ['run']});
    expect(build('exec')).toMatchObject({result: {code: 3, copied: false}, verbs: ['run', 'exec']});
    expect(build('cp').result).toEqual({code: 0, copied: false});
  });
});

describe('website proxy', () => {
  const site = loadSite({}, REPO_ROOT);

  it("makes Node's fetch use the forwarded proxy only on the host network", () => {
    expect(envArgs({site, runNetwork: 'host'})).toContain('NODE_USE_ENV_PROXY=1');
    expect(envArgs({site, runNetwork: ''})).not.toContain('NODE_USE_ENV_PROXY=1');
  });
});

describe('e2e registry port', () => {
  it('refuses a port other than 4873 under host networking', () => {
    const dir = mkdtempSync(join(tmpdir(), 'registry-'));
    try {
      const opts = {env: {MION_WEBSITE_RUN_NETWORK: 'host'}, tarballsDir: dir, e2eSrcDir: dir, port: 5000};
      expect(() => startRegistry(opts)).toThrow('MION_WEBSITE_RUN_NETWORK=host serves verdaccio on 4873 only, not on port 5000');
    } finally {
      rmSync(dir, {recursive: true, force: true});
    }
  });
});
