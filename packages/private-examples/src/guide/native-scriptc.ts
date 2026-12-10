import {
  createJsonEncoderFn,
  createJsonParseFn,
  createScriptcCastFn,
  createValidateFn,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

// start-scriptc-app
type User = {id: number; name: string; email: TF.Email; createdAt: Date};

const parseUser = createJsonParseFn<User>();
const encodeUser = createJsonEncoderFn<User>();

// builds a native User struct in one pass
const user = parseUser(
  '{"id":1,"name":"Ada","email":"ada@example.com","createdAt":"2026-05-01T12:00:00.000Z"}'
);
const wire = encodeUser(user);
// end-scriptc-app

// start-scriptc-boundary
const castUser = createScriptcCastFn<User>();
// checks RunTypes metadata (TF.Email) without boxing the native User struct
const hasValidUserMeta = createValidateFn<User>(undefined, {typedInput: true});

function handle(raw: unknown): string {
  // builds a native User struct in scriptc and throws TypeError on wrong shapes
  const cleanUser = castUser(raw);
  if (!hasValidUserMeta(cleanUser)) throw new Error('Invalid email');
  return `Hello, ${cleanUser.name}`;
}
// end-scriptc-boundary

export {handle, wire};
