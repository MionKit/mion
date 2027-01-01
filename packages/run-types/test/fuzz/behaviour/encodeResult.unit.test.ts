import {describe, expect, it, vi} from 'vitest';
import {parseError} from '../../../src/runtypes/parseError.ts';
import {CircularReferenceError} from '../../../src/runtypes/circular.ts';
import {withSeededRandom} from '../core/seededRng.ts';
import {randomJunk} from '../value/fuzzRunner.ts';
import {encodeInput, encodeInputAfter, encodeOutcome, isEngineError} from './encodeResult.ts';

const returned = (value: unknown, input?: unknown) => encodeOutcome({returned: value}, encodeInput(input).identities);
const threw = (err: unknown) => encodeOutcome({threw: err}, new Map());

class EncodedPoint {
  x = 1;
}
class EncodedPoint3 extends EncodedPoint {}

const hole = (): unknown[] => {
  const items: unknown[] = [1, 2];
  delete items[0];
  return items;
};
const hidden = (enumerable: boolean): object =>
  Object.defineProperty({}, 'a', {value: 1, enumerable, writable: true, configurable: true});
const readonlyKey = (): object =>
  Object.defineProperty({}, 'a', {value: 1, enumerable: true, writable: false, configurable: true});
const accessor = (): object => Object.defineProperty({}, 'a', {get: () => 1, enumerable: true, configurable: true});
const shared = (): unknown[] => {
  const item = {a: 1};
  return [item, item];
};
const cycle = (): unknown => {
  const node: Record<string, unknown> = {};
  node.next = node;
  return node;
};
const lastIndexAt = (index: number): RegExp => {
  const regexp = /a/g;
  regexp.lastIndex = index;
  return regexp;
};
const pathError = (path: string): Error => parseError('string', path, 'number');

describe('encodeResult: a caller could tell these apart', () => {
  it.each<[string, unknown, unknown]>([
    ['0 and -0', 0, -0],
    ['NaN and undefined', NaN, undefined],
    ['null and undefined', null, undefined],
    ['1 and "1"', 1, '1'],
    ['1n and 1', 1n, 1],
    ['a symbol and a registered one', Symbol('a'), Symbol.for('a')],
    ['a symbol with no name and an empty one', Symbol(), Symbol('')],
    ['a missing key and undefined', {}, {a: undefined}],
    ['key order', {a: 1, b: 2}, {b: 2, a: 1}],
    ['a hole and undefined', hole(), [undefined, 2]],
    ['an own and an inherited key', {a: 1}, Object.create({a: 1})],
    ['two inherited values', Object.create({a: 1}), Object.create({a: 2})],
    ['enumerable or not', hidden(true), hidden(false)],
    ['writable or not', {a: 1}, readonlyKey()],
    ['an accessor and a value', {a: 1}, accessor()],
    ['no prototype and a plain object', Object.create(null), {}],
    ['a symbol key', {}, {[Symbol('a')]: 1}],
    ['an own __proto__ key', JSON.parse('{"__proto__":{}}'), {}],
    ['an array and an object', [], {length: 0}],
    ['a named key on an array', [1], Object.assign([1], {a: 1})],
    [
      'Map order',
      new Map([
        [1, 1],
        [2, 2],
      ]),
      new Map([
        [2, 2],
        [1, 1],
      ]),
    ],
    ['a Map entry and a Set item', new Map([[1, 2]]), new Set([1, 2])],
    ['Set order', new Set([1, 2]), new Set([2, 1])],
    ['an invalid Date', new Date(NaN), new Date(0)],
    ['a real Map and an object with its prototype', new Map(), Object.create(Map.prototype)],
    ['two URLs', new URL('http://a.b/'), new URL('http://a.c/')],
    ['RegExp flags', /a/g, /a/],
    ['RegExp lastIndex', lastIndexAt(0), lastIndexAt(1)],
    ['two Temporal dates', Temporal.PlainDate.from('2024-01-01'), Temporal.PlainDate.from('2024-01-02')],
    ['a Temporal date and its text', Temporal.PlainDate.from('2024-01-01'), '2024-01-01'],
    ['1 second and 1000 milliseconds', Temporal.Duration.from({seconds: 1}), Temporal.Duration.from({milliseconds: 1000})],
    ['bytes', new Uint8Array([1]), new Uint8Array([2])],
    ['two views of the same bytes', new Uint8Array([1]), new Int8Array([1])],
    ['a buffer and a shared one', new ArrayBuffer(2), new SharedArrayBuffer(2)],
    ['a shared part and two copies', shared(), [{a: 1}, {a: 1}]],
    ['a cycle and an unrolled copy', cycle(), {next: {next: {}}}],
    ['a class and a plain object', new EncodedPoint(), {x: 1}],
    ['a class and its subclass', new EncodedPoint(), new EncodedPoint3()],
    ['a path number and its text', [{path: [0], expected: 'string'}], [{path: ['0'], expected: 'string'}]],
  ])('%s', (_name, left, right) => {
    expect(returned(left)).not.toBe(returned(right));
    // The input is encoded by the same rules, so a call that swaps one for the other shows there too.
    expect(encodeInput({value: left}).text).not.toBe(encodeInput({value: right}).text);
  });

  it('the input object returned, and an equal copy of it', () => {
    const input = {a: {b: 1}};
    expect(returned(input, input)).not.toBe(returned({a: {b: 1}}, input));
    expect(returned({a: input.a}, input)).not.toBe(returned({a: {b: 1}}, input));
  });

  it('a value returned and the same value thrown', () => {
    expect(returned('a')).not.toBe(threw('a'));
  });

  it.each<[string, unknown, unknown]>([
    ['two messages', new Error('a'), new Error('b')],
    ['two causes', new Error('a', {cause: 1}), new Error('a', {cause: 2})],
    ['two parse error paths', pathError('$.a'), pathError('$.b')],
    ['two circular paths', new CircularReferenceError(['a']), new CircularReferenceError(['b'])],
    ['two engine classes', new TypeError('a'), new RangeError('a')],
    ['a controlled message on an engine class', new TypeError('[json-root-dropped] a'), new TypeError('[json-root-dropped] b')],
    ['an error and its class', new Error('a'), new TypeError('a')],
  ])('errors: %s', (_name, left, right) => {
    expect(threw(left)).not.toBe(threw(right));
  });
});

describe('encodeResult: these are the same', () => {
  it('two engine errors that quote different local names', () => {
    expect(threw(new TypeError('v0.map is not a function'))).toBe(threw(new TypeError('value.map is not a function')));
    expect(isEngineError(new TypeError('v0.map is not a function'))).toBe(true);
    expect(isEngineError(new Error('v0.map is not a function'))).toBe(false);
  });

  it('one error thrown from two places', () => {
    const make = (): Error => new Error('a');
    const elsewhere = (): Error => make();
    expect(threw(make())).toBe(threw(elsewhere()));
  });

  it('the values two processes build from one seed', () => {
    // One process starts later than the other.
    const at = (now: number) => {
      vi.useFakeTimers({now});
      return Array.from({length: 200}, (_, seed) => encodeInput(withSeededRandom(seed, () => randomJunk(0))).text);
    };
    try {
      expect(at(1)).toEqual(at(1_000_000));
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('encodeResult: the input after a call', () => {
  const build = () => ({list: [{a: 1}, {a: 2}], when: new Date(0)});

  it('reads the same when nothing changed', () => {
    for (const input of [build(), shared(), cycle(), Object.create({a: 1})]) {
      const before = encodeInput(input);
      expect(encodeInputAfter(input, before.identities)).toBe(before.text);
    }
  });

  it.each<[string, (input: ReturnType<typeof build>) => void]>([
    ['a changed value', (input) => (input.list[0]!.a = 3)],
    ['a deleted key', (input) => delete (input as Partial<typeof input>).when],
    ['a part replaced by an equal copy', (input) => (input.list[0] = {a: 1})],
  ])('shows %s', (_name, change) => {
    const input = build();
    const before = encodeInput(input);
    change(input);
    expect(encodeInputAfter(input, before.identities)).not.toBe(before.text);
  });

  it('shows two equal looking parts swapped', () => {
    const input = [{a: 1}, {a: 1}];
    const before = encodeInput(input);
    input.reverse();
    expect(encodeInputAfter(input, before.identities)).not.toBe(before.text);
  });

  it('writes an object with more keys than the engine lists as such', () => {
    const tooLarge = new Proxy({} as object, {
      ownKeys: () => {
        throw new RangeError('Too many properties to enumerate');
      },
    });
    expect(encodeInput([tooLarge, 1]).text).toContain('more keys than the engine lists');
  });
});
