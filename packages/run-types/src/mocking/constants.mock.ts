// Default pools and option values, ported verbatim from the reference mocking/constants.mock.ts:
// bumping any of them is a deliberate divergence.

import type {MockOptions} from './mockTypes.ts';

export const mockRegExpsList: RegExp[] = [
  /abc/,
  /def/,
  /123/,
  /xyz/,
  /[\w]+/,
  /\d{3}-\d{3}-\d{4}/,
  /[A-Z]/,
  /[a-z]/,
  /\d+/,
  /\s+/,
  /^https:\/\/[\w.-]+\.[a-zA-Z]{2,}$/i,
  /\b[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}\b/i,
  /\b\d{2}\/\d{2}\/\d{4}\b/,
  /\b\d{1,2}:\d{2}\b/,
  /\b\d{1,2}:\d{2}:\d{2}\b/,
  /\b\d{1,2}\/\d{1,2}\/\d{2}\b/,
  /\b\d{1,2}\/\d{1,2}\/\d{4}\b/,
  /\b\d{1,2}:\d{2}:\d{2} [AP]M\b/,
  /\b\d{1,2}:\d{2} [AP]M\b/,
  /abc/gi,
  /['"]/,
  /\/(.*)\/(.*)?/,
  /\/\//,
  /`/,
  /\/\\\//,
];

export const stringCharSet = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890 .>?<~!@#$%^&*()_+-=[]{}|;:,';

// Fixed instant wherever a seeded mock would read the wall clock (`mockDate`'s default `maxDate`, the uuid v7
// timestamp, relative `now±P` bounds, the `any` list), so those mocks don't drift run to run.
// 2023-11-14T22:13:20Z is arbitrary, with no significance beyond being fixed.
export const SEEDED_NOW_MS = 1_700_000_000_000;

export const anyValuesList: unknown[] = [
  {},
  {hello: 'world'},
  [],
  [1, 3, 'hello'],
  'hello',
  1234,
  BigInt(1),
  true,
  false,
  null,
  undefined,
  Symbol('hello'),
  -124,
  0,
  124,
  0.1,
  -0.1,
  Infinity,
  NaN,
  new Date(SEEDED_NOW_MS),
  /abc/,
  new Map([
    ['zero', 0],
    ['one', 1],
    ['two', 2],
    ['three', 3],
    ['four', 4],
  ]),
  new Set(['zero', 1, 2, 3, 'four']),
];

export const mockObjectList: object[] = [
  {},
  {a: 1},
  {b: 2},
  {a: 1, b: 'hello'},
  {a: 1, b: 2, c: 3},
  {a: 'hello', b: 2, c: 'wold', d: 4},
];

export const defaultMockOptions: MockOptions = {
  anyValuesList,
  promiseTimeOut: 1,
  regexpList: mockRegExpsList,
  maxRandomStringLength: 100,
  stringCharSet,
  maxRandomItemsLength: 60,
  optionalProbability: 0.5,
  objectList: mockObjectList,
  maxStackDepth: 50,
  maxMockRecursion: 10,
  nonDataTypes: false,
  invalid: false,
  invalidLeafProbability: 0.85,
  // Undefined ⇒ native randomness; createMockDataFn builds the `MockRandom` instance per generation from `mock.seed`.
  seed: undefined,
};
