// Builds the `values` option for any type: random parts, each a function or settings as `MockValues<T>` allows them.

import {RunTypeKind, RunTypeSubKind, type RunTypeKindValue} from '../../src/go-generated/runTypeKind.generated.ts';
import {hasFlag, mockableArms} from '../../src/mocking/childMatch.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import type {MockFieldContext} from '../../src/mocking/mockTypes.ts';
import type {RunType} from '../../src/runtypes/types.ts';

const MAX_DEPTH = 5;
const ABSENT: number[] = [RunTypeKind.null, RunTypeKind.undefined, RunTypeKind.void];

/** Undefined when this draw names nothing. */
export function valuesOf(runType: RunType, seed: number): unknown {
  return new ValuesBuilder(new MockRandom(seed)).part(runType, 0);
}

class ValuesBuilder {
  private readonly random: MockRandom;

  constructor(random: MockRandom) {
    this.random = random;
  }

  private chance(odds: number): boolean {
    return this.random.float() < odds;
  }

  part(node: RunType, depth: number, canBeAbsent = false): unknown {
    const settings = depth < MAX_DEPTH && this.chance(depth === 0 ? 0.9 : 0.7) ? this.settings(node, depth + 1) : undefined;
    return settings ?? this.answer(node, canBeAbsent);
  }

  /** Its draws come from the mock's own source, so a comparison sees each question and its place. */
  private answer(node: RunType, canBeAbsent: boolean): (context: MockFieldContext) => unknown {
    const leavesOut = canBeAbsent && this.chance(0.3);
    const holdsMore = this.chance(0.1);
    return ({random}) => {
      if (leavesOut && random.boolean()) return undefined;
      // Without a delay: the promises of a list that its rules refused would draw after the call, at no fixed time.
      const options = {...defaultMockOptions, maxRandomItemsLength: holdsMore ? 6 : 2, promiseTimeOut: 0, random};
      return mockRunType(node, {mock: options}, []);
    };
  }

  private named(entries: [string | number, () => unknown][], odds = 0.6): Record<string | number, unknown> {
    const parts: Record<string | number, unknown> = {};
    for (const [name, build] of entries) if (this.chance(odds)) parts[name] = build();
    return parts;
  }

  private settings(node: RunType, depth: number): unknown {
    const child = (of: unknown) => () => this.part(of as RunType, depth);
    const args = (node.arguments ?? []) as RunType[];
    const kind = node.kind as RunTypeKindValue;
    switch (kind) {
      case RunTypeKind.number:
        return node.formatAnnotation ? undefined : this.limits((limit) => limit);
      case RunTypeKind.class:
        switch (node.subKind as number | undefined) {
          case RunTypeSubKind.date:
            return node.formatAnnotation ? undefined : this.limits((limit) => new Date(limit * 1000));
          case RunTypeSubKind.map:
            return this.named([
              ['keys', child(args[0]?.child)],
              ['values', child(args[1]?.child)],
            ]);
          case RunTypeSubKind.set:
            return this.named([['items', child(args[0]?.child)]]);
          case undefined:
          case 0:
            return this.fields(node, depth);
        }
        return undefined;
      case RunTypeKind.objectLiteral:
        return this.fields(node, depth);
      case RunTypeKind.array:
        return this.named([
          ['items', child(node.child)],
          ['length', () => this.random.int(0, 4)],
        ]);
      case RunTypeKind.tuple: {
        const slots = (node.children ?? []).map((slot) => {
          if (hasFlag(slot.flags, 'rest') || this.chance(0.4)) return undefined;
          return this.part(slot.child as RunType, depth, Boolean(slot.optional));
        });
        return slots;
      }
      case RunTypeKind.union: {
        const present = mockableArms(node, false).filter((arm) => !ABSENT.includes(arm.kind as number));
        return present.length === 1 ? this.settings(present[0], depth) : undefined;
      }
      case RunTypeKind.never:
      case RunTypeKind.any:
      case RunTypeKind.unknown:
      case RunTypeKind.void:
      case RunTypeKind.object:
      case RunTypeKind.string:
      case RunTypeKind.boolean:
      case RunTypeKind.symbol:
      case RunTypeKind.bigint:
      case RunTypeKind.null:
      case RunTypeKind.undefined:
      case RunTypeKind.regexp:
      case RunTypeKind.literal:
      case RunTypeKind.templateLiteral:
      case RunTypeKind.property:
      case RunTypeKind.method:
      case RunTypeKind.function:
      case RunTypeKind.parameter:
      case RunTypeKind.promise:
      case RunTypeKind.typeParameter:
      case RunTypeKind.enum:
      case RunTypeKind.intersection:
      case RunTypeKind.tupleMember:
      case RunTypeKind.enumMember:
      case RunTypeKind.rest:
      case RunTypeKind.indexSignature:
      case RunTypeKind.propertySignature:
      case RunTypeKind.methodSignature:
      case RunTypeKind.infer:
      case RunTypeKind.callSignature:
      case RunTypeKind.ref:
        return undefined;
      default: {
        kind satisfies never;
        return undefined;
      }
    }
  }

  private limits<L>(limit: (drawn: number) => L): {min?: L; max?: L} {
    const [low, high] = [this.random.int(-50, 50), this.random.int(-50, 50)].sort((one, other) => one - other);
    return this.named([
      ['min', () => limit(low)],
      ['max', () => limit(high)],
    ]) as {min?: L; max?: L};
  }

  private fields(node: RunType, depth: number): unknown {
    const members = (node.children ?? []).filter(
      (member) =>
        (member.kind === RunTypeKind.property || member.kind === RunTypeKind.propertySignature) &&
        !member.isStatic &&
        // `MockValues<T>` has no symbol keys.
        !String(member.name).startsWith('\xFE@')
    );
    return this.named(
      members.map((member) => [String(member.name), () => this.part(member.child as RunType, depth, Boolean(member.optional))])
    );
  }
}
