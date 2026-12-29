// "Does this candidate match the child schema?" for the mock walker's rejection sampling (mockType.ts: contains /
// patternProperties / propertyNames). The child's own validator answers, which a generated mock brings with it.
// Without one, the rules below do; the generated VALIDATORS never use them.
// Where a format's exact acceptance is expensive to reproduce the tests here are deliberately LOOSE: an over-match
// costs a retry, an under-match would let through a candidate the real validator rejects, failing `validate(mock())`.
// Anything this walker cannot honestly test THROWS with the escape hatch named, never a silent guess.

import type {ValidateFn} from '../createRTFunctions.ts';
import type {RunType} from '../runtypes/types.ts';
import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';
import {RunTypeKind, RunTypeSubKind} from '../go-generated/runTypeKind.generated.ts';
import type {RunTypeKindValue} from '../go-generated/runTypeKind.generated.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {getFnHash} from '../fnHash.ts';
import {structuralFormatAccepts} from './structuralFormat.ts';
import {isMultipleOf} from './mockFormatDraws-pure-fns.ts';
import type {IsMultipleOf} from './mockFormatDraws-pure-fns.ts';
import {stringParamsAccept} from './stringParamsAccept.ts';
import type {TemplateLiteralEnvelope, TemplateLiteralPlaceholder} from './mockTypes.ts';
import {samplingError} from './samplingError.ts';

const MAX_MATCH_DEPTH = 16;
const VALIDATE_HASH = getFnHash('validate');

export function childSchemaMatches(value: unknown, child: RunType): boolean {
  // By its exact key: a validator built with options (`numberMode: 'typeof'`) answers another way.
  const validator = getRTUtils().getRT<ValidateFn>(`${VALIDATE_HASH}_${child.id}`);
  // The validator of `never` and of a type that is no data always throws.
  if (validator && validator.alwaysThrowMessage === undefined) return validator.isNoop === true || validator.fn(value);
  return childMatchVisitor(value, child, 0);
}

function childMatchVisitor(value: unknown, node: RunType, depth: number): boolean {
  if (depth > MAX_MATCH_DEPTH) throw childMatchError('recursion exceeded MAX_MATCH_DEPTH');
  const kind = node.kind as RunTypeKindValue;
  switch (kind) {
    case RunTypeKind.ref: {
      const resolved = getRTUtils().getRunType(node.id as string);
      if (!resolved) throw childMatchError(`unresolvable ref '${String(node.id)}'`);
      return childMatchVisitor(value, resolved, depth + 1);
    }
    case RunTypeKind.any:
    case RunTypeKind.unknown:
      return true;
    case RunTypeKind.never:
      return false;
    case RunTypeKind.null:
      return value === null;
    case RunTypeKind.undefined:
    case RunTypeKind.void:
      return value === undefined;
    case RunTypeKind.boolean:
      return typeof value === 'boolean';
    case RunTypeKind.string:
      return typeof value === 'string' && formatMatches(value, node.formatAnnotation);
    case RunTypeKind.number:
      return Number.isFinite(value) && numberParamsMatch(value as number, node.formatAnnotation);
    case RunTypeKind.bigint:
      return typeof value === 'bigint' && bigintParamsMatch(value, node.formatAnnotation);
    case RunTypeKind.literal:
      return literalMatches(value, node);
    case RunTypeKind.templateLiteral:
      return typeof value === 'string' && templateLiteralMatches(value, node);
    case RunTypeKind.enum: {
      const values = Array.isArray(node.values) ? node.values : [];
      return values.some((entry) => entry === value);
    }
    case RunTypeKind.object:
      return (
        typeof value === 'object' &&
        value !== null &&
        structuralFormatAccepts(value, node.formatAnnotation) &&
        patternKeysSatisfied(value, node, depth)
      );
    case RunTypeKind.array:
      if (!Array.isArray(value) || !structuralFormatAccepts(value, node.formatAnnotation)) return false;
      if (!containsSatisfied(value, node, depth) || !patternKeysSatisfied(value, node, depth)) return false;
      return node.child ? value.every((item) => childMatchVisitor(item, node.child as RunType, depth + 1)) : true;
    case RunTypeKind.tuple: {
      if (!Array.isArray(value)) return false;
      if (!structuralFormatAccepts(value, node.formatAnnotation)) return false;
      if (!containsSatisfied(value, node, depth) || !patternKeysSatisfied(value, node, depth)) return false;
      const members = node.children ?? [];
      const isOpen = members.some((member) => restElement(member) !== undefined);
      const required = members.filter((member) => !member.optional && restElement(member) === undefined).length;
      if (value.length < required) return false;
      // An OPEN tuple ([A, B, ...rest]) accepts any longer array; only a closed tuple bounds the length.
      // Under-matching here would let the sampler keep candidates the real validator rejects.
      if (!isOpen && value.length > members.length) return false;
      return value.every((item, i) => {
        const member = members[slotAt(members, i, value.length)];
        return childMatchVisitor(item, restElement(member) ?? memberChild(member), depth + 1);
      });
    }
    case RunTypeKind.union:
      return (node.children ?? []).some((arm) => childMatchVisitor(value, arm, depth + 1));
    case RunTypeKind.objectLiteral: {
      if (typeof value !== 'object' || value === null || Array.isArray(value)) return false;
      if (!structuralFormatAccepts(value, node.formatAnnotation)) return false;
      if (!patternKeysSatisfied(value, node, depth)) return false;
      return membersMatch(value as Record<string, unknown>, node, depth);
    }
    case RunTypeKind.class:
      return classMatches(value, node, depth);
    case RunTypeKind.symbol:
    case RunTypeKind.regexp:
    case RunTypeKind.property:
    case RunTypeKind.method:
    case RunTypeKind.function:
    case RunTypeKind.parameter:
    case RunTypeKind.promise:
    case RunTypeKind.typeParameter:
    case RunTypeKind.intersection:
    case RunTypeKind.tupleMember:
    case RunTypeKind.enumMember:
    case RunTypeKind.rest:
    case RunTypeKind.indexSignature:
    case RunTypeKind.propertySignature:
    case RunTypeKind.methodSignature:
    case RunTypeKind.infer:
    case RunTypeKind.callSignature:
      throw childMatchError(`cannot test a candidate against child kind ${kind}`);
    default: {
      kind satisfies never;
      throw childMatchError(`cannot test a candidate against child kind ${String(node.kind)}`);
    }
  }
}

export function memberChild(member: RunType): RunType {
  return (member.child as RunType | undefined) ?? member;
}

// Methods are skipped, as the validators and the mock builder skip them.
function membersMatch(record: Record<string, unknown>, node: RunType, depth: number): boolean {
  for (const member of node.children ?? []) {
    const memberKind = member.kind as number;
    if (memberKind === RunTypeKind.method || memberKind === RunTypeKind.methodSignature) continue;
    if (memberKind === RunTypeKind.indexSignature) {
      const valueChild = member.child;
      if (valueChild && !Object.values(record).every((entry) => childMatchVisitor(entry, valueChild, depth + 1))) return false;
      continue;
    }
    const name = member.name as string | undefined;
    if (name === undefined) continue;
    if (!(name in record)) {
      if (member.optional) continue;
      return false;
    }
    if (!childMatchVisitor(record[name], memberChild(member), depth + 1)) return false;
  }
  return true;
}

const TEMPORAL_NAMES: Record<number, string> = {
  [RunTypeSubKind.temporalInstant]: 'Instant',
  [RunTypeSubKind.temporalZonedDateTime]: 'ZonedDateTime',
  [RunTypeSubKind.temporalPlainDate]: 'PlainDate',
  [RunTypeSubKind.temporalPlainTime]: 'PlainTime',
  [RunTypeSubKind.temporalPlainDateTime]: 'PlainDateTime',
  [RunTypeSubKind.temporalPlainYearMonth]: 'PlainYearMonth',
  [RunTypeSubKind.temporalPlainMonthDay]: 'PlainMonthDay',
  [RunTypeSubKind.temporalDuration]: 'Duration',
};

// A user class matches by its members, like the validator.
// Format bounds on a Date, URL or Temporal value are not reproduced here, so those throw.
function classMatches(value: unknown, node: RunType, depth: number): boolean {
  const subKind = (node.subKind as number | undefined) ?? RunTypeSubKind.none;
  const args = (node.arguments ?? []) as RunType[];
  switch (subKind) {
    case RunTypeSubKind.none:
      if (typeof value !== 'object' || value === null || Array.isArray(value)) return false;
      return membersMatch(value as Record<string, unknown>, node, depth);
    case RunTypeSubKind.map: {
      if (!(value instanceof Map) || !structuralFormatAccepts(value, node.formatAnnotation)) return false;
      const map = value as Map<unknown, unknown>;
      if (!containsSatisfied([...map], node, depth)) return false;
      const keyType = args[0]?.child as RunType | undefined;
      const valueType = args[1]?.child as RunType | undefined;
      for (const [key, entry] of map) {
        if (keyType && !childMatchVisitor(key, keyType, depth + 1)) return false;
        if (valueType && !childMatchVisitor(entry, valueType, depth + 1)) return false;
      }
      return true;
    }
    case RunTypeSubKind.set: {
      if (!(value instanceof Set) || !structuralFormatAccepts(value, node.formatAnnotation)) return false;
      const items: unknown[] = [...(value as Set<unknown>)];
      if (!containsSatisfied(items, node, depth)) return false;
      const itemType = args[0]?.child as RunType | undefined;
      if (!itemType) return true;
      for (const item of items) if (!childMatchVisitor(item, itemType, depth + 1)) return false;
      return true;
    }
  }
  if (typeof value !== 'object' || value === null) return false;
  if (node.formatAnnotation) throw childMatchError(`cannot test a candidate against a formatted class (subKind ${subKind})`);
  if (subKind === RunTypeSubKind.date) return value instanceof Date && !Number.isNaN(value.getTime());
  if (subKind === RunTypeSubKind.url) return value instanceof URL;
  const temporalName = TEMPORAL_NAMES[subKind];
  const temporal = (globalThis as unknown as {Temporal?: Record<string, abstract new () => unknown>}).Temporal;
  if (temporalName && temporal?.[temporalName]) return value instanceof temporal[temporalName];
  throw childMatchError(`cannot test a candidate against class subKind ${subKind}`);
}

// Per the loose bias, over-counted items can flip a verdict either way; a wrong `true` only costs the sampler a retry.
function containsSatisfied(items: readonly unknown[], node: RunType, depth: number): boolean {
  const entries = node.contains;
  if (!entries || entries.length === 0) return true;
  for (const entry of entries) {
    let count = 0;
    for (const item of items) if (childMatchVisitor(item, entry.child, depth + 1)) count++;
    if (count < entry.min) return false;
    if (entry.max >= 0 && count > entry.max) return false;
  }
  return true;
}

// Per the loose bias: over-matching a value or a key only costs sampler retries.
function patternKeysSatisfied(record: object, node: RunType, depth: number): boolean {
  const patternProps = node.patternProps;
  if (patternProps && patternProps.length > 0) {
    for (const entry of patternProps) {
      for (const [key, entryValue] of Object.entries(record)) {
        if (new RegExp(entry.source).test(key) && !childMatchVisitor(entryValue, entry.value, depth + 1)) return false;
      }
    }
  }
  const propNames = node.propNames;
  if (propNames && propNames.length > 0) {
    for (const entry of propNames) {
      for (const key of Object.keys(record)) {
        if (!childMatchVisitor(key, entry, depth + 1)) return false;
      }
    }
  }
  return true;
}

// Rest has three wire spellings; Go's tuple form is flags: ['rest'] with the element as direct child.
export function restElement(member: RunType): RunType | undefined {
  if ((member.kind as number) === RunTypeKind.rest) return member.child as RunType | undefined;
  if (hasFlag(member.flags, 'rest')) return member.child as RunType | undefined;
  const child = member.child as RunType | undefined;
  if (child && (child.kind as number) === RunTypeKind.rest) return child.child as RunType | undefined;
  return undefined;
}

/** The slot that holds item `index` of a tuple value of `count` items: a rest takes every item the others leave. **/
function slotAt(slots: readonly RunType[], index: number, count: number): number {
  const rest = slots.findIndex((slot) => restElement(slot) !== undefined);
  if (rest < 0 || index < rest) return index;
  const fromEnd = count - index;
  return fromEnd < slots.length - rest ? slots.length - fromEnd : rest;
}

export function hasFlag(flags: unknown, flag: string): boolean {
  if (!Array.isArray(flags)) return false;
  for (const entry of flags as unknown[]) if (typeof entry === 'string' && entry === flag) return true;
  return false;
}

/** No value of the type can exist (`never`, `{a: never}`): the build marks its row (reflection.NoValueIDs). **/
export function hasNoValue(node: RunType | undefined): boolean {
  return node !== undefined && hasFlag(node.flags, 'noValue');
}

/** No value can satisfy the type, its rules included (the build's `MockImpossibleIDs`).
 *  Only a check before the first draw may ask: a union still draws such an arm, then takes another. **/
export function isImpossible(node: RunType): boolean {
  return hasNoValue(node) || hasFlag(node.flags, 'impossible');
}

/** `validate` drops an arm that is not data, or holds only non-data (the build's `nonDataValue` mark).
 *  `nonDataTypes` asks for non-data, so it keeps the marked ones. **/
export function mockableArms(union: RunType, nonDataTypes = false): RunType[] {
  return (union.children ?? []).filter(
    (arm) => !arm.notSupported && !hasNoValue(arm) && (nonDataTypes || !hasFlag(arm.flags, 'nonDataValue'))
  );
}

function literalMatches(value: unknown, node: RunType): boolean {
  const literal = node.literal;
  if (hasFlag(node.flags, 'bigint')) {
    return typeof value === 'bigint' && value.toString() === String(literal);
  }
  return value === literal;
}

// Twin of the validator's regex (buildTemplateLiteralRegex, validate.go).
function templateLiteralMatches(value: string, node: RunType): boolean {
  const layout = (node.literal as TemplateLiteralEnvelope | undefined)?.templateLiteral;
  if (!layout?.texts) return true;
  const placeholders = layout.placeholders ?? [];
  const parts = layout.texts.map(
    (text, i) => escapeRegex(text) + (i < placeholders.length ? placeholderSource(placeholders[i]) : '')
  );
  return new RegExp(`^${parts.join('')}$`).test(value);
}

function placeholderSource(placeholder: TemplateLiteralPlaceholder): string {
  if (placeholder.kind === RunTypeKind.literal) return escapeRegex(String(placeholder.literal));
  if (placeholder.kind === RunTypeKind.number) return '-?(?:\\d+\\.?\\d*|\\.\\d+)';
  if (placeholder.kind === RunTypeKind.bigint) return '-?\\d+';
  return '[\\s\\S]*';
}

function escapeRegex(text: string): string {
  return text.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&');
}

// ─────────────────────────── format param tests ───────────────────────────

// Loose named-format tests (see the bias note in the header).
const NAMED_STRING_FORMATS: Record<string, (value: string) => boolean> = {
  email: (value) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value),
  uuid: (value) => /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value),
  date: (value) => /^\d{4}-\d{2}-\d{2}$/.test(value),
  time: (value) => /^\d{2}:\d{2}(:\d{2})?/.test(value),
  dateTime: (value) => /^\d{4}-\d{2}-\d{2}[Tt ]/.test(value),
  ip: (value) => /^(\d{1,3}\.){3}\d{1,3}$/.test(value) || value.includes(':'),
  domain: (value) => /^[a-z0-9-]+(\.[a-z0-9-]+)+$/i.test(value),
  url: (value) => {
    try {
      new URL(value);
      return true;
    } catch {
      return false;
    }
  },
};

function formatMatches(value: string, annotation: FormatAnnotation | undefined): boolean {
  if (!annotation) return true;
  const name = annotation.name;
  const params = annotation.params ?? {};
  if (name === 'stringFormat') return stringParamsMatch(value, params);
  // A registered `pattern` makes the params the ORACLE: every pattern-bearing named family (url / domain / email)
  // compiles to `namedPatternValidate` over exactly these params, so testing them is exact.
  // The loose name test is a stricter question and could under-match: `new URL()` rejects the relative references
  // UriReference / IriReference accept, and loose `domain` demands a dot the single-label HOSTNAME_PATTERN does not.
  if (params.pattern) return stringParamsMatch(value, params);
  const named = NAMED_STRING_FORMATS[name];
  if (!named) throw childMatchError(`no runtime test for string format '${name}'`);
  // Pattern-less named formats (ip / uuid / idn-hostname / the RFC email pair) carry their check in the emitter, not in params.
  // The loose test over-matches them, the safe direction.
  return named(value);
}

// `idna: 'ascii'` adds nothing over the ASCII pattern beside it: domain.go emits an idna check only for unicode.
function stringParamsMatch(value: string, params: Record<string, unknown>): boolean {
  return stringParamsAccept(value, params, (key, param) => {
    if (key === 'idna' && param === 'ascii') return true;
    if (key === 'idna') throw childMatchError(`no runtime test for idna '${String(param)}'`);
    if (key === 'pattern') throw childMatchError('pattern param without a literal source');
    throw childMatchError(`no runtime test for string param '${key}'`);
  });
}

function numberParamsMatch(value: number, annotation: FormatAnnotation | undefined): boolean {
  if (!annotation) return true;
  const params = annotation.params ?? {};
  for (const [key, param] of Object.entries(params)) {
    switch (key) {
      case 'min':
        if (typeof param === 'number' && value < param) return false;
        break;
      case 'max':
        if (typeof param === 'number' && value > param) return false;
        break;
      case 'gt':
        if (typeof param === 'number' && value <= param) return false;
        break;
      case 'lt':
        if (typeof param === 'number' && value >= param) return false;
        break;
      case 'integer':
        if (param === true && !Number.isInteger(value)) return false;
        break;
      case 'multipleOf': {
        const tolerance = params.multipleOfTolerance;
        if (
          typeof param === 'number' &&
          param !== 0 &&
          !(getRTUtils().getPureFn(isMultipleOf) as IsMultipleOf)(
            value,
            param,
            typeof tolerance === 'number' ? tolerance : undefined
          )
        )
          return false;
        break;
      }
      case 'multipleOfTolerance':
      case 'isCurrency':
      case 'mockSamples':
        break; // no check of their own: presentation, generation, or read by multipleOf
      default:
        throw childMatchError(`no runtime test for number param '${key}'`);
    }
  }
  return true;
}

function bigintParamsMatch(value: bigint, annotation: FormatAnnotation | undefined): boolean {
  if (!annotation) return true;
  const params = annotation.params ?? {};
  for (const [key, param] of Object.entries(params)) {
    switch (key) {
      case 'min':
        if (value < BigInt(param as string | number | bigint)) return false;
        break;
      case 'max':
        if (value > BigInt(param as string | number | bigint)) return false;
        break;
      case 'gt':
        if (value <= BigInt(param as string | number | bigint)) return false;
        break;
      case 'lt':
        if (value >= BigInt(param as string | number | bigint)) return false;
        break;
      case 'multipleOf': {
        const divisor = BigInt(param as string | number | bigint);
        if (divisor !== 0n && value % divisor !== 0n) return false;
        break;
      }
      case 'mockSamples':
        break;
      default:
        throw childMatchError(`no runtime test for bigint param '${key}'`);
    }
  }
  return true;
}

export function childMatchError(reason: string): Error {
  return samplingError(
    `Cannot mock a constrained child (${reason}). Supply its values with the \`values\` option, so that they satisfy it.`
  );
}
