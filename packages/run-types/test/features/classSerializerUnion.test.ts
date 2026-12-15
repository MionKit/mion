// Class names must distinguish structurally identical union members; unregistered members remain plain objects.
// AGENTS.md requires both marker forms.

import {afterEach, describe, expect, it} from 'vitest';
import {createJsonEncoderFn, createJsonDecoderFn, createPrepareForJsonFn} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {clearClassSerializers} from '../../src/runtypes/classSerializerRegistry.ts';

afterEach(() => {
  clearClassSerializers();
});

// ---- Distinct-shape classes -------------------------------------------------

class Circle {
  constructor(public radius: number) {}
  area(): number {
    return Math.PI * this.radius * this.radius;
  }
}
class Square {
  constructor(public side: number) {}
  area(): number {
    return this.side * this.side;
  }
}
type Shape = Circle | Square;

function registerShapes(): void {
  registerClassSerializer(Circle, {deserialize: (d) => new Circle(d.radius)});
  registerClassSerializer(Square, {deserialize: (d) => new Square(d.side)});
}

describe('classSerializer union / distinct-shape classes (JSON)', () => {
  it('static — createJsonEncoderFn<Shape> reconstructs the right member', () => {
    registerShapes();
    const encode = createJsonEncoderFn<Shape>();
    const decode = createJsonDecoderFn<Shape>();

    const c = decode(encode(new Circle(2)) as string) as Circle;
    expect(c).toBeInstanceOf(Circle);
    expect(c.radius).toBe(2);
    expect(c.area()).toBeCloseTo(Math.PI * 4);

    const s = decode(encode(new Square(3)) as string) as Square;
    expect(s).toBeInstanceOf(Square);
    expect(s.side).toBe(3);
    expect(s.area()).toBe(9);
  });

  it('reflect — createJsonEncoderFn(value) reconstructs the right member', () => {
    registerShapes();
    const sample = new Circle(0) as Shape;
    const encode = createJsonEncoderFn(sample);
    const decode = createJsonDecoderFn(sample);

    expect(decode(encode(new Square(4)) as string)).toBeInstanceOf(Square);
    expect(decode(encode(new Circle(5)) as string)).toBeInstanceOf(Circle);
  });
});

// ---- SAME-shape classes (the type-id fold-in is what makes this sound) -------

class Vec {
  constructor(
    public x: number,
    public y: number
  ) {}
  kind(): string {
    return 'vec';
  }
}
class Loc {
  constructor(
    public x: number,
    public y: number
  ) {}
  kind(): string {
    return 'loc';
  }
}
type Pair = Vec | Loc;

function registerPair(): void {
  registerClassSerializer(Vec, {deserialize: (d) => new Vec(d.x, d.y)});
  registerClassSerializer(Loc, {deserialize: (d) => new Loc(d.x, d.y)});
}

describe('classSerializer union / same-shape classes distinguished by identity', () => {
  it('static (JSON) — a Vec and a Loc with identical fields reconstruct as their own class', () => {
    registerPair();
    const encode = createJsonEncoderFn<Pair>();
    const decode = createJsonDecoderFn<Pair>();

    const v = decode(encode(new Vec(1, 2)) as string) as Vec;
    expect(v).toBeInstanceOf(Vec);
    expect(v.kind()).toBe('vec');

    const l = decode(encode(new Loc(1, 2)) as string) as Loc;
    expect(l).toBeInstanceOf(Loc);
    expect(l.kind()).toBe('loc');
  });

  it('reflect (JSON) — same-shape members stay distinct through the union index', () => {
    registerPair();
    const sample: Pair = new Vec(0, 0);
    const encode = createJsonEncoderFn(sample);
    const decode = createJsonDecoderFn(sample);

    expect(decode(encode(new Vec(3, 4)) as string)).toBeInstanceOf(Vec);
    expect(decode(encode(new Loc(3, 4)) as string)).toBeInstanceOf(Loc);
  });
});

// ---- Class + plain object ---------------------------------------------------

class Coin {
  constructor(public cents: number) {}
  dollars(): number {
    return this.cents / 100;
  }
}
type Money = Coin | {note: string};

describe('classSerializer union / class + plain object', () => {
  it('static (JSON) — the class instance reconstructs, the plain object stays plain', () => {
    registerClassSerializer(Coin, {deserialize: (d) => new Coin(d.cents)});
    const encode = createJsonEncoderFn<Money>();
    const decode = createJsonDecoderFn<Money>();

    const coin = decode(encode(new Coin(250)) as string) as Coin;
    expect(coin).toBeInstanceOf(Coin);
    expect(coin.dollars()).toBe(2.5);

    const note = decode(encode({note: 'IOU'}) as string);
    expect(note).not.toBeInstanceOf(Coin);
    expect(note).toEqual({note: 'IOU'});
  });

  it('reflect (JSON) — class instance vs plain object round-trip', () => {
    registerClassSerializer(Coin, {deserialize: (d) => new Coin(d.cents)});
    const sample = new Coin(0) as Money;
    const encode = createJsonEncoderFn(sample);
    const decode = createJsonDecoderFn(sample);

    expect(decode(encode(new Coin(99)) as string)).toBeInstanceOf(Coin);
    expect(decode(encode({note: 'hi'}) as string)).toEqual({note: 'hi'});
  });
});

// ---- Unregistered union members fall back to plain objects ------------------

describe('classSerializer union / unregistered members fall back to plain objects', () => {
  it('static (JSON) — a class union with no registration decodes to plain objects (no throw)', () => {
    // No registerShapes() call.
    const encode = createJsonEncoderFn<Shape>();
    const decode = createJsonDecoderFn<Shape>();

    let decoded: unknown;
    expect(() => {
      decoded = decode(encode(new Circle(3)) as string);
    }).not.toThrow();
    expect(decoded).not.toBeInstanceOf(Circle);
    expect(decoded).toMatchObject({radius: 3});
  });

  it('reflect (JSON) — unregistered class union decodes to plain objects (no throw)', () => {
    const sample = new Circle(0) as Shape;
    const encode = createJsonEncoderFn(sample);
    const decode = createJsonDecoderFn(sample);

    let decoded: unknown;
    expect(() => {
      decoded = decode(encode(new Square(6)) as string);
    }).not.toThrow();
    expect(decoded).not.toBeInstanceOf(Square);
    expect(decoded).toMatchObject({side: 6});
  });
});

// ---- Base class + subclass in one union ----------------------------------------
//
// A subclass instance is ALSO `instanceof` its base, so an instance-identity arm
// list tried in declaration order would send a `Fatal` to the `Base` arm whenever
// `Base` is declared first. The encoder must try the exact constructor before any
// `instanceof` match, so each declared class gets its own instance back.

class BaseErr {
  constructor(public type: string) {}
}
class FatalErr extends BaseErr {
  readonly isFatal = true;
}
type BaseFirst = string | BaseErr | FatalErr;
type FatalFirst = string | FatalErr | BaseErr;

function registerErrs(): void {
  registerClassSerializer(BaseErr, {deserialize: (d) => new BaseErr(d.type)});
  registerClassSerializer(FatalErr, {deserialize: (d) => new FatalErr(d.type)});
}

describe('classSerializer union / a base class and its subclass', () => {
  it('static (JSON) — the subclass reconstructs as itself whichever member is declared first', () => {
    registerErrs();
    const encodeBaseFirst = createJsonEncoderFn<BaseFirst>();
    const decodeBaseFirst = createJsonDecoderFn<BaseFirst>();
    const fatal = decodeBaseFirst(encodeBaseFirst(new FatalErr('gate')) as string) as FatalErr;
    expect(fatal).toBeInstanceOf(FatalErr);
    expect(fatal.isFatal).toBe(true);
    expect(fatal.type).toBe('gate');
    const base = decodeBaseFirst(encodeBaseFirst(new BaseErr('soft')) as string) as BaseErr;
    expect(base).toBeInstanceOf(BaseErr);
    expect(base).not.toBeInstanceOf(FatalErr);
    expect(decodeBaseFirst(encodeBaseFirst('plain') as string)).toBe('plain');

    const encodeFatalFirst = createJsonEncoderFn<FatalFirst>();
    const decodeFatalFirst = createJsonDecoderFn<FatalFirst>();
    expect(decodeFatalFirst(encodeFatalFirst(new FatalErr('gate')) as string)).toBeInstanceOf(FatalErr);
    const base2 = decodeFatalFirst(encodeFatalFirst(new BaseErr('soft')) as string) as BaseErr;
    expect(base2).toBeInstanceOf(BaseErr);
    expect(base2).not.toBeInstanceOf(FatalErr);
  });

  it('reflect (JSON) — the subclass reconstructs as itself whichever member is declared first', () => {
    registerErrs();
    const sample = new BaseErr('x') as BaseFirst;
    const encode = createJsonEncoderFn(sample);
    const decode = createJsonDecoderFn(sample);
    const fatal = decode(encode(new FatalErr('gate')) as string) as FatalErr;
    expect(fatal).toBeInstanceOf(FatalErr);
    expect(fatal.isFatal).toBe(true);
    const base = decode(encode(new BaseErr('soft')) as string) as BaseErr;
    expect(base).toBeInstanceOf(BaseErr);
    expect(base).not.toBeInstanceOf(FatalErr);
  });
});

// ---- A serializer that writes null beside a nullish member --------------------

class Slot {
  constructor(public n: number) {}
}
type SlotOrNull = Slot | null;
type SlotOrUndefined = Slot | undefined;
type SlotPropOrNull = {a: Slot} | {a: null};

function registerSlot(): void {
  registerClassSerializer<Slot, string | null>(Slot, {
    serialize: (slot) => (slot.n === 0 ? null : String(slot.n)),
    deserialize: (wire) => new Slot(wire === null ? 0 : Number(wire)),
  });
}

// The union stays bare, so a serializer's null would read back as the null member.
describe('classSerializer union / a serializer that writes null beside null or undefined', () => {
  it('static — the class null is refused, other values round trip', () => {
    registerSlot();
    const encode = createJsonEncoderFn<SlotOrNull>();
    const decode = createJsonDecoderFn<SlotOrNull>();
    const mutate = createPrepareForJsonFn<SlotOrNull>(undefined, {strategy: 'mutate'});
    expect(() => encode(new Slot(0))).toThrow('class Slot returned null');
    expect(() => mutate(new Slot(0))).toThrow('class Slot returned null');
    expect(decode(encode(new Slot(7)) as string)).toEqual(new Slot(7));
    expect(decode(encode(null) as string)).toBeNull();
    expect(encode(new Slot(7))).toBe('"7"');
    const encodeU = createJsonEncoderFn<SlotOrUndefined>();
    expect(() => encodeU(new Slot(0))).toThrow('class Slot returned null');
    expect(createJsonDecoderFn<SlotOrUndefined>()(encodeU(new Slot(3)) as string)).toEqual(new Slot(3));
    // The same holds for a merged prop's candidates.
    const encodeP = createJsonEncoderFn<SlotPropOrNull>();
    const mutateP = createPrepareForJsonFn<SlotPropOrNull>(undefined, {strategy: 'mutate'});
    expect(() => encodeP({a: new Slot(0)})).toThrow('class Slot returned null');
    expect(() => mutateP({a: new Slot(0)})).toThrow('class Slot returned null');
    expect(createJsonDecoderFn<SlotPropOrNull>()(encodeP({a: new Slot(4)}) as string)).toEqual({a: new Slot(4)});
    expect(encodeP({a: null})).toBe('{"a":null}');
  });

  it('reflect — the class null is refused, other values round trip', () => {
    registerSlot();
    const sample = new Slot(1) as SlotOrNull;
    const encode = createJsonEncoderFn(sample);
    const decode = createJsonDecoderFn(sample);
    expect(() => encode(new Slot(0))).toThrow('class Slot returned null');
    expect(decode(encode(new Slot(7)) as string)).toEqual(new Slot(7));
    expect(decode(encode(null) as string)).toBeNull();
    const encodeP = createJsonEncoderFn({a: new Slot(1)} as SlotPropOrNull);
    expect(() => encodeP({a: new Slot(0)})).toThrow('class Slot returned null');
  });
});

// ---- A class nested in a union's object member -------------------------------

class Tick {
  constructor(public n: number) {}
}
type TickOrText = {a: Tick} | string;
type NestedTickOrNull = {a: {b: Tick}} | {a: null};

function registerTick(): void {
  registerClassSerializer<Tick, string>(Tick, {
    serialize: (tick) => `t${tick.n}`,
    deserialize: (wire) => new Tick(Number(wire.slice(1))),
  });
}

// The class's serializer owns its JSON, so the union is not passed through as is.
describe('classSerializer union / a class inside an object member', () => {
  it('static — mutate and the decoder run the serializer', () => {
    registerTick();
    const mutate = createPrepareForJsonFn<TickOrText>(undefined, {strategy: 'mutate'});
    const decode = createJsonDecoderFn<TickOrText>();
    expect(JSON.stringify(mutate({a: new Tick(1)}))).toBe('{"a":"t1"}');
    expect(decode('{"a":"t1"}')).toEqual({a: new Tick(1)});
    const mutateN = createPrepareForJsonFn<NestedTickOrNull>(undefined, {strategy: 'mutate'});
    expect(JSON.stringify(mutateN({a: {b: new Tick(3)}}))).toBe('{"a":{"b":"t3"}}');
    expect(createJsonDecoderFn<NestedTickOrNull>()('{"a":{"b":"t3"}}')).toEqual({a: {b: new Tick(3)}});
  });

  it('reflect — mutate and the decoder run the serializer', () => {
    registerTick();
    const sample = {a: new Tick(1)} as TickOrText;
    const mutate = createPrepareForJsonFn(sample, {strategy: 'mutate'});
    expect(JSON.stringify(mutate({a: new Tick(2)}))).toBe('{"a":"t2"}');
    expect(createJsonDecoderFn(sample)('{"a":"t2"}')).toEqual({a: new Tick(2)});
  });
});
