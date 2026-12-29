// One plain value for a generated mock: the answer `values` gives for it, or a draw within its settings.

import {registerPureFnFactory} from '../runtypes/pureFn.ts';
import {
  mockBigintOfId,
  mockBooleanOfId,
  mockDateOfId,
  mockNumberOfId,
  mockStringOfId,
} from '../runtypes/pure-fn-ids.generated.ts';
import type {RTUtils} from '../runtypes/rtUtils.ts';
import {mockBigint, mockBoolean, mockDate, mockInt, mockNumber, mockString} from './mockDraw-pure-fns.ts';
import type {BigintDraw, BooleanDraw, DateDraw, NumberDraw, StringDraw} from './mockDraw-pure-fns.ts';
import type {MockAnswer, MockCall} from './mockTypes.ts';

export type NumberOf = (call: MockCall, ask: MockAnswer<number> | {min?: number; max?: number} | undefined) => number;
export type DateOf = (call: MockCall, ask: MockAnswer<Date> | {min?: Date; max?: Date} | undefined) => Date;
export type StringOf = (call: MockCall, ask: MockAnswer<string> | undefined) => string;
export type BooleanOf = (call: MockCall, ask: MockAnswer<boolean> | undefined) => boolean;
export type BigintOf = (call: MockCall, ask: MockAnswer<bigint> | undefined) => bigint;

export const mockNumberOf = registerPureFnFactory(function (utl: RTUtils) {
  const number = utl.getPureFn(mockNumber) as NumberDraw;
  return function _mock_number_of(call: MockCall, ask: MockAnswer<number> | {min?: number; max?: number} | undefined): number {
    if (ask === undefined) return number(call.r, call.o.minNumber, call.o.maxNumber);
    if (typeof ask === 'function') return ask(call.f.context(call.r));
    const min = ask.min ?? call.o.minNumber ?? 0;
    const max = ask.max ?? call.o.maxNumber ?? 10000;
    if (min > max) throw call.f.limits(ask, min, max);
    // The draw goes in whole steps from `min`, so a fraction can pass `max`.
    return Math.min(number(call.r, min, max), max);
  };
}, mockNumberOfId);

export const mockDateOf = registerPureFnFactory(function (utl: RTUtils) {
  const date = utl.getPureFn(mockDate) as DateDraw;
  return function _mock_date_of(call: MockCall, ask: MockAnswer<Date> | {min?: Date; max?: Date} | undefined): Date {
    if (ask === undefined) return date(call.r, call.o.minDate, call.o.maxDate);
    if (typeof ask === 'function') return ask(call.f.context(call.r));
    const min = ask.min ?? call.o.minDate;
    const max = ask.max ?? call.o.maxDate;
    if (Number(min ?? 0) > Number(max ?? call.r.now()))
      throw call.f.limits(ask, new Date(min ?? 0), new Date(max ?? call.r.now()));
    return date(call.r, min, max);
  };
}, mockDateOfId);

export const mockStringOf = registerPureFnFactory(function (utl: RTUtils) {
  const string = utl.getPureFn(mockString) as StringDraw;
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_string_of(call: MockCall, ask: MockAnswer<string> | undefined): string {
    if (typeof ask === 'function') return ask(call.f.context(call.r));
    const {o, r} = call;
    return string(r, o.stringLength ?? int(r, 1, o.maxRandomStringLength), o.stringCharSet || String(call.d.stringCharSet));
  };
}, mockStringOfId);

export const mockBooleanOf = registerPureFnFactory(function (utl: RTUtils) {
  const boolean = utl.getPureFn(mockBoolean) as BooleanDraw;
  return function _mock_boolean_of(call: MockCall, ask: MockAnswer<boolean> | undefined): boolean {
    return typeof ask === 'function' ? ask(call.f.context(call.r)) : boolean(call.r);
  };
}, mockBooleanOfId);

export const mockBigintOf = registerPureFnFactory(function (utl: RTUtils) {
  const bigint = utl.getPureFn(mockBigint) as BigintDraw;
  return function _mock_bigint_of(call: MockCall, ask: MockAnswer<bigint> | undefined): bigint {
    return typeof ask === 'function' ? ask(call.f.context(call.r)) : bigint(call.r, call.o.minNumber, call.o.maxNumber);
  };
}, mockBigintOfId);
