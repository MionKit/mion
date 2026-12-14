// The others group, apart from wireTypesEveryNode.rows.ts: tuples, records, Map / Set, Date and an intersection, with
// their own strict scriptc pin. The kinds scriptc can not compile yet live in wireTypesEveryNodeJs.rows.ts.
import {createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
import {row, type WireRow} from './wireRow.ts';

export type FixedTuple = [string, bigint];
export type UndefinedSlotTuple = [undefined, string];
export type NamedTuple = [at: Date, count: number];
export type DateRecord = Record<string, Date>;
export type LiteralKeyRecord = Record<'a' | 'b', bigint>;
export type DateMap = Map<string, Date>;
export type MaybeKeyMap = Map<string | undefined, number>;
export type BigintSet = Set<bigint>;
// Keyed by its optional slot, which may hold null: `u` has no key on that wire and comes back as undefined.
export type KeyedUndefined = {s: string; u: undefined; a?: number | null | boolean};
export type DateIntersection = {a: string} & {b: Date};

export const otherRows: WireRow[] = [
  row<FixedTuple>({
    name: 'fixed tuple',
    json: {clone: ['["a","1"]'], compact: ['["a","1"]']},
    samples: (): FixedTuple[] => [['a', 1n]],
    ids: [getRunTypeId<FixedTuple>(), getRunTypeId(['a', 1n] as FixedTuple)],
    clone: [createPrepareForJsonFn<FixedTuple>(), createRestoreFromJsonFn<FixedTuple>()],
    compact: [
      createPrepareForJsonFn<FixedTuple>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<FixedTuple>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<UndefinedSlotTuple>({
    name: 'tuple with an undefined slot',
    json: {clone: ['[null,"x"]'], compact: ['[null,"x"]']},
    samples: (): UndefinedSlotTuple[] => [[undefined, 'x']],
    ids: [getRunTypeId<UndefinedSlotTuple>(), getRunTypeId([undefined, 'x'] as UndefinedSlotTuple)],
    clone: [createPrepareForJsonFn<UndefinedSlotTuple>(), createRestoreFromJsonFn<UndefinedSlotTuple>()],
    compact: [
      createPrepareForJsonFn<UndefinedSlotTuple>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UndefinedSlotTuple>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<NamedTuple>({
    name: 'named tuple',
    json: {clone: ['["1970-01-01T00:00:00.000Z",1]'], compact: ['["1970-01-01T00:00:00.000Z",1]']},
    samples: (): NamedTuple[] => [[new Date(0), 1]],
    ids: [getRunTypeId<NamedTuple>(), getRunTypeId([new Date(0), 1] as NamedTuple)],
    clone: [createPrepareForJsonFn<NamedTuple>(), createRestoreFromJsonFn<NamedTuple>()],
    compact: [
      createPrepareForJsonFn<NamedTuple>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<NamedTuple>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<DateRecord>({
    name: 'record of Dates',
    json: {clone: ['{}', '{"a":"1970-01-01T00:00:00.000Z"}'], compact: ['{}', '{"a":"1970-01-01T00:00:00.000Z"}']},
    samples: (): DateRecord[] => [{}, {a: new Date(0)}],
    ids: [getRunTypeId<DateRecord>(), getRunTypeId({} as DateRecord)],
    clone: [createPrepareForJsonFn<DateRecord>(), createRestoreFromJsonFn<DateRecord>()],
    compact: [
      createPrepareForJsonFn<DateRecord>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<DateRecord>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<LiteralKeyRecord>({
    name: 'record with literal keys',
    json: {clone: ['{"a":"1","b":"2"}'], compact: ['["1","2"]']},
    samples: (): LiteralKeyRecord[] => [{a: 1n, b: 2n}],
    ids: [getRunTypeId<LiteralKeyRecord>(), getRunTypeId({a: 1n, b: 2n} as LiteralKeyRecord)],
    clone: [createPrepareForJsonFn<LiteralKeyRecord>(), createRestoreFromJsonFn<LiteralKeyRecord>()],
    compact: [
      createPrepareForJsonFn<LiteralKeyRecord>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<LiteralKeyRecord>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<DateMap>({
    name: 'Map',
    json: {clone: ['[["k","1970-01-01T00:00:00.000Z"]]', '[]'], compact: ['[["k","1970-01-01T00:00:00.000Z"]]', '[]']},
    samples: (): DateMap[] => [new Map([['k', new Date(0)]]), new Map()],
    ids: [getRunTypeId<DateMap>(), getRunTypeId(new Map() as DateMap)],
    clone: [createPrepareForJsonFn<DateMap>(), createRestoreFromJsonFn<DateMap>()],
    compact: [
      createPrepareForJsonFn<DateMap>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<DateMap>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<MaybeKeyMap>({
    name: 'Map with undefined keys',
    json: {clone: ['[[[0,null],1],[[1,"k"],2]]'], compact: ['[[[0,null],1],[[1,"k"],2]]']},
    samples: (): MaybeKeyMap[] => [
      new Map([
        [undefined, 1],
        ['k', 2],
      ]),
    ],
    ids: [getRunTypeId<MaybeKeyMap>(), getRunTypeId(new Map() as MaybeKeyMap)],
    clone: [createPrepareForJsonFn<MaybeKeyMap>(), createRestoreFromJsonFn<MaybeKeyMap>()],
    compact: [
      createPrepareForJsonFn<MaybeKeyMap>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<MaybeKeyMap>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<BigintSet>({
    name: 'Set',
    json: {clone: ['["1","2"]', '[]'], compact: ['["1","2"]', '[]']},
    samples: (): BigintSet[] => [new Set([1n, 2n]), new Set()],
    ids: [getRunTypeId<BigintSet>(), getRunTypeId(new Set() as BigintSet)],
    clone: [createPrepareForJsonFn<BigintSet>(), createRestoreFromJsonFn<BigintSet>()],
    compact: [
      createPrepareForJsonFn<BigintSet>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<BigintSet>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<Date>({
    name: 'Date',
    json: {clone: ['"1970-01-01T00:00:00.000Z"'], compact: ['"1970-01-01T00:00:00.000Z"']},
    samples: (): Date[] => [new Date(0)],
    ids: [getRunTypeId<Date>(), getRunTypeId(new Date(0) as Date)],
    clone: [createPrepareForJsonFn<Date>(), createRestoreFromJsonFn<Date>()],
    compact: [
      createPrepareForJsonFn<Date>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Date>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<KeyedUndefined>({
    name: 'required undefined prop in a keyed object',
    json: {
      clone: ['{"s":"x"}', '{"s":"y","a":null}', '{"s":"z","a":2}'],
      compact: ['{"s":"x"}', '{"s":"y","a":null}', '{"s":"z","a":2}'],
    },
    samples: (): KeyedUndefined[] => [
      {s: 'x', u: undefined},
      {s: 'y', u: undefined, a: null},
      {s: 'z', u: undefined, a: 2},
    ],
    ids: [getRunTypeId<KeyedUndefined>(), getRunTypeId({s: 'x', u: undefined} as KeyedUndefined)],
    clone: [createPrepareForJsonFn<KeyedUndefined>(), createRestoreFromJsonFn<KeyedUndefined>()],
    compact: [
      createPrepareForJsonFn<KeyedUndefined>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<KeyedUndefined>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<DateIntersection>({
    name: 'intersection',
    json: {clone: ['{"a":"x","b":"1970-01-01T00:00:00.000Z"}'], compact: ['["x","1970-01-01T00:00:00.000Z"]']},
    samples: (): DateIntersection[] => [{a: 'x', b: new Date(0)}],
    ids: [getRunTypeId<DateIntersection>(), getRunTypeId({a: 'x', b: new Date(0)} as DateIntersection)],
    clone: [createPrepareForJsonFn<DateIntersection>(), createRestoreFromJsonFn<DateIntersection>()],
    compact: [
      createPrepareForJsonFn<DateIntersection>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<DateIntersection>(undefined, {strategy: 'compact'}),
    ],
  }),
];
