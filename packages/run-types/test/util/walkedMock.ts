import type {RunType} from '../../src/runtypes/types.ts';
import type {ResolvedMockOptions} from '../../src/mocking/mockTypes.ts';
import {isImpossible} from '../../src/mocking/childMatch.ts';
import {impossibleError} from '../../src/mocking/mockValues.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';

/** The walker's mock, with the check `createMockDataFn` makes first. **/
export function walkedMock(runType: RunType, options: ResolvedMockOptions): unknown {
  if (isImpossible(runType)) throw impossibleError(runType.kind as number);
  return mockRunType(runType, options, []);
}
