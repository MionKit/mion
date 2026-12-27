const SAMPLING_ERROR = 'MockSamplingError';

/** No value found for a type that may have one: a union mock tries its next arm on it. A plain `Error`, told apart by name. **/
export function samplingError(message: string): Error {
  const error = new Error(message);
  error.name = SAMPLING_ERROR;
  return error;
}

export function isSamplingError(error: unknown): boolean {
  return error instanceof Error && error.name === SAMPLING_ERROR;
}
