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
// `Date | string` at every position a value sits: the Date writes a string like the string member, so both are paired.
export type StampProp = {at: DateOrString};
export type StampOptional = {at?: DateOrString};
export type StampList = DateOrString[];
export type StampTuple = [DateOrString, number];
export type StampRecord = Record<string, DateOrString>;
export type StampMap = Map<string, DateOrString>;
export type StampSet = Set<DateOrString>;
export interface StampNode {
  at: DateOrString;
  next?: StampNode;
}
export type StampKeyMap = Map<DateOrString, number>;
export type StampInUnion = {kind: 'at'; at: DateOrString} | {kind: 'n'; n: number};
export type BigOrString = bigint | string;
export type TupleBesideStamp = Date | string | [number, string];
export type TupleOrString = [number, string] | string;
export type TagTupleBesideStamp = [0, string] | Date | string;
export type TagTupleOrNumber = [0, string] | number;
export type StampTupleOrString = [Date | string, number] | string;
export type StampTuples = [Date, number] | [string, number];
export type TupleCandidates = {k: [number, string]} | {k: string; z: number};
export type RecursiveStampProp = {a: RecursiveStampProp} | {a: Date};
export type LinkedShelf = {v: LinkedBox} | {v: Date};
export type LinkedBox = {v: LinkedShelf} | {v: Date} | number;
export type NullableNextOrStamp = {next: NullableNextOrStamp | null} | {next: Date};
export type EmptyOrStamps = {} | Date[];
/** A plain string that reads as an ISO date: the case only the index tells apart from a Date. **/
const isoText = '1970-01-01T00:00:00.000Z';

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
    json: {clone: ['"1"', 'true'], compact: ['"1"', 'true']},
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
    json: {clone: ['"blue"', 'null'], compact: ['"blue"', 'null']},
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
      clone: ['{"kind":"circle","r":1}', '{"kind":"square","side":"2"}'],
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
      clone: ['{"a":"x"}', '{"b":"1970-01-01T00:00:00.000Z"}'],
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
      clone: ['{"v":[0,"x"]}', '{"v":[1,"1970-01-01T00:00:00.000Z"]}'],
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
    json: {clone: ['{"a":"1"}', 'null'], compact: ['["1"]', 'null']},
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
    json: {clone: ['["1970-01-01T00:00:00.000Z",1]', '[]'], compact: ['["1970-01-01T00:00:00.000Z",1]', '[]']},
    samples: (): UnionArray[] => [[new Date(0), 1], []],
    ids: [getRunTypeId<UnionArray>(), getRunTypeId([1] as UnionArray)],
    clone: [createPrepareForJsonFn<UnionArray>(), createRestoreFromJsonFn<UnionArray>()],
    compact: [
      createPrepareForJsonFn<UnionArray>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UnionArray>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampProp>({
    name: 'colliding union at a prop',
    json: {
      clone: ['{"at":[1,"1970-01-01T00:00:00.000Z"]}', '{"at":[0,"1970-01-01T00:00:00.000Z"]}'],
      compact: ['[[1,"1970-01-01T00:00:00.000Z"]]', '[[0,"1970-01-01T00:00:00.000Z"]]'],
    },
    samples: (): StampProp[] => [{at: new Date(0)}, {at: isoText}],
    ids: [getRunTypeId<StampProp>(), getRunTypeId({at: isoText} as StampProp)],
    clone: [createPrepareForJsonFn<StampProp>(), createRestoreFromJsonFn<StampProp>()],
    compact: [
      createPrepareForJsonFn<StampProp>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampProp>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampOptional>({
    name: 'colliding union at an optional prop',
    json: {
      clone: ['{"at":[1,"1970-01-01T00:00:00.000Z"]}', '{"at":[0,"1970-01-01T00:00:00.000Z"]}', '{}'],
      compact: ['[[1,"1970-01-01T00:00:00.000Z"]]', '[[0,"1970-01-01T00:00:00.000Z"]]', '[0]'],
    },
    samples: (): StampOptional[] => [{at: new Date(0)}, {at: isoText}, {}],
    ids: [getRunTypeId<StampOptional>(), getRunTypeId({at: isoText} as StampOptional)],
    clone: [createPrepareForJsonFn<StampOptional>(), createRestoreFromJsonFn<StampOptional>()],
    compact: [
      createPrepareForJsonFn<StampOptional>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampOptional>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampList>({
    name: 'colliding union as array items',
    json: {
      clone: ['[[1,"1970-01-01T00:00:00.000Z"],[0,"1970-01-01T00:00:00.000Z"]]'],
      compact: ['[[1,"1970-01-01T00:00:00.000Z"],[0,"1970-01-01T00:00:00.000Z"]]'],
    },
    samples: (): StampList[] => [[new Date(0), isoText]],
    ids: [getRunTypeId<StampList>(), getRunTypeId([isoText] as StampList)],
    clone: [createPrepareForJsonFn<StampList>(), createRestoreFromJsonFn<StampList>()],
    compact: [
      createPrepareForJsonFn<StampList>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampList>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampTuple>({
    name: 'colliding union in a tuple slot',
    json: {
      clone: ['[[1,"1970-01-01T00:00:00.000Z"],1]', '[[0,"1970-01-01T00:00:00.000Z"],2]'],
      compact: ['[[1,"1970-01-01T00:00:00.000Z"],1]', '[[0,"1970-01-01T00:00:00.000Z"],2]'],
    },
    samples: (): StampTuple[] => [
      [new Date(0), 1],
      [isoText, 2],
    ],
    ids: [getRunTypeId<StampTuple>(), getRunTypeId([isoText, 2] as StampTuple)],
    clone: [createPrepareForJsonFn<StampTuple>(), createRestoreFromJsonFn<StampTuple>()],
    compact: [
      createPrepareForJsonFn<StampTuple>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampTuple>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampRecord>({
    name: 'colliding union as record values',
    json: {
      clone: ['{"x":[1,"1970-01-01T00:00:00.000Z"],"y":[0,"1970-01-01T00:00:00.000Z"]}'],
      compact: ['{"x":[1,"1970-01-01T00:00:00.000Z"],"y":[0,"1970-01-01T00:00:00.000Z"]}'],
    },
    samples: (): StampRecord[] => [{x: new Date(0), y: isoText}],
    ids: [getRunTypeId<StampRecord>(), getRunTypeId({y: isoText} as StampRecord)],
    clone: [createPrepareForJsonFn<StampRecord>(), createRestoreFromJsonFn<StampRecord>()],
    compact: [
      createPrepareForJsonFn<StampRecord>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampRecord>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampMap>({
    name: 'colliding union as Map values',
    json: {
      clone: ['[["x",[1,"1970-01-01T00:00:00.000Z"]],["y",[0,"1970-01-01T00:00:00.000Z"]]]'],
      compact: ['[["x",[1,"1970-01-01T00:00:00.000Z"]],["y",[0,"1970-01-01T00:00:00.000Z"]]]'],
    },
    samples: (): StampMap[] => [
      new Map<string, DateOrString>([
        ['x', new Date(0)],
        ['y', isoText],
      ]),
    ],
    ids: [getRunTypeId<StampMap>(), getRunTypeId(new Map<string, DateOrString>() as StampMap)],
    clone: [createPrepareForJsonFn<StampMap>(), createRestoreFromJsonFn<StampMap>()],
    compact: [
      createPrepareForJsonFn<StampMap>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampMap>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampSet>({
    name: 'colliding union as Set items',
    json: {
      clone: ['[[1,"1970-01-01T00:00:00.000Z"],[0,"1970-01-01T00:00:00.000Z"]]'],
      compact: ['[[1,"1970-01-01T00:00:00.000Z"],[0,"1970-01-01T00:00:00.000Z"]]'],
    },
    samples: (): StampSet[] => [new Set<DateOrString>([new Date(0), isoText])],
    ids: [getRunTypeId<StampSet>(), getRunTypeId(new Set<DateOrString>() as StampSet)],
    clone: [createPrepareForJsonFn<StampSet>(), createRestoreFromJsonFn<StampSet>()],
    compact: [
      createPrepareForJsonFn<StampSet>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampSet>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampNode>({
    name: 'colliding union in a recursive type',
    json: {
      clone: ['{"at":[0,"1970-01-01T00:00:00.000Z"],"next":{"at":[1,"1970-01-01T00:00:00.000Z"]}}'],
      compact: ['[[0,"1970-01-01T00:00:00.000Z"],[[1,"1970-01-01T00:00:00.000Z"],0]]'],
    },
    samples: (): StampNode[] => [{at: isoText, next: {at: new Date(0)}}],
    ids: [getRunTypeId<StampNode>(), getRunTypeId({at: isoText} as StampNode)],
    clone: [createPrepareForJsonFn<StampNode>(), createRestoreFromJsonFn<StampNode>()],
    compact: [
      createPrepareForJsonFn<StampNode>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampNode>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampKeyMap>({
    name: 'colliding union as a Map key',
    json: {
      clone: ['[[[1,"1970-01-01T00:00:00.000Z"],1],[[0,"1970-01-01T00:00:00.000Z"],2]]'],
      compact: ['[[[1,"1970-01-01T00:00:00.000Z"],1],[[0,"1970-01-01T00:00:00.000Z"],2]]'],
    },
    samples: (): StampKeyMap[] => [
      new Map<DateOrString, number>([
        [new Date(0), 1],
        [isoText, 2],
      ]),
    ],
    ids: [getRunTypeId<StampKeyMap>(), getRunTypeId(new Map<DateOrString, number>() as StampKeyMap)],
    clone: [createPrepareForJsonFn<StampKeyMap>(), createRestoreFromJsonFn<StampKeyMap>()],
    compact: [
      createPrepareForJsonFn<StampKeyMap>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampKeyMap>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampInUnion>({
    name: 'colliding union inside an object union',
    json: {
      clone: ['{"kind":"at","at":[1,"1970-01-01T00:00:00.000Z"]}', '{"kind":"at","at":[0,"1970-01-01T00:00:00.000Z"]}'],
      compact: ['["at",[1,"1970-01-01T00:00:00.000Z"],null]', '["at",[0,"1970-01-01T00:00:00.000Z"],null]'],
    },
    samples: (): StampInUnion[] => [
      {kind: 'at', at: new Date(0)},
      {kind: 'at', at: isoText},
    ],
    ids: [getRunTypeId<StampInUnion>(), getRunTypeId({kind: 'n', n: 1} as StampInUnion)],
    clone: [createPrepareForJsonFn<StampInUnion>(), createRestoreFromJsonFn<StampInUnion>()],
    compact: [
      createPrepareForJsonFn<StampInUnion>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampInUnion>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<BigOrString>({
    name: 'bigint or string',
    json: {clone: ['[1,"1"]', '[0,"1"]'], compact: ['[1,"1"]', '[0,"1"]']},
    samples: (): BigOrString[] => [1n, '1'],
    ids: [getRunTypeId<BigOrString>(), getRunTypeId('1' as BigOrString)],
    clone: [createPrepareForJsonFn<BigOrString>(), createRestoreFromJsonFn<BigOrString>()],
    compact: [
      createPrepareForJsonFn<BigOrString>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<BigOrString>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<TupleBesideStamp>({
    name: 'a pair-shaped tuple in a colliding union',
    json: {
      clone: ['[2,"1970-01-01T00:00:00.000Z"]', '[0,"x"]', '[1,[1,"x"]]'],
      compact: ['[2,"1970-01-01T00:00:00.000Z"]', '[0,"x"]', '[1,[1,"x"]]'],
    },
    samples: (): TupleBesideStamp[] => [new Date(0), 'x', [1, 'x']],
    ids: [getRunTypeId<TupleBesideStamp>(), getRunTypeId('x' as TupleBesideStamp)],
    clone: [createPrepareForJsonFn<TupleBesideStamp>(), createRestoreFromJsonFn<TupleBesideStamp>()],
    compact: [
      createPrepareForJsonFn<TupleBesideStamp>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<TupleBesideStamp>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<TupleOrString>({
    name: 'a pair-shaped tuple in a union with no collision',
    json: {clone: ['[1,"x"]', '"x"'], compact: ['[1,"x"]', '"x"']},
    samples: (): TupleOrString[] => [[1, 'x'], 'x'],
    ids: [getRunTypeId<TupleOrString>(), getRunTypeId('x' as TupleOrString)],
    clone: [createPrepareForJsonFn<TupleOrString>(), createRestoreFromJsonFn<TupleOrString>()],
    compact: [
      createPrepareForJsonFn<TupleOrString>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<TupleOrString>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<TagTupleBesideStamp>({
    name: 'a tuple spelled like an index pair in a colliding union',
    json: {
      clone: ['[1,[0,"x"]]', '[2,"1970-01-01T00:00:00.000Z"]', '[0,"x"]'],
      compact: ['[1,[0,"x"]]', '[2,"1970-01-01T00:00:00.000Z"]', '[0,"x"]'],
    },
    samples: (): TagTupleBesideStamp[] => [[0, 'x'], new Date(0), 'x'],
    ids: [getRunTypeId<TagTupleBesideStamp>(), getRunTypeId('x' as TagTupleBesideStamp)],
    clone: [createPrepareForJsonFn<TagTupleBesideStamp>(), createRestoreFromJsonFn<TagTupleBesideStamp>()],
    compact: [
      createPrepareForJsonFn<TagTupleBesideStamp>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<TagTupleBesideStamp>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<TagTupleOrNumber>({
    name: 'a tuple spelled like an index pair in a union with no collision',
    json: {clone: ['[0,"x"]', '5'], compact: ['[0,"x"]', '5']},
    samples: (): TagTupleOrNumber[] => [[0, 'x'], 5],
    ids: [getRunTypeId<TagTupleOrNumber>(), getRunTypeId(5 as TagTupleOrNumber)],
    clone: [createPrepareForJsonFn<TagTupleOrNumber>(), createRestoreFromJsonFn<TagTupleOrNumber>()],
    compact: [
      createPrepareForJsonFn<TagTupleOrNumber>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<TagTupleOrNumber>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampTupleOrString>({
    name: 'a colliding union inside a tuple member',
    json: {
      clone: ['[[1,"1970-01-01T00:00:00.000Z"],1]', '[[0,"x"],1]', '"x"'],
      compact: ['[[1,"1970-01-01T00:00:00.000Z"],1]', '[[0,"x"],1]', '"x"'],
    },
    samples: (): StampTupleOrString[] => [[new Date(0), 1], ['x', 1], 'x'],
    ids: [getRunTypeId<StampTupleOrString>(), getRunTypeId('x' as StampTupleOrString)],
    clone: [createPrepareForJsonFn<StampTupleOrString>(), createRestoreFromJsonFn<StampTupleOrString>()],
    compact: [
      createPrepareForJsonFn<StampTupleOrString>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampTupleOrString>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<StampTuples>({
    name: 'two tuple members read back differently',
    json: {
      clone: ['[1,["1970-01-01T00:00:00.000Z",1]]', '[0,["x",1]]'],
      compact: ['[1,["1970-01-01T00:00:00.000Z",1]]', '[0,["x",1]]'],
    },
    samples: (): StampTuples[] => [
      [new Date(0), 1],
      ['x', 1],
    ],
    ids: [getRunTypeId<StampTuples>(), getRunTypeId(['x', 1] as StampTuples)],
    clone: [createPrepareForJsonFn<StampTuples>(), createRestoreFromJsonFn<StampTuples>()],
    compact: [
      createPrepareForJsonFn<StampTuples>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<StampTuples>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<TupleCandidates>({
    name: 'a pair-shaped tuple and a string as one merged prop',
    json: {clone: ['{"k":[1,"x"]}', '{"k":"x","z":1}'], compact: ['[[1,"x"],null]', '["x",1]']},
    samples: (): TupleCandidates[] => [{k: [1, 'x']}, {k: 'x', z: 1}],
    ids: [getRunTypeId<TupleCandidates>(), getRunTypeId({k: 'x', z: 1} as TupleCandidates)],
    clone: [createPrepareForJsonFn<TupleCandidates>(), createRestoreFromJsonFn<TupleCandidates>()],
    compact: [
      createPrepareForJsonFn<TupleCandidates>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<TupleCandidates>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<RecursiveStampProp>({
    name: 'a merged prop holding its own union beside a Date',
    json: {
      clone: ['{"a":{"a":"1970-01-01T00:00:00.000Z"}}', '{"a":"1970-01-01T00:00:00.000Z"}'],
      compact: ['[["1970-01-01T00:00:00.000Z"]]', '["1970-01-01T00:00:00.000Z"]'],
    },
    samples: (): RecursiveStampProp[] => [{a: {a: new Date(0)}}, {a: new Date(0)}],
    ids: [getRunTypeId<RecursiveStampProp>(), getRunTypeId({a: new Date(0)} as RecursiveStampProp)],
    clone: [createPrepareForJsonFn<RecursiveStampProp>(), createRestoreFromJsonFn<RecursiveStampProp>()],
    compact: [
      createPrepareForJsonFn<RecursiveStampProp>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<RecursiveStampProp>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<LinkedShelf>({
    name: 'two unions that hold each other, each beside a Date',
    json: {
      clone: ['{"v":{"v":{"v":"1970-01-01T00:00:00.000Z"}}}', '{"v":5}', '{"v":"1970-01-01T00:00:00.000Z"}'],
      compact: ['[[["1970-01-01T00:00:00.000Z"]]]', '[5]', '["1970-01-01T00:00:00.000Z"]'],
    },
    samples: (): LinkedShelf[] => [{v: {v: {v: new Date(0)}}}, {v: 5}, {v: new Date(0)}],
    ids: [getRunTypeId<LinkedShelf>(), getRunTypeId({v: 5} as LinkedShelf)],
    clone: [createPrepareForJsonFn<LinkedShelf>(), createRestoreFromJsonFn<LinkedShelf>()],
    compact: [
      createPrepareForJsonFn<LinkedShelf>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<LinkedShelf>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<NullableNextOrStamp>({
    name: 'a merged prop holding its own union or null beside a Date',
    json: {
      clone: ['{"next":null}', '{"next":{"next":"1970-01-01T00:00:00.000Z"}}'],
      compact: ['[null]', '[["1970-01-01T00:00:00.000Z"]]'],
    },
    samples: (): NullableNextOrStamp[] => [{next: null}, {next: {next: new Date(0)}}],
    ids: [getRunTypeId<NullableNextOrStamp>(), getRunTypeId({next: null} as NullableNextOrStamp)],
    clone: [createPrepareForJsonFn<NullableNextOrStamp>(), createRestoreFromJsonFn<NullableNextOrStamp>()],
    compact: [
      createPrepareForJsonFn<NullableNextOrStamp>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<NullableNextOrStamp>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<EmptyOrStamps>({
    name: 'an empty object beside a Date array',
    json: {clone: ['{}', '["1970-01-01T00:00:00.000Z"]'], compact: ['[-1,[]]', '[0,["1970-01-01T00:00:00.000Z"]]']},
    samples: (): EmptyOrStamps[] => [{}, [new Date(0)]],
    ids: [getRunTypeId<EmptyOrStamps>(), getRunTypeId({} as EmptyOrStamps)],
    clone: [createPrepareForJsonFn<EmptyOrStamps>(), createRestoreFromJsonFn<EmptyOrStamps>()],
    compact: [
      createPrepareForJsonFn<EmptyOrStamps>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<EmptyOrStamps>(undefined, {strategy: 'compact'}),
    ],
  }),
];
