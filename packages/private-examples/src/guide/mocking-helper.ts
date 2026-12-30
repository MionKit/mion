import type {RunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

type User = {id: number; name: string};

// start-helper
const listOf = <T>(mock: () => T, count: number) =>
  Array.from({length: count}, () => mock());
const users = listOf(createMockDataFn<User>(), 3); // ✅ the build sees `User`

// ❌ throws `No mock function was compiled for type ...`: the type is only known at run time
const mockOf = (schema: RunType<unknown>) => createMockDataFn(schema)();
// end-helper

export {users, mockOf};
