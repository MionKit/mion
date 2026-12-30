// Walks a `runTypesCache` graph to a value that passes `validate<T>`, for every type with no generated `mk` function.
// For a type that has one, it must draw the same values in the same order.
// Cyclic types end through `mockDecay`, and `mockRunType` bailing out past `maxMockRecursion`.

import type {
  MockCall,
  MockOptions,
  ResolvedMockOptions,
  TemplateLiteralEnvelope,
  TemplateLiteralPlaceholder,
} from './mockTypes.ts';
import type {RunType} from '../runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind} from '../go-generated/runTypeKind.generated.ts';
import type {RunTypeKindValue} from '../go-generated/runTypeKind.generated.ts';
import {mockFormat, userMocks} from './mockRegistry.ts';
import {
  childMatchError,
  childSchemaMatches,
  hasFlag,
  hasNoValue,
  isImpossible,
  memberChild,
  mockableArms,
  restElement,
} from './childMatch.ts';
import {isRecursionError, isSamplingError, samplingError} from './samplingError.ts';
import {
  closedAllowsKey,
  isStructuralFormat,
  structuralFormatAccepts,
  structuralParamsOf,
  uniqueTracker,
} from './structuralFormat.ts';
import type {ItemBoundsParams} from './structuralFormat.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {nativeMockRandom} from './mockRandom.ts';
import type {MockRandom} from './mockRandom.ts';
import {
  mockAttemptContext,
  mockDecay,
  mockInstance,
  mockNestedCap,
  mockPropertyProbability,
  mockRecordFits,
  mockRecursionLimit,
  mockSlotContext,
  mockUnionNext,
  mockUnionStart,
  mockPastLimit,
  mockEnumIndex,
} from './mockDraw-pure-fns.ts';
import type {
  AttemptContext,
  Decay,
  Instance,
  NestedCap,
  PastLimit,
  PropertyProbability,
  RecordFits,
  RecursionLimit,
  SlotContext,
  UnionNext,
  UnionStart,
  EnumIndex,
} from './mockDraw-pure-fns.ts';
import {stringCharSet} from './constants.mock.ts';
import {mockBoundedNativeDate} from './mockDateTimeBounds.ts';
import {mockTemporal, isTemporalSubKind, temporalBoundsFromAnnotation} from './mockTemporal.ts';
import {mockUrlObject} from './mockStringFormat.ts';
import {answerOf, countError, impossibleError, lengthError, limitsError, noDataError, partOf} from './mockValues.ts';
import {isRecursive, mockSteps, soonestArm} from './recursion.ts';

/** The cycle detector is reference identity, since the runTypes cache shares one object per cyclic ref. **/
export function mockRunType(runType: RunType, options: ResolvedMockOptions, stack: RunType[] = []): unknown {
  stack.push(runType);
  try {
    const nestLevel = visitsOf(runType, options, stack);
    const limit = (getRTUtils().getPureFn(mockRecursionLimit) as RecursionLimit)(options.mock);
    // Settings end by themselves, so what they name is still mocked past the limit.
    if (nestLevel > limit && options.part === undefined) {
      if (takesUndefined(runType) || takesUndefined(stack[stack.length - 2])) return undefined;
      (getRTUtils().getPureFn(mockPastLimit) as PastLimit)(options.mock);
    }
    // With a limit of 1 the first visit of a looping node is also its last.
    const decays = nestLevel > 1 || (limit < 2 && isRecursive(runType));
    const decayed = decays ? {...options, mock: (getRTUtils().getPureFn(mockDecay) as Decay)(options.mock, nestLevel)} : options;
    return mockSwitch(runType, decayed, stack);
  } finally {
    stack.pop();
  }
}

/** Twin of `mockPastLimit` (ts-go-runtypes/pkg/cachegen/typefunctions/mock.go). **/
function takesUndefined(node: RunType | undefined): boolean {
  if (!node) return false;
  const kind = node.kind as number;
  if (node.optional || isAnyKind(kind)) return true;
  if (kind === RunTypeKind.undefined || kind === RunTypeKind.void) return true;
  if (kind === RunTypeKind.union) return (node.children ?? []).some(takesUndefined);
  const isMember = kind === RunTypeKind.tupleMember || kind === RunTypeKind.property || kind === RunTypeKind.propertySignature;
  return isMember && takesUndefined(node.child);
}

/** Reference identity; the hand-rolled loop avoids a `.filter().length` allocation on the hot path. **/
function countOccurrences(stack: readonly RunType[], target: RunType): number {
  let count = 0;
  for (let i = 0; i < stack.length; i++) {
    if (stack[i] === target) count++;
  }
  return count;
}

/** How often the mock is inside `target`, the visits above a delayed promise included. **/
function visitsOf(target: RunType, options: ResolvedMockOptions, stack: RunType[]): number {
  return countOccurrences(stack, target) + countOccurrences(options.earlierVisits ?? [], target);
}

/** A node with a variable item count. **/
function isItemCollection(runType: RunType): boolean {
  const kind = runType.kind as number;
  if (kind === RunTypeKind.array || kind === RunTypeKind.rest || kind === RunTypeKind.indexSignature) return true;
  if (kind === RunTypeKind.tupleMember || kind === RunTypeKind.parameter) {
    return hasFlag(runType.flags, 'rest');
  }
  const subKind = runType.subKind as number | undefined;
  return kind === RunTypeKind.class && (subKind === RunTypeSubKind.map || subKind === RunTypeSubKind.set);
}

/** These kinds only forward to their child, so a function of `values` answers for the child. **/
function isWrapperKind(kind: number): boolean {
  return (
    kind === RunTypeKind.property ||
    kind === RunTypeKind.propertySignature ||
    kind === RunTypeKind.tupleMember ||
    kind === RunTypeKind.parameter
  );
}

/** An explicit `arrayLength` or `length` in `values` wins over the cap. **/
function shrinkForNestedItems(options: ResolvedMockOptions, stack: RunType[]): ResolvedMockOptions {
  let itemLevel = 0;
  for (let i = 0; i < stack.length; i++) if (isItemCollection(stack[i])) itemLevel++;
  const nestedCap = getRTUtils().getPureFn(mockNestedCap) as NestedCap;
  const mOps = options.mock;
  return {...options, mock: {...mOps, maxRandomItemsLength: nestedCap(mOps.maxRandomItemsLength, itemLevel)}};
}

function atName(options: ResolvedMockOptions, name: string | number): ResolvedMockOptions {
  const part = partOf(options.part, name);
  return part === undefined ? unnamed(options) : {...options, part, path: `${options.path}.${name}`};
}

/** For what `values` cannot name: index keys, rest items, a promise's value, the draws of a rule. **/
function unnamed(options: ResolvedMockOptions): ResolvedMockOptions {
  return options.part === undefined ? options : {...options, part: undefined};
}

// Bounded rejection sampling for constrained structural formats: the admissible set is dense, so a handful of
// draws converges, and a type whose candidates keep failing is an authoring problem that must surface loudly.
const STRUCTURAL_MOCK_ATTEMPTS = 32;

/** One `contains` entry as the wire carries it on a node. **/
type ContainsEntry = {child: RunType; min: number; max: number};

/** Redraws a structural format, `values` answers included, until one fits; throws rather than ship an unsound mock. **/
function mockSwitch(runType: RunType, options: ResolvedMockOptions, stack: RunType[]): unknown {
  // Arrays pre-shape their draws, so this loop mostly polices tuple / record / bare-object bases.
  const annotation = runType.formatAnnotation;
  const structural = isStructuralFormat(annotation) ? annotation : undefined;
  const kind = runType.kind as RunTypeKindValue;
  if (options.part !== undefined && isImpossible(runType)) throw impossibleError(kind);
  const isAnswered = typeof options.part === 'function' && !isWrapperKind(kind);
  const attemptContext = structural && (getRTUtils().getPureFn(mockAttemptContext) as AttemptContext);
  for (let attempt = 0; attempt < (structural ? STRUCTURAL_MOCK_ATTEMPTS : 1); attempt++) {
    const mOps = options.mock;
    const random = mOps.random ?? nativeMockRandom;
    const attemptOptions = attemptContext
      ? {...options, mock: attemptContext({r: random, o: mOps, d: mOps, f: userMocks, itemLevel: 0}, attempt).o}
      : options;
    let candidate: unknown = isAnswered ? answerOf(options.part, random) : undefined;
    if (isAnswered && candidate === undefined) return undefined;
    // Pattern formats draw from mockSamples (a regex can't be reversed).
    if (!isAnswered && annotation) candidate = mockFormat(kind, annotation, random, attemptOptions.mock);
    const isDrawn = !isAnswered && candidate === undefined;
    if (isDrawn) candidate = mockVisitor(runType, attemptOptions, stack);
    if (structural && !structuralFormatAccepts(candidate, structural)) continue;
    // Drawn parts are rewritten already, and a second `replaceAll` can change them again.
    if (isDrawn && kind !== RunTypeKind.string && !hasFlag(runType.flags, 'transformOverride')) return candidate;
    // The format's transform, declared or overridden, makes the mock the canonical value.
    return annotation && candidate !== undefined ? userMocks.rewrite(candidate, runType.id) : candidate;
  }
  throw samplingError(
    `Cannot mock a structural format: ${STRUCTURAL_MOCK_ATTEMPTS} candidates all failed the ${String(runType.formatAnnotation?.name)} constraints. ` +
      'Supply its values with the `values` option, so that they satisfy them.'
  );
}

/** Per-kind dispatch; new kinds land here, NOT in helper files, so the whole switch lives in one place. **/
function mockVisitor(runType: RunType, options: ResolvedMockOptions, stack: RunType[]): unknown {
  const mOps = options.mock;
  // Native fallback for a path that bypassed createMockDataFn, e.g. a test calling mockRunType directly.
  const random = mOps.random ?? nativeMockRandom;
  const kind = runType.kind as RunTypeKindValue;

  switch (kind) {
    case RunTypeKind.never:
      throw new Error('Cannot mock never type.');
    case RunTypeKind.any:
    case RunTypeKind.unknown:
      return random.any(mOps.anyValuesList);
    case RunTypeKind.string:
      return random.string(mOps.stringLength ?? random.int(1, mOps.maxRandomStringLength), mOps.stringCharSet || stringCharSet);
    case RunTypeKind.number: {
      const askedMin = partOf(options.part, 'min');
      const askedMax = partOf(options.part, 'max');
      const min = typeof askedMin === 'number' ? askedMin : (mOps.minNumber ?? 0);
      const max = typeof askedMax === 'number' ? askedMax : (mOps.maxNumber ?? DEFAULT_MAX_NUMBER);
      if (options.part && min > max) throw limitsError(String(options.path), String(min), String(max));
      const drawn = random.number(min, max);
      // The draw goes in whole steps from `min`, so a fraction can pass `max`.
      return options.part ? Math.min(drawn, max) : drawn;
    }
    case RunTypeKind.boolean:
      return random.boolean();
    case RunTypeKind.bigint:
      return random.bigint(mOps.minNumber, mOps.maxNumber);
    case RunTypeKind.null:
      return null;
    case RunTypeKind.undefined:
      return undefined;
    case RunTypeKind.void:
      return undefined;
    case RunTypeKind.regexp:
      // Not data (DataOnly strips it): only a nonDataTypes mock carries one.
      return mOps.nonDataTypes ? random.regExp(mOps.regexpList) : undefined;
    case RunTypeKind.symbol:
      return random.symbol(mOps.symbolName, mOps.symbolLength, mOps.symbolCharSet);
    case RunTypeKind.literal:
      return runType.literal;
    case RunTypeKind.object:
      return hasObjectRules(runType) ? buildObjectLiteral(runType, options, stack, mOps) : random.pick(mOps.objectList);
    case RunTypeKind.enum: {
      const values = runType.values as unknown[];
      if (!Array.isArray(values) || values.length === 0) {
        throw new Error('Cannot mock enum without values.');
      }
      return values[(getRTUtils().getPureFn(mockEnumIndex) as EnumIndex)(random, mOps.enumIndex, values.length)];
    }
    case RunTypeKind.enumMember:
      throw new Error('Mock enum member is not supported.');
    case RunTypeKind.class: {
      // User-defined classes fall through to the objectLiteral builder, since validate matches structurally.
      const subKind = runType.subKind as number | undefined;
      if (subKind === RunTypeSubKind.date) {
        // Date<{min,max}> bounds must be honored so the mock re-passes validate.
        const dateParams = runType.formatAnnotation?.name === 'nativeDate' ? runType.formatAnnotation.params : undefined;
        if (
          dateParams &&
          (dateParams.min !== undefined ||
            dateParams.max !== undefined ||
            dateParams.gt !== undefined ||
            dateParams.lt !== undefined)
        ) {
          return mockBoundedNativeDate(
            {
              min: dateParams.min as string | undefined,
              max: dateParams.max as string | undefined,
              gt: dateParams.gt as string | undefined,
              lt: dateParams.lt as string | undefined,
            },
            random
          );
        }
        const askedMin = partOf(options.part, 'min');
        const askedMax = partOf(options.part, 'max');
        const minDate = askedMin instanceof Date ? askedMin : mOps.minDate;
        const maxDate = askedMax instanceof Date ? askedMax : mOps.maxDate;
        if (options.part && Number(minDate ?? 0) > Number(maxDate ?? random.now())) {
          throw limitsError(
            String(options.path),
            new Date(minDate ?? 0).toISOString(),
            new Date(maxDate ?? random.now()).toISOString()
          );
        }
        return random.date(minDate, maxDate);
      }
      if (subKind === RunTypeSubKind.map) return mockMap(runType, options, stack);
      if (subKind === RunTypeSubKind.set) return mockSet(runType, options, stack);
      if (subKind === RunTypeSubKind.url) return mockUrlObject(runType.formatAnnotation, random);
      if (isTemporalSubKind(subKind)) {
        // FormatTemporalX<{min,max,gt,lt}> bounds must be honored so the mock re-passes validate.
        const bounds = temporalBoundsFromAnnotation(runType.formatAnnotation);
        return mockTemporal(subKind as number, bounds, random);
      }
      if (subKind === RunTypeSubKind.nonSerializable) {
        if (mOps.nonDataTypes) return mockNonSerializableNative(runType);
        throw new Error('Mock is disabled for non-serializable types.');
      }
      return asInstance(runType, buildObjectLiteral(runType, options, stack, mOps));
    }
    case RunTypeKind.array: {
      const child = runType.child as RunType | undefined;
      if (!child) throw new Error('Cannot mock array: child runtype missing.');
      // Clamping the draw and filling unique-aware lets mockSwitch's rejection loop converge.
      const arrayParams = arrayBoundsOf(runType);
      const askedLength = partOf(options.part, 'length');
      const asked = typeof askedLength === 'number' ? askedLength : undefined;
      const drawnLength = asked ?? mOps.arrayLength ?? random.int(0, mOps.maxRandomItemsLength);
      const bounded = clampToItemBounds(arrayParams, drawnLength);
      if (asked !== undefined && asked !== bounded) throw lengthError(String(options.path), asked, bounded);
      const length = itemCount(bounded, child);
      const itemOpts = shrinkForNestedItems(options, stack);
      const ruleOpts = unnamed(itemOpts);
      const childOpts = atName(itemOpts, 'items');
      // The rules may end the list early.
      const checkReached = (count: number): void => {
        if (asked !== undefined && count !== asked) throw countError(String(options.path), asked, count);
      };
      const minItems = arrayParams?.minItems ?? 0;
      // `undefined` when no value fits the index: the array ends there.
      const drawItem = (index: number): {value: unknown} | undefined => {
        const ruleTypes = keyRuleTypes(runType, String(index));
        const drawn = ruleTypes && drawFitting(ruleTypes, child, childOpts, stack);
        if (!drawn && index < minItems) throw keyRuleError(ruleTypes, `index ${index}`);
        return drawn;
      };
      // Exact per-entry counts by construction: `min` child mocks (sound by invariant), fillers the matcher rejects.
      const containsChecks = (runType.contains ?? []) as ContainsEntry[];
      if (containsChecks.length > 0) {
        const matched: unknown[] = [];
        for (const entry of containsChecks) {
          if (entry.max >= 0 && entry.min > entry.max) {
            throw new Error('Cannot mock contains: minContains exceeds maxContains — the schema is provably empty.');
          }
          for (let n = 0; n < entry.min; n++) {
            const item = mockRunType(entry.child, ruleOpts, stack);
            if (!childSchemaMatches(item, child)) {
              throw samplingError(
                'Cannot mock contains: the contains child and the items type are contradictory. ' +
                  'Supply its values with the `values` option.'
              );
            }
            matched.push(item);
          }
        }
        const unique = arrayParams?.uniqueItems === true;
        const isNew = uniqueTracker();
        if (unique && !matched.every(isNew)) {
          throw samplingError(
            'Cannot mock contains with uniqueItems: the contains child cannot produce enough distinct values. ' +
              'Supply its values with the `values` option.'
          );
        }
        // Key rules differ per index: a match may have to wait.
        const items: unknown[] = [];
        const held = matched.slice();
        const maxAttempts = asked === undefined ? 64 : Math.max(64, asked * 32);
        let fillerAttempts = 0;
        while ((matched.length > 0 || items.length < length) && fillerAttempts < maxAttempts) {
          const ruleTypes = keyRuleTypes(runType, String(items.length));
          if (!ruleTypes) break;
          const fitting = matched.findIndex((item) => ruleTypes.every((ruleType) => childSchemaMatches(item, ruleType)));
          if (fitting >= 0) {
            items.push(...matched.splice(fitting, 1));
            continue;
          }
          fillerAttempts++;
          const filler = drawItem(items.length);
          if (!filler) break;
          if (!hasRoom(containsChecks, childOpts.part !== undefined, held, filler.value)) continue;
          if (unique && !isNew(filler.value)) continue;
          held.push(filler.value);
          items.push(filler.value);
        }
        if (matched.length > 0) throw childMatchError('the key rules leave no index for a value `contains` needs');
        checkReached(items.length);
        return items;
      }
      if (length === 0) {
        checkReached(0);
        return [];
      }
      if (arrayParams?.uniqueItems === true) {
        const isNew = uniqueTracker();
        const items: unknown[] = [];
        let attempts = 0;
        while (items.length < length && attempts < length * 32) {
          attempts++;
          const item = drawItem(items.length);
          if (!item) break;
          if (!isNew(item.value)) continue;
          items.push(item.value);
        }
        if (asked === undefined && items.length < minItems) {
          throw samplingError(
            `Cannot mock a uniqueItems array: the element type cannot produce ${minItems} distinct values. ` +
              'Supply enough distinct values with the `values` option.'
          );
        }
        checkReached(items.length);
        return items;
      }
      const items: unknown[] = [];
      for (let i = 0; i < length; i++) {
        const item = drawItem(i);
        if (!item) break;
        items.push(item.value);
      }
      checkReached(items.length);
      return items;
    }
    case RunTypeKind.tuple: {
      const children = (runType.children ?? []) as RunType[];
      const slotContext = getRTUtils().getPureFn(mockSlotContext) as SlotContext;
      const slotOptions = (index: number): ResolvedMockOptions => {
        const baseOpts = restElement(children[index]) ? unnamed(options) : atName(options, index);
        return {...baseOpts, mock: slotContext({r: random, o: mOps, d: mOps, f: userMocks, itemLevel: 0}, index).o};
      };
      let items: TupleItem[] = [];
      for (let slot = 0; slot < children.length; slot++) {
        const slotOpts = slotOptions(slot);
        const value = mockRunType(children[slot], slotOpts, stack);
        const isNamed = value !== undefined && slotOpts.part !== undefined;
        const values = restElement(children[slot]) && Array.isArray(value) ? (value as unknown[]) : [value];
        for (const item of values) items.push({slot, value: item, isNamed});
      }
      // Dedupe, then cap, so the mockSwitch rejection loop converges; what may not be dropped fails there and re-rolls.
      const arrayParams = arrayBoundsOf(runType);
      if (arrayParams?.uniqueItems === true) items = dropTupleRepeats(children, items);
      if (typeof arrayParams?.maxItems === 'number') items = cutTupleToMax(children, items, arrayParams.maxItems);
      const shaped: unknown[] = [];
      let endedRest: RunType | undefined;
      for (const item of items) {
        const {slot, value} = item;
        const member = children[slot];
        if (member === endedRest) continue;
        const index = shaped.length;
        const ruleTypes = keyRuleTypes(runType, String(index));
        if (ruleTypes?.length === 0) {
          shaped.push(value);
          continue;
        }
        const restType = restElement(member);
        const slotOpts = restType ? shrinkForNestedItems(slotOptions(slot), stack) : slotOptions(slot);
        const slotType = restType ?? memberChild(member);
        const drawn = ruleTypes && drawFitting(ruleTypes, slotType, slotOpts, stack, item);
        // Ending here would lose the slots named after it too.
        const isNeeded = !restType && (!member.optional || items.slice(items.indexOf(item)).some((later) => later.isNamed));
        if (!drawn && isNeeded) throw keyRuleError(ruleTypes, `index ${index}`);
        if (drawn) shaped.push(drawn.value);
        else if (restType) endedRest = member;
        else break;
      }
      // Fixed tuple slots cannot be spliced: contains passes only if provably met (min 0, loose over-count in max).
      const tupleContains = (runType.contains ?? []) as ContainsEntry[];
      for (const entry of tupleContains) {
        const overCount = shaped.filter((item) => childSchemaMatches(item, entry.child)).length;
        if (entry.min > 0 || (entry.max >= 0 && overCount > entry.max)) {
          throw samplingError(
            'Cannot mock contains over a tuple (prefixItems) base. Supply its values with the `values` option.'
          );
        }
      }
      return shaped;
    }
    case RunTypeKind.tupleMember:
    case RunTypeKind.parameter: {
      // Rest arrives as a RunTypeKind.rest child or, in the Go tuple form, as flags ['rest'] over the element type.
      const child = runType.child as RunType | undefined;
      if (!child) return undefined;
      if (hasFlag(runType.flags, 'rest') && (child.kind as number) !== RunTypeKind.rest) {
        const length = itemCount(random.int(0, mOps.maxRandomItemsLength), child);
        const itemOpts = unnamed(shrinkForNestedItems(options, stack));
        const items: unknown[] = [];
        for (let i = 0; i < length; i++) items.push(mockRunType(child, itemOpts, stack));
        return items;
      }
      if (runType.optional && !restElement(runType)) {
        const isLeftOut = options.part === undefined && (random.float() > mOps.optionalProbability || hasNoValue(child));
        if (isLeftOut) return undefined;
      }
      return mockRunType(child, options, stack);
    }
    case RunTypeKind.rest: {
      const child = runType.child as RunType | undefined;
      if (!child) return [];
      const length = itemCount(random.int(0, mOps.maxRandomItemsLength), child);
      const itemOpts = unnamed(shrinkForNestedItems(options, stack));
      const items: unknown[] = [];
      for (let i = 0; i < length; i++) items.push(mockRunType(child, itemOpts, stack));
      return items;
    }
    case RunTypeKind.objectLiteral:
    case RunTypeKind.intersection:
      return buildObjectLiteral(runType, options, stack, mOps);
    case RunTypeKind.property:
    case RunTypeKind.propertySignature: {
      const child = runType.child as RunType | undefined;
      if (!child) return undefined;
      if (runType.optional) {
        const probabilityOf = getRTUtils().getPureFn(mockPropertyProbability) as PropertyProbability;
        const probability = probabilityOf(String(runType.name), mOps.optionalProbability, mOps.optionalPropertyProbability);
        if (options.part === undefined && (random.float() > probability || hasNoValue(child))) return undefined;
      }
      if (!mOps.nonDataTypes && isNonSerializable(child)) {
        if (options.part !== undefined) throw noDataError(String(options.path));
        return undefined;
      }
      return mockRunType(child, options, stack);
    }
    case RunTypeKind.indexSignature: {
      const child = runType.child as RunType | undefined;
      const keyType = runType.index as RunType | undefined;
      if (!child || !keyType) return {};
      // A slot bag may hold no `maxRandomItemsLength`, and `Math.max` would turn that into NaN.
      const maxKeys =
        options.minIndexKeys === undefined
          ? mOps.maxRandomItemsLength
          : Math.max(mOps.maxRandomItemsLength ?? 0, options.minIndexKeys);
      const length = itemCount(random.int(0, maxKeys), child);
      const valueOpts = {...unnamed(shrinkForNestedItems(options, stack)), minIndexKeys: undefined};
      const parent: Record<string | number, unknown> = {};
      const keyKind = keyType.kind as number;
      for (let i = 0; i < length; i++) {
        let propName: string | number | symbol;
        switch (keyKind) {
          case RunTypeKind.number:
            propName = i;
            break;
          case RunTypeKind.string:
            propName = `key${i}`;
            break;
          case RunTypeKind.symbol:
            propName = Symbol.for(`key${i}`);
            break;
          case RunTypeKind.templateLiteral: {
            // Narrow patterns like `id-${number}` can repeat a key.
            const buildKey = (): string => buildTemplateLiteralString(keyType, mOps, random);
            let candidate = buildKey();
            for (let attempt = 0; attempt < 5 && Object.prototype.hasOwnProperty.call(parent, candidate); attempt++) {
              candidate = buildKey();
            }
            propName = candidate;
            break;
          }
          default:
            throw new Error(`Invalid index signature key kind: ${keyKind}`);
        }
        const value = mockRunType(child, valueOpts, stack);
        // A symbol key needs Reflect: the mock record is typed by string and number keys only.
        if (typeof propName === 'symbol') Reflect.set(parent, propName, value);
        else parent[propName] = value;
      }
      return parent;
    }
    case RunTypeKind.union: {
      const allChildren = (runType.children ?? []) as RunType[];
      // With no arm left the full list stays, so an all-non-data union still mocks.
      const survivors = mockableArms(runType, mOps.nonDataTypes);
      const children = survivors.length > 0 ? survivors : allChildren;
      if (children.length === 0) throw new Error('Cannot mock union with no branches.');
      if (options.part !== undefined) {
        // Settings for `X | null` go to X, so the value is never null.
        const present = mockableArms(runType, false).filter((arm) => !isAbsentKind(arm.kind as number));
        if (present.length === 1) return mockRunType(present[0], options, stack);
      }
      const soonest = soonestArm(runType, children);
      const call: MockCall = {r: random, o: mOps, d: mOps, f: userMocks, itemLevel: 0, ending: options.ending};
      let at = (getRTUtils().getPureFn(mockUnionStart) as UnionStart)(call, children.length, soonest);
      for (;;) {
        try {
          return mockRunType(children[at.arm], {...unnamed(options), ending: at.call.ending}, stack);
        } catch (error) {
          at = (getRTUtils().getPureFn(mockUnionNext) as UnionNext)(at, error);
        }
      }
    }
    case RunTypeKind.templateLiteral:
      return buildTemplateLiteralString(runType, mOps, random);
    case RunTypeKind.promise: {
      const child = runType.child as RunType | undefined;
      const timeOut = mOps.promiseTimeOut || 0;
      // The stack is empty again when a timer fires.
      const plain = unnamed(options);
      const innerOptions = timeOut > 0 ? {...plain, earlierVisits: [...(options.earlierVisits ?? []), ...stack]} : plain;
      const resolveInner = () => (child ? mockRunType(child, innerOptions, stack) : undefined);
      // After the delay no caller is left to catch it.
      if (timeOut > 0 && !mOps.promiseReject && isRecursive(runType) && mockSteps(runType) === Infinity)
        (getRTUtils().getPureFn(mockPastLimit) as PastLimit)(mOps);
      let pastLimit: unknown;
      const promise = new Promise((resolve, reject) => {
        const finish = () => {
          if (mOps.promiseReject) return reject(mOps.promiseReject);
          // On a timer a throw escapes uncaught: it rejects instead.
          try {
            resolve(resolveInner());
          } catch (error) {
            if (timeOut > 0 || !isRecursionError(error)) return reject(error);
            pastLimit = error;
          }
        };
        if (timeOut > 0) setTimeout(finish, timeOut);
        else finish();
      });
      // Thrown here, a union above can still take another arm.
      if (pastLimit) throw pastLimit;
      return promise;
    }
    case RunTypeKind.function:
    case RunTypeKind.callSignature:
    case RunTypeKind.method:
    case RunTypeKind.methodSignature:
      // Need not satisfy `validate<Function>`: the test adapter marks those cases `mockTypeExpect: 'skip'`.
      return mOps.nonDataTypes ? mockNonDataFunction() : undefined;
    case RunTypeKind.typeParameter:
    case RunTypeKind.infer:
    case RunTypeKind.ref:
      throw new Error(`Cannot mock runType: kind ${kind} is not yet supported by the mock walker.`);
    default: {
      kind satisfies never;
      throw new Error(
        `RunTypes: unknown kind ${String(runType.kind)} in mockVisitor. Rebuild with a matching @mionjs/devtools + RunTypes version.`
      );
    }
  }
}

/** An instance when the class is registered with `registerClassSerializer`. **/
// oxfmt-ignore
function asInstance(runType: RunType, data: Record<string | number, unknown>): object { // scriptc-allow SC6107
  const {typeName} = runType;
  // The last is TypeScript's name for a class without one.
  if (typeof typeName !== 'string' || typeName === '' || typeName === '\xFEclass') return data;
  const entry = getRTUtils().getClassSerializer(runType.id, typeName);
  if (!entry) return data;
  const methodNames: string[] = [];
  for (const member of (runType.children ?? []) as RunType[]) {
    const isMethod = member.kind === RunTypeKind.method || member.kind === RunTypeKind.methodSignature;
    if (isMethod && !member.isStatic) methodNames.push(String(member.name));
  }
  return (getRTUtils().getPureFn(mockInstance) as Instance)(entry, data, methodNames, Reflect.set);
}

/** Builds a plain object from an objectLiteral / intersection / user-class, collecting index signatures into it. **/
function buildObjectLiteral(
  runType: RunType,
  options: ResolvedMockOptions,
  stack: RunType[],
  mOps: MockOptions
): Record<string | number, unknown> {
  const children = (runType.children ?? []) as RunType[];
  // Built here: outside-object computed writes make all scriptc class methods dynamic (computed-write-class-dispatch).
  const parent: Record<string | number, unknown> = {};
  if ((runType.kind as number) === RunTypeKind.object) {
    Object.assign(parent, (mOps.random ?? nativeMockRandom).pick(mOps.objectList));
  }
  const declaredMembers = new Map<string, RunType>();
  for (const member of children) {
    const name = member.name as string | number | undefined;
    if (!member.isStatic && name !== undefined) declaredMembers.set(String(name), member);
  }
  const params = objectParamsOf(runType);
  const minKeys = typeof params.minProperties === 'number' ? params.minProperties : 0;
  const visits = visitsOf(runType, options, stack);
  if (children.some(hasCountedKeys)) {
    (getRTUtils().getPureFn(mockRecordFits) as RecordFits)(mOps, visits, declaredMembers.size, minKeys);
  }
  const ruleOpts = unnamed(options);
  // `() => undefined` leaves an optional property out.
  const named = new Set<string>();
  // A declared property keeps its own value under an index key of the same name.
  const addIndexed = (indexed: unknown): void => {
    if (!indexed || typeof indexed !== 'object') return;
    const added = {...(indexed as Record<string, unknown>)};
    for (const name of declaredMembers.keys()) delete added[name];
    Object.assign(parent, added);
  };
  let indexMember: RunType | undefined;
  for (const member of children) {
    if (member.isStatic) continue;
    const memberKind = member.kind as number;
    const name = member.name as string | number | undefined;
    if (memberKind === RunTypeKind.method || memberKind === RunTypeKind.methodSignature) {
      // Methods are non-data.
      if (mOps.nonDataTypes && name !== undefined && !isDroppedName(name)) parent[name] = mockNonDataFunction();
      continue;
    }
    if (memberKind === RunTypeKind.indexSignature) {
      indexMember = member;
      addIndexed(mockRunType(member, ruleOpts, stack));
      continue;
    }
    if (name === undefined) continue;
    if (isDroppedName(name) && hasNoValue(member.child as RunType | undefined)) continue;
    // The property / propertySignature arm threads these options through to the member's child value.
    const memberOpts = atName(options, name);
    const value = mockRunType(member, memberOpts, stack);
    // Drawn first, so the members after a dropped one do not move.
    const isLeftOut = value === undefined && !member.optional && !mOps.nonDataTypes && isNonSerializable(member.child);
    // `validate` reads an own `stack: undefined` as present; an inherited name (`toString`) needs the own `undefined`.
    const isAbsentStack = value === undefined && member.optional && member.nonEnumerable && !(name in parent);
    if (!isDroppedName(name) && !isLeftOut && !isAbsentStack) parent[name] = value;
    if (memberOpts.part !== undefined && value !== undefined) named.add(String(name));
  }
  // Record mocks deal out dozens of index keys, so rejection sampling in mockSwitch alone cannot converge.
  // Shapes the trims and top-up cannot fix (a closed literal below its minProperties) reach its loud give-up.
  const isOptional = (key: string) => Boolean(declaredMembers.get(key)?.optional);
  // An index signature on a closed object deals out keys `closed` refuses, so this runs after every index draw.
  const trimDisallowedKeys = (): void => {
    for (const key of Object.keys(parent)) {
      if ((!declaredMembers.has(key) || isOptional(key)) && !closedAllowsKey(params, key)) {
        if (named.has(key)) throw keyRuleError(undefined, `property '${key}'`);
        delete parent[key];
      }
    }
  };
  // Absent optional keys go first: one holding `undefined` still counts as a key.
  const trimToMaxKeys = (): void => {
    const maxKeys = params.maxProperties;
    if (typeof maxKeys !== 'number') return;
    for (const pass of ['absent', 'undeclared', 'optional']) {
      for (const key of Object.keys(parent)) {
        if (Object.keys(parent).length <= maxKeys) return;
        const goes =
          pass === 'undeclared'
            ? !declaredMembers.has(key)
            : isOptional(key) && (parent[key] === undefined || (pass === 'optional' && !named.has(key)));
        if (goes) delete parent[key];
      }
    }
  };
  trimDisallowedKeys();
  trimToMaxKeys();
  // `{}` takes any key, like `object`.
  if ((runType.kind as number) === RunTypeKind.object || children.length === 0) {
    for (let i = 0; Object.keys(parent).length < minKeys && i < minKeys; i++) parent['key' + i] = i;
    trimDisallowedKeys();
  } else if (indexMember) {
    // Inside itself a record keeps the shrunk size, or each level would multiply the keys of the one above.
    const minIndexKeys = visits > 1 ? undefined : minKeys;
    for (let attempt = 0; Object.keys(parent).length < minKeys && attempt < 32; attempt++) {
      addIndexed(mockRunType(indexMember, {...ruleOpts, minIndexKeys}, stack));
      trimDisallowedKeys();
    }
    trimToMaxKeys();
  }
  const dropKey = (key: string, ruleTypes: RunType[] | undefined): void => {
    const member = declaredMembers.get(key);
    if (member && (!member.optional || named.has(key))) throw keyRuleError(ruleTypes, `property '${key}'`);
    delete parent[key];
  };
  // Undeclared keys are always redrawn from the first child, whose mocks are sound: keeping one trusts the loose matcher.
  // Runs before patternProperties, whose value types depend on the final names.
  const propNames = runType.propNames ?? [];
  const noNameFits = propNames.some((entry) => entry.kind === RunTypeKind.never);
  if (propNames.length > 0) {
    for (const key of Object.keys(parent)) {
      if (declaredMembers.has(key)) {
        if (!namesAllowKey(propNames, key)) dropKey(key, undefined);
        continue;
      }
      const entryValue = parent[key];
      delete parent[key];
      for (let attempt = 0; attempt < 8 && !noNameFits; attempt++) {
        const renamed = mockRunType(propNames[0], ruleOpts, stack);
        if (typeof renamed !== 'string' || renamed in parent || declaredMembers.has(renamed)) continue;
        if (!namesAllowKey(propNames, renamed)) continue;
        parent[renamed] = entryValue;
        break;
      }
    }
  }
  const patternProps = runType.patternProps ?? [];
  if (patternProps.length > 0) {
    const valueOpts = shrinkForNestedItems(options, stack);
    const drawUnder = (key: string, ruleTypes: RunType[], held?: {value: unknown}): {value: unknown} | undefined => {
      const member = declaredMembers.get(key);
      const keyOpts = member ? atName(valueOpts, key) : unnamed(valueOpts);
      return drawFitting(ruleTypes, (member ?? indexMember)?.child, keyOpts, stack, held);
    };
    for (const key of Object.keys(parent)) {
      const ruleTypes = patternValueTypes(runType, key);
      if (ruleTypes.length === 0) continue;
      const isAbsent = isOptional(key) && parent[key] === undefined;
      const drawn = isAbsent ? undefined : drawUnder(key, ruleTypes, {value: parent[key]});
      if (drawn) parent[key] = drawn.value;
      else dropKey(key, ruleTypes);
    }
    const maxKeys = typeof params.maxProperties === 'number' ? params.maxProperties : Infinity;
    // One extra key per pattern, so the pattern-branded key child's sample pool is exercised.
    for (const entry of patternProps) {
      if (!entry.key || Object.keys(parent).length >= maxKeys) continue;
      const generated = mockRunType(entry.key, ruleOpts, stack);
      if (typeof generated !== 'string' || generated in parent || declaredMembers.has(generated)) continue;
      const ruleTypes = keyRuleTypes(runType, generated);
      const drawn = ruleTypes && ruleTypes.length > 0 ? drawUnder(generated, ruleTypes) : undefined;
      if (drawn) parent[generated] = drawn.value;
    }
  }
  return parent;
}

/** An index signature whose mocked names are numbered; a template key draws a new name each time. **/
function hasCountedKeys(member: RunType): boolean {
  return (
    (member.kind as number) === RunTypeKind.indexSignature &&
    (member.index?.kind as number | undefined) !== RunTypeKind.templateLiteral
  );
}

/** A mock value for a function-typed position when nonDataTypes is on, so the mock carries the non-data member. **/
function mockNonDataFunction(): () => undefined {
  return () => undefined;
}

/** `validate` skips a symbol key (`\xFE@tag` in the graph) and `__proto__`, whose write would swap the mock's prototype. **/
function isDroppedName(name: string | number): boolean {
  return name === '__proto__' || (typeof name === 'string' && name.startsWith('\xFE@'));
}

/** A buffer, an `Error` or another native with no data form, or a union with one and no data arm (`ArrayBufferLike`). **/
function isNonSerializable(node: RunType | undefined): boolean {
  if (!node) return false;
  if ((node.kind as number) === RunTypeKind.union) return Boolean(node.notSupported && node.children?.some(isNonSerializable));
  return (node.kind as number) === RunTypeKind.class && (node.subKind as number | undefined) === RunTypeSubKind.nonSerializable;
}

/** A mock instance for a non-serialisable native when nonDataTypes is on, picked from the class name and
 *  defaulting to a small Uint8Array: the serializers always drop or reject it, so only the family matters. **/
function mockNonSerializableNative(runType: RunType): unknown {
  const className =
    typeof runType.typeName === 'string' ? runType.typeName : typeof runType.name === 'string' ? runType.name : '';
  switch (className) {
    case 'ArrayBuffer':
      return new ArrayBuffer(8);
    case 'SharedArrayBuffer':
      return typeof SharedArrayBuffer !== 'undefined' ? new SharedArrayBuffer(8) : new ArrayBuffer(8);
    case 'DataView':
      return new DataView(new ArrayBuffer(8));
    case 'Int8Array':
      return new Int8Array([1, 2, 3]);
    case 'Int32Array':
      return new Int32Array([1, 2, 3]);
    case 'Float64Array':
      return new Float64Array([1.5, 2.5]);
    default:
      return new Uint8Array([1, 2, 3]);
  }
}

/** A tuple mock's item, with the slot it was drawn for. **/
type TupleItem = {slot: number; value: unknown; isNamed: boolean};

/** Drops the repeats that move no other slot: rest items, then optional slots at the very end. **/
function dropTupleRepeats(slots: RunType[], items: TupleItem[]): TupleItem[] {
  const isRest = (item: TupleItem): boolean => restElement(slots[item.slot]) !== undefined;
  const isNew = uniqueTracker();
  // The other slots are read first: a rest item gives way to them.
  const repeats = new Set(items.filter((item) => !isRest(item) && !isNew(item.value)));
  const kept = items.filter((item) => !isRest(item) || isNew(item.value));
  for (let last = kept.at(-1); last && repeats.has(last) && slots[last.slot].optional && !last.isNamed; last = kept.at(-1))
    kept.pop();
  return kept;
}

/** Cuts rest items first, then optional slots at the end, never a required slot. **/
function cutTupleToMax(slots: RunType[], items: TupleItem[], max: number): TupleItem[] {
  const cut = [...items];
  for (let i = cut.length - 1; i >= 0 && cut.length > max; i--) {
    if (restElement(slots[cut[i].slot])) cut.splice(i, 1);
  }
  while (cut.length > max && slots[cut[cut.length - 1].slot].optional && !cut[cut.length - 1].isNamed) cut.pop();
  return cut;
}

/** The count is drawn first, so the values after an always empty collection do not move. **/
function itemCount(drawn: number, ...parts: RunType[]): number {
  return parts.some(hasNoValue) ? 0 : drawn;
}

/** Clamp a collection draw into a structural annotation's `minItems` / `maxItems`, shared by the formattedArray /
 *  formattedSet / formattedMap families, so the mockSwitch rejection loop rarely retries. **/
function clampToItemBounds(params: ItemBoundsParams | undefined, length: number): number {
  if (!params) return length;
  if (typeof params.maxItems === 'number' && length > params.maxItems) length = params.maxItems;
  if (typeof params.minItems === 'number' && length < params.minItems) length = params.minItems;
  return length;
}

function objectParamsOf(runType: RunType): Record<string, unknown> {
  return (runType.formatAnnotation?.name === 'formattedObject' && runType.formatAnnotation.params) || {};
}

/** Under `formattedObject` an array's indexes are the counted keys. **/
function arrayBoundsOf(runType: RunType): ItemBoundsParams | undefined {
  const {minProperties, maxProperties} = objectParamsOf(runType);
  if (minProperties === undefined && maxProperties === undefined) return structuralParamsOf(runType, 'formattedArray');
  return {
    minItems: typeof minProperties === 'number' ? minProperties : undefined,
    maxItems: typeof maxProperties === 'number' ? maxProperties : undefined,
  };
}

function hasObjectRules(runType: RunType): boolean {
  return (
    runType.formatAnnotation?.name === 'formattedObject' || Boolean(runType.patternProps?.length || runType.propNames?.length)
  );
}

function patternValueTypes(runType: RunType, key: string): RunType[] {
  return (runType.patternProps ?? []).filter((entry) => new RegExp(entry.source).test(key)).map((entry) => entry.value);
}

function namesAllowKey(propNames: RunType[], key: string): boolean {
  return propNames.every((entry) => childSchemaMatches(key, entry));
}

/** `undefined` when no value may sit under `key`, an empty list when no pattern matches it. **/
function keyRuleTypes(runType: RunType, key: string): RunType[] | undefined {
  if (!closedAllowsKey(objectParamsOf(runType), key) || !namesAllowKey(runType.propNames ?? [], key)) return undefined;
  return patternValueTypes(runType, key);
}

const FITTING_DRAW_ATTEMPTS = 16;

/** `undefined` when no draw fits every type, untestable ones included. A function that gave `first` is not asked again. **/
function drawFitting(
  ruleTypes: RunType[],
  baseType: RunType | undefined,
  options: ResolvedMockOptions,
  stack: RunType[],
  first?: {value: unknown}
): {value: unknown} | undefined {
  if (ruleTypes.some((ruleType) => ruleType.kind === RunTypeKind.never)) return undefined;
  if (options.part !== undefined && baseType) {
    // Never a rule's draw: `values` names what it wants there.
    const attempts = first && typeof options.part === 'function' ? 1 : FITTING_DRAW_ATTEMPTS;
    for (let attempt = 0; attempt < attempts; attempt++) {
      const value = first && attempt === 0 ? first.value : mockRunType(baseType, options, stack);
      if (ruleTypes.every((ruleType) => childSchemaMatches(value, ruleType))) return {value};
    }
    return undefined;
  }
  const types = baseType ? [...ruleTypes, baseType] : ruleTypes;
  // Formatted types are drawn first: the matcher tests a format only loosely.
  const drawOrder = [...types.filter((type) => type.formatAnnotation), ...types.filter((type) => !type.formatAnnotation)];
  for (const drawType of drawOrder) {
    const others = types.filter((other) => other.id !== drawType.id);
    if (others.length === 0) return {value: mockRunType(drawType, options, stack)};
    for (let attempt = 0; attempt < FITTING_DRAW_ATTEMPTS; attempt++) {
      try {
        const value = mockRunType(drawType, options, stack);
        if (others.every((other) => childSchemaMatches(value, other))) return {value};
      } catch (error) {
        if (!isSamplingError(error)) throw error;
        break;
      }
    }
  }
  return undefined;
}

/** No value helps where a rule refuses the key itself. **/
function keyRuleError(ruleTypes: RunType[] | undefined, place: string): Error {
  return ruleTypes
    ? childMatchError(`no value found for ${place} that fits patternProperties and its own type`)
    : samplingError(`Cannot mock a constrained child (closed or propertyNames refuses ${place}).`);
}

const DEFAULT_MAX_NUMBER = 10000;

function isAnyKind(kind: number): boolean {
  return kind === RunTypeKind.any || kind === RunTypeKind.unknown;
}

function isAbsentKind(kind: number): boolean {
  return kind === RunTypeKind.null || kind === RunTypeKind.undefined || kind === RunTypeKind.void;
}

/** A named filler may also match a `contains` rule, up to the rule's maximum. **/
function hasRoom(checks: ContainsEntry[], isNamed: boolean, held: unknown[], filler: unknown): boolean {
  return checks.every((check) => {
    const meets = (item: unknown): boolean => childSchemaMatches(item, check.child);
    return !meets(filler) || (isNamed && (check.max < 0 || held.filter(meets).length < check.max));
  });
}

// How many times a matched draw may be redrawn after collapsing on insert.
const COLLECTION_DRAW_ATTEMPTS = 32;

/** The `contains` / `uniqueItems` draw BOTH collection mock arms run, so the Set and Map shapes cannot drift:
 *  exactly `min` constructed matches per `contains` entry (each checked against the collection's own member types
 *  by the caller's `drawMatch`), then fillers the loose matcher DEFINITIVELY rejects, up to the clamped count.
 *  `insertKeyOf` is what the collection dedupes on (a Set member, a Map key) under SameValueZero: a colliding
 *  insert silently drops an entry, which would under-satisfy a `contains` min and ship a mock the validator
 *  rejects with nothing to catch it, since a contains-only node carries no annotation for mockSwitch to sample on.
 *  So every draw on a taken key is rejected and redrawn, and only an exhausted MATCH redraw throws.
 *  `uniqueItems` adds the by-value dedupe on top, keyed by canonical JSON over the whole entry. **/
function drawCollectionEntries<T>(spec: {
  length: number;
  containsChecks: ContainsEntry[];
  unique: boolean;
  drawMatch: (child: RunType) => T;
  drawFiller: () => T;
  insertKeyOf: (entry: T) => unknown;
  collapseError: string;
  /** Whether `values` names what is drawn. **/
  isNamed: boolean;
}): T[] {
  const entries: T[] = [];
  // SameValueZero membership, which IS the Map / Set insert rule; an object key or member is a fresh reference
  // every draw, so it can never collide here.
  const takenKeys = new Set<unknown>();
  const isNewValue = uniqueTracker();
  const keep = (entry: T): boolean => {
    const insertKey = spec.insertKeyOf(entry);
    if (takenKeys.has(insertKey)) return false;
    if (spec.unique && !isNewValue(entry)) return false;
    takenKeys.add(insertKey);
    entries.push(entry);
    return true;
  };
  for (const check of spec.containsChecks) {
    if (check.max >= 0 && check.min > check.max) {
      throw new Error('Cannot mock contains: minContains exceeds maxContains — the schema is provably empty.');
    }
    for (let n = 0; n < check.min; n++) {
      let placed = false;
      for (let attempt = 0; attempt < COLLECTION_DRAW_ATTEMPTS && !placed; attempt++) placed = keep(spec.drawMatch(check.child));
      if (!placed) throw samplingError(spec.collapseError);
    }
  }
  let attempts = 0;
  while (entries.length < spec.length && attempts < Math.max(spec.length, 1) * COLLECTION_DRAW_ATTEMPTS) {
    attempts++;
    const filler = spec.drawFiller();
    if (hasRoom(spec.containsChecks, spec.isNamed, entries, filler)) keep(filler);
  }
  return entries;
}

/** Key/value types live at `runType.arguments[i].child`; formattedMap and `contains` act on the `[key, value]` pair. **/
function mockMap(runType: RunType, options: ResolvedMockOptions, stack: RunType[]): Map<unknown, unknown> {
  const mOps = options.mock;
  const random = mOps.random ?? nativeMockRandom;
  const args = (runType.arguments ?? []) as RunType[];
  const keyType = args[0]?.child as RunType | undefined;
  const valueType = args[1]?.child as RunType | undefined;
  const result = new Map<unknown, unknown>();
  if (!keyType || !valueType) return result;
  const mapParams = structuralParamsOf(runType, 'formattedMap');
  const entryOpts = shrinkForNestedItems(options, stack);
  const keyOpts = atName(entryOpts, 'keys');
  const valueOpts = atName(entryOpts, 'values');
  const ruleOpts = unnamed(entryOpts);
  const entries = drawCollectionEntries<[unknown, unknown]>({
    length: itemCount(
      clampToItemBounds(mapParams, mOps.arrayLength ?? random.int(0, mOps.maxRandomItemsLength)),
      keyType,
      valueType
    ),
    containsChecks: (runType.contains ?? []) as ContainsEntry[],
    unique: mapParams?.uniqueItems === true,
    isNamed: keyOpts.part !== undefined || valueOpts.part !== undefined,
    // The contains child is a `[key, value]` tuple; an `unknown` slot skips that half, so `values` may name it.
    drawMatch: (child) => {
      const drawn = mockRunType(child, ruleOpts, stack);
      const isOpen = (slot: number): boolean => isAnyKind(memberChild(child.children?.[slot] ?? child).kind as number);
      const pair: [unknown, unknown] = Array.isArray(drawn) && drawn.length === 2 ? [drawn[0], drawn[1]] : [undefined, undefined];
      if (keyOpts.part !== undefined && isOpen(0)) pair[0] = mockRunType(keyType, keyOpts, stack);
      else if (!childSchemaMatches(pair[0], keyType)) pair[0] = mockRunType(keyType, ruleOpts, stack);
      if (valueOpts.part !== undefined && isOpen(1)) pair[1] = mockRunType(valueType, valueOpts, stack);
      else if (!childSchemaMatches(pair[1], valueType)) pair[1] = mockRunType(valueType, ruleOpts, stack);
      if (!childSchemaMatches(pair, child)) {
        throw samplingError(
          'Cannot mock contains: the contains child and the Map entry type are contradictory (a Map entry is its ' +
            '[key, value] pair). Supply its values with the `values` option.'
        );
      }
      return pair;
    },
    drawFiller: () => [mockRunType(keyType, keyOpts, stack), mockRunType(valueType, valueOpts, stack)],
    insertKeyOf: (pair) => pair[0],
    collapseError:
      'Cannot mock contains: a Map holds one entry per key, so the drawn matches collapsed and minContains cannot ' +
      'be reached. Supply its values with the `values` option.',
  });
  for (const [key, value] of entries) result.set(key, value);
  return result;
}

/** Element type lives at `runType.arguments[0].child`; formattedSet shapes the draw so the rejection loop converges. **/
function mockSet(runType: RunType, options: ResolvedMockOptions, stack: RunType[]): Set<unknown> {
  const mOps = options.mock;
  const random = mOps.random ?? nativeMockRandom;
  const args = (runType.arguments ?? []) as RunType[];
  const elementType = args[0]?.child as RunType | undefined;
  if (!elementType) return new Set<unknown>();
  const setParams = structuralParamsOf(runType, 'formattedSet');
  const setOpts = shrinkForNestedItems(options, stack);
  const memberOpts = atName(setOpts, 'items');
  const ruleOpts = unnamed(setOpts);
  const members = drawCollectionEntries<unknown>({
    length: itemCount(clampToItemBounds(setParams, mOps.arrayLength ?? random.int(0, mOps.maxRandomItemsLength)), elementType),
    containsChecks: (runType.contains ?? []) as ContainsEntry[],
    unique: setParams?.uniqueItems === true,
    isNamed: memberOpts.part !== undefined,
    drawMatch: (child) => {
      const item = mockRunType(child, ruleOpts, stack);
      if (!childSchemaMatches(item, elementType)) {
        throw samplingError(
          'Cannot mock contains: the contains child and the Set member type are contradictory. ' +
            'Supply its values with the `values` option.'
        );
      }
      return item;
    },
    drawFiller: () => mockRunType(elementType, memberOpts, stack),
    insertKeyOf: (member) => member,
    collapseError:
      'Cannot mock contains: a Set holds one copy of a member, so the drawn matches collapsed and minContains ' +
      'cannot be reached. Supply its values with the `values` option.',
  });
  return new Set(members);
}

/** Render a template-literal runtype to a string satisfying its regex.
 *  Layout: `runType.literal.templateLiteral.{texts, placeholders}`. **/
function buildTemplateLiteralString(runType: RunType, mOps: MockOptions, random: MockRandom): string {
  const envelope = (runType.literal ?? null) as TemplateLiteralEnvelope | null;
  const layout = envelope?.templateLiteral;
  if (!layout || !Array.isArray(layout.texts)) return '';
  const texts = layout.texts;
  const placeholders = Array.isArray(layout.placeholders) ? layout.placeholders : [];
  let out = '';
  for (let i = 0; i < texts.length; i++) {
    out += texts[i];
    if (i < placeholders.length) {
      out += renderTemplateLiteralPlaceholder(placeholders[i], mOps, random);
    }
  }
  return out;
}

/** Render one placeholder span to a fragment satisfying the regex anchor. **/
function renderTemplateLiteralPlaceholder(span: TemplateLiteralPlaceholder, mOps: MockOptions, random: MockRandom): string {
  if (!span) return '';
  const kind = typeof span.kind === 'number' ? span.kind : -1;
  switch (kind) {
    case RunTypeKind.literal:
      return span.literal === undefined ? '' : String(span.literal);
    case RunTypeKind.number:
      return String(random.number(mOps.minNumber, mOps.maxNumber));
    case RunTypeKind.bigint:
      return String(random.bigint(mOps.minNumber, mOps.maxNumber));
    case RunTypeKind.string:
    case RunTypeKind.any:
    case RunTypeKind.unknown:
      return random.string(mOps.stringLength ?? random.int(1, mOps.maxRandomStringLength), mOps.stringCharSet || stringCharSet);
    default:
      // Unknown kind — empty string so surrounding text segments still anchor.
      return '';
  }
}
