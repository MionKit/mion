/* ########
 * 2023 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {BUILD_VERSION_HEADER, FatalError, RpcError, SerializableMethodsData, StatusCodes} from '@mionjs/core';
import type {FetchMetadataHandler, FetchMetadataMode, FetchMetadataOnlyData} from '@mionjs/core/middlewares';
import {
  getMiddlewareExecutable,
  getRouteExecutable,
  getRouterOptions,
  getTotalExecutables,
  getAllExecutablesIds,
  getAnyExecutable,
  getBuildVersion,
} from '../router.ts';
import {markOnDemand, middleware, mionInternalRouteIds} from '../lib/handlers.ts';
import {isPublicExecutable} from '../types/guards.ts';
import {getBatchIds} from '../batches.ts';
import {getSerializableMethod, serializeMethodDeps} from '../lib/remoteMethods.ts';
import {RemoteMethod} from '../types/remoteMethods.ts';
import {CallContext} from '../types/context.ts';

/** Rows alongside the call; with a mode, rows alone and the call stopped before its route runs. */
function fetchMetadata(ctx: CallContext, methodsIds?: string[], mode?: FetchMetadataMode): ReturnType<FetchMetadataHandler> {
  if (mode) {
    return new FatalError<'metadata-only', FetchMetadataOnlyData>({
      type: 'metadata-only',
      publicMessage: 'Route metadata only: the call was stopped before its route.',
      errorData: rowsFor(methodsIds ?? [], mode === 'all'),
      // an answer, not a failure: access logs and monitoring count it as a success
      statusCode: StatusCodes.OK,
    });
  }
  if (!methodsIds || methodsIds.length === 0) return;
  const {metadata, notFound} = rowsFor(methodsIds, false);
  if (notFound)
    return new RpcError({
      type: 'rpc-metadata-not-found',
      publicMessage: 'Errors getting Remote Methods Metadata',
      errorData: notFound,
    });
  // a client without rows sends rest params flat, which a fixedTuples decoder can mistake for the folded form.
  // Fixed length only matches scriptc's typed parse, which refuses optional and rest items (optional-rest-tuple-value).
  const withRest = methodsIds.filter((id) => {
    const executable = getMiddlewareExecutable(id) || getRouteExecutable(id);
    return executable?.paramsRest && executable.paramsWireLength !== undefined;
  });
  if (withRest.length)
    return new FatalError<'serialization-error', FetchMetadataOnlyData>({
      type: 'serialization-error',
      publicMessage: `Rest params of '${withRest.join("', '")}' need the encoder, resend with the rows.`,
      errorData: {metadata},
      statusCode: StatusCodes.UNEXPECTED_ERROR,
    });
  // a plain `[0, "x"]` for `[number, string] | Date | string` reads as an index pair: a valid but wrong member
  const encoderOnly = methodsIds.filter((id) => (getMiddlewareExecutable(id) || getRouteExecutable(id))?.paramsEncoderOnly);
  if (encoderOnly.length)
    return new FatalError<'serialization-error', FetchMetadataOnlyData>({
      type: 'serialization-error',
      publicMessage: `Params of '${encoderOnly.join("', '")}' need the encoder, resend with the rows.`,
      errorData: {metadata},
      statusCode: StatusCodes.UNEXPECTED_ERROR,
    });
  return metadata;
}

/** With `all`, every public method instead of the given ids, plus the batch ids. */
function rowsFor(methodsIds: string[], all: boolean): FetchMetadataOnlyData {
  const metadata: SerializableMethodsData = {methods: {}, deps: {}, purFnDeps: {}};
  const notFound: Record<string, string> = {};
  const shouldReturnAll = all && getTotalExecutables() <= getRouterOptions().getAllRemoteMethodsMaxNumber;
  const idsToReturn = shouldReturnAll
    ? getAllExecutablesIds().filter(
        (id) => !mionInternalRouteIds.has(id) && isPublicExecutable(getAnyExecutable(id) as RemoteMethod)
      )
    : methodsIds;
  idsToReturn.forEach((id) => addRequiredRemoteMethodsToResponse(id, metadata, notFound));
  // A hand-written client can only send ids the build compiled in, so list them alongside the methods
  if (shouldReturnAll) metadata.batches = getBatchIds();
  const answer: FetchMetadataOnlyData = {metadata};
  if (Object.keys(notFound).length) answer.notFound = notFound;
  if (all && !shouldReturnAll) answer.truncated = true;
  return answer;
}

/** The rows of the given methods and of their chains; an unknown id is left out. */
export function getMethodsDataFor(ids: string[]): SerializableMethodsData {
  return rowsFor(ids, false).metadata;
}

function addRequiredRemoteMethodsToResponse(id: string, resp: SerializableMethodsData, errorData: Record<string, string>): void {
  const {methods, deps, purFnDeps} = resp;
  if (methods[id]) return;
  if (mionInternalRouteIds.has(id)) return;
  const executable = getMiddlewareExecutable(id) || getRouteExecutable(id);
  if (!executable) {
    errorData[id] = `Remote Method ${id} not found`;
    return;
  }
  if (!isPublicExecutable(executable)) return;
  const method = getSerializableMethod(executable as RemoteMethod);
  methods[id] = method;
  method.middlewareIds?.forEach((middlewareId) => addRequiredRemoteMethodsToResponse(middlewareId, resp, errorData));
  serializeMethodDeps(method, deps, purFnDeps);
}

/** Sent on every call so a stale client can recover; set, not returned, so the middleware's answer stays the rows. */
function setBuildVersionHeader(ctx: CallContext): void {
  const version = getBuildVersion();
  if (version) ctx.response.headers.set(BUILD_VERSION_HEADER, version);
}

// Place it at the root, before any route: its `only` and `all` modes must stop the chain before the route.
// Pins the built-in parser: a client asks before it knows any strategy.
// In every chain with an unbounded `string[]`, so maxBodySize is a fixed share of each limit: room for a first call's ids.
export const mionFetchMetadata = markOnDemand(
  middleware(fetchMetadata satisfies FetchMetadataHandler, {
    alwaysRun: true,
    parser: {params: 'clone', return: 'clone'},
    maxBodySize: 4096,
  }),
  setBuildVersionHeader
);
