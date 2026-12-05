import {createMionRouter, Routes, type CallContext} from '@mionjs/router';
import {getSessionUser, type AuthUser} from './myAuth.ts';

// an inferred return type would be only `null`
const newSharedData = (): {me: AuthUser | null} => ({me: null});
type SharedData = ReturnType<typeof newSharedData>;

const mion = createMionRouter({sharedDataFactory: newSharedData});

// written apart from the router: a bare CallContext has no shared data, so the context names its type
function sayBye(ctx: CallContext<SharedData>): string {
  return `Bye ${ctx.shared.me?.name}`;
}

const routes = {
  auth: mion.middleware(async (ctx): Promise<void> => {
    const cookie = ctx.request.headers.get('cookie');
    ctx.shared.me = (await getSessionUser(cookie)) ?? null;
  }),
  sayHello: mion.route((ctx): string => `Hello ${ctx.shared.me?.name}`), // written by auth above
  sayBye: mion.route(sayBye),
} satisfies Routes;

export const api = mion.initRoutes(routes);
