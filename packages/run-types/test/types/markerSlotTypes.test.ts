// RunTypeIdEntry spells its members out (src/markers.ts says why): this pins them to the entries the build injects,
// so a member added to RunTypeEntry or RunTypeFacadeEntry, or a changed member type, fails typecheck:test.
import {describe, expectTypeOf, it} from 'vitest';
import {createValidateFn, type InjectTypeFnArgs} from '@mionjs/run-types';
import {getRTFunction} from '@mionjs/run-types/runtime';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {RunTypeIdEntry, TypeFnSlotEntry} from '../../src/markers.ts';
import type {MissingEntry, RunTypeEntry, RunTypeFacadeEntry} from '../../src/runtypes/entryTuple.ts';

type Injected = RunTypeEntry | RunTypeFacadeEntry | MissingEntry;

describe('marker slot types', () => {
  it('RunTypeIdEntry has exactly the members of the entries an InjectRunTypeId slot holds', () => {
    expectTypeOf<keyof RunTypeIdEntry>().toEqualTypeOf<keyof RunTypeEntry | keyof RunTypeFacadeEntry | keyof MissingEntry>();
  });

  it('every injected entry fits RunTypeIdEntry, member types included', () => {
    expectTypeOf<RunTypeEntry>().toExtend<RunTypeIdEntry>();
    expectTypeOf<RunTypeFacadeEntry>().toExtend<RunTypeIdEntry>();
    expectTypeOf<MissingEntry>().toExtend<RunTypeIdEntry>();
    expectTypeOf<Injected['entryKind']>().toEqualTypeOf<RunTypeIdEntry['entryKind']>();
  });
});

type Slot<F> = Omit<NonNullable<F>, '__rtInjectTypeFnArgsBrand' | '__rtInjectTypeFnArgsFns'>;

describe("the slot of a marker that names 'mock'", () => {
  it('alone holds the entry an InjectRunTypeId slot holds', () => {
    expectTypeOf<Slot<InjectTypeFnArgs<string, 'mock'>>>().toEqualTypeOf<Omit<RunTypeIdEntry, never>>();
    expectTypeOf<Slot<InjectTypeFnArgs<string, 'validate'>>>().toEqualTypeOf<Omit<TypeFnSlotEntry, never>>();
  });

  it('beside other names has one place per name, each with its own type', () => {
    type Fns = InjectTypeFnArgs<string, 'validate', 'mock'>;
    expectTypeOf<Fns[0]>().toEqualTypeOf<TypeFnSlotEntry>();
    expectTypeOf<Fns[1]>().toEqualTypeOf<RunTypeIdEntry>();
    expectTypeOf<Fns['length']>().toEqualTypeOf<2>();
    expectTypeOf<InjectTypeFnArgs<string, 'mock', 'validate', 'jsonEncoder'>['length']>().toEqualTypeOf<3>();
    expectTypeOf<InjectTypeFnArgs<string, 'validate', 'jsonEncoder'>['length']>().toEqualTypeOf<number>();
  });

  it('refuses a handle in the wrong place', () => {
    const wrong = (fns: InjectTypeFnArgs<string, 'validate', 'mock'>, one: InjectTypeFnArgs<string, 'validate'>) => {
      // @ts-expect-error a validate handle holds no type graph
      createMockDataFn<string>(undefined, undefined, fns[0]);
      // @ts-expect-error a validate handle holds no type graph
      createMockDataFn<string>(undefined, undefined, one);
      // @ts-expect-error a mock handle holds no validate function
      createValidateFn<string>(undefined, undefined, fns[1]);
      // @ts-expect-error a mock is reached through createMockDataFn only
      getRTFunction<'mock'>(fns[1]);
    };
    expectTypeOf(wrong).toBeFunction();
  });
});
