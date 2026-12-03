import {createMionRouter, Routes} from '@mionjs/router';
import {IncomingMessage, ServerResponse} from 'node:http';

const mion = createMionRouter();

const routes = {
  // typed with the platform's own classes
  poweredBy: mion.rawMiddleware(
    (ctx, request: IncomingMessage, response: ServerResponse): void => {
      if (request.method === 'POST') response.setHeader('x-powered-by', 'mion');
    }
  ),
  sayHello: mion.route((ctx, name: string): string => `Hello ${name}`),
} satisfies Routes;

export const api = mion.initRoutes(routes);
