// Any JS value as one canonical text, so two processes can compare what a generated function did to it.
// Two values share a text only when a caller could not tell them apart: encodeResult.unit.test.ts lists the pairs.

import {PARSE_VALIDATION_ERROR_PREFIX} from '../../../src/runtypes/parseError.ts';
import {controlledCode} from '../type/diagOracle.ts';

/** Each object of an input with its number, in visit order. **/
export type Identities = ReadonlyMap<object, number>;

export type Outcome = {returned: unknown} | {threw: unknown};

const ENGINE_ERRORS = [TypeError, RangeError, ReferenceError, SyntaxError, EvalError, URIError];
const ENGINE_ERROR_PROTOTYPES: ReadonlySet<unknown> = new Set(ENGINE_ERRORS.map((error) => error.prototype));

const BUILT_INS: readonly {name: string; prototype: object}[] = [
  Object,
  Array,
  Map,
  Set,
  WeakMap,
  WeakSet,
  Date,
  RegExp,
  URL,
  Promise,
  Function,
  ArrayBuffer,
  SharedArrayBuffer,
  DataView,
  Int8Array,
  Uint8Array,
  Uint8ClampedArray,
  Int16Array,
  Uint16Array,
  Int32Array,
  Uint32Array,
  Float32Array,
  Float64Array,
  BigInt64Array,
  BigUint64Array,
  Error,
  ...ENGINE_ERRORS,
];
const BUILT_IN_NAMES: ReadonlyMap<object, string> = new Map(BUILT_INS.map(({name, prototype}) => [prototype, name]));

const TEMPORAL_CLASSES = [
  Temporal.Instant,
  Temporal.PlainDate,
  Temporal.PlainDateTime,
  Temporal.PlainMonthDay,
  Temporal.PlainTime,
  Temporal.PlainYearMonth,
  Temporal.ZonedDateTime,
];
const isTemporal = (value: object): boolean => TEMPORAL_CLASSES.some((temporal) => value instanceof temporal);

/** One by one: a duration's text writes 1000 milliseconds and 1 second the same. **/
const DURATION_FIELDS = [
  'years',
  'months',
  'weeks',
  'days',
  'hours',
  'minutes',
  'seconds',
  'milliseconds',
  'microseconds',
  'nanoseconds',
] as const;

/** An error of the engine's own classes: its text quotes generated local names, so only its class can be compared. **/
export function isEngineError(err: unknown): boolean {
  if (!(err instanceof Error) || !ENGINE_ERROR_PROTOTYPES.has(Object.getPrototypeOf(err))) return false;
  const {message} = err;
  return !message.startsWith(PARSE_VALIDATION_ERROR_PREFIX) && !message.startsWith('[mion]') && !controlledCode(message);
}

/** `before` and `after` encode an input around a call, `result` what the call answered. **/
type Role = 'before' | 'after' | 'result';

class ResultEncoder {
  readonly identities = new Map<object, number>();
  private readonly role: Role;
  private readonly inputs: Identities;
  private out = '';

  constructor(role: Role, inputs: Identities = new Map()) {
    this.role = role;
    this.inputs = inputs;
  }

  encode(value: unknown): string {
    this.value(value);
    return this.out;
  }

  private push(text: string): void {
    this.out += text;
  }

  private value(value: unknown): void {
    switch (typeof value) {
      case 'undefined':
        return this.push('undefined');
      case 'boolean':
        return this.push(String(value));
      case 'string':
        return this.push(JSON.stringify(value));
      case 'number':
        return this.push(Object.is(value, -0) ? '-0' : String(value));
      case 'bigint':
        return this.push(`${value}n`);
      case 'symbol':
        return this.symbol(value);
      case 'function':
      case 'object':
        return value === null ? this.push('null') : this.object(value);
    }
  }

  private symbol(value: symbol): void {
    const registered = Symbol.keyFor(value) === undefined ? '' : '.for';
    this.push(`Symbol${registered}(${value.description === undefined ? '' : JSON.stringify(value.description)})`);
  }

  private object(value: object): void {
    const input = this.inputs.get(value);
    if (this.role === 'result' && input !== undefined) return this.push(`input#${input}`);
    const seen = this.identities.get(value);
    if (seen !== undefined) return this.push(`ref#${seen}`);
    const id = this.identities.size;
    this.identities.set(value, id);
    // Silent for an object still in its place, so an untouched input reads the same before and after.
    if (this.role === 'after' && input !== id) this.push(input === undefined ? 'new ' : `was#${input} `);
    if (typeof value === 'function') return this.push(`function ${JSON.stringify(value.name)}`);
    const prototype = Object.getPrototypeOf(value) as object | null;
    this.prototype(prototype);
    // Most values: nothing but their keys, so none of the class checks below.
    if (prototype === Object.prototype || prototype === Array.prototype) return this.ownKeys(value);
    if (value instanceof Error) return this.error(value);
    try {
      this.contents(value);
    } catch (err) {
      // `{}` given the prototype of a Map, as a clone may build: the engine refuses to read it as one.
      if (!(err instanceof TypeError)) throw err;
      this.push('(not a real one)');
    }
    // The items of a view are its bytes.
    if (!ArrayBuffer.isView(value)) this.ownKeys(value);
  }

  private prototype(prototype: object | null): void {
    if (prototype === null) return this.push('<null>');
    const builtIn = BUILT_IN_NAMES.get(prototype);
    if (builtIn !== undefined) return this.push(`<${builtIn}>`);
    const constructor = Object.getOwnPropertyDescriptor(prototype, 'constructor')?.value as unknown;
    if (typeof constructor === 'function' && constructor.prototype === prototype) {
      this.push(`<class ${constructor.name} extends `);
      this.prototype(Object.getPrototypeOf(prototype) as object | null);
      return this.push('>');
    }
    // Made for one value (an inherited key), so its own keys count.
    this.push('<proto ');
    this.object(prototype);
    this.push('>');
  }

  private contents(value: object): void {
    if (value instanceof Date) this.push(`(${value.getTime()})`);
    else if (value instanceof URL) this.push(`(${JSON.stringify(value.href)})`);
    else if (value instanceof RegExp) this.push(`(${String(value)})`);
    else if (value instanceof Map) this.entries([...(value as Map<unknown, unknown>)].flat(1));
    else if (value instanceof Set) this.entries([...(value as Set<unknown>)]);
    else if (value instanceof ArrayBuffer || value instanceof SharedArrayBuffer) this.bytes(new Uint8Array(value));
    else if (ArrayBuffer.isView(value)) this.bytes(new Uint8Array(value.buffer, value.byteOffset, value.byteLength));
    else if (value instanceof Temporal.Duration) this.push(`(${DURATION_FIELDS.map((field) => value[field]).join(' ')})`);
    else if (isTemporal(value)) this.push(`(${String(value)})`);
  }

  private bytes(bytes: Uint8Array): void {
    this.push(`(${bytes.length}:${Buffer.from(bytes).toString('hex')})`);
  }

  private entries(items: unknown[]): void {
    this.push('(');
    for (const item of items) {
      this.value(item);
      this.push(';');
    }
    this.push(')');
  }

  /** Never the stack. **/
  private error(err: Error): void {
    if (isEngineError(err)) return;
    this.push(`(${JSON.stringify(err.message)})`);
    this.ownKeys(err, ['stack', 'message']);
  }

  private ownKeys(value: object, skipped: readonly PropertyKey[] = []): void {
    this.push('{');
    for (const key of Reflect.ownKeys(value)) {
      if (skipped.includes(key)) continue;
      const descriptor = Object.getOwnPropertyDescriptor(value, key)!;
      if (typeof key === 'symbol') this.symbol(key);
      else this.push(JSON.stringify(key));
      if (!descriptor.enumerable) this.push('!hidden');
      if (descriptor.writable === false) this.push('!readonly');
      if (!descriptor.configurable) this.push('!fixed');
      this.push(':');
      // A getter is never called: it would run code the function under test did not.
      if ('value' in descriptor) this.value(descriptor.value);
      else this.push(`accessor${descriptor.get ? ' get' : ''}${descriptor.set ? ' set' : ''}`);
      this.push(',');
    }
    this.push('}');
  }
}

export function encodeInput(value: unknown): {text: string; identities: Identities} {
  const encoder = new ResultEncoder('before');
  return {text: encoder.encode(value), identities: encoder.identities};
}

/** The input after the call: equal to its text before when the call changed nothing. **/
export function encodeInputAfter(value: unknown, before: Identities): string {
  return new ResultEncoder('after', before).encode(value);
}

/** An input object prints as its number: its content is in the input's own text. **/
export function encodeOutcome(outcome: Outcome, inputs: Identities): string {
  const encoder = new ResultEncoder('result', inputs);
  return 'threw' in outcome ? `threw ${encoder.encode(outcome.threw)}` : encoder.encode(outcome.returned);
}
