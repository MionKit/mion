// A registration with `serialize` states its wire type `W`. Each `assertions...` body is type-only, referenced but never
// invoked; `@ts-expect-error` pins a rejection, and a line that compiles again surfaces as TS2578.
import {expect, test} from 'vitest';
import {registerClassSerializer, type ClassSerializerHandler} from '../../src/runtypes/classSerializerRegistry.ts';

class Ticket {
  constructor(public seat: number) {}
}

class Seat {
  row = 0;
  toJSON(): any {
    return this.row;
  }
}

test('type-only assertions are referenced (no runtime work here)', () => {
  expect(typeof assertionsWireTypeRequired).toBe('function');
  expect(typeof assertionsWireTypeIsJson).toBe('function');
  expect(typeof assertionsHandlerVariable).toBe('function');
});

function assertionsWireTypeRequired(): void {
  registerClassSerializer<Ticket, string>(Ticket, {
    serialize: (ticket) => String(ticket.seat),
    deserialize: (seat) => new Ticket(Number(seat)),
  });
  // @ts-expect-error — W left out: it is never inferred from the lambda
  registerClassSerializer(Ticket, {serialize: (ticket) => String(ticket.seat), deserialize: (seat) => new Ticket(Number(seat))});
}

function assertionsWireTypeIsJson(): void {
  // @ts-expect-error — a Date is not JSON: it is written as a string
  registerClassSerializer<Ticket, Date>(Ticket, {serialize: () => new Date(), deserialize: () => new Ticket(1)});
  // @ts-expect-error — nested too
  registerClassSerializer<Ticket, {at: Date}>(Ticket, {serialize: () => ({at: new Date()}), deserialize: () => new Ticket(1)});
  // @ts-expect-error — a bigint is not JSON
  registerClassSerializer<Ticket, bigint>(Ticket, {serialize: () => 1n, deserialize: () => new Ticket(1)});
  // @ts-expect-error — a Date W, even when serialize writes its JSON string: deserialize would get a string
  registerClassSerializer<Ticket, Date>(Ticket, {serialize: () => '', deserialize: (at) => new Ticket(at.getTime())});
  // @ts-expect-error — nested too
  registerClassSerializer<Ticket, {at: Date}>(Ticket, {serialize: () => ({at: ''}), deserialize: () => new Ticket(1)});
  // @ts-expect-error — a bigint W written as a string
  registerClassSerializer<Ticket, bigint>(Ticket, {serialize: () => '1', deserialize: () => new Ticket(1)});
}

function assertionsWireTypeRequiredForAny(): void {
  // @ts-expect-error — W left out, even when serialize returns any
  registerClassSerializer(Seat, {serialize: (seat) => seat.toJSON()});
}

function assertionsHandlerVariable(): void {
  // A typed handler variable keeps its halves optional; W comes from its type.
  const handler: ClassSerializerHandler<Seat, number> = {serialize: (seat) => seat.row};
  registerClassSerializer<Seat, number>(Seat, handler);
  assertionsWireTypeRequiredForAny();
}
