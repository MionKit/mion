// A mapped type that copies a built-in whole is the built-in, in every function.
import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonSchemaFn,
  createParseFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';

type DeepReadonly<T> = {readonly [K in keyof T]: DeepReadonly<T[K]>};
type DeepFrozen<T> = T extends (...args: never[]) => unknown
  ? T
  : T extends object
    ? {readonly [K in keyof T]: DeepFrozen<T[K]>}
    : T;

interface Trip {
  day: Date;
  stops: Map<string, Date>;
  tags: Set<string>;
  when: Date | null;
}
interface ReadonlyTrip {
  readonly day: Readonly<Date>;
  readonly stops: Readonly<Map<string, Date>>;
  readonly tags: Readonly<Set<string>>;
  readonly when: Readonly<Date> | null;
}

const DATE = '"1970-01-01T00:00:00.000Z"';
const tripText = `{"day":${DATE},"stops":[["a",${DATE}]],"tags":["x"],"when":null}`;
const makeTrip = (): Trip => ({
  day: new Date(0),
  stops: new Map([['a', new Date(0)]]),
  tags: new Set(['x']),
  when: null,
});

describe('a readonly built-in', () => {
  const trip = makeTrip();

  it('has the id of the built-in, in both call shapes', () => {
    expect(getRunTypeId<ReadonlyTrip>()).toBe(getRunTypeId<Readonly<Trip>>());
    expect(getRunTypeId(trip as ReadonlyTrip)).toBe(getRunTypeId<ReadonlyTrip>());
    expect(getRunTypeId<DeepReadonly<Trip>>()).toBe(getRunTypeId<ReadonlyTrip>());
    expect(getRunTypeId<DeepFrozen<Trip>>()).toBe(getRunTypeId<ReadonlyTrip>());
  });

  it('validates as the built-in', () => {
    const isTrip = createValidateFn<ReadonlyTrip>();
    expect(isTrip(trip)).toBe(true);
    expect(createValidateFn(trip as ReadonlyTrip)(trip)).toBe(true);
    expect(isTrip({...trip, day: {}})).toBe(false);
    expect(isTrip({...trip, stops: new Map([['a', 1]])})).toBe(false);
    expect(isTrip({...trip, tags: {size: 1}})).toBe(false);
    expect(createGetValidationErrorsFn<ReadonlyTrip>()({...trip, when: 'x'})).toHaveLength(1);
    expect(createParseFn<ReadonlyTrip>()(JSON.parse(tripText))).toEqual(trip);
  });

  it('round trips through JSON', () => {
    const text = createJsonEncoderFn<ReadonlyTrip>()(trip);
    expect(text).toBe(tripText);
    expect(createJsonEncoderFn(trip as ReadonlyTrip)(trip)).toBe(tripText);
    expect(createJsonDecoderFn<ReadonlyTrip>()(tripText)).toEqual(trip);
    expect(createRemoveUnknownKeysFn<ReadonlyTrip>()(makeTrip())).toEqual(trip);
    expect(createJsonSchemaFn<Readonly<Date>>()({target: 'draft-2020-12'})).toEqual(
      createJsonSchemaFn<Date>()({target: 'draft-2020-12'})
    );
  });

  it('gives valid mocks', () => {
    const mock = createMockDataFn<ReadonlyTrip>();
    const isTrip = createValidateFn<ReadonlyTrip>();
    for (let index = 0; index < 20; index++) expect(isTrip(mock())).toBe(true);
  });
});

describe('other built-ins', () => {
  it('follows URL', () => {
    const link = {to: new URL('https://a.b/c')};
    expect(createValidateFn<{to: Readonly<URL>}>()(link)).toBe(true);
    expect(createValidateFn<{to: Readonly<URL>}>()({to: 'https://a.b/c'})).toBe(false);
    expect(createJsonEncoderFn<{to: Readonly<URL>}>()(link)).toBe('{"to":"https://a.b/c"}');
  });

  it('mocks a real URL', () => {
    expect(createMockDataFn<{to: Readonly<URL>}>()().to).toBeInstanceOf(URL);
  });

  it('follows Temporal', () => {
    const at = Temporal.PlainDate.from('2026-01-02');
    expect(createValidateFn<{at: Readonly<Temporal.PlainDate>}>()({at})).toBe(true);
    expect(createJsonEncoderFn<{at: Readonly<Temporal.PlainDate>}>()({at})).toBe('{"at":"2026-01-02"}');
  });

  it('keeps the options of a formatted list', () => {
    const isShort = createValidateFn<Readonly<TF.FormattedArray<string[], {maxItems: 1}>>>();
    expect(isShort(['a'])).toBe(true);
    expect(isShort(['a', 'b'])).toBe(false);
  });

  it('skips one that is not data', () => {
    const toJson = createJsonEncoderFn<{id: number; cause: Readonly<Error>}>();
    expect(toJson({id: 1, cause: new Error('b')})).toBe('{"id":1}');
  });
});

describe('Required and Partial', () => {
  it('reads Required as the built-in', () => {
    expect(getRunTypeId<Required<Date>>()).toBe(getRunTypeId<Date>());
    expect(createValidateFn<Required<Date>>()(new Date(0))).toBe(true);
  });

  it('checks a Partial as the whole built-in, once the error is lowered', () => {
    // @mion-downgrade-error data-partial-of-builtin
    const isDay = createValidateFn<Partial<Date>>();
    expect(isDay(new Date(0))).toBe(true);
    expect(isDay({})).toBe(false);
  });
});

describe('a mapped type that changes the members', () => {
  it('is an object with those members', () => {
    const isProblem = createValidateFn<Pick<Error, 'name' | 'message'>>();
    expect(isProblem({name: 'a', message: 'b'})).toBe(true);
    expect(isProblem({name: 'a'})).toBe(false);
    expect(createJsonEncoderFn<Pick<Error, 'name' | 'message'>>()(new Error('b'))).toBe('{"name":"Error","message":"b"}');
  });
});
