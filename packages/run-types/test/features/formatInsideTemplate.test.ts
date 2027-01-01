// The build refuses a format or an object inside a template. Downgraded here, the rest of the template is still checked.
import {expect, it} from 'vitest';
import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';

it('a format inside a template is refused, in both call shapes and from a builder', () => {
  type Mail = `x-${TF.Email}`;
  const mail = 'x-a@b.co' as Mail;
  // @mion-downgrade-error format-invalid-params
  const checks = [createValidateFn<Mail>(), createValidateFn(mail), createValidateFn(RT.templateLiteral(['x-', TF.email()]))];
  for (const isMail of checks) {
    expect(isMail('x-a@b.co')).toBe(true);
    expect(isMail('y-a@b.co')).toBe(false);
  }
  // @mion-downgrade-error format-invalid-params
  const ids = [getRunTypeId<Mail>(), getRunTypeId(mail)];
  expect(ids[0]).toBe(ids[1]);
  expect(ids[0]).not.toBe(getRunTypeId<`x-${string}`>());
});

it('an object inside a template is refused, in both call shapes', () => {
  type Joined = `x-${string & {a: string}}`;
  const joined = 'x-1' as Joined;
  // @mion-downgrade-error data-object-joined-with-primitive
  const checks = [createValidateFn<Joined>(), createValidateFn(joined)];
  for (const isJoined of checks) expect([isJoined('x-1'), isJoined('1')]).toEqual([true, false]);
});
