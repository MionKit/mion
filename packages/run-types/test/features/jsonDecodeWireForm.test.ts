// Pins that the JSON restore arms rebuild a value ONLY from its wire form: the engine coerces (`new Date(null)` is
// the epoch, `BigInt(true)` is 1n, `new Set(null)` an empty set), so anything else is left for validate to refuse.
// A bigint travels only as its digit string. Seed-free repros of the secjson fuzz lane (wrong-type matrix, `date.nan`).

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createValidateFn} from '@mionjs/run-types';

interface Wire {
  when: Date;
  big: bigint;
  tags: Set<string>;
  lookup: Map<string, number>;
  instant: Temporal.Instant;
}

const valid = {
  when: '2024-01-01T00:00:00.000Z',
  big: '12345678901234567890',
  tags: ['a'],
  lookup: [['k', 1]],
  instant: '1970-01-01T00:00:00Z',
};

describe('JSON restore arms rebuild only from the wire form', () => {
  const validate = createValidateFn<Wire>();
  const decoders = [
    createJsonDecoderFn<Wire>(undefined, {strategy: 'clone'}),
    createJsonDecoderFn<Wire>(undefined, {strategy: 'mutate'}),
  ];

  const cases: Array<[keyof Wire, unknown]> = [
    ['when', null],
    ['when', 0],
    ['when', true],
    ['when', 1704067200000],
    ['big', true],
    ['big', 1.5],
    ['big', 42],
    ['tags', null],
    ['tags', {}],
    ['tags', 'a'],
    ['lookup', null],
    ['lookup', {k: 1}],
    ['instant', 0],
    ['instant', null],
  ];

  for (const [field, wrong] of cases) {
    it(`${String(field)} = ${JSON.stringify(wrong)} never becomes a valid value`, () => {
      const body = {...valid, [field]: wrong};
      for (const decode of decoders) {
        let value: unknown;
        try {
          value = decode(JSON.stringify(body));
        } catch {
          continue; // a throw is a refusal too
        }
        expect(validate(value)).toBe(false);
      }
    });
  }

  it('the compact decoder leaves a non-array where an object goes, instead of rebuilding an empty one', () => {
    // Every prop optional: an empty object validates, so a bare number that
    // used to rebuild as `{}` slipped through as a valid value.
    interface AllOptional {
      a?: number;
      b?: string;
    }
    interface Holder {
      o: AllOptional;
    }
    const compact = createJsonDecoderFn<Holder>(undefined, {strategy: 'compact'});
    const validateHolder = createValidateFn<Holder>();
    expect(validateHolder(compact('[[1,"x"]]'))).toBe(true);
    for (const junk of ['[12345]', '[true]', '["x"]', '[null]']) {
      let value: unknown;
      try {
        value = compact(junk);
      } catch {
        continue;
      }
      expect(validateHolder(value), junk).toBe(false);
    }
  });

  // The placeholder maps to absent BEFORE any constructor runs; a foreign marker is left for validate to refuse.
  it('the compact decoder maps only its own placeholder to absent', () => {
    const optionalDate = createJsonDecoderFn<{when?: Date}>(undefined, {strategy: 'compact'});
    const validateOptionalDate = createValidateFn<{when?: Date}>();
    expect(optionalDate('[0]')).toEqual({});
    expect(validateOptionalDate(optionalDate('[null]'))).toBe(false);

    const requiredString = createJsonDecoderFn<{s: string}>(undefined, {strategy: 'compact'});
    expect(createValidateFn<{s: string}>()(requiredString('[0]'))).toBe(false);

    type Merged = {k: 'a'; when?: Date} | {k: 'b'; n: number};
    const merged = createJsonDecoderFn<Merged>(undefined, {strategy: 'compact'});
    const validateMerged = createValidateFn<Merged>();
    expect(merged('["a",0,null]')).toEqual({k: 'a'});
    expect(validateMerged(merged('["a",null,null]'))).toBe(false);
    expect(validateMerged(merged('["a",1704067200000,null]'))).toBe(false);
  });

  it('the wire form still restores', () => {
    const value = decoders[1](JSON.stringify(valid));
    expect(value.when).toBeInstanceOf(Date);
    expect(value.big).toBe(12345678901234567890n);
    expect(value.tags).toEqual(new Set(['a']));
    expect(value.lookup.get('k')).toBe(1);
    expect(value.instant.epochMilliseconds).toBe(0);
  });
});

// A JSON number in a bigint slot is refused wherever the slot sits: past 2^53 `JSON.parse` already rounded it.
describe('a bigint decodes only from its digit string', () => {
  const numbers = [42, 2 ** 53 + 2, -7, 1.5];
  type Shapes = {
    root: bigint;
    member: {big: bigint};
    item: bigint[];
    tuple: [string, bigint];
    mapKey: Map<bigint, string>;
    mapValue: Map<string, bigint>;
    setItem: Set<bigint>;
    unionArm: bigint | boolean;
  };
  const wrap: {[K in keyof Shapes]: (wire: unknown) => unknown} = {
    root: (wire) => wire,
    member: (wire) => ({big: wire}),
    item: (wire) => [wire],
    tuple: (wire) => ['a', wire],
    mapKey: (wire) => [[wire, 'a']],
    mapValue: (wire) => [['a', wire]],
    setItem: (wire) => [wire],
    unionArm: (wire) => [0, wire],
  };
  const samples: Shapes = {
    root: 1n,
    member: {big: 1n},
    item: [1n],
    tuple: ['a', 1n],
    mapKey: new Map([[1n, 'a']]),
    mapValue: new Map([['a', 1n]]),
    setItem: new Set([1n]),
    unionArm: 1n,
  };
  // Static and value call shapes, each in clone and mutate.
  const pipelines: {[K in keyof Shapes]: {validate: (v: unknown) => boolean; decoders: Array<(s: string) => unknown>}} = {
    root: {
      validate: createValidateFn<bigint>(),
      decoders: [
        createJsonDecoderFn<bigint>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<bigint>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn(samples.root, {strategy: 'clone'}),
        createJsonDecoderFn(samples.root, {strategy: 'mutate'}),
      ],
    },
    member: {
      validate: createValidateFn<{big: bigint}>(),
      decoders: [
        createJsonDecoderFn<{big: bigint}>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<{big: bigint}>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn(samples.member, {strategy: 'clone'}),
        createJsonDecoderFn(samples.member, {strategy: 'mutate'}),
      ],
    },
    item: {
      validate: createValidateFn<bigint[]>(),
      decoders: [
        createJsonDecoderFn<bigint[]>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<bigint[]>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn(samples.item, {strategy: 'clone'}),
        createJsonDecoderFn(samples.item, {strategy: 'mutate'}),
      ],
    },
    tuple: {
      validate: createValidateFn<[string, bigint]>(),
      decoders: [
        createJsonDecoderFn<[string, bigint]>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<[string, bigint]>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn(samples.tuple, {strategy: 'clone'}),
        createJsonDecoderFn(samples.tuple, {strategy: 'mutate'}),
      ],
    },
    mapKey: {
      validate: createValidateFn<Map<bigint, string>>(),
      decoders: [
        createJsonDecoderFn<Map<bigint, string>>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<Map<bigint, string>>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn(samples.mapKey, {strategy: 'clone'}),
        createJsonDecoderFn(samples.mapKey, {strategy: 'mutate'}),
      ],
    },
    mapValue: {
      validate: createValidateFn<Map<string, bigint>>(),
      decoders: [
        createJsonDecoderFn<Map<string, bigint>>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<Map<string, bigint>>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn(samples.mapValue, {strategy: 'clone'}),
        createJsonDecoderFn(samples.mapValue, {strategy: 'mutate'}),
      ],
    },
    setItem: {
      validate: createValidateFn<Set<bigint>>(),
      decoders: [
        createJsonDecoderFn<Set<bigint>>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<Set<bigint>>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn(samples.setItem, {strategy: 'clone'}),
        createJsonDecoderFn(samples.setItem, {strategy: 'mutate'}),
      ],
    },
    unionArm: {
      validate: createValidateFn<bigint | boolean>(),
      decoders: [
        createJsonDecoderFn<bigint | boolean>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<bigint | boolean>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn(samples.unionArm, {strategy: 'clone'}),
        createJsonDecoderFn(samples.unionArm, {strategy: 'mutate'}),
      ],
    },
  };

  for (const position of Object.keys(pipelines) as Array<keyof Shapes>) {
    const {validate, decoders} = pipelines[position];
    for (const number of numbers) {
      it(`${position}: the number ${number} is refused`, () => {
        const text = JSON.stringify(wrap[position](number));
        for (const decode of decoders) {
          let value: unknown;
          try {
            value = decode(text);
          } catch {
            continue;
          }
          expect(validate(value)).toBe(false);
        }
      });
    }
    it(`${position}: a digit string past 2^64 round trips exactly`, () => {
      const digits = '18446744073709551617';
      for (const decode of decoders) {
        const value = decode(JSON.stringify(wrap[position](digits)));
        expect(validate(value)).toBe(true);
        expect(
          JSON.stringify(value, (_key, item) =>
            typeof item === 'bigint' ? `${item}n` : item instanceof Map || item instanceof Set ? [...item] : item
          )
        ).toContain('18446744073709551617n');
      }
    });
  }
});

// A bigint literal slot reads only its own digit string: a JSON number never becomes the literal.
describe('a bigint literal decodes only from its digit string', () => {
  const sample: {big: 5n} = {big: 5n};
  const validate = createValidateFn<{big: 5n}>();
  const decoders = [
    createJsonDecoderFn<{big: 5n}>(undefined, {strategy: 'clone'}),
    createJsonDecoderFn<{big: 5n}>(undefined, {strategy: 'mutate'}),
    createJsonDecoderFn(sample, {strategy: 'clone'}),
    createJsonDecoderFn(sample, {strategy: 'mutate'}),
  ];
  for (const number of [5, 42, 2 ** 53 + 2]) {
    it(`the number ${number} is refused`, () => {
      for (const decode of decoders) {
        let value: unknown;
        try {
          value = decode(JSON.stringify({big: number}));
        } catch {
          continue;
        }
        expect(validate(value)).toBe(false);
      }
    });
  }
  it("the digit string '5' decodes to 5n", () => {
    for (const decode of decoders) expect(decode('{"big":"5"}')).toEqual({big: 5n});
  });
});
