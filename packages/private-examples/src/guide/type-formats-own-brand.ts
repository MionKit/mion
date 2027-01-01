import {createValidateFn} from '@mionjs/run-types';

type UserId = string & {readonly __brand: 'UserId'};
type Kilos = number & {readonly unit: 'kg'};

// checks the string and the number, never the brand
export const isUserId = createValidateFn<UserId>();
export const isKilos = createValidateFn<Kilos>();

isUserId('usr_1'); // true
isKilos('10'); // false
