import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {FORMAT_STRING, FORMAT_NUMBER, FORMAT_BIGINT, FORMAT_NESTED} from './Format.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

type HalfSample = TF.String<{maxLength: 49; mockSamples: ['\uD800']}>;

describe('generated mocks: value formats without await', () => {
  testGeneratedMocksNative(FORMAT_STRING, FROZEN_MOCKS.FORMAT_STRING);
  testGeneratedMocksNative(FORMAT_NUMBER, FROZEN_MOCKS.FORMAT_NUMBER);
  testGeneratedMocksNative(FORMAT_BIGINT, FROZEN_MOCKS.FORMAT_BIGINT);
  testGeneratedMocksNative(FORMAT_NESTED, FROZEN_MOCKS.FORMAT_NESTED);

  it('a sample of half a character', () => {
    for (const mock of [createMockDataFn<HalfSample>(), createMockDataFn('x' as HalfSample)]) {
      const value: string = mock();
      expect([value.length, value.charCodeAt(0)]).toEqual([1, 0xd800]);
    }
  });
});
