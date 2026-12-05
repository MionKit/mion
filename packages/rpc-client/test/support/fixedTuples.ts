import {inject} from 'vitest';

declare module 'vitest' {
  export interface ProvidedContext {
    fixedTuples?: boolean;
  }
}

/** True in the `client-fixed-tuples` project, whose build writes every tuple at full length. */
export const fixedTuples = inject('fixedTuples') === true;

/** The wire form of the current mode: `short` by default, `full` with fixedTuples. */
export const wire = <T>(short: T, full: T): T => (fixedTuples ? full : short);
