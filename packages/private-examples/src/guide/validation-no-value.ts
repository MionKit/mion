import {createValidateFn} from '@mionjs/run-types';

// start-no-value
type Cat = {id: string; name: string};
type Owner = {id: number; email: string};

// `id` cannot be a string and a number, so it is `never`
// @mion-expect-error data-only-types-no-value
const isCatWithOwner = createValidateFn<Cat & Owner>();
isCatWithOwner({id: '1', name: 'Tom', email: 'a@b.com'}); // false, always

// the member with a `never` is never matched
const isCatOrNothing = createValidateFn<{gone: never} | Cat>();
isCatOrNothing({id: '1', name: 'Tom'}); // true
// end-no-value

export {isCatWithOwner, isCatOrNothing};
