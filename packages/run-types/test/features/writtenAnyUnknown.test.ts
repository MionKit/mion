// A written any or unknown is data, kept for third-party types: every family accepts it at every position.

import {describe, expect, it} from 'vitest';
import {
  createValidateFn,
  createGetValidationErrorsFn,
  createJsonEncoderFn,
  createJsonDecoderFn,
  createRemoveUnknownKeysFn,
} from '@mionjs/run-types';

type Loose = {
  a: any;
  b?: unknown;
  list: unknown[];
  map: Map<string, any>;
  record: {[key: string]: unknown};
  either: any | number;
};

interface LooseFns {
  isValid: (value: unknown) => boolean;
  errors: (value: unknown) => unknown[];
  roundTrip: (value: Loose) => unknown;
  strip: (value: Loose) => unknown;
}

// JSON-safe values, so a round trip must give each one back.
const samples: Loose[] = [
  {a: 1, list: [], map: new Map(), record: {}, either: 2},
  {
    a: {deep: [1, 'x', null]},
    b: 'text',
    list: [1, 'x', {y: true}],
    map: new Map([['k', {v: 1}]]),
    record: {r: [1]},
    either: 'any',
  },
  {a: null, b: null, list: [null], map: new Map([['k', null]]), record: {r: false}, either: null},
];

function expectAccepted({isValid, errors, roundTrip, strip}: LooseFns) {
  for (const sample of samples) {
    expect(isValid(sample)).toBe(true);
    expect(errors(sample)).toEqual([]);
    expect(roundTrip(sample)).toEqual(sample);
    expect(strip(sample)).toEqual(sample);
  }
  expect(isValid({...samples[0], a: undefined})).toBe(true);
  const {a: _a, ...withoutA} = samples[0];
  expect(isValid(withoutA), 'a required any member still needs its key').toBe(false);
  expect(errors(withoutA)).not.toEqual([]);
}

describe('a written any or unknown is accepted at every position', () => {
  it('in every family (static)', () => {
    const encode = createJsonEncoderFn<Loose>();
    const decode = createJsonDecoderFn<Loose>();
    expectAccepted({
      isValid: createValidateFn<Loose>(),
      errors: createGetValidationErrorsFn<Loose>(),
      roundTrip: (value) => decode(JSON.parse(JSON.stringify(encode(value)))),
      strip: createRemoveUnknownKeysFn<Loose>(),
    });
  });

  it('in every family (value)', () => {
    const sample = samples[0];
    const encode = createJsonEncoderFn(sample);
    const decode = createJsonDecoderFn(sample);
    expectAccepted({
      isValid: createValidateFn(sample),
      errors: createGetValidationErrorsFn(sample),
      roundTrip: (value) => decode(JSON.parse(JSON.stringify(encode(value)))),
      strip: createRemoveUnknownKeysFn(sample),
    });
  });
});

type Part = {a: unknown; b: string};
type Nested = {o: Part; list: Part[]; map: Map<string, Part>; pair: [string, Part]};

// JSON.parse gives a value whose required `a` may be missing.
const read = (text: string): Part => JSON.parse(text);

function expectMissingStaysMissing(stripPart: (value: Part) => unknown, stripNested: (value: Nested) => unknown) {
  expect(JSON.stringify(stripPart(read('{"b":"x","z":1}')))).toBe('{"b":"x"}');
  expect(JSON.stringify(stripPart(read('{"a":1,"b":"x","z":1}')))).toBe('{"a":1,"b":"x"}');
  const out = stripNested({
    o: read('{"b":"x","z":1}'),
    list: [read('{"b":"y","z":1}'), read('{"a":1,"b":"y"}')],
    map: new Map([['k', read('{"b":"m","z":1}')]]),
    pair: ['p', read('{"b":"q","z":2}')],
  }) as Nested;
  expect(JSON.stringify(out.o)).toBe('{"b":"x"}');
  expect(JSON.stringify(out.list)).toBe('[{"b":"y"},{"a":1,"b":"y"}]');
  expect(JSON.stringify(out.pair)).toBe('["p",{"b":"q"}]');
  expect(JSON.stringify(Array.from(out.map.values()))).toBe('[{"b":"m"}]');
}

describe('removeUnknownKeys leaves a missing unknown key missing, in every place', () => {
  it('static', () => {
    expectMissingStaysMissing(createRemoveUnknownKeysFn<Part>(), createRemoveUnknownKeysFn<Nested>());
  });

  it('value', () => {
    const part: Part = {a: 1, b: 'x'};
    const nested: Nested = {o: part, list: [], map: new Map(), pair: ['p', part]};
    expectMissingStaysMissing(createRemoveUnknownKeysFn(part), createRemoveUnknownKeysFn(nested));
  });
});
