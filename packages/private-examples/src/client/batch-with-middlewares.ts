import {HeadersSubset, isRpcError} from '@mionjs/core';
import {initClient, batch} from '@mionjs/client';
import type {MyApi} from './batch-orders-auth.routes.ts';

const {routes, middlewares} = initClient<MyApi>({
  baseURL: 'http://localhost:3000',
});

// runs once per batch, so the whole batch shares one trace id
middlewares.trace.onRequest((trace) =>
  trace(new HeadersSubset({'X-Trace-Id': crypto.randomUUID()}))
);

const [[user, userError, response], [order, orderError]] = await batch([
  routes.users.getById('USER-123'),
  routes.orders.getById('ORDER-1'),
]).call();

// one response for the whole batch
if (isRpcError(response.auth))
  console.log('Auth failed:', response.auth.publicMessage);
if (response.trace) console.log('Trace:', response.trace);
if (response['@thrownErrors'])
  console.log('Request failed:', response['@thrownErrors'][0].publicMessage);

if (!userError) console.log('User:', user?.name);
if (!orderError) console.log('Order:', order?.id);
