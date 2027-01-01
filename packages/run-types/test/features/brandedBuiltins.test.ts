// A brand on a built-in type, a list or a tuple: each keeps its rules in every function, and the brand is not checked.
import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createJsonSchemaFn,
  createParseFn,
  createPrepareForJsonFn,
  createRemoveUnknownKeysFn,
  createRestoreFromJsonFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

type Id = {__id?: 'Id'};
type Day = Date & Id;
type Scores = Map<string, number> & Id;
type Names = Set<string> & Id;
type Tags = string[] & Id;
type Pair = [string, number] & Id;
type Held = {day: Day; scores: Scores; names: Names; tags: Tags; pair: Pair};
type Plain = {day: Date; scores: Map<string, number>; names: Set<string>; tags: string[]; pair: [string, number]};
type Places = {
  lists: [Day[], Scores[], Names[], Tags[], Pair[]];
  byName: Record<string, Names>;
  unions: [Day | number, Scores | number, Names | number, Tags | number, Pair | number];
};

const day: Day = new Date(0);
const scores: Scores = new Map([['a', 1]]);
const names: Names = new Set(['x']);
const tags: Tags = ['t'];
const pair: Pair = ['p', 2];
const held: Held = {day, scores, names, tags, pair};
const places: Places = {
  lists: [[day], [scores], [names], [tags], [pair]],
  byName: {r: names},
  unions: [day, scores, names, tags, pair],
};
const DAY = '"1970-01-01T00:00:00.000Z"';
const heldText = `{"day":${DAY},"scores":[["a",1]],"names":["x"],"tags":["t"],"pair":["p",2]}`;

describe('a branded Date, Map, Set, list or tuple', () => {
  it('validates as its base type, in both call shapes', () => {
    const isHeld = createValidateFn<Held>();
    expect(isHeld(held)).toBe(true);
    expect(createValidateFn(held)(held)).toBe(true);
    expect(getRunTypeId(held)).toBe(getRunTypeId<Held>());
    expect(isHeld({...held, day: {__id: 'Id'}})).toBe(false);
    expect(isHeld({...held, day: new Date(NaN)})).toBe(false);
    expect(isHeld({...held, scores: new Map([['a', 'x']])})).toBe(false);
    expect(isHeld({...held, names: new Set([1])})).toBe(false);
    expect(isHeld({...held, tags: [1]})).toBe(false);
    expect(isHeld({...held, tags: {length: 0}})).toBe(false);
    expect(isHeld({...held, pair: ['p']})).toBe(false);
  });

  it('validates at the root too, in both call shapes', () => {
    expect(createValidateFn<Day>()(day)).toBe(true);
    expect(createValidateFn(day)(day)).toBe(true);
    expect(createValidateFn<Scores>()(scores)).toBe(true);
    expect(createValidateFn(scores)(scores)).toBe(true);
    expect(createValidateFn<Names>()(names)).toBe(true);
    expect(createValidateFn(names)(names)).toBe(true);
    expect(createValidateFn<Tags>()(tags)).toBe(true);
    expect(createValidateFn(tags)(tags)).toBe(true);
    expect(createValidateFn<Pair>()(pair)).toBe(true);
    expect(createValidateFn(pair)(pair)).toBe(true);
    expect(createValidateFn<Day>()({__id: 'Id'})).toBe(false);
  });

  it('gives the errors of its base type', () => {
    const wrong = {day: 1, scores: [], names: new Set([1]), tags: ['a', 2], pair: ['p', 'q']};
    const errors = createGetValidationErrorsFn<Held>()(wrong);
    expect(errors.length).toBe(5);
    expect(JSON.stringify(errors)).toBe(JSON.stringify(createGetValidationErrorsFn<Plain>()(wrong)));
  });

  it('round-trips through the JSON of its base type', () => {
    const text = createJsonEncoderFn<Held>()(held);
    expect(text).toBe(heldText);
    const back = createJsonDecoderFn<Held>()(heldText);
    expect(back).toEqual(held);
    expect(back!.day.getTime()).toBe(0);
    expect(back!.scores.get('a')).toBe(1);
    expect(createJsonParseFn<Held>()(heldText)).toEqual(held);
    expect(() => createJsonParseFn<Held>()(heldText.replace('["a",1]', '["a","x"]'))).toThrow();
    expect(createParseFn<Held>()(JSON.parse(heldText))).toEqual(held);
  });

  it('writes and reads the same with the compact strategy', () => {
    const compact = createJsonEncoderFn<Held>(undefined, {strategy: 'compact'})(held);
    expect(compact).toBe(createJsonEncoderFn<Plain>(undefined, {strategy: 'compact'})(held));
    expect(createJsonDecoderFn<Held>(undefined, {strategy: 'compact'})(compact!)).toEqual(held);
    expect(createValidateFn<Held>(undefined, {checkUnknowns: true})(held)).toBe(true);
    expect(createRestoreFromJsonFn<Held>()(JSON.parse(heldText))).toEqual(held);
  });

  it('is prepared for JSON in place', () => {
    expect(createJsonEncoderFn<Held>(undefined, {strategy: 'mutate'})({...held})).toBe(heldText);
    const prepared = createPrepareForJsonFn<Held>()({...held});
    expect(JSON.stringify(prepared)).toBe(heldText);
  });

  it('works inside a list, a record and a union', () => {
    expect(createValidateFn<Places>()(places)).toBe(true);
    expect(createValidateFn(places)(places)).toBe(true);
    expect(createValidateFn<Places>()({...places, lists: [[{}], [], [], [], []]})).toBe(false);
    expect(createValidateFn<Places>()({...places, unions: [1, 1, 1, 1, 'x']})).toBe(false);
    const text = createJsonEncoderFn<Places>()(places);
    expect(text).toBe(
      `{"lists":[[${DAY}],[[["a",1]]],[["x"]],[["t"]],[["p",2]]],"byName":{"r":["x"]},"unions":[${DAY},[["a",1]],["x"],["t"],["p",2]]}`
    );
    expect(createJsonDecoderFn<Places>()(text!)).toEqual(places);
  });

  it('works as the value of a record, with a required brand', () => {
    type Due = Date & {__b: 1};
    const dues: Record<string, Due> = {a: new Date(0) as Due};
    expect(createValidateFn<Record<string, Due>>()(dues)).toBe(true);
    expect(createValidateFn<Record<string, Due>>()({a: new Date(NaN)})).toBe(false);
    expect(createValidateFn<Record<string, Due>>()({a: 'x'})).toBe(false);
    expect(createJsonEncoderFn<Record<string, Due>>()(dues)).toBe(`{"a":${DAY}}`);
    expect(createRemoveUnknownKeysFn<Record<string, Due>>()(dues)).toEqual(dues);
  });

  it('keeps its value when unknown keys are removed', () => {
    const clean = createRemoveUnknownKeysFn<Held>()(held);
    expect(clean).toEqual(held);
    expect(clean.day.getTime()).toBe(0);
    expect(clean.names.has('x')).toBe(true);
  });

  it('mocks a real one', () => {
    const value = createMockDataFn<Held>()();
    expect(createValidateFn<Held>()(value)).toBe(true);
    expect(value.day instanceof Date).toBe(true);
    expect(value.scores instanceof Map).toBe(true);
    expect(value.names instanceof Set).toBe(true);
    expect(Array.isArray(value.tags)).toBe(true);
    expect(value.pair.length).toBe(2);
    expect(createValidateFn<Places>()(createMockDataFn<Places>()())).toBe(true);
  });

  it('has the JSON schema of its base type, the brand beside it', () => {
    const parts = JSON.stringify(createJsonSchemaFn<Held>()()).split(
      ',"tsMeta":[{"type":"object","properties":{"__id":{"const":"Id"}}}]'
    );
    expect(parts.length).toBe(6);
    expect(parts.join('')).toBe(JSON.stringify(createJsonSchemaFn<Plain>()()));
  });
});

const bare = {day: new Date(0)} as {day: Date & {__b: 1}};
const list3 = ['a'] as string[] as string[] & {length: 3};
const list0 = ['b'] as string[] as string[] & {0: 'a'};

describe('a brand itself', () => {
  it('never reaches the JSON, even when the value carries it', () => {
    type Carrier = {day: Date & {__b: 1}};
    const tagged = {day: Object.assign(new Date(0), {__b: 1})} as Carrier;
    expect(createValidateFn<Carrier>()(tagged)).toBe(true);
    expect(createJsonEncoderFn<Carrier>()(tagged)).toBe(`{"day":${DAY}}`);
    expect(createJsonEncoderFn(tagged)(tagged)).toBe(`{"day":${DAY}}`);
  });

  it('is not checked, required or not', () => {
    expect(createValidateFn<{day: Date & {__b: 1}}>()(bare)).toBe(true);
    expect(createValidateFn(bare)(bare)).toBe(true);
  });

  it('a literal member a list already has is a brand too', () => {
    expect(createValidateFn<string[] & {length: 3}>()(['a'])).toBe(true);
    expect(createValidateFn(list3)(list3)).toBe(true);
    expect(createJsonEncoderFn<string[] & {length: 3}>()(list3)).toBe('["a"]');
    expect(createValidateFn<string[] & {0: 'a'}>()(['b'])).toBe(true);
    expect(createValidateFn(list0)(list0)).toBe(true);
    expect(createJsonEncoderFn<string[] & {0: 'a'}>()(list0)).toBe('["b"]');
  });
});

describe('a branded URL', () => {
  it('follows URL', () => {
    type Link = {url: URL & Id};
    const link: Link = {url: new URL('https://mion.io/a')};
    expect(createValidateFn<Link>()(link)).toBe(true);
    expect(createValidateFn(link)(link)).toBe(true);
    expect(createValidateFn<Link>()({url: 'https://mion.io/a'})).toBe(false);
    expect(createJsonEncoderFn<Link>()(link)).toBe('{"url":"https://mion.io/a"}');
    expect(createJsonDecoderFn<Link>()('{"url":"https://mion.io/a"}')!.url.href).toBe('https://mion.io/a');
    expect(createValidateFn<Link['url'][]>()([link.url])).toBe(true);
    expect(createJsonEncoderFn<Link['url'] | number>()(link.url)).toBe('"https://mion.io/a"');
  });

  it('mocks a real URL', () => {
    expect(createMockDataFn<{url: URL & Id}>()().url instanceof URL).toBe(true);
  });
});

describe('a branded Temporal type', () => {
  it('follows its Temporal type', () => {
    type Due = {on: Temporal.PlainDate & Id};
    const due: Due = {on: Temporal.PlainDate.from('2026-01-02')};
    expect(createValidateFn<Due>()(due)).toBe(true);
    expect(createValidateFn(due)(due)).toBe(true);
    expect(createValidateFn<Due>()({on: '2026-01-02'})).toBe(false);
    expect(createJsonEncoderFn<Due>()(due)).toBe('{"on":"2026-01-02"}');
    expect(createJsonDecoderFn<Due>()('{"on":"2026-01-02"}')!.on.toString()).toBe('2026-01-02');
    expect(createValidateFn<Due['on'][]>()([due.on])).toBe(true);
    expect(createJsonEncoderFn<Due['on'] | number>()(due.on)).toBe('"2026-01-02"');
    expect(createMockDataFn<Due>()().on instanceof Temporal.PlainDate).toBe(true);
  });
});
