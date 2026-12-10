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
  StatusCodes,
  HeadersSubset,
  SerializerCode,
  MION_ROUTES,
  trustedHeadersSubset,
  type AnyRpcError,
} from '@mionjs/core';
import {RpcError, FatalError, HandlerType, ValidationError, ParseError, isNativeError} from '@mionjs/core';
import {UNSAFE_PROPERTY_NAME_MESSAGE, isParseValidationError} from '@mionjs/run-types';
import {markResponseFailed, recordUndeclaredError} from './lib/dispatchError.ts';
import {createCallContext, createContextFromChain, getRequestBodyType} from './callContext.ts';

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
  const headersMap: Record<string, string> = {};
  headerNames.forEach((name) => {
    const value = request.headers.get(name);
    if (value) headersMap[name] = value;
  });
  const headersSubset = trustedHeadersSubset(headersMap);
  validateHeaderParamsOrThrow(headersSubset, executable);
  const params = parseBodyParamsOrThrow(request, executable);

  return executable.handler(context, headersSubset, ...params);
}

function runRouteOrMiddleware(context: CallContext, executable: RemoteMethod, request: MionRequest) {
  const params = parseBodyParamsOrThrow(request, executable);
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

function hasActiveSanitizeParams(executable: RemoteMethod): boolean {
  const formatTransform = executable.paramsJitFns.formatTransform;
  return !!executable.options.sanitizeParams && !!formatTransform && !formatTransform.isNoop;
}

function parseBodyParamsOrThrow(request: MionRequest, executable: RemoteMethod): any[] {
  // own key only: an id like `toString` would otherwise read Object.prototype off the parsed body
  const body = request.body;
  const rawParams = Object.hasOwn(body, executable.id) ? body[executable.id] : undefined;
  if (!rawParams) {
    if (!executable.paramsCount) return EMPTY_PARAMS;
    // No wire payload arrived: validate EMPTY_PARAMS as JS args so fixedTuples wire-length checks never reject omitted all-optional handlers
    validateParametersOrThrow(EMPTY_PARAMS, executable);
    return EMPTY_PARAMS;
  }
  // a route without params has no validator, so a spread string would reach the handler as its characters
  if (!Array.isArray(rawParams))
    throw new FatalError({
      statusCode: StatusCodes.UNEXPECTED_ERROR,
      type: 'serialization-error',
      publicMessage: `Invalid params '${executable.id}', params must be an array.`,
      errorData: {deserializeError: 'params must be an array'},
    });
  return parseOrValidateParamsArray(rawParams, body, request, executable);
}

function parseOrValidateParamsArray(
  params: any[],
  body: MionRequest['body'],
  request: MionRequest,
  executable: RemoteMethod
): any[] {
  const activeSanitize = hasActiveSanitizeParams(executable);
  const {strategy, parse} = executable.paramsJitFns.json;
  // Split decode -> validate when:
  // 1) formatTransform must run between decode and validate (sanitizeParams),
  // 2) batch inputFrom spliced live JS values (Date, Map, ...) into params that wire-only parse would reject, or
  // 3) parseFailFast is off under mutate/mutateStrict (parseMutate mutates in place before throwing, making fallback unsafe).
  const needsSplit =
    activeSanitize ||
    executable.hasMappedParams ||
    (!executable.parseFailFast && (strategy === 'mutate' || strategy === 'mutateStrict'));
  if (needsSplit) {
    const decoded = decodeBodyParamsOrThrow(body, params, executable);
    const prepared = activeSanitize ? sanitizeParams(decoded, request, executable) : decoded;
    validateParametersOrThrow(prepared, executable);
    return prepared;
  }
  if (parse.isNoop) return params;
  try {
    const parsed = parse.fn(params);
    (body as Mutable<MionRequest['body']>)[executable.id] = parsed;
    return parsed;
  } catch (err: any) {
    if (isStackOverflow(err)) throw nestingTooDeep(executable, err);
    if (isParseValidationError(err)) {
      if (executable.parseFailFast) throw buildParseError(executable.id, err);
      // clone/compact never mutate input, so falling back to decode + typeErrors sees untouched wire data
      const decoded = decodeBodyParamsOrThrow(body, params, executable);
      const typeErrors = executable.paramsJitFns.typeErrors.fn(decoded);
      if (typeErrors.length) throw buildValidationError(executable.id, typeErrors);
      // parse rejected a wire-shape mismatch (e.g. keyed object on a compact route) that decode + typeErrors passes
      throw buildSerializationError(executable.id, err);
    }
    throw buildSerializationError(executable.id, err);
  }
}

function decodeBodyParamsOrThrow(body: MionRequest['body'], params: any[], executable: RemoteMethod): any[] {
  const {decode} = executable.paramsJitFns.json;
  if (decode.isNoop) return params;
  try {
    const decoded = decode.fn(params);
    (body as Mutable<MionRequest['body']>)[executable.id] = decoded;
    return decoded;
  } catch (err: any) {
    if (isStackOverflow(err)) throw nestingTooDeep(executable, err);
    throw buildSerializationError(executable.id, err);
  }
}

function buildSerializationError(executableId: string, err: any): FatalError<'serialization-error', {deserializeError: string}> {
  // Fixed wire text: the decoder's message quotes internal detail; the original stays on `originalError`.
  // A refused-key message is safe to pass on: mion's own constant, naming a key the caller sent.
  const refusedKey = typeof err?.message === 'string' && err.message.startsWith(UNSAFE_PROPERTY_NAME_MESSAGE);
  const detail = refusedKey ? (err.message as string) : 'Parameters might be of the wrong type.';
  return new FatalError({
    statusCode: StatusCodes.UNEXPECTED_ERROR,
    type: 'serialization-error',
    publicMessage: `Invalid params '${executableId}', can not deserialize. ${detail}`,
    originalError: err,
    errorData: {
      deserializeError: detail,
    },
  });
}

function buildParseError(executableId: string, originalError?: Error): ParseError {
  return new FatalError({
    statusCode: StatusCodes.UNEXPECTED_ERROR,
    type: 'parse-error',
    publicMessage: `Invalid params in '${executableId}', validation failed.`,
    originalError,
  });
}

function buildValidationError(
  executableId: string,
  typeErrors: ReturnType<RemoteMethod['paramsJitFns']['typeErrors']['fn']>
): ValidationError {
  return new FatalError({
    statusCode: StatusCodes.UNEXPECTED_ERROR,
    type: 'validation-error',
    publicMessage: `Invalid params in '${executableId}', validation failed.`,
    errorData: {
      typeErrors,
    },
  });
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
  } catch (err: any) {
    if (isStackOverflow(err)) throw nestingTooDeep(executable, err);
    throw err;
  }
  if (!isValid) {
    if (executable.parseFailFast) throw buildParseError(executable.id);
    throw buildValidationError(executable.id, executable.paramsJitFns.typeErrors.fn(params));
  }
}

function validateHeaderParamsOrThrow(headers: HeadersSubset<string, string>, executable: HeadersMethod): void {
  if (!executable.headersParam.jitFns.isType.fn(headers)) {
    if (executable.parseFailFast) throw buildParseError(executable.id);
    throw buildValidationError(executable.id, executable.headersParam.jitFns.typeErrors.fn(headers));
  }
}
