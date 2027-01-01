/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

/// <reference lib="esnext.temporal" />
// The crafted-request tests of the security audit: one request per finding, driven through
// dispatchRoute in process. Every assertion here is a contract the sechttp fuzz lane also checks.

import {describe, it, expect, beforeEach} from 'vitest';
import {createMionRouter, resetRouter, getAllExecutablesIds, getRouteExecutable, setPlatformConfig} from '../src/router.ts';
import {dispatchRoute} from '../src/dispatch.ts';
import {headersFromRecord} from '../src/lib/headers.ts';
import {decodeQueryBody} from '../src/lib/queryBody.ts';
import {HeadersSubset, MION_BATCH_PATH, MION_ROUTES, RpcError, StatusCodes, toBase64Url, type AnyRpcError} from '@mionjs/core';
import {registerBatches, getBatch} from '../src/batches.ts';
import type * as TF from '@mionjs/run-types/formats';

const mion = createMionRouter();

type Tree = {children: Tree[]};
type DatedNode = {date: Date; child?: DatedNode};
type User = {name: string; surname: string};
type Link = {a: string; b: string; next?: Link};

/** Phrases an engine error carries that must never reach a client. */
const ENGINE_TEXT = [
  /Maximum call stack/,
  /Unexpected token/,
  /is not a function/,
  /Cannot read properties/,
  /DataView/,
  /JSON at position/,
];

/** The one key name the type engine refuses as data, so the router path is pinned on it. */
const UNSAFE_KEY = '__proto__';
/** Ordinary names a record carries, pinned here so the router stops refusing them too. */
const ORDINARY_KEYS = ['prototype', 'constructor'];
/** ROUTE names are a wider set: a route id is an object key on both ends of the wire AND a method
 *  name on the client's proxy, so all three collide with something every object already answers. */
const UNSAFE_ROUTE_NAMES = ['__proto__', 'prototype', 'constructor'];

function dispatch(path: string, body: string, urlQuery?: string, headers: Record<string, string> = {}) {
  const reqHeaders = headersFromRecord(headers);
  return dispatchRoute(path, body, reqHeaders, headersFromRecord({}), {headers: reqHeaders, body}, {}, undefined, urlQuery);
}

function thrownErrors(response: Awaited<ReturnType<typeof dispatch>>): Record<string, AnyRpcError> {
  return response.body[MION_ROUTES.thrownErrors] as Record<string, AnyRpcError>;
}

function nested(depth: number): string {
  return '{"children":['.repeat(depth) + '{"children":[]}' + ']}'.repeat(depth);
}

describe('security: request body', () => {
  const echoUser = mion.route((ctx, user: User): User => user);
  const echoTree = mion.route((ctx, tree: Tree): number => tree.children.length);
  const echoDated = mion.route((ctx, node: DatedNode): number => node.date.getTime());
  // A dynamic-key param: the decoder sweeps the arriving keys, which is where it can
  // still refuse one outright rather than leave it for validation.
  const echoBag = mion.route((ctx, bag: Record<string, string>): number => Object.keys(bag).length);

  beforeEach(() => resetRouter());

  it('a malformed JSON body gets a fixed message, never the engine text', async () => {
    mion.initRoutes({echoUser});
    const response = await dispatch('/echoUser', '{"echoUser": [{"name": "Leo", }');
    const error = thrownErrors(response)['mionDeserializeRequest'];
    expect(error.type).toBe('parsing-json-request-error');
    expect(error.publicMessage).toBe('Invalid json request body.');
    for (const phrase of ENGINE_TEXT) expect(JSON.stringify(response.body)).not.toMatch(phrase);
  });

  it.each(['null', '0', 'false', '""'])('a %s body is refused as a request body', async (body) => {
    mion.initRoutes({echoUser});
    const response = await dispatch('/echoUser', body);
    expect(thrownErrors(response)['mionDeserializeRequest']?.type).toBe('invalid-request-body');
  });

  it('a body larger than maxBodySize is a 413 before anything is parsed', async () => {
    mion.initRoutes({echoUser});
    setPlatformConfig({maxBodySize: 16});
    const response = await dispatch('/echoUser', JSON.stringify({echoUser: [{name: 'Leo', surname: 'Tungsten'}]}));
    expect(response.statusCode).toBe(StatusCodes.PAYLOAD_TOO_LARGE);
    const error = thrownErrors(response)['mionDeserializeRequest'];
    expect(error.type).toBe('request-payload-too-large');
    expect(response.headers.get('x-rpc-error')).toBe('request-payload-too-large');
  });

  it('a body inside maxBodySize is dispatched', async () => {
    mion.initRoutes({echoUser});
    setPlatformConfig({maxBodySize: 200});
    const response = await dispatch('/echoUser', JSON.stringify({echoUser: [{name: 'Leo', surname: 'Tungsten'}]}));
    expect(response.hasErrors).toBe(false);
  });

  it(`a decode failure on a '${UNSAFE_KEY}' key names the key, and still carries no engine text`, async () => {
    mion.initRoutes({echoBag});
    // The one decoder message that IS safe to pass on: mion's own constant, naming a key the caller
    // themselves sent. Telling them which key to drop beats a generic "wrong type".
    const response = await dispatch('/echoBag', `{"echoBag":[{${JSON.stringify(UNSAFE_KEY)}:"x"}]}`);
    const error = thrownErrors(response)['echoBag'];
    expect(error.type).toBe('serialization-error');
    expect(error.errorData).toEqual({deserializeError: `[mion] Unsafe property name: ${UNSAFE_KEY}`});
    for (const phrase of ENGINE_TEXT) expect(JSON.stringify(response.body)).not.toMatch(phrase);
    expect(({} as any).x).toBeUndefined();
  });

  it.each(ORDINARY_KEYS)("a '%s' key is ordinary data a record carries, not a refusal", async (key) => {
    mion.initRoutes({echoBag});
    // Both land as plain own keys, so the decoder carries them and the handler sees them. A record
    // of form fields or a translation map can hold either word.
    const response = await dispatch('/echoBag', `{"echoBag":[{"name":"Leo",${JSON.stringify(key)}:"x"}]}`);
    expect(response.hasErrors).toBe(false);
    expect((response.body as any).echoBag).toBe(2);
  });

  it('a wrong-typed value under an ordinary prototype name is refused by validation', async () => {
    mion.initRoutes({echoBag});
    // The point of carrying the key: what refuses it is the type, like any other key.
    const response = await dispatch('/echoBag', '{"echoBag":[{"constructor":9}]}');
    expect(thrownErrors(response)['echoBag'].type).toBe('parse-error');
  });

  it('a wrong-shaped param is refused by validation, not by a throw out of the decoder', async () => {
    mion.initRoutes({echoDated});
    // A null where an object belongs must yield a typed parse-error, never an engine throw.
    const response = await dispatch('/echoDated', JSON.stringify({echoDated: [null]}));
    const error = thrownErrors(response)['echoDated'];
    expect(error.type).toBe('parse-error');
    for (const phrase of ENGINE_TEXT) expect(JSON.stringify(response.body)).not.toMatch(phrase);
  });

  it('a request nested deeper than the validator can walk is a typed error, not an unknown one', async () => {
    mion.initRoutes({echoTree});
    setPlatformConfig({maxBodySize: 16_000_000});
    const response = await dispatch('/echoTree', `{"echoTree":[${nested(200_000)}]}`);
    const error = thrownErrors(response)['echoTree'];
    expect(error.type).toBe('request-nesting-too-deep');
    expect(response.statusCode).toBe(StatusCodes.UNEXPECTED_ERROR);
    for (const phrase of ENGINE_TEXT) expect(JSON.stringify(response.body)).not.toMatch(phrase);
  });

  it('a request nested deeper than the decoder can walk is the same typed error', async () => {
    mion.initRoutes({echoDated});
    setPlatformConfig({maxBodySize: 16_000_000});
    const depth = 200_000;
    const body =
      '{"date":"2024-01-01T00:00:00.000Z","child":'.repeat(depth) + '{"date":"2024-01-01T00:00:00.000Z"}' + '}'.repeat(depth);
    const response = await dispatch('/echoDated', `{"echoDated":[${body}]}`);
    const error = thrownErrors(response)['echoDated'];
    expect(error.type).toBe('request-nesting-too-deep');
  });

  // A stack this deep is fine to walk: what grows is the list, one copied path per error.
  it('a request whose error list would fill the memory is the same typed error', async () => {
    const listAll = mion.route((ctx, link: Link): string => link.a, {parseFailFast: false});
    // `mutate` decodes and validates in two steps
    const listAllMutate = mion.route((ctx, link: Link): string => link.a, {parseFailFast: false, parser: 'mutate'});
    mion.initRoutes({listAll, listAllMutate});
    for (const id of ['listAll', 'listAllMutate']) {
      const links = (depth: number) => `{"${id}":[${'{"next":'.repeat(depth)}{}${'}'.repeat(depth)}]}`;
      const tooDeep = await dispatch(`/${id}`, links(1500));
      expect(thrownErrors(tooDeep)[id].type).toBe('request-nesting-too-deep');
      const error = thrownErrors(await dispatch(`/${id}`, links(300)))[id];
      expect(error.type).toBe('validation-error');
      expect((error.errorData as {typeErrors: unknown[]}).typeErrors).toHaveLength(602);
    }
  });

  it('a transform that runs out of stack is the same typed error, not a skipped transform', async () => {
    type Padded = TF.Transform<TF.String<{maxLength: 5}>, {trim: true}>;
    mion.initRoutes({trimmed: mion.route((ctx, text: Padded): string => text, {parseFailFast: false})});
    const transform = getRouteExecutable('trimmed')!.paramsJitFns.formatTransform!;
    const original = transform.fn;
    const fillStack = (): unknown => [fillStack()];
    transform.fn = fillStack as typeof transform.fn;
    try {
      const response = await dispatch('/trimmed', '{"trimmed":["too long"]}');
      expect(thrownErrors(response)['trimmed'].type).toBe('request-nesting-too-deep');
    } finally {
      transform.fn = original;
    }
  });

  it('a badly written Temporal value is a wrong value, not a deep one', async () => {
    const day = mion.route((ctx, on: Temporal.PlainDate): number => on.day);
    const dayListed = mion.route((ctx, on: Temporal.PlainDate): number => on.day, {parseFailFast: false});
    const dayMutate = mion.route((ctx, on: Temporal.PlainDate): number => on.day, {parseFailFast: false, parser: 'mutate'});
    mion.initRoutes({day, dayListed, dayMutate});
    // The engine throws a RangeError here too.
    for (const id of ['day', 'dayListed', 'dayMutate']) {
      const response = await dispatch(`/${id}`, `{"${id}":["nope"]}`);
      expect(thrownErrors(response)[id].type).toBe('serialization-error');
    }
  });

  it('prototype-named route ids in the body are just unknown entries', async () => {
    mion.initRoutes({echoUser});
    // Raw JSON, not JSON.stringify: a `__proto__` key in an object literal is the prototype
    // setter, so the name would never reach the wire.
    const keys = UNSAFE_ROUTE_NAMES.map((key) => `${JSON.stringify(key)}:{"x":1}`).join(',');
    const response = await dispatch('/echoUser', `{${keys},"echoUser":[{"name":"a","surname":"b"}]}`);
    expect(response.hasErrors).toBe(false);
    expect(response.body.echoUser).toEqual({name: 'a', surname: 'b'});
    expect(({} as any).x).toBeUndefined();
  });
});

describe('security: query body', () => {
  it.each(['data=!', 'data=a', 'data=YQ=', 'data=%%%', 'data=YW..Jj'])(
    '%s is a typed error instead of an atob throw',
    (urlQuery) => {
      let caught: unknown;
      try {
        decodeQueryBody(urlQuery);
      } catch (err) {
        caught = err;
      }
      expect(caught).toBeInstanceOf(RpcError);
      expect((caught as AnyRpcError).type).toBe('invalid-query-body');
      expect((caught as AnyRpcError).statusCode).toBe(StatusCodes.UNEXPECTED_ERROR);
    }
  );

  it('a well-formed value still decodes, with or without padding', () => {
    expect(decodeQueryBody(`data=${toBase64Url('{"a":1}')}`)).toBe('{"a":1}');
    expect(decodeQueryBody('data=eyJhIjoxfQ==')).toBe('{"a":1}');
  });
});

describe('security: error envelope', () => {
  beforeEach(() => resetRouter());

  it('an app error type with header-breaking characters never reaches the x-rpc-error header', async () => {
    const boom = mion.route((ctx): void => {
      throw new RpcError({type: 'bad\r\nx-injected: 1', publicMessage: 'boom'});
    });
    mion.initRoutes({boom});
    const response = await dispatch('/boom', '{"boom":[]}');
    expect(response.headers.get('x-rpc-error')).toBe('unknown-error');
    expect(thrownErrors(response)['boom'].type).toBe('bad\r\nx-injected: 1');
  });

  it('a well-formed app error type is the header value', async () => {
    const boom = mion.route((ctx): void => {
      throw new RpcError({type: 'my-app:not.found', publicMessage: 'boom'});
    });
    mion.initRoutes({boom});
    const response = await dispatch('/boom', '{"boom":[]}');
    expect(response.headers.get('x-rpc-error')).toBe('my-app:not.found');
  });

  it('a headers middleware only writes its own keys, never inherited ones', async () => {
    const poisoned = Object.create({'x-inherited': 'leak'}) as Record<string, string>;
    poisoned['x-own'] = 'ok';
    const setHeaders = mion.headersMiddleware(
      (ctx, h: HeadersSubset<'x-req'>): HeadersSubset<'x-own'> => new HeadersSubset(poisoned as any)
    );
    const hello = mion.route((ctx): string => 'hello');
    mion.initRoutes({setHeaders, hello});
    const response = await dispatch('/hello', '{"hello":[]}', undefined, {'x-req': '1'});
    expect(response.headers.get('x-own')).toBe('ok');
    expect(response.headers.get('x-inherited')).toBeUndefined();
  });
});

describe('security: route registration and metadata', () => {
  beforeEach(() => resetRouter());

  it.each(UNSAFE_ROUTE_NAMES)("refuses '%s' as a route name", async (name) => {
    const routes = {dir: {[name]: mion.route((ctx): string => 'x')}};
    expect(() => mion.initRoutes(routes)).toThrow(`Invalid route: dir/${name}. '${name}' is not a valid route name.`);
  });

  it('the executable id list is refreshed by initRoutes, even when it was read before', async () => {
    // the list is memoized: reading it before the routes exist must not freeze it empty
    expect(getAllExecutablesIds()).toEqual([]);
    mion.initRoutes({first: mion.route((ctx): string => 'a'), second: mion.route((ctx): string => 'b')});
    expect(getAllExecutablesIds()).toContain('first');
    expect(getAllExecutablesIds()).toContain('second');
  });
});

describe('security: batches', () => {
  const routeA = mion.route((ctx): string => 'A');
  const routeB = mion.route((ctx): string => 'B');

  beforeEach(() => resetRouter());

  it('the chains are keyed on the transformed paths, so two tenants never share a chain', async () => {
    createMionRouter({
      pathTransform: (req: {headers: {get(name: string): string | null | undefined}}, path: string) =>
        path === '/shared' ? (req.headers.get('x-tenant') === 'a' ? '/routeA' : '/routeB') : path,
    }).initRoutes({routeA, routeB});
    registerBatches({tenantBatch: {routes: ['shared']}});
    const first = await dispatch(MION_BATCH_PATH, '{}', 'id=tenantBatch', {'x-tenant': 'a'});
    const second = await dispatch(MION_BATCH_PATH, '{}', 'id=tenantBatch', {'x-tenant': 'b'});
    expect(first.body.routeA).toBe('A');
    expect(first.body.routeB).toBeUndefined();
    expect(second.body.routeB).toBe('B');
    expect(second.body.routeA).toBeUndefined();
    expect(getBatch('tenantBatch')!.chains.size).toBe(2);
  });

  it('an unknown id is refused before the body is parsed', async () => {
    mion.initRoutes({routeA});
    // a body that would fail to parse: the id check comes first, so the body is never read
    const response = await dispatch(MION_BATCH_PATH, '{not json', 'id=unknown');
    expect(response.statusCode).toBe(StatusCodes.NOT_FOUND);
    expect(thrownErrors(response)[MION_ROUTES.batchNotFound]).toMatchObject({type: 'batch-unknown-id'});
    expect(thrownErrors(response)['mionDeserializeRequest']).toBeUndefined();
  });

  it.each([
    ['junk base64', `id=${toBase64Url('not json')}`],
    ['a prototype name', 'id=__proto__'],
    ['10 KB of A', `id=${'A'.repeat(10_000)}`],
    ['invalid percent-encoding', 'id=%E0%A4%A'],
    ['no id parameter', 'data=abc'],
    ['no query string', undefined],
  ])('a junk id (%s) is batch-unknown-id and keeps the engine text off the wire', async (_label, urlQuery) => {
    mion.initRoutes({routeA});
    registerBatches({real: {routes: ['routeA']}});
    const response = await dispatch(MION_BATCH_PATH, '{}', urlQuery);
    expect(response.statusCode).toBe(StatusCodes.NOT_FOUND);
    expect(thrownErrors(response)[MION_ROUTES.batchNotFound]).toMatchObject({type: 'batch-unknown-id'});
    for (const phrase of ENGINE_TEXT) expect(JSON.stringify(response.body)).not.toMatch(phrase);
    expect(JSON.stringify(response.body)).not.toMatch(/URI malformed/);
  });

  it('the id is never echoed in the public message', async () => {
    mion.initRoutes({routeA});
    const id = 'secretTenantBatchId';
    const response = await dispatch(MION_BATCH_PATH, '{}', `id=${id}`);
    const error = thrownErrors(response)[MION_ROUTES.batchNotFound];
    expect(error).toMatchObject({type: 'batch-unknown-id'});
    expect(error.publicMessage).not.toContain(id);
    expect(JSON.stringify(response.body)).not.toContain(id);
  });
});

describe('security: middleware metadata is not access control', () => {
  it('a middleware with no params and no return is the only thing hidden from the client', async () => {
    resetRouter();
    const silent = mion.middleware((ctx): void => undefined);
    const withParams = mion.middleware((ctx, token: string): void => undefined);
    mion.initRoutes({silent, withParams, open: mion.route((ctx): string => 'x')});
    expect(getAllExecutablesIds()).toEqual(expect.arrayContaining(['silent', 'withParams', 'open']));
  });
});

describe('security: a return value that fails to encode', () => {
  it('names the route, never its return type', async () => {
    resetRouter();
    type SecretShape = {when: Date};
    const mion = createMionRouter();
    mion.initRoutes({broken: mion.route((): SecretShape => ({when: 'not a date'}) as unknown as SecretShape)});
    const response = await dispatchRoute('/broken', '{}', headersFromRecord({}), headersFromRecord({}), {}, {});
    const error = response.body[MION_ROUTES.thrownErrors]?.broken;
    expect(error?.type).toBe('prepare-for-json-response-error');
    expect(error?.publicMessage).toBe('Failed to prepare the return value of broken for JSON.');
    expect(JSON.stringify(response.body)).not.toContain('SecretShape');
  });
});
