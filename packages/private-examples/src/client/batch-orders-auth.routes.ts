import {HeadersSubset, FatalError} from '@mionjs/core';
import {createMionRouter, Routes} from '@mionjs/router';
import {getSession} from './session.ts';

const mion = createMionRouter();

export type User = {id: string; name: string};
export type Order = {id: string; userId: string; totalUSD: number};

const routes = {
  // the client sends a trace id with every request, the server echoes it back
  trace: mion.headersMiddleware(
    (ctx, {headers}: HeadersSubset<'X-Trace-Id'>): string =>
      headers['X-Trace-Id']
  ),
  // runs before every route; a returned FatalError ends the request and stays typed
  auth: mion.middleware((ctx): void | FatalError<'not-authorized'> => {
    if (!getSession(ctx.request.headers.get('cookie')))
      return new FatalError({
        publicMessage: 'Not Authorized',
        type: 'not-authorized',
      });
  }),
  users: {
    getById: mion.route((ctx, id: string): User => ({id, name: 'John'})),
  },
  orders: {
    getById: mion.route(
      (ctx, id: string): Order => ({id, userId: 'USER-123', totalUSD: 120})
    ),
  },
} satisfies Routes;

const myApi = mion.initRoutes(routes);

export type MyApi = typeof myApi;
