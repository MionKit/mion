import {createMionRouter, addStartMiddlewares, Routes} from '@mionjs/router';

const mion = createMionRouter();

const rateLimit = mion.rawMiddleware((ctx): void => {});
// top level, before initRoutes, with an object literal
addStartMiddlewares({rateLimit});

const auth = {auth: mion.middleware((ctx, token: string): void => {})};
const users = {getUser: mion.route((ctx, id: number): string => `user ${id}`)};

// object literals and spreads of consts: the build reads this order as written
export const api = mion.initRoutes({...auth, users} satisfies Routes);
