/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import type {AnyRpcError, RpcError, ValidationError, ValidationErrorData} from '../errors.ts';
import type {BatchMapping} from './pureFunctions.types.ts';

/** mion's own thrown error types with no data. Distributive, so each is its own union member and narrows alone. */
type NoDataError<ErrType extends string> = ErrType extends string ? RpcError<ErrType> : never;

type BatchMappingErrorData = {batchId: string; mapping: BatchMapping};
type BatchMapperFailedData = Pick<BatchMapping, 'fromId' | 'toId' | 'paramIndex'>;

/** The errors mion puts in `@thrownErrors` (server, platforms, client), each with its data. Their type names are reserved. */
export type MionThrownError =
  | ValidationError
  | RpcError<'response-validation-error', ValidationErrorData>
  | RpcError<'headers-validation-error', ValidationErrorData>
  | RpcError<'serialization-error', {deserializeError: string}>
  | RpcError<'prepare-for-json-response-error', {methodId: string}>
  | RpcError<'unknown-error', {reason: string}>
  | RpcError<'batch-route-not-found', {batchId: string; routeId: string}>
  | RpcError<'batch-mapping-invalid-source', BatchMappingErrorData>
  | RpcError<'batch-mapping-invalid-target', BatchMappingErrorData>
  | RpcError<'batch-mapping-invalid-param-index', BatchMappingErrorData>
  | RpcError<'batch-mapper-not-allowed', BatchMappingErrorData>
  | RpcError<'batch-mapping-source-failed', BatchMapperFailedData>
  | RpcError<'batch-mapper-failed', BatchMapperFailedData>
  // the client copies whatever the failing decoder attached
  | RpcError<'deserialization-error', unknown>
  | NoDataError<
      | 'parsing-json-request-error'
      | 'invalid-request-body'
      | 'invalid-query-body'
      | 'request-payload-too-large'
      | 'request-nesting-too-deep'
      | 'route-not-found'
      | 'not-found'
      | 'batch-unknown-id'
      | 'platform-error'
      | 'request-connection-error'
      | 'response-connection-error'
      | 'unclear-body-length'
      | 'method-not-allowed'
      | 'cross-origin-request-refused'
      | 'unsupported-media-type'
      // added by the client
      | 'unexpected-validation-error'
      | 'request-timeout'
      | 'request-aborted'
      | 'json-stringify-request-error'
      | 'parsing-json-response-error'
      | 'unsupported-content-type'
      | 'missing-headers-param'
      | 'invalid-headers-param'
      | 'route-metadata-not-found'
      | 'metadata-load-error'
      | 'metadata-cache-error'
      | 'bundle-api-invalid-payload'
      | 'api-version-mismatch'
      | 'middleware-on-request-failed'
      | 'middleware-on-response-failed'
      | 'middleware-on-error-failed'
    >;

/** Any `RpcError` user code or a library throws: no build can list them, so its data is untyped. */
export type UserThrownError = AnyRpcError;

/** An entry of `@thrownErrors`. A `type` never proves the error is mion's: narrow with `isMionThrownError`. */
export type ThrownError = MionThrownError | UserThrownError;

/** `@thrownErrors` on the client. An interface, so its union is built only where it is read. */
export interface ThrownErrors extends Array<ThrownError> {
  [index: number]: ThrownError;
}

/** mion's own thrown error of one type. */
export type MionThrownErrorOf<ErrType extends MionThrownError['type']> = Extract<MionThrownError, {type: ErrType}>;
