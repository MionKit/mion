/* ########
 * 2024 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// Relative path: vite's SSR runner loads globalSetup without the `source` condition, so the package name hits `.dist`.
import {startTestServer} from '../private-test-server/src/test-server.ts';
import type {Server} from 'node:http';

/** Port the in-process test server listens on for the client tests. */
export const TEST_SERVER_PORT = 8086;
export const TEST_SERVER_BASE_URL = `http://localhost:${TEST_SERVER_PORT}`;

/** Port of the server the `client-fixed-tuples` project builds with fixedTuples on. */
export const FIXED_TUPLES_SERVER_PORT = 8087;
export const FIXED_TUPLES_SERVER_BASE_URL = `http://localhost:${FIXED_TUPLES_SERVER_PORT}`;

/**
 * Vitest globalSetup that starts the mion test server IN THIS PROCESS.
 *
 * One program: vitest imports this file through the project's own vite module runner, so the
 * server entry it pulls in is transformed by the same mion plugin the tests are, against the same
 * resolver. Nothing is spawned and no port is polled: `startTestServer` resolves once the socket
 * is listening. Closing it lets vitest exit; the generated trees are swept by vitest-clean-gendir.
 */
export function serveTestServer(port: number) {
  let server: Server | undefined;
  return {
    setup: async (): Promise<void> => {
      server = (await startTestServer(port)) as Server;
    },
    teardown: async (): Promise<void> => {
      if (!server) return;
      await new Promise<void>((done, fail) => server?.close((err) => (err ? fail(err) : done())));
      server = undefined;
    },
  };
}

export const {setup, teardown} = serveTestServer(TEST_SERVER_PORT);
