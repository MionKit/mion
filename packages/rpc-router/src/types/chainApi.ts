/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// Type-only: what the build reads to write `chain.json`, every member of every chain. Nothing returns these types,
// so no client and no published API type sees a private or raw middleware; tsc resolves them only when asked.

import type {HandlerType} from '@mionjs/core';
import type {Routes} from './general.ts';
import type {Handler, HeaderHandler, HandlerIsAsync, RawMiddlewareHandler} from './handlers.ts';
import type {HandlerMethodTypes, HeadersHandlerMethodTypes} from './publicMethods.ts';
import type {
  ResolvedMiddlewareOptions,
  ResolvedRawMiddlewareOptions,
  ResolvedRouteOptions,
  AlwaysRunOf,
} from './resolvedOptions.ts';
import type {SharedOf} from './mionRouter.ts';

/** A raw middleware has no params and no return data: it is not part of the JSON types. */
export interface RawMethodTypes<H extends RawMiddlewareHandler> {
  params: [];
  return: ReturnType<H>;
  headers: never;
  isAsync: HandlerIsAsync<H>;
}

/** Type-only brand `markOnDemand` puts on a definition, never set at runtime. */
export interface OnDemandDef {
  readonly onDemand?: true;
}

/** A key test, not an assignability one: every object is assignable to `{onDemand?: true}`. */
type OnDemandOf<Definition> = 'onDemand' extends keyof Definition ? true : false;

/** A chain member, with the four field names a public method has, so one reader reads both. */
export interface ChainMember<Type, H, Opts, Types, OnDemand extends boolean> {
  type: Type;
  handler: H;
  options: Opts;
  readonly types?: Types;
  onDemand: OnDemand;
}

/** The middleware options view, with a widened `alwaysRun` kept as written so the build can report it. */
type ChainMiddlewareOptions<RO, O> = Omit<ResolvedMiddlewareOptions<RO, O>, 'alwaysRun'> & {alwaysRun: AlwaysRunOf<RO>};

/** Every member of a routes object, private and raw middlewares included, with the handler as declared. */
// prettier-ignore
export type ChainApi<Type extends Routes> = {[Property in keyof Type]: ChainEntry<Type[Property]>};

/** Distributes over a union, so a "one of several handlers" entry stays a union the build can refuse. */
type ChainEntry<Entry> = Entry extends {
  type: typeof HandlerType.route;
  handler: infer H extends Handler;
  options?: infer RO;
  routerOptions?: infer O;
}
  ? ChainMember<typeof HandlerType.route, H, ResolvedRouteOptions<RO, O>, HandlerMethodTypes<H, RO, O>, OnDemandOf<Entry>>
  : Entry extends {
        type: typeof HandlerType.headersMiddleware;
        handler: infer H extends HeaderHandler;
        options?: infer RO;
        routerOptions?: infer O;
      }
    ? ChainMember<
        typeof HandlerType.headersMiddleware,
        H,
        ChainMiddlewareOptions<RO, O>,
        HeadersHandlerMethodTypes<H, RO, O>,
        OnDemandOf<Entry>
      >
    : Entry extends {
          type: typeof HandlerType.middleware;
          handler: infer H extends Handler;
          options?: infer RO;
          routerOptions?: infer O;
        }
      ? ChainMember<
          typeof HandlerType.middleware,
          H,
          ChainMiddlewareOptions<RO, O>,
          HandlerMethodTypes<H, RO, O>,
          OnDemandOf<Entry>
        >
      : Entry extends {type: typeof HandlerType.rawMiddleware; handler: infer H extends RawMiddlewareHandler; options?: infer RO}
        ? ChainMember<typeof HandlerType.rawMiddleware, H, ResolvedRawMiddlewareOptions<RO>, RawMethodTypes<H>, OnDemandOf<Entry>>
        : Entry extends Routes
          ? ChainApi<Entry>
          : never;

/** The carrier the build reads: an optional parameter nobody passes. `shared` is the type of `ctx.shared`. */
export interface ChainTypes<R extends Routes, O, T> {
  readonly routes?: ChainApi<R>;
  readonly router?: O;
  readonly shared?: SharedOf<T>;
}
