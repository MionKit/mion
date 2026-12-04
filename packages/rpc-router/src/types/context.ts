/* ########
 * 2023 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import type {AnyObject, SerializerCode} from '@mionjs/core';
import type {MethodsExecutionChain} from './remoteMethods.ts';
import type {AnyRpcError, ThrownError} from '@mionjs/core';

// ####### Call Context #######

// start-call-context-type
/** The call Context object passed as first parameter to any middleware or route. No argument means no shared data. */
export interface CallContext<SharedData extends Record<string, any> = NoSharedData> {
  /** The route's URL path, like `/users/getUser` */
  readonly path: string;
  readonly request: MionRequest;
  readonly response: MionResponse;
  /** Shared by the chain's handlers, never sent back. */
  shared: SharedData;
  readonly executionChain: MethodsExecutionChain;
  /** The request limit this request was read against: the chain's number capped by the platform's */
  readonly maxBodySize: number;
  /** False on a not-found chain: the body is never read or parsed, `alwaysRun` middlewares still run */
  readonly readsBody: boolean;
  /** Query string from URL, used by the batch endpoint (`id=<batchId>`) and by query routes */
  readonly urlQuery?: string;
  /** Id of the batch a batch request is running */
  readonly batchId?: string;
  /** Route ids a batch request is running, in call order. Exposed for consumers (logging, metrics). */
  readonly batchRouteIds?: string[];
}

/** `ctx.shared` without a `sharedDataFactory`: reading any key is a type error */
export type NoSharedData = object;

/** A context with any shared data, for code that accepts every handler's context */
export type AnyCallContext = CallContext<any>;

// ####### REQUEST & RESPONSE #######

/** Request body as the adapter hands it over: a JSON string, or an object a host already parsed */
export type RawRequestBody = string | AnyObject;

/** Every standard HTTP method plus QUERY; an adapter hands any other method over as `OTHER` */
export type HttpMethod =
  | 'GET'
  | 'HEAD'
  | 'POST'
  | 'PUT'
  | 'DELETE'
  | 'CONNECT'
  | 'OPTIONS'
  | 'TRACE'
  | 'PATCH'
  | 'QUERY'
  | 'OTHER';

/** Router's own request object, do not confuse with the underlying raw request */
export interface MionRequest {
  readonly method: HttpMethod;
  readonly headers: Readonly<Omit<MionHeaders, 'append' | 'set' | 'delete'>>;
  readonly rawBody: RawRequestBody;
  readonly bodyType: SerializerCode;
  /** The parsed request body */
  readonly body: Readonly<AnyObject>;
  /** Errors outside the route's return type (validation, serialization, thrown), sent in `@thrownErrors` */
  readonly thrownErrors?: Readonly<Record<string, ThrownError>>;
}

/** Router's own response object, do not confuse with the underlying raw response */
export interface MionResponse {
  readonly statusCode: number;
  /** Set by the body serializer; the adapter writes it after every header, so no handler overrides it */
  readonly contentType: string;
  readonly headers: Readonly<MionHeaders>;
  /** The router response data, never to be modified by hand */
  readonly body: Readonly<ResponseBody>;
  /** true once something ended the execution chain: a thrown error or a returned FatalError */
  readonly hasErrors: boolean;
  /** true once the chain stopped: an error (`hasErrors`) or `endChain`. Later members run only if `alwaysRun`. */
  readonly stopped: boolean;
  /** The error that ended the chain (thrown or a returned FatalError), first one wins. An `alwaysRun` logger reads it here. */
  readonly fatalError?: AnyRpcError;
}
// end-call-context-type

/** The headers every response starts with, lowercased, from getResponseDefaults. */
export type ResponseDefaults = Readonly<Record<string, string>>;

/** Response headers an adapter pools: `unused` stays true from creation until the first write. */
export interface PooledHeaders extends MionHeaders {
  readonly unused: boolean;
  /** The defaults it was filled with: the pool drops it once the router started with others. */
  readonly defaults: ResponseDefaults;
}

/** Header names must be case insensitive.
 *  @see https://developer.mozilla.org/en-US/docs/Web/API/Headers */
export interface MionHeaders {
  append(name: string, value: string): void;
  delete(name: string): void;
  set(name: string, value: string): void;
  get(name: string): string | undefined | null;
  has(name: string): boolean;
  entries(): IterableIterator<[string, string]>;
  keys(): IterableIterator<string>;
  values(): IterableIterator<string>;
}

/** Creates `ctx.shared` on each request */
export type SharedDataFactory<SharedData extends Record<string, any>> = () => SharedData;

/** Response body, a record containing the result of each handler or an error. */
export interface ResponseBody extends Record<string, any> {
  '@thrownErrors'?: Record<string, ThrownError>;
}
