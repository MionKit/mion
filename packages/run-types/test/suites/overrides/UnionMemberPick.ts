// The member a union value is written as is asked through its override: a member it refuses takes no value, whatever keys it keeps.

import {expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn, overrideValidate} from '@mionjs/run-types';

type Wider = {unionPickId: string; unionPickExtra: string};
overrideValidate<Wider>((v): v is Wider => (v as Wider | undefined)?.unionPickExtra === 'ok');
type WithWider = {p: {unionPickId: string}} | {p: Wider};

type PickKey = string & {readonly __brand: 'unionPickKey'};
overrideValidate<PickKey>((v): v is PickKey => v === 'first' || v === 'ok');
type WithRecord = {p: {first: number}} | {p: Record<PickKey, number>};

const wider = (extra: string): any => ({p: {unionPickId: 'i', unionPickExtra: extra}});
const record = (key: string): any => ({p: {first: 1, [key]: 2}});

export function registerUnionMemberPickCase() {
  for (const strategy of ['clone', 'compact'] as const) {
    it(`UnionMemberPick — ${strategy}: a union member with an override`, () => {
      const encode =
        strategy === 'clone'
          ? createJsonEncoderFn<WithWider>()
          : createJsonEncoderFn<WithWider>(undefined, {strategy: 'compact'});
      const decode =
        strategy === 'clone'
          ? createJsonDecoderFn<WithWider>()
          : createJsonDecoderFn<WithWider>(undefined, {strategy: 'compact'});
      const parse =
        strategy === 'clone' ? createJsonParseFn<WithWider>() : createJsonParseFn<WithWider>(undefined, {strategy: 'compact'});
      const kept = encode(wider('ok'))!;
      expect(decode(kept)).toStrictEqual(wider('ok'));
      expect(parse(kept)).toStrictEqual(wider('ok'));
      const refused = encode(wider('no'))!;
      expect(decode(refused)).toStrictEqual({p: {unionPickId: 'i'}});
      expect(parse(refused)).toStrictEqual({p: {unionPickId: 'i'}});
    });
    it(`UnionMemberPick — ${strategy}: a record member whose key type has an override`, () => {
      const encode =
        strategy === 'clone'
          ? createJsonEncoderFn<WithRecord>()
          : createJsonEncoderFn<WithRecord>(undefined, {strategy: 'compact'});
      const decode =
        strategy === 'clone'
          ? createJsonDecoderFn<WithRecord>()
          : createJsonDecoderFn<WithRecord>(undefined, {strategy: 'compact'});
      const parse =
        strategy === 'clone' ? createJsonParseFn<WithRecord>() : createJsonParseFn<WithRecord>(undefined, {strategy: 'compact'});
      const kept = encode(record('ok'))!;
      expect(decode(kept)).toStrictEqual(record('ok'));
      expect(parse(kept)).toStrictEqual(record('ok'));
      const refused = encode(record('no'))!;
      expect(decode(refused)).toStrictEqual({p: {first: 1}});
      expect(parse(refused)).toStrictEqual({p: {first: 1}});
    });
  }
}
