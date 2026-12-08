// Format-constrained wire object scenarios for parse benchmarks (zero library imports).

import type {SharedParseCase} from './types.ts';

export const FORMATS = {
  account_signup: {
    getSamples: () => ({
      valid: [
        {
          id: '550e8400-e29b-41d4-a716-446655440000',
          email: 'ada@example.com',
          username: 'ada_lovelace',
          age: 28,
        },
        {
          id: 'f47ac10b-58cc-4372-a567-0e02b2c3d479',
          email: 'grace@example.org',
          username: 'grace',
          age: 45,
        },
      ],
      invalid: [
        {id: 'not-a-uuid', email: 'ada@example.com', username: 'ada', age: 28},
        {id: '550e8400-e29b-41d4-a716-446655440000', email: 'not-an-email', username: 'ada', age: 28},
        {id: '550e8400-e29b-41d4-a716-446655440000', email: 'ada@example.com', username: 'ab', age: 28},
        {id: '550e8400-e29b-41d4-a716-446655440000', email: 'ada@example.com', username: 'ada', age: 12},
      ],
    }),
  },
  bounded_numbers: {
    getSamples: () => ({
      valid: [
        {score: 95, ratio: 0.5, count: 10},
        {score: 0, ratio: 1, count: 1},
      ],
      invalid: [
        {score: 101, ratio: 0.5, count: 10},
        {score: 50, ratio: -0.1, count: 10},
        {score: 50, ratio: 0.5, count: 1.5},
      ],
    }),
  },
} satisfies Record<string, SharedParseCase>;
