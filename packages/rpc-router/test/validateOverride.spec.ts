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

// Reads the value without a check, so it throws a TypeError on `null` and on a number.
interface Careless {
  validateOverrideCareless?: true;
  code: string;
}
overrideValidate<Careless>((v): v is Careless => (v as Careless).code.length === 2);

const mion = createMionRouter();
const fast = mion.route((ctx, ticket: Ticket): string => ticket.code);
const full = mion.route((ctx, ticket: Ticket): string => ticket.code, {parseFailFast: false});
const listed = mion.route((ctx, ticket: Listed): string => ticket.code, {parseFailFast: false});
const routes = {fast, full, listed};
const carelessFast = mion.route((ctx, ticket: Careless): string => ticket.code);
const carelessFull = mion.route((ctx, ticket: Careless): string => ticket.code, {parseFailFast: false});
const carelessMutate = mion.route((ctx, ticket: Careless): string => ticket.code, {parser: 'mutate'});
const plain = mion.route((ctx, count: number): number => count);
const carelessRoutes = {carelessFast, carelessFull, carelessMutate};
const refusedParams = (id: string) => ({
  [id]: {
    type: 'serialization-error',
    statusCode: 422,
    publicMessage: `Invalid params '${id}', can not deserialize. Parameters might be of the wrong type.`,
    errorData: {deserializeError: 'Parameters might be of the wrong type.'},
  },
});

const dispatch = (body: Record<string, unknown[]>, path: string, query?: string) => {
  const request = {headers: headersFromRecord({}), body: JSON.stringify(body)};
  return dispatchRoute(path, request.body, request.headers, headersFromRecord({}), request, {}, undefined, query);
};

describe('a route whose param type overrides validate', () => {
  beforeEach(() => {
    resetRouter();
    mion.initRoutes({...routes, ...carelessRoutes, plain});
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

  it('an override that throws on a wrong param answers as a refused param, with none of its own text', async () => {
    for (const id of Object.keys(carelessRoutes)) {
      for (const wrong of [null, 5]) {
        const response = await dispatch({[id]: [wrong]}, `/${id}`);
        expect(response.statusCode).toBe(422);
        expect(response.body[MION_ROUTES.thrownErrors]).toMatchObject(refusedParams(id));
        expect(JSON.stringify(response.body)).not.toMatch(/TypeError|Cannot read|stack/);
      }
      const next = await dispatch({[id]: [{code: 'ok'}]}, `/${id}`);
      expect(next.body[id]).toBe('ok');
    }
  });

  it('an override that throws stops a batch where any refused param does', async () => {
    registerBatches({
      after: {routes: ['plain', 'carelessFast']},
      before: {routes: ['carelessFast', 'plain']},
      ordinary: {routes: ['plain', 'fast']},
    });
    const after = await dispatch({plain: [1], carelessFast: [null]}, MION_BATCH_PATH, 'id=after');
    expect(after.body.plain).toBe(1);
    expect(after.body[MION_ROUTES.thrownErrors]).toMatchObject(refusedParams('carelessFast'));
    const before = await dispatch({carelessFast: [null], plain: [1]}, MION_BATCH_PATH, 'id=before');
    expect(before.body[MION_ROUTES.thrownErrors]).toMatchObject(refusedParams('carelessFast'));
    const ordinary = await dispatch({plain: ['x'], fast: [{code: 'ok'}]}, MION_BATCH_PATH, 'id=ordinary');
    expect(ordinary.body[MION_ROUTES.thrownErrors]).toMatchObject({plain: {type: 'parse-error'}});
    // The routes after the refused one do not run, in both.
    expect('plain' in before.body).toBe(false);
    expect('fast' in ordinary.body).toBe(false);
  });
});
