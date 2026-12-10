import {
  createJsonEncoderFn,
  createJsonParseFn,
  createValidateFn,
} from '@mionjs/run-types';

// start-scriptc-app
type User = {id: number; name: string; createdAt: Date};

const parseUser = createJsonParseFn<User>();
const encodeUser = createJsonEncoderFn<User>();

// Parses the JSON string and builds a native User struct in one pass.
const user = parseUser(
  '{"id":1,"name":"Ada","createdAt":"2026-05-01T12:00:00.000Z"}'
);
const wire = encodeUser(user);
// end-scriptc-app

// start-scriptc-boundary
const isUser = createValidateFn<User>();

function greet(u: User): string {
  return `Hello, ${u.name}`;
}

function handle(input: unknown): string {
  // Passing a validated value into a typed parameter converts it to a native struct.
  if (isUser(input)) return greet(input);
  throw new Error('Invalid user');
}
// end-scriptc-boundary

export {handle, wire};
