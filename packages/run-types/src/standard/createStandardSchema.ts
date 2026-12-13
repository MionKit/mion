// `createStandardSchema<T>()` — adapts RunTypes validation to the Standard Schema v1 interop contract
// (https://github.com/standard-schema/standard-schema). A thin layer over the existing validators: ONE
// trailing marker injects an entry tuple per family for the same `T`, and the produced `validate` is
// synchronous and two-tier, running the cheap boolean validator first. The returned object is
// structurally a Standard Schema, but its `validate` advertises the richer RTValidationResult, so a
// generic consumer sees the plain spec shape while a RunTypes-aware one gets the structured issue
// data with no extra call.

import {isRunTypeValue} from '../runtypes/rtUtils.ts';
import {entryTupleAt, resolveEntryTupleFn} from '../runtypes/entryTuple.ts';
import type {RunType} from '../runtypes/types.ts';
import type {DataOnly, DataOnlyDefaultDepth, DataOnlyDepth} from '../runtypes/dataOnly.ts';
import type {ValidateFn, GetValidationErrorsFn, ValidateOptions, DataOnlyDepthOption} from '../createRTFunctions.ts';
import type {CompTimeFnArgs, InjectTypeFnArgs} from '../markers.ts';
import {runTypeErrorsToIssues} from './issueMapping.ts';
import type {RTValidationIssue} from './issueMapping.ts';
import type {StandardSchemaSuccessResult, StandardSchemaProps, StandardJSONSchemaConverter} from './spec.ts';
import {buildJsonSchemaConverter} from './jsonSchemaDoc.ts';
import type {JsonSchemaDocFn} from './jsonSchemaDoc.ts';
import {jsonSchemaDocFallback} from './createJsonSchemaFn.ts';

/** Assignable to the spec FailureResult, since RTValidationIssue extends StandardSchemaIssue. **/
export interface RTValidationFailureResult {
  readonly issues: ReadonlyArray<RTValidationIssue>;
}

/** Structurally a Standard Schema Result<Output>, with the richer issues on the failure side. **/
export type RTValidationResult<Output> = StandardSchemaSuccessResult<Output> | RTValidationFailureResult;

/** Structurally assignable to StandardSchemaV1 and StandardJSONSchemaV1, with typed RTValidationIssue results. */
export interface RTStandardSchemaV1<Input = unknown, Output = Input> {
  readonly '~standard': {
    readonly version: 1;
    readonly vendor: string;
    readonly validate: (value: unknown) => RTValidationResult<Output> | Promise<RTValidationResult<Output>>;
    readonly jsonSchema: StandardJSONSchemaConverter;
    readonly types?: StandardSchemaProps<Input, Output>['types'];
  };
}

// Fallbacks for the no-plugin case, mirroring createValidateFn / createGetValidationErrorsFn.
const validateFallback = (() => true) as unknown as ValidateFn;
const errorsFallback: GetValidationErrorsFn = () => [];

// oxfmt-ignore
function createStandardSchemaImpl(valOrSchema?: unknown, _options?: unknown, ids?: unknown): RTStandardSchemaV1 { // scriptc-allow SC6107
  // Value-first runtime `.id` overrides the injected type id (handles recursive schemas).
  const runTypeId = isRunTypeValue(valOrSchema) ? valOrSchema.id : undefined;
  // Indices match InjectTypeFnArgs order: validate, validationErrors, jsonSchema.
  const valInjected = entryTupleAt(ids, 0);
  const verrInjected = entryTupleAt(ids, 1);
  const jscInjected = entryTupleAt(ids, 2);
  // Circular-reference guard is compile-time: `{rejectCircularRefs: true}` forks each family's fnHash.
  const validate = resolveEntryTupleFn<ValidateFn>('createValidateFn', validateFallback, runTypeId, valInjected);
  const getErrors = resolveEntryTupleFn<GetValidationErrorsFn>(
    'createGetValidationErrorsFn',
    errorsFallback,
    runTypeId,
    verrInjected
  );
  const docFn = resolveEntryTupleFn<JsonSchemaDocFn>('createJsonSchemaFn', jsonSchemaDocFallback, runTypeId, jscInjected);
  const props: RTStandardSchemaV1['~standard'] = {
    version: 1,
    vendor: 'mion',
    // One document for both sides (see jsonSchemaDoc.ts).
    jsonSchema: buildJsonSchemaConverter(docFn),
    // Cheap boolean first: zero allocation on the valid path.
    validate(value: unknown): RTValidationResult<unknown> {
      if (validate(value)) return {value};
      return {issues: runTypeErrorsToIssues(getErrors(value))};
    },
    // `types` is phantom: carried only by the return type for inference.
  };
  return {'~standard': props};
}

/** Sync Standard Schema v1 (mirrors `createValidateFn`); narrows to `DataOnly<T>` (serialisable projection). */
export const createStandardSchema = createStandardSchemaImpl as unknown as (<T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
  runType: RunType<T>,
  options?: CompTimeFnArgs<Omit<ValidateOptions, 'typedInput'> & DataOnlyDepthOption<D>>,
  ids?: InjectTypeFnArgs<T, 'validate', 'validationErrors', 'jsonSchema'>
) => RTStandardSchemaV1<DataOnly<T, D>>) &
  (<T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<Omit<ValidateOptions, 'typedInput'> & DataOnlyDepthOption<D>>,
    ids?: InjectTypeFnArgs<T, 'validate', 'validationErrors', 'jsonSchema'>
  ) => RTStandardSchemaV1<DataOnly<T, D>>);
