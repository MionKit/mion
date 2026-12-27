import type {RunType} from '@mionjs/run-types';
import type {MockOptions, MockTypeFn} from '@mionjs/run-types/mocking';
import type {RunTypeKindName} from '../../src/go-generated/runTypeKind.generated.ts';

/** `createMockDataFn` brings the generated function, `getRunType` the node the walker reads. */
export interface MockShape {
  mock: (options?: Parameters<MockTypeFn>[0]) => unknown;
  runType: RunType<unknown>;
}

export interface GeneratedMockCase {
  title: string;
  kind: RunTypeKindName;
  /** `createMockDataFn<T>()`. */
  static: () => MockShape;
  /** `createMockDataFn(value)`. */
  value: () => MockShape;
  /** How many lists sit in each other, when more than one. */
  levels?: number;
  /** Compared too, after the defaults. */
  options?: Partial<MockOptions>[];
}
