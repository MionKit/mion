/* eslint-disable @typescript-eslint/no-unused-vars */
// fixture handlers below take the parameters their types declare and ignore them
//
// sechttp: seeded hostile requests at the mion router, in process through `dispatchRoute` and over raw
// HTTP through the node adapter. The seeded loop, crash guard and budget come from the RunTypes fuzz
// core, never copied.
//
// Oracles (every response, both layers):
//   SH-ALIVE     the router (and the process) still answers a known-good request
//   SH-ENVELOPE  2xx/4xx status, each thrown error a string type and publicMessage and nothing internal,
//                x-rpc-error a plain token
//   SH-NO5XX     malformed input never yields a 5xx
//   SH-NOLEAK    no engine error text and no file path in any response
//   SH-TIME      one request inside its time budget
//   SH-PROTO     Object.prototype untouched after the run
//   SH-GATE      behind mionSecurity, a route runs exactly when its intent accepts the method, the request is
//                same-origin or trusted, and any body is typed JSON (the gate lane, over raw HTTP)
//   SH-TUPLE     a params tuple runs only in a valid form: a wrong shape is a 4xx and never a handler call (the
//                tuple lane, in process); with fixedTuples that includes a short or long array and a flat rest
//   SH-PARSE-PARITY parseFailFast true vs false agree on accept/reject, success output, and error shapes across
//                clone, mutate, mutateStrict, and compact

import {createConnection} from 'node:net';
import {fixedTuples} from '../../../../run-types/test/support/fixedTuples.ts';
import type {Server} from 'node:http';
import {runFuzzLoop, type FuzzLoopResult} from '../../../../run-types/test/fuzz/core/runLoop.ts';
import {mulberry32} from '../../../../run-types/test/fuzz/core/seededRng.ts';
import {
  createMionRouter,
  resetRouter,
  getRouteExecutionChain,
  setPlatformConfig,
  dispatchRoute,
  headersFromRecord,
  registerBatches,
  getRouterFatalErrorResponse,
} from '@mionjs/router';
import type {MionResponse} from '@mionjs/router';
import {HeadersSubset, MION_BATCH_PATH, MION_ROUTES, SerializerModes, toBase64Url} from '@mionjs/core';
import type {SerializerCode} from '@mionjs/core';
import {setNodeHttpOpts, startNodeServer, resetNodeHttpOpts} from '@mionjs/platform-node';
import {mionSecurity} from '@mionjs/router/middlewares';
import {compactTestRoutes} from '@mionjs/test-server';

// the test-server fixture module already created its own factory at import: clear the once-guard first
resetRouter();
const mion = createMionRouter({sharedDataFactory: (): {user: null} => ({user: null})});

// ############# oracles #############

export type HttpOracleId =
  | 'SH-ALIVE'
  | 'SH-ENVELOPE'
  | 'SH-NO5XX'
  | 'SH-NOLEAK'
  | 'SH-TIME'
  | 'SH-PROTO'
  | 'SH-GATE'
  | 'SH-TUPLE'
  | 'SH-PARSE-PARITY';

export interface HttpViolation {
  oracle: HttpOracleId;
  attack: string;
  seed: number;
  message: string;
  input: string;
}

export interface HttpFuzzReport extends FuzzLoopResult {
  violations: HttpViolation[];
  /** attacks applied, by attack id */
  applied: Record<string, number>;
  /** responses seen, by status code */
  statuses: Record<string, number>;
}

/** Text that only an engine error or a stack trace carries. */
const LEAK_PHRASES = [
  /Maximum call stack/,
  /Unexpected token/,
  /is not a function/,
  /Cannot read propert/,
  /Cannot convert/,
  /DataView/,
  /JSON at position/,
  /RangeError|TypeError|SyntaxError/,
  /\n\s+at /,
  /\/home\/|\/packages\/|node_modules/,
  /\.ts:\d+/,
];
const ERROR_HEADER = /^[A-Za-z0-9_.:@-]{1,128}$/;
const ENVELOPE_KEYS = new Set(['mion@isΣrrθr', 'type', 'publicMessage', 'errorData', 'id', 'statusCode']);
export const REQUEST_BUDGET_MS = 1500;

function responseText(response: MionResponse): string {
  return JSON.stringify(response.body);
}

/** The per-response oracles over an in-process dispatch. */
export function checkResponse(response: MionResponse, elapsedMs: number): Array<[HttpOracleId, string]> {
  const out: Array<[HttpOracleId, string]> = [];
  if (elapsedMs > REQUEST_BUDGET_MS) out.push(['SH-TIME', `took ${Math.round(elapsedMs)} ms`]);
  const status = response.statusCode;
  if (typeof status !== 'number' || status < 200 || status > 599) out.push(['SH-ENVELOPE', `status ${String(status)}`]);
  if (status >= 500) out.push(['SH-NO5XX', `status ${status}`]);
  const header = response.headers.get('x-rpc-error');
  if (header != null && !ERROR_HEADER.test(header))
    out.push(['SH-ENVELOPE', `x-rpc-error header is not a token: ${JSON.stringify(header)}`]);
  if (response.hasErrors && header == null) out.push(['SH-ENVELOPE', 'an error response without the x-rpc-error header']);
  const thrown = (response.body as Record<string, unknown>)[MION_ROUTES.thrownErrors];
  if (response.hasErrors && (!thrown || typeof thrown !== 'object'))
    out.push(['SH-ENVELOPE', 'hasErrors without a @thrownErrors object']);
  if (thrown && typeof thrown === 'object') {
    for (const [id, err] of Object.entries(thrown as Record<string, Record<string, unknown>>)) {
      if (!err || typeof err !== 'object') out.push(['SH-ENVELOPE', `thrown error '${id}' is not an object`]);
      else {
        if (typeof err.type !== 'string') out.push(['SH-ENVELOPE', `thrown error '${id}' has no string type`]);
        if (typeof err.publicMessage !== 'string') out.push(['SH-ENVELOPE', `thrown error '${id}' has no string publicMessage`]);
        for (const key of Object.keys(err))
          if (!ENVELOPE_KEYS.has(key)) out.push(['SH-ENVELOPE', `thrown error '${id}' exposes '${key}'`]);
      }
    }
  }
  const text = responseText(response);
  for (const phrase of LEAK_PHRASES) {
    if (phrase.test(text)) {
      out.push(['SH-NOLEAK', `response text matches ${phrase}`]);
      break;
    }
  }
  return out;
}

// ############# the fixture router #############

type User = {name: string; surname: string; age: number; tags: string[]; joined: Date; address?: {city: string; zip: string}};
type Tree = {value: number; children: Tree[]};
type Either = Date | bigint | {kind: 'a'; n: number} | string;
type ParityPayload = {createdAt: Date; tags: Map<string, number>; name: string; count: number; note?: string};

const formatParity = (ctx: unknown, p: ParityPayload): string =>
  `${p.createdAt.toISOString()}|${[...p.tags.entries()].map(([k, v]) => `${k}=${v}`).join(',')}|${p.name}|${p.count}|${p.note ?? ''}`;

const gateRuns = {save: 0, read: 0, ping: 0};
const tupleRuns = {restSum: 0, optionalNote: 0};
const GATE_TRUSTED_ORIGIN = 'https://app.example.com';

const routes = {
  auth: mion.headersMiddleware((ctx, h: HeadersSubset<'authorization'>): void => undefined),
  session: mion.middleware((ctx, token?: string): {ok: boolean} => ({ok: token === 'good'})),
  echoUser: mion.route((ctx, user: User): User => user),
  sumAll: mion.route((ctx, numbers: number[]): number => numbers.reduce((a, b) => a + b, 0)),
  withDate: mion.route((ctx, when: Date): number => when.getTime()),
  withCollections: mion.route((ctx, lookup: Map<string, number>, tags: Set<string>): number => lookup.size + tags.size),
  either: mion.route((ctx, value: Either): string => typeof value),
  tree: mion.route((ctx, tree: Tree): number => tree.children.length),
  big: mion.route((ctx, n: bigint): string => n.toString()),
  setHeader: mion.route((ctx, value: string): string => {
    ctx.response.headers.set('x-echo', value);
    return value;
  }),
  boom: mion.route((ctx): void => {
    // Throwing IS what this fixture pins.
    // @mion-expect-error rpc-handler-throws
    throw new Error('handler exploded with a secret /home/user/app.ts:12');
  }),
  compact: compactTestRoutes,
  // the tuple lane counts runs too: a wrong-shape params array must never reach a handler
  tuple: {
    restSum: mion.route((ctx, first: number, ...rest: number[]): number => (tupleRuns.restSum++, first + rest.length)),
    optionalNote: mion.route((ctx, id: number, note?: string): string => (tupleRuns.optionalNote++, `${id}${note ?? ''}`)),
  },
  // paired routes across all 4 strategies to check parseFailFast true vs false parity
  parseParity: {
    cloneFast: mion.route(formatParity, {parser: {params: 'clone'}, parseFailFast: true}),
    cloneFull: mion.route(formatParity, {parser: {params: 'clone'}, parseFailFast: false}),
    mutateFast: mion.route(formatParity, {parser: {params: 'mutate'}, parseFailFast: true}),
    mutateFull: mion.route(formatParity, {parser: {params: 'mutate'}, parseFailFast: false}),
    mutateStrictFast: mion.route(formatParity, {parser: {params: 'mutateStrict'}, parseFailFast: true}),
    mutateStrictFull: mion.route(formatParity, {parser: {params: 'mutateStrict'}, parseFailFast: false}),
    compactFast: mion.route(formatParity, {parser: {params: 'compact'}, parseFailFast: true}),
    compactFull: mion.route(formatParity, {parser: {params: 'compact'}, parseFailFast: false}),
  },
  // the gate lane counts runs: a route that ran is the observation its oracle checks
  gate: {
    mionSecurity: mionSecurity({origins: [GATE_TRUSTED_ORIGIN]}),
    save: mion.mutation((ctx): number => ++gateRuns.save),
    read: mion.query((ctx): number => ++gateRuns.read),
    ping: mion.route((ctx): number => ++gateRuns.ping),
  },
};

const VALID_USER: User = {
  name: 'Leo',
  surname: 'Tungsten',
  age: 42,
  tags: ['a', 'b'],
  joined: new Date('2024-01-02T03:04:05.000Z'),
  address: {city: 'x', zip: '1'},
};

/** A valid body per JSON route, as the client would send it. */
// Left un-annotated on purpose: the liveness probe below reads a field off `echoUser`, which a
// `Record<string, unknown>` would erase. Indexing by a dynamic route id still works.
const validBodies = {
  echoUser: {echoUser: [VALID_USER]},
  // fixedTuples: the session middleware's optional `token` as its absent marker 0, then present
  sumAll: {sumAll: [[1, 2, 3]], ...(fixedTuples && {session: [0]})},
  withDate: {withDate: [new Date('2024-01-02T03:04:05.000Z')], ...(fixedTuples && {session: ['good']})},
  withCollections: {withCollections: [[['k', 1]], ['t']]},
  either: {either: [[0, '2024-01-02T03:04:05.000Z']]},
  tree: {tree: [{value: 1, children: [{value: 2, children: []}]}]},
  big: {big: ['123']},
  setHeader: {setHeader: ['plain']},
  boom: {boom: []},
  'tuple/restSum': {'tuple/restSum': fixedTuples ? [1, [2, 3]] : [1, 2, 3]},
  'tuple/optionalNote': {'tuple/optionalNote': fixedTuples ? [1, 0] : [1]},
};

const JSON_ROUTES = Object.keys(validBodies);
const COMPACT_ROUTES = ['echo', 'addNumbers', 'getSimpleUser', 'processSimpleUser', 'processComplexUser', 'mixed', 'cloned'];
const PROTO_NAMES = ['constructor', '__proto__', 'prototype', 'toString', 'valueOf', 'hasOwnProperty'];
const JUNK_VALUES: unknown[] = [
  null,
  true,
  0,
  -1,
  1.5,
  '',
  'x'.repeat(1000),
  [],
  {},
  JSON.parse('{"__proto__": {"polluted": 1}}'),
  {length: 1e9},
  '2024-13-45',
  '12x',
  [9, '1'],
  [null],
  'Symbol:x',
  '\u0000',
  '\ud800',
];

// ############# seeded helpers #############

export interface Rng {
  next(): number;
  int(max: number): number;
  pick<T>(items: readonly T[]): T;
  chance(p: number): boolean;
}

export function makeRng(seed: number): Rng {
  const next = mulberry32(seed);
  return {
    next,
    int: (max) => Math.floor(next() * max),
    pick: (items) => items[Math.floor(next() * items.length)],
    chance: (p) => next() < p,
  };
}

function protoSnapshot(): string {
  return JSON.stringify([
    Object.getOwnPropertyNames(Object.prototype).sort(),
    Object.getOwnPropertyNames(Array.prototype).sort(),
  ]);
}

// ############# JSON body attacks #############

type JsonAttack = {id: string; run: (rng: Rng, body: unknown) => unknown};

/** Replace the value at a random path in the parsed body. */
function mutateAtRandomPath(rng: Rng, node: unknown, replacement: unknown): unknown {
  if (!node || typeof node !== 'object') return replacement;
  if (rng.chance(0.3)) return replacement;
  if (Array.isArray(node)) {
    if (node.length === 0) return replacement;
    const copy = node.slice();
    const i = rng.int(copy.length);
    copy[i] = mutateAtRandomPath(rng, copy[i], replacement);
    return copy;
  }
  const keys = Object.keys(node);
  if (keys.length === 0) return replacement;
  const copy: Record<string, unknown> = {...(node as Record<string, unknown>)};
  const key = rng.pick(keys);
  copy[key] = mutateAtRandomPath(rng, copy[key], replacement);
  return copy;
}

const jsonAttacks: JsonAttack[] = [
  {id: 'json.wrong-type', run: (rng, body) => mutateAtRandomPath(rng, body, rng.pick(JUNK_VALUES))},
  {
    id: 'json.proto-key',
    run: (rng, body) => mutateAtRandomPath(rng, body, JSON.parse(`{"${rng.pick(PROTO_NAMES)}": {"polluted": 1}}`)),
  },
  {id: 'json.drop-key', run: (rng, body) => mutateAtRandomPath(rng, body, undefined)},
  {
    id: 'json.deep-nest',
    run: (rng, body) => {
      const depth = 2000 + rng.int(4000);
      return mutateAtRandomPath(rng, body, JSON.parse('['.repeat(depth) + '1' + ']'.repeat(depth)));
    },
  },
  {
    id: 'json.huge-array',
    run: (rng, body) => mutateAtRandomPath(rng, body, new Array(1000 + rng.int(4000)).fill(rng.pick(JUNK_VALUES))),
  },
  {id: 'json.non-object-root', run: (rng) => rng.pick([null, 0, false, '', 'str', 1e3, [], [1, 2]])},
  {
    id: 'json.unknown-route',
    run: (rng, body) => ({[rng.pick([...PROTO_NAMES, 'nope', 'compact/echo', ''])]: [1], ...(body as object)}),
  },
  {
    id: 'json.params-not-array',
    run: (rng, body) => Object.fromEntries(Object.entries(body as object).map(([k]) => [k, rng.pick(JUNK_VALUES)])),
  },
  {
    id: 'json.extra-params',
    run: (rng, body) =>
      Object.fromEntries(
        Object.entries(body as object).map(([k, v]) => [
          k,
          [...(v as unknown[]), ...new Array(1 + rng.int(20)).fill(rng.pick(JUNK_VALUES))],
        ])
      ),
  },
];

/** Attacks on the JSON TEXT rather than the parsed tree. */
const textAttacks: Array<{id: string; run: (rng: Rng, text: string) => string}> = [
  {id: 'text.truncate', run: (rng, text) => text.slice(0, rng.int(text.length))},
  {
    id: 'text.flip',
    run: (rng, text) =>
      text.slice(0, rng.int(text.length)) +
      rng.pick(['"', '{', '}', '[', ']', ',', ':', '\\', '\u0000', 'é']) +
      text.slice(rng.int(text.length)),
  },
  {
    id: 'text.deep-nest',
    run: (rng) => {
      const depth = 3000 + rng.int(30000);
      // sometimes cut short, so both a valid deep tree and a truncated one reach the router
      const close = rng.chance(0.5) ? depth : rng.int(depth);
      return `{"tree":[${'{"value":1,"children":['.repeat(depth)}{"value":1,"children":[]}${']}'.repeat(close)}]}`;
    },
  },
  {
    id: 'text.number-edge',
    run: (rng) => `{"sumAll":[[${rng.pick(['1e999', '-1e999', '1e-999', '0.1e1', '-0', '9007199254740993', '1e309'])}]]}`,
  },
  {
    id: 'text.duplicate-key',
    run: () => '{"echoUser":[{"name":"a","name":"b","surname":"c","age":1,"tags":[],"joined":"2024-01-02T03:04:05.000Z"}]}',
  },
  {id: 'text.huge', run: (rng) => `{"echoUser":[{"name":"${'x'.repeat(50_000 + rng.int(100_000))}"}]}`},
  {id: 'text.junk', run: (rng) => Array.from({length: 1 + rng.int(64)}, () => String.fromCharCode(rng.int(0x7f))).join('')},
];

// ############# compact body params #############

/** Valid PARAMS for a compact route, positional the way the compact encoder writes them. Kept as
 *  literals rather than run through the compiled encoder: the point is to start from a body the
 *  decoder accepts, then let the json attacks mutate it. */
function validCompactParams(routeId: string): unknown[] {
  const params: Record<string, unknown[]> = {
    echo: ['hi'],
    addNumbers: [1, 2],
    getSimpleUser: ['Ana', 30],
    processSimpleUser: [['Ana', 30]],
    processComplexUser: [['id-1', 'Ana', 'ana@example.com', 30, true, '2024-01-01T00:00:00.000Z', ['s', 'c', 'z', 'co'], [], []]],
    mixed: [['Ana', 30]],
    cloned: [{name: 'Ana', age: 30}],
  };
  return params[routeId] ?? [];
}

// ############# query, batch and header attacks #############

const queryAttacks: Array<{id: string; run: (rng: Rng) => string}> = [
  {id: 'query.junk-base64', run: (rng) => `data=${rng.pick(['!', 'a', 'YQ=', '%%%', 'YW..Jj', '=', '===', 'ab\u0000'])}`},
  {
    id: 'query.valid-junk-json',
    run: (rng) => `data=${toBase64Url(rng.pick(['null', '0', '[', '{"echoUser":1}', '{"__proto__":{"x":1}}']))}`,
  },
  {id: 'query.huge', run: (rng) => `data=${'A'.repeat(4 * (16_000 + rng.int(30_000)))}`},
];

/** The one batch the fixture server registers: a batch request may only name an id the build
 *  compiled in, so every attack here is an id the table does not hold, or a known id with a
 *  hostile body. Nothing about the chain travels any more. */
const KNOWN_BATCH_ID = 'b_fuzzKnown';
const KNOWN_BATCH = {routes: ['echoUser', 'sumAll']};

const batchAttacks: Array<{id: string; run: (rng: Rng) => {urlQuery: string | undefined; body: string}}> = [
  {
    id: 'batch.unknown-id',
    run: (rng) => ({
      urlQuery: `id=b_${rng.pick(['nope', 'x'.repeat(7), 'fuzzKnowN'])}`,
      body: JSON.stringify(validBodies.echoUser),
    }),
  },
  {
    id: 'batch.junk-id',
    run: (rng) => ({
      urlQuery: `id=${rng.pick([
        ...PROTO_NAMES,
        '',
        'b_' + 'A'.repeat(1000 + rng.int(20_000)),
        '%E0%A4%A',
        '%00',
        '\u0000',
        '{"routes":["/echoUser"]}',
        '../echoUser',
        'b_fuzzKnown&id=b_nope',
      ])}`,
      body: JSON.stringify(validBodies.echoUser),
    }),
  },
  {
    id: 'batch.missing-id',
    run: (rng) => ({
      urlQuery: rng.pick([undefined, '', 'data=' + toBase64Url('{"routes":["/echoUser"]}'), 'ids=' + KNOWN_BATCH_ID]),
      body: JSON.stringify(validBodies.echoUser),
    }),
  },
  {
    id: 'batch.known-id-bad-body',
    run: (rng) => ({
      urlQuery: `id=${KNOWN_BATCH_ID}`,
      body: rng.pick([
        '',
        'null',
        '[]',
        '{"__proto__":{"x":1}}',
        '{"echoUser":1}',
        '{"sumAll":[[1,2]],"echoUser":[',
        'x'.repeat(70_000),
      ]),
    }),
  },
];

function hostileHeaders(rng: Rng): Record<string, string> {
  const out: Record<string, string> = {};
  for (let n = rng.int(4); n > 0; n--) {
    const name = rng.pick([...PROTO_NAMES, 'authorization', 'content-type', 'x-' + 'h'.repeat(rng.int(200))]);
    out[name] = rng.pick(['1', '', 'x'.repeat(rng.int(5000)), 'a\r\nx-injected: 1', '\u0000', 'Bearer ' + 'y'.repeat(100)]);
  }
  return out;
}

function hostilePath(rng: Rng): string {
  return rng.pick([
    `/${rng.pick(JSON_ROUTES)}`,
    `/compact/${rng.pick(COMPACT_ROUTES)}`,
    `/${rng.pick(PROTO_NAMES)}`,
    '/nope',
    '/',
    '',
    '/echoUser/',
    '/a/../echoUser',
    '/echoUser%00',
    '/' + 'p'.repeat(1000 + rng.int(3000)),
    MION_BATCH_PATH,
    '/compact',
  ]);
}

// ############# the lane #############

interface Lane {
  violations: HttpViolation[];
  applied: Record<string, number>;
  statuses: Record<string, number>;
  protoBefore: string;
}

async function openLane(): Promise<Lane> {
  resetRouter();
  mion.initRoutes(routes);
  // the in-process lane has no adapter: publish the same 64 KB the socket lane's node adapter uses
  setPlatformConfig({maxBodySize: 64_000});
  // the one batch the fixture server knows, so a known-id attack reaches a real chain
  registerBatches({[KNOWN_BATCH_ID]: KNOWN_BATCH});
  return {violations: [], applied: {}, statuses: {}, protoBefore: protoSnapshot()};
}

interface Attack {
  id: string;
  path: string;
  body: string | Uint8Array | undefined;
  bodyType?: 'json';
  urlQuery?: string;
  headers: Record<string, string>;
}

/** The fixture router has a headers middleware on every route, so a request that means to reach a
 *  handler carries the header; hostile header sets sometimes drop it on purpose. */
const AUTH_HEADERS = {authorization: 'Bearer ok'};

function buildAttack(rng: Rng): Attack {
  const kind = rng.pick(['json', 'json', 'text', 'compact', 'compact', 'query', 'batch', 'headers', 'path'] as const);
  const hostile = kind === 'headers' || rng.chance(0.2);
  const headers = hostile ? {...(rng.chance(0.5) ? AUTH_HEADERS : {}), ...hostileHeaders(rng)} : {...AUTH_HEADERS};
  switch (kind) {
    case 'json': {
      const routeId = rng.pick(JSON_ROUTES);
      const attack = rng.pick(jsonAttacks);
      let body = JSON.parse(JSON.stringify(validBodies[routeId as keyof typeof validBodies]));
      for (let n = 1 + rng.int(2); n > 0; n--) body = attack.run(rng, body);
      return {id: attack.id, path: `/${routeId}`, body: JSON.stringify(body) ?? 'undefined', headers};
    }
    case 'text': {
      const routeId = rng.pick(JSON_ROUTES);
      const attack = rng.pick(textAttacks);
      return {
        id: attack.id,
        path: `/${routeId}`,
        body: attack.run(rng, JSON.stringify(validBodies[routeId as keyof typeof validBodies])),
        headers,
      };
    }
    case 'compact': {
      // the compact wire is positional JSON, so the same body attacks apply to a shape the
      // decoder reads by index rather than by key
      const routeId = rng.pick(COMPACT_ROUTES);
      const attack = rng.pick(jsonAttacks);
      let body: unknown = {[`compact/${routeId}`]: validCompactParams(routeId)};
      for (let n = 1 + rng.int(2); n > 0; n--) body = attack.run(rng, body as object);
      // its own id prefix, so the family counter shows the compact lane fired on its own
      const id = `compact.${attack.id.replace(/^json\./, '')}`;
      return {id, path: `/compact/${routeId}`, body: JSON.stringify(body) ?? 'undefined', headers};
    }
    case 'query': {
      const attack = rng.pick(queryAttacks);
      return {id: attack.id, path: `/${rng.pick(JSON_ROUTES)}`, body: undefined, urlQuery: attack.run(rng), headers};
    }
    case 'batch': {
      const attack = rng.pick(batchAttacks);
      const {urlQuery, body} = attack.run(rng);
      return {id: attack.id, path: MION_BATCH_PATH, body, urlQuery, headers};
    }
    case 'headers':
      return {
        id: 'headers.hostile',
        path: `/${rng.pick(JSON_ROUTES)}`,
        body: JSON.stringify(validBodies[rng.pick(JSON_ROUTES) as keyof typeof validBodies]),
        headers,
      };
    case 'path':
      return {id: 'path.hostile', path: hostilePath(rng), body: JSON.stringify(validBodies.echoUser), headers};
  }
}

function describeAttack(attack: Attack): string {
  const body =
    attack.body instanceof Uint8Array
      ? `<${attack.body.length} bytes: ${Array.from(attack.body.slice(0, 24)).join(',')}>`
      : String(attack.body).slice(0, 200);
  return `${attack.path}${attack.urlQuery ? `?${attack.urlQuery.slice(0, 80)}` : ''} headers=${JSON.stringify(attack.headers).slice(0, 120)} body=${body}`;
}

/** Adapter-style: body and query go in as they came; the router decodes `?data=` */
async function dispatchAttack(attack: Attack): Promise<MionResponse> {
  const reqHeaders = headersFromRecord(attack.headers);
  const respHeaders = headersFromRecord({});
  const body = attack.body;
  return dispatchRoute(
    attack.path,
    body as never,
    reqHeaders,
    respHeaders,
    {headers: reqHeaders, body},
    {},
    SerializerModes.stringifyJson,
    attack.urlQuery
  );
}

async function probeAlive(): Promise<string | null> {
  const body = JSON.stringify(validBodies.echoUser);
  const h = headersFromRecord({...AUTH_HEADERS});
  const response = await dispatchRoute('/echoUser', body, h, headersFromRecord({}), {headers: h, body}, {});
  if (response.statusCode !== 200 || response.hasErrors)
    return `status ${response.statusCode} ${JSON.stringify(response.body).slice(0, 200)}`;
  // the serialized body holds the JSON-ready projection the platform sends, so a Date reads as its
  // ISO string here; the probe checks the value survived the round trip, whatever the encoder
  const echoed = (response.body as {echoUser: {name: string; joined: string}}).echoUser;
  if (
    !echoed ||
    echoed.name !== 'Leo' ||
    new Date(echoed.joined).toISOString() !== validBodies.echoUser.echoUser[0].joined.toISOString()
  )
    return `unexpected echo ${JSON.stringify(echoed).slice(0, 200)}`;
  return null;
}

async function attackOnce(lane: Lane, rng: Rng, seed: number): Promise<void> {
  const attack = buildAttack(rng);
  lane.applied[attack.id] = (lane.applied[attack.id] ?? 0) + 1;
  const input = describeAttack(attack);
  const push = (oracle: HttpOracleId, message: string) => lane.violations.push({oracle, attack: attack.id, seed, message, input});
  const started = performance.now();
  let response: MionResponse;
  try {
    response = await dispatchAttack(attack);
  } catch (err) {
    // dispatchRoute rejects only for a batch id the router refuses before the chain exists:
    // an adapter turns that into the fatal envelope, so it counts as a typed answer, never a crash
    const typed = err && typeof err === 'object' && typeof (err as {type?: unknown}).type === 'string';
    if (!typed) push('SH-ENVELOPE', `dispatch threw a non-mion error: ${String(err).slice(0, 200)}`);
    else if (LEAK_PHRASES.some((phrase) => phrase.test(JSON.stringify(err))))
      push('SH-NOLEAK', `the thrown envelope carries engine text`);
    lane.statuses.thrown = (lane.statuses.thrown ?? 0) + 1;
    const alive = await probeAlive();
    if (alive) push('SH-ALIVE', alive);
    return;
  }
  const elapsed = performance.now() - started;
  lane.statuses[String(response.statusCode)] = (lane.statuses[String(response.statusCode)] ?? 0) + 1;
  for (const [oracle, message] of checkResponse(response, elapsed)) push(oracle, message);
  const alive = await probeAlive();
  if (alive) push('SH-ALIVE', alive);
}

function finishReport(lane: Lane, loop: FuzzLoopResult): HttpFuzzReport {
  if (protoSnapshot() !== lane.protoBefore)
    lane.violations.push({
      oracle: 'SH-PROTO',
      attack: 'run',
      seed: loop.seed,
      message: 'a prototype changed during the run',
      input: '',
    });
  delete (Object.prototype as Record<string, unknown>).polluted;
  return {...loop, violations: lane.violations, applied: lane.applied, statuses: lane.statuses};
}

/** Replay ONE step by its step seed (the `seed=0x…` a violation or crash record prints): the same
 *  attack is rebuilt and dispatched, and whatever it throws is rethrown, so a crash can be read. */
export async function replayAttack(stepSeed: number): Promise<{attack: string; violations: HttpViolation[]}> {
  const lane = await openLane();
  await attackOnce(lane, makeRng(stepSeed), stepSeed);
  return {attack: describeAttack(buildAttack(makeRng(stepSeed))), violations: lane.violations};
}

export interface HttpFuzzOptions {
  seed?: number;
  iterations?: number;
}

const DEFAULT_SEED = 0x5ec477;
const DEFAULT_ITERATIONS = 60;

export async function runHttpFuzz(options: HttpFuzzOptions = {}): Promise<HttpFuzzReport> {
  const lane = await openLane();
  const loop = await runFuzzLoop<HttpViolation>(
    {
      seed: options.seed,
      defaultSeed: DEFAULT_SEED,
      rounds: options.iterations ?? DEFAULT_ITERATIONS,
      violations: lane.violations,
    },
    (round) => round.run('sechttp', round.round, (stepSeed) => attackOnce(lane, makeRng(stepSeed), stepSeed))
  );
  return finishReport(lane, loop);
}

export async function runHttpFuzzForDuration(
  durationMs: number,
  options: HttpFuzzOptions = {},
  onViolation?: (v: HttpViolation) => void
): Promise<HttpFuzzReport> {
  const lane = await openLane();
  const loop = await runFuzzLoop<HttpViolation>(
    {seed: options.seed, durationMs, violations: lane.violations, onViolation},
    (round) => round.run('sechttp', round.round, (stepSeed) => attackOnce(lane, makeRng(stepSeed), stepSeed))
  );
  return finishReport(lane, loop);
}

// ############# the socket layer (node adapter) #############

export interface SocketAttack {
  id: string;
  /** the raw bytes written to the socket, headers and body */
  request: string;
}

const JSON_POST = (path: string, body: string, extra = '') =>
  `POST ${path} HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer ok\r\nContent-Type: application/json\r\nContent-Length: ${Buffer.byteLength(body)}\r\n${extra}\r\n${body}`;

export function socketAttacks(rng: Rng): SocketAttack[] {
  const valid = JSON.stringify(validBodies.echoUser);
  const chunk = 'x'.repeat(4000);
  const chunked = `${chunk.length.toString(16)}\r\n${chunk}\r\n`;
  return [
    {
      id: 'sock.content-length-too-big',
      request: `POST /echoUser HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 999999\r\n\r\n{"echoUser":`,
    },
    {
      id: 'sock.content-length-lies',
      request: `POST /echoUser HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 5\r\n\r\n${valid}`,
    },
    {
      id: 'sock.chunked-overflow',
      request: `POST /echoUser HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\nContent-Type: application/json\r\n\r\n${chunked.repeat(20)}0\r\n\r\n`,
    },
    {id: 'sock.query-junk', request: `GET /echoUser?data=${rng.pick(['!', 'a', '%%%', 'YQ='])} HTTP/1.1\r\nHost: x\r\n\r\n`},
    {id: 'sock.proto-header', request: JSON_POST('/echoUser', valid, `${rng.pick(PROTO_NAMES)}: 1\r\n`)},
    {id: 'sock.huge-header', request: JSON_POST('/echoUser', valid, `X-Big: ${'h'.repeat(9000 + rng.int(9000))}\r\n`)},
    {id: 'sock.bad-json', request: JSON_POST('/echoUser', valid.slice(0, rng.int(valid.length)))},
    {
      // an octet-stream body is not a wire the router speaks; it must answer an error, never crash
      id: 'sock.octet-junk',
      request: `POST /compact/echo HTTP/1.1\r\nHost: x\r\nContent-Type: application/octet-stream\r\nContent-Length: 6\r\n\r\n\u0000\u0000\u0000\u0080\u0000\u0000`,
    },
    {id: 'sock.proto-path', request: JSON_POST(`/${rng.pick(PROTO_NAMES)}`, valid)},
    {
      id: 'sock.garbage',
      request: Array.from({length: 8 + rng.int(200)}, () => String.fromCharCode(rng.int(0x7f))).join('') + '\r\n\r\n',
    },
    {
      id: 'sock.method',
      request: `${rng.pick(['PUT', 'DELETE', 'OPTIONS', 'HEAD', 'PATCH'])} /echoUser HTTP/1.1\r\nHost: x\r\nContent-Length: 0\r\n\r\n`,
    },
    {id: 'sock.query-huge', request: `GET /echoUser?data=${'A'.repeat(20_000)} HTTP/1.1\r\nHost: x\r\n\r\n`},
  ];
}

export interface SocketAnswer {
  status: number;
  headers: string;
  body: string;
  closed: boolean;
}

// a HEAD read keeps listening past the headers so a body the server should not send still shows
const HEAD_BODY_GRACE_MS = 50;

const isHeadRequest = (request: string) => request.startsWith('HEAD ');

export function rawSocketRequest(port: number, request: string, timeoutMs = 3000): Promise<SocketAnswer> {
  // a HEAD answer keeps the content-length a full answer would have, but never sends the body
  const headRequest = isHeadRequest(request);
  let headGrace: ReturnType<typeof setTimeout> | undefined;
  return new Promise((resolve) => {
    let data = '';
    let done = false;
    const finish = (closed: boolean) => {
      if (done) return;
      done = true;
      const status = Number(/^HTTP\/1\.1 (\d{3})/.exec(data)?.[1] ?? 0);
      const split = data.indexOf('\r\n\r\n');
      resolve({
        status,
        headers: split === -1 ? data : data.slice(0, split),
        body: split === -1 ? '' : data.slice(split + 4),
        closed,
      });
    };
    const socket = createConnection({host: '127.0.0.1', port}, () => socket.write(request, 'latin1'));
    socket.setEncoding('latin1');
    socket.on('data', (chunk) => {
      data += chunk;
      // one response is enough: the server may keep the connection open
      if (!/^HTTP\/1\.1 \d{3}/.test(data) || !/\r\n\r\n/.test(data)) return;
      if (headRequest) {
        headGrace ??= setTimeout(() => {
          socket.destroy();
          finish(false);
        }, HEAD_BODY_GRACE_MS);
      } else if (bodyComplete(data)) {
        socket.destroy();
        finish(false);
      }
    });
    socket.on('error', () => finish(true));
    socket.on('close', () => finish(true));
    setTimeout(() => {
      socket.destroy();
      finish(true);
    }, timeoutMs);
  });
}

function bodyComplete(data: string): boolean {
  const length = /content-length: (\d+)/i.exec(data);
  if (!length) return true;
  const split = data.indexOf('\r\n\r\n');
  return data.length - split - 4 >= Number(length[1]);
}

export interface SocketReport {
  port: number;
  violations: HttpViolation[];
  applied: Record<string, number>;
  close: () => Promise<void>;
}

export function checkSocketAnswer(request: string, answer: SocketAnswer): Array<[HttpOracleId, string]> {
  const out: Array<[HttpOracleId, string]> = [];
  // node itself answers 400/431 for what it cannot parse; a mion answer is a JSON envelope
  if (answer.status === 0) out.push(['SH-ENVELOPE', `no HTTP response (closed=${answer.closed})`]);
  if (answer.status >= 500) out.push(['SH-NO5XX', `status ${answer.status}`]);
  if (isHeadRequest(request)) {
    if (answer.body !== '') out.push(['SH-ENVELOPE', 'a HEAD answer carries a body']);
  } else if (/content-type: application\/json/i.test(answer.headers)) {
    try {
      const body = JSON.parse(answer.body);
      const thrown = body[MION_ROUTES.thrownErrors];
      if (answer.status >= 400 && (!thrown || typeof thrown !== 'object'))
        out.push(['SH-ENVELOPE', 'an error status without a @thrownErrors object']);
    } catch {
      out.push(['SH-ENVELOPE', 'a JSON response that does not parse']);
    }
  }
  if (LEAK_PHRASES.some((phrase) => phrase.test(answer.body))) out.push(['SH-NOLEAK', 'response text carries engine text']);
  return out;
}

/** Runs the socket attacks against the node adapter on a free port, probing liveness after each; call `close()` when done. */
export async function runSocketAttacks(
  seed: number,
  rounds = 2,
  attacks: (rng: Rng) => SocketAttack[] = socketAttacks
): Promise<SocketReport> {
  await openLane();
  resetNodeHttpOpts();
  // resetNodeHttpOpts resets the router too: register again on the fresh state
  await openLane();
  setNodeHttpOpts({port: 0, maxBodySize: 64_000});
  const server: Server = (await startNodeServer()) as Server;
  const port = (server.address() as {port: number}).port;
  const violations: HttpViolation[] = [];
  const applied: Record<string, number> = {};
  const rng = makeRng(seed);
  const alive = JSON_POST('/echoUser', JSON.stringify(validBodies.echoUser));
  for (let round = 0; round < rounds; round++) {
    for (const attack of attacks(rng)) {
      applied[attack.id] = (applied[attack.id] ?? 0) + 1;
      const push = (oracle: HttpOracleId, message: string) =>
        violations.push({oracle, attack: attack.id, seed, message, input: attack.request.slice(0, 200)});
      const started = performance.now();
      const answer = await rawSocketRequest(port, attack.request);
      if (performance.now() - started > REQUEST_BUDGET_MS * 2)
        push('SH-TIME', `took ${Math.round(performance.now() - started)} ms`);
      for (const [oracle, message] of checkSocketAnswer(attack.request, answer)) push(oracle, message);
      const probe = await rawSocketRequest(port, alive);
      if (probe.status !== 200) push('SH-ALIVE', `the next request got ${probe.status || 'no answer'}`);
    }
  }
  return {
    port,
    violations,
    applied,
    close: () => new Promise<void>((resolve) => server.close(() => resolve())),
  };
}

export function renderHttpViolations(violations: HttpViolation[], limit = 25): string {
  const lines = violations
    .slice(0, limit)
    .map((v) => `  [${v.oracle}] ${v.attack} (seed=0x${v.seed.toString(16)}): ${v.message}\n      ${v.input}`);
  if (violations.length > limit) lines.push(`  …and ${violations.length - limit} more`);
  return lines.join('\n');
}

// ############# the method + content-type gate (node adapter) #############

type GateRoute = keyof typeof gateRuns;

/** By intent: a query reads, a mutation and an intent-less route only POST */
const GATE_METHODS: Record<GateRoute, readonly string[]> = {
  save: ['POST'],
  read: ['GET', 'HEAD', 'POST'],
  ping: ['POST'],
};
const GATE_ROUTES = Object.keys(GATE_METHODS) as GateRoute[];
// node refuses lowercase and unknown names with its own 400, before mion: they must not run either
const GATE_METHOD_POOL = ['GET', 'HEAD', 'POST', 'QUERY', 'OPTIONS', 'PUT', 'DELETE', 'PATCH', 'get', 'Post', 'TRACE'];
const GATE_CONTENT_TYPES: Array<string | undefined> = [
  undefined,
  'application/json',
  'application/json; charset=utf-8',
  'APPLICATION/JSON',
  'text/plain',
  'TEXT/PLAIN;charset=UTF-8',
  'text/plain ; charset=utf-8',
  'application/x-www-form-urlencoded',
  'multipart/form-data; boundary=----x',
  'application/octet-stream',
  'text/json',
  'application/vnd.api+json',
];
const GATE_FETCH_SITES = [undefined, 'same-origin', 'none', 'same-site', 'cross-site'];
// `http://x` is the Host the wire below sends, so it reads as same-origin without Sec-Fetch-Site
const GATE_ORIGINS = [undefined, GATE_TRUSTED_ORIGIN, 'https://evil.example', 'null', 'http://x', 'not a url'];

export interface GateRequest {
  route: GateRoute;
  method: string;
  contentType: string | undefined;
  secFetchSite: string | undefined;
  origin: string | undefined;
  /** where the route's params travel: the body, the `?data=` query, or nowhere */
  carrier: 'body' | 'query' | 'none';
}

/** The oracle, written from mionSecurity's contract alone, not its code */
function gateShouldRun({route, method, contentType, secFetchSite, origin}: GateRequest): boolean {
  if (!GATE_METHODS[route].includes(method)) return false;
  if (method === 'GET' || method === 'HEAD') return true;
  const trusted = origin === GATE_TRUSTED_ORIGIN;
  const sameOrigin = secFetchSite
    ? secFetchSite === 'same-origin' || secFetchSite === 'none' || trusted
    : origin === undefined || trusted || origin === 'http://x';
  if (!sameOrigin) return false;
  if (contentType === undefined) return false;
  return contentType.split(';')[0].trim().toLowerCase() === 'application/json';
}

/** SH-GATE: a violation message when what happened is not what the rule says */
export function checkGate(request: GateRequest, ran: boolean): string | null {
  const expected = gateShouldRun(request);
  if (ran === expected) return null;
  return expected
    ? 'the route was refused although its methods and content type allow it'
    : 'the route ran although the gate must refuse it';
}

function buildGateRequest(rng: Rng): GateRequest {
  const route = rng.pick(GATE_ROUTES);
  return {
    route,
    // the whole pool alone made a POST that passes the gate only ~1% of steps
    method: rng.chance(0.5) ? rng.pick(GATE_METHODS[route]) : rng.pick(GATE_METHOD_POOL),
    contentType: rng.pick(GATE_CONTENT_TYPES),
    secFetchSite: rng.pick(GATE_FETCH_SITES),
    origin: rng.pick(GATE_ORIGINS),
    carrier: rng.pick(['body', 'query', 'none'] as const),
  };
}

function gateWire(request: GateRequest): string {
  const path = `/gate/${request.route}`;
  const id = `gate/${request.route}`;
  const body = JSON.stringify({[id]: []});
  const query = request.carrier === 'query' ? `?data=${toBase64Url(body)}` : '';
  const sent = request.carrier === 'body' ? body : '';
  const contentType = request.contentType === undefined ? '' : `Content-Type: ${request.contentType}\r\n`;
  const site = request.secFetchSite === undefined ? '' : `Sec-Fetch-Site: ${request.secFetchSite}\r\n`;
  const origin = request.origin === undefined ? '' : `Origin: ${request.origin}\r\n`;
  return (
    `${request.method} ${path}${query} HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer ok\r\n${contentType}${site}${origin}` +
    `Content-Length: ${Buffer.byteLength(sent)}\r\nConnection: close\r\n\r\n${sent}`
  );
}

export interface GateReport {
  violations: HttpViolation[];
  /** requests sent, by whether the rule said the route runs */
  outcomes: {ran: number; refused: number};
}

/** Seeded requests at the node adapter, each checked against SH-GATE; every step replays from its seed. */
export async function runGateFuzz(seed: number, iterations: number): Promise<GateReport> {
  resetNodeHttpOpts();
  await openLane();
  setNodeHttpOpts({port: 0, maxBodySize: 64_000});
  const server: Server = (await startNodeServer()) as Server;
  const port = (server.address() as {port: number}).port;
  const violations: HttpViolation[] = [];
  const outcomes = {ran: 0, refused: 0};
  try {
    const seeds = mulberry32(seed);
    for (let i = 0; i < iterations; i++) {
      const stepSeed = Math.floor(seeds() * 0xffffffff);
      const request = buildGateRequest(makeRng(stepSeed));
      const before = gateRuns[request.route];
      const wire = gateWire(request);
      const answer = await rawSocketRequest(port, wire);
      const ran = gateRuns[request.route] > before;
      outcomes[gateShouldRun(request) ? 'ran' : 'refused']++;
      const message = checkGate(request, ran);
      if (message)
        violations.push({
          oracle: 'SH-GATE',
          attack: `gate.${request.method}`,
          seed: stepSeed,
          message: `${message} (status ${answer.status})`,
          input: JSON.stringify(request),
        });
    }
  } finally {
    await new Promise<void>((resolve) => server.close(() => resolve()));
  }
  return {violations, outcomes};
}

/** Replays one gate step by the seed its violation printed. */
export function replayGateRequest(stepSeed: number): GateRequest {
  return buildGateRequest(makeRng(stepSeed));
}

// ############# tuple lane: SH-TUPLE #############

type TupleRoute = keyof typeof tupleRuns;
const TUPLE_ROUTES: TupleRoute[] = ['restSum', 'optionalNote'];
/** Params the route runs on. fixedTuples: a rest is one array in the last slot, a missing optional its marker. */
const TUPLE_VALID: Record<TupleRoute, unknown[][]> = fixedTuples
  ? {
      restSum: [
        [1, []],
        [1, [2, 3]],
      ],
      optionalNote: [
        [1, 0],
        [1, 'n'],
      ],
    }
  : {restSum: [[1], [1, 2, 3]], optionalNote: [[1], [1, 'n']]};
type TupleAttack = (params: unknown[], route: TupleRoute) => unknown[] | null;
/** Each wrong shape for a route, null where it does not apply; `x` is never a number, so no valid rest item. */
const TUPLE_ATTACKS: Record<string, TupleAttack> = fixedTuples
  ? {
      short: (params) => params.slice(0, -1),
      long: (params) => [...params, 9],
      'rest-not-array': (params) => (Array.isArray(params.at(-1)) ? [...params.slice(0, -1), 'x'] : null),
      'null-required': (params) => [null, ...params.slice(1)],
    }
  : {
      short: () => [],
      long: (params, route) => (route === 'optionalNote' ? [params[0], 'n', 9] : null),
      'rest-item-not-number': (params, route) => (route === 'restSum' ? [...params, 'x'] : null),
      'null-required': (params) => [null, ...params.slice(1)],
    };
/** The attacks a run sends, sorted: a clean run that skipped one proves nothing. */
export const TUPLE_ATTACK_NAMES = Object.keys(TUPLE_ATTACKS).sort();

export interface TupleRequest {
  route: TupleRoute;
  /** `valid` or a TUPLE_ATTACKS key */
  attack: string;
  params: unknown[];
}

function buildTupleRequest(rng: Rng): TupleRequest {
  const route = rng.pick(TUPLE_ROUTES);
  const valid = rng.pick(TUPLE_VALID[route]);
  // a third valid, so a lane that refuses everything fails too
  if (rng.chance(1 / 3)) return {route, attack: 'valid', params: valid};
  const attack = rng.pick(Object.keys(TUPLE_ATTACKS));
  const params = TUPLE_ATTACKS[attack](valid, route);
  return params ? {route, attack, params} : {route, attack: 'valid', params: valid};
}

/** SH-TUPLE: a violation message when the answer or the run count is not what the shape says */
export function checkTuple(request: TupleRequest, status: number, ran: boolean): string | null {
  if (request.attack === 'valid') return status === 200 && ran ? null : `the valid form was refused (status ${status})`;
  if (ran) return `the handler ran on a ${request.attack} params array (status ${status})`;
  return status >= 400 && status < 500 ? null : `a ${request.attack} params array answered ${status}, not a 4xx`;
}

export interface TupleReport {
  violations: HttpViolation[];
  /** requests sent, by attack */
  outcomes: Record<string, number>;
}

/** Seeded valid and wrong-shape params at the tuple routes, in process; every step replays from its seed. */
export async function runTupleWireFuzz(seed: number, iterations: number): Promise<TupleReport> {
  await openLane();
  const violations: HttpViolation[] = [];
  const outcomes: Record<string, number> = {};
  const seeds = mulberry32(seed);
  for (let i = 0; i < iterations; i++) {
    const stepSeed = Math.floor(seeds() * 0xffffffff);
    const request = buildTupleRequest(makeRng(stepSeed));
    outcomes[request.attack] = (outcomes[request.attack] ?? 0) + 1;
    const id = `tuple/${request.route}`;
    const before = tupleRuns[request.route];
    const response = await dispatchAttack({
      id,
      path: `/${id}`,
      body: JSON.stringify({[id]: request.params}),
      headers: {...AUTH_HEADERS},
    });
    const message = checkTuple(request, response.statusCode, tupleRuns[request.route] > before);
    if (message)
      violations.push({
        oracle: 'SH-TUPLE',
        attack: `tuple.${request.attack}`,
        seed: stepSeed,
        message,
        input: JSON.stringify(request),
      });
  }
  return {violations, outcomes};
}

// ############# parse parity lane: SH-PARSE-PARITY #############

export type ParseParityStrategy = 'clone' | 'mutate' | 'mutateStrict' | 'compact';
export const PARSE_PARITY_STRATEGIES: readonly ParseParityStrategy[] = ['clone', 'mutate', 'mutateStrict', 'compact'];

const PARITY_ATTACKS = [
  'valid',
  'invalid-multi',
  'invalid-date',
  'invalid-map',
  'extra-key',
  'missing-body',
  'proto-key',
  'junk',
] as const;
export type ParseParityAttack = (typeof PARITY_ATTACKS)[number];
export const PARSE_PARITY_ATTACK_NAMES: readonly ParseParityAttack[] = PARITY_ATTACKS;

export interface ParseParityRequest {
  strategy: ParseParityStrategy;
  attack: ParseParityAttack;
  /** Raw JSON string body keyed by placeholder `{ID}` (replaced with each route's id at dispatch). */
  bodyTemplate: string;
}

const VALID_PARITY_ISO = '2024-02-02T02:02:02.000Z';

function buildParseParityRequest(rng: Rng): ParseParityRequest {
  const strategy = rng.pick([...PARSE_PARITY_STRATEGIES]);
  const attack = rng.pick([...PARITY_ATTACKS]);
  const withNote = rng.chance(0.5);
  const compact = strategy === 'compact';

  let rawParams: string | undefined;
  switch (attack) {
    case 'valid':
      rawParams = compact
        ? JSON.stringify([[VALID_PARITY_ISO, [['k', 7]], 'Ada', 3, withNote ? 'hi' : 0]])
        : JSON.stringify([
            {
              createdAt: VALID_PARITY_ISO,
              tags: [['k', 7]],
              name: 'Ada',
              count: 3,
              ...(withNote ? {note: 'hi'} : {}),
            },
          ]);
      break;
    case 'invalid-multi':
      // Valid earlier Date + Map followed by invalid later fields (specifically stresses mutate/mutateStrict)
      rawParams = compact
        ? JSON.stringify([[VALID_PARITY_ISO, [['k', 7]], 123, 'bad', 0]])
        : JSON.stringify([{createdAt: VALID_PARITY_ISO, tags: [['k', 7]], name: 123, count: 'bad'}]);
      break;
    case 'invalid-date':
      rawParams = compact
        ? JSON.stringify([['not-a-date', [['k', 7]], 'Ada', 3, 0]])
        : JSON.stringify([{createdAt: 'not-a-date', tags: [['k', 7]], name: 'Ada', count: 3}]);
      break;
    case 'invalid-map':
      rawParams = compact
        ? JSON.stringify([[VALID_PARITY_ISO, 'not-entries', 'Ada', 3, 0]])
        : JSON.stringify([{createdAt: VALID_PARITY_ISO, tags: 'not-entries', name: 'Ada', count: 3}]);
      break;
    case 'extra-key':
      // Keyed object with extra property (stripped by clone, kept by mutate, rejected by mutateStrict & compact)
      rawParams = JSON.stringify([{createdAt: VALID_PARITY_ISO, tags: [['k', 7]], name: 'Ada', count: 3, extra: 'rogue'}]);
      break;
    case 'missing-body':
      return {strategy, attack, bodyTemplate: '{}'};
    case 'proto-key':
      rawParams = `[{"__proto__":{"polluted":1},"createdAt":"${VALID_PARITY_ISO}","tags":[],"name":"Ada","count":1}]`;
      break;
    case 'junk':
      rawParams = JSON.stringify(rng.chance(0.25) ? rng.pick(JUNK_VALUES) : [rng.pick(JUNK_VALUES)]);
      break;
  }
  return {strategy, attack, bodyTemplate: `{"{ID}":${rawParams}}`};
}

/** SH-PARSE-PARITY: compares a parseFailFast: true response against its parseFailFast: false twin. */
export function checkParseParity(fastId: string, fullId: string, fast: MionResponse, full: MionResponse): string | null {
  if (fast.hasErrors !== full.hasErrors)
    return `accept/reject mismatch: fast.hasErrors=${fast.hasErrors} (status ${fast.statusCode}) vs full.hasErrors=${full.hasErrors} (status ${full.statusCode})`;
  if (fast.statusCode !== full.statusCode) return `status mismatch: fast=${fast.statusCode} vs full=${full.statusCode}`;
  if (!fast.hasErrors) {
    const fastVal = JSON.stringify(fast.body[fastId]);
    const fullVal = JSON.stringify(full.body[fullId]);
    return fastVal === fullVal ? null : `success output mismatch: fast=${fastVal} vs full=${fullVal}`;
  }
  const fastErr = (fast.body[MION_ROUTES.thrownErrors] as Record<string, Record<string, unknown>> | undefined)?.[fastId];
  const fullErr = (full.body[MION_ROUTES.thrownErrors] as Record<string, Record<string, unknown>> | undefined)?.[fullId];
  if (!fastErr || !fullErr) return `missing thrown error entry: fast=${Boolean(fastErr)} full=${Boolean(fullErr)}`;
  if (fastErr.type === 'validation-error') return `fast mode leaked validation-error instead of parse-error`;
  if (fullErr.type === 'parse-error') return `full mode returned parse-error instead of validation-error`;
  if (fastErr.type === 'parse-error') {
    if (fastErr.errorData !== undefined) return `fast parse-error carried errorData`;
    if (fullErr.type === 'validation-error') {
      const typeErrors = (fullErr.errorData as {typeErrors?: unknown} | undefined)?.typeErrors;
      if (!Array.isArray(typeErrors) || typeErrors.length === 0) return `full validation-error had empty or missing typeErrors`;
      return null;
    }
    // Wire-shape mismatch (e.g. keyed object on compact) where decode+typeErrors finds no post-decode error
    if (fullErr.type === 'serialization-error') return null;
    return `fast threw parse-error but full threw unexpected '${String(fullErr.type)}'`;
  }
  return fastErr.type === fullErr.type
    ? null
    : `non-parse error mismatch: fast='${String(fastErr.type)}' vs full='${String(fullErr.type)}'`;
}

export interface ParseParityReport {
  violations: HttpViolation[];
  outcomes: Record<string, number>;
  strategies: Record<ParseParityStrategy, number>;
}

/** Seeded parity loop across all 4 strategies: parseFailFast true vs false must always agree. */
export async function runParseParityFuzz(seed: number, iterations: number): Promise<ParseParityReport> {
  await openLane();
  const violations: HttpViolation[] = [];
  const outcomes: Record<string, number> = {};
  const strategies: Record<ParseParityStrategy, number> = {clone: 0, mutate: 0, mutateStrict: 0, compact: 0};
  const seeds = mulberry32(seed);
  for (let i = 0; i < iterations; i++) {
    const stepSeed = Math.floor(seeds() * 0xffffffff);
    const request = buildParseParityRequest(makeRng(stepSeed));
    outcomes[request.attack] = (outcomes[request.attack] ?? 0) + 1;
    strategies[request.strategy]++;
    const fastId = `parseParity/${request.strategy}Fast`;
    const fullId = `parseParity/${request.strategy}Full`;
    const t0 = performance.now();
    const fastRes = await dispatchAttack({
      id: fastId,
      path: `/${fastId}`,
      body: request.bodyTemplate.replace('{ID}', fastId),
      headers: {...AUTH_HEADERS},
    });
    const t1 = performance.now();
    const fullRes = await dispatchAttack({
      id: fullId,
      path: `/${fullId}`,
      body: request.bodyTemplate.replace('{ID}', fullId),
      headers: {...AUTH_HEADERS},
    });
    const t2 = performance.now();

    for (const [label, res, ms] of [
      ['fast', fastRes, t1 - t0],
      ['full', fullRes, t2 - t1],
    ] as const) {
      for (const [oracle, message] of checkResponse(res, ms)) {
        violations.push({
          oracle,
          attack: `parseParity.${request.strategy}.${request.attack}.${label}`,
          seed: stepSeed,
          message,
          input: JSON.stringify(request),
        });
      }
    }
    const parityMsg = checkParseParity(fastId, fullId, fastRes, fullRes);
    if (parityMsg) {
      violations.push({
        oracle: 'SH-PARSE-PARITY',
        attack: `parseParity.${request.strategy}.${request.attack}`,
        seed: stepSeed,
        message: parityMsg,
        input: JSON.stringify(request),
      });
    }
  }
  return {violations, outcomes, strategies};
}
