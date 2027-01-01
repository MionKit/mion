/* ########
 * 2023 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {HandlerType, HeadersSubset, RpcError, rewrittenCopy, trustedHeadersSubset} from '@mionjs/core';
import {headersToRecord} from './headers.ts';
import {getMethod, useMethodFns} from './methods.ts';
import type {
  AnyRpcError,
  JitCompiledFunctions,
  MethodWithJitFns,
  RunTypeError,
  UnexpectedParseError,
  ValidationError,
  ValidationErrorData,
} from '@mionjs/core';
import type {CallContext, RequestErrors, SubRequest} from '../types.ts';

export function validateSubRequests(
  subRequestIds: string[],
  context: CallContext,
  errors: RequestErrors,
  validateRouteMiddlewares = true
): void {
  if (!context.options.validateParams) return;
  subRequestIds.forEach((id) => {
    const subRequest = context.subRequestList[id];
    validateSubRequest(id, subRequest, errors);
    const methodMeta = getMethod(id);
    if (validateRouteMiddlewares && methodMeta?.middlewareIds?.length) {
      const validMiddlewareIds = methodMeta.middlewareIds.filter((middlewareId) => middlewareId != null);
      validateSubRequests(validMiddlewareIds, context, errors, validateRouteMiddlewares);
    }
  });
  return;
}

export function validateSubRequest(id: string, subRequest: SubRequest<any>, errors: RequestErrors): void {
  if (subRequest?.error || subRequest?.isResolved) return;
  // inputFrom params hold null placeholders the server fills after the source route runs
  if (subRequest?.mappings && subRequest.mappings.length > 0) return;

  const params = subRequest?.params || [];
  const validationResponse = getTypeErrors(id, params);
  if (!validationResponse) return;
  const error = validationResponse;
  errors.set(id, error);
  if (subRequest) {
    subRequest.error = error;
    subRequest.isResolved = true;
  }
  return;
}

/** Rebuilds `ValidationError` from a server fail-fast `parse-error`, or `unexpected-parse-error` on drift. */
export function resolveServerParseError(
  context: CallContext,
  id: string,
  subRequest: SubRequest<any> | undefined,
  serverError: AnyRpcError
): ValidationError | UnexpectedParseError {
  const unexpected = (): UnexpectedParseError =>
    new RpcError({
      type: 'unexpected-parse-error',
      statusCode: serverError.statusCode,
      publicMessage: `Server rejected params for '${id}' with a parse error that local validation did not reproduce.`,
    });
  // Mapped batch params hold null placeholders locally, so client validation cannot judge server-computed values
  if (subRequest?.mappings && subRequest.mappings.length > 0) return unexpected();
  const typeErrors: RunTypeError[] = [];
  try {
    const method = useMethodFns(id);
    const isHeaders = isHeadersMiddleware(method);
    if (
      isHeaders &&
      method.headersParam?.jitFns.isType &&
      !method.headersParam.jitFns.isType.isNoop &&
      method.headersParam.jitFns.typeErrors
    ) {
      const first = subRequest?.params?.[0];
      const firstHeaders =
        first instanceof HeadersSubset
          ? (first.headers as Record<string, string>)
          : first &&
              typeof first === 'object' &&
              'headers' in first &&
              (first as {headers?: unknown}).headers !== null &&
              typeof (first as {headers?: unknown}).headers === 'object'
            ? (first as {headers: Record<string, string>}).headers
            : undefined;
      const mergedHeaders = {...headersToRecord(context.options.fetchOptions?.headers), ...firstHeaders};
      const lowerHeaders: Record<string, string> = {};
      for (const [key, value] of Object.entries(mergedHeaders)) lowerHeaders[key.toLowerCase()] = value;
      const headersMap: Record<string, string> = {};
      for (const name of method.headersParam.headerNames) {
        const value = lowerHeaders[name.toLowerCase()];
        if (value !== undefined && value !== null && value !== '') headersMap[name] = value;
      }
      typeErrors.push(...method.headersParam.jitFns.typeErrors.fn(trustedHeadersSubset(headersMap)));
    }
    if (method.paramsCount && !method.paramsJitFns.isType.isNoop) {
      const rawBodyParams = withoutHeadersSubset(method, subRequest?.params ?? []);
      typeErrors.push(...method.paramsJitFns.typeErrors.fn(paramsAsParsed(method, rawBodyParams)));
    }
  } catch {
    return unexpected();
  }
  if (!typeErrors.length) return unexpected();
  return new RpcError<'validation-error', ValidationErrorData>({
    type: 'validation-error',
    statusCode: serverError.statusCode,
    publicMessage: serverError.publicMessage,
    errorData: {typeErrors},
  });
}

/** An answer the return type does not describe; undefined when it matches or the method returns nothing. */
export function getResponseError(id: string, value: unknown) {
  const method = useMethodFns(id);
  if (!method.hasReturnData) return;
  if (method.headersReturn) {
    // no header on the wire can be a valid void return
    if (!(value instanceof HeadersSubset)) return;
    const jitFns = method.headersReturn.jitFns as JitCompiledFunctions;
    return checkValue(method.id, jitFns, value, 'response-validation-error', 'response-validation-error', 'headers from');
  }
  return checkValue(
    method.id,
    method.returnJitFns,
    value,
    'response-validation-error',
    'response-validation-error',
    'response from'
  );
}

function isHeadersMiddleware(method: MethodWithJitFns): boolean {
  return method.type === HandlerType.headersMiddleware && !!method.headersParam;
}

/** The body params: a headers middleware takes its HeadersSubset first, which travels as HTTP headers. */
export function withoutHeadersSubset(method: MethodWithJitFns, params: any[]): any[] {
  return isHeadersMiddleware(method) ? params.slice(1) : params;
}

/** The params as the server's parse rewrites them, never the caller's own array; as written when the rewrite throws. */
export function paramsAsParsed(method: MethodWithJitFns, params: any[]): any[] {
  try {
    return rewrittenCopy(params, method.paramsJitFns);
  } catch {
    return params;
  }
}

function getTypeErrors(id: string, params: any[]) {
  const method = useMethodFns(id);
  if (!method.paramsCount) return;
  // No separate strict pass: the parser strategy's key check is compiled into isType.
  const checked = paramsAsParsed(method, withoutHeadersSubset(method, params));
  return checkValue(method.id, method.paramsJitFns, checked, 'validation-error', 'unexpected-validation-error', 'params for');
}

/** typeErrors runs only on a miss, and a validator that throws is reported, never raised. */
function checkValue<Invalid extends string, Failed extends string>(
  methodId: string,
  jitFns: JitCompiledFunctions,
  value: unknown,
  invalidType: Invalid,
  failedType: Failed,
  subject: string
): RpcError<Invalid, ValidationErrorData> | RpcError<Failed> | undefined {
  if (jitFns.isType.isNoop) return;
  try {
    if (jitFns.isType.fn(value)) return;
    return new RpcError<Invalid, ValidationErrorData>({
      type: invalidType,
      publicMessage: `Invalid ${subject} Route or Middleware '${methodId}', validation failed.`,
      errorData: {typeErrors: jitFns.typeErrors.fn(value) as RunTypeError[]},
    });
  } catch (err: any) {
    return new RpcError<Failed>({
      type: failedType,
      publicMessage: `Could not validate ${subject} Route or Middleware '${methodId}': ${err.message}`,
    });
  }
}
