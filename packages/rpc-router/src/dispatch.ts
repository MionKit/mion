/* ########
 * 2022 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import type {CallContext, HttpMethod, MionResponse, MionRequest, MionHeaders, RawRequestBody} from './types/context.ts';
import {type RouterOptions} from './types/general.ts';
import {HeadersMethod, RemoteMethod, RawMethod} from './types/remoteMethods.ts';
import type {MethodsExecutionChain} from './types/remoteMethods.ts';
import {getRouterOptions} from './router.ts';
import {
  Mutable,
  AnyObject,
  type MethodMetadata,
  type JSONValue,
  StatusCodes,
  HeadersSubset,
  SerializerCode,
  MION_ROUTES,
  trustedHeadersSubset,
} from '@mionjs/core';
import {RpcError, FatalError, HandlerType, ValidationError, isNativeError} from '@mionjs/core';
import {UNSAFE_PROPERTY_NAME_MESSAGE} from '@mionjs/run-types';
import {markResponseFailed, recordUndeclaredError} from './lib/dispatchError.ts';
import {createCallContext, createContextFromChain, getRequestBodyType} from './callContext.ts';
import type {AnyRpcError} from '@mionjs/core';

// Profiled and discarded: promisify(setImmediate) (worse or no gain), queueMicrotask instead of
// setImmediate (definitely worse), callbacks instead of promises (slower, less memory in some scenarios).

// ############# PUBLIC METHODS #############

/** The one-call form for a caller that already has the body (tests, a host that parsed it). */
export async function dispatchRoute<Req, Resp>(
  path: string,
  reqRawBody: RawRequestBody,
  reqHeaders: MionHeaders,
  respHeaders: MionHeaders,
  rawRequest: Req,
  rawResponse?: Resp,
  reqBodyType?: SerializerCode,
  urlQuery?: string,
  method: HttpMethod = 'POST'
): Promise<MionResponse> {
  const context = createCallContext(path, urlQuery, rawRequest, reqHeaders, respHeaders, reqRawBody, reqBodyType, method);
  return dispatchWithContext(context, rawRequest, rawResponse);
}

/** A streaming adapter builds the context before reading the body, to check `context.maxBodySize`, then passes it. */
export async function dispatchWithContext<Req, Resp>(
  context: CallContext,
  rawRequest: Req,
  rawResponse?: Resp,
  reqRawBody?: RawRequestBody,
  reqBodyType?: SerializerCode
): Promise<MionResponse> {
  if (reqRawBody !== undefined) {
    const request = context.request as Mutable<MionRequest>;
    request.rawBody = reqRawBody;
    request.bodyType = reqBodyType ?? getRequestBodyType(reqRawBody);
  }
  // No catch: the chain runners handle every exception themselves, so one that only re-rejects changes nothing.
  return dispatchMaybeSync(context, rawRequest, rawResponse);
}

/** `dispatchWithContext` for a context built with its body, minus the promise when no step needs one. */
export function dispatchMaybeSync<Req, Resp>(
  context: CallContext,
  rawRequest: Req,
  rawResponse?: Resp
): MionResponse | Promise<MionResponse> {
  const opts = getRouterOptions();
  if (opts.alwaysAwait) return runExecutionChain(context, rawRequest, rawResponse, opts, 0);
  return runSyncExecutionChain(context, rawRequest, rawResponse, opts);
}

/** Dispatches a request the platform adapter refused after its route resolved: a body past the limit.
 *  The error is recorded exactly as a thrown one is, so the chain runs only the members that declare
 *  `alwaysRun` (a rate limiter, an access log) and answers with the same envelope. The adapter stopped
 *  the read, so the context is built without a body.
 *  `path` and `urlQuery` travel with the chain rather than on it: mion's not-found chains and a merged
 *  batch chain each answer for many paths, so they carry none of their own, and a refusal does reach one
 *  of those (an adapter checks a declared content-length before asking whether the chain reads a body). */
export function dispatchPlatformError<Req, Resp>(
  chain: MethodsExecutionChain,
  path: string,
  urlQuery: string | undefined,
  method: HttpMethod,
  platformError: AnyRpcError,
  reqHeaders: MionHeaders,
  respHeaders: MionHeaders,
  rawRequest: Req,
  rawResponse?: Resp
): Promise<MionResponse> {
  const context = createContextFromChain(chain, path, urlQuery, method, reqHeaders, respHeaders);
  recordUndeclaredError(context, MION_ROUTES.platformError, platformError);
  return dispatchWithContext(context, rawRequest, rawResponse);
}

// ############# PRIVATE METHODS #############

async function runExecutionChain(
  context: CallContext,
  rawRequest: unknown,
  rawResponse: unknown,
  opts: RouterOptions,
  startIndex: number
): Promise<MionResponse> {
  const {request, executionChain} = context;
  const response = context.response;
  // `alwaysAwait: false` skips the await on sync steps: awaiting one only costs a promise frame
  const alwaysAwait = opts.alwaysAwait;
  const executionList = executionChain.methods;
  const executionCount = executionList.length;
  for (let i = startIndex; i < executionCount; i++) {
    const executable = executionList[i];
    if (response.stopped && !executable.alwaysRun) continue;

    try {
      // runRawMiddleware, runHeadersMiddleware & runRouteOrMiddleware must take the same params in the same order
      // methodCaller is resolved at registration, so the loop never picks one
      // `isAsync` comes from the type checker, so a plain function returning a promise still awaits
      let result;
      if (alwaysAwait || executable.isAsync) {
        result = await executable.methodCaller(context, executable, request, response, opts, rawRequest, rawResponse);
      } else {
        result = executable.methodCaller(context, executable, request, response, opts, rawRequest, rawResponse);
        if (isUncheckedPromise(executable, result)) result = await result;
      }
      applyResult(context, executable, result);
    } catch (err: any) {
      // All thrown errors are undeclared and fatal
      recordUndeclaredError(context, executable.id, err);
    }
  }
  return context.response;
}

/** `runExecutionChain` without awaits: from the first async step on it hands over, so both give the same result. */
function runSyncExecutionChain(
  context: CallContext,
  rawRequest: unknown,
  rawResponse: unknown,
  opts: RouterOptions
): MionResponse | Promise<MionResponse> {
  const {request, executionChain} = context;
  const response = context.response;
  const executionList = executionChain.methods;
  const executionCount = executionList.length;
  for (let i = 0; i < executionCount; i++) {
    const executable = executionList[i];
    if (response.stopped && !executable.alwaysRun) continue;
    if (executable.isAsync) return runExecutionChain(context, rawRequest, rawResponse, opts, i);

    try {
      const result = executable.methodCaller(context, executable, request, response, opts, rawRequest, rawResponse);
      if (isUncheckedPromise(executable, result)) {
        return Promise.resolve(result)
          .then((resolved) => applyResult(context, executable, resolved))
          .catch((err) => recordUndeclaredError(context, executable.id, err))
          .then(() => runExecutionChain(context, rawRequest, rawResponse, opts, i + 1));
      }
      applyResult(context, executable, result);
    } catch (err: any) {
      // All thrown errors are undeclared and fatal
      recordUndeclaredError(context, executable.id, err);
    }
  }
  return response;
}

/** Backstop for a wrong or missing declared type, else the promise is serialized as the answer. */
function isUncheckedPromise(executable: RemoteMethod, result: any): result is PromiseLike<unknown> {
  if (executable.asyncChecked === true) return false;
  executable.asyncChecked = true;
  if (result === null || typeof result !== 'object' || typeof result.then !== 'function') return false;
  (executable as Mutable<RemoteMethod>).isAsync = true;
  return true;
}

/** A throw here is the caller's to record, like the step's own. */
function applyResult(context: CallContext, executable: RemoteMethod, result: any): void {
  if (result === undefined) return;
  const response = context.response;
  // One brand read serves every branch below: it is an own property on every mion error, wire copies too
  // `null` is a valid answer and reading a property off it throws, so it is excluded first
  const isMionError = result !== null && result['mion@isΣrrθr'] === true;
  if (!executable.hasReturnData) {
    // a raw middleware declares no return, so a returned error is undeclared and halts like a thrown one
    if (isMionError || isNativeError(result)) recordUndeclaredError(context, executable.id, result);
    return;
  }
  if (isMionError) {
    // a returned FatalError is declared: it ends the chain but keeps its slot; a plain RpcError lets the chain run on
    if (result.isFatal === true) markResponseFailed(context, result, StatusCodes.APPLICATION_ERROR);
  }
  // A brandless Error is a bug with no typed slot; in the body it would be served as a SUCCESSFUL answer
  else if (isNativeError(result)) {
    recordUndeclaredError(context, executable.id, result);
    return; // like a thrown one: it belongs in @thrownErrors, never in the body
  }
  if (executable.headersReturn && result instanceof HeadersSubset) {
    // own keys only: a HeadersSubset built over a parsed body must not turn inherited keys into headers
    const headersMap = result.headers;
    for (const name of Object.keys(headersMap)) {
      const value = headersMap[name];
      if (value !== undefined && value !== null) {
        response.headers.set(name, value);
      }
    }
    return;
  }
  (response.body as Mutable<AnyObject>)[executable.id] = result;
}

// The three callers below are NOT async: awaiting the handler only to return its value adds a promise
// frame per chain member, and the loop's own await and try/catch cover the value and the promise alike.
function runRawMiddleware(
  context: CallContext,
  executable: RawMethod,
  req,
  resp,
  opts: RouterOptions,
  rawRequest: unknown,
  rawResponse: unknown
) {
  return executable.handler(context, rawRequest, rawResponse, opts);
}

function runHeadersMiddleware(context: CallContext, executable: HeadersMethod, request: MionRequest) {
  const headerNames = executable.headersParam.headerNames;
  const params = sanitizeParams(
    deserializeBodyParamsOrThrow(request, executable as RemoteMethod),
    request,
    executable as RemoteMethod
  );
  const headersMap: Record<string, string> = {};
  headerNames.forEach((name) => {
    const value = request.headers.get(name);
    if (value) headersMap[name] = value;
  });
  const headersSubset = trustedHeadersSubset(headersMap);
  validateHeaderParamsOrThrow(headersSubset, executable as HeadersMethod);
  validateParametersOrThrow(params, executable as HeadersMethod);

  return executable.handler(context, headersSubset, ...params);
}

function runRouteOrMiddleware(context: CallContext, executable: HeadersMethod, request: MionRequest) {
  const params = sanitizeParams(
    deserializeBodyParamsOrThrow(request, executable as RemoteMethod),
    request,
    executable as RemoteMethod
  );
  validateParametersOrThrow(params, executable as RemoteMethod);
  return executable.handler(context, ...params);
}

/** Applies the rewrites the params types declare under a format's `transform` key (trim / case /
 *  replace / stripSeparators) in place, after decode and BEFORE validation. Params only: headers and
 *  return values are never sanitized. A transform over wrong-shaped input can throw (`.trim()` on a
 *  number): the raw params fall through so validation reports the real error instead of a 500. */
function sanitizeParams(params: any[], request: MionRequest, executable: RemoteMethod): any[] {
  if (!executable.options.sanitizeParams) return params;
  const formatTransform = executable.paramsJitFns.formatTransform;
  if (!formatTransform || formatTransform.isNoop) return params;
  try {
    const sanitized = formatTransform.fn(params) as any[];
    (request.body as Mutable<MionRequest['body']>)[executable.id] = sanitized;
    return sanitized;
  } catch {
    return params;
  }
}

/** The caller for a method kind. Read ONCE, when the method is registered, so the dispatch loop
 *  reads a field instead of branching on the method type on every request. */
export function callerForType(type: RemoteMethod['type']): (...args: any[]) => any {
  if (type === HandlerType.rawMiddleware) return runRawMiddleware;
  if (type === HandlerType.headersMiddleware) return runHeadersMiddleware;
  return runRouteOrMiddleware;
}

/** The caller already stored on a registered method. */
export function getMethodCaller(executable: RemoteMethod) {
  return executable.methodCaller;
}

/** Shared, for the members whose id is absent from the body: a fresh empty array per member per request
 *  bought nothing. Frozen, so a handler that tried to mutate its params fails loudly instead of corrupting
 *  the next request; nothing can reach it anyway, an empty tuple is spread into the call. */
const EMPTY_PARAMS: any[] = [];
Object.freeze(EMPTY_PARAMS);

/** A body member's params list: its array, or the list an object keyed by position stands for, written back into
 *  the body. Undefined for anything else. */
export function bodyParamsList(
  body: MionRequest['body'],
  id: string,
  method: Pick<MethodMetadata, 'paramsCount' | 'paramsRest'>
): unknown[] | undefined {
  const sent = Object.hasOwn(body, id) ? body[id] : undefined;
  if (Array.isArray(sent)) return sent;
  if (typeof sent !== 'object' || sent === null) return undefined;
  const list = paramsFromObject(sent, method);
  if (list) (body as Mutable<MionRequest['body']>)[id] = list;
  return list;
}

/** A static build sends params as an object keyed by position, the rest param as one array: the params list it
 *  stands for, or undefined when the rest key is not an array. A key past the last param is ignored, as a static
 *  build's typed parse never reads it. */
export function paramsFromObject(
  params: object,
  method: Pick<MethodMetadata, 'paramsCount' | 'paramsRest'>
): unknown[] | undefined {
  const count = method.paramsCount ?? 0;
  const byKey = params as Record<string, unknown>;
  const list: unknown[] = [];
  for (let i = 0; i < count; i++) {
    const key = String(i);
    if (!Object.hasOwn(byKey, key)) continue;
    while (list.length < i) list.push(undefined);
    const value = byKey[key];
    if (method.paramsRest && i === count - 1) {
      if (!Array.isArray(value)) return undefined;
      for (const item of value) list.push(item);
    } else {
      list.push(value);
    }
  }
  return list;
}

function deserializeBodyParamsOrThrow(request: MionRequest, executable: RemoteMethod): any[] {
  // own key only: an id like `toString` would otherwise read Object.prototype off the parsed body
  const body = request.body;
  const sent = Object.hasOwn(body, executable.id) ? body[executable.id] : undefined;
  // EMPTY_PARAMS is frozen and the decoders mutate what they are handed, so decoding the sentinel would
  // report a raw serialization error where validation should refuse the missing body.
  if (!sent) return EMPTY_PARAMS;
  // a route without params has no validator, so a spread string would reach the handler as its characters
  const params = bodyParamsList(body, executable.id, executable);
  if (!params)
    throw new FatalError({
      statusCode: StatusCodes.UNEXPECTED_ERROR,
      type: 'serialization-error',
      publicMessage: `Invalid params '${executable.id}', params must be an array, or an object keyed by position.`,
      errorData: {deserializeError: 'params must be an array, or an object keyed by position'},
    });

  const {decode} = executable.paramsJitFns.json;
  if (decode.isNoop) return params;
  try {
    const decoded = decode.fn(params as JSONValue);
    (body as Mutable<MionRequest['body']>)[executable.id] = decoded;
    return decoded;
  } catch (e: any) {
    if (isStackOverflow(e)) throw nestingTooDeep(executable, e);
    // Fixed wire text: the decoder's message quotes internal detail; the original stays on `originalError`.
    // A refused-key message is safe to pass on: mion's own constant, naming a key the caller sent.
    const refusedKey = typeof e?.message === 'string' && e.message.startsWith(UNSAFE_PROPERTY_NAME_MESSAGE);
    const detail = refusedKey ? (e.message as string) : 'Parameters might be of the wrong type.';
    throw new FatalError({
      statusCode: StatusCodes.UNEXPECTED_ERROR,
      type: 'serialization-error',
      publicMessage: `Invalid params '${executable.id}', can not deserialize. ${detail}`,
      originalError: e,
      errorData: {
        deserializeError: detail,
      },
    });
  }
}

/** A RangeError out of a compiled function is the engine's stack limit: the request nested deeper
 *  than a recursive type can be walked. Reported as its own typed 4xx, never as an unknown error. */
function isStackOverflow(err: unknown): boolean {
  return err instanceof RangeError;
}

function nestingTooDeep(executable: RemoteMethod, originalError: Error): RpcError<'request-nesting-too-deep'> {
  return new FatalError({
    statusCode: StatusCodes.UNEXPECTED_ERROR,
    type: 'request-nesting-too-deep',
    publicMessage: `Invalid params in '${executable.id}', the request is nested too deep.`,
    originalError,
  });
}

function validateParametersOrThrow(params: any[], executable: RemoteMethod): void {
  if (executable.paramsJitFns.isType.isNoop) return;
  let isValid: boolean;
  try {
    isValid = executable.paramsJitFns.isType.fn(params);
  } catch (e: any) {
    if (isStackOverflow(e)) throw nestingTooDeep(executable, e);
    throw e;
  }
  if (!isValid) {
    const validationError: ValidationError = new FatalError({
      statusCode: StatusCodes.UNEXPECTED_ERROR,
      type: 'validation-error',
      publicMessage: `Invalid params in '${executable.id}', validation failed.`,
      errorData: {
        typeErrors: executable.paramsJitFns.typeErrors.fn(params),
      },
    });
    throw validationError;
  }
}

function validateHeaderParamsOrThrow(headers: HeadersSubset<string, string>, executable: HeadersMethod): void {
  if (!executable.headersParam.jitFns.isType.fn(headers)) {
    const validationError: ValidationError = new FatalError({
      statusCode: StatusCodes.UNEXPECTED_ERROR,
      type: 'validation-error',
      publicMessage: `Invalid params in '${executable.id}', validation failed.`,
      errorData: {
        typeErrors: executable.headersParam.jitFns.typeErrors.fn(headers),
      },
    });
    throw validationError;
  }
}
