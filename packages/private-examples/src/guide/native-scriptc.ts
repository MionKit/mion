import {
  createJsonEncoderFn,
  createJsonParseFn,
  createScriptcCastFn,
} from '@mionjs/run-types';

// start-scriptc-app
type User = {id: number; name: string; createdAt: Date};

const parseUser = createJsonParseFn<User>();
const encodeUser = createJsonEncoderFn<User>();

// builds a native User struct in one pass
const user = parseUser(
  '{"id":1,"name":"Ada","createdAt":"2026-05-01T12:00:00.000Z"}'
);
const wire = encodeUser(user);
// end-scriptc-app

// start-scriptc-boundary
const castUser = createScriptcCastFn<User>();

function handle(raw: unknown): string {
  // builds a native User struct in scriptc and throws TypeError on wrong shapes
  const cleanUser = castUser(raw);
  return `Hello, ${cleanUser.name}`;
}
// end-scriptc-boundary

export {handle, wire};
