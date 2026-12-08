// Object, array, and record wire scenarios for parse benchmarks (zero library imports).

import type {SharedParseCase} from './types.ts';

export interface SimpleObject {
  id: number;
  name: string;
  active: boolean;
}

export interface NestedObject {
  id: string;
  meta: {
    version: number;
    flags: {beta: boolean; strict: boolean};
  };
  items: {key: string; value: number}[];
}

export interface OptionalObject {
  id: number;
  label?: string;
  count?: number;
  note?: string;
}

export const OBJECTS = {
  simple: {
    getSamples: () => ({
      valid: [
        {id: 1, name: 'alpha', active: true},
        {id: 2, name: 'beta', active: false},
      ],
      invalid: [
        {id: '1', name: 'alpha', active: true},
        {id: 1, name: 'alpha'},
        'not-an-object',
      ],
    }),
  },
  extra_keys: {
    getSamples: () => ({
      valid: [
        {id: 1, name: 'alpha', active: true, extra1: 'x', extra2: 99, extra3: [1, 2]},
        {id: 2, name: 'beta', active: false, unused: {nested: true}},
      ],
      invalid: [
        {id: 1, name: 123, active: true, extra1: 'x'},
        {id: 1, active: true, extra1: 'x'},
      ],
    }),
  },
  nested: {
    getSamples: () => ({
      valid: [
        {
          id: 'cfg-1',
          meta: {version: 3, flags: {beta: true, strict: false}},
          items: [
            {key: 'a', value: 1},
            {key: 'b', value: 2},
            {key: 'c', value: 3},
          ],
        },
      ],
      invalid: [
        {
          id: 'cfg-1',
          meta: {version: 3, flags: {beta: 'yes', strict: false}},
          items: [{key: 'a', value: 1}],
        },
        {
          id: 'cfg-1',
          meta: {version: 3, flags: {beta: true, strict: false}},
          items: [{key: 'a', value: 'bad'}],
        },
      ],
    }),
  },
  optional_fields: {
    getSamples: () => ({
      valid: [
        {id: 1},
        {id: 2, label: 'hi', count: 5, note: 'ok'},
      ],
      invalid: [
        {id: 1, count: '5'},
        {label: 'missing-id'},
      ],
    }),
  },
  record_numbers: {
    getSamples: () => ({
      valid: [
        {a: 1, b: 2, c: 3, d: 4},
        {},
      ],
      invalid: [
        {a: 1, b: '2'},
        [1, 2, 3],
      ],
    }),
  },
} satisfies Record<string, SharedParseCase>;
