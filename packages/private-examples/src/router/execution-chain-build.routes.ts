import {createMionRouter, addStartMiddlewares, Routes} from '@mionjs/router';

const mion = createMionRouter();

const rateLimit = mion.rawMiddleware((ctx): void => {});
addStartMiddlewares({rateLimit});

const auth = {auth: mion.middleware((ctx, token: string): void => {})};
const users = {getUser: mion.route((ctx, id: number): string => `user ${id}`)};

export const api = mion.initRoutes({...auth, users} satisfies Routes);
