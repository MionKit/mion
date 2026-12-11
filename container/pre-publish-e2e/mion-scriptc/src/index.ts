// A flat typed app: `mion compile --target scriptc --scriptc-entry` builds it strict against the installed packages.
import {createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';

interface User {
  id: number;
  name: string;
}

const encodeUser = createJsonEncoderFn<User>();
const isUser = createValidateFn<User>(undefined, {typedInput: true});
const user: User = {id: 1, name: 'Ada'};
console.log(isUser(user), encodeUser(user));
