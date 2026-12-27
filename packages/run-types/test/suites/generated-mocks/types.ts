import type {RunType} from '@mionjs/run-types';
import type {MockOptions} from '@mionjs/run-types/mocking';
import type {RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import type {AnyMockTypeFn} from '../validation/types.ts';

/** `createMockDataFn` brings the generated function, `getRunType` the node the walker reads. */
export interface MockShape {
  mock: AnyMockTypeFn;
  runType: RunType<unknown>;
}

export interface GeneratedMockCase {
  title: string;
  kind: RunTypeKindName;
  /** `createMockDataFn<T>()`. */
  static: () => MockShape;
  /** `createMockDataFn(value)`. */
  value: () => MockShape;
  /** Compared too, after the defaults. */
  options?: Partial<MockOptions>[];
}
