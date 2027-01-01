// A function registered for a key's format answers for the key; an answer the key cannot hold is asked again, then left out.

import {afterEach, describe, expect, it} from 'vitest';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn, registerMockingFunction} from '@mionjs/run-types/mocking';
import {RunTypeKind} from '../../src/go-generated/runTypeKind.generated.ts';

type ByEmail = Record<TF.Email, number>;
type ById = Record<`id-${string}` & TF.String<{maxLength: 6}>, number>;

const emails = {'john@example.com': 1} as ByEmail;
const ids = {'id-1': 1} as ById;

const register = (answer: () => string | undefined) => {
  registerMockingFunction(RunTypeKind.string, answer);
  registerMockingFunction(RunTypeKind.templateLiteral, answer);
};

describe('a registered function answers for a record key', () => {
  afterEach(() => register(() => undefined));

  /** The keys drawn over some seeds, and how often the function was asked. */
  const drawn = (mock: (options: {mock: {seed: number}}) => object, answer: string) => {
    let asked = 0;
    register(() => {
      asked++;
      return answer;
    });
    const keys = new Set<string>();
    for (let seed = 0; seed < 20; seed++) for (const key of Object.keys(mock({mock: {seed}}))) keys.add(key);
    return {keys: [...keys], isAsked: asked > 0};
  };

  it('an answer that fits is the key', () => {
    for (const mock of [createMockDataFn<ByEmail>(), createMockDataFn(emails)]) {
      expect(drawn(mock, 'me@mion.io')).toEqual({keys: ['me@mion.io'], isAsked: true});
    }
    for (const mock of [createMockDataFn<ById>(), createMockDataFn(ids)]) {
      expect(drawn(mock, 'id-me')).toEqual({keys: ['id-me'], isAsked: true});
    }
  });

  it('a wrong answer is left out, never replaced, for a plain and a template key alike', () => {
    for (const mock of [createMockDataFn<ByEmail>(), createMockDataFn(emails)]) {
      expect(drawn(mock, 'nope')).toEqual({keys: [], isAsked: true});
    }
    for (const mock of [createMockDataFn<ById>(), createMockDataFn(ids)]) {
      for (const wrong of ['nope', 'id-too-long']) expect(drawn(mock, wrong)).toEqual({keys: [], isAsked: true});
    }
  });
});
