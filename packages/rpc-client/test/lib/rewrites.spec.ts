/* ########
 * 2027 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {afterEach, describe, it, expect} from 'vitest';
import {HandlerType, HeadersSubset, type MethodWithOptsAndJitFns} from '@mionjs/core';
import type {TestServerApi} from '@mionjs/test-server';
import {initClient} from './fetchingClient.ts';
import {resetBundledMethods, setBundledMethod} from '../../src/lib/methods.ts';
import {validateSubRequest} from '../../src/lib/validation.ts';
import {TEST_SERVER_BASE_URL} from '../../globalSetup.ts';

const RAW = ' John@Example.COM ';
const CLEAN = 'john@example.com';

const clientWith = (validateParams: boolean) => {
  const client = initClient<TestServerApi>({baseURL: TEST_SERVER_BASE_URL, validateParams});
  client.middlewares.auth.onRequest((auth) => auth(new HeadersSubset({Authorization: 'REWRITE-TOKEN'})));
  return client.routes;
};

describe.each([true, false])('params the server rewrites, validateParams %s', (validateParams) => {
  const routes = clientWith(validateParams);

  it('a value that fits only once rewritten is accepted, and the caller keeps what they wrote', async () => {
    const request = routes.sanitizeEmail(RAW);
    expect(await request.typeErrors()).toEqual([]);
    const [response, error] = await request.call();
    expect(error).toBeUndefined();
    expect(response).toBe(CLEAN);
    expect(request.params[0]).toBe(RAW);
  });

  it('a type with an encoder is written from the rewritten value', async () => {
    const signup = {email: RAW, at: new Date(0), tags: new Set(['ABC'])};
    const [response, error] = await routes.sanitizeSignup(signup).call();
    expect(error).toBeUndefined();
    expect(response).toBe(`${CLEAN} 1970-01-01T00:00:00.000Z abc`);
    expect(signup).toEqual({email: RAW, at: new Date(0), tags: new Set(['ABC'])});
  });

  it('a value of the wrong type is a validation error', async () => {
    const [, error] = await routes.sanitizeEmail(42 as unknown as string).call();
    expect(error?.type).toBe('validation-error');
  });
});

describe('a union of two objects that are both rewritten', () => {
  const padded = {backup: RAW};

  it('takes a value that fits as written', async () => {
    const [response] = await clientWith(true).sanitizeContact({backup: 'John@Example.COM'}).call();
    expect(response).toBe(CLEAN);
  });

  it('local validation refuses a value that fits only once rewritten', async () => {
    const [response, error] = await clientWith(true).sanitizeContact(padded).call();
    expect(response).toBeUndefined();
    expect(error?.type).toBe('validation-error');
  });

  it('with local validation off it goes out as written, and the server rewrites it', async () => {
    const [response, error] = await clientWith(false).sanitizeContact(padded).call();
    expect(error).toBeUndefined();
    expect(response).toBe(CLEAN);
  });
});

describe('a headers middleware with body params', () => {
  afterEach(() => resetBundledMethods());

  it('checks the body params without the headers it takes first', () => {
    const seen: unknown[] = [];
    const isType = {isNoop: false, fn: (params: unknown) => !!seen.push(params)};
    const method = {id: 'tag', type: HandlerType.headersMiddleware, paramsCount: 1, headersParam: {}, paramsJitFns: {isType}};
    setBundledMethod('tag', method as unknown as MethodWithOptsAndJitFns);
    const errors = new Map();
    const params = [new HeadersSubset({a: 'b'}), 'body'];
    validateSubRequest('tag', {pointer: ['tag'], id: 'tag', isResolved: false, params}, errors);
    expect(seen).toEqual([['body']]);
    expect(errors.size).toBe(0);
  });
});
