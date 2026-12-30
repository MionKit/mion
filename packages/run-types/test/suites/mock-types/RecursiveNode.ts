// Apart from Recursive.ts: a bag of a native build cannot lack the limit.

import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {likely, rest} from './Recursive.ts';
import {runTypeOf} from '../../util/mockCase.ts';
import type {Rest} from './Recursive.ts';
import type {MockCase} from '../../util/mockCase.ts';

const {maxMockRecursion: _limit, ...noLimit} = {...defaultMockOptions, maxRandomItemsLength: 1};
const unlimited = noLimit as MockOptions;

export const RECURSIVE_NODE: Record<string, MockCase> = {
  rest_no_limit: {
    title: 'a rest of itself, a slot bag without a limit',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<Rest>(), runType: runTypeOf(getRunTypeId<Rest>())}),
    value: () => ({mock: createMockDataFn(rest), runType: runTypeOf(getRunTypeId(rest))}),
    options: [{tupleOptions: [unlimited, unlimited]}, {tupleOptions: [likely, unlimited]}],
  },
};
