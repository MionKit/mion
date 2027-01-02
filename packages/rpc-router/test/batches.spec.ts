/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expect, beforeEach} from 'vitest';
import {createMionRouter, resetRouter, setPlatformConfig} from '../src/router.ts';
import {dispatchRoute} from '../src/dispatch.ts';
import {createCallContext} from '../src/callContext.ts';
import {MionHeaders} from '../src/types/context.ts';
import {Routes} from '../src/types/general.ts';
import {
  MION_BATCH_KEY,
  MION_BATCH_PATH,
  MION_ROUTES,
  RpcError,
  FatalError,
  StatusCodes,
  registerInputMapperTuple,
  type AnyRpcError,
} from '@mionjs/core';
import type {BatchDefinition} from '@mionjs/core';
import {getRTUtils} from '@mionjs/run-types/runtime';
import type {Email, Transform} from '@mionjs/run-types/formats';
import {headersFromRecord} from '../src/lib/headers.ts';
import {mionFetchMetadata} from '../middlewares.ts';
import {fixedTuples} from './support/fixedTuples.ts';
import {
  registerBatches,
  getBatch,
  getBatchIds,
  clearBatches,
  replaceBatches,
  resolveBatchMaxBodySize,
  readBatchId,
} from '../src/batches.ts';

type BatchShared = {middlewareCalled?: number; scopedMiddlewareCalled?: number};
const mion = createMionRouter({sharedDataFactory: (): BatchShared => ({middlewareCalled: 0})});

// A batch runs several routes in ONE request, sharing the call context between them. The build
// compiles every batch into a table the server registers at boot; a request carries only the
// batch id (`/mion-batch?id=<batchId>`) and the server merges the routes' execution chains once
// per id, keeping the merged chain on the registered entry.

type RawRequest = {
  headers: MionHeaders;
  body: string;
};

// The metadata route returns a union, so its answer rides the `[memberIndex, value]` envelope.
const unwrapUnion = (value: any): any => (Array.isArray(value) ? value[1] : value);

describe('batches', () => {
  const getDefaultRequest = (body: Record<string, any[]>, headers: Record<string, string> = {}): RawRequest => ({
    headers: headersFromRecord(headers),
    body: JSON.stringify(body),
  });

  /** Sends a batch request the way the client does: the batch path plus `id=<batchId>` in the query. */
  const dispatchBatch = (request: RawRequest, urlQuery: string | undefined, path: string = MION_BATCH_PATH) =>
    dispatchRoute(path, request.body, request.headers, headersFromRecord({}), request, {}, undefined, urlQuery);

  const thrownErrors = (response: Awaited<ReturnType<typeof dispatchRoute>>): Record<string, AnyRpcError> =>
    response.body[MION_ROUTES.thrownErrors] as Record<string, AnyRpcError>;

  beforeEach(() => resetRouter());

  describe('route name validation', () => {
    it('should reject route names containing commas', async () => {
      const routesWithComma = {
        'route,with,commas': mion.route((ctx): string => 'test'),
      } satisfies Routes;

      expect(() => mion.initRoutes(routesWithComma)).toThrow('Route names cannot contain commas');
    });

    it("should reject route names containing '#'", async () => {
      const routesWithHash = {
        'route#0': mion.route((ctx): string => 'test'),
      } satisfies Routes;

      expect(() => mion.initRoutes(routesWithHash)).toThrow("Route names cannot contain '#'");
    });

    it('should reject route names using the reserved batch route name', async () => {
      const routesWithBatchName = {
        [MION_BATCH_KEY]: mion.route((ctx): string => 'test'),
      } satisfies Routes;

      expect(() => mion.initRoutes(routesWithBatchName)).toThrow(`'${MION_BATCH_KEY}' is a reserved mion route name`);
    });

    it('should reject a route named then, which an awaited client proxy would call', async () => {
      expect(() => mion.initRoutes({then: mion.route((ctx): string => 'test')})).toThrow(`'then' is a reserved mion route name`);
    });

    it('should reject a nested route named then', async () => {
      expect(() => mion.initRoutes({users: {then: mion.route((ctx): string => 'test')}})).toThrow(
        `'then' is a reserved mion route name`
      );
    });
  });

  describe('batch execution', () => {
    const route1 = mion.route((ctx): string => 'result1');
    const routeX2 = mion.route((ctx, value: number): number => value * 2);
    const routeSum = mion.route((ctx, a: number, b: number): number => a + b);

    const sharedMiddleware = mion.middleware((ctx): void => {
      ctx.shared.middlewareCalled = (ctx.shared.middlewareCalled || 0) + 1;
    });

    const routes = {
      route1,
      routeX2,
      routeSum,
    } satisfies Routes;

    const routesWithMiddleware = {
      sharedMiddleware,
      route1,
      routeX2,
    } satisfies Routes;

    it('should execute a single route in a batch', async () => {
      mion.initRoutes(routes);
      registerBatches({single: {routes: ['route1']}});

      const response = await dispatchBatch(getDefaultRequest({route1: []}), 'id=single');

      expect(response.hasErrors).toBe(false);
      expect(response.body.route1).toBe('result1');
    });

    it('should execute multiple routes in a batch', async () => {
      mion.initRoutes(routes);
      registerBatches({three: {routes: ['route1', 'routeX2', 'routeSum']}});

      const request = getDefaultRequest({
        route1: [],
        routeX2: [5],
        routeSum: [10, 20],
      });
      const response = await dispatchBatch(request, 'id=three');

      expect(response.hasErrors).toBe(false);
      expect(response.body.route1).toBe('result1');
      expect(response.body.routeX2).toBe(10);
      expect(response.body.routeSum).toBe(30);
    });

    it('should execute a batch under a basePath prefix', async () => {
      createMionRouter({basePath: 'api/v1'}).initRoutes(routes);
      // the table holds route IDS, never paths: the prefix is the server's business
      registerBatches({two: {routes: ['route1', 'routeX2']}});

      const request = getDefaultRequest({
        route1: [],
        routeX2: [5],
      });
      // The client sends the batch request to the prefixed batch path
      const response = await dispatchBatch(request, 'id=two', '/api/v1/mion-batch');

      expect(response.hasErrors).toBe(false);
      expect(response.body.route1).toBe('result1');
      expect(response.body.routeX2).toBe(10);
    });

    it('should deduplicate shared middlewares', async () => {
      createMionRouter({sharedDataFactory: (): BatchShared => ({middlewareCalled: 0})}).initRoutes(routesWithMiddleware);
      registerBatches({two: {routes: ['route1', 'routeX2']}});

      const request = getDefaultRequest({
        route1: [],
        routeX2: [5],
      });
      const response = await dispatchBatch(request, 'id=two');

      expect(response.hasErrors).toBe(false);
      expect(response.body.route1).toBe('result1');
      expect(response.body.routeX2).toBe(10);

      // The merged chain lives on the registered entry (no pathTransform, so the key is '')
      const chain = getBatch('two')!.chains.get('');
      expect(chain).toBeDefined();
      // routeIndex is the actual route index from the first route's chain
      expect(chain!.routeIndex).toBeGreaterThanOrEqual(0);

      const middlewareCount = chain!.methods.filter((m) => m.id === 'sharedMiddleware').length;
      expect(middlewareCount).toBe(1);

      // Both route handlers should be present
      expect(chain!.methods.find((m) => m.id === 'route1')).toBeDefined();
      expect(chain!.methods.find((m) => m.id === 'routeX2')).toBeDefined();

      // Verify the chain includes deserialization and serialization
      expect(chain!.methods.find((m) => m.id === 'mionDeserializeRequest')).toBeDefined();
      expect(chain!.methods.find((m) => m.id === 'mionSerializeResponse')).toBeDefined();
    });

    it('should throw batch-route-not-found when a registered batch names a route the server lacks', async () => {
      mion.initRoutes(routes);
      registerBatches({stale: {routes: ['route1', 'nonExistent']}});

      // Errors during batch chain building are thrown as exceptions since they happen during context creation
      await expect(dispatchBatch(getDefaultRequest({}), 'id=stale')).rejects.toMatchObject({
        type: 'batch-route-not-found',
        statusCode: StatusCodes.UNEXPECTED_ERROR,
        errorData: {batchId: 'stale', routeId: 'nonExistent'},
      });
    });

    it('should apply pathTransform to the batch route paths', async () => {
      createMionRouter({
        pathTransform: (req, path) => path.replace('/v1', ''),
      }).initRoutes(routes);
      // the table names 'v1/route1', which no route answers to: the transform maps it onto /route1
      registerBatches({one: {routes: ['v1/route1']}});

      const response = await dispatchBatch(getDefaultRequest({route1: []}), 'id=one');

      expect(response.hasErrors).toBe(false);
      expect(response.body.route1).toBe('result1');
    });

    it('the same batch is batch-route-not-found without the pathTransform', async () => {
      mion.initRoutes(routes);
      registerBatches({one: {routes: ['v1/route1']}});

      await expect(dispatchBatch(getDefaultRequest({route1: []}), 'id=one')).rejects.toMatchObject({
        type: 'batch-route-not-found',
      });
    });

    it('should stop execution on first route error', async () => {
      const errorRoute = mion.route((ctx): string => {
        throw new RpcError({
          publicMessage: 'Test error',
          type: 'test-error',
        });
      });

      const routesWithError = {
        errorRoute,
        route1,
      } satisfies Routes;

      mion.initRoutes(routesWithError);
      registerBatches({failing: {routes: ['errorRoute', 'route1']}});

      const request = getDefaultRequest({
        errorRoute: [],
        route1: [],
      });
      const response = await dispatchBatch(request, 'id=failing');

      expect(response.hasErrors).toBe(true);
      expect(thrownErrors(response).errorRoute.type).toBe('test-error');
      // route1 should not have been executed due to error in errorRoute (unless it has alwaysRun: true)
      expect(response.body.route1).toBeUndefined();
    });

    // A batch runs its routes in order on ONE chain, so a FatalError ends the whole batch: every
    // later route is skipped, the error stays in its own typed slot, and alwaysRun middlewares still run.
    it('a returned FatalError from the first route skips every later route', async () => {
      const ran: string[] = [];
      const gate = mion.route((): string | RpcError<'not-authorized'> => {
        ran.push('gate');
        return new FatalError({publicMessage: 'Not Authorized', type: 'not-authorized'});
      });
      const route1 = mion.route((): string => {
        ran.push('route1');
        return 'result1';
      });
      const route2 = mion.route((): string => {
        ran.push('route2');
        return 'result2';
      });
      const always = mion.middleware(
        (): void => {
          ran.push('always');
        },
        {alwaysRun: true}
      );
      mion.initRoutes({gate, route1, route2, always});
      registerBatches({gated: {routes: ['gate', 'route1', 'route2']}});

      const response = await dispatchBatch(getDefaultRequest({gate: [], route1: [], route2: []}), 'id=gated');

      expect(ran).toEqual(['gate', 'always']);
      expect(response.hasErrors).toBe(true);
      expect(response.fatalError?.type).toBe('not-authorized');
      const unwrap = (value: unknown): AnyRpcError => (Array.isArray(value) ? value[1] : value) as AnyRpcError;
      expect(unwrap(response.body.gate).type).toBe('not-authorized');
      expect(response.body.route1).toBeUndefined();
      expect(response.body.route2).toBeUndefined();
      expect(thrownErrors(response)).toBeUndefined();
    });

    it('a returned FatalError in the middle keeps what ran before it and skips what comes after', async () => {
      const ran: string[] = [];
      const route1 = mion.route((): string => {
        ran.push('route1');
        return 'result1';
      });
      const gate = mion.route((): string | RpcError<'not-authorized'> => {
        ran.push('gate');
        return new FatalError({publicMessage: 'Not Authorized', type: 'not-authorized'});
      });
      const route2 = mion.route((): string => {
        ran.push('route2');
        return 'result2';
      });
      mion.initRoutes({route1, gate, route2});
      registerBatches({gatedMiddle: {routes: ['route1', 'gate', 'route2']}});

      const response = await dispatchBatch(getDefaultRequest({route1: [], gate: [], route2: []}), 'id=gatedMiddle');

      expect(ran).toEqual(['route1', 'gate']);
      expect(response.hasErrors).toBe(true);
      expect(response.body.route1).toBe('result1');
      expect(response.body.route2).toBeUndefined();
    });

    it('a plain returned RpcError from one route leaves the other routes running', async () => {
      const failing = mion.route((): string | RpcError<'declared-error'> => {
        return new RpcError({publicMessage: 'declared', type: 'declared-error'});
      });
      const route1 = mion.route((): string => 'result1');
      mion.initRoutes({failing, route1});
      registerBatches({isolated: {routes: ['failing', 'route1']}});

      const response = await dispatchBatch(getDefaultRequest({failing: [], route1: []}), 'id=isolated');

      expect(response.hasErrors).toBe(false);
      expect(response.fatalError).toBeUndefined();
      expect(response.body.route1).toBe('result1');
    });
  });

  // ############# unknown id #############
  // The id is the ONLY untrusted input. Anything that does not name a registered batch is the same
  // 404, resolved while the context is acquired: the not-found chain answers it and the body is
  // never read.
  describe('batch id resolution', () => {
    const route1 = mion.route((ctx): string => 'result1');

    beforeEach(async () => {
      mion.initRoutes({route1});
      registerBatches({known: {routes: ['route1']}});
    });

    it('resolves a registered id', async () => {
      const response = await dispatchBatch(getDefaultRequest({route1: []}), 'id=known');
      expect(response.hasErrors).toBe(false);
      expect(response.body.route1).toBe('result1');
    });

    it('finds the id after another parameter', async () => {
      const response = await dispatchBatch(getDefaultRequest({route1: []}), 'trace=1&id=known');
      expect(response.hasErrors).toBe(false);
    });

    it('decodes a percent-encoded id', () => {
      expect(readBatchId('id=a%2Fb')).toBe('a/b');
    });

    it.each([
      ['no query string', undefined],
      ['no id parameter', 'data=abc'],
      ['an empty id', 'id='],
      ['an unregistered id', 'id=unknown'],
      ['an unregistered id after another parameter', 'trace=1&id=unknown'],
      ['a prototype name', 'id=__proto__'],
      ['a constructor name', 'id=constructor'],
      ['invalid percent-encoding', 'id=%E0%A4%A'],
      ['the known id as a value of another parameter', 'batch=known'],
    ])('refuses %s with batch-unknown-id before the body is read', async (_label, urlQuery) => {
      const response = await dispatchBatch(getDefaultRequest({route1: []}), urlQuery);
      expect(response.statusCode).toBe(StatusCodes.NOT_FOUND);
      expect(thrownErrors(response)[MION_ROUTES.batchNotFound]).toMatchObject({
        type: 'batch-unknown-id',
        statusCode: StatusCodes.NOT_FOUND,
      });
    });

    it('readBatchId returns undefined for every unreadable form', () => {
      expect(readBatchId(undefined)).toBeUndefined();
      expect(readBatchId('')).toBeUndefined();
      expect(readBatchId('id=')).toBeUndefined();
      expect(readBatchId('id=%E0%A4%A')).toBeUndefined();
      expect(readBatchId('batch=known')).toBeUndefined();
    });
  });

  // ############# registry #############
  describe('batch registry', () => {
    const route1 = mion.route((ctx): string => 'result1');
    const routeX2 = mion.route((ctx, value: number): number => value * 2);

    const routes = {
      route1,
      routeX2,
    } satisfies Routes;

    it('builds the merged chain once per id and reuses it', async () => {
      mion.initRoutes(routes);
      registerBatches({one: {routes: ['route1']}});
      expect(getBatch('one')!.chains.size).toBe(0);

      const request = getDefaultRequest({route1: []});
      await dispatchBatch(request, 'id=one');
      expect(getBatch('one')!.chains.size).toBe(1);
      const firstChain = getBatch('one')!.chains.get('');

      await dispatchBatch(request, 'id=one');
      expect(getBatch('one')!.chains.size).toBe(1);
      expect(getBatch('one')!.chains.get('')).toBe(firstChain);
    });

    it('keeps one chain per tenant under a pathTransform', async () => {
      createMionRouter({
        pathTransform: (req: {headers: {get(name: string): string | null | undefined}}, path: string) =>
          path === '/route1' ? (req.headers.get('x-tenant') === 'x2' ? '/routeX2' : path) : path,
      }).initRoutes(routes);
      registerBatches({one: {routes: ['route1']}});

      const first = await dispatchBatch(getDefaultRequest({route1: []}, {'x-tenant': 'a'}), 'id=one');
      const second = await dispatchBatch(getDefaultRequest({routeX2: [4]}, {'x-tenant': 'x2'}), 'id=one');

      expect(first.body.route1).toBe('result1');
      expect(second.body.routeX2).toBe(8);
      expect(second.body.route1).toBeUndefined();
      expect(getBatch('one')!.chains.size).toBe(2);
      expect([...getBatch('one')!.chains.keys()].sort()).toEqual(['/route1', '/routeX2']);
    });

    it('clearBatches empties the registry', async () => {
      mion.initRoutes(routes);
      registerBatches({one: {routes: ['route1']}, two: {routes: ['route1', 'routeX2']}});
      expect(getBatchIds()).toEqual(['one', 'two']);

      clearBatches();

      expect(getBatchIds()).toEqual([]);
      expect(getBatch('one')).toBeUndefined();
    });

    it('resetRouter empties the registry', async () => {
      mion.initRoutes(routes);
      registerBatches({one: {routes: ['route1']}});
      expect(getBatchIds()).toEqual(['one']);

      resetRouter();

      expect(getBatchIds()).toEqual([]);
    });

    it('re-registering an id replaces the entry and drops its chains', async () => {
      mion.initRoutes(routes);
      registerBatches({one: {routes: ['route1']}});
      await dispatchBatch(getDefaultRequest({route1: []}), 'id=one');
      expect(getBatch('one')!.routes).toEqual(['route1']);
      expect(getBatch('one')!.chains.size).toBe(1);

      registerBatches({one: {routes: ['routeX2']}});

      expect(getBatch('one')!.routes).toEqual(['routeX2']);
      expect(getBatch('one')!.chains.size).toBe(0);
      const response = await dispatchBatch(getDefaultRequest({routeX2: [3]}), 'id=one');
      expect(response.body.routeX2).toBe(6);
      expect(getBatchIds()).toEqual(['one']);
    });

    it('copies the definition so a later mutation of the table does not reach the registry', () => {
      const definition: BatchDefinition = {routes: ['route1'], mappings: []};
      registerBatches({one: definition});
      definition.routes.push('routeX2');
      expect(getBatch('one')!.routes).toEqual(['route1']);
    });

    it('lists the registered ids', () => {
      expect(getBatchIds()).toEqual([]);
      registerBatches({a: {routes: ['route1']}, b: {routes: ['routeX2']}});
      expect(getBatchIds()).toEqual(['a', 'b']);
    });

    it('the metadata route lists the batch ids when all methods are requested', async () => {
      mion.initRoutes({mionFetchMetadata, ...routes});
      registerBatches({a: {routes: ['route1']}, b: {routes: ['route1', 'routeX2']}});

      const methodsId = 'mionFetchMetadata';
      const request = getDefaultRequest({[methodsId]: [[], 'all']});
      const response = await dispatchRoute('/route1', request.body, request.headers, headersFromRecord({}), request, {});

      expect(unwrapUnion(response.body[methodsId]).errorData.metadata.batches).toEqual(['a', 'b']);
    });

    it('the metadata route omits the batch ids when only some methods are requested', async () => {
      mion.initRoutes({mionFetchMetadata, ...routes});
      registerBatches({a: {routes: ['route1']}});

      const methodsId = 'mionFetchMetadata';
      const request = getDefaultRequest({[methodsId]: [['route1'], 'only']});
      const response = await dispatchRoute('/route1', request.body, request.headers, headersFromRecord({}), request, {});

      expect(unwrapUnion(response.body[methodsId]).errorData.metadata.batches).toBeUndefined();
    });
  });

  // ############# malformed definitions #############
  // The table is build-generated, so a bad entry is a configuration error: it throws a plain Error
  // at registration (server boot), never an RpcError at request time.
  describe('registerBatches rejects a malformed definition', () => {
    it.each([
      ['an empty id', {'': {routes: ['route1']}}, /empty id/],
      ['a non-object definition', {bad: 'nope' as never}, /expected an object/],
      ['a null definition', {bad: null as never}, /expected an object/],
      ['missing routes', {bad: {} as never}, /`routes` must be a non-empty array/],
      ['empty routes', {bad: {routes: []}}, /`routes` must be a non-empty array/],
      ['a non-array routes', {bad: {routes: 'route1' as never}}, /`routes` must be a non-empty array/],
      ['a non-string route', {bad: {routes: ['route1', 2 as never]}}, /`routes` must be route ids/],
      ['an empty route id', {bad: {routes: ['']}}, /`routes` must be route ids/],
      ['a non-array mappings', {bad: {routes: ['route1'], mappings: 'nope' as never}}, /`mappings` must be an array/],
      ['a non-object mapping', {bad: {routes: ['route1'], mappings: ['nope' as never]}}, /every mapping must be an object/],
      [
        'a non-string mapping field',
        {bad: {routes: ['a', 'b'], mappings: [{fromId: 1 as never, toId: 'b', mapperKey: 'x', paramIndex: 0}]}},
        /must be strings/,
      ],
      [
        'a mapping source outside the batch',
        {bad: {routes: ['a', 'b'], mappings: [{fromId: 'c', toId: 'b', mapperKey: 'x', paramIndex: 0}]}},
        /mapping source 'c' is not a route of the batch/,
      ],
      [
        'a mapping target outside the batch',
        {bad: {routes: ['a', 'b'], mappings: [{fromId: 'a', toId: 'c', mapperKey: 'x', paramIndex: 0}]}},
        /mapping target 'c' is not a route of the batch/,
      ],
    ])('rejects %s', (_label, table, expected) => {
      expect(() => registerBatches(table as Record<string, BatchDefinition>)).toThrow(expected);
      expect(getBatchIds()).toEqual([]);
    });

    // the values that would turn an array index into an arbitrary property write
    it.each<[unknown, string]>([
      ['__proto__', 'prototype pollution'],
      ['length', 'array truncation'],
      ['0', 'a numeric string is still a string'],
      [-1, 'negative'],
      [1.5, 'fractional'],
      [NaN, 'not a number'],
      [null, 'null'],
    ])('rejects paramIndex %s (%s)', (paramIndex) => {
      const table = {
        bad: {routes: ['a', 'b'], mappings: [{fromId: 'a', toId: 'b', mapperKey: 'x', paramIndex: paramIndex as never}]},
      };
      expect(() => registerBatches(table)).toThrow(/paramIndex.*must be a non-negative integer/);
      expect(getBatchIds()).toEqual([]);
    });

    it('names the batch id in the error', () => {
      expect(() => registerBatches({orders: {routes: []}})).toThrow(/batch 'orders' is malformed/);
    });

    it('is a plain Error, not an RpcError', () => {
      let caught: unknown;
      try {
        registerBatches({orders: {routes: []}});
      } catch (err) {
        caught = err;
      }
      expect(caught).toBeInstanceOf(Error);
      expect(caught).not.toBeInstanceOf(RpcError);
    });
  });

  // ############# whole-table replace (what the generated module calls) #############
  describe('replaceBatches', () => {
    const route1 = mion.route((ctx): string => 'result1');

    it('installs exactly the given table, dropping ids absent from it', async () => {
      mion.initRoutes({route1});
      registerBatches({old: {routes: ['route1']}, kept: {routes: ['route1']}});
      await dispatchBatch(getDefaultRequest({route1: []}), 'id=kept');
      expect(getBatch('kept')?.chains.size).toBe(1);

      // the client build rewrote the module: a re-evaluation must leave nothing from before
      replaceBatches({kept: {routes: ['route1']}, added: {routes: ['route1']}});
      expect(getBatchIds().sort()).toEqual(['added', 'kept']);
      // a kept id gets a fresh entry, so its merged chain is rebuilt from the new definition
      expect(getBatch('kept')?.chains.size).toBe(0);
      const dropped = await dispatchBatch(getDefaultRequest({route1: []}), 'id=old');
      expect(thrownErrors(dropped)[MION_ROUTES.batchNotFound]).toMatchObject({type: 'batch-unknown-id'});
      const response = await dispatchBatch(getDefaultRequest({route1: []}), 'id=added');
      expect(response.hasErrors).toBe(false);
      expect(response.body.route1).toBe('result1');
    });

    it('an empty table leaves no batch registered', async () => {
      mion.initRoutes({route1});
      registerBatches({old: {routes: ['route1']}});
      replaceBatches({});
      expect(getBatchIds()).toEqual([]);
    });
  });

  // ############# request body limit #############
  describe('batch body size', () => {
    // `text: string` has no maximum, so the route's chain takes the platform adapter's number
    const echo = mion.route((ctx, text: string): string => text);

    it("a batch sums its member routes' resolved limits plus the envelope, fixed on the entry at first use", async () => {
      mion.initRoutes({echo});
      setPlatformConfig({maxBodySize: 64});
      registerBatches({one: {routes: ['echo']}});
      const entry = getBatch('one')!;
      expect(entry.maxBodySize).toBeUndefined();
      expect(createCallContext(MION_BATCH_PATH, 'id=one', {}, headersFromRecord({}), headersFromRecord({})).maxBodySize).toBe(
        64 + 2
      );
      expect(entry.maxBodySize).toBe(64 + 2);
    });

    it("a member with its own option contributes that number, not the platform's", async () => {
      const capped = mion.route((ctx, text: string): string => text, {maxBodySize: 10});
      mion.initRoutes({echo, capped});
      setPlatformConfig({maxBodySize: 64});
      registerBatches({two: {routes: ['echo', 'capped']}});
      expect(createCallContext(MION_BATCH_PATH, 'id=two', {}, headersFromRecord({}), headersFromRecord({})).maxBodySize).toBe(
        64 + 10 + 2
      );
    });

    it('resolveBatchMaxBodySize keeps the limit once fixed', async () => {
      mion.initRoutes({echo});
      registerBatches({one: {routes: ['echo']}});
      const entry = getBatch('one')!;
      entry.maxBodySize = 10;
      expect(resolveBatchMaxBodySize(entry, [])).toBe(10);
    });

    it('a batch body one byte over the limit is refused, a body at the limit passes', async () => {
      const body = JSON.stringify({echo: ['hello']});
      // the member chain takes the platform number, the batch adds the two braces
      mion.initRoutes({echo});
      setPlatformConfig({maxBodySize: body.length - 2});
      registerBatches({one: {routes: ['echo']}});

      const atLimit = await dispatchBatch({headers: headersFromRecord({}), body}, 'id=one');
      expect(atLimit.hasErrors).toBe(false);
      expect(atLimit.body.echo).toBe('hello');

      const overLimit = await dispatchBatch({headers: headersFromRecord({}), body: body + ' '}, 'id=one');
      expect(overLimit.statusCode).toBe(StatusCodes.PAYLOAD_TOO_LARGE);
      expect(thrownErrors(overLimit)['mionDeserializeRequest'].type).toBe('request-payload-too-large');
      expect(overLimit.headers.get('x-rpc-error')).toBe('request-payload-too-large');
    });

    it('a batch reads the limit fixed on its entry, not the platform number', async () => {
      const body = JSON.stringify({echo: ['hello']});
      mion.initRoutes({echo});
      setPlatformConfig({maxBodySize: 1_000_000});
      registerBatches({one: {routes: ['echo']}});
      getBatch('one')!.maxBodySize = body.length - 1;

      const response = await dispatchBatch({headers: headersFromRecord({}), body}, 'id=one');
      expect(response.statusCode).toBe(StatusCodes.PAYLOAD_TOO_LARGE);
      expect(thrownErrors(response)['mionDeserializeRequest'].type).toBe('request-payload-too-large');
    });
  });

  describe('scoped middlewares in batches', () => {
    const route1 = mion.route((ctx): string => 'result1');
    const route2 = mion.route((ctx): string => 'result2');
    const route3 = mion.route((ctx): string => 'result3');

    const scopedMiddleware = mion.middleware((ctx): void => {
      ctx.shared.scopedMiddlewareCalled = (ctx.shared.scopedMiddlewareCalled || 0) + 1;
    });

    const routes = {
      route1,
      other: {
        scopedMiddleware,
        route2,
      },
      route3,
    } satisfies Routes;

    const chainMethodIds = (id: string) =>
      getBatch(id)!
        .chains.get('')!
        .methods.filter((m) => ['route1', 'other/scopedMiddleware', 'other/route2', 'route3'].includes(m.id))
        .map((m) => m.id);

    it('should include scoped middleware when route from that scope is called', async () => {
      createMionRouter({sharedDataFactory: (): BatchShared => ({scopedMiddlewareCalled: 0})}).initRoutes(routes);
      registerBatches({mixed: {routes: ['route1', 'other/route2', 'route3']}});

      const request = getDefaultRequest({
        route1: [],
        'other/route2': [],
        route3: [],
      });
      const response = await dispatchBatch(request, 'id=mixed');

      expect(response.hasErrors).toBe(false);
      expect(response.body.route1).toBe('result1');
      expect(response.body['other/route2']).toBe('result2');
      expect(response.body.route3).toBe('result3');

      const chain = getBatch('mixed')!.chains.get('')!;
      expect(chain.methods.find((m) => m.id === 'other/scopedMiddleware')).toBeDefined();

      expect(chainMethodIds('mixed')).toEqual(['route1', 'other/scopedMiddleware', 'other/route2', 'route3']);
    });

    it('should maintain correct order when scoped route is called first', async () => {
      createMionRouter({sharedDataFactory: (): BatchShared => ({scopedMiddlewareCalled: 0})}).initRoutes(routes);
      registerBatches({scopedFirst: {routes: ['other/route2', 'route1', 'route3']}});

      const request = getDefaultRequest({
        'other/route2': [],
        route1: [],
        route3: [],
      });
      const response = await dispatchBatch(request, 'id=scopedFirst');

      expect(response.hasErrors).toBe(false);
      expect(response.body['other/route2']).toBe('result2');
      expect(response.body.route1).toBe('result1');
      expect(response.body.route3).toBe('result3');

      expect(chainMethodIds('scopedFirst')).toEqual(['other/scopedMiddleware', 'other/route2', 'route1', 'route3']);
    });

    it('should not include scoped middleware when no routes from that scope are called', async () => {
      createMionRouter({sharedDataFactory: (): BatchShared => ({scopedMiddlewareCalled: 0})}).initRoutes(routes);
      registerBatches({unscoped: {routes: ['route1', 'route3']}});

      const request = getDefaultRequest({
        route1: [],
        route3: [],
      });
      const response = await dispatchBatch(request, 'id=unscoped');

      expect(response.hasErrors).toBe(false);
      expect(response.body.route1).toBe('result1');
      expect(response.body.route3).toBe('result3');

      const chain = getBatch('unscoped')!.chains.get('')!;
      expect(chain.methods.find((m) => m.id === 'other/scopedMiddleware')).toBeUndefined();
    });
  });

  // ############# input mappings #############
  describe('batch input mappings', () => {
    const source = mion.route((ctx): {id: number} => ({id: 7}));
    const target = mion.route((ctx, id: number | null): number => (id ?? -1) * 10);
    const mapperRoutes = {source, target} satisfies Routes;

    const withMapping = (mapperKey: string, paramIndex = 0): BatchDefinition => ({
      routes: ['source', 'target'],
      mappings: [{fromId: 'source', toId: 'target', mapperKey, paramIndex}],
    });

    // A mapper id is the pure fn's own id: where the CLIENT wrote it. The server
    // learns it through the generated batches module, which hands each mapper's
    // tuple to registerInputMapperTuple — the one lane that opts an id in.
    const MAPPER = '@acme/app/src/batches#';
    const registerMapper = (id: string, code: string): void =>
      registerInputMapperTuple(id, [2, undefined, undefined, id, [], code, []]);

    beforeEach(async () => {
      mion.initRoutes(mapperRoutes);
    });

    it('feeds the source output into the target param through an allow-listed mapper', async () => {
      registerMapper(`${MAPPER}toId`, 'return (value) => value.id;');
      registerBatches({mapped: withMapping(`${MAPPER}toId`)});

      const response = await dispatchBatch(getDefaultRequest({source: [], target: [null]}), 'id=mapped');

      expect(response.hasErrors).toBe(false);
      expect(response.body.source).toEqual({id: 7});
      expect(response.body.target).toBe(70);

      // the mapping step sits between the two routes in the merged chain
      const ids = getBatch('mapped')!
        .chains.get('')!
        .methods.map((m) => m.id);
      const sourceIndex = ids.indexOf('source');
      const targetIndex = ids.indexOf('target');
      const mappingIndex = ids.findIndex((id) => id.startsWith('mionInputFrom_'));
      expect(sourceIndex).toBeLessThan(mappingIndex);
      expect(mappingIndex).toBeLessThan(targetIndex);
    });

    it('a source that returns a DECLARED error puts batch-mapping-source-failed in @thrownErrors and skips the target', async () => {
      let targetRuns = 0;
      const failingSource = mion.route(
        (ctx): {id: number} | RpcError<'source-error'> => new RpcError({type: 'source-error', publicMessage: 'no source'})
      );
      const countingTarget = mion.route((ctx, id: number | null): number => {
        targetRuns++;
        return (id ?? -1) * 10;
      });
      resetRouter();
      mion.initRoutes({source: failingSource, target: countingTarget});
      registerMapper(`${MAPPER}sourceFailed`, 'return (value) => value.id;');
      registerBatches({sourceFailed: withMapping(`${MAPPER}sourceFailed`)});

      const response = await dispatchBatch(getDefaultRequest({source: [], target: [null]}), 'id=sourceFailed');

      // a returned error is a declared response, never a thrown one: the batch keeps going
      expect(response.hasErrors).toBe(false);
      // a union return travels as its `[index, value]` envelope once serialized
      const unwrap = (value: unknown): AnyRpcError => (Array.isArray(value) ? value[1] : value) as AnyRpcError;
      expect(unwrap(response.body.source).type).toBe('source-error');
      // the target's slot only ever holds what the target declares
      expect(response.body.target).toBeUndefined();
      const targetError = thrownErrors(response).target;
      expect(targetError.type).toBe('batch-mapping-source-failed');
      expect(targetError.publicMessage).toContain("'source'");
      expect(targetError.publicMessage).toContain("'target'");
      expect(targetRuns).toBe(0);
      // the route's own RemoteMethod was copied, never mutated: a plain call still runs the handler
      const plain = await dispatchRoute(
        '/target',
        JSON.stringify({target: [4]}),
        headersFromRecord({}),
        headersFromRecord({}),
        {},
        {}
      );
      expect(plain.body.target).toBe(40);
      expect(targetRuns).toBe(1);
    });

    it('a chain A -> B -> C whose first source fails skips B and C, each with its own @thrownErrors entry', async () => {
      let runs = 0;
      const failingSource = mion.route(
        (ctx): {id: number} | RpcError<'source-error'> => new RpcError({type: 'source-error', publicMessage: 'no source'})
      );
      const middle = mion.route((ctx, id: number | null): {id: number} => {
        runs++;
        return {id: id ?? -1};
      });
      const last = mion.route((ctx, id: number | null): number => {
        runs++;
        return id ?? -1;
      });
      resetRouter();
      mion.initRoutes({source: failingSource, middle, last});
      registerMapper(`${MAPPER}chainFirst`, 'return (value) => value.id;');
      registerMapper(`${MAPPER}chainSecond`, 'return (value) => value.id;');
      registerBatches({
        chain: {
          routes: ['source', 'middle', 'last'],
          mappings: [
            {fromId: 'source', toId: 'middle', mapperKey: `${MAPPER}chainFirst`, paramIndex: 0},
            {fromId: 'middle', toId: 'last', mapperKey: `${MAPPER}chainSecond`, paramIndex: 0},
          ],
        },
      });

      const response = await dispatchBatch(getDefaultRequest({source: [], middle: [null], last: [null]}), 'id=chain');

      expect(response.hasErrors).toBe(false);
      expect(runs).toBe(0);
      expect(response.body.middle).toBeUndefined();
      expect(response.body.last).toBeUndefined();
      expect(thrownErrors(response).middle.type).toBe('batch-mapping-source-failed');
      expect(thrownErrors(response).last.type).toBe('batch-mapping-source-failed');
      expect(thrownErrors(response).last.publicMessage).toContain("'middle'");
    });

    it('a mapper that THROWS is the typed batch-mapper-failed fatal, without the registry id', async () => {
      registerMapper(`${MAPPER}throwing`, "return (value) => { throw new Error('boom ' + value.id); };");
      registerBatches({throwing: withMapping(`${MAPPER}throwing`)});

      const response = await dispatchBatch(getDefaultRequest({source: [], target: [null]}), 'id=throwing');

      expect(response.hasErrors).toBe(true);
      const thrown = Object.values(thrownErrors(response));
      expect(thrown).toHaveLength(1);
      expect(thrown[0].type).toBe('batch-mapper-failed');
      expect(thrown[0].publicMessage).toContain("'target'");
      expect(thrown[0].publicMessage).not.toContain(MAPPER);
      expect(thrown[0].publicMessage).not.toContain('boom');
      // the target never ran
      expect(response.body.target).toBeUndefined();
    });

    // ############# mapper gate (security) #############
    // The table names a registry key; the allow-list in core/src/runtypes/inputMappers.ts is the
    // only gate on what that key may resolve. core pins the gate itself; this pins it at the point
    // that matters, a real request driven through the router.
    it('rejects a mapper that exists in the registry but was never allow-listed', async () => {
      // present in the SHARED registry, but registered outside any mion lane: exactly the case the
      // gate exists for (a built-in, another library's entry, or one restored from a
      // methods-metadata payload).
      getRTUtils().addPureFn(`${MAPPER}sneaky`, {
        id: `${MAPPER}sneaky`,
        paramNames: [],
        code: '',
        pureFnDependencies: [],
        createPureFn: () => () => 999,
      } as never);
      expect(getRTUtils().hasPureFnByKey(`${MAPPER}sneaky`)).toBe(true);
      registerBatches({sneaky: withMapping(`${MAPPER}sneaky`)});

      // rejected while building the execution chain: the mapper is never resolved, never run
      await expect(dispatchBatch(getDefaultRequest({source: [], target: [null]}), 'id=sneaky')).rejects.toMatchObject({
        type: 'batch-mapper-not-allowed',
        publicMessage: `Input mapper '${MAPPER}sneaky' is not registered on the server.`,
      });
      expect(getBatch('sneaky')!.chains.size).toBe(0);
    });

    it('rejects a mapper that is not in the registry at all', async () => {
      registerBatches({missing: withMapping(`${MAPPER}doesNotExist`)});

      await expect(dispatchBatch(getDefaultRequest({source: [], target: [null]}), 'id=missing')).rejects.toMatchObject({
        type: 'batch-mapper-not-allowed',
        publicMessage: `Input mapper '${MAPPER}doesNotExist' is not registered on the server.`,
      });
    });

    // ############# paramIndex arity (security) #############
    // paramIndex is written straight into an array, `params[mapping.paramIndex] = value`. The
    // shape check at registration keeps it a non-negative integer; the UPPER bound needs the
    // target route's arity, so it lands while the chain is built. Either way, nothing runs.
    it('rejects a paramIndex past the target route arity', async () => {
      // structurally fine, semantically impossible: target takes 1 param, so 999 would write
      // 998 empty slots into the params array
      registerBatches({outOfRange: withMapping(`${MAPPER}doesNotExist`, 999)});

      await expect(dispatchBatch(getDefaultRequest({source: [], target: [null]}), 'id=outOfRange')).rejects.toMatchObject({
        type: 'batch-mapping-invalid-param-index',
        publicMessage: "Mapping paramIndex 999 is out of range for target route 'target', which takes 1 parameter(s).",
      });
    });

    it('two mappings with the same mapper into two params of one route are two steps', async () => {
      resetRouter();
      const pairMion = createMionRouter();
      pairMion.initRoutes({source, pair: pairMion.route((ctx, a: number, b: number): number[] => [a, b])});
      registerMapper(`${MAPPER}toPairId`, 'return (value) => value.id;');
      const mapping = (paramIndex: number) => ({fromId: 'source', toId: 'pair', mapperKey: `${MAPPER}toPairId`, paramIndex});
      registerBatches({both: {routes: ['source', 'pair'], mappings: [mapping(0), mapping(1)]}});

      const response = await dispatchBatch(getDefaultRequest({source: [], pair: [null, null]}), 'id=both');
      expect(response.hasErrors).toBe(false);
      expect(response.body.pair).toEqual([7, 7]);
    });

    it('rewrites a mapped value as the target type says, and not the answer it came from', async () => {
      type CleanEmail = Transform<Email, {trim: true; lowercase: true}>;
      const RAW = ' John@Example.COM ';
      resetRouter();
      mion.initRoutes({
        user: mion.route((ctx): {email: string; since: Date} => ({email: RAW, since: new Date(0)})),
        save: mion.route((ctx, user: {email: CleanEmail; since: Date}): string => `${user.email} ${user.since.getTime()}`, {
          parseFailFast: false,
        }),
      });
      registerMapper(`${MAPPER}same`, 'return (value) => value;');
      registerBatches({
        whole: {routes: ['user', 'save'], mappings: [{fromId: 'user', toId: 'save', mapperKey: `${MAPPER}same`, paramIndex: 0}]},
      });

      const response = await dispatchBatch(getDefaultRequest({user: [], save: [null]}), 'id=whole');
      expect(response.body.save).toBe('john@example.com 0');
      expect(response.body.user).toMatchObject({email: RAW});
    });

    // parse tries each member; a live value is told apart as written, so it must be refused here
    it('refuses a mapped value that fits one of two rewritten objects only once rewritten', async () => {
      type CleanEmail = Transform<Email, {trim: true; lowercase: true}>;
      const seen: unknown[] = [];
      resetRouter();
      mion.initRoutes({
        contact: mion.route((ctx, padded: boolean): {backup: string} => ({backup: padded ? ' A@B.com ' : 'A@b.com'})),
        save: mion.route((ctx, contact: {email: CleanEmail} | {backup: CleanEmail}): void => void seen.push(contact)),
      });
      registerMapper(`${MAPPER}same`, 'return (value) => value;');
      registerBatches({
        whole: {
          routes: ['contact', 'save'],
          mappings: [{fromId: 'contact', toId: 'save', mapperKey: `${MAPPER}same`, paramIndex: 0}],
        },
      });

      const refused = await dispatchBatch(getDefaultRequest({contact: [true], save: [null]}), 'id=whole');
      expect(thrownErrors(refused).save.type).toBe('parse-error');
      expect(seen).toEqual([]);
      await dispatchBatch(getDefaultRequest({contact: [false], save: [null]}), 'id=whole');
      expect(seen).toEqual([{backup: 'a@b.com'}]);
    });

    it('rejects a paramIndex equal to the target route arity', async () => {
      registerBatches({atArity: withMapping(`${MAPPER}doesNotExist`, 1)});

      await expect(dispatchBatch(getDefaultRequest({source: [], target: [null]}), 'id=atArity')).rejects.toMatchObject({
        type: 'batch-mapping-invalid-param-index',
      });
    });

    it('a rest param takes a mapping at any position from its own on', async () => {
      resetRouter();
      const restMion = createMionRouter();
      restMion.initRoutes({
        source,
        restIds: restMion.route((ctx, ...ids: number[]): number[] => ids),
        firstAndRest: restMion.route((ctx, first: number, ...ids: number[]): number[] => [first, ...ids]),
        withNote: restMion.route((ctx, first: number, note?: number): string => `${first}:${note}`),
      });
      registerMapper(`${MAPPER}toRestId`, 'return (value) => value.id;');
      registerBatches({
        bareRest: {
          routes: ['source', 'restIds'],
          mappings: [{fromId: 'source', toId: 'restIds', mapperKey: `${MAPPER}toRestId`, paramIndex: 1}],
        },
        tupleRest: {
          routes: ['source', 'firstAndRest'],
          mappings: [{fromId: 'source', toId: 'firstAndRest', mapperKey: `${MAPPER}toRestId`, paramIndex: 2}],
        },
        firstRestItem: {
          routes: ['source', 'firstAndRest'],
          mappings: [{fromId: 'source', toId: 'firstAndRest', mapperKey: `${MAPPER}toRestId`, paramIndex: 1}],
        },
        fixedParam: {
          routes: ['source', 'firstAndRest'],
          mappings: [{fromId: 'source', toId: 'firstAndRest', mapperKey: `${MAPPER}toRestId`, paramIndex: 0}],
        },
        optionalParam: {
          routes: ['source', 'withNote'],
          mappings: [{fromId: 'source', toId: 'withNote', mapperKey: `${MAPPER}toRestId`, paramIndex: 1}],
        },
      });

      const bare = await dispatchBatch(getDefaultRequest({source: [], restIds: [1]}), 'id=bareRest');
      expect(bare.hasErrors).toBe(false);
      expect(bare.body.restIds).toEqual([1, 7]);
      // the rest arguments go flat, or with fixedTuples as one array in the last slot: the mapping lands inside it
      const rest = (first: unknown, items: unknown[]) => (fixedTuples ? [first, items] : [first, ...items]);
      const tuple = await dispatchBatch(getDefaultRequest({source: [], firstAndRest: rest(1, [2, null])}), 'id=tupleRest');
      expect(tuple.hasErrors).toBe(false);
      expect(tuple.body.firstAndRest).toEqual([1, 2, 7]);
      const firstItem = await dispatchBatch(getDefaultRequest({source: [], firstAndRest: rest(1, [null])}), 'id=firstRestItem');
      expect(firstItem.body.firstAndRest).toEqual([1, 7]);
      // a client placeholder may be missing from the rest: the mapping creates it
      const noSlot = await dispatchBatch(
        getDefaultRequest({source: [], firstAndRest: fixedTuples ? [1, 0] : [1]}),
        'id=firstRestItem'
      );
      expect(noSlot.body.firstAndRest).toEqual([1, 7]);
      const fixed = await dispatchBatch(getDefaultRequest({source: [], firstAndRest: rest(null, [3])}), 'id=fixedParam');
      expect(fixed.body.firstAndRest).toEqual([7, 3]);
      const optional = await dispatchBatch(getDefaultRequest({source: [], withNote: [1, null]}), 'id=optionalParam');
      expect(optional.body.withNote).toEqual('1:7');
    });

    // A mapping may name a route of the batch (registration checks that) which the server maps
    // away from the merged chain, e.g. a pathTransform that folds two routes into one: the
    // mapping source or target is then missing from the chain and the batch is refused.
    it('rejects a mapping whose source is not in the merged chain', async () => {
      resetRouter();
      createMionRouter({pathTransform: (req, path) => (path === '/source' ? '/target' : path)}).initRoutes(mapperRoutes);
      registerBatches({folded: withMapping(`${MAPPER}doesNotExist`)});

      await expect(dispatchBatch(getDefaultRequest({source: [], target: [null]}), 'id=folded')).rejects.toMatchObject({
        type: 'batch-mapping-invalid-source',
      });
    });

    it('rejects a mapping whose target is not in the merged chain', async () => {
      resetRouter();
      createMionRouter({pathTransform: (req, path) => (path === '/target' ? '/source' : path)}).initRoutes(mapperRoutes);
      registerBatches({folded: withMapping(`${MAPPER}doesNotExist`)});

      await expect(dispatchBatch(getDefaultRequest({source: [], target: [null]}), 'id=folded')).rejects.toMatchObject({
        type: 'batch-mapping-invalid-target',
      });
    });

    it('a target named like an Object.prototype member with no slot in the body writes nothing onto the prototype', async () => {
      resetRouter();
      mion.initRoutes({valueOf: source, toString: target});
      registerMapper(`${MAPPER}protoTarget`, 'return (value) => value.id;');
      registerBatches({
        protoTarget: {
          routes: ['valueOf', 'toString'],
          mappings: [{fromId: 'valueOf', toId: 'toString', mapperKey: `${MAPPER}protoTarget`, paramIndex: 0}],
        },
      });

      const response = await dispatchBatch(getDefaultRequest({valueOf: []}), 'id=protoTarget');

      expect(Object.hasOwn(Object.prototype.toString, 0)).toBe(false);
      expect(response.body.valueOf).toEqual({id: 7});
      // the target had no slot, so it failed validation like any route called without its params
      expect(thrownErrors(response)['toString'].type).toBe('parse-error');
    });

    it('a source named like an Object.prototype member that stored nothing feeds undefined, never the prototype function', async () => {
      resetRouter();
      const voidSource = mion.route((ctx): void => undefined);
      const kindTarget = mion.route((ctx, kind: string | null): string => `${kind}`);
      mion.initRoutes({toString: voidSource, kindTarget});
      registerMapper(`${MAPPER}protoSource`, 'return (value) => typeof value;');
      registerBatches({
        protoSource: {
          routes: ['toString', 'kindTarget'],
          mappings: [{fromId: 'toString', toId: 'kindTarget', mapperKey: `${MAPPER}protoSource`, paramIndex: 0}],
        },
      });

      const response = await dispatchBatch(getDefaultRequest({toString: [], kindTarget: [null]}), 'id=protoSource');

      expect(response.hasErrors).toBe(false);
      expect(response.body.kindTarget).toBe('undefined');
    });

    it('inputFrom passes live Date, Map, and bigint values into mapped targets under both parseFailFast modes', async () => {
      for (const parseFailFast of [true, false]) {
        resetRouter();
        const router = createMionRouter({parseFailFast});
        const produce = router.route((ctx): {when: Date; counts: Map<string, number>; big: bigint} => ({
          when: new Date('2024-02-02T02:02:02.000Z'),
          counts: new Map([['hits', 3]]),
          big: 9007199254740993n,
        }));
        const consume = router.route(
          (ctx, when: Date, counts: Map<string, number>, big: bigint): string =>
            `${when.toISOString()}|${counts.get('hits')}|${big.toString()}`
        );
        const badSource = router.route((ctx): {bad: number} => ({bad: 42}));
        const expectDate = router.route((ctx, when: Date): string => when.toISOString());
        router.initRoutes({produce, consume, badSource, expectDate});

        registerMapper(`${MAPPER}liveWhen`, 'return (value) => value.when;');
        registerMapper(`${MAPPER}liveCounts`, 'return (value) => value.counts;');
        registerMapper(`${MAPPER}liveBig`, 'return (value) => value.big;');
        registerMapper(`${MAPPER}badDate`, 'return (value) => value.bad;');
        registerBatches({
          liveMapped: {
            routes: ['produce', 'consume'],
            mappings: [
              {fromId: 'produce', toId: 'consume', mapperKey: `${MAPPER}liveWhen`, paramIndex: 0},
              {fromId: 'produce', toId: 'consume', mapperKey: `${MAPPER}liveCounts`, paramIndex: 1},
              {fromId: 'produce', toId: 'consume', mapperKey: `${MAPPER}liveBig`, paramIndex: 2},
            ],
          },
          badMapped: {
            routes: ['badSource', 'expectDate'],
            mappings: [{fromId: 'badSource', toId: 'expectDate', mapperKey: `${MAPPER}badDate`, paramIndex: 0}],
          },
        });

        const okResponse = await dispatchBatch(getDefaultRequest({produce: [], consume: [null, null, null]}), 'id=liveMapped');
        expect(okResponse.hasErrors).toBe(false);
        expect(okResponse.body.consume).toBe('2024-02-02T02:02:02.000Z|3|9007199254740993');

        const badResponse = await dispatchBatch(getDefaultRequest({badSource: [], expectDate: [null]}), 'id=badMapped');
        const thrown = thrownErrors(badResponse).expectDate;
        expect(thrown?.type).toBe(parseFailFast ? 'parse-error' : 'validation-error');
        if (!parseFailFast) {
          expect((thrown?.errorData as {typeErrors?: unknown[]} | undefined)?.typeErrors?.length).toBeGreaterThan(0);
        }
      }
    });
  });
});
