export interface TypedValidationCase<T> {
  title: string;
  getSamples: () => {valid: readonly T[]; invalid: readonly T[]};
}
