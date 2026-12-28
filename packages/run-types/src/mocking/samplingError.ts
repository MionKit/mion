import {getRTUtils} from '../runtypes/rtUtils.ts';
import {mockSamplingError} from './mockDraw-pure-fns.ts';
import type {SamplingError} from './mockDraw-pure-fns.ts';

// The pure functions of mockDraw-pure-fns.ts repeat both names: a pure function reads no outer value.
const SAMPLING_ERROR = 'MockSamplingError';
const RECURSION_ERROR = 'MockRecursionError';

/** No value found for a type that may have one: a union mock tries its next arm on it. **/
export function samplingError(message: string): Error {
  return (getRTUtils().getPureFn(mockSamplingError) as SamplingError)(message);
}

export function isSamplingError(error: unknown): boolean {
  return error instanceof Error && (error.name === SAMPLING_ERROR || error.name === RECURSION_ERROR);
}

export function isRecursionError(error: unknown): boolean {
  return error instanceof Error && error.name === RECURSION_ERROR;
}
