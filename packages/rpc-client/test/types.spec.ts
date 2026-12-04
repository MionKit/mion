/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expect, expectTypeOf} from 'vitest';
import {initClient} from '../src/client.ts';
import {batch} from '../src/batch.ts';
import type {
  ApiOf,
  CallContext,
  ClientMiddleware,
  ClientMiddlewareOf,
  MiddlewareContext,
  InitClientOptions,
  RouteSubRequest,
} from '../src/types.ts';
import type {MionSubRequest} from '../src/subRequest.ts';
import type {TestServerApi, csrf} from '@mionjs/test-server';
import type {InjectApiMetadata, InjectBuildVersion} from '@mionjs/run-types';
import type {RouteSyncError, SyncRoutesHandler} from '@mionjs/core/middlewares';
import {HeadersSubset} from '@mionjs/core';
import type {
  AnyRpcError,
  RpcError,
  ValidationError,
  ThrownError,
  ThrownErrors,
  UserThrownError,
  RunTypeError,
  BatchMapping,
} from '@mionjs/core';
import {isMionThrownError} from '@mionjs/core';

// The route id rides the subrequest TYPE (the key path joined with `/`) next to the API, so it
// survives destructuring and aliasing, and a build reads which route of which API a dispatch point
// calls. The proxy still mints the runtime id from the pointer: both must agree.

const {routes, middlewares} = initClient<TestServerApi>({baseURL: 'http://localhost:0'});

describe('the API type a client is built from', () => {
  it('carries the option keys a createMionRouter added, as the literal the route wrote', () => {
    expectTypeOf<TestServerApi['corsOff']['options']['cors']>().toEqualTypeOf<false>();
    expectTypeOf<TestServerApi['sayHello']['options']>().not.toHaveProperty('cors');
  });
});

describe('subrequest types carry the route id and the API', () => {
  it('defaults a MionSubRequest to an unknown value and any rpc error, never any', () => {
    expectTypeOf<MionSubRequest['resolvedValue']>().toEqualTypeOf<unknown>();
    expectTypeOf<NonNullable<MionSubRequest['error']>>().toEqualTypeOf<AnyRpcError>();
    type Typed = MionSubRequest<number, RpcError<'not-found'>>;
    expectTypeOf<NonNullable<Typed['resolvedValue']>>().toEqualTypeOf<number>();
    expectTypeOf<NonNullable<Typed['error']>>().toEqualTypeOf<RpcError<'not-found'>>();
  });

  it('names a top-level route and a nested route by their key path', () => {
    const hello = routes.sayHello({name: 'a', surname: 'b'});
    expectTypeOf(hello).toEqualTypeOf<RouteSubRequest<TestServerApi['sayHello']['handler'], 'sayHello', TestServerApi>>();
    expectTypeOf(hello.id).toEqualTypeOf<'sayHello'>();
    expect(hello.id).toBe('sayHello');

    const sum = routes.utils.sumTwo(1);
    expectTypeOf(sum.id).toEqualTypeOf<'utils/sumTwo'>();
    expect(sum.id).toBe('utils/sumTwo');
  });

  it('types a middleware onRequest callback with the handler params', () => {
    expectTypeOf(middlewares.auth).toEqualTypeOf<ClientMiddleware<TestServerApi['auth']['handler']>>();
    middlewares.auth.onRequest((auth, context) => {
      expectTypeOf(auth).parameters.toEqualTypeOf<Parameters<TestServerApi['auth']['handler']>>();
      expectTypeOf(context).toEqualTypeOf<CallContext>();
      auth(new HeadersSubset({Authorization: 'x'}));
    });
    middlewares.auth.offRequest();
    // never run: the type check is the point
    // @ts-expect-error a middleware is hooks only, it can not be called
    const callMiddleware = () => middlewares.auth(new HeadersSubset({Authorization: 'x'}));
    expect(typeof callMiddleware).toBe('function');
  });

  it('keeps the id through destructuring and aliasing', () => {
    const {utils} = routes;
    const {sumTwo} = utils;
    const aliased = sumTwo;
    expectTypeOf(aliased(1).id).toEqualTypeOf<'utils/sumTwo'>();
    const stored = routes.sayHello({name: 'a', surname: 'b'});
    const again = stored;
    expectTypeOf(again.id).toEqualTypeOf<'sayHello'>();
  });

  it('gives every dispatch point a marker typed with the API and the id', () => {
    const hello = routes.sayHello({name: 'a', surname: 'b'});
    expectTypeOf<typeof hello.call>().parameter(1).toEqualTypeOf<InjectApiMetadata<TestServerApi, 'sayHello'> | undefined>();
    expectTypeOf<typeof hello.typeErrors>()
      .parameter(0)
      .toEqualTypeOf<InjectApiMetadata<TestServerApi, 'sayHello'> | undefined>();
    // a batch names every route it runs, as a union of ids
    const built = batch([hello, routes.utils.sumTwo(1)]);
    expect(typeof built.call).toBe('function');
    expectTypeOf<typeof built.call>()
      .parameter(1)
      .toEqualTypeOf<InjectApiMetadata<TestServerApi, 'sayHello' | 'utils/sumTwo'> | undefined>();
    expectTypeOf<ApiOf<[typeof hello]>>().toEqualTypeOf<TestServerApi>();
    // The lane is a module the build writes; the version slot is the build's too
    expectTypeOf(initClient<TestServerApi>).parameters.toEqualTypeOf<
      [InitClientOptions, (InjectBuildVersion<TestServerApi> | undefined)?]
    >();
  });

  it('a helper that erases the route name widens the id to string', () => {
    const run = <PH extends (...args: any[]) => Promise<any>>(sub: RouteSubRequest<PH>) => sub;
    expectTypeOf(run(routes.sayHello({name: 'a', surname: 'b'})).id).toEqualTypeOf<string>();
  });

  it('existing wide uses still compile', () => {
    const anyRoute: RouteSubRequest<any> = routes.sayHello({name: 'a', surname: 'b'});
    const anyMiddleware: ClientMiddleware<any> = middlewares.auth;
    expectTypeOf(anyRoute.id).toEqualTypeOf<string>();
    expectTypeOf(anyMiddleware.onRequest).toBeFunction();
  });
});

describe('isolated reusable middleware types', () => {
  it('ClientMiddlewareOf types a middleware from its server handler, wherever it is placed', () => {
    expectTypeOf(middlewares.notes.csrf).toEqualTypeOf<ClientMiddlewareOf<typeof csrf>>();
    expectTypeOf(middlewares.notes.admin.csrf).toEqualTypeOf<ClientMiddlewareOf<typeof csrf>>();
  });

  it('checks the params the onRequest call sends', () => {
    const installer = (middleware: ClientMiddlewareOf<typeof csrf>) => {
      middleware.onRequest((call) => call('token'));
      // @ts-expect-error the csrf token is a string
      middleware.onRequest((call) => call(1));
      // @ts-expect-error the csrf token is required
      middleware.onRequest((call) => call());
    };
    expect(installer).toBeTypeOf('function');
  });

  it('gives onError and onResponse hooks the call with retry()', () => {
    const installer = (middleware: ClientMiddlewareOf<typeof csrf>) =>
      middleware.onError('csrf-expired', (error, context) => {
        expectTypeOf(error.type).toEqualTypeOf<'csrf-expired'>();
        expectTypeOf(context).toEqualTypeOf<MiddlewareContext>();
        expectTypeOf(context.retry).returns.toEqualTypeOf<boolean>();
      });
    expect(installer).toBeTypeOf('function');
    const onSession = (_session: unknown, context: MiddlewareContext) => expectTypeOf(context).toMatchTypeOf<CallContext>();
    middlewares.session.onResponse(onSession);
    middlewares.session.offResponse(onSession);
  });

  it('gives onError the whole error when it is declared with several types', () => {
    const installer = (middleware: ClientMiddlewareOf<SyncRoutesHandler>) => {
      middleware.onError('route-sync-required', (error) => expectTypeOf(error).toEqualTypeOf<RouteSyncError>());
      // @ts-expect-error not a type the middleware declares
      middleware.onError('csrf-expired', () => undefined);
    };
    expect(installer).toBeTypeOf('function');
  });
});

describe('the response slot is typed from the middlewares of the API', () => {
  // never run: the type check is the point
  const typeOnly = async () => {
    const [, , response] = await routes.paramless.list(1).call();
    expectTypeOf(response.paramless?.pageInfo).toEqualTypeOf<
      {page: number; total: number} | RpcError<'page-out-of-range'> | ValidationError | undefined
    >();
    expectTypeOf(response.session).toEqualTypeOf<
      | {userId: string; role: 'admin' | 'user'; expiresAt: number}
      | RpcError<'session-expired'>
      | null
      | ValidationError
      | undefined
    >();
    expectTypeOf(response['@thrownErrors']).toEqualTypeOf<ThrownErrors | undefined>();
    // routes are slot 0, so the type names middlewares only
    // @ts-expect-error a route is not part of the response type
    void response.sayHello;
    // @ts-expect-error a group holding only routes is left out
    void response.flow;

    const [[, , batchResponse]] = await batch([routes.sayHello({name: 'a', surname: 'b'})]).call();
    expectTypeOf(batchResponse).toEqualTypeOf(response);
  };
  it('compiles', () => expect(typeOnly).toBeTypeOf('function'));
});

describe('every batch entry is typed as the single call() result of its own route', () => {
  // never run: the type check is the point
  const typeOnly = async () => {
    const hello = routes.sayHello({name: 'a', surname: 'b'});
    const sum = routes.utils.sumTwo(1);
    const fails = routes.alwaysFails({name: 'a', surname: 'b'});
    const entries = await batch([hello, sum, fails]).call();
    expectTypeOf(entries).toEqualTypeOf<
      [Awaited<ReturnType<typeof hello.call>>, Awaited<ReturnType<typeof sum.call>>, Awaited<ReturnType<typeof fails.call>>]
    >();
    const [[greeting], [total], [, failError]] = entries;
    expectTypeOf(greeting).toEqualTypeOf<string | undefined>();
    expectTypeOf(total).toEqualTypeOf<number | undefined>();
    expectTypeOf(failError?.type).toEqualTypeOf<'unknown-error' | 'validation-error' | undefined>();
  };
  it('compiles', () => expect(typeOnly).toBeTypeOf('function'));
});

describe('@thrownErrors', () => {
  // a user may throw an error named like mion's, so the switch keeps the catch-all and only the guard narrows
  it("narrows mion's own errors and reaches a user's thrown error through the catch-all", () => {
    const narrow = (error: ThrownError) => {
      if (isMionThrownError(error, 'validation-error')) {
        expectTypeOf(error.type).toEqualTypeOf<'validation-error'>();
        expectTypeOf(error.errorData).toEqualTypeOf<Readonly<{typeErrors: RunTypeError[]}> | undefined>();
      }
      if (isMionThrownError(error, 'batch-mapper-not-allowed')) {
        expectTypeOf(error.errorData?.mapping).toEqualTypeOf<BatchMapping | undefined>();
      }
      if (isMionThrownError(error, 'route-not-found')) expectTypeOf(error.errorData).toEqualTypeOf<undefined>();
      switch (error.type) {
        case 'serialization-error':
          // the catch-all member survives the switch: its data stays untyped
          expectTypeOf(error.errorData).toEqualTypeOf<unknown>();
          break;
        default:
          expectTypeOf(error).toExtend<UserThrownError>();
          expectTypeOf(error.errorData).toEqualTypeOf<unknown>();
      }
      // @ts-expect-error a user error type is not one of mion's
      isMionThrownError(error, 'my-own-error');
    };
    const userThrown: ThrownError = {} as RpcError<'my-own-error', {orderId: number}>;
    expect(typeof narrow).toBe('function');
    expect(userThrown).toBeDefined();
  });
});
