// Union wire scenarios for parse benchmarks (zero library imports).

import type {SharedParseCase} from './types.ts';

export type DiscriminatedJsonUnion =
  | {kind: 'text'; body: string}
  | {kind: 'number'; value: number; unit?: string}
  | {kind: 'flag'; enabled: boolean};

export type DiscriminatedDateUnion =
  | {kind: 'created'; id: number; at: Date}
  | {kind: 'deleted'; id: number; reason: string};

const ISO = '2026-07-01T12:00:00.000Z';

export const UNIONS = {
  primitive_union: {
    getSamples: () => ({
      valid: ['hello', 42, true, false],
      invalid: [null, {}, [1], NaN],
    }),
  },
  discriminated_json: {
    getSamples: () => ({
      valid: [
        {kind: 'text', body: 'hello'},
        {kind: 'number', value: 12.5, unit: 'ms'},
        {kind: 'flag', enabled: true},
      ],
      invalid: [
        {kind: 'text', body: 123},
        {kind: 'unknown', value: 1},
        null,
      ],
    }),
  },
  discriminated_with_date: {
    getSamples: () => ({
      valid: [
        {kind: 'created', id: 1, at: ISO},
        {kind: 'deleted', id: 2, reason: 'duplicate'},
      ],
      invalid: [
        {kind: 'created', id: 1, at: 'not-a-date'},
        {kind: 'deleted', id: '2', reason: 'duplicate'},
      ],
    }),
    verifyDecoded: (decoded: unknown) => {
      const v = decoded as DiscriminatedDateUnion;
      if (!v || typeof v !== 'object') return false;
      return v.kind === 'created' ? v.at instanceof Date && !Number.isNaN(v.at.getTime()) : typeof v.reason === 'string';
    },
  },
  nullable_object: {
    getSamples: () => ({
      valid: [
        {id: 1, name: 'Ada'},
        null,
      ],
      invalid: [
        {id: '1', name: 'Ada'},
        'invalid',
      ],
    }),
  },
} satisfies Record<string, SharedParseCase>;
