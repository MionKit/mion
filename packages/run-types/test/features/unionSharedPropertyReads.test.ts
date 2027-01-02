// A property shared by all members of a union is checked once, counted by the keys a call reads.
import {afterEach, describe, expect, it, vi} from 'vitest';
import {createGetValidationErrorsFn, createJsonEncoderFn, createJsonParseFn, createValidateFn} from '@mionjs/run-types';
import {countJsonReads, counted, readsOf} from '../util/countedReads.ts';

type ReadStep = {next?: ReadStep; op: string} | {next?: ReadStep; amount: number};
type ReadRequired = {next: ReadRequired | null; op: string} | {next?: ReadRequired | null; amount: number};
type ReadList = {next?: ReadList[]; op: string} | {next?: ReadList[]; amount: number};
type ReadInside = {next: {item?: ReadInside}; op: string} | {next: {item?: ReadInside}; amount: number};
interface ReadOp {
  next?: ReadNamed;
  op: string;
}
interface ReadAmount {
  next?: ReadNamed;
  amount: number;
}
type ReadNamed = ReadOp | ReadAmount;

// Each row holds the keys of both members, so every parser builds both.
const rows = [
  {
    name: 'one property',
    hold: (next: object) => ({next, op: 'a', amount: 1}),
    bottom: {amount: 1},
    encode: createJsonEncoderFn<ReadStep>(undefined, {strategy: 'compact'}),
    checks: {
      validate: createValidateFn<ReadStep>(),
      strict: createValidateFn<ReadStep>(undefined, {checkUnknowns: true}),
      members: createValidateFn<ReadStep>(undefined, {checkUnionUnknowns: true}),
      errors: createGetValidationErrorsFn<ReadStep>(),
    },
    parsers: {
      clone: createJsonParseFn<ReadStep>(),
      mutate: createJsonParseFn<ReadStep>(undefined, {strategy: 'mutate'}),
      compact: createJsonParseFn<ReadStep>(undefined, {strategy: 'compact'}),
    },
  },
  {
    name: 'required in one member',
    hold: (next: object) => ({next, op: 'a', amount: 1}),
    bottom: {next: null, amount: 1},
    encode: createJsonEncoderFn<ReadRequired>(undefined, {strategy: 'compact'}),
    checks: {validate: createValidateFn<ReadRequired>()},
    parsers: {
      clone: createJsonParseFn<ReadRequired>(),
      mutate: createJsonParseFn<ReadRequired>(undefined, {strategy: 'mutate'}),
      compact: createJsonParseFn<ReadRequired>(undefined, {strategy: 'compact'}),
    },
  },
  {
    name: 'a list',
    hold: (next: object) => ({next: [next], op: 'a', amount: 1}),
    bottom: {amount: 1},
    encode: createJsonEncoderFn<ReadList>(undefined, {strategy: 'compact'}),
    checks: {validate: createValidateFn<ReadList>()},
    parsers: {
      clone: createJsonParseFn<ReadList>(),
      mutate: createJsonParseFn<ReadList>(undefined, {strategy: 'mutate'}),
      compact: createJsonParseFn<ReadList>(undefined, {strategy: 'compact'}),
    },
  },
  {
    name: 'an object',
    hold: (item: object) => ({next: {item}, op: 'a', amount: 1}),
    bottom: {next: {}, amount: 1},
    encode: createJsonEncoderFn<ReadInside>(undefined, {strategy: 'compact'}),
    checks: {validate: createValidateFn<ReadInside>()},
    parsers: {
      clone: createJsonParseFn<ReadInside>(),
      mutate: createJsonParseFn<ReadInside>(undefined, {strategy: 'mutate'}),
      compact: createJsonParseFn<ReadInside>(undefined, {strategy: 'compact'}),
    },
  },
  {
    name: 'named members with a function of their own',
    hold: (next: object) => ({next, op: 'a', amount: 1}),
    bottom: {amount: 1},
    encode: createJsonEncoderFn<ReadNamed>(undefined, {strategy: 'compact'}),
    checks: {op: createValidateFn<ReadOp>(), validate: createValidateFn<ReadNamed>()},
    parsers: {
      clone: createJsonParseFn<ReadNamed>(),
      mutate: createJsonParseFn<ReadNamed>(undefined, {strategy: 'mutate'}),
      compact: createJsonParseFn<ReadNamed>(undefined, {strategy: 'compact'}),
    },
  },
];

// expectFewReads compares the reads of a small value with those of a bigger one.
function expectFewReads(name: string, readsAt: (holders: number) => number) {
  const few = readsAt(4);
  expect(few, name).toBeGreaterThan(0);
  expect(readsAt(8), `${name}: ${few} reads for the small one`).toBeLessThanOrEqual(few * 4.2);
}

afterEach(() => vi.restoreAllMocks());

describe.each(rows)('$name', ({hold, bottom, encode, checks, parsers}) => {
  const nested = (holders: number, last: object): any => (holders === 0 ? last : hold(nested(holders - 1, last)));

  for (const [what, last] of Object.entries({
    'the last value fits': bottom,
    'the last value is wrong': {...bottom, amount: 'x'},
    'the last value has an unknown key': {...bottom, more: 1},
  })) {
    it(what, () => {
      for (const [name, check] of Object.entries(checks)) {
        // `strict` and `members` refuse the keys of two members at once, and a validator of one member asks for its key.
        const fits = (name === 'validate' || name === 'errors') && what !== 'the last value is wrong';
        const ask = (value: unknown) => {
          const answer = check(value);
          if (name === 'validate') expect(answer).toBe(fits);
          if (name === 'errors') expect(answer).toHaveLength(fits ? 0 : 1);
        };
        expectFewReads(name, (holders) => readsOf(() => ask(counted(nested(holders, last))), false));
        // With the second member's keys alone, the first is always refused.
        expectFewReads(`${name}, second member`, (holders) => {
          const text = JSON.stringify(nested(holders, last)).replaceAll('"op":"a",', '');
          const value = counted(JSON.parse(text));
          return readsOf(() => ask(value), false);
        });
      }
      for (const [name, parse] of Object.entries(parsers)) {
        if (name === 'compact' && what !== 'the last value fits') continue;
        expectFewReads(`parse ${name}`, (holders) => {
          const value = nested(holders, last);
          const wire = name === 'compact' ? (encode as (value: unknown) => string)(value) : JSON.stringify(value);
          countJsonReads();
          const reads = readsOf(() => parse(wire), what === 'the last value is wrong');
          vi.restoreAllMocks();
          return reads;
        });
      }
    });
  }
});
