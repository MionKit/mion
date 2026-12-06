// RunTypeIdEntry spells its members out (src/markers.ts says why): this pins them to the entries the build injects,
// so a member added to RunTypeEntry or RunTypeFacadeEntry, or a changed member type, fails typecheck:test.
import {describe, expectTypeOf, it} from 'vitest';
import type {RunTypeIdEntry} from '../../src/markers.ts';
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
