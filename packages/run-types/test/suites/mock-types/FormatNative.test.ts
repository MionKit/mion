import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {FORMAT_STRING, FORMAT_NUMBER, FORMAT_BIGINT, FORMAT_NESTED} from './Format.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

type HalfSample = TF.String<{maxLength: 49; mockSamples: ['\uD800']}>;

describe('mocks: value formats in a native build', () => {
  testMocksNative(FORMAT_STRING, MOCK_DIGESTS.FORMAT_STRING);
  testMocksNative(FORMAT_NUMBER, MOCK_DIGESTS.FORMAT_NUMBER);
  testMocksNative(FORMAT_BIGINT, MOCK_DIGESTS.FORMAT_BIGINT);
  testMocksNative(FORMAT_NESTED, MOCK_DIGESTS.FORMAT_NESTED);

  it('a sample of half a character', () => {
    for (const mock of [createMockDataFn<HalfSample>(), createMockDataFn('x' as HalfSample)]) {
      const value: string = mock();
      expect([value.length, value.charCodeAt(0)]).toEqual([1, 0xd800]);
    }
  });
});
