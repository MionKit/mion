import {
  createJsonEncoderFn,
  createJsonParseFn,
  createRemoveUnknownKeysFn,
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
const removeUnknownKeys = createRemoveUnknownKeysFn<User>();

function handle(raw: unknown): string {
  if (isUser(raw)) {
    // Converts the validated value to a fast native struct in scriptc (clean clone in JS).
    const cleanUser = removeUnknownKeys(raw);
    return `Hello, ${cleanUser.name}`;
  }
  throw new Error('Invalid user');
}
// end-scriptc-boundary

export {handle, wire};
