// Shared wire-object parse case contract (zero library imports).

export interface ParseSamples {
  /** Valid wire values (as produced by JSON.parse) expected to decode + validate. */
  valid: unknown[];
  /** Invalid wire values expected to be rejected (throw). */
  invalid: unknown[];
}

export interface SharedParseCase {
  getSamples: () => ParseSamples;
  /** Optional runtime check confirming the decoded value has the expected JS types
   *  (e.g. Date, bigint, URL, Set, Map, Uint8Array, Temporal). Runs once per valid sample
   *  during correctness verification, off the timing clock. */
  verifyDecoded?: (decoded: unknown, index: number) => boolean;
}
