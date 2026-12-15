// Pins the decoder contract for WELL-SHAPED wire with bad content (`"12x"` for a bigint): it throws or yields a value
// validate refuses, and nesting past the engine stack makes validate throw RangeError promptly. Clone's typed wire
// throws a parse error where mutate leaves it for validate (jsonDecodeWireForm.test.ts pins the arms).

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createValidateFn, isParseValidationError} from '@mionjs/run-types';

interface Wire {
  big: bigint;
  when: Date;
  instant: Temporal.Instant;
  day: Temporal.PlainDate;
  tags: Set<string>;
  lookup: Map<string, number>;
  either: Date | bigint;
  box?: Wire;
}

// The valid wire comes from the encoder itself, so the Date pair carries whatever member index the build assigned.
const encode = createJsonEncoderFn<Wire>();
const valid = JSON.parse(
  encode({
    big: 42n,
    when: new Date('2024-01-01T00:00:00.000Z'),
    instant: Temporal.Instant.from('1970-01-01T00:00:00Z'),
    day: Temporal.PlainDate.from('2024-02-29'),
    tags: new Set(['a']),
    lookup: new Map([['k', 1]]),
    either: new Date('2024-01-01T00:00:00.000Z'),
  }) as string
) as Record<string, unknown>;
const dateIndex = (valid.either as [number, string])[0];
const otherIndex = dateIndex === 0 ? 1 : 0;

const validate = createValidateFn<Wire>();
const decoders = {
  clone: createJsonDecoderFn<Wire>(undefined, {strategy: 'clone'}),
  mutate: createJsonDecoderFn<Wire>(undefined, {strategy: 'mutate'}),
};

// [field, bad content, what a plain decoder does with it]; 'clone-refuses': a parse error from clone, validate's from mutate
const cases: Array<[keyof Wire, unknown, 'throws' | 'validate-refuses' | 'clone-refuses']> = [
  // BigInt('') is 0n, ' 42 ' and '0x1f' parse, '1e3' throws: only the decimal string converts, never a JSON number.
  ['big', '12x', 'clone-refuses'],
  ['big', 1.5, 'clone-refuses'],
  ['big', '', 'clone-refuses'],
  ['big', ' 42 ', 'clone-refuses'],
  ['big', '0x1f', 'clone-refuses'],
  ['big', '1e3', 'clone-refuses'],
  ['when', 'garbage', 'validate-refuses'],
  ['when', '', 'validate-refuses'],
  ['instant', 'nope', 'throws'],
  ['instant', '2024-13-45T99:99:99Z', 'throws'],
  ['day', 'not-a-date', 'throws'],
  ['day', '2024-02-30', 'throws'],
  ['tags', [1, 2], 'validate-refuses'],
  ['lookup', [['k', 'v']], 'validate-refuses'],
  ['lookup', [[1]], 'clone-refuses'],
  // Date and bigint both write a string: one is bare, the other the pair; a value matching neither is left for validate.
  ['either', 'garbage', 'validate-refuses'],
  ['either', [dateIndex, 'garbage'], 'validate-refuses'],
  ['either', [otherIndex, 'garbage'], 'throws'],
  ['either', null, 'validate-refuses'],
  ['either', [9, '1'], 'throws'],
];

describe('a well-shaped wire value with bad content', () => {
  it('the valid wire round-trips and validates', () => {
    for (const decode of Object.values(decoders)) expect(validate(decode(JSON.stringify(valid)))).toBe(true);
  });

  for (const [field, bad, outcome] of cases) {
    const body = () => ({...structuredClone(valid), [field]: bad});

    it(`${field} = ${JSON.stringify(bad)}: no plain decoder returns a value validate accepts`, () => {
      for (const [name, decode] of Object.entries(decoders)) {
        let value: unknown;
        let threw = false;
        try {
          value = decode(JSON.stringify(body()));
        } catch (err) {
          threw = true;
          if (outcome === 'clone-refuses')
            expect(isParseValidationError(err), `${name} decoder should throw a parse error`).toBe(true);
        }
        if (outcome === 'throws' || (outcome === 'clone-refuses' && name === 'clone')) {
          expect(threw, `${name} decoder should throw`).toBe(true);
          continue;
        }
        expect(threw, `${name} decoder should leave the value for validate`).toBe(false);
        expect(validate(value), `${name} decoder output must not validate`).toBe(false);
      }
    });
  }
});

describe('nesting deeper than the engine stack', () => {
  interface Chain {
    n: number;
    next?: Chain;
  }
  const validateChain = createValidateFn<Chain>();

  function deepChain(depth: number): Chain {
    const root: Chain = {n: 0};
    let cursor = root;
    for (let i = 1; i < depth; i++) {
      const next: Chain = {n: i};
      cursor.next = next;
      cursor = next;
    }
    return root;
  }

  it('a shallow chain validates', () => {
    expect(validateChain(deepChain(100))).toBe(true);
  });

  it('validate throws RangeError rather than hanging', () => {
    expect(() => validateChain(deepChain(500_000))).toThrow(RangeError);
  });
});
