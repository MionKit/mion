/** Fail-fast when parsed input fails validation. **/
export class ValidationError extends Error {
  readonly expected?: string;

  constructor(expected?: string) {
    super(expected ? `Validation error: expected ${expected}` : 'Validation failed');
    this.name = 'ValidationError';
    this.expected = expected;
  }
}
