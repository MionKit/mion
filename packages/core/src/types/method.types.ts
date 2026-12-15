/* ###############
 * 2025 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ############### */

// ########################################## METHODS METADATA ##########################################

import type {RunType} from '@mionjs/run-types';
import {FnsDataCache, PureFnsDataCache, JitCompiledFunctions, ResolvedParser} from './general.types.ts';

/** Shared between client and server, with no dependency on the handler itself. */
export interface MethodMetadata {
  /** Method type identifier */
  type: number;
  /** Unique identifier for the method (usually the full route path) */
  id: string;
  /** whether method is async or might return a promise; an unknown return type counts as async */
  isAsync: boolean;
  /** true if method returns data (not void or undefined) */
  hasReturnData: boolean;
  /** Number of public method parameters (arity), derived from the params tuple runtype */
  paramsCount?: number;
  /** Parameter names from the params tuple's member labels, '' for an unlabelled member. Sourced from
   *  reflection, never from parsing handler.toString(), so they survive minification. Rides the client
   *  methods-metadata payload so a client can name the parameter that failed. */
  paramNames?: string[];
  /** the last param is a rest param: it takes any number of values from its position on */
  paramsRest?: boolean;
  /** Tuple params only: the JSON params array's fixed length, the rest params counting as one slot */
  paramsWireLength?: number;
  /** Per optional param slot, the value a missing one is written as in JSON */
  paramsAbsent?: ParamsAbsentMarkers;
  /** JIT hash of the method parameters */
  paramsJitHash: string;
  /**  JIT  hash of the method return value */
  returnJitHash: string;
  /** Headers the method uses, read by HeadersMiddleware */
  headersParam?: HeadersMetaData;
  /** Headers the method returns, used by HeadersMiddleware and by any middleware that returns headers */
  headersReturn?: HeadersMetaData;
  /** Type id of the handler's `[params, return]` pair; a synced call sends the route's */
  syncId?: string;
  /** Array of middleware IDs associated with this method, only available for route methods */
  middlewareIds?: string[];
  /** router pointer ie ['users', 'getUser' ]  */
  pointer: string[];
  /** router nest level */
  nestLevel: number;
}

export interface RemoteMethodOpts {
  alwaysRun?: boolean;
  description?: string;
  /** Resolved per direction (route, router, then built-in default); rides the metadata so the client picks the matching functions. */
  parser?: ResolvedParser;
  /** Whether this route mutates data. Only set for route handlers, undefined for middlewares. */
  isMutation?: boolean | undefined;
  /** Resolved (route ?? router) and sent in the metadata, so a client with its own sanitizeParams on applies it too.
   *  Rewrites params only, never headers or returns, after decode and BEFORE validation. */
  sanitizeParams?: boolean;
  /** Largest request body this route accepts, in bytes. On a route the RESOLVED limit of the whole chain
   *  (route option, else every member's params types summed times the router's `maxBodySizeFactor`, else the
   *  adapter's `maxBodySize`): where adapters stop the read and the router checks before parsing. On a middleware
   *  whose params type has no maximum, its own declared contribution to that sum. Rides the methods metadata so
   *  a client can refuse an oversize call before sending it. */
  maxBodySize?: number;
}

export interface RouteOnlyOptions extends RemoteMethodOpts {
  alwaysRun: false;
  parser: ResolvedParser;
}
/** The index signature makes the metadata codec keep the keys a `createMionRouter` `handler` part added. */
export interface MethodOptionsMetadata extends RemoteMethodOpts {
  [addedKey: string]: unknown;
}
export interface MethodWithOptions extends MethodMetadata {
  options: MethodOptionsMetadata;
}

export type MethodsCache = Record<string, MethodWithOptions>;

export interface HeadersMetaData {
  headerNames: string[];
  jitHash: string;
}

export interface SerializableMethodsData {
  methods: MethodsCache;
  deps: FnsDataCache;
  purFnDeps: PureFnsDataCache;
  /** Ids of the batches the server has registered, listed when all methods are requested */
  batches?: string[];
}

export interface HeadersMethodWithJitFns extends HeadersMetaData {
  jitFns: Pick<JitCompiledFunctions, 'isType' | 'typeErrors'>;
}

export interface MethodWithJitFns extends MethodMetadata {
  paramsJitFns: JitCompiledFunctions;
  returnJitFns: JitCompiledFunctions;
  /** Largest compact-JSON size of a valid params tuple, from the build (`jsonMaxBytes` on the
   *  params reflection root); undefined when any param type has no maximum. */
  paramsJsonMaxBytes?: number;
  /** A params value sent without the encoder can read as the wrong union member (`encoderOnly` on the params
   *  reflection root), so a call that came without the rows is refused. */
  paramsEncoderOnly?: boolean;
  headersParam?: HeadersMethodWithJitFns;
  headersReturn?: HeadersMethodWithJitFns;
}

export type MethodWithOptsAndJitFns = MethodWithOptions & MethodWithJitFns;

/** The value a missing optional tuple slot is written as in JSON. */
export type AbsentMarker = Exclude<RunType['absent'], undefined>;

/** Keyed by slot index: an object, since an array's holes would turn into `null` in JSON. */
export type ParamsAbsentMarkers = {[slot: number]: AbsentMarker};
