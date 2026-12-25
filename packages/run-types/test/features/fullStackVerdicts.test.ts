// A value that fills the call stack ends in a RangeError from `validate` too, never in a `false`.

import {describe, expect, it} from 'vitest';
import type * as TF from '@mionjs/run-types/formats';
import {createValidateFn} from '@mionjs/run-types';

interface CountLoop {
  count: number;
  next?: CountLoop;
}
interface PatternLoop {
  pattern: TF.RegexString;
  next?: PatternLoop;
}
interface JsonLoop {
  json: TF.String<{contentMediaType: 'application/json'}>;
  next?: JsonLoop;
}
interface Base64Loop {
  json: TF.String<{contentMediaType: 'application/json'; contentEncoding: 'base64'}>;
  next?: Base64Loop;
}

function loop<T extends object>(fields: T): T & {next: unknown} {
  const node = {...fields, next: undefined as unknown};
  node.next = node;
  return node;
}

/** The stack fills at another place for each starting depth, so one call proves nothing. **/
function atManyDepths(run: () => unknown): void {
  const startAt = (depth: number): unknown => (depth === 0 ? run() : startAt(depth - 1));
  for (let depth = 0; depth < 300; depth += 7) expect(() => startAt(depth)).toThrow(RangeError);
}

describe('a value that fills the stack', () => {
  it('throws from validate too', () => {
    const validate = createValidateFn<CountLoop>();
    atManyDepths(() => validate(loop({count: 1})));
  });

  it('never answers false because a regex check ran out of stack (static)', () => {
    const validate = createValidateFn<PatternLoop>();
    atManyDepths(() => validate(loop({pattern: 'a+'})));
    expect(validate({pattern: '('})).toBe(false);
  });

  it('never answers false because a regex check ran out of stack (reflection)', () => {
    const value = loop({pattern: 'a+'}) as unknown as PatternLoop;
    const validate = createValidateFn(value);
    atManyDepths(() => validate(value));
  });

  // V8 keeps a pattern it read before, and reports a stack that fills while it reads a new one as a SyntaxError.
  it('never answers false because the engine had no stack left to read a new pattern', () => {
    const validate = createValidateFn<PatternLoop>();
    for (let run = 0; run < 10; run++) {
      let value: PatternLoop | undefined;
      for (let i = 0; i < 20_000; i++) value = {pattern: `a${run}-${i}(b|c)+`, next: value};
      expect(() => validate(value)).toThrow(RangeError);
    }
  });

  it('never answers false because a JSON text check ran out of stack', () => {
    const validateJson = createValidateFn<JsonLoop>();
    atManyDepths(() => validateJson(loop({json: '{"a":1}'})));
    expect(validateJson({json: '{'})).toBe(false);
    const validateBase64 = createValidateFn<Base64Loop>();
    atManyDepths(() => validateBase64(loop({json: btoa('{"a":1}')})));
    expect(validateBase64({json: '%'})).toBe(false);
  });
});
