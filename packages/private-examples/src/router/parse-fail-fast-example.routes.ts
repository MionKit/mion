import {createMionRouter} from '@mionjs/router';

// pass {parseFailFast: false} here for the whole router
const mion = createMionRouter();

export const routes = {
  createUser: mion.route(
    (ctx, name: string, age: number): string => `${name} (${age})`,
    {
      parseFailFast: false,
    }
  ),
  // uses the router default (fail-fast)
  ping: mion.route((ctx, text: string): string => text),
};
