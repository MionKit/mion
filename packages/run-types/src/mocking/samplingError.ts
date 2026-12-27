const SAMPLING_ERROR = 'MockSamplingError';
/** The sampling error of `mockPastLimit`, which names it again: a pure function reads no outer value. **/
const RECURSION_ERROR = 'MockRecursionError';

/** No value found for a type that may have one: a union mock tries its next arm on it. **/
export function samplingError(message: string): Error {
  const error = new Error(message);
  error.name = SAMPLING_ERROR;
  return error;
}

export function isSamplingError(error: unknown): boolean {
  return error instanceof Error && (error.name === SAMPLING_ERROR || error.name === RECURSION_ERROR);
}

export function isRecursionError(error: unknown): boolean {
  return error instanceof Error && error.name === RECURSION_ERROR;
}
