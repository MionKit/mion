// Shared wire-object parse case contract (zero library imports).

import type {SharedCase} from '../cases/types.ts';

export type SharedParseCase = Pick<SharedCase, 'getSamples'> & {
  /** Optional runtime check confirming the decoded value has the expected JS types
   *  (e.g. Date, bigint, URL, Set, Map, Temporal). Runs once per valid sample
   *  during correctness verification, off the timing clock. */
  verifyDecoded?: (decoded: unknown, index: number) => boolean;
};
