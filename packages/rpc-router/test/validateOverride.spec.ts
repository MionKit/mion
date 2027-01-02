/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// A route reads its params with parse, which asks the user's `overrideValidate`.
import {describe, it, expect, beforeEach} from 'vitest';
import {MION_BATCH_PATH, MION_ROUTES} from '@mionjs/core';
import {overrideGetValidationErrors, overrideValidate} from '@mionjs/run-types';
import {createMionRouter, resetRouter} from '../src/router.ts';
import {dispatchRoute} from '../src/dispatch.ts';
import {registerBatches} from '../src/batches.ts';
import {headersFromRecord} from '../src/lib/headers.ts';

interface Ticket {
  validateOverrideTicket?: true;
  code: string;
}
overrideValidate<Ticket>((v): v is Ticket => (v as Ticket).code === 'ok');

interface Listed {
  validateOverrideListed?: true;
  code: string;
}
overrideValidate<Listed>((v): v is Listed => (v as Listed).code === 'ok');
overrideGetValidationErrors<Listed>((value, path, errors) => {
  const list = errors ?? [];
  if ((value as Listed).code !== 'ok') list.push({path: [...(path ?? []), 'code'], expected: 'string'});
  return list;
});

const mion = createMionRouter();
const fast = mion.route((ctx, ticket: Ticket): string => ticket.code);
const full = mion.route((ctx, ticket: Ticket): string => ticket.code, {parseFailFast: false});
const listed = mion.route((ctx, ticket: Listed): string => ticket.code, {parseFailFast: false});
const routes = {fast, full, listed};

const dispatch = (body: Record<string, unknown[]>, path: string, query?: string) => {
  const request = {headers: headersFromRecord({}), body: JSON.stringify(body)};
  return dispatchRoute(path, request.body, request.headers, headersFromRecord({}), request, {}, undefined, query);
};

describe('a route whose param type overrides validate', () => {
  beforeEach(() => {
    resetRouter();
    mion.initRoutes(routes);
  });

  it('takes the param the override accepts', async () => {
    for (const id of Object.keys(routes)) {
      const response = await dispatch({[id]: [{code: 'ok'}]}, `/${id}`);
      expect(response.hasErrors).toBe(false);
      expect(response.body[id]).toBe('ok');
    }
  });

  it('fail-fast on: answers with the parse error', async () => {
    const response = await dispatch({fast: [{code: 'no'}]}, '/fast');
    expect(response.body[MION_ROUTES.thrownErrors]).toMatchObject({fast: {type: 'parse-error'}});
  });

  it('fail-fast off: answers with a general message, as no errors function says what is wrong', async () => {
    const response = await dispatch({full: [{code: 'no'}]}, '/full');
    expect(response.body[MION_ROUTES.thrownErrors]).toMatchObject({
      full: {type: 'serialization-error', publicMessage: expect.stringContaining('Parameters might be of the wrong type.')},
    });
  });

  it('fail-fast off: lists the errors of overrideGetValidationErrors', async () => {
    const response = await dispatch({listed: [{code: 'no'}]}, '/listed');
    expect(response.body[MION_ROUTES.thrownErrors]).toMatchObject({
      listed: {type: 'validation-error', errorData: {typeErrors: [{path: [0, 'code'], expected: 'string'}]}},
    });
  });

  it('a batch refuses only the param the override refuses', async () => {
    registerBatches({two: {routes: ['fast', 'listed']}});
    const response = await dispatch({fast: [{code: 'no'}], listed: [{code: 'ok'}]}, MION_BATCH_PATH, 'id=two');
    expect(response.body[MION_ROUTES.thrownErrors]).toMatchObject({fast: {type: 'parse-error'}});
    expect(response.body.fast).toBeUndefined();
  });
});
