/* ########
 * 2023 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import type {Prettify, RpcError, MethodMetadata, RemoteMethodOpts} from '@mionjs/core';
import type {ResolvedMiddlewareOptions, ResolvedRouteOptions} from './resolvedOptions.ts';
import type {ParamsStrategy, ReturnStrategy, WireFormat} from './parser.ts';
import type {Routes} from './general.ts';
import type {
  Handler,
  HeaderHandler,
  HandlerIsAsync,
  HandlerParams,
  HandlerReturn,
  HeaderHandlerHeaders,
  HeaderHandlerParams,
} from './handlers.ts';
import type {AnyHeadersMiddlewareDef, AnyMiddlewareDef, AnyRawMiddlewareDef} from './definitions.ts';
import {HandlerType} from '@mionjs/core'; // do not import type only

// ####### Raw Middlewares #######

/** A raw middleware cannot declare a return type, so an error it returns is undeclared: it ends the
 *  request and reaches the client untyped, exactly like a thrown one. */
export type MayReturnError = void | RpcError<string> | Promise<RpcError<string> | void>;

export type MiddlewaresCollection = {
  [key: string]: AnyMiddlewareDef | AnyHeadersMiddlewareDef | AnyRawMiddlewareDef;
};

// ####### Private Middlewares #######

export interface PrivateMiddlewareDef extends AnyMiddlewareDef {
  handler: (ctx?: any) => void | never | undefined;
}

export type PrivateDef = PrivateMiddlewareDef | AnyRawMiddlewareDef;

/** Mirrors `isPublicExecutable`: any param after the context, optional or rest, or any return value (an error too)
 *  makes it public. Awaited, so an async handler resolving to nothing stays private. */
// prettier-ignore
type IsPrivateDef<Definition> =
    Definition extends AnyRawMiddlewareDef ? true
    : Definition extends {type: typeof HandlerType.middleware; handler: infer H extends Handler}
    ? HandlerParams<H> extends [] ? ([HandlerReturn<H>] extends [void | undefined] ? true : false) : false
    : false;

// ####### Remote Methods Metadata #######

/** Public routes & middleware; private and raw middleware are dropped.
 *  Each public method carries its EFFECTIVE options (route, then router, then default), the values
 *  `initRoutes` returns at runtime and a client build reads off this type. */
// prettier-ignore
export type PublicApi<Type extends Routes> = Prettify<{
    [Property in keyof Type as IsPrivateDef<Type[Property]> extends false ? Property : never]
    : Type[Property] extends {type: typeof HandlerType.route; handler: infer H extends Handler; options?: infer RO; routerOptions?: infer O}
    ? PublicRoute<PublicHandler<H>, ResolvedRouteOptions<RO, O>, HandlerMethodTypes<H, RO, O>>
    : Type[Property] extends {type: typeof HandlerType.headersMiddleware; handler: infer H extends HeaderHandler; options?: infer RO; routerOptions?: infer O}
    ? PublicHeadersMiddleware<PublicHandler<H>, ResolvedMiddlewareOptions<RO, O>, HeadersHandlerMethodTypes<H, RO, O>>
    : Type[Property] extends {type: typeof HandlerType.middleware; handler: infer H extends Handler; options?: infer RO; routerOptions?: infer O}
    ? PublicMiddleware<PublicHandler<H>, ResolvedMiddlewareOptions<RO, O>, HandlerMethodTypes<H, RO, O>>
        : Type[Property] extends Routes // Routes & PureRoutes (recursion)
        ? PublicApi<Type[Property]>
        : never;
}>;

declare const apiBuildVersion: unique symbol;

/** Puts the server build version in a published `.d.ts` for a client build to compare; `string` when none was set. */
export type ApiBuildVersion<Version extends string> = {readonly [apiBuildVersion]?: Version};

/** Same as PublicApi but with no type mapping, for when strong types are not required. */
export type RemoteApi = {
  [key: string]:
    | PublicRoute<any, any, any>
    | PublicMiddleware<any, any, any>
    | PublicHeadersMiddleware<any, any, any>
    | RemoteApi;
};

/** The aliases the route helpers hand their markers, so a bundling client compiles the same functions and ids.
 *  Type-only: never set at runtime. */
export interface MethodTypes {
  /** the params tuple the server validates (a headers middleware's start after its HeadersSubset) */
  params: unknown;
  /** the awaited return type, declared errors included */
  return: unknown;
  /** a headers middleware's HeadersSubset parameter, `never` for every other method */
  headers: unknown;
  isAsync: boolean;
  /** the sync id's type: written like the syncId slot of MarkerSlots */
  sync: unknown;
}

/** An interface on purpose: its members resolve only when read, so an API type carrying it costs a client nothing. */
export interface HandlerMethodTypes<H extends Handler, RO = unknown, O = unknown> {
  params: HandlerParams<H>;
  return: HandlerReturn<H>;
  headers: never;
  isAsync: HandlerIsAsync<H>;
  sync: [HandlerParams<H>, HandlerReturn<H>, WireFormat<ParamsStrategy<RO, O>>, WireFormat<ReturnStrategy<RO, O>>];
}

/** The MethodTypes of a headers middleware handler: params after its HeadersSubset, which rides `headers`. */
export interface HeadersHandlerMethodTypes<H extends HeaderHandler, RO = unknown, O = unknown> {
  params: HeaderHandlerParams<H>;
  return: HandlerReturn<H>;
  headers: HeaderHandlerHeaders<H>;
  isAsync: HandlerIsAsync<H>;
  sync: [HeaderHandlerParams<H>, HandlerReturn<H>, WireFormat<ParamsStrategy<RO, O>>, WireFormat<ReturnStrategy<RO, O>>];
}

/** Public Route: the same handler without the context parameter */
export interface PublicRoute<H extends Handler = any, Opts = RemoteMethodOpts, Types = MethodTypes> extends MethodMetadata {
  type: typeof HandlerType.route;
  middlewareIds: string[];
  headerNames: undefined;
  handler: H;
  /** the effective options, as the router resolved them */
  options: Opts;
  /** type-only: the types the server compiled this route from, see MethodTypes */
  readonly types?: Types;
}

/** Public Middleware: the same handler without the context parameter */
export interface PublicMiddleware<H extends Handler = any, Opts = RemoteMethodOpts, Types = MethodTypes> extends MethodMetadata {
  type: typeof HandlerType.middleware;
  handler: H;
  /** the effective options, as the router resolved them */
  options: Opts;
  /** type-only: the types the server compiled this middleware from, see MethodTypes */
  readonly types?: Types;
}

/** Public HeadersMiddleware: the same handler without the context parameter */
export interface PublicHeadersMiddleware<
  H extends Handler = any,
  Opts = RemoteMethodOpts,
  Types = MethodTypes,
> extends MethodMetadata {
  type: typeof HandlerType.headersMiddleware;
  headerNames: string[];
  handler: H;
  /** the effective options, as the router resolved them */
  options: Opts;
  /** type-only: the types the server compiled this middleware from, see MethodTypes */
  readonly types?: Types;
}

/** Removes the context from handlers; `ctx: any`, since `CallContext` is not assignable to a `ctx.shared: never` one. */
// prettier-ignore
export type PublicHandler<H extends Handler> =
    H extends (ctx: any, ...rest: infer Req) => infer Resp
    ? (...rest: Req) => Promise<Awaited<Resp>>
    : never;
