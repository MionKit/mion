/* ########
 * 2023 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {Handler, HeaderHandler, RawMiddlewareHandler} from './handlers.ts';
import {HandlerType, type RtMarkerPayload} from '@mionjs/core';
import {HeadersMiddlewareOptions, MiddlewareOptions, RawMiddlewareOptions, RouteOptions} from './remoteMethods.ts';
import type {RouterOptions} from './general.ts';

// #######  Routes Definitions #######
// Flat interfaces on purpose: a definition type is instantiated on every route declaration, and a
// `Pick` plus intersection costs measurably more in the type-instantiation budget.
// `RO` is the options literal the author wrote, `O` the router options the helper was created with. `RO` is
// only `object`: a literal of nothing but added keys (`{cors: false}`) shares no key with mion's own options.
// `O` is type-only, so `PublicApi` can resolve the effective options (route, router, default) the
// same way the router does and a client build reads them off the API type.

/** The router options a definition was declared under, the widest shape by default. */
export type DeclaredRouterOptions = Partial<RouterOptions>;

export interface RouteDef<
  H extends Handler = any,
  RO extends object = RouteOptions,
  O extends DeclaredRouterOptions = DeclaredRouterOptions,
> {
  type: typeof HandlerType.route;
  handler: H;
  options?: RO;
  /** build-time injected mion payload (filled by the route()/query()/mutation() factories) */
  rtFns?: RtMarkerPayload;
  /** type-only: the router options this route was declared under, never set at runtime */
  readonly routerOptions?: O;
}

/** Middleware definition: a step that runs in the ExecutionChain around the route. */
export interface MiddlewareDef<
  H extends Handler = any,
  RO extends object = MiddlewareOptions,
  O extends DeclaredRouterOptions = DeclaredRouterOptions,
> {
  type: typeof HandlerType.middleware;
  handler: H;
  options?: RO;
  /** build-time injected mion payload (filled by the middleware() factory) */
  rtFns?: RtMarkerPayload;
  /** type-only: the router options this middleware was declared under, never set at runtime */
  readonly routerOptions?: O;
}

/** Headers Middleware definition, used to handle header params */
export interface HeadersMiddlewareDef<
  H extends HeaderHandler = any,
  RO extends object = HeadersMiddlewareOptions,
  O extends DeclaredRouterOptions = DeclaredRouterOptions,
> {
  type: typeof HandlerType.headersMiddleware;
  handler: H;
  options?: RO;
  /** build-time injected mion payload (filled by the headersMiddleware() factory) */
  rtFns?: RtMarkerPayload;
  /** type-only: the router options this middleware was declared under, never set at runtime */
  readonly routerOptions?: O;
}

/** Raw middleware: raw request/response access and call-context changes only, no extra parameters. */
export interface RawMiddlewareDef<H extends RawMiddlewareHandler = any, RO extends object = RawMiddlewareOptions> {
  type: typeof HandlerType.rawMiddleware;
  handler: H;
  options?: RO;
}

export type AnyHandlerDef = RouteDef | MiddlewareDef | HeadersMiddlewareDef | RawMiddlewareDef;

/** A definition of any options literal, the shape a router tree holds. */
export type AnyMiddlewareDef = MiddlewareDef<any, object>;
export type AnyHeadersMiddlewareDef = HeadersMiddlewareDef<any, object>;
export type AnyRawMiddlewareDef = RawMiddlewareDef<any, object>;
