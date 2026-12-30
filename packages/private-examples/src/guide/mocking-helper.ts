import type {RunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

type User = {id: number; name: string};

// start-helper
// ✅ create the mock function where the type is written, then pass it on
const listOf = <T>(mock: () => T, count: number) =>
  Array.from({length: count}, () => mock());
const users = listOf(createMockDataFn<User>(), 3);

// ❌ throws: here the build cannot see the type of `schema`
const mockOf = (schema: RunType<unknown>) => createMockDataFn(schema)();
// end-helper

export {users, mockOf};
