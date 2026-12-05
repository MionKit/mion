import {inject} from 'vitest';

declare module 'vitest' {
  export interface ProvidedContext {
    fixedTuples?: boolean;
  }
}

/** True in a `*-fixed-tuples` project, whose build writes every tuple at full length. */
export const fixedTuples = inject('fixedTuples') === true;
