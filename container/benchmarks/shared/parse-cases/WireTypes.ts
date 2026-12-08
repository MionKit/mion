// Wire-decoded runtime type scenarios for parse benchmarks (zero library imports).

import type {SharedParseCase} from './types.ts';

const ISO_A = '2026-07-01T12:00:00.000Z';
const ISO_B = '2026-07-02T15:30:00.000Z';

export const WIRE_TYPES = {
  date: {
    getSamples: () => ({
      valid: [ISO_A, ISO_B],
      invalid: ['not-a-date', '', 1700000000000, null],
    }),
    verifyDecoded: (decoded: unknown) => decoded instanceof Date && !Number.isNaN(decoded.getTime()),
  },
  bigint: {
    getSamples: () => ({
      valid: ['0', '42', '9007199254740993', '-100'],
      invalid: ['not-a-bigint', '12.34', '', null, true],
    }),
    verifyDecoded: (decoded: unknown) => typeof decoded === 'bigint',
  },
  url: {
    getSamples: () => ({
      valid: ['https://mion.io/docs', 'https://example.com:8080/path?q=1'],
      invalid: ['not a url', '', 123, null],
    }),
    verifyDecoded: (decoded: unknown) => decoded instanceof URL,
  },
  set_strings: {
    getSamples: () => ({
      valid: [['alpha', 'beta', 'gamma'], []],
      invalid: [['alpha', 123], 'not-array', null],
    }),
    verifyDecoded: (decoded: unknown) => decoded instanceof Set,
  },
  map_string_number: {
    getSamples: () => ({
      valid: [
        [
          ['a', 1],
          ['b', 2],
          ['c', 3],
        ],
        [],
      ],
      invalid: [[['a', 'not-num']], [['only-key']], 'not-array', null],
    }),
    verifyDecoded: (decoded: unknown) => decoded instanceof Map,
  },
  temporal_instant: {
    getSamples: () => ({
      valid: ['2026-07-01T12:00:00Z', '2026-07-02T15:30:00Z'],
      invalid: ['not-an-instant', 123, null],
    }),
    verifyDecoded: (decoded: unknown) =>
      typeof globalThis.Temporal !== 'undefined' && decoded instanceof globalThis.Temporal.Instant,
  },
} satisfies Record<string, SharedParseCase>;
