import {createMionRouter, Routes, type CallContext} from '@mionjs/router';
import {getSessionUser, type AuthUser} from './myAuth.ts';

// an inferred return type would be only `null`
type SharedData = {me: AuthUser | null};
const newSharedData = (): SharedData => ({me: null});

const mion = createMionRouter({sharedDataFactory: newSharedData});

// a handler written apart types its context: a bare CallContext has no shared data
function sayHello(ctx: CallContext<SharedData>): string {
  return `Hello ${ctx.shared.me?.name}`; // written by auth below
}

const routes = {
  auth: mion.middleware(async (ctx): Promise<void> => {
    const cookie = ctx.request.headers.get('cookie');
    ctx.shared.me = (await getSessionUser(cookie)) ?? null;
  }),
  sayHello: mion.route(sayHello),
} satisfies Routes;

export const api = mion.initRoutes(routes);
