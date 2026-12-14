// One row per type node kind: the samples, every JSON strategy's prepare/restore pair and both getRunTypeId shapes.
// wireTypesEveryNode.test.ts runs the round trip, wireTypesEveryNode.integration.test.ts type checks the wire text.
// The scriptc target refuses `any`, `unknown` and the mutate strategy: wireTypesEveryNodeJs.rows.ts holds those.
import {createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';

export type Prepare = (value: any) => unknown;
export type Restore = (value: any) => unknown;

export interface WireRow {
  name: string;
  /** Fresh values on each call: the mutate strategy rewrites its input. */
  samples: () => unknown[];
  /** What restore gives back where the wire holds less than a sample (a key only holding `undefined`). */
  restored?: Partial<Record<'clone' | 'compact', () => unknown[]>>;
  /** getRunTypeId<T>() and getRunTypeId(sample): both shapes must give one id. */
  ids: [string, string];
  clone: [Prepare, Restore];
  compact: [Prepare, Restore];
}

export enum Color {
  Red = 'red',
  Blue = 'blue',
}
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

export const atomicRows: WireRow[] = [
  {
    name: 'string',
    samples: () => ['a', ''],
    ids: [getRunTypeId<string>(), getRunTypeId(firstString)],
    clone: [createPrepareForJsonFn<string>(), createRestoreFromJsonFn<string>()],
    compact: [
      createPrepareForJsonFn<string>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<string>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'number',
    samples: () => [1, -2.5, 0],
    ids: [getRunTypeId<number>(), getRunTypeId(firstNumber)],
    clone: [createPrepareForJsonFn<number>(), createRestoreFromJsonFn<number>()],
    compact: [
      createPrepareForJsonFn<number>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<number>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'boolean',
    samples: () => [true, false],
    ids: [getRunTypeId<boolean>(), getRunTypeId(firstBoolean)],
    clone: [createPrepareForJsonFn<boolean>(), createRestoreFromJsonFn<boolean>()],
    compact: [
      createPrepareForJsonFn<boolean>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<boolean>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'null',
    samples: () => [null],
    ids: [getRunTypeId<null>(), getRunTypeId(firstNull)],
    clone: [createPrepareForJsonFn<null>(), createRestoreFromJsonFn<null>()],
    compact: [
      createPrepareForJsonFn<null>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<null>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'undefined',
    samples: () => [undefined],
    ids: [getRunTypeId<undefined>(), getRunTypeId(firstUndefined)],
    clone: [createPrepareForJsonFn<undefined>(), createRestoreFromJsonFn<undefined>()],
    compact: [
      createPrepareForJsonFn<undefined>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<undefined>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'void',
    samples: () => [undefined],
    ids: [getRunTypeId<void>(), getRunTypeId(firstVoid)],
    clone: [createPrepareForJsonFn<void>(), createRestoreFromJsonFn<void>()],
    compact: [
      createPrepareForJsonFn<void>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<void>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'bigint',
    samples: () => [1n, -12345678901234567890n],
    ids: [getRunTypeId<bigint>(), getRunTypeId(firstBigint)],
    clone: [createPrepareForJsonFn<bigint>(), createRestoreFromJsonFn<bigint>()],
    compact: [
      createPrepareForJsonFn<bigint>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<bigint>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'string literal',
    samples: () => ['on'],
    ids: [getRunTypeId<'on'>(), getRunTypeId(firstLiteral)],
    clone: [createPrepareForJsonFn<'on'>(), createRestoreFromJsonFn<'on'>()],
    compact: [
      createPrepareForJsonFn<'on'>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<'on'>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'number literal',
    samples: () => [2],
    ids: [getRunTypeId<2>(), getRunTypeId(firstNumberLiteral)],
    clone: [createPrepareForJsonFn<2>(), createRestoreFromJsonFn<2>()],
    compact: [
      createPrepareForJsonFn<2>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<2>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'template literal',
    samples: () => ['id-1', 'id-2.5'],
    ids: [getRunTypeId<Template>(), getRunTypeId(firstTemplate)],
    clone: [createPrepareForJsonFn<Template>(), createRestoreFromJsonFn<Template>()],
    compact: [
      createPrepareForJsonFn<Template>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Template>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'string enum',
    samples: () => [Color.Red, Color.Blue],
    ids: [getRunTypeId<Color>(), getRunTypeId(firstColor)],
    clone: [createPrepareForJsonFn<Color>(), createRestoreFromJsonFn<Color>()],
    compact: [
      createPrepareForJsonFn<Color>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Color>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'number enum',
    samples: () => [Level.Low, Level.High],
    ids: [getRunTypeId<Level>(), getRunTypeId(firstLevel)],
    clone: [createPrepareForJsonFn<Level>(), createRestoreFromJsonFn<Level>()],
    compact: [
      createPrepareForJsonFn<Level>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Level>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'object',
    samples: () => [{a: 1}, {}],
    ids: [getRunTypeId<object>(), getRunTypeId(firstObject)],
    clone: [createPrepareForJsonFn<object>(), createRestoreFromJsonFn<object>()],
    compact: [
      createPrepareForJsonFn<object>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<object>(undefined, {strategy: 'compact'}),
    ],
  },
];

export const arrayRows: WireRow[] = [
  {
    name: 'array',
    samples: () => [['a', 'b'], []],
    ids: [getRunTypeId<string[]>(), getRunTypeId(['a'] as string[])],
    clone: [createPrepareForJsonFn<string[]>(), createRestoreFromJsonFn<string[]>()],
    compact: [
      createPrepareForJsonFn<string[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<string[]>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'array of undefined',
    samples: () => [[undefined, undefined], []],
    ids: [getRunTypeId<undefined[]>(), getRunTypeId([undefined] as undefined[])],
    clone: [createPrepareForJsonFn<undefined[]>(), createRestoreFromJsonFn<undefined[]>()],
    compact: [
      createPrepareForJsonFn<undefined[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<undefined[]>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'array of void',
    samples: () => [[undefined]],
    ids: [getRunTypeId<void[]>(), getRunTypeId([undefined] as void[])],
    clone: [createPrepareForJsonFn<void[]>(), createRestoreFromJsonFn<void[]>()],
    compact: [
      createPrepareForJsonFn<void[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<void[]>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'array with undefined items',
    samples: () => [['a', undefined], [undefined]],
    ids: [getRunTypeId<(string | undefined)[]>(), getRunTypeId(['a'] as (string | undefined)[])],
    clone: [createPrepareForJsonFn<(string | undefined)[]>(), createRestoreFromJsonFn<(string | undefined)[]>()],
    compact: [
      createPrepareForJsonFn<(string | undefined)[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<(string | undefined)[]>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'array of bigint',
    samples: () => [[1n, 2n]],
    ids: [getRunTypeId<bigint[]>(), getRunTypeId([1n] as bigint[])],
    clone: [createPrepareForJsonFn<bigint[]>(), createRestoreFromJsonFn<bigint[]>()],
    compact: [
      createPrepareForJsonFn<bigint[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<bigint[]>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'nested array',
    samples: () => [[[1], [], [2, 3]]],
    ids: [getRunTypeId<number[][]>(), getRunTypeId([[1]] as number[][])],
    clone: [createPrepareForJsonFn<number[][]>(), createRestoreFromJsonFn<number[][]>()],
    compact: [
      createPrepareForJsonFn<number[][]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<number[][]>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'readonly array',
    samples: () => [['a']],
    ids: [getRunTypeId<readonly string[]>(), getRunTypeId(['a'] as readonly string[])],
    clone: [createPrepareForJsonFn<readonly string[]>(), createRestoreFromJsonFn<readonly string[]>()],
    compact: [
      createPrepareForJsonFn<readonly string[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<readonly string[]>(undefined, {strategy: 'compact'}),
    ],
  },
];

export const objectRows: WireRow[] = [
  {
    name: 'interface',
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
  },
  {
    name: 'props holding undefined in a union',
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
  },
  {
    name: 'props only holding undefined',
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
  },
  {
    name: 'nested object',
    samples: () => [{a: {b: 1n, c: ['x']}}],
    ids: [getRunTypeId<NestedObject>(), getRunTypeId({a: {b: 1n, c: []}} as NestedObject)],
    clone: [createPrepareForJsonFn<NestedObject>(), createRestoreFromJsonFn<NestedObject>()],
    compact: [
      createPrepareForJsonFn<NestedObject>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<NestedObject>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'quoted keys',
    samples: () => [{'a-b': 'x'}, {'a-b': 'y', 'c d': 2}],
    ids: [getRunTypeId<QuotedKeys>(), getRunTypeId({'a-b': 'x'} as QuotedKeys)],
    clone: [createPrepareForJsonFn<QuotedKeys>(), createRestoreFromJsonFn<QuotedKeys>()],
    compact: [
      createPrepareForJsonFn<QuotedKeys>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<QuotedKeys>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'record',
    samples: () => [{a: 1, b: 2}, {}],
    ids: [getRunTypeId<NumberRecord>(), getRunTypeId({a: 1} as NumberRecord)],
    clone: [createPrepareForJsonFn<NumberRecord>(), createRestoreFromJsonFn<NumberRecord>()],
    compact: [
      createPrepareForJsonFn<NumberRecord>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<NumberRecord>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'record holding undefined in a union',
    samples: () => [{a: 'x', b: undefined}],
    ids: [getRunTypeId<MaybeRecord>(), getRunTypeId({a: 'x'} as MaybeRecord)],
    clone: [createPrepareForJsonFn<MaybeRecord>(), createRestoreFromJsonFn<MaybeRecord>()],
    compact: [
      createPrepareForJsonFn<MaybeRecord>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<MaybeRecord>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'index signature with props',
    samples: () => [{id: 1, x: 2}, {id: 2}],
    ids: [getRunTypeId<IndexWithProps>(), getRunTypeId({id: 1} as IndexWithProps)],
    clone: [createPrepareForJsonFn<IndexWithProps>(), createRestoreFromJsonFn<IndexWithProps>()],
    compact: [
      createPrepareForJsonFn<IndexWithProps>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<IndexWithProps>(undefined, {strategy: 'compact'}),
    ],
  },
];

export const wireRows: WireRow[] = [...atomicRows, ...arrayRows, ...objectRows];

export interface WireRowResults {
  ids: [string, string];
  /** Clone then compact: each prepared value, its JSON copy, and the restore of that copy beside its sample. **/
  values: {prepared: unknown; jsonCopy: unknown; restored: unknown; sample: unknown}[];
  /** With a mutate pair: the clone JSON text beside the mutate one, and the mutate restore of that text. **/
  mutate: {cloneText: string; mutateText: string; restored: unknown; sample: unknown}[];
}

/** Runs every strategy over the row's samples; the tests compare the pairs. **/
export function wireRowResults(row: WireRow, mutate?: [Prepare, Restore]): WireRowResults {
  const jsonCopy = (value: unknown): unknown => JSON.parse(JSON.stringify(value));
  const values: WireRowResults['values'] = [];
  for (const [strategy, [prepare, restore]] of [
    ['clone', row.clone],
    ['compact', row.compact],
  ] as const) {
    const samples = row.restored?.[strategy]?.() ?? row.samples();
    row.samples().forEach((sample, index) => {
      const prepared = prepare(sample);
      values.push({prepared, jsonCopy: jsonCopy(prepared), restored: restore(jsonCopy(prepared)), sample: samples[index]});
    });
  }
  if (!mutate) return {ids: row.ids, values, mutate: []};
  const samples = row.samples();
  // Mutate writes the clone JSON, so it restores what the clone restores.
  const restoredSamples = row.restored?.clone?.() ?? row.samples();
  const mutated = row.samples().map((sample, index) => {
    const cloneText = JSON.stringify(row.clone[0](samples[index]));
    const mutateText = JSON.stringify(mutate[0](sample));
    return {cloneText, mutateText, restored: mutate[1](JSON.parse(cloneText)), sample: restoredSamples[index]};
  });
  return {ids: row.ids, values, mutate: mutated};
}
