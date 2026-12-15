/* ########
 * 2023 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expect, expectTypeOf, afterEach, beforeEach} from 'vitest';
import type {FetchMetadataHandler, FetchMetadataOnlyData} from '@mionjs/core/middlewares';
import {MionHeaders} from '../../src/types/context.ts';
import {createMionRouter, resetRouter, getRouteExecutable, getMiddlewareExecutable, getRouterOptions} from '../../src/router.ts';
import {
  getRoutePath,
  HeadersSubset,
  SerializableMethodsData,
  MethodsCache,
  MION_ROUTES,
  RpcError,
  CompiledFnData,
  HandlerType,
  RouteOnlyOptions,
  RemoteMethodOpts,
  CoreRouterOptions,
  DEFAULT_MAX_BODY_SIZE,
  BUILD_VERSION_HEADER,
  MION_BATCH_PATH,
  type AnyRpcError,
} from '@mionjs/core';
import type {MionSecurityHandlerOptions, Routes} from '../../src/types/general.ts';
import type {RouterOptionsInput} from '../../src/types/mionRouter.ts';
import {mionFetchMetadata} from '../../middlewares.ts';
import {headersFromRecord} from '../../src/lib/headers.ts';
import {dispatchRoute, dispatchPlatformError} from '../../src/dispatch.ts';
import {resolveExecutionChain} from '../../src/callContext.ts';
import {requestPayloadTooLarge} from '../../src/lib/bodyReader.ts';
import {registerBatches} from '../../src/batches.ts';
import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
import {fixedTuples} from '../support/fixedTuples.ts';

/** A fixedTuples build lists each method's params wire length. */
const wireLength = (length: number) => (fixedTuples ? {paramsWireLength: length} : {});
/** The `mionFetchMetadata` params a client without its row writes: full length with fixedTuples. */
const metaParams = (ids: unknown[]) => (fixedTuples ? [ids, 0] : [ids]);
import {getSerializableMethod} from '../../src/lib/remoteMethods.ts';
import {getRTUtils} from '@mionjs/run-types/runtime';

const mion = createMionRouter();
const methodsId = 'mionFetchMetadata';
// any route path works: a metadata-only request stops before its route
const methodsPath = getRoutePath(['users', 'getUser'], {basePath: '', suffix: ''} as CoreRouterOptions);

type RawRequest = {
  headers: MionHeaders;
  body: string;
};

describe('PublicMethods run type functionality', () => {
  const route1 = mion.route((ctx): string => 'something');
  const routes = {route1} satisfies Routes;

  type ClientReturn = SerializableMethodsData | AnyRpcError;

  afterEach(() => resetRouter());

  it('can validate return type ClientReturn', () => {
    const validate = createValidateFn<ClientReturn>();
    expect(
      validate(
        new RpcError({
          publicMessage: 'error',
          message: 'error',
          type: 'test-error',
        })
      )
    ).toBe(true);
  });

  it('can validate return type ClientReturn + errors', async () => {
    mion.initRoutes(routes);
    const executable = getRouteExecutable('route1')!;
    const publicMethod = getSerializableMethod(executable!);

    const response: SerializableMethodsData = {
      methods: {[publicMethod.id]: publicMethod},
      deps: {},
      purFnDeps: {},
    };

    const typeErrorsMethodsData = createGetValidationErrorsFn<SerializableMethodsData>();
    const typeErrorsPublicMethods = createGetValidationErrorsFn<MethodsCache>();
    const typeErrors = createGetValidationErrorsFn<ClientReturn>();

    expect(typeErrorsPublicMethods({hello: publicMethod})).toEqual([]);
    expect(typeErrorsMethodsData(response)).toEqual([]);
    expect(typeErrors(response)).toEqual([]);
    expect(
      typeErrors(
        new RpcError({
          publicMessage: 'error',
          message: 'error',
          type: 'test-error',
        })
      )
    ).toEqual([]);
  });

  it('can serialize/deserialize return type PublicMethods | RpcError>', async () => {
    mion.initRoutes(routes);
    const executable = getRouteExecutable('route1')!;
    const publicMethod = getSerializableMethod(executable!);
    const response: SerializableMethodsData = {
      methods: {[publicMethod.id]: publicMethod},
      deps: {},
      purFnDeps: {},
    };
    const encodeJson = createJsonEncoderFn<ClientReturn>();
    const decodeJson = createJsonDecoderFn<ClientReturn>();
    const error = new RpcError({
      publicMessage: 'error',
      message: 'error',
      type: 'test-error',
    });
    const errorClone = new RpcError({
      publicMessage: 'error',
      message: 'error',
      type: 'test-error',
    });
    // operations may modify the original object so we clone it before serializing
    const roundTrip = decodeJson(encodeJson(errorClone)!);
    expect(roundTrip instanceof RpcError).toBeTruthy();
    expect(roundTrip).toEqual(error);
    const responseClone: SerializableMethodsData = {
      methods: {[publicMethod.id]: structuredClone(publicMethod)},
      deps: {},
      purFnDeps: {},
    };
    const jsonStr = encodeJson(responseClone);
    const roundTrip2 = decodeJson(jsonStr!);
    delete (publicMethod as any).handler;
    expect(roundTrip2).toEqual(response);
  });
});

// A union answer rides the `[memberIndex, value]` envelope on the wire; the real client unwraps it the same way.
const unwrap = (value: unknown): any => (Array.isArray(value) ? value[1] : value);
/** The rows a metadata-only request gets back, inside the refusal that stopped its route. */
const rowsOf = (response: {body: Record<string, unknown>}): SerializableMethodsData =>
  (unwrap(response.body.mionFetchMetadata) as RpcError<'metadata-only', FetchMetadataOnlyData>).errorData!.metadata;

describe('Client Routes should', () => {
  const privateMiddleware = mion.middleware((ctx): void => undefined);
  const publicMiddleware = mion.middleware((ctx): null => null);
  const auth = mion.middleware((ctx, token: string): void => undefined);
  const route1 = mion.route((ctx): string => 'route1');
  const route2 = mion.route((ctx): string => 'route2');

  const routes = {
    auth: auth, // is public as has params
    parse: mion.rawMiddleware((ctx, req: unknown, resp: unknown, opts: unknown): void => undefined), // private
    users: {
      userBefore: privateMiddleware, // private
      getUser: route1, // public
      setUser: route2, // public
      pets: {
        getUserPet: route2, // public
      },
      userAfter: privateMiddleware, // private
    },
    pets: {
      getPet: route1, // public
      setPet: route2, // public
    },
    last: publicMiddleware, // public Middleware
  } satisfies Routes;

  const shared = {auth: {me: null as any}};
  const getSharedData = (): typeof shared => shared;
  const initApp = (opts: {getAllRemoteMethodsMaxNumber?: number} = {}) =>
    createMionRouter({sharedDataFactory: getSharedData, ...opts}).initRoutes({mionFetchMetadata, ...routes});

  const defaultRouteOpts = {
    alwaysRun: false,
    parser: {params: 'clone', return: 'clone'},
    description: undefined,
    isMutation: undefined,
    // every chain here carries `auth`, whose `token: string` has no maximum, so each route publishes
    // the platform's number (the shared default with no adapter)
    maxBodySize: DEFAULT_MAX_BODY_SIZE,
  } satisfies RouteOnlyOptions;
  const defaultMiddlewareOpts = {
    alwaysRun: false,
    description: undefined,
    parser: {params: 'clone', return: 'clone'},
  } satisfies RemoteMethodOpts;

  const methodsMetadata = {
    'users/getUser': {
      type: HandlerType.route,
      id: 'users/getUser',
      isAsync: false,
      hasReturnData: true,
      nestLevel: 1,
      paramsJitHash: expect.any(String),
      returnJitHash: expect.any(String),
      syncId: expect.any(String),
      paramsCount: 0,
      ...wireLength(0),
      paramNames: [],
      middlewareIds: ['mionFetchMetadata', 'auth', 'last'],
      pointer: ['users', 'getUser'],
      options: defaultRouteOpts,
    },
    'users/setUser': {
      type: HandlerType.route,
      id: 'users/setUser',
      isAsync: false,
      hasReturnData: true,
      nestLevel: 1,
      paramsJitHash: expect.any(String),
      returnJitHash: expect.any(String),
      syncId: expect.any(String),
      paramsCount: 0,
      ...wireLength(0),
      paramNames: [],
      middlewareIds: ['mionFetchMetadata', 'auth', 'last'],
      pointer: ['users', 'setUser'],
      options: defaultRouteOpts,
    },
    'users/pets/getUserPet': {
      type: HandlerType.route,
      id: 'users/pets/getUserPet',
      isAsync: false,
      hasReturnData: true,
      nestLevel: 2,
      paramsJitHash: expect.any(String),
      returnJitHash: expect.any(String),
      syncId: expect.any(String),
      paramsCount: 0,
      ...wireLength(0),
      paramNames: [],
      middlewareIds: ['mionFetchMetadata', 'auth', 'last'],
      pointer: ['users', 'pets', 'getUserPet'],
      options: defaultRouteOpts,
    },
    'pets/getPet': {
      type: HandlerType.route,
      id: 'pets/getPet',
      isAsync: false,
      hasReturnData: true,
      nestLevel: 1,
      paramsJitHash: expect.any(String),
      returnJitHash: expect.any(String),
      syncId: expect.any(String),
      paramsCount: 0,
      ...wireLength(0),
      paramNames: [],
      middlewareIds: ['mionFetchMetadata', 'auth', 'last'],
      pointer: ['pets', 'getPet'],
      options: defaultRouteOpts,
    },
    'pets/setPet': {
      type: HandlerType.route,
      id: 'pets/setPet',
      isAsync: false,
      hasReturnData: true,
      nestLevel: 1,
      paramsJitHash: expect.any(String),
      returnJitHash: expect.any(String),
      syncId: expect.any(String),
      paramsCount: 0,
      ...wireLength(0),
      paramNames: [],
      middlewareIds: ['mionFetchMetadata', 'auth', 'last'],
      pointer: ['pets', 'setPet'],
      options: defaultRouteOpts,
    },
    auth: {
      type: HandlerType.middleware,
      id: 'auth',
      isAsync: false,
      hasReturnData: false,
      nestLevel: 0,
      paramsJitHash: expect.any(String),
      returnJitHash: expect.any(String),
      syncId: expect.any(String),
      paramsCount: 1,
      ...wireLength(1),
      paramNames: ['token'],
      pointer: ['auth'],
      options: defaultMiddlewareOpts,
    },
    last: {
      type: HandlerType.middleware,
      id: 'last',
      isAsync: false,
      hasReturnData: true,
      nestLevel: 0,
      paramsJitHash: expect.any(String),
      returnJitHash: expect.any(String),
      syncId: expect.any(String),
      paramsCount: 0,
      ...wireLength(0),
      paramNames: [],
      pointer: ['last'],
      options: {...defaultMiddlewareOpts},
    },
  } satisfies MethodsCache;
  // placed in the routes, the metadata middleware is described like any other public middleware
  const metadataRow = expect.objectContaining({id: 'mionFetchMetadata', type: HandlerType.middleware});

  const isJitCompiledFn = createValidateFn<CompiledFnData>();
  // deps ride the (already parsed) JSON response; encode+decode replays the wire trip
  const encodeJitCompiledFn = createJsonEncoderFn<CompiledFnData>();
  const decodeJitCompiledFn = createJsonDecoderFn<CompiledFnData>();
  const restoreJitCompiledFn = (dep: unknown) =>
    decodeJitCompiledFn(encodeJitCompiledFn(structuredClone(dep) as CompiledFnData)!);

  afterEach(() => resetRouter());

  it('get Remote Middlewares Only info from id', async () => {
    initApp();

    const methodIdList = ['auth', 'last']; // all public middlewares
    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({
        [methodsId]: [methodIdList, 'only'],
      }),
    };
    const response = await dispatchRoute(methodsPath, request.body, request.headers, headersFromRecord({}), request, {});
    const expectedMethods = {
      auth: methodsMetadata.auth,
      last: methodsMetadata.last,
    };
    const methodsData = rowsOf(response);
    const dependencies = methodsData.deps; // serializable data for jit functions that are used by the remote methods
    expect(methodsData.methods).toEqual(expectedMethods);
    Object.values(dependencies).forEach((dep) => {
      expect(isJitCompiledFn(restoreJitCompiledFn(dep))).toBe(true);
    });
  });

  it('get Remote Route info from id, it should also return the middlewares from the ExecutionChain', async () => {
    initApp();

    const methodIdList = ['users/getUser']; // all public methods
    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({
        [methodsId]: [methodIdList, 'only'],
      }),
    };
    const response = await dispatchRoute(methodsPath, request.body, request.headers, headersFromRecord({}), request, {});
    const expectedMethods = {
      mionFetchMetadata: metadataRow,
      auth: methodsMetadata.auth,
      'users/getUser': methodsMetadata['users/getUser'],
      last: methodsMetadata['last'],
    };
    const methodsData = rowsOf(response);
    const dependencies = methodsData.deps; // serializable data for jit functions that are used by the remote methods
    expect(methodsData.methods).toEqual(expectedMethods);
    Object.values(dependencies).forEach((dep) => {
      const restored = restoreJitCompiledFn(dep); // we need to restore before checking correct type
      expect(isJitCompiledFn(restored)).toBe(true);
    });
  });

  it("get All Remote Methods info in 'all' mode", async () => {
    initApp();

    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({[methodsId]: [[], 'all']}),
    };
    const response = await dispatchRoute(methodsPath, request.body, request.headers, headersFromRecord({}), request, {});
    const expectedMethods = {...methodsMetadata, mionFetchMetadata: metadataRow};
    const methodsData = rowsOf(response);
    const dependencies = methodsData.deps; // serializable data for jit functions that are used by the remote methods
    expect(methodsData.methods).toEqual(expectedMethods);
    Object.values(dependencies).forEach((dep) => {
      const restored = restoreJitCompiledFn(dep); // we need to restore before checking correct type
      expect(isJitCompiledFn(restored)).toBe(true);
    });
  });

  // A union's error function and JSON encoder look up a validator, another family; the client rebuilds only what ships.
  // The object members keep the encoder from inlining its member checks.
  it('ships every function a shipped function looks up, listed in its rtDependencies', async () => {
    resetRouter();
    const router = createMionRouter();
    router.initRoutes({
      mionFetchMetadata,
      unionParam: router.route((ctx, value: {a: {n: bigint}} | {a: {s: string}}): string => JSON.stringify(Object.keys(value))),
    });
    const body = JSON.stringify({[methodsId]: [['unionParam'], 'only']});
    const response = await dispatchRoute('/unionParam', body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});
    const deps = rowsOf(response).deps;
    const utl = getRTUtils();
    const lookingUp = new Set<string>();
    for (const dep of Object.values(deps)) {
      const ids = [...(dep.code ?? '').matchAll(/utl\.getRT(?:<[^>]*>)?\('([^']+)'\)/g)].map((match) => match[1]);
      for (const id of ids) {
        if (!utl.hasRTFn(id) || utl.getRT(id)?.familyTag === dep.familyTag) continue;
        lookingUp.add(dep.familyTag as string);
        expect(deps[id], `${dep.rtFnHash} looks up ${id}`).toBeDefined();
        expect(dep.rtDependencies ?? []).toContain(id);
      }
    }
    expect(lookingUp.size).toBeGreaterThan(1);
  });

  // without fixedTuples a flat rest is the params' own JSON, so nothing is stopped
  it('stops a first send to a method with rest params with fixedTuples, its rows in the refusal', async () => {
    const router = createMionRouter();
    let ran = false;
    router.initRoutes({
      mionFetchMetadata,
      items: router.route((ctx, first: number, ...items: unknown[]): number => {
        ran = true;
        return first + items.length;
      }),
      plain: router.route((ctx, first: number): number => first),
    });
    const send = async (id: string, params: unknown[]) => {
      const body = JSON.stringify({[id]: params, [methodsId]: metaParams([id])});
      return dispatchRoute(`/${id}`, body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});
    };
    const first = await send('items', fixedTuples ? [1, [5, 6]] : [1, 5, 6]);
    if (fixedTuples) {
      const refusal = unwrap(first.body[methodsId]) as RpcError<'serialization-error', FetchMetadataOnlyData>;
      expect(refusal.type).toBe('serialization-error');
      expect(Object.keys(refusal.errorData!.metadata.methods)).toContain('items');
      expect(ran).toBe(false);
    } else {
      expect(first.body.items).toBe(3);
      expect(ran).toBe(true);
    }
    const answered = await send('plain', [1]);
    expect(answered.body.plain).toBe(1);
  });

  // plain `[0, "x"]` reads as the index pair of the string member: valid, but not what was sent
  it('stops a first send to a method whose union can mistake a plain pair for an index pair, its rows in the refusal', async () => {
    const router = createMionRouter();
    let ran = false;
    router.initRoutes({
      mionFetchMetadata,
      pairOrStamp: router.route((ctx, value: [number, string] | Date | string): number => {
        ran = true;
        return typeof value === 'string' ? value.length : 0;
      }),
      stamp: router.route((ctx, value: Date | string): number => (typeof value === 'string' ? value.length : 0)),
    });
    const send = async (id: string, params: unknown[]) => {
      const body = JSON.stringify({[id]: params, [methodsId]: metaParams([id])});
      return dispatchRoute(`/${id}`, body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});
    };
    expect(getRouteExecutable('pairOrStamp')?.paramsEncoderOnly).toBe(true);
    expect(getRouteExecutable('stamp')?.paramsEncoderOnly).toBeUndefined();
    const first = await send('pairOrStamp', [[0, 'x']]);
    const refusal = unwrap(first.body[methodsId]) as RpcError<'serialization-error', FetchMetadataOnlyData>;
    expect(refusal.type).toBe('serialization-error');
    expect(Object.keys(refusal.errorData!.metadata.methods)).toContain('pairOrStamp');
    expect(ran).toBe(false);
    // a union with no member a plain array could be is not stopped
    const answered = await send('stamp', [[0, 'x']]);
    expect(answered.body.stamp).toBe(1);
  });

  it('lists rest params to a client only with fixedTuples', () => {
    const router = createMionRouter();
    router.initRoutes({items: router.route((ctx, first: number, ...items: unknown[]): number => first + items.length)});
    const publicMethod = getSerializableMethod(getRouteExecutable('items')!);
    expect(publicMethod.paramsRest).toBe(fixedTuples ? true : undefined);
    expect(publicMethod.paramsWireLength).toBe(fixedTuples ? 2 : undefined);
  });

  it("flags an 'all' answer the method cap cut down to the given ids", async () => {
    initApp({getAllRemoteMethodsMaxNumber: 1});
    const body = JSON.stringify({[methodsId]: [['auth'], 'all']});
    const response = await dispatchRoute(methodsPath, body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});
    const refusal = unwrap(response.body[methodsId]) as RpcError<'metadata-only', FetchMetadataOnlyData>;
    expect(refusal.errorData!.truncated).toBe(true);
    expect(Object.keys(refusal.errorData!.metadata.methods)).toEqual(['auth']);
    expect(refusal.errorData!.metadata.batches).toBeUndefined();
  });

  it('takes the method cap as a typed router option, 100 by default', async () => {
    const allBody = JSON.stringify({[methodsId]: [['auth'], 'all']});
    const askAll = async () => {
      const response = await dispatchRoute(
        methodsPath,
        allBody,
        headersFromRecord({}),
        headersFromRecord({}),
        {body: allBody} as any,
        {}
      );
      return (unwrap(response.body[methodsId]) as RpcError<'metadata-only', FetchMetadataOnlyData>).errorData!;
    };
    createMionRouter({getAllRemoteMethodsMaxNumber: 2}).initRoutes({mionFetchMetadata, ...routes});
    expect(getRouterOptions().getAllRemoteMethodsMaxNumber).toBe(2);
    const capped = await askAll();
    expect(capped.truncated).toBe(true);
    expect(Object.keys(capped.metadata.methods)).toEqual(['auth']);
    resetRouter();

    createMionRouter().initRoutes({mionFetchMetadata, ...routes});
    expect(getRouterOptions().getAllRemoteMethodsMaxNumber).toBe(100);
    const full = await askAll();
    expect(full.truncated).toBeUndefined();
    expect(Object.keys(full.metadata.methods).length).toBeGreaterThan(2);
    expectTypeOf<RouterOptionsInput['getAllRemoteMethodsMaxNumber']>().toEqualTypeOf<number | undefined>();
  });

  it('answers a metadata-only request as a success, not an HTTP error', async () => {
    initApp();
    const body = JSON.stringify({[methodsId]: [['auth'], 'only']});
    const response = await dispatchRoute(methodsPath, body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});
    expect(response.statusCode).toBe(200);
    expect(rowsOf(response).methods).toHaveProperty('auth');
  });

  it("stops the call before its route in 'only' mode, and never runs a middleware after it", async () => {
    const runs: string[] = [];
    const router = createMionRouter({sharedDataFactory: getSharedData});
    router.initRoutes({
      mionFetchMetadata,
      gate: router.middleware((ctx): void => void runs.push('gate')),
      ping: router.route((ctx): string => (runs.push('ping'), 'pong')),
    });
    // ping takes no params, so nothing but the refusal keeps it from running
    const body = JSON.stringify({[methodsId]: [['ping'], 'only']});
    const response = await dispatchRoute('/ping', body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});
    expect(runs).toEqual([]);
    expect(response.body.ping).toBeUndefined();
    expect(rowsOf(response).methods).toHaveProperty('ping');
  });

  it('refuses a mode it does not know instead of treating it as a mode', async () => {
    const runs: string[] = [];
    const router = createMionRouter({sharedDataFactory: getSharedData});
    router.initRoutes({mionFetchMetadata, ping: router.route((ctx): string => (runs.push('ping'), 'pong'))});
    const body = JSON.stringify({[methodsId]: [['ping'], 'bogus']});
    const response = await dispatchRoute('/ping', body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});
    expect(runs).toEqual([]);
    expect(response.body[MION_ROUTES.thrownErrors]?.[methodsId]?.type).toBe('parse-error');
    expect(response.body[methodsId]).toBeUndefined();
  });

  it('must sit at the root, before any route or group', () => {
    const router = createMionRouter();
    const ping = router.route((ctx): string => 'pong');
    expect(() => router.initRoutes({ping, mionFetchMetadata})).toThrow(/at the root of your routes, before any route/);
    resetRouter();
    const nested = createMionRouter();
    expect(() => nested.initRoutes({users: {mionFetchMetadata, ping: nested.route((ctx): string => 'pong')}})).toThrow(
      /at the root of your routes/
    );
    resetRouter();
    const afterMiddleware = createMionRouter();
    const gate = afterMiddleware.middleware((ctx): void => undefined);
    expect(() =>
      afterMiddleware.initRoutes({gate, mionFetchMetadata, ping: afterMiddleware.route((ctx): string => 'pong')})
    ).not.toThrow();
  });

  it('fail when remote method is private or not defined', async () => {
    initApp();

    const methodIdList = ['parse', 'helloWorld']; // all public methods
    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({
        auth: ['token'], // middleware is required
        [methodsId]: metaParams(methodIdList),
      }),
    };
    const response = await dispatchRoute(methodsPath, request.body, request.headers, headersFromRecord({}), request, {});
    // a declared error rides its own encoder, so the slot holds the encoded shape, not the live RpcError
    expect(unwrap(response.body[methodsId])).toMatchObject({
      type: 'rpc-metadata-not-found',
      publicMessage: 'Errors getting Remote Methods Metadata',
      errorData: {
        parse: 'Remote Method parse not found',
        helloWorld: 'Remote Method helloWorld not found',
      },
    });
    // alongside a call, a refusal is not fatal: the route still runs
    expect(response.body['users/getUser']).toBe('route1');
  });

  it("names the unknown ids in 'only' mode and still answers the known ones", async () => {
    initApp();
    const body = JSON.stringify({[methodsId]: [['users/getUser', 'helloWorld'], 'only']});
    const response = await dispatchRoute(methodsPath, body, headersFromRecord({}), headersFromRecord({}), {body} as any, {});
    const refusal = unwrap(response.body[methodsId]) as RpcError<'metadata-only', FetchMetadataOnlyData>;
    expect(refusal.errorData!.notFound).toEqual({helloWorld: 'Remote Method helloWorld not found'});
    expect(refusal.errorData!.metadata.methods).toHaveProperty('users/getUser');
  });
});

describe('Restore Client Routes jit functions', () => {
  type User = {
    id: string;
    name: string;
    surname: string;
    others: string[];
  };

  const routes = {
    users: {
      getUser: mion.route((ctx, id: string): User => ({id, name: 'John', surname: 'Smith', others: []})),
    },
  } satisfies Routes;

  afterEach(() => resetRouter());

  it('should restore jit functions', async () => {
    mion.initRoutes({mionFetchMetadata, ...routes});

    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({
        [methodsId]: [['users/getUser'], 'all'],
      }),
    };
    await dispatchRoute(methodsPath, request.body, request.headers, headersFromRecord({}), request, {});
  });
});

describe('the mionFetchMetadata middleware answers on the json framing every chain uses', () => {
  afterEach(() => resetRouter());

  // The middleware pins the built-in default on its own wires, so its encoder never follows the route's.
  // Each route spells its serializer INLINE: a variable holding a build-time literal is a build error (marker-comptime-arg-not-literal).
  const expectMetadataInBody = async (routes: Routes) => {
    mion.initRoutes({mionFetchMetadata, ...routes});
    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({sayHello: ['World'], [methodsId]: metaParams(['sayHello'])}),
    };
    const response = await dispatchRoute('/sayHello', request.body, request.headers, headersFromRecord({}), request, {});
    expect(response.body.sayHello).toBe('Hello, World!');
    const metadata = unwrap(response.body[methodsId]) as SerializableMethodsData;
    expect(metadata.methods).toHaveProperty('sayHello');
  };

  it('reaches the client through the body alongside a default route answer', async () => {
    await expectMetadataInBody({
      sayHello: mion.route((ctx, name: string): string => `Hello, ${name}!`),
    } satisfies Routes);
  });

  it('reaches the client through the body alongside a mutate route answer', async () => {
    await expectMetadataInBody({
      sayHello: mion.route((ctx, name: string): string => `Hello, ${name}!`, {parser: 'mutate'}),
    } satisfies Routes);
  });

  // The middleware is in every chain, so it skips its params pipeline when no client asked for
  // metadata. Both halves matter: a request without the key must be untouched, and one WITH the key
  // must still be validated and answered.
  it('stays out of the way when no metadata was asked for', async () => {
    const routes = {
      sayHello: mion.route((ctx, name: string): string => `Hello, ${name}!`),
    } satisfies Routes;
    mion.initRoutes({mionFetchMetadata, ...routes});

    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({sayHello: ['World']}),
    };
    const response = await dispatchRoute('/sayHello', request.body, request.headers, headersFromRecord({}), request, {});

    expect(response.hasErrors).toBe(false);
    expect(response.body.sayHello).toBe('Hello, World!');
    // no answer, and no slot left behind in the response
    expect(response.body[methodsId]).toBeUndefined();
  });

  it('still validates the metadata params when they ARE sent', async () => {
    const routes = {
      sayHello: mion.route((ctx, name: string): string => `Hello, ${name}!`),
    } satisfies Routes;
    mion.initRoutes({mionFetchMetadata, ...routes});

    const request: RawRequest = {
      headers: headersFromRecord({}),
      // methodsIds must be a string[], a number is not one
      body: JSON.stringify({sayHello: ['World'], [methodsId]: metaParams([42])}),
    };
    const response = await dispatchRoute('/sayHello', request.body, request.headers, headersFromRecord({}), request, {});

    expect(response.hasErrors).toBe(true);
    expect(response.body[MION_ROUTES.thrownErrors]?.[methodsId]?.type).toBe('parse-error');
  });

  it('frames as json when mionFetchMetadata is not requested', async () => {
    const routes = {
      sayHello: mion.route((ctx, name: string): string => `Hello, ${name}!`),
    } satisfies Routes;
    mion.initRoutes({mionFetchMetadata, ...routes});

    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({
        sayHello: ['World'],
      }),
    };
    const response = await dispatchRoute('/sayHello', request.body, request.headers, headersFromRecord({}), request, {});

    expect(response.body.sayHello).toBe('Hello, World!');
  });
});

describe('metadata is generated for everything the client can call', () => {
  // Not access control: routes are the public API, and a middleware that takes params, takes headers or
  // returns data has to be described so the client can encode the call and decode the answer. Only a
  // raw middleware and a middleware with neither params nor return data have nothing to describe.
  const silent = mion.middleware((ctx): void => undefined);
  const returnsData = mion.middleware((ctx): null => null);
  const takesParams = mion.middleware((ctx, token: string): void => undefined);
  const raw = mion.rawMiddleware((ctx, req: unknown, resp: unknown, opts: unknown): void => undefined);
  const routes = {
    raw,
    takesParams,
    users: {silent, getUser: mion.route((ctx): string => 'user'), returnsData},
  } satisfies Routes;

  afterEach(() => resetRouter());
  const initApp = () =>
    createMionRouter({sharedDataFactory: (): {user: null} => ({user: null})}).initRoutes({
      mionFetchMetadata,
      ...routes,
    });

  async function describeAll(): Promise<SerializableMethodsData> {
    initApp();
    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({[methodsId]: [[], 'all']}),
    };
    const response = await dispatchRoute(methodsPath, request.body, request.headers, headersFromRecord({}), request, {});
    return rowsOf(response);
  }

  it('lists every route and every param-taking or data-returning middleware, and nothing else', async () => {
    const data = await describeAll();
    expect(Object.keys(data.methods).sort()).toEqual(['mionFetchMetadata', 'takesParams', 'users/getUser', 'users/returnsData']);
  });

  // A build-version mismatch makes the client ask about the routes it is calling. The server answers with what
  // it declares now and filters nothing: only the client holds both rows, so only the client can compare them.
  it('answers with every row asked for, even one the client already holds unchanged', async () => {
    initApp();
    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({[methodsId]: [['users/getUser', 'takesParams'], 'only']}),
    };
    const response = await dispatchRoute(methodsPath, request.body, request.headers, headersFromRecord({}), request, {});
    const data = rowsOf(response);
    // users/returnsData rides along as a middleware of users/getUser's chain: a stale chain is stale metadata too
    expect(Object.keys(data.methods).sort()).toEqual(['mionFetchMetadata', 'takesParams', 'users/getUser', 'users/returnsData']);
  });

  it('answers a by-id request for a middleware with params but reports a raw or silent one as not found', async () => {
    initApp();
    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({
        takesParams: ['token'],
        [methodsId]: metaParams(['takesParams', 'raw', 'users/silent']),
        'users/getUser': [],
      }),
    };
    const response = await dispatchRoute(methodsPath, request.body, request.headers, headersFromRecord({}), request, {});
    const result = unwrap(response.body[methodsId]) as AnyRpcError;
    expect(result.type).toBe('rpc-metadata-not-found');
    expect(result.errorData).toEqual({raw: 'Remote Method raw not found'});
  });
});

describe('the mionFetchMetadata middleware sends the build version header', () => {
  afterEach(() => resetRouter());

  function initApp(opts: RouterOptionsInput, version?: string) {
    const router = createMionRouter(opts);
    router.initRoutes(
      {
        mionFetchMetadata,
        ping: router.route((ctx): string => 'pong'),
        fails: router.route((ctx): string => {
          throw new Error('boom');
        }),
      },
      version
    );
  }

  async function call(path: string, body: string, urlQuery?: string) {
    const respHeaders = headersFromRecord({});
    await dispatchRoute(path, body, headersFromRecord({}), respHeaders, {body} as any, {}, undefined, urlQuery);
    return respHeaders.get(BUILD_VERSION_HEADER);
  }

  it('on a call that never asks it for rows', async () => {
    initApp({}, 'abc123');
    expect(await call('/ping', '{}')).toBe('abc123');
  });

  it('on a call that asks it for rows', async () => {
    initApp({}, 'abc123');
    expect(await call('/ping', JSON.stringify({[methodsId]: metaParams(['ping'])}))).toBe('abc123');
  });

  it('on a call whose route fails', async () => {
    initApp({}, 'abc123');
    expect(await call('/fails', '{}')).toBe('abc123');
  });

  it('on a call whose body failed to parse, before the middleware read it', async () => {
    initApp({}, 'abc123');
    expect(await call('/ping', '{not json')).toBe('abc123');
  });

  it('on a call the adapter refused after its route resolved', async () => {
    initApp({}, 'abc123');
    const rawRequest = {headers: headersFromRecord({})};
    const respHeaders = headersFromRecord({});
    const chain = resolveExecutionChain('/ping', undefined, rawRequest);
    await dispatchPlatformError(
      chain,
      '/ping',
      undefined,
      'POST',
      requestPayloadTooLarge(),
      rawRequest.headers,
      respHeaders,
      rawRequest
    );
    expect(respHeaders.get(BUILD_VERSION_HEADER)).toBe('abc123');
  });

  it('on a batch call', async () => {
    initApp({}, 'abc123');
    registerBatches({pings: {routes: ['ping']}});
    expect(await call(MION_BATCH_PATH, JSON.stringify({ping: []}), 'id=pings')).toBe('abc123');
  });

  it('never without a build version', async () => {
    initApp({}, '');
    expect(await call('/ping', '{}')).toBeUndefined();
  });

  it('never over a version the app pinned in responseHeaders', async () => {
    initApp({responseHeaders: {[BUILD_VERSION_HEADER]: 'mine'}}, 'abc123');
    expect(await call('/ping', '{}')).toBeUndefined();
  });

  it('never with apiVersionCheck off', async () => {
    initApp({apiVersionCheck: false}, 'abc123');
    expect(await call('/ping', '{}')).toBeUndefined();
  });

  it('never on a route outside the middleware', async () => {
    const router = createMionRouter();
    router.initRoutes({ping: router.route((ctx): string => 'pong')}, 'abc123');
    expect(await call('/ping', '{}')).toBeUndefined();
  });

  it("never on the router's own not-found answer", async () => {
    initApp({}, 'abc123');
    expect(await call('/missing', '{}')).toBeUndefined();
  });
});

// the client installer is typed from core's copies, so they must never drift apart
it("keeps core's metadata handler types equal to the handlers it runs", () => {
  type ParamsOf<F> = F extends (ctx: any, ...params: infer P) => any ? P : never;
  type Middleware = (typeof mionFetchMetadata)['handler'];
  expectTypeOf<ParamsOf<Middleware>>().toEqualTypeOf<ParamsOf<FetchMetadataHandler>>();
  expectTypeOf<ReturnType<Middleware>>().toEqualTypeOf<ReturnType<FetchMetadataHandler>>();
});

describe('added handler keys in the metadata', () => {
  type ClientReturn = SerializableMethodsData | AnyRpcError;
  type AddedKeys = MionSecurityHandlerOptions & {audit?: {level: 'high' | 'low'}};

  beforeEach(() => resetRouter());
  afterEach(() => resetRouter());

  function initAdded() {
    const app = createMionRouter.withTypes<{handler: AddedKeys}>()();
    const routes = {
      hidden: app.route((ctx): string => 'h', {cors: false, audit: {level: 'high'}}),
      log: app.middleware((ctx, line: string): string => line, {cors: false}),
      token: app.headersMiddleware((ctx, headers: HeadersSubset<'x-token'>): void => undefined, {cors: false}),
      open: app.route((ctx): string => 'o'),
    } satisfies Routes;
    app.initRoutes({mionFetchMetadata, ...routes});
  }
  const metadataOf = (...ids: string[]): SerializableMethodsData => {
    const response = {methods: {} as MethodsCache, deps: {}, purFnDeps: {}};
    for (const id of ids) response.methods[id] = getSerializableMethod((getRouteExecutable(id) ?? getMiddlewareExecutable(id))!);
    return response;
  };

  it('validates metadata carrying added keys with no error', () => {
    initAdded();
    const typeErrors = createGetValidationErrorsFn<ClientReturn>();
    expect(typeErrors(metadataOf('hidden', 'log', 'token', 'open'))).toEqual([]);
  });

  it('still refuses a wrong value for an option mion owns', () => {
    initAdded();
    const typeErrors = createGetValidationErrorsFn<ClientReturn>();
    const metadata = metadataOf('hidden');
    metadata.methods.hidden.options = {...metadata.methods.hidden.options, alwaysRun: 'yes' as any};
    expect(typeErrors(metadata)).not.toEqual([]);
  });

  it('keeps the added keys through the clone encode and decode the metadata route uses', () => {
    initAdded();
    const encodeJson = createJsonEncoderFn<ClientReturn>();
    const decodeJson = createJsonDecoderFn<ClientReturn>();
    const decoded = decodeJson(encodeJson(metadataOf('hidden', 'log', 'token', 'open'))!) as SerializableMethodsData;
    expect(decoded.methods.hidden.options).toEqual(
      expect.objectContaining({cors: false, audit: {level: 'high'}, alwaysRun: false})
    );
    expect(decoded.methods.log.options).toEqual(expect.objectContaining({cors: false, alwaysRun: false}));
    expect(decoded.methods.token.options).toEqual(expect.objectContaining({cors: false, alwaysRun: false}));
    expect(decoded.methods.open.options).not.toHaveProperty('cors');
  });

  it('answers a metadata request with the added keys', async () => {
    initAdded();
    const request: RawRequest = {
      headers: headersFromRecord({}),
      body: JSON.stringify({[methodsId]: [['hidden', 'log', 'token'], 'only']}),
    };
    const response = await dispatchRoute('/hidden', request.body, request.headers, headersFromRecord({}), request, {});
    const data = rowsOf(response);
    expect(data.methods.hidden.options).toEqual(expect.objectContaining({cors: false, audit: {level: 'high'}}));
    expect(data.methods.log.options.cors).toBe(false);
    expect(data.methods.token.options.cors).toBe(false);
  });
});
