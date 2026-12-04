import {isMionThrownError} from '@mionjs/core';
import {initClient} from '@mionjs/client';
import type {MyApi} from './auth-user.routes.ts';

const {routes} = initClient<MyApi>({baseURL: 'http://localhost:3000'});

const [, , response] = await routes.users.getById('USER-123').call();

for (const thrown of response['@thrownErrors'] ?? []) {
  // mion's own errors are typed, data included
  if (isMionThrownError(thrown, 'validation-error'))
    console.log('invalid:', thrown.errorData?.typeErrors);
  else if (isMionThrownError(thrown, 'request-timeout'))
    console.log('timed out');
  // anything the server threw: its errorData is sent, typed unknown
  else console.log(thrown.type, thrown.errorData);
}
