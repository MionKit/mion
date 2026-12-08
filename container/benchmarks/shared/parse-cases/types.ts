// Shared parse case contract: keep zero library imports.

import type {SharedCase} from '../cases/types.ts';

export type SharedParseCase = Pick<SharedCase, 'getSamples'> & {
  /** Runs once per valid sample during correctness verification, off the timing clock. */
  verifyDecoded?: (decoded: unknown, index: number) => boolean;
};
