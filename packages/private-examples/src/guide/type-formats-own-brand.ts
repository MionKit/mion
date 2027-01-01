import {createValidateFn} from '@mionjs/run-types';

type UserId = string & {readonly __brand: 'UserId'};
type Kilos = number & {readonly unit: 'kg'};
type Birthday = Date & {readonly __brand: 'Birthday'};

// checks the string, the number and the date, never the brand
export const isUserId = createValidateFn<UserId>();
export const isKilos = createValidateFn<Kilos>();
export const isBirthday = createValidateFn<Birthday>();

isUserId('usr_1'); // true
isKilos('10'); // false
isBirthday(new Date()); // true
