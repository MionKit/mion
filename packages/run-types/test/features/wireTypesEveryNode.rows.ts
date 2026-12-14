// One row per type node kind: the samples, every JSON strategy's prepare/restore pair and both getRunTypeId shapes.
// wireTypesEveryNode.test.ts runs the round trip, wireTypesEveryNode.integration.test.ts type checks the wire text.
// wireTypesEveryNodeJs.rows.ts holds the rows the scriptc target refuses.
import {createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
import {Color, row, type WireRow} from './wireRow.ts';

export enum Level {
  Low,
  High,
}
export type Template = `id-${number}`;

export interface Person {
  name: string;
  age?: number;
  readonly id: bigint;
}
export type UndefinedUnionProps = {a: string | undefined; b?: string | undefined};
export type UndefinedOnlyProps = {s: string; u: undefined; w: void; o?: undefined};
export type NestedObject = {a: {b: bigint; c: string[]}};
export type QuotedKeys = {'a-b': string; 'c d'?: number};
export type NumberRecord = Record<string, number>;
export type MaybeRecord = Record<string, string | undefined>;
export type IndexWithProps = {id: number; [key: string]: number};
export type ReadonlyTags = {tags: readonly string[]; pair: readonly [string, number]; at: Date};
export type DateIndex = {id: Date; [key: string]: Date | number};

export interface LinkedList {
  value: string;
  next?: LinkedList;
}
export interface MaybeNode {
  n: number;
  next: MaybeNode | undefined;
}
export interface Parent {
  name: string;
  kids: Child[];
}
interface Child {
  id: bigint;
  parent?: Parent;
}
export type NestedList = (number | NestedList)[];
export interface Dict {
  [key: string]: Dict | string;
}

const firstString = 'a' as string;
const firstNumber = 1 as number;
const firstBoolean = true as boolean;
const firstNull = null as null;
const firstUndefined = undefined as undefined;
const firstVoid = undefined as void;
const firstBigint = 1n as bigint;
const firstLiteral = 'on' as 'on';
const firstNumberLiteral = 2 as 2;
const firstTemplate = 'id-1' as Template;
const firstColor = Color.Red as Color;
const firstLevel = Level.High as Level;
const firstObject = {a: 1} as object;

const atomicRows: WireRow[] = [
  row<string>({
    name: 'string',
    json: {clone: ['"a"', '""'], compact: ['"a"', '""']},
    samples: () => ['a', ''],
    ids: [getRunTypeId<string>(), getRunTypeId(firstString)],
    clone: [createPrepareForJsonFn<string>(), createRestoreFromJsonFn<string>()],
    compact: [
      createPrepareForJsonFn<string>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<string>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<number>({
    name: 'number',
    json: {clone: ['1', '-2.5', '0'], compact: ['1', '-2.5', '0']},
    samples: () => [1, -2.5, 0],
    ids: [getRunTypeId<number>(), getRunTypeId(firstNumber)],
    clone: [createPrepareForJsonFn<number>(), createRestoreFromJsonFn<number>()],
    compact: [
      createPrepareForJsonFn<number>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<number>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<boolean>({
    name: 'boolean',
    json: {clone: ['true', 'false'], compact: ['true', 'false']},
    samples: () => [true, false],
    ids: [getRunTypeId<boolean>(), getRunTypeId(firstBoolean)],
    clone: [createPrepareForJsonFn<boolean>(), createRestoreFromJsonFn<boolean>()],
    compact: [
      createPrepareForJsonFn<boolean>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<boolean>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<null>({
    name: 'null',
    json: {clone: ['null'], compact: ['null']},
    samples: () => [null],
    ids: [getRunTypeId<null>(), getRunTypeId(firstNull)],
    clone: [createPrepareForJsonFn<null>(), createRestoreFromJsonFn<null>()],
    compact: [
      createPrepareForJsonFn<null>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<null>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<undefined>({
    name: 'undefined',
    json: {clone: ['null'], compact: ['null']},
    samples: () => [undefined],
    ids: [getRunTypeId<undefined>(), getRunTypeId(firstUndefined)],
    clone: [createPrepareForJsonFn<undefined>(), createRestoreFromJsonFn<undefined>()],
    compact: [
      createPrepareForJsonFn<undefined>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<undefined>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<void>({
    name: 'void',
    json: {clone: ['null'], compact: ['null']},
    samples: () => [undefined],
    ids: [getRunTypeId<void>(), getRunTypeId(firstVoid)],
    clone: [createPrepareForJsonFn<void>(), createRestoreFromJsonFn<void>()],
    compact: [
      createPrepareForJsonFn<void>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<void>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<bigint>({
    name: 'bigint',
    json: {clone: ['"1"', '"-12345678901234567890"'], compact: ['"1"', '"-12345678901234567890"']},
    samples: () => [1n, -12345678901234567890n],
    ids: [getRunTypeId<bigint>(), getRunTypeId(firstBigint)],
    clone: [createPrepareForJsonFn<bigint>(), createRestoreFromJsonFn<bigint>()],
    compact: [
      createPrepareForJsonFn<bigint>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<bigint>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<'on'>({
    name: 'string literal',
    json: {clone: ['"on"'], compact: ['"on"']},
    samples: () => ['on'],
    ids: [getRunTypeId<'on'>(), getRunTypeId(firstLiteral)],
    clone: [createPrepareForJsonFn<'on'>(), createRestoreFromJsonFn<'on'>()],
    compact: [
      createPrepareForJsonFn<'on'>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<'on'>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<2>({
    name: 'number literal',
    json: {clone: ['2'], compact: ['2']},
    samples: () => [2],
    ids: [getRunTypeId<2>(), getRunTypeId(firstNumberLiteral)],
    clone: [createPrepareForJsonFn<2>(), createRestoreFromJsonFn<2>()],
    compact: [
      createPrepareForJsonFn<2>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<2>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<Template>({
    name: 'template literal',
    json: {clone: ['"id-1"', '"id-2.5"'], compact: ['"id-1"', '"id-2.5"']},
    samples: () => ['id-1', 'id-2.5'],
    ids: [getRunTypeId<Template>(), getRunTypeId(firstTemplate)],
    clone: [createPrepareForJsonFn<Template>(), createRestoreFromJsonFn<Template>()],
    compact: [
      createPrepareForJsonFn<Template>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Template>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<Color>({
    name: 'string enum',
    json: {clone: ['"red"', '"blue"'], compact: ['"red"', '"blue"']},
    samples: () => [Color.Red, Color.Blue],
    ids: [getRunTypeId<Color>(), getRunTypeId(firstColor)],
    clone: [createPrepareForJsonFn<Color>(), createRestoreFromJsonFn<Color>()],
    compact: [
      createPrepareForJsonFn<Color>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Color>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<Level>({
    name: 'number enum',
    json: {clone: ['0', '1'], compact: ['0', '1']},
    samples: () => [Level.Low, Level.High],
    ids: [getRunTypeId<Level>(), getRunTypeId(firstLevel)],
    clone: [createPrepareForJsonFn<Level>(), createRestoreFromJsonFn<Level>()],
    compact: [
      createPrepareForJsonFn<Level>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Level>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<object>({
    name: 'object',
    json: {clone: ['{"a":1}', '{}'], compact: ['{"a":1}', '{}']},
    samples: () => [{a: 1}, {}],
    ids: [getRunTypeId<object>(), getRunTypeId(firstObject)],
    clone: [createPrepareForJsonFn<object>(), createRestoreFromJsonFn<object>()],
    compact: [
      createPrepareForJsonFn<object>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<object>(undefined, {strategy: 'compact'}),
    ],
  }),
];

const arrayRows: WireRow[] = [
  row<string[]>({
    name: 'array',
    json: {clone: ['["a","b"]', '[]'], compact: ['["a","b"]', '[]']},
    samples: () => [['a', 'b'], []],
    ids: [getRunTypeId<string[]>(), getRunTypeId(['a'] as string[])],
    clone: [createPrepareForJsonFn<string[]>(), createRestoreFromJsonFn<string[]>()],
    compact: [
      createPrepareForJsonFn<string[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<string[]>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<undefined[]>({
    name: 'array of undefined',
    json: {clone: ['[null,null]', '[]'], compact: ['[null,null]', '[]']},
    samples: () => [[undefined, undefined], []],
    ids: [getRunTypeId<undefined[]>(), getRunTypeId([undefined] as undefined[])],
    clone: [createPrepareForJsonFn<undefined[]>(), createRestoreFromJsonFn<undefined[]>()],
    compact: [
      createPrepareForJsonFn<undefined[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<undefined[]>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<void[]>({
    name: 'array of void',
    json: {clone: ['[null]'], compact: ['[null]']},
    samples: () => [[undefined]],
    ids: [getRunTypeId<void[]>(), getRunTypeId([undefined] as void[])],
    clone: [createPrepareForJsonFn<void[]>(), createRestoreFromJsonFn<void[]>()],
    compact: [
      createPrepareForJsonFn<void[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<void[]>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<(string | undefined)[]>({
    name: 'array with undefined items',
    json: {clone: ['[[1,"a"],[0,null]]', '[[0,null]]'], compact: ['[[1,"a"],[0,null]]', '[[0,null]]']},
    samples: () => [['a', undefined], [undefined]],
    ids: [getRunTypeId<(string | undefined)[]>(), getRunTypeId(['a'] as (string | undefined)[])],
    clone: [createPrepareForJsonFn<(string | undefined)[]>(), createRestoreFromJsonFn<(string | undefined)[]>()],
    compact: [
      createPrepareForJsonFn<(string | undefined)[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<(string | undefined)[]>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<bigint[]>({
    name: 'array of bigint',
    json: {clone: ['["1","2"]'], compact: ['["1","2"]']},
    samples: () => [[1n, 2n]],
    ids: [getRunTypeId<bigint[]>(), getRunTypeId([1n] as bigint[])],
    clone: [createPrepareForJsonFn<bigint[]>(), createRestoreFromJsonFn<bigint[]>()],
    compact: [
      createPrepareForJsonFn<bigint[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<bigint[]>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<number[][]>({
    name: 'nested array',
    json: {clone: ['[[1],[],[2,3]]'], compact: ['[[1],[],[2,3]]']},
    samples: () => [[[1], [], [2, 3]]],
    ids: [getRunTypeId<number[][]>(), getRunTypeId([[1]] as number[][])],
    clone: [createPrepareForJsonFn<number[][]>(), createRestoreFromJsonFn<number[][]>()],
    compact: [
      createPrepareForJsonFn<number[][]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<number[][]>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<readonly string[]>({
    name: 'readonly array',
    json: {clone: ['["a"]'], compact: ['["a"]']},
    samples: () => [['a']],
    ids: [getRunTypeId<readonly string[]>(), getRunTypeId(['a'] as readonly string[])],
    clone: [createPrepareForJsonFn<readonly string[]>(), createRestoreFromJsonFn<readonly string[]>()],
    compact: [
      createPrepareForJsonFn<readonly string[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<readonly string[]>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<readonly Date[]>({
    name: 'readonly array of Date',
    json: {
      clone: ['["1970-01-01T00:00:00.000Z","1970-01-01T00:00:01.000Z"]'],
      compact: ['["1970-01-01T00:00:00.000Z","1970-01-01T00:00:01.000Z"]'],
    },
    samples: (): (readonly Date[])[] => [[new Date(0), new Date(1000)]],
    ids: [getRunTypeId<readonly Date[]>(), getRunTypeId([new Date(0)] as readonly Date[])],
    clone: [createPrepareForJsonFn<readonly Date[]>(), createRestoreFromJsonFn<readonly Date[]>()],
    compact: [
      createPrepareForJsonFn<readonly Date[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<readonly Date[]>(undefined, {strategy: 'compact'}),
    ],
  }),
];

const objectRows: WireRow[] = [
  row<Person>({
    name: 'interface',
    json: {clone: ['{"name":"a","id":"1"}', '{"name":"b","id":"2","age":3}'], compact: ['["a",null,"1"]', '["b",3,"2"]']},
    samples: () => [
      {name: 'a', id: 1n},
      {name: 'b', age: 3, id: 2n},
    ],
    ids: [getRunTypeId<Person>(), getRunTypeId({name: 'a', id: 1n} as Person)],
    clone: [createPrepareForJsonFn<Person>(), createRestoreFromJsonFn<Person>()],
    compact: [
      createPrepareForJsonFn<Person>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Person>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<UndefinedUnionProps>({
    name: 'props holding undefined in a union',
    json: {
      clone: ['{"a":[0,null]}', '{"a":[1,"x"],"b":"y"}', '{"a":[1,"x"]}'],
      compact: ['[[0,null],0]', '[[1,"x"],"y"]', '[[1,"x"],0]'],
    },
    samples: () => [{a: undefined}, {a: 'x', b: 'y'}, {a: 'x', b: undefined}],
    // Both wires drop the optional `b` key holding undefined.
    restored: {
      clone: () => [{a: undefined}, {a: 'x', b: 'y'}, {a: 'x'}],
      compact: () => [{a: undefined}, {a: 'x', b: 'y'}, {a: 'x'}],
    },
    ids: [getRunTypeId<UndefinedUnionProps>(), getRunTypeId({a: 'x'} as UndefinedUnionProps)],
    clone: [createPrepareForJsonFn<UndefinedUnionProps>(), createRestoreFromJsonFn<UndefinedUnionProps>()],
    compact: [
      createPrepareForJsonFn<UndefinedUnionProps>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UndefinedUnionProps>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<UndefinedOnlyProps>({
    name: 'props only holding undefined',
    json: {clone: ['{"s":"x"}', '{"s":"y"}'], compact: ['["x",null,null,0]', '["y",null,null,0]']},
    samples: () => [
      {s: 'x', u: undefined, w: undefined},
      {s: 'y', u: undefined, w: undefined, o: undefined},
    ],
    // Neither wire holds `o`, a prop that can only be undefined.
    restored: {
      clone: () => [
        {s: 'x', u: undefined, w: undefined},
        {s: 'y', u: undefined, w: undefined},
      ],
      compact: () => [
        {s: 'x', u: undefined, w: undefined},
        {s: 'y', u: undefined, w: undefined},
      ],
    },
    ids: [getRunTypeId<UndefinedOnlyProps>(), getRunTypeId({s: 'x', u: undefined, w: undefined} as UndefinedOnlyProps)],
    clone: [createPrepareForJsonFn<UndefinedOnlyProps>(), createRestoreFromJsonFn<UndefinedOnlyProps>()],
    compact: [
      createPrepareForJsonFn<UndefinedOnlyProps>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UndefinedOnlyProps>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<NestedObject>({
    name: 'nested object',
    json: {clone: ['{"a":{"b":"1","c":["x"]}}'], compact: ['[["1",["x"]]]']},
    samples: () => [{a: {b: 1n, c: ['x']}}],
    ids: [getRunTypeId<NestedObject>(), getRunTypeId({a: {b: 1n, c: []}} as NestedObject)],
    clone: [createPrepareForJsonFn<NestedObject>(), createRestoreFromJsonFn<NestedObject>()],
    compact: [
      createPrepareForJsonFn<NestedObject>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<NestedObject>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<QuotedKeys>({
    name: 'quoted keys',
    json: {clone: ['{"a-b":"x"}', '{"a-b":"y","c d":2}'], compact: ['["x",null]', '["y",2]']},
    samples: () => [{'a-b': 'x'}, {'a-b': 'y', 'c d': 2}],
    ids: [getRunTypeId<QuotedKeys>(), getRunTypeId({'a-b': 'x'} as QuotedKeys)],
    clone: [createPrepareForJsonFn<QuotedKeys>(), createRestoreFromJsonFn<QuotedKeys>()],
    compact: [
      createPrepareForJsonFn<QuotedKeys>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<QuotedKeys>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<NumberRecord>({
    name: 'record',
    json: {clone: ['{"a":1,"b":2}', '{}'], compact: ['{"a":1,"b":2}', '{}']},
    samples: (): NumberRecord[] => [{a: 1, b: 2}, {}],
    ids: [getRunTypeId<NumberRecord>(), getRunTypeId({a: 1} as NumberRecord)],
    clone: [createPrepareForJsonFn<NumberRecord>(), createRestoreFromJsonFn<NumberRecord>()],
    compact: [
      createPrepareForJsonFn<NumberRecord>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<NumberRecord>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<MaybeRecord>({
    name: 'record holding undefined in a union',
    json: {clone: ['{"a":[1,"x"],"b":[0,null]}'], compact: ['{"a":[1,"x"],"b":[0,null]}']},
    samples: () => [{a: 'x', b: undefined}],
    ids: [getRunTypeId<MaybeRecord>(), getRunTypeId({a: 'x'} as MaybeRecord)],
    clone: [createPrepareForJsonFn<MaybeRecord>(), createRestoreFromJsonFn<MaybeRecord>()],
    compact: [
      createPrepareForJsonFn<MaybeRecord>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<MaybeRecord>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<IndexWithProps>({
    name: 'index signature with props',
    json: {clone: ['{"id":1,"x":2}', '{"id":2}'], compact: ['{"id":1,"x":2}', '{"id":2}']},
    samples: (): IndexWithProps[] => [{id: 1, x: 2}, {id: 2}],
    ids: [getRunTypeId<IndexWithProps>(), getRunTypeId({id: 1} as IndexWithProps)],
    clone: [createPrepareForJsonFn<IndexWithProps>(), createRestoreFromJsonFn<IndexWithProps>()],
    compact: [
      createPrepareForJsonFn<IndexWithProps>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<IndexWithProps>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<DateIndex>({
    name: 'index signature next to a Date prop',
    json: {
      clone: ['{"id":"1970-01-01T00:00:00.000Z","x":[0,1],"y":[1,"1970-01-01T00:00:01.000Z"]}'],
      compact: ['{"id":"1970-01-01T00:00:00.000Z","x":[0,1],"y":[1,"1970-01-01T00:00:01.000Z"]}'],
    },
    samples: (): DateIndex[] => [{id: new Date(0), x: 1, y: new Date(1000)}],
    ids: [getRunTypeId<DateIndex>(), getRunTypeId({id: new Date(0)} as DateIndex)],
    clone: [createPrepareForJsonFn<DateIndex>(), createRestoreFromJsonFn<DateIndex>()],
    compact: [
      createPrepareForJsonFn<DateIndex>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<DateIndex>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<ReadonlyTags>({
    name: 'readonly array and tuple passed through next to a Date',
    json: {
      clone: [
        '{"tags":["a","b"],"pair":["a",1],"at":"1970-01-01T00:00:00.000Z"}',
        '{"tags":[],"pair":["b",2],"at":"1970-01-01T00:00:01.000Z"}',
      ],
      compact: ['[["a","b"],["a",1],"1970-01-01T00:00:00.000Z"]', '[[],["b",2],"1970-01-01T00:00:01.000Z"]'],
    },
    samples: (): ReadonlyTags[] => [
      {tags: ['a', 'b'], pair: ['a', 1], at: new Date(0)},
      {tags: [], pair: ['b', 2], at: new Date(1000)},
    ],
    ids: [getRunTypeId<ReadonlyTags>(), getRunTypeId({tags: [], pair: ['a', 1], at: new Date(0)} as ReadonlyTags)],
    clone: [createPrepareForJsonFn<ReadonlyTags>(), createRestoreFromJsonFn<ReadonlyTags>()],
    compact: [
      createPrepareForJsonFn<ReadonlyTags>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<ReadonlyTags>(undefined, {strategy: 'compact'}),
    ],
  }),
];

const recursiveRows: WireRow[] = [
  row<LinkedList>({
    name: 'optional recursive prop',
    json: {clone: ['{"value":"a","next":{"value":"b"}}', '{"value":"c"}'], compact: ['["a",["b",0]]', '["c",0]']},
    samples: () => [{value: 'a', next: {value: 'b'}}, {value: 'c'}],
    ids: [getRunTypeId<LinkedList>(), getRunTypeId({value: 'a'} as LinkedList)],
    clone: [createPrepareForJsonFn<LinkedList>(), createRestoreFromJsonFn<LinkedList>()],
    compact: [
      createPrepareForJsonFn<LinkedList>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<LinkedList>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<MaybeNode>({
    name: 'recursive prop holding undefined in a union',
    json: {clone: ['{"n":1,"next":[-1,{"n":2,"next":[0,null]}]}'], compact: ['[1,[-1,[2,[0,null]]]]']},
    samples: () => [{n: 1, next: {n: 2, next: undefined}}],
    ids: [getRunTypeId<MaybeNode>(), getRunTypeId({n: 1, next: undefined} as MaybeNode)],
    clone: [createPrepareForJsonFn<MaybeNode>(), createRestoreFromJsonFn<MaybeNode>()],
    compact: [
      createPrepareForJsonFn<MaybeNode>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<MaybeNode>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<Parent>({
    name: 'mutually recursive interfaces',
    json: {
      clone: ['{"name":"p","kids":[{"id":"1","parent":{"name":"q","kids":[]}},{"id":"2"}]}'],
      compact: ['["p",[["1",["q",[]]],["2",0]]]'],
    },
    samples: () => [{name: 'p', kids: [{id: 1n, parent: {name: 'q', kids: []}}, {id: 2n}]}],
    ids: [getRunTypeId<Parent>(), getRunTypeId({name: 'p', kids: []} as Parent)],
    clone: [createPrepareForJsonFn<Parent>(), createRestoreFromJsonFn<Parent>()],
    compact: [
      createPrepareForJsonFn<Parent>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Parent>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<NestedList>({
    name: 'recursive array',
    json: {clone: ['[1,[2,[3]]]', '[]'], compact: ['[1,[2,[3]]]', '[]']},
    samples: () => [[1, [2, [3]]], []],
    ids: [getRunTypeId<NestedList>(), getRunTypeId([1] as NestedList)],
    clone: [createPrepareForJsonFn<NestedList>(), createRestoreFromJsonFn<NestedList>()],
    compact: [
      createPrepareForJsonFn<NestedList>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<NestedList>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<Dict>({
    name: 'recursive index signature',
    json: {clone: ['{"a":"x","b":{"c":"y","d":{}}}'], compact: ['{"a":"x","b":{"c":"y","d":{}}}']},
    samples: () => [{a: 'x', b: {c: 'y', d: {}}}],
    ids: [getRunTypeId<Dict>(), getRunTypeId({a: 'x'} as Dict)],
    clone: [createPrepareForJsonFn<Dict>(), createRestoreFromJsonFn<Dict>()],
    compact: [
      createPrepareForJsonFn<Dict>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Dict>(undefined, {strategy: 'compact'}),
    ],
  }),
];

export const wireRows: WireRow[] = [...atomicRows, ...arrayRows, ...objectRows, ...recursiveRows];
