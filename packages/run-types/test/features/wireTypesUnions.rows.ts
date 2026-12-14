// The union rows, apart from wireTypesEveryNode.rows.ts: under --strict scriptc the compact wire of an object union
// still compiles untyped, so their suite carries its own pin.
import {createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
import {Color, row, type WireRow} from './wireRow.ts';

export type ScalarUnion = string | number;
export type DateOrString = Date | string;
export type BigOrBool = bigint | boolean;
export type MaybeColor = Color | undefined;
/** The value form of the `enum or undefined` row and what TypeScript infers for it: the members, no `undefined`. **/
export const maybeColorValueIds = [getRunTypeId(Color.Red as MaybeColor), getRunTypeId<Color.Red | Color.Blue>()];
export type LiteralUnion = 'a' | 1 | true;
export type ShapeUnion = {kind: 'circle'; r: number} | {kind: 'square'; side: bigint};
export type LooseUnion = {a: string} | {b: Date};
export type SubWrapUnion = {v: string} | {v: Date};
export type ObjectOrNull = {a: bigint} | null;
export type UnionArray = (Date | number)[];

export const unionRows: WireRow[] = [
  row<ScalarUnion>({
    name: 'union of raw atomic arms',
    json: {clone: ['"a"', '1'], compact: ['"a"', '1']},
    samples: (): ScalarUnion[] => ['a', 1],
    ids: [getRunTypeId<ScalarUnion>(), getRunTypeId('a' as ScalarUnion)],
    clone: [createPrepareForJsonFn<ScalarUnion>(), createRestoreFromJsonFn<ScalarUnion>()],
    compact: [
      createPrepareForJsonFn<ScalarUnion>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<ScalarUnion>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<DateOrString>({
    name: 'union with a Date arm',
    json: {clone: ['[1,"1970-01-01T00:00:00.000Z"]', '[0,"a"]'], compact: ['[1,"1970-01-01T00:00:00.000Z"]', '[0,"a"]']},
    samples: (): DateOrString[] => [new Date(0), 'a'],
    ids: [getRunTypeId<DateOrString>(), getRunTypeId('a' as DateOrString)],
    clone: [createPrepareForJsonFn<DateOrString>(), createRestoreFromJsonFn<DateOrString>()],
    compact: [
      createPrepareForJsonFn<DateOrString>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<DateOrString>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<BigOrBool>({
    name: 'union with a bigint arm',
    json: {clone: ['[0,"1"]', '[2,true]'], compact: ['[0,"1"]', '[2,true]']},
    samples: (): BigOrBool[] => [1n, true],
    ids: [getRunTypeId<BigOrBool>(), getRunTypeId(true as BigOrBool)],
    clone: [createPrepareForJsonFn<BigOrBool>(), createRestoreFromJsonFn<BigOrBool>()],
    compact: [
      createPrepareForJsonFn<BigOrBool>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<BigOrBool>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<MaybeColor>({
    name: 'enum or undefined',
    json: {clone: ['[2,"blue"]', '[0,null]'], compact: ['[2,"blue"]', '[0,null]']},
    samples: (): MaybeColor[] => [Color.Blue, undefined],
    // TypeScript drops `undefined` from a `Color | undefined` value through an optional param: no value form names it.
    ids: [getRunTypeId<MaybeColor>(), getRunTypeId<MaybeColor>()],
    clone: [createPrepareForJsonFn<MaybeColor>(), createRestoreFromJsonFn<MaybeColor>()],
    compact: [
      createPrepareForJsonFn<MaybeColor>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<MaybeColor>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<LiteralUnion>({
    name: 'union of literals',
    json: {clone: ['"a"', '1', 'true'], compact: ['"a"', '1', 'true']},
    samples: (): LiteralUnion[] => ['a', 1, true],
    ids: [getRunTypeId<LiteralUnion>(), getRunTypeId('a' as LiteralUnion)],
    clone: [createPrepareForJsonFn<LiteralUnion>(), createRestoreFromJsonFn<LiteralUnion>()],
    compact: [
      createPrepareForJsonFn<LiteralUnion>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<LiteralUnion>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<ShapeUnion>({
    name: 'discriminated object union',
    json: {
      clone: ['[-1,{"kind":"circle","r":1}]', '[-1,{"kind":"square","side":"2"}]'],
      compact: ['["circle",1,0]', '["square",null,"2"]'],
    },
    samples: (): ShapeUnion[] => [
      {kind: 'circle', r: 1},
      {kind: 'square', side: 2n},
    ],
    ids: [getRunTypeId<ShapeUnion>(), getRunTypeId({kind: 'circle', r: 1} as ShapeUnion)],
    clone: [createPrepareForJsonFn<ShapeUnion>(), createRestoreFromJsonFn<ShapeUnion>()],
    compact: [
      createPrepareForJsonFn<ShapeUnion>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<ShapeUnion>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<LooseUnion>({
    name: 'object union with no tag',
    json: {
      clone: ['[-1,{"a":"x"}]', '[-1,{"b":"1970-01-01T00:00:00.000Z"}]'],
      compact: ['["x",0]', '[0,"1970-01-01T00:00:00.000Z"]'],
    },
    samples: (): LooseUnion[] => [{a: 'x'}, {b: new Date(0)}],
    ids: [getRunTypeId<LooseUnion>(), getRunTypeId({a: 'x'} as LooseUnion)],
    clone: [createPrepareForJsonFn<LooseUnion>(), createRestoreFromJsonFn<LooseUnion>()],
    compact: [
      createPrepareForJsonFn<LooseUnion>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<LooseUnion>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<SubWrapUnion>({
    name: 'merged prop that sub-wraps',
    json: {
      clone: ['[-1,{"v":[0,"x"]}]', '[-1,{"v":[1,"1970-01-01T00:00:00.000Z"]}]'],
      compact: ['[[0,"x"]]', '[[1,"1970-01-01T00:00:00.000Z"]]'],
    },
    samples: (): SubWrapUnion[] => [{v: 'x'}, {v: new Date(0)}],
    ids: [getRunTypeId<SubWrapUnion>(), getRunTypeId({v: 'x'} as SubWrapUnion)],
    clone: [createPrepareForJsonFn<SubWrapUnion>(), createRestoreFromJsonFn<SubWrapUnion>()],
    compact: [
      createPrepareForJsonFn<SubWrapUnion>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<SubWrapUnion>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<ObjectOrNull>({
    name: 'object or null',
    json: {clone: ['[-1,{"a":"1"}]', '[0,null]'], compact: ['["1"]', 'null']},
    samples: (): ObjectOrNull[] => [{a: 1n}, null],
    ids: [getRunTypeId<ObjectOrNull>(), getRunTypeId(null as ObjectOrNull)],
    clone: [createPrepareForJsonFn<ObjectOrNull>(), createRestoreFromJsonFn<ObjectOrNull>()],
    compact: [
      createPrepareForJsonFn<ObjectOrNull>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<ObjectOrNull>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<UnionArray>({
    name: 'array of a union',
    json: {clone: ['[[1,"1970-01-01T00:00:00.000Z"],[0,1]]', '[]'], compact: ['[[1,"1970-01-01T00:00:00.000Z"],[0,1]]', '[]']},
    samples: (): UnionArray[] => [[new Date(0), 1], []],
    ids: [getRunTypeId<UnionArray>(), getRunTypeId([1] as UnionArray)],
    clone: [createPrepareForJsonFn<UnionArray>(), createRestoreFromJsonFn<UnionArray>()],
    compact: [
      createPrepareForJsonFn<UnionArray>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UnionArray>(undefined, {strategy: 'compact'}),
    ],
  }),
];
