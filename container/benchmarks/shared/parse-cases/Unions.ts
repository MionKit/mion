// Shared parse cases: keep zero library imports.

import type {SharedParseCase} from './types.ts';

export type DiscriminatedJsonUnion =
  | {kind: 'text'; body: string}
  | {kind: 'number'; value: number; unit?: string}
  | {kind: 'flag'; enabled: boolean};

export interface DiscriminatedDateEvent {
  at: Date;
  payload:
    | {kind: 'created'; id: number}
    | {kind: 'deleted'; id: number; reason: string};
}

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
        {at: ISO, payload: {kind: 'created', id: 1}},
        {at: ISO, payload: {kind: 'deleted', id: 2, reason: 'duplicate'}},
      ],
      invalid: [
        {at: 'not-a-date', payload: {kind: 'created', id: 1}},
        {at: ISO, payload: {kind: 'deleted', id: '2', reason: 'duplicate'}},
      ],
    }),
    verifyDecoded: (decoded: unknown) => {
      const event = decoded as DiscriminatedDateEvent;
      return (
        event != null &&
        typeof event === 'object' &&
        event.at instanceof Date &&
        !Number.isNaN(event.at.getTime()) &&
        event.payload != null &&
        typeof event.payload === 'object'
      );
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
