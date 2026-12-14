// The rows the scriptc target refuses: `any`, `unknown`, a method, a record of undefined, and every row's mutate pair.
// An any or unknown value is the caller's own JSON: mion passes it through, so the samples are JSON data.
import {createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
import type {
  Color,
  IndexWithProps,
  Level,
  MaybeRecord,
  NestedObject,
  NumberRecord,
  Person,
  Prepare,
  QuotedKeys,
  Restore,
  Template,
  UndefinedOnlyProps,
  UndefinedUnionProps,
  WireRow,
} from './wireTypesEveryNode.rows.ts';

// A method is not data: the wire leaves it out. scriptc cannot hold the sample's function.
type WithMethod = {a: string; m(): number};
type UndefinedRecord = Record<string, undefined>;

const firstAny = {a: 1} as any;
const firstUnknown = [1, 'a'] as unknown;

export const looseWireRows: WireRow[] = [
  {
    name: 'any',
    samples: () => [{a: 1}, [1, 'a'], 'a', null],
    ids: [getRunTypeId<any>(), getRunTypeId(firstAny)],
    clone: [createPrepareForJsonFn<any>(), createRestoreFromJsonFn<any>()],
    compact: [
      createPrepareForJsonFn<any>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<any>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'unknown',
    samples: () => [[1, 'a'], {b: [true]}, 2],
    ids: [getRunTypeId<unknown>(), getRunTypeId(firstUnknown)],
    clone: [createPrepareForJsonFn<unknown>(), createRestoreFromJsonFn<unknown>()],
    compact: [
      createPrepareForJsonFn<unknown>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<unknown>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'array of unknown',
    samples: () => [[1, 'a', {b: null}]],
    ids: [getRunTypeId<unknown[]>(), getRunTypeId([1] as unknown[])],
    clone: [createPrepareForJsonFn<unknown[]>(), createRestoreFromJsonFn<unknown[]>()],
    compact: [
      createPrepareForJsonFn<unknown[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<unknown[]>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'array of any',
    samples: () => [[{a: 1}, 'b']],
    ids: [getRunTypeId<any[]>(), getRunTypeId([1] as any[])],
    clone: [createPrepareForJsonFn<any[]>(), createRestoreFromJsonFn<any[]>()],
    compact: [
      createPrepareForJsonFn<any[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<any[]>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'object with a method',
    samples: () => [{a: 'x', m: () => 1}],
    restored: {clone: () => [{a: 'x'}], compact: () => [{a: 'x'}]},
    ids: [getRunTypeId<WithMethod>(), getRunTypeId({a: 'x', m: () => 1} as WithMethod)],
    clone: [createPrepareForJsonFn<WithMethod>(), createRestoreFromJsonFn<WithMethod>()],
    compact: [
      createPrepareForJsonFn<WithMethod>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<WithMethod>(undefined, {strategy: 'compact'}),
    ],
  },
  {
    name: 'record of undefined',
    samples: () => [{a: undefined}, {}],
    // A key only holding `undefined` is never on the wire.
    restored: {clone: () => [{}, {}], compact: () => [{}, {}]},
    ids: [getRunTypeId<UndefinedRecord>(), getRunTypeId({} as UndefinedRecord)],
    clone: [createPrepareForJsonFn<UndefinedRecord>(), createRestoreFromJsonFn<UndefinedRecord>()],
    compact: [
      createPrepareForJsonFn<UndefinedRecord>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UndefinedRecord>(undefined, {strategy: 'compact'}),
    ],
  },
];

/** Each row's mutate pair, by row name. **/
export const mutatePairs: Record<string, [Prepare, Restore]> = {
  string: [
    createPrepareForJsonFn<string>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<string>(undefined, {strategy: 'mutate'}),
  ],
  number: [
    createPrepareForJsonFn<number>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<number>(undefined, {strategy: 'mutate'}),
  ],
  boolean: [
    createPrepareForJsonFn<boolean>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<boolean>(undefined, {strategy: 'mutate'}),
  ],
  null: [
    createPrepareForJsonFn<null>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<null>(undefined, {strategy: 'mutate'}),
  ],
  undefined: [
    createPrepareForJsonFn<undefined>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<undefined>(undefined, {strategy: 'mutate'}),
  ],
  void: [
    createPrepareForJsonFn<void>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<void>(undefined, {strategy: 'mutate'}),
  ],
  bigint: [
    createPrepareForJsonFn<bigint>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<bigint>(undefined, {strategy: 'mutate'}),
  ],
  'string literal': [
    createPrepareForJsonFn<'on'>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<'on'>(undefined, {strategy: 'mutate'}),
  ],
  'number literal': [
    createPrepareForJsonFn<2>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<2>(undefined, {strategy: 'mutate'}),
  ],
  'template literal': [
    createPrepareForJsonFn<Template>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Template>(undefined, {strategy: 'mutate'}),
  ],
  'string enum': [
    createPrepareForJsonFn<Color>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Color>(undefined, {strategy: 'mutate'}),
  ],
  'number enum': [
    createPrepareForJsonFn<Level>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Level>(undefined, {strategy: 'mutate'}),
  ],
  object: [
    createPrepareForJsonFn<object>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<object>(undefined, {strategy: 'mutate'}),
  ],
  any: [
    createPrepareForJsonFn<any>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<any>(undefined, {strategy: 'mutate'}),
  ],
  unknown: [
    createPrepareForJsonFn<unknown>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<unknown>(undefined, {strategy: 'mutate'}),
  ],
  array: [
    createPrepareForJsonFn<string[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<string[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of undefined': [
    createPrepareForJsonFn<undefined[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<undefined[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of void': [
    createPrepareForJsonFn<void[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<void[]>(undefined, {strategy: 'mutate'}),
  ],
  'array with undefined items': [
    createPrepareForJsonFn<(string | undefined)[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<(string | undefined)[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of bigint': [
    createPrepareForJsonFn<bigint[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<bigint[]>(undefined, {strategy: 'mutate'}),
  ],
  'nested array': [
    createPrepareForJsonFn<number[][]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<number[][]>(undefined, {strategy: 'mutate'}),
  ],
  'readonly array': [
    createPrepareForJsonFn<readonly string[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<readonly string[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of unknown': [
    createPrepareForJsonFn<unknown[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<unknown[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of any': [
    createPrepareForJsonFn<any[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<any[]>(undefined, {strategy: 'mutate'}),
  ],
  interface: [
    createPrepareForJsonFn<Person>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Person>(undefined, {strategy: 'mutate'}),
  ],
  'props holding undefined in a union': [
    createPrepareForJsonFn<UndefinedUnionProps>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UndefinedUnionProps>(undefined, {strategy: 'mutate'}),
  ],
  'props only holding undefined': [
    createPrepareForJsonFn<UndefinedOnlyProps>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UndefinedOnlyProps>(undefined, {strategy: 'mutate'}),
  ],
  'nested object': [
    createPrepareForJsonFn<NestedObject>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<NestedObject>(undefined, {strategy: 'mutate'}),
  ],
  'quoted keys': [
    createPrepareForJsonFn<QuotedKeys>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<QuotedKeys>(undefined, {strategy: 'mutate'}),
  ],
  record: [
    createPrepareForJsonFn<NumberRecord>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<NumberRecord>(undefined, {strategy: 'mutate'}),
  ],
  'record of undefined': [
    createPrepareForJsonFn<UndefinedRecord>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UndefinedRecord>(undefined, {strategy: 'mutate'}),
  ],
  'record holding undefined in a union': [
    createPrepareForJsonFn<MaybeRecord>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<MaybeRecord>(undefined, {strategy: 'mutate'}),
  ],
  'index signature with props': [
    createPrepareForJsonFn<IndexWithProps>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<IndexWithProps>(undefined, {strategy: 'mutate'}),
  ],
  'object with a method': [
    createPrepareForJsonFn<WithMethod>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<WithMethod>(undefined, {strategy: 'mutate'}),
  ],
};
