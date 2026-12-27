// Runtime mock-value generator: walks a RunType graph and produces a value that passes `validate<T>`, a direct
// port of the reference mockType.ts. Unlike other RT families mocking is NOT compiled per-type, the walker is a
// runtime interpreter over `runTypesCache`.
// Cyclic types terminate through `decayOptionsForNesting`, which divides `optionalProbability` and
// `maxRandomItemsLength` by the re-entry count, and `mockRunType` bailing out past `maxMockRecursion`.

import type {
  MockNodeContext,
  MockOptions,
  MockStep,
  ResolvedMockOptions,
  TemplateLiteralEnvelope,
  TemplateLiteralPlaceholder,
} from './mockTypes.ts';
import type {RunType} from '../runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind} from '../go-generated/runTypeKind.generated.ts';
import type {RunTypeKindValue} from '../go-generated/runTypeKind.generated.ts';
import {getMockingFunction} from './mockRegistry.ts';
import {
  childMatchError,
  childSchemaMatches,
  hasFlag,
  hasNoValue,
  memberChild,
  mockableArms,
  restElement,
  slotAt,
} from './childMatch.ts';
import {isSamplingError, samplingError} from './samplingError.ts';
import {closedAllowsKey, isStructuralFormat, structuralFormatAccepts, uniqueTracker} from './structuralFormat.ts';
import type {FormattedCollectionParams} from '../formats/structural.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {nativeMockRandom} from './mockRandom.ts';
import type {MockRandom} from './mockRandom.ts';
import {stringCharSet} from './constants.mock.ts';
import {mockBoundedNativeDate} from './mockDateTimeBounds.ts';
import {mockTemporal, isTemporalSubKind, temporalBoundsFromAnnotation} from './mockTemporal.ts';
import {mockUrlObject} from './mockStringFormat.ts';
import {mockFromGenerator} from './generators/index.ts';
import {isRecursive, recursionLimit} from './recursion.ts';

/** The cycle detector is reference identity, since the runTypes cache shares one object per cyclic ref. **/
export function mockRunType(runType: RunType, options: ResolvedMockOptions, stack: RunType[] = []): unknown {
  stack.push(runType);
  try {
    const nestLevel = countOccurrences(stack, runType) + (options.earlierVisits?.get(runType) ?? 0);
    const limit = recursionLimit(options.mock);
    if (nestLevel > limit) return undefined;
    // With a limit of 1 the first visit of a looping node is also its last.
    const decays = nestLevel > 1 || (limit < 2 && isRecursive(runType));
    const decayed = decays ? decayOptionsForNesting(options, nestLevel) : options;
    let mocked = mockSwitch(runType, decayed, stack);
    // Apply the format's declared `transform` (trim / case / replace / stripSeparators) so the mock is the
    // canonical value; it is the `formatTransform` RT fn compiled for this type, noop when none is declared.
    if (runType.formatAnnotation && mocked !== undefined) {
      const transform = lookupFormatTransform(runType.id);
      if (transform) mocked = transform(mocked);
    }
    return mocked;
  } finally {
    stack.pop();
  }
}

// The formatTransform family tag, mirroring the Go CacheModule tag in pkg/constants/constants.go.
// Compiled entries register under `<fmtFnHash>_<typeId>`, and the 3-char fnHash folds the binary version, which
// the runtime can't reconstruct: the lookup must go through findRTForType, never a literal `'fmt_' + id` key.
const FORMAT_TRANSFORM_FAMILY = 'fmt';

/** Resolve the compiled formatTransform fn for a type id, or undefined
 *  when the format declares no transform (noop) or no entry exists. **/
function lookupFormatTransform(id: string): ((value: unknown) => unknown) | undefined {
  const entry = getRTUtils().findRTForType(FORMAT_TRANSFORM_FAMILY, id);
  if (!entry || entry.isNoop || !entry.fn) return undefined;
  const fn: unknown = entry.fn;
  return fn as (value: unknown) => unknown;
}

/** Reference identity; the hand-rolled loop avoids a `.filter().length` allocation on the hot path. **/
function countOccurrences(stack: RunType[], target: RunType): number {
  let count = 0;
  for (let i = 0; i < stack.length; i++) {
    if (stack[i] === target) count++;
  }
  return count;
}

function visitCounts(stack: RunType[], options: ResolvedMockOptions): Map<RunType, number> {
  const counts = new Map(options.earlierVisits);
  for (const node of stack) counts.set(node, (counts.get(node) ?? 0) + 1);
  return counts;
}

/** Reduces optional-probability and item-length by nesting depth so cyclic types bottom out.
 *  Returns a shallow copy, sharing the read-only inner pools; mirrors `getMockOptionsForNestedElements`. **/
function decayOptionsForNesting(options: ResolvedMockOptions, nestLevel: number): ResolvedMockOptions {
  const mOps = options.mock;
  const maxDepth = recursionLimit(mOps);
  const divisor = nestLevel;
  const newProv = nestLevel >= maxDepth ? 0 : mOps.optionalProbability / divisor;
  const newMaxLength = nestLevel >= maxDepth ? 0 : decayItemsLength(mOps.maxRandomItemsLength, nestLevel);
  const next: MockOptions = {
    ...mOps,
    optionalProbability: newProv,
    maxRandomItemsLength: newMaxLength,
  };
  if (mOps.optionalPropertyProbability) {
    // The reference source double-divides (a typo); port the intent, matching the global `optionalProbability` decay.
    const entries = Object.entries(mOps.optionalPropertyProbability).map(([key, value]) => {
      const decayed = nestLevel >= maxDepth ? 0 : value / divisor;
      return [key, decayed] as const;
    });
    next.optionalPropertyProbability = Object.fromEntries(entries);
  }
  if (mOps.arrayLength !== undefined) {
    next.arrayLength = nestLevel >= maxDepth ? 0 : decayItemsLength(mOps.arrayLength, nestLevel);
  }
  return {...options, mock: next};
}

/** Shared by recursive re-entry and nested collections. **/
function decayItemsLength(length: number, nestLevel: number): number {
  return Math.round(length / nestLevel);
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

/** These kinds only forward to their child, so a hook sees the child instead. **/
function isWrapperKind(kind: number): boolean {
  return (
    kind === RunTypeKind.property ||
    kind === RunTypeKind.propertySignature ||
    kind === RunTypeKind.tupleMember ||
    kind === RunTypeKind.parameter
  );
}

// Step 1 (60, 30, 10, 3) mocked a four-level Record / Set / Map in ~80 ms, step 2 (60, 20, 4, 1) in ~10 ms.
const COLLECTION_LEVEL_STEP = 2;

/** A flat cap multiplies per level (60^4 entries at four levels); an explicit `arrayLength` or hook length wins. **/
function shrinkForNestedItems(options: ResolvedMockOptions, stack: RunType[]): ResolvedMockOptions {
  let nestLevel = 1;
  for (let i = 0; i < stack.length; i++) if (isItemCollection(stack[i])) nestLevel += COLLECTION_LEVEL_STEP;
  const mOps = options.mock;
  return {...options, mock: {...mOps, maxRandomItemsLength: decayItemsLength(mOps.maxRandomItemsLength, nestLevel)}};
}

// ─────────────────────── MockNodeHook cursor threading ───────────────────────
// The hook cursor steps down at each property, item and slot; with no cursor every helper returns `options` as is.

function withHookStep(options: ResolvedMockOptions, step: MockStep): ResolvedMockOptions {
  const hook = options.hook;
  if (!hook || options.hookCursor === undefined || !hook.descend) return options;
  const next = hook.descend(options.hookCursor, step);
  if (next === options.hookCursor) return options;
  return {...options, hookCursor: next};
}

/** Detaches the hook below a node no step names (an index signature). **/
function withoutHook(options: ResolvedMockOptions): ResolvedMockOptions {
  if (options.hookCursor === undefined) return options;
  return {...options, hookCursor: undefined};
}

function hookNodeContext(runType: RunType, options: ResolvedMockOptions, random: MockRandom): MockNodeContext | undefined {
  if (!options.hook || options.hookCursor === undefined) return undefined;
  return {
    runType,
    random,
    mock: options.mock,
    generate: (name, params) => mockFromGenerator(name, params, random),
  };
}

/** MockNodeHook.present's verdict; see it there for what each answer means. **/
function hookPresence(runType: RunType, options: ResolvedMockOptions, random: MockRandom): boolean | undefined {
  if (!options.hook?.present) return undefined;
  const node = hookNodeContext(runType, options, random);
  return node ? options.hook.present(options.hookCursor, node) : undefined;
}

// Bounded rejection sampling for constrained structural formats: the admissible set is dense, so a handful of
// draws converges, and a type whose candidates keep failing is an authoring problem that must surface loudly.
const STRUCTURAL_MOCK_ATTEMPTS = 32;

/** One `contains` entry as the wire carries it on a node. **/
type ContainsEntry = {child: RunType; min: number; max: number};

/** Structural-format nodes reject-sample from the base generator, hook values included, and keep the first
 *  candidate satisfying the constraints; a pool that never satisfies them throws rather than ship unsound mocks. **/
function mockSwitch(runType: RunType, options: ResolvedMockOptions, stack: RunType[]): unknown {
  // Arrays pre-shape their draws, so this loop mostly polices tuple / record / bare-object bases.
  const structural = isStructuralFormat(runType.formatAnnotation) ? runType.formatAnnotation : undefined;
  if (!structural) return mockVisitor(runType, options, stack);
  for (let attempt = 0; attempt < STRUCTURAL_MOCK_ATTEMPTS; attempt++) {
    // Short and empty arrays dodge contains / minItems constraints long random ones keep failing (a ~1e-4 flake).
    const attemptOptions: ResolvedMockOptions =
      attempt < STRUCTURAL_MOCK_ATTEMPTS / 2 ? options : {...options, mock: shortArrays(options.mock, attempt % 3)};
    const candidate = mockVisitor(runType, attemptOptions, stack);
    if (!structuralFormatAccepts(candidate, structural)) continue;
    return candidate;
  }
  throw samplingError(
    `Cannot mock a structural format: ${STRUCTURAL_MOCK_ATTEMPTS} candidates all failed the ${String(runType.formatAnnotation?.name)} constraints. ` +
      'Supply its values with a mock hook that satisfies them.'
  );
}

/** The same mock options with every collection draw `length` long. **/
function shortArrays(mock: MockOptions, length: number): MockOptions {
  return {...mock, arrayLength: length};
}

/** Per-kind dispatch; new kinds land here, NOT in helper files, so the whole switch lives in one place. **/
function mockVisitor(runType: RunType, options: ResolvedMockOptions, stack: RunType[]): unknown {
  const mOps = options.mock;
  // Native fallback for a path that bypassed createMockDataFn, e.g. a test calling mockRunType directly.
  const random = mOps.random ?? nativeMockRandom;
  const kind = runType.kind as RunTypeKindValue;
  // A caller hook's value comes before the format and kind defaults.
  const hookNode = isWrapperKind(kind) ? undefined : hookNodeContext(runType, options, random);
  if (hookNode && options.hook!.value) {
    const supplied = options.hook!.value(options.hookCursor, hookNode);
    if (supplied) return supplied.value;
  }

  // Pattern formats draw from mockSamples (a regex can't be reversed); undefined falls through to the kind default.
  if (runType.formatAnnotation) {
    const mockFn = getMockingFunction(kind);
    if (mockFn) {
      const mocked = mockFn(runType.formatAnnotation, random, mOps);
      if (mocked !== undefined) return mocked;
    }
  }

  switch (kind) {
    case RunTypeKind.never:
      throw new Error('Cannot mock never type.');
    case RunTypeKind.any:
    case RunTypeKind.unknown:
      return random.any(mOps.anyValuesList);
    case RunTypeKind.string:
      return random.string(mOps.stringLength ?? random.int(1, mOps.maxRandomStringLength), mOps.stringCharSet || stringCharSet);
    case RunTypeKind.number: {
      const hookBounds = hookNode ? options.hook!.bounds?.(options.hookCursor, hookNode) : undefined;
      const min = typeof hookBounds?.min === 'number' ? hookBounds.min : mOps.minNumber;
      const max = typeof hookBounds?.max === 'number' ? hookBounds.max : mOps.maxNumber;
      return random.number(min, max);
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
      const index = mOps.enumIndex ?? random.int(0, values.length - 1);
      return values[index];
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
        // Unbranded Date only: a format's own bounds, which validate enforces, are never widened by the hook.
        const hookBounds = hookNode ? options.hook!.bounds?.(options.hookCursor, hookNode) : undefined;
        const minDate = hookBounds?.min instanceof Date ? hookBounds.min : mOps.minDate;
        const maxDate = hookBounds?.max instanceof Date ? hookBounds.max : mOps.maxDate;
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
      return buildObjectLiteral(runType, options, stack, mOps);
    }
    case RunTypeKind.array: {
      const child = runType.child as RunType | undefined;
      if (!child) throw new Error('Cannot mock array: child runtype missing.');
      // Clamping the draw and filling unique-aware lets mockSwitch's rejection loop converge.
      const arrayParams = arrayBoundsOf(runType);
      const hookLength = hookNode ? options.hook!.length?.(options.hookCursor, hookNode) : undefined;
      const drawnLength = hookLength ?? mOps.arrayLength ?? random.int(0, mOps.maxRandomItemsLength);
      const length = itemCount(clampToItemBounds(arrayParams, drawnLength), child);
      const childOpts = withHookStep(shrinkForNestedItems(options, stack), {kind: 'item'});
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
            const item = mockRunType(entry.child, childOpts, stack);
            if (!childSchemaMatches(item, child)) {
              throw samplingError(
                'Cannot mock contains: the contains child and the items type are contradictory. ' +
                  'Supply its values with a mock hook.'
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
              'Supply its values with a mock hook.'
          );
        }
        // Key rules differ per index: a match may have to wait.
        const items: unknown[] = [];
        let fillerAttempts = 0;
        while ((matched.length > 0 || items.length < length) && fillerAttempts < 64) {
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
          if (containsChecks.some((entry) => childSchemaMatches(filler.value, entry.child))) continue;
          if (!unique || isNew(filler.value)) items.push(filler.value);
        }
        if (matched.length > 0) throw childMatchError('the key rules leave no index for a value `contains` needs');
        return items;
      }
      if (length === 0) return [];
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
        if (items.length < minItems) {
          throw samplingError(
            `Cannot mock a uniqueItems array: the element type cannot produce ${minItems} distinct values. ` +
              'Supply enough distinct values with a mock hook.'
          );
        }
        return items;
      }
      const items: unknown[] = [];
      for (let i = 0; i < length; i++) {
        const item = drawItem(i);
        if (!item) break;
        items.push(item.value);
      }
      return items;
    }
    case RunTypeKind.tuple: {
      const children = (runType.children ?? []) as RunType[];
      // `paramsOptions` applies here too: `Parameters<typeof fn>` reflects as a tuple.
      const perElemOptions = mOps.tupleOptions ?? mOps.paramsOptions;
      const slotOptions = (index: number): ResolvedMockOptions => {
        const baseOpts = withHookStep(options, {kind: 'slot', index});
        return perElemOptions?.[index] ? mergeChildOptions(baseOpts, perElemOptions[index]) : baseOpts;
      };
      const flattened: unknown[] = [];
      for (let slot = 0; slot < children.length; slot++) {
        const value = mockRunType(children[slot], slotOptions(slot), stack);
        if (isRestTupleMember(children[slot]) && Array.isArray(value)) flattened.push(...(value as unknown[]));
        else flattened.push(value);
      }
      // Dedupe, then cap, so the mockSwitch rejection loop converges; what may not be dropped fails there and re-rolls.
      let shaped = flattened;
      const arrayParams = arrayBoundsOf(runType);
      if (arrayParams) {
        if (arrayParams.uniqueItems === true) {
          shaped = dropTupleRepeats(children, shaped);
        }
        if (typeof arrayParams.maxItems === 'number') shaped = cutTupleToMax(children, shaped, arrayParams.maxItems);
      }
      const ruled: unknown[] = [];
      let endedRest: RunType | undefined;
      for (let i = 0; i < shaped.length; i++) {
        const slot = slotAt(children, i, shaped.length);
        const member = children[slot];
        if (member === endedRest) continue;
        const index = ruled.length;
        const ruleTypes = keyRuleTypes(runType, String(index));
        if (ruleTypes?.length === 0) {
          ruled.push(shaped[i]);
          continue;
        }
        const restType = restElement(member);
        const slotOpts = restType
          ? withHookStep(shrinkForNestedItems(slotOptions(slot), stack), {kind: 'item'})
          : slotOptions(slot);
        const drawn = ruleTypes && drawFitting(ruleTypes, restType ?? memberChild(member), slotOpts, stack);
        if (!drawn && !member.optional && !restType) throw keyRuleError(ruleTypes, `index ${index}`);
        if (drawn) ruled.push(drawn.value);
        else if (restType) endedRest = member;
        else break;
      }
      shaped = ruled;
      // Fixed tuple slots cannot be spliced: contains passes only if provably met (min 0, loose over-count in max).
      const tupleContains = (runType.contains ?? []) as ContainsEntry[];
      for (const entry of tupleContains) {
        const overCount = shaped.filter((item) => childSchemaMatches(item, entry.child)).length;
        if (entry.min > 0 || (entry.max >= 0 && overCount > entry.max)) {
          throw new Error('Cannot mock contains over a tuple (prefixItems) base. Supply its values with a mock hook.');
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
        const itemOpts = withHookStep(shrinkForNestedItems(options, stack), {kind: 'item'});
        const items: unknown[] = [];
        for (let i = 0; i < length; i++) items.push(mockRunType(child, itemOpts, stack));
        return items;
      }
      if (runType.optional && !isRestTupleMember(runType)) {
        const present = hookPresence(runType, options, random);
        if (present === false || (present === undefined && random.float() > mOps.optionalProbability)) return undefined;
        if (hasNoValue(child)) return undefined;
      }
      return mockRunType(child, options, stack);
    }
    case RunTypeKind.rest: {
      const child = runType.child as RunType | undefined;
      if (!child) return [];
      const length = itemCount(random.int(0, mOps.maxRandomItemsLength), child);
      const itemOpts = withHookStep(shrinkForNestedItems(options, stack), {kind: 'item'});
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
      const name = runType.name as string | number | undefined;
      const perPropProb = mOps.optionalPropertyProbability;
      // Own entries only: a plain table inherits `toString`.
      const tableProbability =
        perPropProb && name !== undefined && Object.prototype.hasOwnProperty.call(perPropProb, name)
          ? perPropProb[name]
          : undefined;
      const probability = tableProbability !== undefined ? tableProbability : mOps.optionalProbability;
      if (probability < 0 || probability > 1) {
        throw new Error('optionalProbability must be between 0 and 1');
      }
      if (runType.optional) {
        const present = hookPresence(runType, options, random);
        if (present === false || (present === undefined && random.float() > probability)) return undefined;
        if (hasNoValue(child) || (!mOps.nonDataTypes && isNonSerializable(child))) return undefined;
      }
      return mockRunType(child, options, stack);
    }
    case RunTypeKind.indexSignature: {
      const child = runType.child as RunType | undefined;
      const keyType = runType.index as RunType | undefined;
      if (!child || !keyType) return {};
      const maxKeys = Math.max(mOps.maxRandomItemsLength, options.minIndexKeys ?? 0);
      const length = itemCount(random.int(0, maxKeys), child);
      const valueOpts = {...withoutHook(shrinkForNestedItems(options, stack)), minIndexKeys: undefined};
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
      // With no arm left the full list stays: it throws anyway.
      const survivors = mockableArms(runType, mOps.nonDataTypes);
      const children = survivors.length > 0 ? survivors : allChildren;
      if (children.length === 0) throw new Error('Cannot mock union with no branches.');
      const forced = mOps.unionIndex;
      if (forced !== undefined && (!Number.isInteger(forced) || forced < 0 || forced >= children.length)) {
        throw new Error('unionIndex must be between 0 and the number of types in the union.');
      }
      const index = mOps.unionIndex ?? random.int(0, children.length - 1);
      // An explicit unionIndex is the author's pick — no silent fallback.
      if (mOps.unionIndex !== undefined) return mockRunType(children[index], options, stack);
      // A constrained arm can exhaust its sampling while its siblings are fine; only an all-arms failure surfaces.
      let samplingFailure: unknown;
      for (let offset = 0; offset < children.length; offset++) {
        const arm = children[(index + offset) % children.length];
        try {
          return mockRunType(arm, options, stack);
        } catch (error) {
          if (!isSamplingError(error)) throw error;
          samplingFailure = error;
        }
      }
      throw samplingFailure;
    }
    case RunTypeKind.templateLiteral:
      return buildTemplateLiteralString(runType, mOps, random);
    case RunTypeKind.promise: {
      const child = runType.child as RunType | undefined;
      const timeOut = mOps.promiseTimeOut || 0;
      // The stack is empty again when a timer fires.
      const innerOptions = timeOut > 0 ? {...options, earlierVisits: visitCounts(stack, options)} : options;
      const resolveInner = () => (child ? mockRunType(child, innerOptions, stack) : undefined);
      return new Promise((resolve, reject) => {
        const finish = () => {
          if (mOps.promiseReject) return reject(mOps.promiseReject);
          // On a timer a throw escapes uncaught: it rejects instead.
          try {
            resolve(resolveInner());
          } catch (error) {
            reject(error);
          }
        };
        if (timeOut > 0) setTimeout(finish, timeOut);
        else finish();
      });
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
  // A declared property keeps its own value under an index key of the same name.
  const addIndexed = (indexed: unknown): void => {
    if (!indexed || typeof indexed !== 'object') return;
    const source = indexed as Record<string, unknown>;
    for (const key of Reflect.ownKeys(source)) {
      // A symbol key needs Reflect: the mock record is typed by string and number keys only.
      if (typeof key === 'symbol') Reflect.set(parent, key, Reflect.get(source, key));
      else if (!declaredMembers.has(key)) parent[key] = source[key];
    }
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
      addIndexed(mockRunType(member, options, stack));
      continue;
    }
    if (name === undefined) continue;
    if (!member.optional && !mOps.nonDataTypes && isNonSerializable(member.child as RunType | undefined)) continue;
    if (isDroppedName(name) && hasNoValue(member.child as RunType | undefined)) continue;
    // The property / propertySignature arm threads these options through to the member's child value.
    const memberOpts = withHookStep(options, {kind: 'property', name});
    const value = mockRunType(member, memberOpts, stack);
    // Drawn first, so the members after a dropped one do not move.
    // `validate` reads an own `stack: undefined` as a present one; an inherited name (`toString`) needs the own `undefined`.
    const isAbsentStack = value === undefined && member.optional && member.nonEnumerable && !(name in parent);
    if (!isDroppedName(name) && !isAbsentStack) parent[name] = value;
  }
  // Record mocks deal out dozens of index keys, so rejection sampling in mockSwitch alone cannot converge.
  // Shapes the trims and top-up cannot fix (a closed literal below its minProperties) reach its loud give-up.
  const params = objectParamsOf(runType);
  const isOptional = (key: string) => Boolean(declaredMembers.get(key)?.optional);
  const isAbsent = (key: string) => isOptional(key) && parent[key] === undefined;
  // An index signature on a closed object deals out keys `closed` refuses, so this runs after every index draw.
  const trimDisallowedKeys = (): void => {
    for (const key of Object.keys(parent)) {
      if ((!declaredMembers.has(key) || isOptional(key)) && !closedAllowsKey(params, key)) delete parent[key];
    }
  };
  // Absent optional keys go first: one holding `undefined` still counts as a key.
  const trimToMaxKeys = (): void => {
    const maxKeys = params.maxProperties;
    if (typeof maxKeys !== 'number') return;
    for (const droppable of [isAbsent, (key: string) => !declaredMembers.has(key), isOptional]) {
      for (const key of Object.keys(parent)) {
        if (Object.keys(parent).length <= maxKeys) return;
        if (droppable(key)) delete parent[key];
      }
    }
  };
  trimDisallowedKeys();
  trimToMaxKeys();
  const minKeys = typeof params.minProperties === 'number' ? params.minProperties : 0;
  // `{}` takes any key, like `object`.
  if ((runType.kind as number) === RunTypeKind.object || children.length === 0) {
    for (let i = 0; Object.keys(parent).length < minKeys && i < minKeys; i++) parent['key' + i] = i;
    trimDisallowedKeys();
  } else if (indexMember) {
    for (let attempt = 0; Object.keys(parent).length < minKeys && attempt < 32; attempt++) {
      addIndexed(mockRunType(indexMember, {...options, minIndexKeys: minKeys}, stack));
      trimDisallowedKeys();
    }
    trimToMaxKeys();
  }
  const dropKey = (key: string, ruleTypes: RunType[] | undefined): void => {
    const member = declaredMembers.get(key);
    if (member && !member.optional) throw keyRuleError(ruleTypes, `property '${key}'`);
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
        const renamed = mockRunType(propNames[0], options, stack);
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
    const drawUnder = (key: string, ruleTypes: RunType[]): {value: unknown} | undefined => {
      const member = declaredMembers.get(key);
      const keyOpts = member ? withHookStep(valueOpts, {kind: 'property', name: key}) : withoutHook(valueOpts);
      return drawFitting(ruleTypes, (member ?? indexMember)?.child, keyOpts, stack);
    };
    for (const key of Object.keys(parent)) {
      const ruleTypes = patternValueTypes(runType, key);
      if (ruleTypes.length === 0) continue;
      const drawn = isAbsent(key) ? undefined : drawUnder(key, ruleTypes);
      if (drawn) parent[key] = drawn.value;
      else dropKey(key, ruleTypes);
    }
    const maxKeys = typeof params.maxProperties === 'number' ? params.maxProperties : Infinity;
    // One extra key per pattern, so the pattern-branded key child's sample pool is exercised.
    for (const entry of patternProps) {
      if (!entry.key || Object.keys(parent).length >= maxKeys) continue;
      const generated = mockRunType(entry.key, options, stack);
      if (typeof generated !== 'string' || generated in parent || declaredMembers.has(generated)) continue;
      const ruleTypes = keyRuleTypes(runType, generated);
      const drawn = ruleTypes && ruleTypes.length > 0 ? drawUnder(generated, ruleTypes) : undefined;
      if (drawn) parent[generated] = drawn.value;
    }
  }
  return parent;
}

/** A mock value for a function-typed position when nonDataTypes is on, so the mock carries the non-data member. **/
function mockNonDataFunction(): () => undefined {
  return () => undefined;
}

/** `validate` skips both: a symbol key, which the graph only names (`\xFE@tag`), and `__proto__`, whose write would swap
 *  the mock's prototype. **/
function isDroppedName(name: string | number): boolean {
  return name === '__proto__' || (typeof name === 'string' && name.startsWith('\xFE@'));
}

/** A buffer, an `Error` or another native with no data form, or a union of only those (`ArrayBufferLike`). **/
function isNonSerializable(node: RunType | undefined): boolean {
  if (!node) return false;
  if ((node.kind as number) === RunTypeKind.union)
    return Boolean(node.children?.length) && node.children!.every(isNonSerializable);
  return (node.kind as number) === RunTypeKind.class && node.subKind === RunTypeSubKind.nonSerializable;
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

/** True iff `member` is a tuple/parameter wrapper around RunTypeKind.rest. **/
function isRestTupleMember(member: RunType): boolean {
  if ((member.kind as number) === RunTypeKind.rest) return true;
  if (hasFlag(member.flags, 'rest')) return true;
  const child = member.child as RunType | undefined;
  return child !== undefined && (child.kind as number) === RunTypeKind.rest;
}

/** Drops the repeats that move no other slot: rest items, then optional slots at the very end. **/
function dropTupleRepeats(slots: RunType[], items: unknown[]): unknown[] {
  const isRestItem = items.map((_, index) => isRestTupleMember(slots[slotAt(slots, index, items.length)]));
  const isNew = uniqueTracker();
  // The other slots are read first: a rest item gives way to them.
  const repeats = items.map((item, index) => !isRestItem[index] && !isNew(item));
  const kept: {value: unknown; repeat: boolean}[] = [];
  items.forEach((value, index) => {
    if (!isRestItem[index] || isNew(value)) kept.push({value, repeat: repeats[index]});
  });
  while (kept.length > 0 && kept[kept.length - 1].repeat && slots[slotAt(slots, kept.length - 1, kept.length)].optional)
    kept.pop();
  return kept.map((entry) => entry.value);
}

/** Cuts rest items first, then optional slots at the end, never a required slot. **/
function cutTupleToMax(slots: RunType[], items: unknown[], max: number): unknown[] {
  const cut = [...items];
  const rest = slots.findIndex(isRestTupleMember);
  if (rest >= 0 && cut.length > max) {
    const restItems = Math.max(0, cut.length - (slots.length - 1));
    const dropped = Math.min(restItems, cut.length - max);
    cut.splice(rest + restItems - dropped, dropped);
  }
  while (cut.length > max && slots[cut.length - 1].optional) cut.pop();
  return cut;
}

/** The element options REPLACE the mock bag, so carry the seeded random source over when they omit it, or a
 *  `{seed}` + `tupleOptions` / `paramsOptions` mock loses determinism for the overridden slots. **/
function mergeChildOptions(options: ResolvedMockOptions, childMock: MockOptions): ResolvedMockOptions {
  const parentMock = options.mock;
  return {...options, mock: {...childMock, random: childMock.random ?? parentMock.random}};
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

/** `undefined` when no draw fits every type, a type the matcher cannot test included. **/
function drawFitting(
  ruleTypes: RunType[],
  baseType: RunType | undefined,
  options: ResolvedMockOptions,
  stack: RunType[]
): {value: unknown} | undefined {
  if (ruleTypes.some((ruleType) => ruleType.kind === RunTypeKind.never)) return undefined;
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

function keyRuleError(ruleTypes: RunType[] | undefined, place: string): Error {
  return childMatchError(
    ruleTypes
      ? `no value found for ${place} that fits patternProperties and its own type`
      : `closed or propertyNames refuses ${place}`
  );
}

/** The collection bounds a formattedArray / formattedSet / formattedMap annotation carries. **/
type ItemBoundsParams = Pick<FormattedCollectionParams, 'minItems' | 'maxItems' | 'uniqueItems'>;

function structuralParamsOf(runType: RunType, name: string): ItemBoundsParams | undefined {
  const annotation = runType.formatAnnotation;
  if (annotation?.name !== name) return undefined;
  const params = annotation.params;
  const minItems = params?.minItems;
  const maxItems = params?.maxItems;
  const uniqueItems = params?.uniqueItems;
  return {
    minItems: typeof minItems === 'number' ? minItems : undefined,
    maxItems: typeof maxItems === 'number' ? maxItems : undefined,
    uniqueItems: uniqueItems === true ? true : undefined,
  };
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
    if (spec.containsChecks.some((check) => childSchemaMatches(filler, check.child))) continue;
    keep(filler);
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
  const keyOpts = withHookStep(entryOpts, {kind: 'mapKey'});
  const valueOpts = withHookStep(entryOpts, {kind: 'mapValue'});
  const entries = drawCollectionEntries<[unknown, unknown]>({
    length: itemCount(
      clampToItemBounds(mapParams, mOps.arrayLength ?? random.int(0, mOps.maxRandomItemsLength)),
      keyType,
      valueType
    ),
    containsChecks: (runType.contains ?? []) as ContainsEntry[],
    unique: mapParams?.uniqueItems === true,
    // The contains child is a tuple over `[key, value]`; an `unknown` slot means "skip this half".
    drawMatch: (child) => {
      const drawn = mockRunType(child, withHookStep(entryOpts, {kind: 'item'}), stack);
      const pair: [unknown, unknown] = Array.isArray(drawn) && drawn.length === 2 ? [drawn[0], drawn[1]] : [undefined, undefined];
      if (!childSchemaMatches(pair[0], keyType)) pair[0] = mockRunType(keyType, keyOpts, stack);
      if (!childSchemaMatches(pair[1], valueType)) pair[1] = mockRunType(valueType, valueOpts, stack);
      if (!childSchemaMatches(pair, child)) {
        throw samplingError(
          'Cannot mock contains: the contains child and the Map entry type are contradictory (a Map entry is its ' +
            '[key, value] pair). Supply its values with a mock hook.'
        );
      }
      return pair;
    },
    drawFiller: () => [mockRunType(keyType, keyOpts, stack), mockRunType(valueType, valueOpts, stack)],
    insertKeyOf: (pair) => pair[0],
    collapseError:
      'Cannot mock contains: a Map holds one entry per key, so the drawn matches collapsed and minContains cannot ' +
      'be reached. Supply its values with a mock hook.',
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
  const memberOpts = withHookStep(setOpts, {kind: 'setValue'});
  // A contains draw is one of the members it must hold, reached as an item.
  const containsOpts = withHookStep(setOpts, {kind: 'item'});
  const members = drawCollectionEntries<unknown>({
    length: itemCount(clampToItemBounds(setParams, mOps.arrayLength ?? random.int(0, mOps.maxRandomItemsLength)), elementType),
    containsChecks: (runType.contains ?? []) as ContainsEntry[],
    unique: setParams?.uniqueItems === true,
    drawMatch: (child) => {
      const item = mockRunType(child, containsOpts, stack);
      if (!childSchemaMatches(item, elementType)) {
        throw samplingError(
          'Cannot mock contains: the contains child and the Set member type are contradictory. ' +
            'Supply its values with a mock hook.'
        );
      }
      return item;
    },
    drawFiller: () => mockRunType(elementType, memberOpts, stack),
    insertKeyOf: (member) => member,
    collapseError:
      'Cannot mock contains: a Set holds one copy of a member, so the drawn matches collapsed and minContains ' +
      'cannot be reached. Supply its values with a mock hook.',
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
