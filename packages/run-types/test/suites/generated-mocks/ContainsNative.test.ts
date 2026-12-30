import {describe} from 'vitest';
import {CONTAINS} from './Contains.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: contains without await', () => {
  testGeneratedMocksNative(CONTAINS, MOCK_DIGESTS.CONTAINS);
});
