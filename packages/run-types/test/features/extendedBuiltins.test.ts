// `extends` of a built-in follows the rule of `&`; a class that extends one needs a registered serializer.
import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonSchemaFn,
  createParseFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {registerClassSerializer} from '@mionjs/run-types/runtime';

interface Day extends Date {
  readonly __brand: 'Day';
}
interface Scores extends Map<string, Date> {}
interface Names extends Set<string> {
  readonly __brand: 'Names';
}
interface Tags<Item> extends Array<Item> {
  readonly __brand: 'Tags';
}
type Id<Name> = {readonly __brand: Name};
type Held = {day: Day; scores: Scores; names: Names; tags: Tags<string>};
type Joined = {day: Date & Id<'Day'>; scores: Map<string, Date>; names: Set<string> & Id<'Names'>; tags: string[] & Id<'Tags'>};

const held = {day: new Date(0), scores: new Map([['a', new Date(0)]]), names: new Set(['x']), tags: ['t']} as unknown as Held;
const DATE = '"1970-01-01T00:00:00.000Z"';
const heldText = `{"day":${DATE},"scores":[["a",${DATE}]],"names":["x"],"tags":["t"]}`;

describe('an interface that extends a built-in and adds only a brand, or nothing', () => {
  it('is the type joined with `&`, in both call shapes', () => {
    expect(getRunTypeId<Held>()).toBe(getRunTypeId<Joined>());
    expect(getRunTypeId(held)).toBe(getRunTypeId<Held>());
    expect(getRunTypeId<Scores>()).toBe(getRunTypeId<Map<string, Date>>());
  });

  it('validates and parses as the built-in', () => {
    const isHeld = createValidateFn<Held>();
    expect(isHeld(held)).toBe(true);
    expect(createValidateFn(held)(held)).toBe(true);
    expect(isHeld({...held, day: {}})).toBe(false);
    expect(isHeld({...held, scores: new Map([['a', 1]])})).toBe(false);
    expect(createGetValidationErrorsFn<Held>()({...held, tags: [1]})).toHaveLength(1);
    expect(createParseFn<Held>()(JSON.parse(heldText))).toEqual(held);
  });

  it('round trips through JSON', () => {
    const text = createJsonEncoderFn<Held>()(held);
    expect(text).toBe(heldText);
    expect(createJsonEncoderFn(held)(held)).toBe(heldText);
    expect(createJsonDecoderFn<Held>()(heldText)).toEqual(held);
    expect(createJsonSchemaFn<Held>()({target: 'draft-2020-12'})).toEqual(
      createJsonSchemaFn<Joined>()({target: 'draft-2020-12'})
    );
  });

  it('gives valid mocks', () => {
    const mock = createMockDataFn<Held>();
    const isHeld = createValidateFn<Held>();
    for (let index = 0; index < 20; index++) expect(isHeld(mock())).toBe(true);
  });
});

class DatedLabel extends Date {
  constructor(
    time: number,
    public label: string
  ) {
    super(time);
  }
}
registerClassSerializer<DatedLabel, {at: number; label: string}>(DatedLabel, {
  serialize: (meeting) => ({at: meeting.getTime(), label: meeting.label}),
  deserialize: (wire) => new DatedLabel(wire.at, wire.label),
});

class PriceMap extends Map<string, number> {
  currency = 'eur';
}
// As a package does it in its compiled JavaScript: the build sees no registration.
const registerInAPackage = registerClassSerializer as unknown as (cls: unknown, handler: unknown, id: string) => void;
registerInAPackage(
  PriceMap,
  {
    serialize: (prices: PriceMap) => [...prices],
    deserialize: (wire: [string, number][]) => new PriceMap(wire),
  },
  'id-of-another-build'
);

describe('a class that extends a built-in', () => {
  it('keeps its own serializer', () => {
    const text = createJsonEncoderFn<DatedLabel>()(new DatedLabel(5, 'hi'));
    expect(text).toBe('{"at":5,"label":"hi"}');
    const back = createJsonDecoderFn<DatedLabel>()(text!) as DatedLabel;
    expect(back).toBeInstanceOf(DatedLabel);
    expect([back.getTime(), back.label]).toEqual([5, 'hi']);
  });

  it('uses the serializer a package registered, once the error is lowered', () => {
    // @mion-downgrade-error data-object-joined-with-builtin
    const toJson = createJsonEncoderFn<PriceMap>();
    // @mion-downgrade-error data-object-joined-with-builtin
    const fromJson = createJsonDecoderFn<{prices: PriceMap}>();
    expect(toJson(new PriceMap([['a', 1]]))).toBe('[["a",1]]');
    const back = fromJson('{"prices":[["a",1]]}') as {prices: PriceMap};
    expect(back.prices).toBeInstanceOf(PriceMap);
    expect(back.prices.get('a')).toBe(1);
  });
});
