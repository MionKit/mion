import {HeadersSubset, isRpcError} from '@mionjs/core';
import {initClient, batch} from '@mionjs/client';
import type {MyApi} from './batch-orders-auth.routes.ts';

const {routes, middlewares} = initClient<MyApi>({
  baseURL: 'http://localhost:3000',
});

// one trace id for the whole batch
middlewares.trace.onRequest((trace) =>
  trace(new HeadersSubset({'X-Trace-Id': crypto.randomUUID()}))
);

const [[user, userError, response], [order, orderError]] = await batch([
  routes.users.getById('USER-123'),
  routes.orders.getById('ORDER-1'),
]).call();

if (isRpcError(response.auth))
  console.log('Auth failed:', response.auth.publicMessage);
if (response.trace) console.log('Trace:', response.trace);

if (!userError) console.log('User:', user?.name);
if (!orderError) console.log('Order:', order?.id);
