// Nothing here may call createFormatTransformFn, nor reflect a third type: either would hide the case under test.

import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {staticId, valueId, type ReflectedStatic, type ReflectedValue} from '../../support/reflectedFormats.ts';

describe('mock applies the transform of a format another file reflected first', () => {
  it('static: createMockDataFn<T>()', () => {
    expect(getRTUtils().hasRunType(staticId)).toBe(true);
    expect(createMockDataFn<ReflectedStatic>()()).toBe('MIXEDSTATIC');
  });

  it('reflection: createMockDataFn(value)', () => {
    expect(getRTUtils().hasRunType(valueId)).toBe(true);
    const value = 'V' as ReflectedValue;
    expect(createMockDataFn(value)()).toBe('MIXEDVALUE');
  });
});
