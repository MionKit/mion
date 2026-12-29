import {describe} from 'vitest';
import {OBJECT} from './Object.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: objects without await', () => {
  testGeneratedMocksNative(OBJECT, FROZEN_MOCKS.OBJECT);
});
