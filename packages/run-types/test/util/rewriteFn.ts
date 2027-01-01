import type {InjectTypeFnArgs, RunType} from '@mionjs/run-types';
import {getRTFunction} from '@mionjs/run-types/runtime';

/** The rewrite of a live value, as mocks and the router call it: it has no factory of its own. **/
export function rewriteFn<T>(schema: RunType<T>, id?: InjectTypeFnArgs<T, 'formatTransform'>): (value: unknown) => any;
export function rewriteFn<T>(val?: T, id?: InjectTypeFnArgs<T, 'formatTransform'>): (value: unknown) => any;
export function rewriteFn(_source?: unknown, id?: unknown): (value: unknown) => any {
  return getRTFunction<'formatTransform'>(id);
}
