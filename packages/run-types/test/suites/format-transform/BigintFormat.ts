import type * as TF from '@mionjs/run-types/formats';
import type {FormatTransformCase} from './types.ts';
import '@mionjs/run-types/formats';
import {rewriteFn} from '../../util/rewriteFn.ts';
import {createParseFn} from '@mionjs/run-types';

export const BIGINT_FORMAT = {
  identity_int64: {
    title: 'TF.BigInt64 — no transform, passes through unchanged',
    formatTransform: () => rewriteFn<TF.BigInt64>(),
    parse: () => createParseFn<TF.BigInt64>(),
    getCases: () => [
      {input: 5n, wire: '5', expected: 5n},
      {input: -9223372036854775808n, wire: '-9223372036854775808', expected: -9223372036854775808n},
    ],
  },
  identity_ranged: {
    title: 'TF.BigInt<{min:0n; max:1000n}> — no transform',
    formatTransform: () => rewriteFn<TF.BigInt<{min: 0n; max: 1000n}>>(),
    parse: () => createParseFn<TF.BigInt<{min: 0n; max: 1000n}>>(),
    getCases: () => [{input: 500n, wire: '500', expected: 500n}],
  },
} as const satisfies Record<string, FormatTransformCase>;
