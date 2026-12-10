import {createMionRouter} from '@mionjs/router';

// Fail fast is on by default: invalid params return a 422 `parse-error` with no error list.
const mion = createMionRouter();

// Turn it off per route or middleware when raw HTTP callers need every field error.
export const routes = {
  createUser: mion.route(
    (ctx, name: string, age: number): string => `${name} (${age})`,
    {
      parseFailFast: false,
    }
  ),
  ping: mion.route((ctx, text: string): string => text),
};

// Or turn it off for the whole router:
// const mion = createMionRouter({parseFailFast: false});
