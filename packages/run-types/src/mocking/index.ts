// `@mionjs/run-types/mocking` entry, off the main one: a client that only validates never carries it.

export {createMockDataFn} from './createMockData.ts';
export type {
  MockAnswer,
  MockCall,
  MockFieldContext,
  MockOptions,
  MockTypeFn,
  MockValues,
  RunTypeMockOptions,
} from './mockTypes.ts';
/** Internal: a generated mock names them. **/
export type {GeneratorShapes, StringRules} from './generators/mockGenerators-pure-fns.ts';
/** Internal: a generated mock fills a readonly index signature through it. **/
export type {Mutable as MockMutable} from '../runtypes/types.ts';
// A custom fn registered here receives this random source, so it stays reproducible under a seed.
export {MockRandom} from './mockRandom.ts';
export {registerMockingFunction, type MockFormatFn} from './mockRegistry.ts';
// Realistic string values by name: a string format's `generator` param picks a built-in or a registered one.
export {registerMockGenerator, type GeneratorContext, type GeneratorFn} from './generators/index.ts';
