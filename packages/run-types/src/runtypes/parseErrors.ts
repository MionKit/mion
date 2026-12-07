/** Fail-fast on wire, shape, literal, or enum mismatch. **/
export class SerializationError extends Error {
  readonly expected: string;

  constructor(expected: string, cause?: unknown) {
    super(`Serialization error: expected ${expected}`, cause !== undefined ? {cause} : undefined);
    this.name = 'SerializationError';
    this.expected = expected;
  }
}

/** Fail-fast when wire shape is valid but the value or a rule fails. **/
export class ValidationError extends Error {
  readonly expected?: string;

  constructor(expected?: string) {
    super(expected ? `Validation error: expected ${expected}` : 'Validation failed');
    this.name = 'ValidationError';
    this.expected = expected;
  }
}
