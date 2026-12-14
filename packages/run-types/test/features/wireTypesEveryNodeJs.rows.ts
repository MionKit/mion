// The rows the scriptc target refuses: `any` and `unknown`, and every row's mutate pair (prepare, restore).
// An any or unknown value is the caller's own JSON: mion passes it through, so the samples are JSON data.
import {createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
import type {Color, Level, Prepare, Restore, Template, WireRow} from './wireTypesEveryNode.rows.ts';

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
};
