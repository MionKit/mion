import {createParseFn} from '@mionjs/run-types';

type Order = {id: number; placedAt: Date};

// start-parse-value
const parseOrder = createParseFn<Order>();

// decodes and validates an already-parsed JSON value
const raw: unknown = JSON.parse(
  '{"id":42,"placedAt":"2026-05-01T12:00:00.000Z"}'
);
const order = parseOrder(raw);
// end-parse-value

export {order};
