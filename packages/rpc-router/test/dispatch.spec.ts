/* ########
 * 2022 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expect, beforeEach, vi} from 'vitest';
import {createMionRouter, resetRouter, getRouteExecutable, getMiddlewareExecutable} from '../src/router.ts';
import {dispatchRoute} from '../src/dispatch.ts';
import type {Email, Lowercase, String as StringFormat, Transform} from '@mionjs/run-types/formats';
import {CallContext, MionHeaders} from '../src/types/context.ts';
import {Routes} from '../src/types/general.ts';
import type {HeadersMethod} from '../src/types/remoteMethods.ts';
import {
  HeadersSubset,
  RpcError,
  TypedError,
  MION_ROUTES,
  StatusCodes,
  toBase64Url,
  trustedHeadersSubset,
  type AnyRpcError,
  type ValidationErrorData,
} from '@mionjs/core';
import {headersFromRecord} from '../src/lib/headers.ts';
import {fixedTuples} from './support/fixedTuples.ts';
import {findMionQueryParam} from '../src/lib/urlQuery.ts';

const shared = {auth: {me: null as any}};
const getSharedData = (): typeof shared => shared;
const mion = createMionRouter({sharedDataFactory: getSharedData});

type RawRequest = {
  headers: MionHeaders;
  body: string;
};

describe('Dispatch routes', () => {
  type SimpleUser = {
    name: string;
    surname: string;
  };
  type DataPoint = {
    date: Date;
  };
  const myApp = {
    cloudLogs: {
      log: (): null => null,
      error: (): null => null,
    },
    db: {
      changeUserName: (user: SimpleUser): SimpleUser => ({name: 'LOREM', surname: user.surname}),
    },
  };

  const changeUserName = mion.route((ctx, user: SimpleUser): SimpleUser => {
    return myApp.db.changeUserName(user);
  });

  const getSameDate = mion.route((ctx, data: DataPoint): DataPoint => {
    return data;
  });

  const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>): void | RpcError<'not-authorized'> => {
    const token = h.headers.Authorization;
    if (token !== '1234')
      return new RpcError({
        publicMessage: 'Not Authorized',
        type: 'not-authorized',
      });
  });

  const getDefaultRequest = (path: string, params?): RawRequest => ({
    headers: headersFromRecord({}),
    body: JSON.stringify({[path]: params}),
  });

  beforeEach(() => resetRouter());

  describe('success path should', () => {
    it('read data from body & route', async () => {
      mion.initRoutes({changeUserName});

      const id = 'changeUserName';
      const request = getDefaultRequest(id, [{name: 'Leo', surname: 'Tungsten'}]);

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      expect(response.body[id]).toEqual({name: 'LOREM', surname: 'Tungsten'});
    });

    it('read data from header & middleware', async () => {
      mion.initRoutes({auth, changeUserName});

      const request: RawRequest = {
        headers: headersFromRecord({Authorization: '1234'}),
        body: JSON.stringify({changeUserName: [{name: 'Leo', surname: 'Tungsten'}]}),
      };

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      expect(response.hasErrors).toBeFalsy();
      expect(response.body).toEqual({changeUserName: {name: 'LOREM', surname: 'Tungsten'}});
    });

    // when the body is an array we assume it's a single route call and we have to reconstruct the body
    // http://my-api.com/route1 [p1, p2, p3] => {route1: [p1, p2, p3]}
    it('read data from body & route, when the body is a single array we should reconstruct full body request', async () => {
      mion.initRoutes({changeUserName});

      const id = 'changeUserName';
      const request = {
        headers: headersFromRecord({}),
        body: JSON.stringify([{name: 'Leo', surname: 'Tungsten'}]),
      };

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      expect(response.body[id]).toEqual({name: 'LOREM', surname: 'Tungsten'});
    });

    it('request and response headers are case insensitive', async () => {
      const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>): HeadersSubset<'User-Id'> => {
        const token = h.headers.Authorization;
        return new HeadersSubset({'User-Id': token === '1234' ? 'MyUser-Id' : 'Unknown'});
      });
      mion.initRoutes({auth, changeUserName});

      const request: RawRequest = {
        headers: headersFromRecord({AuThoriZatioN: '1234'}),
        body: JSON.stringify({changeUserName: [{name: 'Leo', surname: 'Tungsten'}]}),
      };

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      expect(response.hasErrors).toBeFalsy();
      expect(response.headers.get('user-id')).toEqual('MyUser-Id');
    });

    describe('returned headers are checked when the HeadersSubset is built', () => {
      const callChangeUserName = () =>
        dispatchRoute(
          '/changeUserName',
          JSON.stringify({changeUserName: [{name: 'Leo', surname: 'Tungsten'}]}),
          headersFromRecord({Authorization: '1234'}),
          headersFromRecord({}),
          {},
          {}
        );

      it('sends a returned header that matches its type', async () => {
        const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>): HeadersSubset<'User-Id'> => {
          return new HeadersSubset({'User-Id': 'MyUser-Id'});
        });
        mion.initRoutes({auth, changeUserName});
        const response = await callChangeUserName();
        expect(response.hasErrors).toBeFalsy();
        expect(response.headers.get('user-id')).toEqual('MyUser-Id');
      });

      it('fails the call and never sends a header whose value is not a string', async () => {
        const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>): HeadersSubset<'User-Id'> => {
          return new HeadersSubset({'User-Id': 1234 as any as string});
        });
        mion.initRoutes({auth, changeUserName});
        const response = await callChangeUserName();
        expect(response.hasErrors).toBe(true);
        expect(response.statusCode).toBe(StatusCodes.UNEXPECTED_ERROR);
        expect(response.headers.get('user-id')).toBeUndefined();
        expect(response.body.changeUserName).toBeUndefined();
        const thrown = response.body[MION_ROUTES.thrownErrors]?.auth as AnyRpcError;
        expect(thrown?.type).toBe('headers-validation-error');
        expect(thrown?.publicMessage).toBe('Invalid headers, validation failed.');
      });

      it('fails the call when a required header is missing', async () => {
        const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>): HeadersSubset<'User-Id'> => {
          return new HeadersSubset({} as {'User-Id': string});
        });
        mion.initRoutes({auth, changeUserName});
        const response = await callChangeUserName();
        expect(response.hasErrors).toBe(true);
        expect((response.body[MION_ROUTES.thrownErrors]?.auth as AnyRpcError)?.type).toBe('headers-validation-error');
      });

      it('checks headers returned by a route too', async () => {
        const getTag = mion.route((ctx): HeadersSubset<'X-Tag'> => new HeadersSubset({'X-Tag': null as any as string}));
        mion.initRoutes({getTag});
        const response = await dispatchRoute('/getTag', '{}', headersFromRecord({}), headersFromRecord({}), {}, {});
        expect(response.hasErrors).toBe(true);
        expect((response.body[MION_ROUTES.thrownErrors]?.getTag as AnyRpcError)?.type).toBe('headers-validation-error');
      });

      it('runs no check after the handler returns', async () => {
        const getTag = mion.route((ctx): HeadersSubset<'X-Tag'> => trustedHeadersSubset({} as {'X-Tag': string}));
        mion.initRoutes({getTag});
        const response = await dispatchRoute('/getTag', '{}', headersFromRecord({}), headersFromRecord({}), {}, {});
        expect(response.hasErrors).toBeFalsy();
        expect(response.headers.get('x-tag')).toBeUndefined();
      });
    });

    it('checks request headers once, with the headers middleware own check', async () => {
      const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>): void => undefined);
      mion.initRoutes({auth, changeUserName});
      const isType = (getMiddlewareExecutable('auth') as HeadersMethod).headersParam.jitFns.isType as {
        fn: (value: unknown) => boolean;
      };
      const check = isType.fn;
      let checks = 0;
      isType.fn = (value) => (checks++, check(value));
      const call = (headers: Record<string, string>) =>
        dispatchRoute(
          '/changeUserName',
          JSON.stringify({changeUserName: [{name: 'Leo', surname: 'Tungsten'}]}),
          headersFromRecord(headers),
          headersFromRecord({}),
          {},
          {}
        );
      expect((await call({Authorization: '1234'})).hasErrors).toBeFalsy();
      expect(checks).toBe(1);
      const response = await call({});
      // the request map is wrapped unchecked, so the error is the headers middleware's own, never the constructor's
      expect((response.body[MION_ROUTES.thrownErrors]?.auth as AnyRpcError)?.type).toBe('parse-error');
      expect(checks).toBe(2);
    });

    it('should be able to accept request headers and regular rpc params', async () => {
      const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>, userId: string): string => userId);
      mion.initRoutes({auth, changeUserName});

      const request: RawRequest = {
        headers: headersFromRecord({AuThoriZatioN: 'bearer-token-1234'}),
        body: JSON.stringify({
          auth: ['user-1234'],
          changeUserName: [{name: 'Leo', surname: 'Tungsten'}],
        }),
      };

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      expect(response.hasErrors).toBeFalsy();
      expect(response.body.auth).toEqual('user-1234');
    });

    it('validates the regular rpc params of a headers middleware', async () => {
      let runs = 0;
      const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>, userId: string): string => (runs++, userId));
      mion.initRoutes({auth, changeUserName});

      const request: RawRequest = {
        headers: headersFromRecord({Authorization: 'bearer-token-1234'}),
        body: JSON.stringify({auth: [123], changeUserName: [{name: 'Leo', surname: 'Tungsten'}]}),
      };

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      expect(runs).toBe(0);
      expect(response.body[MION_ROUTES.thrownErrors]?.auth?.type).toBe('parse-error');
    });

    it('wrong-shaped params fail fast with a parse-error that keeps expected, path and got private', async () => {
      mion.initRoutes({changeUserName});
      const body = JSON.stringify({changeUserName: [{name: 'Leo', surname: 7}]});
      const response = await dispatchRoute('/changeUserName', body, headersFromRecord({}), headersFromRecord({}), {}, {});
      expect(response.body[MION_ROUTES.thrownErrors]?.changeUserName).toEqual({
        'mion@isΣrrθr': true,
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        type: 'parse-error',
        publicMessage: `Invalid params in 'changeUserName', validation failed.`,
      });
      // the parser error dispatch keeps as originalError, never sent to the client
      const {parse} = getRouteExecutable('changeUserName')!.paramsJitFns.json;
      let parseErr: unknown;
      try {
        parse.fn([{name: 'Leo', surname: 7}]);
      } catch (err) {
        parseErr = err;
      }
      expect((parseErr as Error).message).toBe('rt-parse-validation-error: expected string at $[0].surname, got number');
    });

    it('a union param with an unknown member index fails fast with a parse-error', async () => {
      const when = mion.route((ctx, at: Date | bigint): string => String(at));
      mion.initRoutes({when});
      const body = JSON.stringify({when: [[99, 'x']]});
      const response = await dispatchRoute('/when', body, headersFromRecord({}), headersFromRecord({}), {}, {});
      expect(response.body[MION_ROUTES.thrownErrors]?.when).toMatchObject({type: 'parse-error'});
    });

    it('if there are no params input field can be omitted', async () => {
      mion.initRoutes({sayHello: mion.route((): string => 'hello')});

      const path = '/sayHello';
      const id = 'sayHello';
      const request1: RawRequest = {headers: headersFromRecord({}), body: ''};
      const request2: RawRequest = {headers: headersFromRecord({}), body: '{}'};
      const request3: RawRequest = {headers: headersFromRecord({}), body: '{"sayHello": null}'};

      const response1 = await dispatchRoute(path, request1.body, request1.headers, headersFromRecord({}), request1, {});
      const response2 = await dispatchRoute(path, request2.body, request2.headers, headersFromRecord({}), request2, {});
      const response3 = await dispatchRoute(path, request3.body, request3.headers, headersFromRecord({}), request3, {});

      expect(response1.body[id]).toEqual('hello');
      expect(response2.body[id]).toEqual('hello');
      expect(response3.body[id]).toEqual('hello');
    });

    // Pins WHEN an absent params slot may skip validation: only when every declared param is
    // optional. A required param missing from the body must still be rejected, never passed as
    // undefined to the handler.
    it('omitting the params of an all-optional handler is valid, a required one is not', async () => {
      const allOptional = mion.route((ctx, page?: number, filter?: string): string => `${page ?? 0}:${filter ?? ''}`);
      const oneRequired = mion.route((ctx, id: string, page?: number): string => `${id}:${page ?? 0}`);
      mion.initRoutes({allOptional, oneRequired});

      const noBody: RawRequest = {headers: headersFromRecord({}), body: '{}'};

      const okResponse = await dispatchRoute('/allOptional', noBody.body, noBody.headers, headersFromRecord({}), noBody, {});
      expect(okResponse.hasErrors).toBe(false);
      expect(okResponse.body.allOptional).toEqual('0:');

      const failResponse = await dispatchRoute('/oneRequired', noBody.body, noBody.headers, headersFromRecord({}), noBody, {});
      expect(failResponse.hasErrors).toBe(true);
      expect(failResponse.body[MION_ROUTES.thrownErrors]?.oneRequired).toEqual({
        'mion@isΣrrθr': true,
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        type: 'parse-error',
        publicMessage: `Invalid params in 'oneRequired', validation failed.`,
      });
    });

    it('transform the path before finding a route', async () => {
      const publicPath = '/api/v1/Hello';
      const method = 'GET';
      const routeId = 'getHello';
      const request = {
        method,
        ...getDefaultRequest(routeId, []),
      };
      const options = {
        sharedDataFactory: getSharedData,
        pathTransform: (req, path: string): string => {
          const rPath = path.replace(`${options.basePath}/`, `${options.basePath}/${req.method.toLowerCase()}`);
          return rPath;
        },
        basePath: 'api/v1',
      };
      createMionRouter(options).initRoutes({
        getHello: mion.route((): string => 'hello'), // GET api/v1/Hello
      });

      const response = await dispatchRoute(publicPath, request.body, request.headers, headersFromRecord({}), request, {});
      expect(response.body[routeId]).toEqual('hello');
    });

    it('dispatch routes with prefix', async () => {
      createMionRouter({
        sharedDataFactory: getSharedData,
        basePath: 'api/v1',
      }).initRoutes({changeUserName});

      const id = 'changeUserName';
      const request = getDefaultRequest(id, [{name: 'Leo', surname: 'Tungsten'}]);

      const response = await dispatchRoute(
        '/api/v1/changeUserName',
        request.body,
        request.headers,
        headersFromRecord({}),
        request,
        {}
      );
      expect(response.body[id]).toEqual({name: 'LOREM', surname: 'Tungsten'});
    });

    it('return not-found for route without prefix when prefix is configured', async () => {
      createMionRouter({
        sharedDataFactory: getSharedData,
        basePath: 'api/v1',
      }).initRoutes({changeUserName});

      const request = getDefaultRequest('changeUserName', [{name: 'Leo', surname: 'Tungsten'}]);

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      // Should hit not-found since the path doesn't include the prefix
      const error = response.body[MION_ROUTES.thrownErrors]?.[MION_ROUTES.notFound] as AnyRpcError;
      expect(error).toBeDefined();
      expect(error.type).toEqual('route-not-found');
    });

    it('support async handlers and ensure execution in order', async () => {
      const id = 'sumTwo';
      const routes = {
        sumTwo: mion.route(async (ctx, val: number): Promise<number> => {
          return new Promise((resolve) => {
            setTimeout(() => {
              resolve(val + 2);
            }, 500);
          });
        }),
        totals: mion.middleware((ctx: CallContext): string => {
          // is sumTwo is not executed in order then `ctx.response.body.sumTwo` would be undefined here
          return `the total is ${ctx.response.body[id]}`;
        }),
      } satisfies Routes;
      mion.initRoutes(routes);

      const request = getDefaultRequest(id, [2]);
      const response = await dispatchRoute('/sumTwo', request.body, request.headers, headersFromRecord({}), request, {});
      expect(response.body[id]).toEqual(4);
      expect(response.body['totals']).toEqual('the total is 4');
    });
  });

  describe('fail path should', () => {
    it('return an error if no route is found', async () => {
      createMionRouter({sharedDataFactory: getSharedData}).initRoutes({
        changeUserName,
      });

      const request = getDefaultRequest('abcd', [{name: 'Leo', surname: 'Tungsten'}]);

      const response = await dispatchRoute('/abcd', request.body, request.headers, headersFromRecord({}), request, {});
      // Not-found errors are returned by the not-found route and stored in thrownErrors
      const error = response.body[MION_ROUTES.thrownErrors]?.[MION_ROUTES.notFound];
      // the serialized body holds the error's WIRE shape (the encoder's projection of the declared
      // RpcError), never the live instance: `message` and the fatal brand never travel.
      expect(error).toEqual({
        'mion@isΣrrθr': true,
        statusCode: StatusCodes.NOT_FOUND,
        type: 'route-not-found',
        publicMessage: 'Route not found',
      });
    });

    it('return an error if data is missing from header', async () => {
      mion.initRoutes({auth, changeUserName});

      const request = getDefaultRequest('changeUserName', [{name: 'Leo', surname: 'Tungsten'}]);

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      // Validation errors are unexpected errors (not part of return type union)
      const error = response.body[MION_ROUTES.thrownErrors]?.auth;
      // the serialized body holds the error's WIRE shape (the encoder's projection of the declared
      // RpcError), never the live instance: `message` and the fatal brand are non-enumerable and
      // have never travelled.
      expect(error).toEqual({
        'mion@isΣrrθr': true,
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        type: 'parse-error',
        publicMessage: `Invalid params in 'auth', validation failed.`,
      });
    });

    it('return an error if body is not the correct type', async () => {
      mion.initRoutes({changeUserName});

      const request: RawRequest = {
        headers: headersFromRecord({}),
        body: '1234',
      };

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      const error = response.body[MION_ROUTES.thrownErrors]?.['mionDeserializeRequest'];
      expect(error).toEqual({
        'mion@isΣrrθr': true,
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        type: 'invalid-request-body',
        publicMessage: 'Wrong request body. Expecting a body containing the route name and parameters.',
      });

      const request2: RawRequest = {
        headers: headersFromRecord({}),
        body: '{-12',
      };

      const response2 = await dispatchRoute(
        '/changeUserName',
        request2.body,
        request2.headers,
        headersFromRecord({}),
        request2,
        {}
      );
      const errorResp = response2.body[MION_ROUTES.thrownErrors]?.['mionDeserializeRequest'];
      expect(errorResp).toMatchObject({
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        'mion@isΣrrθr': true,
        type: 'parsing-json-request-error',
        publicMessage: 'Invalid json request body.', // fixed text: the engine's message names the input and stays server-side
      });
    });

    it('return an error if data is missing from body', async () => {
      mion.initRoutes({changeUserName});

      const request = getDefaultRequest('changeUserName', []);

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      // Validation errors are unexpected errors (not part of return type union)
      const error = response.body[MION_ROUTES.thrownErrors]?.changeUserName;
      expect(error).toEqual({
        'mion@isΣrrθr': true,
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        type: 'parse-error',
        publicMessage: `Invalid params in 'changeUserName', validation failed.`,
      });
    });

    it("return an error if can't deserialize method", async () => {
      mion.initRoutes({getSameDate});

      const request = getDefaultRequest('getSameDate', []);

      const response = await dispatchRoute('/getSameDate', request.body, request.headers, headersFromRecord({}), request, {});
      const error = response.body[MION_ROUTES.thrownErrors]?.['getSameDate'];
      expect(error).toMatchObject({
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        'mion@isΣrrθr': true,
        type: 'parse-error',
        publicMessage: `Invalid params in 'getSameDate', validation failed.`,
      });
    });

    // Params with no optional or rest item are their own JSON, so validation refuses another length. With fixedTuples
    // the decoder refuses a short or flat array of the others (an early send without metadata) so the client resends.
    it('refuse a params array of the wrong length', async () => {
      const tagged = mion.route((ctx, id: number, note?: string, ...tags: string[]): string => `${id}:${note}:${tags}`);
      mion.initRoutes({changeUserName, tagged});
      const cases: Array<[string, unknown[], string]> = [
        ['changeUserName', [], 'parse-error'],
        ['changeUserName', [{name: 'a', surname: 'b'}, 1], 'parse-error'],
      ];
      if (fixedTuples) cases.push(['tagged', [1], 'serialization-error'], ['tagged', [1, 'a', 'b', 'c'], 'serialization-error']);
      for (const [id, params, type] of cases) {
        const request = getDefaultRequest(id, params);
        const response = await dispatchRoute(`/${id}`, request.body, request.headers, headersFromRecord({}), request, {});
        expect(response.body[MION_ROUTES.thrownErrors]?.[id], `${id} ${JSON.stringify(params)}`).toMatchObject({type});
      }
      const request = getDefaultRequest('tagged', fixedTuples ? [1, 0, ['a', 'b']] : [1, null, 'a', 'b']);
      const response = await dispatchRoute('/tagged', request.body, request.headers, headersFromRecord({}), request, {});
      expect(response.body.tagged).toEqual('1:undefined:a,b');
    });

    it('read the params of each parser strategy the same way', async () => {
      const tagMutate = mion.route((ctx, id: number, note?: string, ...tags: string[]): string => `${id}:${note}:${tags}`, {
        parser: {params: 'mutate'},
      });
      const tagStrict = mion.route((ctx, id: number, note?: string, ...tags: string[]): string => `${id}:${note}:${tags}`, {
        parser: {params: 'mutateStrict'},
      });
      const tagCompact = mion.route((ctx, id: number, note?: string, ...tags: string[]): string => `${id}:${note}:${tags}`, {
        parser: {params: 'compact'},
      });
      mion.initRoutes({tagMutate, tagStrict, tagCompact});
      for (const id of ['tagMutate', 'tagStrict', 'tagCompact']) {
        const short = getDefaultRequest(id, [1, 'a']);
        const answer = await dispatchRoute(`/${id}`, short.body, short.headers, headersFromRecord({}), short, {});
        if (fixedTuples) expect(answer.body[MION_ROUTES.thrownErrors]?.[id], id).toMatchObject({type: 'serialization-error'});
        else expect(answer.body[id], id).toEqual('1:a:');
        const full = getDefaultRequest(id, fixedTuples ? [1, 0, ['a', 'b']] : [1, null, 'a', 'b']);
        const response = await dispatchRoute(`/${id}`, full.body, full.headers, headersFromRecord({}), full, {});
        expect(response.body[id], id).toEqual('1:undefined:a,b');
      }
    });

    it('read the body params of a headers middleware, its headers param left out', async () => {
      const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>, note?: string): string => `${note}`);
      mion.initRoutes({auth, changeUserName});
      const send = (authParams: unknown[]) => {
        const request: RawRequest = {
          headers: headersFromRecord({Authorization: 'bearer-token-1234'}),
          body: JSON.stringify({auth: authParams, changeUserName: [{name: 'Leo', surname: 'Tungsten'}]}),
        };
        return dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      };
      // fixedTuples refuses the short array and writes the missing `note` as its absent marker
      if (fixedTuples) expect((await send([])).body[MION_ROUTES.thrownErrors]?.auth).toMatchObject({type: 'serialization-error'});
      else expect((await send([])).body.auth).toEqual('undefined');
      expect((await send(fixedTuples ? [0] : [null])).body.auth).toEqual('undefined');
      expect((await send(['hi'])).body.auth).toEqual('hi');
    });

    it('refuse a body with no entry for the route by validation, never by decoding the frozen sentinel', async () => {
      const getWhen = mion.route((ctx, when: Date): Date => when);
      mion.initRoutes({getWhen});

      // `{}` on the wire, so the params fall back to the shared frozen EMPTY_PARAMS; the Date restore
      // writes into slot 0, so handing it the sentinel would throw a raw TypeError instead
      const request = getDefaultRequest('getWhen');
      const response = await dispatchRoute('/getWhen', request.body, request.headers, headersFromRecord({}), request, {});
      const error = response.body[MION_ROUTES.thrownErrors]?.getWhen;
      expect(error).toMatchObject({
        type: 'parse-error',
        publicMessage: `Invalid params in 'getWhen', validation failed.`,
      });
    });

    it('return an error if method validation fails, incorrect type', async () => {
      mion.initRoutes({changeUserName});

      const wrongSimpleUser: SimpleUser = {name: true, surname: 'Smith'} as any;
      const request = getDefaultRequest('changeUserName', [wrongSimpleUser]);

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      // Validation errors are unexpected errors (not part of return type union)
      const error = response.body[MION_ROUTES.thrownErrors]?.changeUserName;
      expect(error).toEqual({
        'mion@isΣrrθr': true,
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        type: 'parse-error',
        publicMessage: `Invalid params in 'changeUserName', validation failed.`,
      });
    });

    it('return an error if method validation fails, empty type', async () => {
      createMionRouter({parseFailFast: false}).initRoutes({changeUserName});

      const request = getDefaultRequest('changeUserName', [{}]);

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      // Validation errors are unexpected errors (not part of return type union)
      const error = response.body[MION_ROUTES.thrownErrors]?.changeUserName;
      expect(error).toEqual({
        'mion@isΣrrθr': true,
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        type: 'validation-error',
        publicMessage: `Invalid params in 'changeUserName', validation failed.`,
        errorData: {
          typeErrors: [
            {expected: 'string', path: [0, 'name']},
            {expected: 'string', path: [0, 'surname']},
          ],
        },
      });
    });

    it('return an unknown error if a route fails with a generic error', async () => {
      const routeFail = mion.route((): void => {
        throw new Error('this is a generic error');
      });
      mion.initRoutes({routeFail});

      const request = getDefaultRequest('routeFail', []);

      const response = await dispatchRoute('/routeFail', request.body, request.headers, headersFromRecord({}), request, {});
      const error = response.body[MION_ROUTES.thrownErrors]?.['routeFail'];
      expect(error).toMatchObject({
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        'mion@isΣrrθr': true,
        type: 'unknown-error',
        publicMessage: 'Unknown error in handler "routeFail" of route ExecutionChain.',
      });
    });
  });

  describe('parsedBody (a js object already parsed from json) functionality should', () => {
    it('use parsedBody when provided instead of parsing rawBody', async () => {
      mion.initRoutes({changeUserName});

      const id = 'changeUserName';
      const jsBody = {[id]: [{name: 'Leo', surname: 'Tungsten'}]};
      const rawBody = jsBody;

      const response = await dispatchRoute(
        '/changeUserName',
        rawBody,
        headersFromRecord({}),
        headersFromRecord({}),
        {headers: headersFromRecord({}), body: jsBody},
        {}
      );
      expect(response.body[id]).toEqual({name: 'LOREM', surname: 'Tungsten'});
    });

    it('handle parsedBody with ISO Date strings correctly', async () => {
      mion.initRoutes({getSameDate});

      const id = 'getSameDate';
      const testDate = new Date('2022-04-22T00:17:00.000Z');
      const jsBody = {[id]: [{date: testDate.toISOString()}]};
      const rawBody = jsBody;

      const response = await dispatchRoute(
        '/getSameDate',
        rawBody,
        headersFromRecord({}),
        headersFromRecord({}),
        {headers: headersFromRecord({}), body: jsBody},
        {}
      );
      // the default `clone` encoder builds the JSON-ready value the platform stringifies, so the
      // body holds the wire form of the Date rather than the instance the handler returned
      expect(response.body[id]).toEqual({date: testDate.toISOString()});
    });

    it('fallback to parsing rawBody when parsedBody is not provided', async () => {
      mion.initRoutes({changeUserName});

      const id = 'changeUserName';
      const request = getDefaultRequest(id, [{name: 'Leo', surname: 'Tungsten'}]);

      const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
      expect(response.body[id]).toEqual({name: 'LOREM', surname: 'Tungsten'});
    });

    it('handle empty rawBody and no parsedBody correctly', async () => {
      mion.initRoutes({changeUserName});

      const response = await dispatchRoute(
        '/changeUserName',
        '', // empty rawBody (falsy)
        headersFromRecord({}),
        headersFromRecord({}),
        {headers: headersFromRecord({}), body: ''},
        {}
      );
      // Empty rawBody leaves request.body empty, so the route fails validation rather than JSON parsing.
      expect(response.hasErrors).toBeTruthy();
      expect(response.body[MION_ROUTES.thrownErrors]?.changeUserName).toMatchObject({
        'mion@isΣrrθr': true,
        type: 'parse-error',
      });
    });
  });
});

describe('Query body decoding (data in URL query)', () => {
  type SimpleUser = {
    name: string;
    surname: string;
  };

  /** Adapter-style: body and query go in as they came; the router decodes `?data=` */
  function dispatchWithQuery(path: string, rawBody: any, urlQuery: string | undefined) {
    return dispatchRoute(
      path,
      rawBody,
      headersFromRecord({}),
      headersFromRecord({}),
      {headers: headersFromRecord({})},
      {},
      undefined,
      urlQuery
    );
  }

  beforeEach(() => resetRouter());

  it('should dispatch a query route with base64url-encoded body in ?data= param', async () => {
    const getUser = mion.query((ctx, user: SimpleUser): string => `${user.name} ${user.surname}`);
    mion.initRoutes({getUser});

    const body = JSON.stringify({getUser: [{name: 'Leo', surname: 'Tungsten'}]});
    const encoded = toBase64Url(body);

    const response = await dispatchWithQuery('/getUser', undefined, `data=${encoded}`);
    expect(response.hasErrors).toBeFalsy();
    expect(response.body['getUser']).toEqual('Leo Tungsten');
  });

  it('should dispatch a mutation route with base64url-encoded body in ?data= param', async () => {
    const updateUser = mion.mutation(
      (ctx, user: SimpleUser): SimpleUser => ({name: user.name.toUpperCase(), surname: user.surname})
    );
    mion.initRoutes({updateUser});

    const body = JSON.stringify({updateUser: [{name: 'Leo', surname: 'Tungsten'}]});
    const encoded = toBase64Url(body);

    const response = await dispatchWithQuery('/updateUser', undefined, `data=${encoded}`);
    expect(response.hasErrors).toBeFalsy();
    expect(response.body['updateUser']).toEqual({name: 'LEO', surname: 'Tungsten'});
  });

  it('should prefer rawBody over query data when both are present', async () => {
    const getUser = mion.query((ctx, user: SimpleUser): string => `${user.name} ${user.surname}`);
    mion.initRoutes({getUser});

    const bodyFromPost = JSON.stringify({getUser: [{name: 'FromBody', surname: 'Post'}]});
    const bodyFromQuery = JSON.stringify({getUser: [{name: 'FromQuery', surname: 'Get'}]});
    const encoded = toBase64Url(bodyFromQuery);

    const response = await dispatchWithQuery('/getUser', bodyFromPost, `data=${encoded}`);
    expect(response.hasErrors).toBeFalsy();
    expect(response.body['getUser']).toEqual('FromBody Post');
  });

  it('answers a malformed ?data= from the deserializer, and never decodes it for an unknown path', async () => {
    const getUser = mion.query((ctx, user: SimpleUser): string => `${user.name} ${user.surname}`);
    mion.initRoutes({getUser});

    const bad = await dispatchWithQuery('/getUser', undefined, 'data=!');
    expect(bad.body[MION_ROUTES.thrownErrors]?.['mionDeserializeRequest']?.type).toBe('invalid-query-body');
    const unknown = await dispatchWithQuery('/nope', undefined, 'data=!');
    expect(unknown.statusCode).toBe(StatusCodes.NOT_FOUND);
    expect(unknown.body[MION_ROUTES.thrownErrors]?.[MION_ROUTES.notFound]?.type).toBe('route-not-found');
  });

  it('should handle ?data= with other query params', async () => {
    const getUser = mion.query((ctx, user: SimpleUser): string => `${user.name} ${user.surname}`);
    mion.initRoutes({getUser});

    const body = JSON.stringify({getUser: [{name: 'Leo', surname: 'Tungsten'}]});
    const encoded = toBase64Url(body);

    const response = await dispatchWithQuery('/getUser', undefined, `foo=bar&data=${encoded}&baz=qux`);
    expect(response.hasErrors).toBeFalsy();
    expect(response.body['getUser']).toEqual('Leo Tungsten');
  });

  it('should work with route() handler (backward compat) using query body', async () => {
    const getUser = mion.route((ctx, user: SimpleUser): string => `${user.name} ${user.surname}`);
    mion.initRoutes({getUser});

    const body = JSON.stringify({getUser: [{name: 'Leo', surname: 'Tungsten'}]});
    const encoded = toBase64Url(body);

    const response = await dispatchWithQuery('/getUser', undefined, `data=${encoded}`);
    expect(response.hasErrors).toBeFalsy();
    expect(response.body['getUser']).toEqual('Leo Tungsten');
  });
});

describe('undeclared params keys, per parser strategy', () => {
  type SimpleUser = {
    name: string;
    surname: string;
  };

  const changeUserName = mion.route((ctx, user: SimpleUser): SimpleUser => {
    return {name: 'LOREM', surname: user.surname};
  });

  // `mutate` hands the handler what arrived, undeclared keys included: the permissive strategy, by design.
  const keepsExtras = mion.route((ctx, user: SimpleUser): SimpleUser => ({name: 'LOREM', surname: user.surname}), {
    parser: {params: 'mutate'},
  });
  // `mutateStrict` keeps them too, and then rejects the request for carrying them.
  const rejectsExtras = mion.route((ctx, user: SimpleUser): SimpleUser => ({name: 'LOREM', surname: user.surname}), {
    parser: {params: 'mutateStrict'},
  });

  const getDefaultRequest = (path: string, params?): {headers: MionHeaders; body: string} => ({
    headers: headersFromRecord({}),
    body: JSON.stringify({[path]: params}),
  });

  beforeEach(() => resetRouter());

  it('mutateStrict rejects a key the type does not declare', async () => {
    mion.initRoutes({rejectsExtras});

    const request = getDefaultRequest('rejectsExtras', [{name: 'Leo', surname: 'Tungsten', extra: 'value'}]);
    const response = await dispatchRoute('/rejectsExtras', request.body, request.headers, headersFromRecord({}), request, {});
    expect(response.body[MION_ROUTES.thrownErrors]?.rejectsExtras).toMatchObject({
      type: 'parse-error',
      publicMessage: `Invalid params in 'rejectsExtras', validation failed.`,
    });
  });

  it('mutateStrict answers a body with too many unknown keys with a validation error, never a crash', async () => {
    createMionRouter({parseFailFast: false}).initRoutes({rejectsExtras});

    const extras = Object.fromEntries(Array.from({length: 50}, (_, i) => [`extra${i}`, i]));
    const request = getDefaultRequest('rejectsExtras', [{name: 'Leo', surname: 'Tungsten', ...extras}]);
    const response = await dispatchRoute('/rejectsExtras', request.body, request.headers, headersFromRecord({}), request, {});
    const thrown = response.body[MION_ROUTES.thrownErrors]?.rejectsExtras;
    expect(thrown).toMatchObject({type: 'validation-error'});
    const typeErrors = (thrown?.errorData as ValidationErrorData | undefined)?.typeErrors;
    expect(typeErrors).toHaveLength(11);
    expect(typeErrors?.at(-1)).toEqual({path: [0], expected: 'tooManyUnknownKeys'});
  });

  it('mutate keeps the key and hands it to the handler', async () => {
    mion.initRoutes({keepsExtras});

    const request = getDefaultRequest('keepsExtras', [{name: 'Leo', surname: 'Tungsten', extra: 'value'}]);
    const response = await dispatchRoute('/keepsExtras', request.body, request.headers, headersFromRecord({}), request, {});
    expect(response.hasErrors).toBeFalsy();
    expect(response.body.keepsExtras).toEqual({name: 'LOREM', surname: 'Tungsten'});
  });

  it('a stripping strategy drops the key while decoding, so nothing is left to reject', async () => {
    mion.initRoutes({changeUserName});

    const request = getDefaultRequest('changeUserName', [{name: 'Leo', surname: 'Tungsten', extra: 'value'}]);
    const response = await dispatchRoute('/changeUserName', request.body, request.headers, headersFromRecord({}), request, {});
    expect(response.hasErrors).toBeFalsy();
    expect(response.body.changeUserName).toEqual({name: 'LOREM', surname: 'Tungsten'});
  });

  it('two routes on one router each keep their own strategy', async () => {
    mion.initRoutes({keepsExtras, rejectsExtras});
    const payload = [{name: 'Leo', surname: 'Tungsten', extra: 'value'}];

    const strictReq = getDefaultRequest('rejectsExtras', payload);
    const strictRes = await dispatchRoute(
      '/rejectsExtras',
      strictReq.body,
      strictReq.headers,
      headersFromRecord({}),
      strictReq,
      {}
    );
    expect(strictRes.body[MION_ROUTES.thrownErrors]?.rejectsExtras).toMatchObject({type: 'parse-error'});

    const looseReq = getDefaultRequest('keepsExtras', payload);
    const looseRes = await dispatchRoute('/keepsExtras', looseReq.body, looseReq.headers, headersFromRecord({}), looseReq, {});
    expect(looseRes.hasErrors).toBeFalsy();
    expect(looseRes.body.keepsExtras).toEqual({name: 'LOREM', surname: 'Tungsten'});
  });
});

// serializer.routes reads the `validateUnionKeys` validator (the clone and compact rows) to tell a DECLARED error
// in the return union from an undeclared one: a key-count check on the error arm would frame it as raw JSON.
describe('a declared error in the return union, on a key-checking row', () => {
  type Ok = {name: string};
  type Answer = Ok | TypedError<'nope'>;

  const declared = mion.route((): Answer => new TypedError({message: 'no', type: 'nope'}), {
    parser: 'clone',
  });
  const ok = mion.route((): Answer => ({name: 'rex'}), {parser: 'clone'});

  const jsonRequest = (path: string) => ({headers: headersFromRecord({}), body: JSON.stringify({[path]: []})});

  beforeEach(() => resetRouter());

  it('stays declared: it keeps its own slot rather than the thrown one', async () => {
    mion.initRoutes({declared});
    const request = jsonRequest('declared');
    const response = await dispatchRoute('/declared', request.body, request.headers, headersFromRecord({}), request, {});
    expect(response.body[MION_ROUTES.thrownErrors]?.declared).toBeUndefined();
    // a union rides as [memberIndex, value], so the payload is the second slot
    expect(response.body.declared[1]).toMatchObject({type: 'nope'});
  });

  it('still answers the success member normally', async () => {
    mion.initRoutes({ok});
    const request = jsonRequest('ok');
    const response = await dispatchRoute('/ok', request.body, request.headers, headersFromRecord({}), request, {});
    expect(response.hasErrors).toBeFalsy();
    expect(response.body.ok[1]).toEqual({name: 'rex'});
  });
});

describe('return values', () => {
  type Answer = {name: string};

  beforeEach(() => resetRouter());

  // `as Answer` is what a real bug looks like: a value built elsewhere and only asserted on the way out.
  it('are never validated on the server, so a wrong return still ships', async () => {
    const unchecked = mion.route((): Answer => ({name: 42}) as unknown as Answer);
    mion.initRoutes({unchecked});
    const request = {headers: headersFromRecord({}), body: JSON.stringify({unchecked: []})};
    const response = await dispatchRoute('/unchecked', request.body, request.headers, headersFromRecord({}), request, {});
    expect(response.hasErrors).toBeFalsy();
    expect(response.body.unchecked).toEqual({name: 42});
  });
});

describe('sanitizeParams', () => {
  type CleanEmail = Transform<Email, {trim: true; lowercase: true}>;
  const echoEmail = mion.route((ctx, email: CleanEmail): string => email);
  // the same route on the compact wire: the positional pair is compiled from the route literal
  const echoEmailCompact = mion.route((ctx, email: CleanEmail): string => email, {parser: 'compact'});
  const RAW = ' John@Example.COM ';
  const CLEAN = 'john@example.com';

  const jsonRequest = (path: string, params: unknown[]) => ({
    headers: headersFromRecord({}),
    body: JSON.stringify({[path]: params}),
  });
  const dispatchJson = async (path: string, params: unknown[]) => {
    const request = jsonRequest(path, params);
    return dispatchRoute(`/${path}`, request.body, request.headers, headersFromRecord({}), request, {});
  };

  beforeEach(() => resetRouter());

  it('applies the declared transform after decode and before validation when enabled globally', async () => {
    createMionRouter({sanitizeParams: true}).initRoutes({echoEmail});
    const response = await dispatchJson('echoEmail', [RAW]);
    expect(response.hasErrors).toBeFalsy();
    expect(response.body.echoEmail).toBe(CLEAN);
  });

  it('rewrites a template joined to a format before its fixed text is checked', async () => {
    type CleanId = `id-${string}` & StringFormat<{maxLength: 6; transform: {trim: true}}>;
    const echoId = mion.route((ctx, id: CleanId): string => id);
    createMionRouter({sanitizeParams: true}).initRoutes({echoId});
    expect((await dispatchJson('echoId', [' id-1 '])).body.echoId).toBe('id-1');
    expect((await dispatchJson('echoId', [' zz '])).body[MION_ROUTES.thrownErrors]?.echoId).toMatchObject({type: 'parse-error'});

    resetRouter();
    createMionRouter({}).initRoutes({echoId});
    expect((await dispatchJson('echoId', [' id-1 '])).body[MION_ROUTES.thrownErrors]?.echoId).toMatchObject({
      type: 'parse-error',
    });
  });

  it('is off by default: the handler receives the value exactly as sent', async () => {
    createMionRouter({}).initRoutes({echoEmail});
    // the padded value fails the email pattern, so validation rejects it untouched
    const padded = await dispatchJson('echoEmail', [RAW]);
    expect(padded.body[MION_ROUTES.thrownErrors]?.echoEmail).toMatchObject({type: 'parse-error'});
    const mixed = await dispatchJson('echoEmail', ['John@Example.COM']);
    expect(mixed.hasErrors).toBeFalsy();
    expect(mixed.body.echoEmail).toBe('John@Example.COM');
  });

  it('per-route sanitizeParams overrides the router option both ways', async () => {
    const rawRoute = mion.route((ctx, email: CleanEmail): string => email, {sanitizeParams: false});
    createMionRouter({sanitizeParams: true}).initRoutes({rawRoute});
    const rawResponse = await dispatchJson('rawRoute', ['John@Example.COM']);
    expect(rawResponse.body.rawRoute).toBe('John@Example.COM');

    resetRouter();
    const cleanRoute = mion.route((ctx, email: CleanEmail): string => email, {sanitizeParams: true});
    createMionRouter({}).initRoutes({cleanRoute});
    const cleanResponse = await dispatchJson('cleanRoute', [RAW]);
    expect(cleanResponse.body.cleanRoute).toBe(CLEAN);
  });

  it('sanitizes a compact request body too (the transform runs after decode, whatever the wire)', async () => {
    createMionRouter({sanitizeParams: true}).initRoutes({echoEmail: echoEmailCompact});
    const encode = getRouteExecutable('echoEmail')!.paramsJitFns.json.encode.fn;
    const wire = JSON.parse(JSON.stringify(encode([RAW])));
    const response = await dispatchJson('echoEmail', wire);
    expect(response.hasErrors).toBe(false);
    expect(response.body.echoEmail).toBe(CLEAN);
  });

  it('wrong-shaped input is a parse error by default, never a crash inside the transform', async () => {
    createMionRouter({sanitizeParams: true}).initRoutes({echoEmail});
    const response = await dispatchJson('echoEmail', [42]);
    expect(response.body[MION_ROUTES.thrownErrors]?.echoEmail).toMatchObject({
      type: 'parse-error',
      publicMessage: `Invalid params in 'echoEmail', validation failed.`,
    });
  });

  it('a headersMiddleware sanitizes its body params and leaves the headers alone', async () => {
    const withHeader = mion.headersMiddleware(
      (ctx, h: HeadersSubset<'x-tag'>, email: CleanEmail): string => `${h.headers['x-tag']}|${email}`,
      {sanitizeParams: true}
    );
    const target = mion.route((ctx, email: CleanEmail): string => email);
    createMionRouter({sanitizeParams: true}).initRoutes({withHeader, target});
    const request = {
      headers: headersFromRecord({'x-tag': 'MiXeD'}),
      body: JSON.stringify({withHeader: [RAW], target: [RAW]}),
    };
    const response = await dispatchRoute('/target', request.body, request.headers, headersFromRecord({}), request, {});
    expect(response.hasErrors).toBeFalsy();
    expect(response.body.withHeader).toBe(`MiXeD|${CLEAN}`);
    expect(response.body.target).toBe(CLEAN);
  });

  // `mutate` decodes IN PLACE, so params alias request.body[id] and the transform rewrites the body itself.
  it('sanitizes a mutate request, where the params are the body', async () => {
    const echoMutate = mion.route((ctx, email: CleanEmail): string => email, {parser: {params: 'mutate'}});
    createMionRouter({sanitizeParams: true}).initRoutes({echoMutate});
    const response = await dispatchJson('echoMutate', [RAW]);
    expect(response.hasErrors).toBeFalsy();
    expect(response.body.echoMutate).toBe(CLEAN);
  });

  // The transform runs BEFORE the validator, so on mutateStrict it has to survive the strict key check.
  it('sanitizes a mutateStrict request and still rejects an undeclared key', async () => {
    type Payload = {email: CleanEmail};
    const echoStrict = mion.route((ctx, payload: Payload): string => payload.email, {
      parser: {params: 'mutateStrict'},
    });
    createMionRouter({sanitizeParams: true}).initRoutes({echoStrict});
    const clean = await dispatchJson('echoStrict', [{email: RAW}]);
    expect(clean.hasErrors).toBeFalsy();
    expect(clean.body.echoStrict).toBe(CLEAN);

    const extra = await dispatchJson('echoStrict', [{email: RAW, evil: 'garbage'}]);
    expect(extra.body[MION_ROUTES.thrownErrors]?.echoStrict).toMatchObject({type: 'parse-error'});
  });

  it('sanitizes a nullable field, every value of a record and the param after a union', async () => {
    const nullable = mion.route((ctx, payload: {email: CleanEmail | null}) => payload.email);
    const record = mion.route((ctx, tags: Record<string, Lowercase>) => tags);
    // `5` keeps the number member, and the formatted param after it is still cleaned.
    const mixed = mion.route((ctx, code: Lowercase | number, email: CleanEmail) => [code, email]);
    createMionRouter({sanitizeParams: true}).initRoutes({nullable, record, mixed});
    expect((await dispatchJson('nullable', [{email: RAW}])).body.nullable).toBe(CLEAN);
    expect((await dispatchJson('nullable', [{email: null}])).body.nullable).toBe(null);
    expect((await dispatchJson('record', [{a: 'ABC', b: 'Xy'}])).body.record).toEqual({a: 'abc', b: 'xy'});
    expect((await dispatchJson('mixed', [5, RAW])).body.mixed).toEqual([5, CLEAN]);
    expect((await dispatchJson('mixed', ['ABC', RAW])).body.mixed).toEqual(['abc', CLEAN]);
  });

  it('a Map or Set param with a wrong-shaped item is reported, never emptied', async () => {
    const tags = mion.route((ctx, byKey: Map<string, Lowercase>, items: Set<Lowercase>) => [byKey.size, items.size]);
    createMionRouter({sanitizeParams: true}).initRoutes({tags});
    const badMap = await dispatchJson('tags', [
      [
        ['a', 5],
        ['b', 'X'],
      ],
      ['Y'],
    ]);
    expect(badMap.body[MION_ROUTES.thrownErrors]?.tags).toMatchObject({type: 'parse-error'});
    const badSet = await dispatchJson('tags', [[['b', 'X']], [5, 'Y']]);
    expect(badSet.body[MION_ROUTES.thrownErrors]?.tags).toMatchObject({type: 'parse-error'});
  });

  it('never touches the return value', async () => {
    const shout = mion.route((ctx, email: CleanEmail): CleanEmail => 'UPPER@CASE.COM' as CleanEmail);
    createMionRouter({sanitizeParams: true}).initRoutes({shout});
    const response = await dispatchJson('shout', [RAW]);
    expect(response.body.shout).toBe('UPPER@CASE.COM');
  });
});

// ############# the query reader, driven through a real dispatch #############
describe('findMionQueryParam through a real dispatch', () => {
  const pageOf = mion.route((ctx: CallContext): string => {
    const page = findMionQueryParam(ctx.urlQuery, 'page');
    return page === undefined ? 'no page' : `page:${page}`;
  });

  beforeEach(() => resetRouter());

  const dispatchWithQuery = (urlQuery?: string) => {
    const request = {headers: headersFromRecord({}), body: JSON.stringify({pageOf: []})};
    return dispatchRoute('/pageOf', request.body, request.headers, headersFromRecord({}), request, {}, undefined, urlQuery);
  };

  it('reads a parameter off ctx.urlQuery mid-chain', async () => {
    createMionRouter({}).initRoutes({pageOf});
    expect((await dispatchWithQuery('page=2')).body.pageOf).toBe('page:2');
    expect((await dispatchWithQuery('sort=asc&page=2&limit=10')).body.pageOf).toBe('page:2');
  });

  it('an absent parameter is undefined, and one with no value is empty', async () => {
    createMionRouter({}).initRoutes({pageOf});
    expect((await dispatchWithQuery()).body.pageOf).toBe('no page');
    expect((await dispatchWithQuery('sort=asc')).body.pageOf).toBe('no page');
    expect((await dispatchWithQuery('page')).body.pageOf).toBe('page:');
  });

  it('the value arrives raw, so the handler decides how to convert it', async () => {
    createMionRouter({}).initRoutes({pageOf});
    expect((await dispatchWithQuery('page=a%2Fb')).body.pageOf).toBe('page:a%2Fb');
  });

  it('a bare flag next to it changes nothing', async () => {
    createMionRouter({}).initRoutes({pageOf});
    const response = await dispatchWithQuery('page=2&flag');
    expect(response.hasErrors).toBe(false);
    expect(response.body.pageOf).toBe('page:2');
  });
});

describe('Route errors should', () => {
  const ping = mion.route((): string => 'pong');

  it('automatically generate error ids when RouteOptions autoGenerateErrorId is set to true', async () => {
    resetRouter();
    createMionRouter({autoGenerateErrorId: true}).initRoutes({ping});
    const error = new RpcError({publicMessage: 'error', type: 'test-error'});
    expect(typeof error.id).toEqual('string');

    resetRouter();
    createMionRouter({autoGenerateErrorId: false}).initRoutes({ping});
    const error2 = new RpcError({publicMessage: 'error', type: 'test-error'});
    expect(error2.id).toEqual(undefined);
  });
});

describe('a params slot that is not an array', () => {
  beforeEach(() => resetRouter());

  it('never reaches the handler', async () => {
    let runs = 0;
    const mion = createMionRouter();
    mion.initRoutes({
      loose: mion.route((ctx, a?: string): string => (runs++, `got ${a}`)),
      none: mion.route((ctx): string => (runs++, 'none')),
    });
    for (const id of ['loose', 'none']) {
      const body = JSON.stringify({[id]: 'x'});
      const response = await dispatchRoute(`/${id}`, body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});
      expect(response.hasErrors).toBe(true);
      expect((response.body[MION_ROUTES.thrownErrors] as any)[id].type).toBe('serialization-error');
    }
    expect(runs).toBe(0);
  });
});

describe('a method id that names an Object.prototype member', () => {
  beforeEach(() => resetRouter());

  const dispatchBody = (path: string, body: string) =>
    dispatchRoute(path, body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});

  it('a middleware with no slot in the body runs with no params', async () => {
    const mion = createMionRouter();
    let runs = 0;
    mion.initRoutes({
      toString: mion.middleware((ctx): void => void runs++),
      valueOf: mion.middleware((ctx, a?: string): void => void runs++),
      hello: mion.route((ctx): string => 'hi'),
    });
    const response = await dispatchBody('/hello', JSON.stringify({hello: []}));
    expect(response.hasErrors).toBe(false);
    expect(response.body.hello).toBe('hi');
    expect(runs).toBe(2);
  });

  it('a middleware with its own slot in the body reads its params', async () => {
    const mion = createMionRouter();
    mion.initRoutes({
      hasOwnProperty: mion.middleware((ctx, a: string): string => `got ${a}`),
      hello: mion.route((ctx): string => 'hi'),
    });
    const response = await dispatchBody('/hello', JSON.stringify({hasOwnProperty: ['x'], hello: []}));
    expect(response.hasErrors).toBe(false);
    expect(response.body.hasOwnProperty).toBe('got x');
    expect(response.body.hello).toBe('hi');
  });

  it('a route with no slot in the body runs with no params', async () => {
    const mion = createMionRouter();
    mion.initRoutes({toString: mion.route((ctx): string => 'hi')});
    const response = await dispatchBody('/toString', JSON.stringify({}));
    expect(response.hasErrors).toBe(false);
    expect(response.body.toString).toBe('hi');
  });
});

// A thrown error's `unknown` errorData must pass through: typed `Readonly<unknown>` (`{}`), encoders wrote `{}`.
describe('a thrown error with data', () => {
  beforeEach(() => resetRouter());

  it('reaches @thrownErrors with its data intact', async () => {
    const errorData = {code: 7, tags: ['a', 'b'], nested: {ok: true}};
    const mion = createMionRouter();
    mion.initRoutes({
      boom: mion.route((ctx): string => {
        throw new RpcError({type: 'boom', publicMessage: 'boom', errorData});
      }),
    });
    const body = JSON.stringify({});
    const response = await dispatchRoute('/boom', body, headersFromRecord({}), headersFromRecord({}), {body}, {});
    const thrown = response.body[MION_ROUTES.thrownErrors] as Record<string, AnyRpcError>;
    expect(thrown.boom).toMatchObject({type: 'boom', errorData});
  });
});

describe('parseFailFast', () => {
  type RichPayload = {
    createdAt: Date;
    tags: Map<string, number>;
    name: string;
    count: number;
  };
  type CleanEmail = Transform<Email, {trim: true; lowercase: true}>;

  const dispatchJson = (path: string, body: Record<string, unknown>, headers: Record<string, string> = {}) => {
    const raw = JSON.stringify(body);
    return dispatchRoute(path, raw, headersFromRecord(headers), headersFromRecord({}), {body: raw}, {});
  };

  beforeEach(() => resetRouter());

  it('defaults to true: returns parse-error with no errorData and never runs typeErrors', async () => {
    const router = createMionRouter();
    router.initRoutes({
      save: router.route((ctx, payload: RichPayload): string => payload.name),
    });
    const exec = getRouteExecutable('save')!;
    const typeErrorsSpy = vi.spyOn(exec.paramsJitFns.typeErrors, 'fn');

    const response = await dispatchJson('/save', {
      save: [{createdAt: 'not-a-date', tags: [['a', 1]], name: 42, count: 'bad'}],
    });
    const thrown = response.body[MION_ROUTES.thrownErrors]?.save;
    expect(thrown).toMatchObject({
      type: 'parse-error',
      statusCode: StatusCodes.UNEXPECTED_ERROR,
    });
    expect(thrown?.errorData).toBeUndefined();
    expect(typeErrorsSpy).not.toHaveBeenCalled();
    typeErrorsSpy.mockRestore();
  });

  it('supports router-wide parseFailFast: false and per-route / per-middleware overrides both ways', async () => {
    const failFastRouter = createMionRouter({parseFailFast: true});
    const authFull = failFastRouter.headersMiddleware((ctx, headers: HeadersSubset<'Authorization'>): void => undefined, {
      parseFailFast: false,
    });
    const fullRoute = failFastRouter.route((ctx, label: string, count: number): string => `${label}:${count}`, {
      parseFailFast: false,
    });
    const fastRoute = failFastRouter.route((ctx, label: string, count: number): string => `${label}:${count}`);
    failFastRouter.initRoutes({authFull, fullRoute, fastRoute});

    const missingHeader = await dispatchJson('/fastRoute', {fastRoute: ['ok', 1]});
    expect(missingHeader.body[MION_ROUTES.thrownErrors]?.authFull).toMatchObject({
      type: 'validation-error',
      errorData: {typeErrors: expect.any(Array)},
    });

    const fullErr = await dispatchJson('/fullRoute', {fullRoute: [1, 'bad']}, {Authorization: 'ok'});
    expect(fullErr.body[MION_ROUTES.thrownErrors]?.fullRoute).toMatchObject({
      type: 'validation-error',
      errorData: {
        typeErrors: [
          {path: [0], expected: 'string'},
          {path: [1], expected: 'number'},
        ],
      },
    });

    const fastErr = await dispatchJson('/fastRoute', {fastRoute: [1, 'bad']}, {Authorization: 'ok'});
    expect(fastErr.body[MION_ROUTES.thrownErrors]?.fastRoute?.type).toBe('parse-error');
    expect(fastErr.body[MION_ROUTES.thrownErrors]?.fastRoute?.errorData).toBeUndefined();

    resetRouter();
    const fullRouter = createMionRouter({parseFailFast: false});
    const overrideFast = fullRouter.route((ctx, label: string, count: number): string => `${label}:${count}`, {
      parseFailFast: true,
    });
    const inheritFull = fullRouter.route((ctx, label: string, count: number): string => `${label}:${count}`);
    fullRouter.initRoutes({overrideFast, inheritFull});

    const overErr = await dispatchJson('/overrideFast', {overrideFast: [1, 'bad']});
    expect(overErr.body[MION_ROUTES.thrownErrors]?.overrideFast?.type).toBe('parse-error');
    const inhErr = await dispatchJson('/inheritFull', {inheritFull: [1, 'bad']});
    expect(inhErr.body[MION_ROUTES.thrownErrors]?.inheritFull).toMatchObject({
      type: 'validation-error',
      errorData: {typeErrors: expect.arrayContaining([{path: [0], expected: 'string'}])},
    });
  });

  it('keeps server-only parseFailFast off serialized client metadata', () => {
    const router = createMionRouter({parseFailFast: false});
    router.initRoutes({
      echo: router.route((ctx, value: string): string => value, {parseFailFast: true}),
    });
    const exec = getRouteExecutable('echo')!;
    expect(exec.parseFailFast).toBe(true);
    expect('parseFailFast' in exec.options).toBe(false);
  });

  it('all four parser strategies: valid params succeed and invalid multi-field params match parseFailFast true vs false', async () => {
    const iso = '2024-02-02T02:02:02.000Z';
    const formatPayload = (ctx: CallContext, payload: RichPayload): string =>
      `${payload.createdAt.toISOString()}|${payload.tags.get('k')}|${payload.name}|${payload.count}`;

    const cases = [
      {
        name: 'clone',
        makeRoute: (router: ReturnType<typeof createMionRouter>) => router.route(formatPayload, {parser: {params: 'clone'}}),
        validWire: [{createdAt: iso, tags: [['k', 7]], name: 'Ada', count: 3}],
        invalidWire: [{createdAt: iso, tags: [['k', 7]], name: 123, count: 'bad'}],
      },
      {
        name: 'mutate',
        makeRoute: (router: ReturnType<typeof createMionRouter>) => router.route(formatPayload, {parser: {params: 'mutate'}}),
        validWire: [{createdAt: iso, tags: [['k', 7]], name: 'Ada', count: 3}],
        invalidWire: [{createdAt: iso, tags: [['k', 7]], name: 123, count: 'bad'}],
      },
      {
        name: 'mutateStrict',
        makeRoute: (router: ReturnType<typeof createMionRouter>) =>
          router.route(formatPayload, {parser: {params: 'mutateStrict'}}),
        validWire: [{createdAt: iso, tags: [['k', 7]], name: 'Ada', count: 3}],
        invalidWire: [{createdAt: iso, tags: [['k', 7]], name: 123, count: 'bad'}],
      },
      {
        name: 'compact',
        makeRoute: (router: ReturnType<typeof createMionRouter>) => router.route(formatPayload, {parser: {params: 'compact'}}),
        validWire: [[3, iso, 'Ada', [['k', 7]]]],
        invalidWire: [['bad', iso, 123, [['k', 7]]]],
      },
    ];

    for (const testCase of cases) {
      resetRouter();
      const fastRouter = createMionRouter({parseFailFast: true});
      fastRouter.initRoutes({save: testCase.makeRoute(fastRouter)});

      const okFast = await dispatchJson('/save', {save: testCase.validWire});
      expect(okFast.hasErrors, testCase.name).toBeFalsy();
      expect(okFast.body.save, testCase.name).toBe(`${iso}|7|Ada|3`);

      const errFast = await dispatchJson('/save', {save: testCase.invalidWire});
      expect(errFast.body[MION_ROUTES.thrownErrors]?.save?.type, testCase.name).toBe('parse-error');
      expect(errFast.body[MION_ROUTES.thrownErrors]?.save?.errorData, testCase.name).toBeUndefined();

      resetRouter();
      const fullRouter = createMionRouter({parseFailFast: false});
      fullRouter.initRoutes({save: testCase.makeRoute(fullRouter)});

      const okFull = await dispatchJson('/save', {save: testCase.validWire});
      expect(okFull.hasErrors, testCase.name).toBeFalsy();
      expect(okFull.body.save, testCase.name).toBe(`${iso}|7|Ada|3`);

      const errFull = await dispatchJson('/save', {save: testCase.invalidWire});
      const thrownFull = errFull.body[MION_ROUTES.thrownErrors]?.save;
      expect(thrownFull?.type, testCase.name).toBe('validation-error');
      const typeErrors = (thrownFull?.errorData as ValidationErrorData | undefined)?.typeErrors ?? [];
      expect(typeErrors.length, testCase.name).toBeGreaterThanOrEqual(2);
      expect(typeErrors, testCase.name).toEqual(
        expect.arrayContaining([expect.objectContaining({path: [0, 'name']}), expect.objectContaining({path: [0, 'count']})])
      );
    }
  });

  it('compact rejects a keyed object under both parseFailFast modes without emitting empty typeErrors', async () => {
    type PlainUser = {name: string; age: number};
    const keyedPlain = [{name: 'Ada', age: 36}];
    for (const parseFailFast of [true, false]) {
      resetRouter();
      const router = createMionRouter({parseFailFast});
      router.initRoutes({
        save: router.route((ctx, user: PlainUser): string => user.name, {parser: {params: 'compact'}}),
      });
      const res = await dispatchJson('/save', {save: keyedPlain});
      const thrown = res.body[MION_ROUTES.thrownErrors]?.save;
      expect(thrown).toBeDefined();
      expect(thrown?.type).toBe(parseFailFast ? 'parse-error' : 'serialization-error');
    }
  });

  it('sanitizeParams respects parseFailFast true and false on invalid input', async () => {
    const fastRouter = createMionRouter({sanitizeParams: true, parseFailFast: true});
    fastRouter.initRoutes({echo: fastRouter.route((ctx, email: CleanEmail): string => email)});
    const fastRes = await dispatchJson('/echo', {echo: ['not-an-email']});
    expect(fastRes.body[MION_ROUTES.thrownErrors]?.echo?.type).toBe('parse-error');

    resetRouter();
    const fullRouter = createMionRouter({sanitizeParams: true, parseFailFast: false});
    fullRouter.initRoutes({echo: fullRouter.route((ctx, email: CleanEmail): string => email)});
    const fullRes = await dispatchJson('/echo', {echo: ['not-an-email']});
    expect(fullRes.body[MION_ROUTES.thrownErrors]?.echo).toMatchObject({
      type: 'validation-error',
      errorData: {typeErrors: expect.arrayContaining([expect.objectContaining({path: [0]})])},
    });
  });

  it('maps refused __proto__ keys to serialization-error under both parseFailFast modes', async () => {
    for (const parseFailFast of [true, false]) {
      resetRouter();
      const router = createMionRouter({parseFailFast});
      router.initRoutes({
        echo: router.route((ctx, bag: Record<string, string>): Record<string, string> => bag, {parser: {params: 'clone'}}),
      });
      const raw = '{"echo":[{"__proto__":"bad"}]}';
      const res = await dispatchRoute('/echo', raw, headersFromRecord({}), headersFromRecord({}), {body: raw}, {});
      expect(res.body[MION_ROUTES.thrownErrors]?.echo?.type).toBe('serialization-error');
    }
  });

  it('rejects live Date instances in parsedBody because parse expects JSON wire values', async () => {
    const router = createMionRouter();
    router.initRoutes({
      echoDate: router.route((ctx, when: Date): string => when.toISOString()),
    });
    const parsedBody = {echoDate: [new Date('2024-02-02T02:02:02.000Z')]};
    const res = await dispatchRoute(
      '/echoDate',
      parsedBody,
      headersFromRecord({}),
      headersFromRecord({}),
      {body: parsedBody},
      {}
    );
    expect(res.body[MION_ROUTES.thrownErrors]?.echoDate?.type).toBe('parse-error');
  });
});
