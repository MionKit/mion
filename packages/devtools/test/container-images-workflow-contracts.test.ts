// Cross-file contracts between .github/workflows/container-images.yml and scripts/container/image.mjs.

import {describe, it, expect, afterEach, vi} from 'vitest';
import {existsSync, readFileSync} from 'node:fs';
import {dirname, join, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
// @ts-expect-error — plain .mjs repo script, no types.
import {ALL_TARGETS, planTargets, remoteMatchesDepsHash} from '../../../scripts/container/image.mjs';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const workflow = readFileSync(join(REPO_ROOT, '.github/workflows/container-images.yml'), 'utf8');

function imageInputOptions(source: string): string[] {
  const block = /\bimage:\n[\s\S]*?\boptions:\n((?: {10}- .+\n)+)/.exec(source)?.[1] ?? '';
  return block
    .trim()
    .split('\n')
    .map((line) => line.replace(/^ *- /, '').trim());
}

describe('container-images workflow contracts', () => {
  it('workflow_dispatch image choices match ALL_TARGETS in scripts/container/image.mjs', () => {
    expect(imageInputOptions(workflow)).toEqual(['all', ...ALL_TARGETS]);
  });

  it('planTargets returns all targets with valid context dirs and 16-hex deps hashes', () => {
    const planned = planTargets('all') as Array<{
      target: string;
      repo: string;
      dir: string;
      remoteImage: string;
      depsHash: string;
    }>;
    expect(planned.map((item) => item.target)).toEqual(ALL_TARGETS);
    for (const item of planned) {
      expect(item.repo.length).toBeGreaterThan(0);
      expect(item.remoteImage).toMatch(new RegExp(`/${item.repo}:latest$`));
      expect(item.depsHash).toMatch(/^[0-9a-f]{16}$/);
      expect(existsSync(join(REPO_ROOT, item.dir, 'Containerfile'))).toBe(true);
    }
  });

  it('planTargets filters to a single target when named', () => {
    const planned = planTargets('e2e') as Array<{target: string; repo: string}>;
    expect(planned).toHaveLength(1);
    expect(planned[0]).toMatchObject({target: 'e2e', repo: 'tsrt-e2e'});
  });
});

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {status, headers: {'content-type': 'application/json'}});
}

describe('remoteMatchesDepsHash', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function stubGhcr(routes: Record<string, Response | (() => Response)>) {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const entry = routes[url];
        if (!entry) return jsonResponse({}, 404);
        return typeof entry === 'function' ? entry() : entry.clone();
      })
    );
  }

  it('matches when both linux/amd64 and linux/arm64 carry the expected deps-hash', async () => {
    const base = 'https://ghcr.io/v2/mionkit/tsrt-e2e';
    stubGhcr({
      'https://ghcr.io/token?service=ghcr.io&scope=repository:mionkit/tsrt-e2e:pull': jsonResponse({token: 'tok'}),
      [`${base}/manifests/latest`]: jsonResponse({
        manifests: [
          {digest: 'sha256:amd', platform: {os: 'linux', architecture: 'amd64'}},
          {digest: 'sha256:arm', platform: {os: 'linux', architecture: 'arm64'}},
        ],
      }),
      [`${base}/manifests/sha256:amd`]: jsonResponse({config: {digest: 'sha256:cfg-amd'}}),
      [`${base}/manifests/sha256:arm`]: jsonResponse({config: {digest: 'sha256:cfg-arm'}}),
      [`${base}/blobs/sha256:cfg-amd`]: jsonResponse({config: {Labels: {'org.mionkit.deps-hash': 'abc123'}}}),
      [`${base}/blobs/sha256:cfg-arm`]: jsonResponse({config: {Labels: {'org.mionkit.deps-hash': 'abc123'}}}),
    });
    const res = await remoteMatchesDepsHash('e2e', 'abc123', {GITHUB_TOKEN: 'secret', GITHUB_ACTOR: 'bot'});
    expect(res).toEqual({matches: true, remoteImage: 'ghcr.io/mionkit/tsrt-e2e:latest'});
  });

  it('fails when one arch has a different deps-hash', async () => {
    const base = 'https://ghcr.io/v2/mionkit/tsrt-e2e';
    stubGhcr({
      'https://ghcr.io/token?service=ghcr.io&scope=repository:mionkit/tsrt-e2e:pull': jsonResponse({token: 'tok'}),
      [`${base}/manifests/latest`]: jsonResponse({
        manifests: [
          {digest: 'sha256:amd', platform: {os: 'linux', architecture: 'amd64'}},
          {digest: 'sha256:arm', platform: {os: 'linux', architecture: 'arm64'}},
        ],
      }),
      [`${base}/manifests/sha256:amd`]: jsonResponse({config: {digest: 'sha256:cfg-amd'}}),
      [`${base}/manifests/sha256:arm`]: jsonResponse({config: {digest: 'sha256:cfg-arm'}}),
      [`${base}/blobs/sha256:cfg-amd`]: jsonResponse({config: {Labels: {'org.mionkit.deps-hash': 'abc123'}}}),
      [`${base}/blobs/sha256:cfg-arm`]: jsonResponse({config: {Labels: {'org.mionkit.deps-hash': 'stale'}}}),
    });
    const res = await remoteMatchesDepsHash('e2e', 'abc123', {});
    expect(res.matches).toBe(false);
    expect(res.reason).toContain('linux/arm64');
  });

  it('fails when arm64 manifest is missing', async () => {
    const base = 'https://ghcr.io/v2/mionkit/tsrt-e2e';
    stubGhcr({
      'https://ghcr.io/token?service=ghcr.io&scope=repository:mionkit/tsrt-e2e:pull': jsonResponse({token: 'tok'}),
      [`${base}/manifests/latest`]: jsonResponse({
        manifests: [{digest: 'sha256:amd', platform: {os: 'linux', architecture: 'amd64'}}],
      }),
      [`${base}/manifests/sha256:amd`]: jsonResponse({config: {digest: 'sha256:cfg-amd'}}),
      [`${base}/blobs/sha256:cfg-amd`]: jsonResponse({config: {Labels: {'org.mionkit.deps-hash': 'abc123'}}}),
    });
    const res = await remoteMatchesDepsHash('e2e', 'abc123', {});
    expect(res).toEqual({matches: false, reason: 'missing linux/arm64 manifest'});
  });

  it('fails on single-arch manifest or non-OK HTTP status', async () => {
    const base = 'https://ghcr.io/v2/mionkit/tsrt-website';
    stubGhcr({
      'https://ghcr.io/token?service=ghcr.io&scope=repository:mionkit/tsrt-website:pull': jsonResponse({token: 'tok'}),
      [`${base}/manifests/latest`]: jsonResponse({schemaVersion: 2}),
    });
    expect(await remoteMatchesDepsHash(undefined, 'abc123', {})).toEqual({
      matches: false,
      reason: 'remote is not a multi-arch manifest list',
    });

    stubGhcr({
      'https://ghcr.io/token?service=ghcr.io&scope=repository:mionkit/tsrt-website:pull': jsonResponse({}, 401),
    });
    expect(await remoteMatchesDepsHash('website', 'abc123', {})).toEqual({
      matches: false,
      reason: 'token request failed (401)',
    });
  });
});
