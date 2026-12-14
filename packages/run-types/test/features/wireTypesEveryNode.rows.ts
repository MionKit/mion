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

export const wireRows: WireRow[] = [...atomicRows];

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
  for (const [prepare, restore] of [row.clone, row.compact]) {
    const samples = row.samples();
    row.samples().forEach((sample, index) => {
      const prepared = prepare(sample);
      values.push({prepared, jsonCopy: jsonCopy(prepared), restored: restore(jsonCopy(prepared)), sample: samples[index]});
    });
  }
  if (!mutate) return {ids: row.ids, values, mutate: []};
  const samples = row.samples();
  const mutated = row.samples().map((sample, index) => {
    const cloneText = JSON.stringify(row.clone[0](samples[index]));
    const mutateText = JSON.stringify(mutate[0](sample));
    return {cloneText, mutateText, restored: mutate[1](JSON.parse(cloneText)), sample: samples[index]};
  });
  return {ids: row.ids, values, mutate: mutated};
}
