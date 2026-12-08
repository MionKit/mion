import {initClient, batch} from '@mionjs/client';
import type {MyApi} from './batch-orders.routes.ts';

const {routes} = initClient<MyApi>({baseURL: 'http://localhost:3000'});

const [[user, userError, response], [order, orderError, sameResponse]] =
  await batch([
    routes.users.getById('USER-123'),
    routes.orders.getById('ORDER-1'),
  ]).call();

console.log(response === sameResponse); // true, one response per batch

if (userError) console.log('User error:', userError.publicMessage);
else if (user) console.log('User:', user.name);

if (orderError) console.log('Order error:', orderError.publicMessage);
else if (order) console.log('Order total:', order.totalUSD);

// both slots are empty when the error happened outside the routes
if (response['@thrownErrors'])
  console.log('Batch failed:', response['@thrownErrors'][0].publicMessage);
