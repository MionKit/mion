import {describe, it, expect, beforeEach} from 'vitest';
import {createMionRouter, resetRouter} from '../src/router.ts';
import {dispatchRoute} from '../src/dispatch.ts';
import {headersFromRecord} from '../src/lib/headers.ts';
import {HeadersSubset, MION_ROUTES} from '@mionjs/core';

// A static build sends params as an object keyed by position and union envelopes as `{i: 'index', v: payload}`.
// The router takes both that and the tuple form, in every build.
describe('params sent as an object keyed by position', () => {
  beforeEach(() => resetRouter());
  const mion = createMionRouter();

  const call = (id: string, params: unknown, headers: Record<string, string> = {}) => {
    const body = JSON.stringify({[id]: params});
    return dispatchRoute(`/${id}`, body, headersFromRecord(headers), headersFromRecord({}), {body} as any, {});
  };
  const errorType = (response: Awaited<ReturnType<typeof call>>, id: string) =>
    (response.body[MION_ROUTES.thrownErrors] as any)?.[id]?.type;

  const routes = {
    join: mion.route((ctx, a: string, b?: number, ...rest: string[]): string => `${a}|${b}|${rest.join(',')}`),
    when: mion.route((ctx, at: Date | string): string => (at instanceof Date ? `date:${at.toISOString()}` : `str:${at}`)),
    none: mion.route((ctx): string => 'none'),
  };

  it('answers the same for the tuple and the object form', async () => {
    mion.initRoutes(routes);
    const pairs: [unknown, unknown][] = [
      [['x'], {'0': 'x'}],
      [['x', 2], {'0': 'x', '1': 2}],
      [['x', null, 'a', 'b'], {'0': 'x', '2': ['a', 'b']}],
      [['x', 3, 'a'], {'0': 'x', '1': 3, '2': ['a']}],
    ];
    for (const [tuple, object] of pairs) {
      const fromTuple = await call('join', tuple);
      const fromObject = await call('join', object);
      expect(fromObject.hasErrors).toBe(false);
      expect(fromObject.body.join).toEqual(fromTuple.body.join);
    }
    expect((await call('join', {'0': 'x', '2': ['a', 'b']})).body.join).toBe('x|undefined|a,b');
    expect((await call('none', {})).body.none).toBe('none');
  });

  it('decodes a union envelope sent either way', async () => {
    mion.initRoutes(routes);
    const iso = '2026-12-03T00:00:00.000Z';
    const fromTuple = await call('when', [[1, iso]]);
    expect(fromTuple.body.when).toBe(`date:${iso}`);
    expect((await call('when', {'0': {i: '1', v: iso}})).body.when).toBe(`date:${iso}`);
    expect((await call('when', [{i: '0', v: 'plain'}])).body.when).toBe('str:plain');
    expect(errorType(await call('when', {'0': {i: '9', v: 'plain'}}), 'when')).toBe('serialization-error');
  });

  it('ignores a key past the last param, refuses a rest value that is not an array', async () => {
    mion.initRoutes(routes);
    expect((await call('join', {'0': 'x', '3': 'y'})).body.join).toBe('x|undefined|');
    expect(errorType(await call('join', {'0': 'x', '2': 'not-an-array'}), 'join')).toBe('serialization-error');
    for (const params of [{a: 'x'}, {'00': 'x'}]) {
      expect(errorType(await call('join', params), 'join')).toBe('validation-error');
    }
  });

  it('reads a headers middleware body sent as an object', async () => {
    const auth = mion.headersMiddleware((ctx, h: HeadersSubset<'Authorization'>, scope: string): void => {
      if (h.headers.Authorization !== `${scope}-ok`) throw new Error('denied');
    });
    mion.initRoutes({auth, ...routes});
    const body = JSON.stringify({auth: {'0': 'admin'}, none: []});
    const response = await dispatchRoute(
      '/none',
      body,
      headersFromRecord({Authorization: 'admin-ok'}),
      headersFromRecord({}),
      {body} as any,
      {}
    );
    expect(response.hasErrors).toBe(false);
    expect(response.body.none).toBe('none');
  });
});
