/* ########
 * 2023 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import type {ResponseBody} from '@mionjs/router';
import {
  type MethodWithJitFns,
  RpcError,
  isRpcError,
  MION_ROUTES,
  HandlerType,
  type AnyRpcError,
  type ValidationErrorData,
} from '@mionjs/core';
import {getRTUtils} from '@mionjs/run-types/runtime';
import type {CallContext, SubRequest} from '../types.ts';
import {hasMethod, useMethodFns} from './methods.ts';
import {hasHeadersSubsetParam} from './headers.ts';
import {ClientOptions} from '../types.ts';

export type SerializedBody = string;

export type ContentType = 'application/json; charset=utf-8';

/** Runs on the parsed body before anything decodes, and may hand back entries to add untouched. */
type TakeRaw = (parsedBody: Record<string, unknown>) => Record<string, unknown> | undefined;

export interface SerializedRequest {
  body: SerializedBody;
  contentType: ContentType;
}

// ################################## SERIALIZE ##################################

/** `optimistic`: the route's metadata is still being fetched, so no compiled encoders exist yet. */
export function serializeRequestBody(context: CallContext, optimistic = false): SerializedRequest {
  const body = optimistic ? serializeJSonBodyOptimistic(context) : serializeJsonBody(context);
  return {body, contentType: 'application/json; charset=utf-8'};
}

function serializeJsonBody(context: CallContext): string {
  const props: string[] = [];
  const subRequestIds = Object.keys(context.subRequestList);

  for (let i = 0; i < subRequestIds.length; i++) {
    const id = subRequestIds[i];
    const subRequest = context.subRequestList[id];
    if (!subRequest) continue;
    let params = subRequest.params;
    const method = useMethodFns(id);
    if (method.type === HandlerType.headersMiddleware && method.headersParam) {
      params = getParamsWithoutHeadersSubset(params);
    }
    try {
      const jsonValue = stringifyHandlerParams(method, params, needsTypeCheck(context, subRequest));
      if (!jsonValue) continue;
      props.push(`${JSON.stringify(id)}:${jsonValue}`);
    } catch (e: any) {
      const err = new RpcError({
        type: 'json-stringify-request-error',
        publicMessage: `Failed to stringify params for handler ${id}`,
        originalError: e,
      });
      throw err;
    }
  }

  return `{${props.join(',')}}`;
}

/** Known rows encode as usual so nested tuples go full length; unknown ones use the plain forms every decoder accepts.
 *  A HeadersSubset goes out as HTTP headers, never in the body. */
function serializeJSonBodyOptimistic(context: CallContext): string {
  const props: string[] = [];
  for (const id of Object.keys(context.subRequestList)) {
    const subRequest = context.subRequestList[id];
    if (!subRequest) continue;
    const params = hasHeadersSubsetParam(id, subRequest.params)
      ? getParamsWithoutHeadersSubset(subRequest.params)
      : subRequest.params;
    if (!params?.length) continue;
    const json = hasMethod(id)
      ? stringifyHandlerParams(useMethodFns(id), params, needsTypeCheck(context, subRequest))
      : JSON.stringify(params, wireFormReplacer);
    if (json) props.push(`${JSON.stringify(id)}:${json}`);
  }
  return `{${props.join(',')}}`;
}

/** Params local validation did not check; a batch mapping's `null` placeholder fails any type check, so those skip it. */
function needsTypeCheck(context: CallContext, subRequest: SubRequest<any>): boolean {
  return !context.options.validateParams && !subRequest?.mappings?.length;
}

/** Writes the params with the strategy the server compiled. */
function stringifyHandlerParams(method: MethodWithJitFns, params: any[], typeCheck: boolean): string {
  if (!method.paramsCount) return '';
  const {json, isType} = method.paramsJitFns;
  if (json.encode.isNoop) return JSON.stringify(params);
  // with local validation off a wrong-typed value must still reach the server's validation, and the
  // compiled encoders assume the type, so it rides the plain wire form instead
  if (typeCheck && !isType.isNoop && !isType.fn(params))
    return JSON.stringify(toParamsWireLayout(method, params), wireFormReplacer);
  // a copy: a mutate encoder folds the rest arguments in place, and a resend encodes subRequest.params again
  const write = (): string => JSON.stringify(json.encode.fn(params.slice()));
  // a value the encoder cannot write goes in plain wire form; only fixedTuples lets a batch `null` through a root slot
  try {
    return write();
  } catch {
    return JSON.stringify(toParamsWireLayout(method, params), wireFormReplacer);
  }
}

/** The params array the encoder would write, built without it; a non-tuple params type stays flat. Extra
 *  arguments stay, so the server refuses them instead of running the handler without them. */
function toParamsWireLayout(method: MethodWithJitFns, params: any[]): any[] {
  const wireLength = method.paramsWireLength;
  if (wireLength === undefined) return params;
  const restSlot = method.paramsRest ? wireLength - 1 : wireLength;
  if (params.length > restSlot && !method.paramsRest) return params;
  const absent = method.paramsAbsent;
  const wire: any[] = [];
  for (let i = 0; i < restSlot; i++) {
    const value = params[i];
    wire[i] = value === undefined && absent && i in absent ? absent[i] : value;
  }
  if (restSlot < wireLength) wire[restSlot] = params.slice(restSlot);
  return wire;
}

/** The wire forms the server's JSON decoders accept; Date, URL and Temporal need no arm, their own toJSON writes it.
 *  No union `[index, value]` envelope: the index needs metadata, so the server's guarded decoder refuses and the client retries. */
export function wireFormReplacer(this: unknown, key: string, value: unknown): unknown {
  if (value instanceof Map) return [...value];
  if (value instanceof Set) return [...value];
  if (typeof value === 'bigint') return value.toString();
  return value;
}

// ################################## DE-SERIALIZE ##################################

export async function deserializeResponseBody(
  response: Response,
  options: ClientOptions,
  takeRaw?: TakeRaw,
  validatedIds?: Set<string>
): Promise<ResponseBody> {
  let parsedBody: any;
  const contentType = response.headers.get('content-type')?.toLowerCase();
  switch (true) {
    case !!contentType?.includes('application/json'):
      parsedBody = await deserializeJsonResponseBody(response, options, takeRaw, validatedIds);
      break;
    default:
      throw new RpcError({
        type: 'unsupported-content-type',
        publicMessage: `Unsupported response content-type: '${contentType || 'none'}'`,
      });
  }
  return parsedBody;
}

async function deserializeJsonResponseBody(
  response: Response,
  options: ClientOptions,
  takeRaw: TakeRaw | undefined,
  validatedIds: Set<string> | undefined
) {
  try {
    const parsedBody = await response.json();
    const rawEntries = parsedBody && typeof parsedBody === 'object' ? takeRaw?.(parsedBody) : undefined;
    // kept out of the body, so the wire's returned-vs-thrown split survives
    const extracted = extractThrownErrors(parsedBody);
    if (extracted.platformError) return {[MION_ROUTES.platformError]: extracted.platformError};
    let thrownErrors = extracted.thrownErrors;
    const deserializedBody: ResponseBody = {};
    Object.entries(parsedBody).forEach(([methodId, returnValue]) => {
      const method = useMethodFns(methodId);
      try {
        deserializedBody[methodId] = parseHandlerJsonReturnValue(
          method,
          returnValue,
          options.validateServerResponses,
          validatedIds
        );
      } catch (decodeError: any) {
        if (getRTUtils().isInvalid(decodeError)) {
          const {decode} = method.returnJitFns.json;
          let decoded = returnValue;
          try {
            if (returnValue && !decode.isNoop) decoded = decode.fn(returnValue as any);
            const typeErrors = method.returnJitFns.typeErrors.fn(decoded);
            (thrownErrors ??= {})[methodId] = new RpcError<'response-validation-error', ValidationErrorData>({
              type: 'response-validation-error',
              publicMessage: `Invalid response from Route or Middleware '${method.id}', validation failed.`,
              ...(typeErrors.length ? {errorData: {typeErrors}} : {}),
            });
          } catch (err: any) {
            (thrownErrors ??= {})[methodId] = new RpcError({
              type: 'response-validation-error',
              publicMessage: `Could not validate response from Route or Middleware '${method.id}': ${err.message}`,
            });
          }
          return;
        }
        // an unreadable answer is untyped: thrown, never the method's declared value
        (thrownErrors ??= {})[methodId] = new RpcError({
          type: 'deserialization-error',
          publicMessage: `Invalid response from Route or Middleware '${method.id}', can not deserialize return value: ${decodeError.message}`,
          errorData: decodeError?.errors,
        });
      }
    });
    if (thrownErrors) deserializedBody[MION_ROUTES.thrownErrors] = thrownErrors;
    if (rawEntries) Object.assign(deserializedBody, rawEntries);
    return deserializedBody;
  } catch (err: any) {
    throw new RpcError({
      type: 'parsing-json-response-error',
      publicMessage: `Invalid json response body: ${err?.message || 'unknown parsing error.'}`,
    });
  }
}

/** Never flattens [MION_ROUTES.thrownErrors] into the body: error classification needs the returned-vs-thrown split. */
function extractThrownErrors(parsedBody: any): {
  platformError?: AnyRpcError;
  thrownErrors?: Record<string, AnyRpcError>;
} {
  if (!(MION_ROUTES.thrownErrors in parsedBody)) return {};
  const rawThrownErrors = parsedBody[MION_ROUTES.thrownErrors];
  delete parsedBody[MION_ROUTES.thrownErrors];
  // if platform error is present that means the router never executed (just the platform wrapper)
  if (MION_ROUTES.platformError in rawThrownErrors) {
    const globalErrorValue = rawThrownErrors[MION_ROUTES.platformError];
    const platformError = isRpcError(globalErrorValue) ? new RpcError<string, unknown>(globalErrorValue) : globalErrorValue;
    return {platformError};
  }
  // keyed by whatever the response says, so a `__proto__` key stays a plain entry
  const thrownErrors: Record<string, AnyRpcError> = Object.create(null);
  Object.entries(rawThrownErrors).forEach(([id, value]) => {
    thrownErrors[id] = isRpcError(value) ? new RpcError<string, unknown>(value) : (value as AnyRpcError);
  });
  return {thrownErrors};
}

function getParamsWithoutHeadersSubset(params: any[]): any[] {
  if (!params || params.length === 0) return [];
  return params.slice(1);
}

function parseHandlerJsonReturnValue(
  method: MethodWithJitFns,
  returnValue: any,
  validateServerResponses: boolean,
  validatedIds: Set<string> | undefined
): any {
  if (!method.hasReturnData) return returnValue;
  if (returnValue instanceof RpcError) return returnValue;
  if (isRpcError(returnValue)) return new RpcError(returnValue);

  const {strategy, decode, parse} = method.returnJitFns.json;
  // clone/compact never mutate input, so a parse validation failure can safely fall back to decode + typeErrors
  if (validateServerResponses && !method.headersReturn && (strategy === 'clone' || strategy === 'compact') && !parse.isNoop) {
    const parsed = parse.fn(returnValue);
    validatedIds?.add(method.id);
    return parsed;
  }
  if (decode.isNoop || !returnValue) return returnValue;
  return decode.fn(returnValue);
}
