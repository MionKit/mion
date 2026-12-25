// One busy answer of GitHub's file server must not fail a build.
import {createServer, type Server} from 'node:http';
import type {AddressInfo} from 'node:net';
import {afterEach, describe, expect, it} from 'vitest';
// @ts-expect-error untyped .mjs
import {fetchBytes} from '../../../scripts/lib/fetch-uws.mjs';

const WAITS = [1, 1];
let server: Server | undefined;

/** Status 0 drops the connection, the last status repeats. **/
async function serve(statuses: number[]): Promise<{url: string; requests: () => number}> {
  let requests = 0;
  server = createServer((request, response) => {
    const status = statuses[Math.min(requests++, statuses.length - 1)];
    if (status === 0) return void request.socket.destroy();
    response.writeHead(status).end(status === 200 ? 'binary' : 'no');
  });
  await new Promise<void>((done) => server!.listen(0, '127.0.0.1', done));
  return {url: `http://127.0.0.1:${(server.address() as AddressInfo).port}/file`, requests: () => requests};
}

afterEach(() => {
  server?.closeAllConnections();
  server?.close();
});

describe('fetchBytes', () => {
  it.each([[[503, 429, 200]], [[0, 200]]])('tries again after %j', async (statuses) => {
    const {url, requests} = await serve(statuses);
    expect((await fetchBytes(url, WAITS)).bytes.toString()).toBe('binary');
    expect(requests()).toBe(statuses.length);
  });

  it('gives up after the last wait', async () => {
    const {url, requests} = await serve([503]);
    expect(await fetchBytes(url, WAITS)).toMatchObject({response: {status: 503}});
    expect(requests()).toBe(3);
  });

  it('asks once for a file that is not there', async () => {
    const {url, requests} = await serve([404]);
    expect((await fetchBytes(url, WAITS)).response.status).toBe(404);
    expect(requests()).toBe(1);
  });

  it('asks once without a network', async () => {
    const {url} = await serve([200]);
    await new Promise((done) => server!.close(done));
    await expect(fetchBytes(url, [60_000])).rejects.toThrow('fetch failed');
  });
});
