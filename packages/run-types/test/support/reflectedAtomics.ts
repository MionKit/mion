import {getRunTypeId} from '@mionjs/run-types';

export type ReflectedPath = `reflected-${number}`;
export type ReflectedWord = `${string}-reflected`;

export const pathId = getRunTypeId<ReflectedPath>();
export const wordId = getRunTypeId('x-reflected' as ReflectedWord);
