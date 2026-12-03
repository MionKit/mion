/* eslint-disable @typescript-eslint/no-unused-vars -- each route object exists only to read its type */
/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expectTypeOf, beforeEach} from 'vitest';
import type {HeadersSubset} from '@mionjs/core';
import {createMionRouter, resetRouter} from '../../src/router.ts';
import {markOnDemand} from '../../src/lib/handlers.ts';
import type {ChainApi} from '../../src/types/chainApi.ts';
import type {CallContext} from '../../src/types/context.ts';
import type {MiddlewareOptions, RawMiddlewareOptions} from '../../src/types/remoteMethods.ts';

describe('ChainApi: every member the build reads, by type', () => {
  beforeEach(() => resetRouter());

  it('maps each handler kind to its type number and keeps private and raw members', () => {
    const mion = createMionRouter();
    const routes = {
      priv: mion.middleware((ctx): void => {}),
      head: mion.headersMiddleware((ctx, h: HeadersSubset<'authorization'>): void => {}),
      raw: mion.rawMiddleware((ctx): void => {}),
      users: {get: mion.route((ctx, id: number): number => id)},
    };
    type Chain = ChainApi<typeof routes>;
    expectTypeOf<Chain['priv']['type']>().toEqualTypeOf<2>();
    expectTypeOf<Chain['head']['type']>().toEqualTypeOf<3>();
    expectTypeOf<Chain['raw']['type']>().toEqualTypeOf<4>();
    expectTypeOf<Chain['users']['get']['type']>().toEqualTypeOf<1>();
    expectTypeOf<NonNullable<Chain['users']['get']['types']>['params']>().toEqualTypeOf<[id: number]>();
    expectTypeOf<NonNullable<Chain['raw']['types']>['params']>().toEqualTypeOf<[]>();
  });

  it('reads alwaysRun as false when unset, the literal when written', () => {
    const mion = createMionRouter();
    const routes = {
      plain: mion.middleware((ctx): void => {}),
      always: mion.middleware((ctx): void => {}, {alwaysRun: true}),
      rawAlways: mion.rawMiddleware((ctx): void => {}, {alwaysRun: true}),
    };
    type Chain = ChainApi<typeof routes>;
    expectTypeOf<Chain['plain']['options']['alwaysRun']>().toEqualTypeOf<false>();
    expectTypeOf<Chain['always']['options']['alwaysRun']>().toEqualTypeOf<true>();
    expectTypeOf<Chain['rawAlways']['options']['alwaysRun']>().toEqualTypeOf<true>();
  });

  it('reads an optional alwaysRun (a computed options value) as widened, never as false', () => {
    const mion = createMionRouter();
    const computed: RawMiddlewareOptions = {alwaysRun: true};
    const typed: MiddlewareOptions = {alwaysRun: true};
    const base = mion.middleware((ctx): void => {});
    const routes = {
      raw: mion.rawMiddleware((ctx): void => {}, computed),
      rebuilt: {...base, options: typed},
    };
    type Chain = ChainApi<typeof routes>;
    expectTypeOf<Chain['raw']['options']['alwaysRun']>().toEqualTypeOf<boolean>();
    expectTypeOf<Chain['rebuilt']['options']['alwaysRun']>().toEqualTypeOf<boolean>();
  });

  it('reads a raw handler async from its type', () => {
    const mion = createMionRouter();
    const routes = {
      sync: mion.rawMiddleware((ctx): void => {}),
      lazy: mion.rawMiddleware(async (ctx): Promise<void> => {}),
    };
    type Chain = ChainApi<typeof routes>;
    expectTypeOf<NonNullable<Chain['sync']['types']>['isAsync']>().toEqualTypeOf<false>();
    expectTypeOf<NonNullable<Chain['lazy']['types']>['isAsync']>().toEqualTypeOf<true>();
  });

  it('keeps a union of handlers a union, so the build can refuse it', () => {
    const mion = createMionRouter();
    const sync = mion.middleware((ctx): string | void => {});
    const lazy = mion.middleware(async (ctx): Promise<number | void> => {});
    type Chain = ChainApi<{either: typeof sync | typeof lazy}>;
    expectTypeOf<NonNullable<Chain['either']['types']>['isAsync']>().toEqualTypeOf<boolean>();
  });

  it('onDemand is true only on a markOnDemand def', () => {
    const mion = createMionRouter();
    const plain = mion.middleware((ctx): void => {});
    const lazy = markOnDemand(mion.middleware((ctx): void => {}));
    type Chain = ChainApi<{plain: typeof plain; lazy: typeof lazy}>;
    expectTypeOf<Chain['plain']['onDemand']>().toEqualTypeOf<false>();
    expectTypeOf<Chain['lazy']['onDemand']>().toEqualTypeOf<true>();
  });

  it('rawMiddleware keeps literal options and still takes computed options and 1 to 4 parameters', () => {
    const mion = createMionRouter();
    const computed: {alwaysRun?: boolean} = {};
    const one = mion.rawMiddleware((ctx: CallContext): void => {}, {alwaysRun: false});
    const four = mion.rawMiddleware((ctx, request: unknown, response: unknown, opts: unknown): void => {}, computed);
    expectTypeOf(one.options).toEqualTypeOf<{readonly alwaysRun: false} | undefined>();
    expectTypeOf<Parameters<typeof four.handler>['length']>().toEqualTypeOf<4>();
  });

  it('initRoutes still types its public api with the chain parameter added', () => {
    const mion = createMionRouter();
    const api = mion.initRoutes({r: mion.route((ctx): number => 1)}, 'v2');
    expectTypeOf<(typeof api)['r']['type']>().toEqualTypeOf<1>();
    expectTypeOf<Parameters<typeof mion.initRoutes>['length']>().toEqualTypeOf<1 | 2 | 3>();
  });
});
