// No value of these types exists, and a native build throws on the cast that stands in for one.
import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {TWO_ARMS} from './Union.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

type Impossible = {a: never} | {b: never};

const impossible = {} as Impossible;

export const UNION_NODE: Record<string, GeneratedMockCase> = {
  impossible: {
    title: 'only arms no value fits: every one is picked, and throws',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Impossible>(), runType: getRunType<Impossible>()}),
    value: () => ({mock: createMockDataFn(impossible), runType: getRunType(impossible)}),
    options: TWO_ARMS,
  },
};
