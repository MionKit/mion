/* eslint-disable @typescript-eslint/no-unused-vars -- each handler exists only to read its type */
/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expectTypeOf, beforeEach} from 'vitest';
import {createMionRouter, resetRouter} from '../../src/router.ts';
import type {AnyCallContext, CallContext, NoSharedData} from '../../src/types/context.ts';
import type {RouterOptions} from '../../src/types/general.ts';

interface Shared {
  user: {name: string};
}

describe('CallContext: no argument means no shared data', () => {
  beforeEach(() => resetRouter());

  it('types a bare context with no shared data, so reading a key is an error', () => {
    expectTypeOf<CallContext['shared']>().toEqualTypeOf<NoSharedData>();
    // @ts-expect-error a bare context has no shared data
    const read = (ctx: CallContext) => ctx.shared.anything;
    const write = (ctx: CallContext) => {
      // @ts-expect-error a bare context has no shared data
      ctx.shared.anything = 1;
    };
  });

  it('checks a typed context', () => {
    expectTypeOf<CallContext<Shared>['shared']>().toEqualTypeOf<Shared>();
    const read = (ctx: CallContext<Shared>): string => ctx.shared.user.name;
    // @ts-expect-error not a key of Shared
    const wrong = (ctx: CallContext<Shared>) => ctx.shared.missing;
  });

  it('accepts every context form in AnyCallContext, and a bare-context handler in a router without a factory', () => {
    expectTypeOf<CallContext>().toExtend<AnyCallContext>();
    expectTypeOf<CallContext<Shared>>().toExtend<AnyCallContext>();
    const plain = createMionRouter();
    plain.route((ctx: CallContext): number => 1);
    plain.route((ctx): boolean => expectTypeOf(ctx).toExtend<AnyCallContext>());
    resetRouter();
    const withFactory = createMionRouter({sharedDataFactory: (): Shared => ({user: {name: ''}})});
    withFactory.route((ctx): boolean => expectTypeOf(ctx).toExtend<AnyCallContext>());
    withFactory.route((ctx: CallContext<Shared>): string => ctx.shared.user.name);
    // a raw middleware's options carry the router's shared data
    withFactory.rawMiddleware((ctx, req: unknown, res: unknown, opts: RouterOptions<unknown, Shared>): void => {});
  });

  it('defaults RouterOptions to no shared data', () => {
    expectTypeOf<ReturnType<NonNullable<RouterOptions['sharedDataFactory']>>>().toEqualTypeOf<NoSharedData>();
    expectTypeOf<ReturnType<NonNullable<RouterOptions<unknown, Shared>['sharedDataFactory']>>>().toEqualTypeOf<Shared>();
  });
});
