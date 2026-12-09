import {
  createValidateFn,
  overrideValidate,
  createGetValidationErrorsFn,
  overrideGetValidationErrors,
  createJsonEncoderFn,
  overrideJsonEncoder,
  createJsonDecoderFn,
  overrideJsonDecoder,
} from '@mionjs/run-types';
import type {OverrideCase} from './types.ts';

// Self-referential type — the override of the recursive type itself; the cfn
// redirect replaces the whole walker, and its id folds through the cycle.
type CircularTarget = {readonly __brand: 'circularOverride'; label: string; next: CircularTarget | null};

overrideValidate<CircularTarget>((v): v is CircularTarget => (v as {label?: string} | null)?.label === 'ok');
overrideGetValidationErrors<CircularTarget>((value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
overrideJsonEncoder<CircularTarget>((v) => 'OVR' + JSON.stringify(v));
overrideJsonDecoder<CircularTarget>((serialized) => JSON.parse((serialized as string).slice(3)) as never);

export const CIRCULAR_OVERRIDE: OverrideCase = {
  title: 'Circular',
  validate: () => createValidateFn<CircularTarget>(),
  validateSamples: {pass: [{label: 'ok', next: null}], fail: [{label: 'no', next: null}, null]},
  getValidationErrors: () => createGetValidationErrorsFn<CircularTarget>(),
  errorsValue: {label: 'ok', next: null},
  jsonEncoder: () => createJsonEncoderFn<CircularTarget>(),
  jsonDecoder: () => createJsonDecoderFn<CircularTarget>(),
  jsonValue: {__brand: 'circularOverride', label: 'x', next: null},
  jsonString: 'OVR' + JSON.stringify({__brand: 'circularOverride', label: 'x', next: null}),
};
