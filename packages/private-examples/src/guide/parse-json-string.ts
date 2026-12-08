import {createJsonParseFn} from '@mionjs/run-types';

type Order = {id: number; placedAt: Date; total: bigint};

// start-json-parse
const parseOrderJson = createJsonParseFn<Order>();

// parses JSON, restores Date and bigint, and validates in one pass
const order = parseOrderJson(
  '{"id":42,"placedAt":"2026-05-01T12:00:00.000Z","total":"1999"}'
);
// end-json-parse

export {order};
