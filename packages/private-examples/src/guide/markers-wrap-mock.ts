import type {InjectTypeFnArgs} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

interface User {
  id: number;
  name: string;
}

// One random value of the type, for a test.
export function fakeOf<T>(id?: InjectTypeFnArgs<T, 'mock'>) {
  return createMockDataFn<T>(undefined, undefined, id)();
}

const user = fakeOf<User>(); // {id: 4821, name: 'k3Zp'}
