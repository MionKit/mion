import {FIXED_TUPLES_SERVER_PORT, serveTestServer} from './globalSetup.ts';

// The test server on its own port, built by the client-fixed-tuples project with fixedTuples on.
export const {setup, teardown} = serveTestServer(FIXED_TUPLES_SERVER_PORT);
