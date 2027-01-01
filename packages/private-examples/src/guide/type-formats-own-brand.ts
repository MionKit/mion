import {createValidateFn} from '@mionjs/run-types';

type UserId = string & {readonly __brand: 'UserId'};
type Kilos = number & {readonly unit: 'kg'};

// checks a string and a number, the brand is only for TypeScript
export const isUserId = createValidateFn<UserId>();
export const isKilos = createValidateFn<Kilos>();

isUserId('usr_1'); // true
isKilos('10'); // false
