// The row harness the wire types suites share: each row keeps its own T inside row<T>(), so one table holds every type.
import {expect} from 'vitest';
import type {PrepareForJsonFn, RestoreFromJsonFn} from '@mionjs/run-types';

/** What the tests read from a row: the row's T stays inside `row<T>()`, so one table holds every type. **/
export interface WireRow {
  name: string;
  /** getRunTypeId<T>() and getRunTypeId(sample): both shapes must give one id. **/
  ids: [string, string];
  samples: () => unknown[];
  /** What the mutate restore gives back for each sample: what the clone one does, unless the row says otherwise. **/
  mutateRestored: () => unknown[];
  /** Each sample's clone and compact JSON text, as this target writes them. **/
  texts: () => WireTexts;
  /** Each sample's clone and compact JSON text, written out: every target must write these bytes. **/
  json: WireTexts;
  /** Each prepared value, its JSON copy, and the restore of that copy beside its sample. **/
  cloneResults: () => WireValue[];
  compactResults: () => WireValue[];
}

export interface WireTexts {
  clone: string[];
  compact: string[];
}

export interface WireValue {
  /** The sample handed to prepare: a noop encoder gives it back as it is. **/
  input: unknown;
  prepared: unknown;
  jsonCopy: unknown;
  restored: unknown;
  sample: unknown;
}

/** One row's samples and functions, all typed by the row's own T. **/
interface RowSpec<T, E extends (value: T) => unknown, D extends (json: unknown) => unknown> extends Pick<
  WireRow,
  'name' | 'ids' | 'json'
> {
  /** Fresh values on each call: the mutate strategy rewrites its input. **/
  samples: () => T[];
  /** What restore gives back where the wire holds less than a sample (a key only holding `undefined`). **/
  restored?: {clone?: () => T[]; compact?: () => T[]; mutate?: () => unknown[]};
  clone: [E, D];
  compact: [(value: T) => unknown, D];
}

/** An enum the row files share, so no rows file imports another's rows. **/
export enum Color {
  Red = 'red',
  Blue = 'blue',
}

const jsonCopy = (value: unknown): unknown => JSON.parse(JSON.stringify(value));

function textsOf<T, F extends (value: T) => unknown>(samples: T[], encode: F): string[] {
  return samples.map((sample) => JSON.stringify(encode(sample)));
}

function resultsOf<T, F extends (value: T) => unknown, D extends (json: unknown) => unknown>(
  samples: T[],
  [encode, decode]: [F, D],
  restored: T[]
): WireValue[] {
  return samples.map((input, index) => {
    const prepared: unknown = encode(input);
    const expected: unknown = index < restored.length ? restored[index] : input;
    return {input, prepared, jsonCopy: jsonCopy(prepared), restored: decode(jsonCopy(prepared)), sample: expected};
  });
}

// E and D keep each row's own fn types: scriptc compiles no JSONShape<T> or DataOnly<T> inside a generic fn.
export function row<
  T,
  E extends (value: T) => unknown = PrepareForJsonFn<T>,
  D extends (json: unknown) => unknown = RestoreFromJsonFn<T>,
>(spec: RowSpec<T, E, D>): WireRow {
  return {
    name: spec.name,
    ids: spec.ids,
    json: spec.json,
    samples: () => spec.samples(),
    mutateRestored: () => spec.restored?.mutate?.() ?? spec.restored?.clone?.() ?? spec.samples(),
    texts: () => ({clone: textsOf(spec.samples(), spec.clone[0]), compact: textsOf(spec.samples(), spec.compact[0])}),
    cloneResults: () => resultsOf(spec.samples(), spec.clone, spec.restored?.clone?.() ?? []),
    compactResults: () => resultsOf(spec.samples(), spec.compact, spec.restored?.compact?.() ?? []),
  };
}

/** Each prepared value is already what JSON holds, and its restore gives back the sample. **/
export function expectRoundTrip(values: WireValue[]): void {
  for (const value of values) {
    expect(value.jsonCopy).toStrictEqual(value.prepared);
    expect(value.restored).toStrictEqual(value.sample);
  }
}
