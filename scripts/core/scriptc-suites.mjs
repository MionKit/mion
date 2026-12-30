// Builds run-types suites as scriptc native binaries and checks they pass the same tests as node, by test name.
// Copies live in test/scriptc-suites/ (gitignored, removed unless --keep); `no-run` cases build but report skipped.
import {execFileSync, spawnSync} from 'node:child_process';
import {existsSync, mkdirSync, readdirSync, readFileSync, rmSync, symlinkSync, writeFileSync} from 'node:fs';
import {createRequire} from 'node:module';
import {availableParallelism} from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {
  compareSuite,
  findCoverageProblems,
  formatRunSummary,
  parseNativeResults,
  parseVitestResults,
  summarize,
  summarizeRun,
} from '../lib/scriptc-compare.mjs';
import {ensureScriptc, execAsync, runPool, SCRIPTC_BIN as SCRIPTC, strictPinProblem} from '../lib/scriptc.mjs';

const REPO_ROOT = path.resolve(fileURLToPath(new URL('.', import.meta.url)), '../..');
const PACKAGE_ROOT = path.join(REPO_ROOT, 'packages/run-types');
const TEST_ROOT = path.join(PACKAGE_ROOT, 'test');
const COPY_ROOT = path.join(TEST_ROOT, 'scriptc-suites');
const OUT_DIR = path.join(COPY_ROOT, '.out');
const BIN_DIR = path.join(COPY_ROOT, '.bin');
const BINARY = path.join(REPO_ROOT, 'mion-bin/mion');
const TSCONFIG = path.join(PACKAGE_ROOT, 'tsconfig.scriptc.json');
const VITEST_CONFIG = path.join(PACKAGE_ROOT, 'vitest.ts-emit.config.ts');
const VITEST_FIXED_TUPLES_CONFIG = path.join(PACKAGE_ROOT, 'vitest.fixedTuples.config.ts');
const RUNNER = path.join(TEST_ROOT, 'util/nativeRunner.ts');
const ts = createRequire(import.meta.url)('typescript');

// Pinned flag counts per suite: a new, stale, or wrong-kind flag fails the run.
const SUITES = [
  {name: 'validation/Atomic', noCompile: 0, noRun: 91},
  {name: 'validation/Array', noCompile: 0, noRun: 74},
  {name: 'validation/Object', noCompile: 0, noRun: 168},
  {name: 'validation/Tuple', noCompile: 0, noRun: 54},
  {name: 'validation/Circular', noCompile: 0, noRun: 32},
  {name: 'validation/Union', noCompile: 0, noRun: 84},
  {name: 'validation/Utility', noCompile: 0, noRun: 80},
  {name: 'validation/TypeMappings', noCompile: 0, noRun: 12},
  {name: 'validation/TemplateLiteral', noCompile: 0, noRun: 40},
  {name: 'validation/Native', noCompile: 0, noRun: 30},
  {name: 'validation/Realworld', noCompile: 0, noRun: 24},
  {name: 'validation/DateTime', noCompile: 96, noRun: 36},
  {name: 'strict-validation/Strict', noCompile: 0, noRun: 0},
  {name: 'validation/CircularGuard', noCompile: 4, noRun: 0},
  {name: 'validation/CircularGuardModes', noCompile: 0, noRun: 0},
  {name: 'parse/Array', noCompile: 0, noRun: 0},
  {name: 'parse/Atomic', noCompile: 0, noRun: 0},
  {name: 'parse/CircularGuard', noCompile: 0, noRun: 3},
  {name: 'parse/DateTime', noCompile: 9, noRun: 1},
  {name: 'parse/Iterables', noCompile: 0, noRun: 0},
  {name: 'parse/JsonParse', noCompile: 0, noRun: 0},
  {name: 'parse/Object', noCompile: 0, noRun: 3},
  {name: 'parse/Plumbing', noCompile: 0, noRun: 0},
  {name: 'parse/Records', noCompile: 0, noRun: 6},
  {name: 'parse/Recursive', noCompile: 0, noRun: 0},
  {name: 'parse/Strategies', noCompile: 0, noRun: 5},
  {name: 'parse/TemplateLiteral', noCompile: 0, noRun: 0},
  {name: 'parse/Tuple', noCompile: 0, noRun: 2},
  {name: 'parse/Union', noCompile: 0, noRun: 3},
  {name: 'parse/WrongShape', noCompile: 0, noRun: 0},
  {name: 'serialization/Atomic', noCompile: 6, noRun: 6},
  {name: 'serialization/Arrays', noCompile: 0, noRun: 0},
  {name: 'serialization/Objects', noCompile: 0, noRun: 10},
  {name: 'serialization/Records', noCompile: 0, noRun: 42},
  {name: 'serialization/Tuples', noCompile: 12, noRun: 0},
  {name: 'serialization/CircularRefs', noCompile: 12, noRun: 0},
  {name: 'serialization/Unions', noCompile: 0, noRun: 0},
  {name: 'serialization/DateTime', noCompile: 48, noRun: 0},
  {name: 'serialization/Iterables', noCompile: 6, noRun: 6},
  {name: 'serialization/UtilityTypes', noCompile: 0, noRun: 6},
  {name: 'serialization/TemplateLiterals', noCompile: 12, noRun: 0},
  {name: 'serialization/Functions', noCompile: 18, noRun: 0},
  {name: 'serialization/ExtraParams', noCompile: 0, noRun: 0},
  {name: 'serialization/Others', noCompile: 0, noRun: 5},
  {name: 'serialization/LargeObjects', noCompile: 0, noRun: 0},
  {name: 'serialization/Realworld', noCompile: 0, noRun: 0},
  {name: 'serialization/CircularGuard', noCompile: 1, noRun: 0},
  {name: 'serialization/OptionalUnionEncoding', noCompile: 0, noRun: 0},
  {name: 'serialization/RecordUnionEncoding', noCompile: 0, noRun: 3},
  {name: 'format-validation/NumberFormat', noCompile: 0, noRun: 48},
  {name: 'format-validation/BigintFormat', noCompile: 0, noRun: 32},
  {name: 'format-validation/StringFormat', noCompile: 0, noRun: 276},
  {name: 'format-validation/DateTime', noCompile: 312, noRun: 128},
  {name: 'format-validation/StructuralFormat', noCompile: 0, noRun: 76},
  {name: 'format-validation/Currency', noCompile: 0, noRun: 12},
  {name: 'format-validation/Realworld', noCompile: 0, noRun: 8},
  {name: 'format-validation/CircularGuard', noCompile: 0, noRun: 0},
  {name: 'format-validation/CollectionBuilders', noCompile: 0, noRun: 0},
  {name: 'format-transform/NumberFormat', noCompile: 0, noRun: 0},
  {name: 'format-transform/BigintFormat', noCompile: 0, noRun: 0},
  {name: 'format-transform/StringFormat', noCompile: 0, noRun: 0},
  {name: 'format-transform/Containers', noCompile: 0, noRun: 0},
  {name: 'format-serialization/NumberFormat', noCompile: 0, noRun: 0},
  {name: 'format-serialization/BigintFormat', noCompile: 0, noRun: 0},
  {name: 'format-serialization/StringFormat', noCompile: 0, noRun: 0},
  {name: 'format-serialization/DateTime', noCompile: 36, noRun: 0},
  {name: 'format-serialization/Currency', noCompile: 0, noRun: 0},
  {name: 'format-serialization/Realworld', noCompile: 0, noRun: 0},
  {name: 'format-serialization/CircularGuard', noCompile: 0, noRun: 0},
  {name: 'cloning/Atomic', noCompile: 0, noRun: 0},
  {name: 'cloning/Arrays', noCompile: 0, noRun: 0},
  {name: 'cloning/Objects', noCompile: 0, noRun: 4},
  {name: 'cloning/Records', noCompile: 0, noRun: 0},
  {name: 'cloning/Tuples', noCompile: 2, noRun: 0},
  {name: 'cloning/CircularRefs', noCompile: 0, noRun: 0},
  {name: 'cloning/Unions', noCompile: 0, noRun: 0},
  {name: 'cloning/DateTime', noCompile: 10, noRun: 0},
  {name: 'cloning/Iterables', noCompile: 1, noRun: 0},
  {name: 'cloning/UtilityTypes', noCompile: 0, noRun: 0},
  {name: 'cloning/TemplateLiterals', noCompile: 0, noRun: 0},
  {name: 'cloning/Functions', noCompile: 0, noRun: 0},
  {name: 'cloning/ExtraParams', noCompile: 0, noRun: 0},
  {name: 'cloning/Others', noCompile: 0, noRun: 0},
  {name: 'cloning/LargeObjects', noCompile: 0, noRun: 1},
  {name: 'cloning/Realworld', noCompile: 0, noRun: 0},
  {name: 'overrides/overrides', noCompile: 0, noRun: 2},
  {
    name: 'id-integrity/dataonly',
    noCompile: 34,
    noRun: 0,
    idIntegrity: {
      describe: 'id-integrity / DataOnly — createValidateFn<DataOnly<T>>() validates the same samples as createValidateFn<T>()',
      assertFn: 'assertDataOnlyEquivalence',
      groups: 'validation',
    },
  },
  {name: 'id-integrity/distinctness', noCompile: 0, noRun: 0},
  {
    name: 'id-integrity/serializers',
    noCompile: 25,
    noRun: 9,
    idIntegrity: {
      describe: 'id-integrity / serializers — value-first schema encoder output equals type-first',
      assertFn: 'assertSerializerIdIntegrity',
      groups: 'serialization',
    },
  },
  {
    name: 'id-integrity/validators',
    noCompile: 34,
    noRun: 0,
    idIntegrity: {
      describe: 'id-integrity / validators — value-first schema ↔ type-first resolve one cached factory',
      assertFn: 'assertValidatorIdIntegrity',
      groups: 'validation',
    },
  },
  {name: 'value-first-define/valueFirst', noCompile: 5, noRun: 38},
  {name: 'mocking/breakMock', noCompile: 0, noRun: 0},
  {name: 'mocking/containsClassItems', noCompile: 2, noRun: 0},
  {name: 'mocking/isMultipleOf', noCompile: 0, noRun: 0},
  {name: 'mocking/mockCreditCard', noCompile: 0, noRun: 1},
  {name: 'mocking/mockGeneratorNames', noCompile: 1, noRun: 0},
  {name: 'features/mockInvalidNative', noCompile: 0, noRun: 0},
  {name: 'mocking/mockValues', noCompile: 0, noRun: 2},
  {name: 'mocking/mockValuesRecord', noCompile: 0, noRun: 0},
  {name: 'mocking/mockNoValue', noCompile: 1, noRun: 2},
  {name: 'mocking/mockNumberBounds', noCompile: 0, noRun: 0},
  {name: 'mocking/mockObjectKeys', noCompile: 1, noRun: 5},
  {name: 'mocking/mockOptionsCheck', noCompile: 1, noRun: 4},
  {name: 'mocking/mockRecursion', noCompile: 0, noRun: 1},
  {name: 'mocking/mockRegisteredFn', noCompile: 0, noRun: 0},
  {name: 'mocking/mockSeed', noCompile: 1, noRun: 0},
  {name: 'mocking/mockTuples', noCompile: 0, noRun: 0},
  {name: 'mocking/mockUnionFallback', noCompile: 0, noRun: 0},
  {name: 'mocking/perElementOptions', noCompile: 0, noRun: 0},
  {name: 'mocking/respectCollectionKeywords', noCompile: 0, noRun: 0},
  {name: 'mocking/symbolIndexKeys', noCompile: 0, noRun: 1},
  {name: 'features/mockFormatPins', noCompile: 0, noRun: 0},
  {name: 'features/mockGeneratorPins', noCompile: 0, noRun: 0},
  {name: 'features/mockRedrawPins', noCompile: 0, noRun: 0},
  {name: 'features/mockMarkerHelpers', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/ArrayNative', noCompile: 0, noRun: 1},
  {name: 'generated-mocks/AtomicNative', noCompile: 0, noRun: 1},
  {name: 'generated-mocks/ClassNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/ContainsNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/FormatNative', noCompile: 0, noRun: 1},
  {name: 'generated-mocks/FormatDateNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/GeneratorNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/KeyRulesNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/ObjectNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/PromiseNative', noCompile: 0, noRun: 4},
  {name: 'generated-mocks/RecordNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/RecursiveNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/RecursiveRequiredNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/RulesPins', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/StructuralNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/StructuralPins', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/TransformNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/TupleNative', noCompile: 0, noRun: 0},
  {name: 'generated-mocks/UnionNative', noCompile: 0, noRun: 0},
  {name: 'features/boundAliases', noCompile: 0, noRun: 0},
  {name: 'features/brand', noCompile: 0, noRun: 0},
  {name: 'features/builderStandIn', noCompile: 0, noRun: 0},
  {name: 'features/builtinPatternSamples', noCompile: 0, noRun: 0},
  {name: 'features/callableBuilder', noCompile: 0, noRun: 0},
  {name: 'features/checkUnknowns', noCompile: 81, noRun: 0, noCompileReason: 'Object.defineProperty/Object.create in samples (scriptc 0.5.1 SC2020)'},
  {name: 'features/circular', noCompile: 1, noRun: 1},
  {name: 'features/classAccessors', noCompile: 100, noRun: 0, noCompileReason: 'auto-accessor fields and class layout conversion (scriptc 0.5.1 SC1090/SC2002)'},
  {name: 'features/classSerializer', noCompile: 18, noRun: 0, noCompileReason: 'class-to-record layout conversion (scriptc 0.5.1 SC2002)'},
  {name: 'features/classSerializerGenerics', noCompile: 7, noRun: 0, noCompileReason: 'class constructor/layout conversion (scriptc 0.5.1 SC1090/SC2002)'},
  {name: 'features/classSerializerNoGraph', noCompile: 4, noRun: 0, noCompileReason: 'class-to-record layout conversion (scriptc 0.5.1 SC2002)'},
  {name: 'features/classSerializerPrintedClass', noCompile: 4, noRun: 0, noCompileReason: 'cross-class nominal assertion (scriptc 0.5.1 SC1090)'},
  {name: 'features/classSerializerSubclass', noCompile: 6, noRun: 0, noCompileReason: 'class union layout conversion (scriptc 0.5.1 SC2003)'},
  {name: 'features/classSerializerUnion', noCompile: 14, noRun: 0, noCompileReason: 'class union layout conversion (scriptc 0.5.1 SC2003)'},
  {name: 'features/cloneDecodeInsideMapSet', noCompile: 0, noRun: 1},
  {name: 'features/cloneRestoreShapes', noCompile: 0, noRun: 4},
  {name: 'features/compactWireForm', noCompile: 0, noRun: 1, solo: true}, // record-union-literal-as-unknown
  {name: 'features/compiledFnDataWire', noCompile: 0, noRun: 1},
  {name: 'features/composeBuilders', noCompile: 0, noRun: 25},
  {name: 'features/comptimeargs-spread', noCompile: 0, noRun: 1},
  {name: 'features/contentFormats', noCompile: 0, noRun: 0},
  {name: 'features/createStandardSchema', noCompile: 0, noRun: 0},
  {name: 'features/createValidate', noCompile: 0, noRun: 1},
  {name: 'features/dataOnlyOptionalMember', noCompile: 0, noRun: 0},
  {name: 'features/dataonly-union-drop', noCompile: 0, noRun: 0},
  {name: 'features/datetime-splitchar-lane-disagreement', noCompile: 0, noRun: 0},
  {name: 'features/dateLimits', noCompile: 0, noRun: 0},
  {name: 'features/dateTimeBoundLayouts', noCompile: 0, noRun: 0},
  {name: 'features/decoderSafeMode', noCompile: 0, noRun: 0},
  {name: 'features/deepErrorLists', noCompile: 0, noRun: 0},
  {name: 'features/domainAllowedValues', noCompile: 0, noRun: 0},
  {name: 'features/emailLaneAgreement', noCompile: 0, noRun: 0},
  {name: 'features/encoderModes', noCompile: 0, noRun: 2},
  {name: 'features/encoderWireAgreement', noCompile: 5, noRun: 0},
  {name: 'features/entryTupleModules', noCompile: 0, noRun: 0},
  {name: 'features/entryTupleReregister', noCompile: 0, noRun: 1},
  {name: 'features/entryTupleRunType', noCompile: 0, noRun: 1},
  {name: 'features/enumBuilder', noCompile: 0, noRun: 1},
  {name: 'features/enumValues', noCompile: 0, noRun: 0},
  {name: 'features/errorSubclassWire', noCompile: 6, noRun: 0, noCompileReason: 'class extends Error (scriptc 0.5.1 SC1090)'},
  {name: 'features/external-module', noCompile: 0, noRun: 2},
  {name: 'features/familyMetaCoverage', noCompile: 0, noRun: 0},
  {name: 'features/formatErrorType', noCompile: 1, noRun: 0},
  {name: 'features/formatLengthOverrides', noCompile: 0, noRun: 0},
  {name: 'features/formatLimits', noCompile: 0, noRun: 0},
  {name: 'features/formatTransformCallable', noCompile: 2, noRun: 0, noCompileReason: 'callable-to-record layout conversion (scriptc 0.5.1 SC2002)'},
  {name: 'features/generatedPatternSamples', noCompile: 0, noRun: 0},
  {name: 'features/getFnHash', noCompile: 0, noRun: 0},
  {name: 'features/getRTFunctionRecovery', noCompile: 0, noRun: 1, solo: true},
  {name: 'features/getRunType', noCompile: 0, noRun: 5},
  {name: 'features/indexSigNamedSibling', noCompile: 0, noRun: 1},
  {name: 'features/indexSigUnionDispatch', noCompile: 0, noRun: 1},
  {name: 'features/injectTypeFnArgs-arity', noCompile: 0, noRun: 0},
  {name: 'features/inlineFactoryCalls', noCompile: 0, noRun: 0},
  {name: 'features/issueMapping', noCompile: 0, noRun: 0},
  {name: 'features/jsOnlyPatterns', noCompile: 0, noRun: 0},
  {name: 'features/jsonDecodeArrayGuard', noCompile: 0, noRun: 1},
  {name: 'features/jsonDecodeBadContent', noCompile: 23, noRun: 0, noCompileReason: 'Temporal in payload type (scriptc 0.5.1 SC2020)'},
  {name: 'features/jsonDecodeWireForm', noCompile: 21, noRun: 0, noCompileReason: 'Temporal and builtin instanceof (scriptc 0.5.1 SC1090/SC2020)'},
  {name: 'features/jsonMaxBytesOnRow', noCompile: 0, noRun: 1},
  {name: 'features/jsonRestoreNoMutation', noCompile: 0, noRun: 0},
  {name: 'features/jsonSchemaClosedness', noCompile: 1, noRun: 0},
  {name: 'features/jsonSchemaDialectSpec', noCompile: 0, noRun: 0, solo: true},
  {name: 'features/jsonSchemaDocSuite', noCompile: 311, noRun: 0, noCompileReason: 'Object.values over the case groups is unknown[] (scriptc 0.5.1 SC2009), RangeError as a value (SC1090)'},
  {name: 'features/jsonSchemaOutput.proto', noCompile: 0, noRun: 0},
  {name: 'features/jsonSchemaUnionWire', noCompile: 0, noRun: 0},
  {name: 'features/jsonShapeWire', noCompile: 0, noRun: 0},
  {name: 'features/jsonValueFactories', noCompile: 0, noRun: 1, solo: true},
  {name: 'features/kindConstants', noCompile: 0, noRun: 1},
  {name: 'features/knowsType', noCompile: 0, noRun: 0, solo: true},
  {name: 'features/labeledSlots', noCompile: 0, noRun: 0, solo: true},
  {name: 'features/linkedUnions', noCompile: 0, noRun: 0},
  {name: 'features/marker-call-position', noCompile: 0, noRun: 0},
  {name: 'features/mixedRecord', noCompile: 0, noRun: 0, solo: true},
  {name: 'features/mockDraws', noCompile: 0, noRun: 0},
  {name: 'features/mockContexts', noCompile: 0, noRun: 3},
  {name: 'features/mockCustomGenerators', noCompile: 1, noRun: 1, solo: true},
  {name: 'features/mockFormatTransform', noCompile: 0, noRun: 0},
  {name: 'features/mockFormatTransformDemand', noCompile: 0, noRun: 0},
  {name: 'features/mockFormatTransformTwoFiles', noCompile: 0, noRun: 0},
  {name: 'features/mockGenerators', noCompile: 0, noRun: 0},
  {name: 'features/mockImpossible', noCompile: 0, noRun: 1},
  {name: 'features/mockIndexKeys', noCompile: 0, noRun: 0, solo: true}, // record-union-literal-as-unknown
  {name: 'features/mockKeyRules', noCompile: 0, noRun: 0},
  {name: 'features/objectRuleValues', noCompile: 0, noRun: 0},
  {name: 'features/mockNestedCollections', noCompile: 0, noRun: 3},
  {name: 'features/mockNestedTransform', noCompile: 0, noRun: 0},
  {name: 'features/mockSoundness', noCompile: 0, noRun: 0},
  {name: 'features/mockRuleOverrides', noCompile: 0, noRun: 0},
  {name: 'features/mockTransformOverride', noCompile: 0, noRun: 0},
  {name: 'features/modelTypes', noCompile: 0, noRun: 1},
  {name: 'features/narrowedValueFirst', noCompile: 0, noRun: 0},
  {name: 'features/nativeDateFormat', noCompile: 0, noRun: 0},
  {name: 'features/nestedMarkerCalls', noCompile: 0, noRun: 1},
  {name: 'features/nonEnumerableGuard', noCompile: 8, noRun: 0, noCompileReason: 'class extends Error (scriptc 0.5.1 SC1090)'},
  {name: 'features/nonDataRuleValues', noCompile: 0, noRun: 0},
  {name: 'features/numberMultipleOf', noCompile: 0, noRun: 0},
  {name: 'features/overlappingIndexSignatures', noCompile: 0, noRun: 2},
  {name: 'features/patternFlags', noCompile: 0, noRun: 0},
  {name: 'features/patternPropsCodecs', noCompile: 0, noRun: 0},
  {name: 'features/platformTypesNotData', noCompile: 0, noRun: 1},
  {name: 'features/privateClassFields', noCompile: 9, noRun: 0, noCompileReason: 'typed class field assignment and layout conversion (scriptc 0.5.1)'},
  {name: 'features/prototypeKeys', noCompile: 1, noRun: 10, solo: true},
  {name: 'features/pureFn', noCompile: 0, noRun: 0},
  {name: 'features/quotedKeyLoopName', noCompile: 0, noRun: 0},
  {name: 'features/recordUnionUnknownKeys', noCompile: 0, noRun: 4, solo: true},
  {name: 'features/regexpNotData', noCompile: 0, noRun: 2},
  {name: 'features/removeUnknownKeysMembers', noCompile: 24, noRun: 0, noCompileReason: 'class symbol index signature and Set<RegExp> (scriptc 0.5.1 SC1090/SC2009)'},
  {name: 'features/repeatedIndexSignature', noCompile: 0, noRun: 0},
  {name: 'features/repeatedTypes', noCompile: 0, noRun: 0},
  {name: 'features/restoreInheritedNames', noCompile: 0, noRun: 0},
  {name: 'features/rtUtils', noCompile: 1, noRun: 5, solo: true},
  {name: 'features/runtypes', noCompile: 0, noRun: 1},
  {name: 'features/infiniteLiteral', noCompile: 0, noRun: 0},
  {name: 'features/sameTextLiterals', noCompile: 0, noRun: 0},
  {name: 'features/scriptcStrictClassRebuild', noCompile: 0, noRun: 0},
  {name: 'features/scriptcStrictMockClass', noCompile: 0, noRun: 0},
  {name: 'features/scriptcStrictMockRules', noCompile: 0, noRun: 0},
  {name: 'features/bundleRelations', noCompile: 0, noRun: 0},
  {name: 'features/scriptcStrictClassSerializer', noCompile: 0, noRun: 1},
  {name: 'features/scriptcStrictFastPath', noCompile: 0, noRun: 0},
  {name: 'features/scriptcTargetWire', noCompile: 0, noRun: 0},
  {name: 'features/serializationNoop', noCompile: 0, noRun: 0},
  {name: 'features/standardSchemaSuite', noCompile: 311, noRun: 0, noCompileReason: 'Object.values over the case groups is unknown[] (scriptc 0.5.1 SC2009)'},
  {name: 'features/symbol-keyed-member-drop', noCompile: 0, noRun: 0},
  {name: 'features/symbolLiteralWire', noCompile: 0, noRun: 0},
  {name: 'features/templateKeyedRecordWire', noCompile: 0, noRun: 0},
  {name: 'features/templateLiteralFormat', noCompile: 0, noRun: 0},
  {name: 'features/temporal', noCompile: 16, noRun: 0, noCompileReason: 'Temporal (scriptc 0.5.1 SC2020)'},
  {name: 'features/temporalBuilderParams', noCompile: 2, noRun: 0, noCompileReason: 'Temporal (scriptc 0.5.1 SC2020)'},
  {name: 'features/temporalFormat', noCompile: 24, noRun: 0, noCompileReason: 'Temporal (scriptc 0.5.1 SC2020)'},
  {name: 'features/transformIsolation', noCompile: 0, noRun: 0},
  {name: 'features/uniqueItemsDeepCollections', noCompile: 2, noRun: 0, noCompileReason: 'typed Set/Map into the shared Set<unknown> helper (scriptc 0.5.1 SC1090, typed-set-as-unknown); --target scriptc types it per item'},
  {name: 'features/uniqueItemsDeepValues', noCompile: 0, noRun: 0},
  {name: 'features/uniqueItemsKinds', noCompile: 0, noRun: 0},
  {name: 'features/uniqueItemsFallback', noCompile: 3, noRun: 0, noCompileReason: 'typed Set/Map into the shared Set<unknown> helper (scriptc 0.5.1 SC1090, typed-set-as-unknown); --target scriptc hands it a copy'},
  {name: 'features/transformSpellings', noCompile: 2, noRun: 0},
  {name: 'features/tupleLabels', noCompile: 0, noRun: 0},
  {name: 'features/tupleRestNotLastShortWire', noCompile: 0, noRun: 0},
  {name: 'features/tupleStructuralId', noCompile: 0, noRun: 0},
  {name: 'features/tupleWireModes', noCompile: 0, noRun: 1},
  {name: 'features/typeFormats', noCompile: 0, noRun: 1},
  {name: 'features/typedInput', noCompile: 0, noRun: 0},
  {name: 'features/unionDecodeAgree', noCompile: 24, noRun: 0, noCompileReason: 'narrowed type assertion at runtime (scriptc 0.5.1)'},
  {name: 'features/unionEncodeMemberPick', noCompile: 0, noRun: 0},
  {name: 'features/unionEnvelopeIndex', noCompile: 0, noRun: 0},
  {name: 'features/unionNeedsDiscriminator', noCompile: 0, noRun: 0},
  {name: 'features/unionParseKeepsKeys', noCompile: 0, noRun: 1},
  {name: 'features/unionRestoreDroppedKey', noCompile: 0, noRun: 1},
  {name: 'features/unionUnknownKeys', noCompile: 0, noRun: 0},
  {name: 'features/unknownAbsorption', noCompile: 0, noRun: 0},
  {name: 'features/unknownKeyFamiliesAgree', noCompile: 16, noRun: 0, noCompileReason: 'heterogeneous Object.entries and collection key cast (scriptc 0.5.1 SC1090/SC2020)'},
  {name: 'features/unknownKeys', noCompile: 3, noRun: 0, solo: true},
  {name: 'features/unsafePatternOptOut', noCompile: 0, noRun: 0},
  {name: 'features/unusedBuilderElision', noCompile: 0, noRun: 0, solo: true},
  {name: 'features/urlObject', noCompile: 19, noRun: 0, noCompileReason: 'URL/Temporal (scriptc 0.5.1 SC2020)'},
  {name: 'features/validateOptionsDispatch', noCompile: 0, noRun: 2},
  {name: 'features/validationErrorPaths', noCompile: 0, noRun: 0},
  {name: 'features/valueFirstRuntime', noCompile: 0, noRun: 6},
  {name: 'features/verr-record-array-disagreement', noCompile: 0, noRun: 0},
  {name: 'features/writtenAnyUnknown', noCompile: 0, noRun: 0},
];

const FIXED_TUPLES_SUITES = [
  {name: 'features/tupleFixedLengthWire', noCompile: 0, noRun: 4},
  {name: 'features/jsonShapeWire', noCompile: 0, noRun: 0},
  {name: 'features/tupleWireModes', noCompile: 0, noRun: 1},
  {name: 'features/jsonSchemaDialectSpec', noCompile: 0, noRun: 0},
  {name: 'features/jsonDecodeArrayGuard', noCompile: 0, noRun: 1},
  {name: 'serialization/OptionalUnionEncoding', noCompile: 0, noRun: 0},
  {name: 'parse/Tuple', noCompile: 0, noRun: 2},
];

// Suites compiled with `mion compile --target scriptc` and `scriptc build --strict --tier static-only`.
// strictDiagnostics pins scriptc's generated-code findings per code; typing the generator lowers it to `{}`.
// While any finding remains the strict build fails, so a plain `scriptc build` of the same output runs instead.
// plainBuild: true skips the strict build and its pin.
const STRICT_SCRIPTC_SUITES = [
  // Its SC6107s are the shared checkUnknowns key scan (for-in over `object`) and the native runner.
  {name: 'features/scriptcStrictFastPath', noCompile: 0, noRun: 0, strictDiagnostics: {SC6107: 7}},
  {name: 'features/inlineFactoryCalls', noCompile: 0, noRun: 0, strictDiagnostics: {SC6001: 4, SC6101: 2, SC6107: 150}},
  // Its class instances reach untyped code (reflection forms, the runner), so scriptc adds per-class dynamic functions.
  {name: 'features/scriptcStrictClassSerializer', noCompile: 0, noRun: 0, strictDiagnostics: {SC6107: 6}},
  // Its SC6107s: the native runner plus each class's handler, whose instance the decode entry returns through untyped code.
  {name: 'features/scriptcStrictClassRebuild', noCompile: 0, noRun: 0, strictDiagnostics: {SC6107: 8}},
  // The mock runtime is untyped, as in inlineFactoryCalls, and each class adds its own.
  {name: 'features/scriptcStrictMockClass', noCompile: 0, noRun: 0, strictDiagnostics: {SC6001: 2, SC6101: 2, SC6107: 151}},
  // Holds types a program cannot: only their texts count, so there is no pin.
  {name: 'features/scriptcMockGaps', noCompile: 0, noRun: 0, plainBuild: true},
  {name: 'features/scriptcStrictMockInvalid', noCompile: 0, noRun: 0, strictDiagnostics: {SC6001: 2, SC6101: 2, SC6107: 144}},
  // 147 SC6107s come without any rule. The rest is untyped values: 1 for the Set, whose literal validator takes `any`;
  // 3 for the Map, whose pair goes to a validator; 2 for the object, merged from two records.
  {name: 'features/scriptcStrictMockRules', noCompile: 0, noRun: 0, strictDiagnostics: {SC6001: 2, SC6101: 2, SC6107: 152}},
  {name: 'features/bundleRelations', noCompile: 0, noRun: 0, strictDiagnostics: {SC6001: 6, SC6107: 6}},
  // Their SC6107s are the native runner and the shared runtime's error class; every validator is typed.
  {name: 'features/uniqueItemsDeepCollections', noCompile: 0, noRun: 0, strictDiagnostics: {SC6107: 5}},
  {name: 'features/uniqueItemsDeepValues', noCompile: 0, noRun: 0, strictDiagnostics: {SC6107: 5}},
  // Index signature items keep the shared uniqueItems helpers, on the dynamic tier by design.
  {name: 'features/uniqueItemsFallback', noCompile: 0, noRun: 0, strictDiagnostics: {SC6107: 12}},
  // Its pin is only the test's own template-keyed records, which scriptc refuses; every generated fn is typed.
  {name: 'features/templateKeyedRecordWire', noCompile: 0, noRun: 0, strictDiagnostics: {SC2004: 9, SC2006: 2, SC2009: 9}}, // template-keyed-record
  // Pin: 6 in the native runner, 2 per decoded row (typed restore of untyped JSON), the `object` row's own values.
  // Plus untyped emitter code: index signature by a Date prop; recursive array, index signature, union holding undefined.
  // 66 on main: the index signature by a Date prop row wrote its number | Date values as index pairs, 2 more.
  {name: 'features/wireTypesEveryNode', noCompile: 0, noRun: 0, strictDiagnostics: {SC6101: 5, SC6107: 64}},
  // Its pin is the compact wire of a tree, a tuple holding itself through an array, which scriptc refuses.
  {name: 'features/wireTypesTree', noCompile: 0, noRun: 0, strictDiagnostics: {SC2009: 4, SC2004: 2}}, // recursive-tuple-through-array
  // Its pin is the native runner's expects and the class registry's error path; each class adds a branch to untyped
  // code, so class rows stay out of wireTypesEveryNode. +2 per object-wire class row: the generated restore entry's
  // (v: unknown) cast into an object wire (dyn.adoptable); typing the entry input removes it (verified) but moves the
  // shape error out of the entry.
  // Raised from 9 with the owner's approval: its new union rows already fail the same way on main (per-row counts
  // in the PR that added them). The generated-code typing work brings it back down.
  {name: 'features/wireTypesClasses', noCompile: 0, noRun: 0, strictDiagnostics: {SC6101: 4, SC6107: 41}},
  // Its pin, by cause, measured row by row: 8 for the native runner and the round trip over unknown values, as in
  // every wire suite; +2 per row holding a colliding union (Date | string, bigint | string), the generated restore
  // entry's (v: unknown) cast into the union wire (dyn.adoptable), 11 rows; 34 for the untyped code the emitters
  // still write for an object union (tagged 6, untagged 6, sub-wrapped 8, next to null 4, a colliding union inside 4,
  // a tuple beside a string 6); +1 per tuple member type, the validator the encoder picks it by reads `v: any`
  // (3 + 3 + 3 + 4 with their collisions). A union that writes bare, and the record of a colliding union, add 0.
  // Raised from 77 with the owner's approval: its new union rows already fail the same way on main (per-row counts
  // in the PR that added them). The generated-code typing work brings it back down.
  {name: 'features/wireTypesUnions', noCompile: 0, noRun: 0, strictDiagnostics: {SC6101: 2, SC6107: 117}},
  // Its pin, by cause: the native runner and the round trip over unknown values, as in every wire suite; the untyped
  // entry the encoders still take for a Map keyed by a union (clone and compact).
  {name: 'features/wireTypesOthers', noCompile: 0, noRun: 0, strictDiagnostics: {SC6107: 28}},
  // Runs the scriptc-target bodies (records rebuilt as literals); its loose case thunks would grow a strict pin.
  {name: 'format-transform/Containers', noCompile: 0, noRun: 0, plainBuild: true},
  // Its whole-value expects box, so a strict pin would grow with each case.
  {name: 'features/scriptcTargetWire', noCompile: 0, noRun: 0, plainBuild: true},
];

// Forms flagged `no-run` on every case (scriptc 0.5.1): they rebuild a function from its code string with
// `new Function`, which builds but throws EvalError in a native binary.
const NO_RUN_FORMS = [
  'validate/deserialize-static',
  'validate/deserialize-reflect',
  'getValidationErrors/deserialize-static',
  'getValidationErrors/deserialize-reflect',
];

// Standalone tests flagged `no-run` in plain passes for scriptc 0.5.1 limits: Record<string, T> segfaults, recursive/Set/Map<Self>
// boundary stack overflow, closure wrapper identity on non-primitives, class/Date/mutate return layout conversion.
const NO_RUN_TESTS = {
  // A value of the wrong kind, by a cast: scriptc throws its own conversion error before mion reads it.
  // Settings are copied where they become typed, so an error names both fields that ask for the same.
  'mocking/mockValues': [
    '=mock values that no type takes throw when they are read > a part that is no function and no settings',
    '=mock values: limits and lengths > the error names its own field when two fields share their settings',
  ],
  // The value type has no such arm, so no program can hold it. scriptcMockGaps checks it with the scriptc target.
  'mocking/mockNoValue': [
    '=a union arm with nothing but non-data is never picked > nonDataTypes keeps the arm, as it carries non-data on purpose',
    '=a union arm with nothing but non-data is never picked > invalid mocks are wrong with nonDataTypes too',
  ],
  // The binary types a JSON value as the first union member that fits; a missing `any` field fits, so it adds the key.
  'features/unionParseKeepsKeys': ['=a parser that refuses unknown keys picks as before > checkUnknowns writes no key back'],
  'features/unionRestoreDroppedKey': ['=a value valid for a member without the key is left alone > and keeps every key it has'],
  // Without --target scriptc the runtime registry hands `serialize` a data copy, which its typed class param refuses.
  'features/scriptcStrictClassSerializer': ['=a registered serialize owns the wire on static <T>() and reflection (val) forms'],
  'parse/CircularGuard': [
    '=catches wire Set<SetNode> cycle (static and reflection)',
    '=catches wire Map<string, MapNode> value cycle (static and reflection)',
    '=catches wire Map<MapKeyNode, string> key cycle (static and reflection)',
  ],
  'parse/DateTime': ['=resolves static and reflection Date forms to the same run-type id and compiled fn'],
  'parse/Object': [
    '=parse phase 3: objects, interfaces, and classes (paired static and reflection) > resolves static and reflection forms to the same run-type id and compiled fn',
    '=all-optional and empty objects reject non-plain objects (static and reflection)',
    '=classes: DataOnly method/static skipping and custom class serializers (static and reflection)',
  ],
  'parse/Records': [
    '=parse phase 3: records and index signatures (paired static and reflection) > resolves static and reflection forms to the same run-type id and compiled fn',
    '=Record<string, number> and Record<string, Date> (static)',
    '=Record<string, number> and Record<string, Date> (reflection)',
    '=template-literal index signatures and hybrid declared+index interfaces (static and reflection)',
    '=rejects __proto__ with unsafe property name Error and allows ordinary keys',
    '=FormattedObject bounds and patternProperties over Records (static and reflection)',
  ],
  'parse/Strategies': [
    '=mutates objects and nested containers in place while keeping unknown keys (static & reflection)',
    '=enforces checkUnknowns in mutate mode (static & reflection)',
    '=mutates arrays, maps, sets, and records in place (static & reflection)',
    '=handles recursive types and circular-reference guard in mutate mode',
    '=handles compact discriminated, non-discriminated, enveloped, and index-signature unions + checkUnionUnknowns',
  ],
  'parse/Tuple': [
    '=parse phase 2: tuples (paired static and reflection) > resolves static and reflection forms to the same run-type id and compiled fn',
    '=mutates tuples in place in mutate mode and matches oracle (static & reflection)',
  ],
  'parse/Union': [
    '=parse phase 4: unions (paired static and reflection) > resolves static and reflection forms to the same run-type id and compiled fn',
    '=checkUnionUnknowns rejects undeclared keys on matched union members (static)',
    '=union try/catch rethrows non-validation decode errors instead of swallowing them (static & reflection)',
  ],
  'serialization/RecordUnionEncoding': [
    '=Record<string, number> | {type, isTypeError} → bare object, never paired',
    '=record-union round-trips through the decoder with an identity decode',
    '=Record<string, Date> | {type, isTypeError} pairs both members (both write an object)',
  ],
  'overrides/overrides': [
    '=JsonValueFns — prepare / restore round-trip the overridden type, clone, mutate and compact',
    '=JsonValueFns — prepare / restore round-trip the overridden type nested in a parent',
  ],
  // `MockTypeFn<symbol>` answers `DataOnly<symbol>`, which is `never`, as for a Promise: the binary drops the value.
  'generated-mocks/ArrayNative': ['=symbol[]'],
  'generated-mocks/AtomicNative': ['=symbol'],
  'generated-mocks/FormatNative': ['=a promise of a format'],
  'generated-mocks/PromiseNative': [
    '=a Promise',
    '=a list of Promises of lists',
    '=a Promise of nothing',
    '=a Promise of a union',
  ],
  // A key the types do not know, which a binary does not carry.
  // No program holds a value for a required `never`.
  'features/mockImpossible': ['a required `never` throws (value)'],
  'features/mockContexts': [
    '=a context field these helpers do not know is kept',
    // A required number left out, which a binary cannot hold.
    '=options thin out at each visit of a type that holds itself > an unset limit never ends',
    '=a mock under counts and unique items > a record inside itself never throws with an unset maximum',
  ],
  'mocking/mockCreditCard': ['=the mock generator and the validator read the SAME rules object'],
  'mocking/mockObjectKeys': [
    '=a static member is not part of an instance > invalid mocks are refused',
    '=a declared property wins over an index key > invalid mocks are refused',
    '=a property named by a symbol is left out > static createMockDataFn<T>()',
    '=a property named __proto__ leaves the prototype alone > invalid mocks leave it alone too',
    '=a record reaches its minimum size at any depth > a slot bag without maxRandomItemsLength still fills a record',
  ],
  'mocking/mockOptionsCheck': [
    '=a probability outside 0 to 1 always throws > in every slot bag, at any depth, whether the slot exists or not',
    '=a probability outside 0 to 1 always throws > in a slot bag of a type that holds itself',
    '=a probability outside 0 to 1 always throws > at the factory, also when the call passes a good value',
    '=a probability outside 0 to 1 always throws > a bag that holds itself, and a list with empty places',
  ],
  'mocking/mockRecursion': [
    '=maxMockRecursion: 0 means 1 > in a tuple slot',
  ],
  // A native object holds string and number keys only, so a mocked symbol key never lands (on main as well).
  'mocking/symbolIndexKeys': ['=writes its entries under symbol keys'],
  'features/tupleFixedLengthWire': [
    '=a long rest decodes without spreading it into one call',
    '=inside an object, an array and a Map value',
    '=a root tuple slot that cannot hold null lets a null placeholder through > clone',
    '=a root tuple slot that cannot hold null lets a null placeholder through > mutate',
  ],
  'features/compactWireForm': ['=a record member keeps the keyed form: object values wrap, atomic values stay bare'],
  'features/tupleWireModes': ["=mutate: encodes the mode's wire and reads it back"],
  'features/jsonDecodeArrayGuard': [
    '=the compact decoder is guarded too',
  ],
  'features/circular': ['=circular() — sentinel payloads survive the self-substitution > labeled tuple — beside and carrying the cycle — converges'],
  'features/cloneDecodeInsideMapSet': ['=clone drops undeclared keys inside Map values and Set members > mutate keeps the extras, as documented'],
  'features/cloneRestoreShapes': [
    '=the clone restore keeps what the type declares > reflection form: the same restore, resolved from a value',
    '=the clone restore keeps what the type declares > reflection form: the same restore for the Map, resolved from a value',
    '=the clone restore keeps what the type declares > static form: a registered class comes back through its deserializer',
    '=the clone restore keeps what the type declares > reflection form: the same restore for the class, resolved from a value',
  ],
  'features/compiledFnDataWire': [
    '=CompiledFnData — the public wire form round-trips > composes a valid function signature, which is what the text is FOR',
  ],
  'features/composeBuilders': [
    '=compose builders — array > validates and converges with the type-first array',
    '=compose builders — tuple > converges with the type-first tuple (boolean elements)',
    '=compose builders — tuple with rest > converges with the type-first rest tuple (boolean head + boolean rest)',
    '=compose builders — union > validates and converges with the type-first union',
    '=compose builders — intersection > validates the merged object and converges',
    '=compose builders — record > validates a string-index record and converges',
    '=compose builders — object (now RunType<T>) > validates via createValidateFn and converges with type-first',
    '=leaf builders — literal / regexp > literal(value) validates and converges per literal kind',
    '=compose builders — null member survives composition (InferType carrier) > union keeps the literal(null) arm and converges',
    '=compose builders — null member survives composition (InferType carrier) > object keeps a null-typed property',
    '=compose builders — null member survives composition (InferType carrier) > tuple keeps a null slot',
    '=compose builders — parameters (Parameters<F>) + func tuple-overload > extracts a fixed param tuple and converges (brand-free)',
    '=compose builders — parameters (Parameters<F>) + func tuple-overload > keeps a trailing-optional param via the func tuple-overload and converges',
    '=compose builders — parameters (Parameters<F>) + func tuple-overload > treats an omitted params group as no parameters and converges',
    '=compose builders — record key (string | number | template-literal) > validates a template-literal-keyed record and converges',
    '=utility builders — convergence with type-first > partial(model) converges with Partial<T>',
    '=utility builders — convergence with type-first > required(model) converges with Required<T>',
    '=utility builders — convergence with type-first > pick(model, keys) converges with Pick<T, K>',
    '=utility builders — convergence with type-first > omit(model, keys) converges with Omit<T, K>',
    '=utility builders — convergence with type-first > exclude(union, removed) converges with Exclude<U, X>',
    '=utility builders — convergence with type-first > extract(union, extracted) converges with Extract<U, X>',
    '=utility builders — convergence with type-first > nonNullable(union) converges with NonNullable<T>',
    '=utility builders — convergence with type-first > readonly(model) converges with Readonly<T>',
    '=utility builders — convergence with type-first > returnType(fn) converges with ReturnType<F>',
    '=utility builders — convergence with type-first > intersection(partial, required(pick)) converges (composite, mirrors intersection_with_required_override)',
  ],
  'features/comptimeargs-spread': [
    '=CompTimeFnArgs spread — option bags > a spread preset selects the JSON strategy (mutate observed)',
  ],
  'features/createValidate': ['=createValidateFn<T> — string > repeated calls return the same cached validator instance'],
  'features/encoderModes': [
    '=encoder modes — mutate strategy > mutate: mutates input, extras preserved in output',
    '=encoder modes — round-trip with matching decoder > mutate+mutate round-trips with extras surviving the decode',
  ],
  'features/entryTupleReregister': [
    '=entryTuple / re-registration after a removal > leaves a still-registered closure alone (no re-walk, no reset of the entry)',
  ],
  'features/entryTupleRunType': [
    '=entryTuple / kind-0 per-node runtype registration (allModules) > registers a node graph and patches refs through the per-entry inis',
  ],
  'features/enumBuilder': ['=value-first enum builder > both forms ARE the value-union — converge with the equivalent literal union'],
  'features/external-module': [
    '=external-module markers > value-first createValidateFn over an imported schema converges with the static form',
    '=external-module markers > a whole imported const option bag selects the JSON strategy (mutate observed)',
  ],
  'features/getRTFunctionRecovery': [
    '=getRTFunction — recover JSON value-level primitives via an InjectTypeFnArgs marker > mutate prepare (pj) round-trips with restore and preserves undeclared keys',
  ],
  'features/getRunType': [
    '=getRunType — reflected RunType node accessor > (reflect) infers T from a value and returns the SAME node as the static form',
    '=getRunType — reflected RunType node accessor > (schema, value-first) reflects the type the schema MODELS, converging with the type form',
    '=getRunType — reflected RunType node accessor > (reflect) a recursive type closes the cycle by reference (self-referential graph)',
    '=getRunType — user wrapper forwarding an injected handle > (static wrapper) resolves the handle to the SAME node as direct getRunType<T>()',
    '=getRunType — user wrapper forwarding an injected handle > the raw injected handle is NOT a plain string, so getRTUtils().getRunType(handle) misses',
  ],
  'features/indexSigNamedSibling': [
    '=G1 index signature does not corrupt a named sibling property > {p0: number; [k: number]: bigint} keeps p0 a number across every wire',
  ],
  'features/indexSigUnionDispatch': [
    '=fuzzer regressions — index signatures & union dispatch > union value under a multi-kind index signature round-trips through every JSON strategy',
  ],
  'features/jsonMaxBytesOnRow': [
    '=jsonMaxBytes on the reflection root > (reflect) the value-first form lands on the same root with the same number',
  ],
  'features/jsonValueFactories': [
    '=createPrepareForJsonFn + createRestoreFromJsonFn — the clone pair round-trips > the compact pair round-trips through a positional array',
  ],
  'features/kindConstants': [
    '=RunTypeKind / RunTypeSubKind — public index exports > (reflect) infers from a value and converges on the same node as the static form',
  ],
  'features/mockCustomGenerators': ['=custom mock generators > refuse a registration that is not a function'],
  'features/mockNestedCollections': [
    '=Set<Map<string, Record<string, string>>> mocks in well under 100 ms',
    '=Record<string, Set<Map<string, Record<string, string>>>> mocks in well under 100 ms',
    '=stays deterministic under a seed',
  ],
  'features/modelTypes': [
    '=marker coverage + shared compiled functions > two call sites naming the same derived type share ONE compiled function object',
  ],
  'features/nestedMarkerCalls': [
    '=a marker call nested in another marker call > the nested escape converges with the direct const and the type form',
  ],
  'features/overlappingIndexSignatures': [
    '=overlapping index signatures with different value types > round-trips number + string index signatures across clone, mutate, and compact',
    '=overlapping index signatures with different value types > round-trips pattern + string index signatures across clone, mutate, and compact',
  ],
  'features/platformTypesNotData': [
    '=platform types are not data > JSON leaves them out instead of writing their object shape',
  ],
  'features/prototypeKeys': [
    '=a declared `__proto__` member is dropped, and the rest of the type works > the member is absent from the wire and from the decoded value',
    '=a declared `prototype` or `constructor` member is ordinary > a REQUIRED member is still required, so a value missing it fails',
    '=a declared `prototype` or `constructor` member is ordinary > an ABSENT OPTIONAL member is absent, not the inherited Object function',
    '=the rebuilding encoders and the cloner skip a `__proto__` wire key; the in-place one carries it to a wire the decoders refuse > the rebuilding JSON encoders leave the key out of the wire',
    '=the rebuilding encoders and the cloner skip a `__proto__` wire key; the in-place one carries it to a wire the decoders refuse > the in-place JSON encoder carries the key through, and the decoder refuses that wire',
    '=the rebuilding encoders and the cloner skip a `__proto__` wire key; the in-place one carries it to a wire the decoders refuse > the rebuilding encoders leave it out even when the values need no transform',
    '=the rebuilding encoders and the cloner skip a `__proto__` wire key; the in-place one carries it to a wire the decoders refuse > the exact-shape clone keeps a plain prototype and no inherited admin',
    '=Map keys and Set members are values, never property names > round-trip through JSON with the three names as Map keys and Set members',
    '=class deserialization sets the declared properties only, never the keys on the wire > an undeclared key on the body never lands on the instance, whatever the strategy',
    '=inherited prototype slots are never declared members > a class instance type compiles and validates by its own members only',
  ],
  'features/recordUnionUnknownKeys': [
    '={a: string} | Record<string, number> — no decoder strips and the two-step check says yes',
    '={a: string} | Record<string, string> — the record can hold the extra key, so keeping it is correct',
    '={a: string} | {b: number} — the decoder drops the key, so the two-step check sees a clean value',
    '={a: string} — the plain object baseline',
  ],
  'features/regexpNotData': [
    '=RegExp is not data > the JSON codecs drop the property on every strategy',
    '=RegExp is not data > a mock carries a RegExp only with nonDataTypes on',
  ],
  'features/rtUtils': [
    '=rtUtils > should load compiled RT functions cache from cache data',
    '=rtUtils > should not overwrite existing cache entries',
    '=entryCode (emitMode functions lazy code derivation) > returns the code string verbatim when present (code/both modes)',
    '=entryCode (emitMode functions lazy code derivation) > memoizes the derived code onto the entry so the slice runs once',
    '=rtUtils.findRTForType — memoized suffix scan > a positive result is stable across repeat lookups and dies with its entry',
  ],
  'features/runtypes': ['=mion > getRunTypeId (reflect) returns the injected id when the transformer is active'],
  'features/typeFormats': [
    '=typeFormats — public format-name metadata from the barrel > (reflect) infers the format from a value, matching typeFormats and the static node',
  ],
  'features/validateOptionsDispatch': [
    '=ValidateOptions — different option tuples dispatch to distinct cached factories > the same T with the same options resolves to ONE cached factory',
    '=ValidateOptions — numberMode selects the base number check > numberMode variants dispatch to distinct cached factories; explicit isFinite collapses to the plain entry',
  ],
  'features/valueFirstRuntime': [
    '=value-first / builders return the live RunType (Tier 2) > string builder returns the RunType for TF.String<P> — static',
    '=value-first / builders return the live RunType (Tier 2) > string builder returns the RunType for TF.String<P> — reflect',
    '=value-first / builders return the live RunType (Tier 2) > number builder returns the RunType for TF.Number<P> — static',
    '=value-first / builders return the live RunType (Tier 2) > number builder returns the RunType for TF.Number<P> — reflect',
    '=value-first / builders return the live RunType (Tier 2) > object() returns the live composite RunType for the whole model — static',
    '=value-first / builders return the live RunType (Tier 2) > object() composite RunType converges via reflect form',
  ],
};

const NO_COMPILE_TESTS = {
  'parse/DateTime': [
    'Temporal.Instant (static & reflection)',
    'Temporal.ZonedDateTime (static & reflection)',
    'Temporal.PlainDate (static & reflection)',
    'Temporal.PlainTime (static & reflection)',
    'Temporal.PlainDateTime (static & reflection)',
    'Temporal.PlainYearMonth (static & reflection)',
    'Temporal.PlainMonthDay (static & reflection)',
    'Temporal.Duration (static & reflection)',
    'formatted Temporal.PlainDate min/max (static & reflection)',
  ],
  'mocking/containsClassItems': ['mocks URL[] and the mock validates', 'mocks Temporal.PlainDate[] and the mock validates'],
  'mocking/mockGeneratorNames': ['GEN, the Go table and the built-ins name the same generators'],
  'mocking/mockNoValue': ['an Error member'],
  'mocking/mockObjectKeys': ['the stack and cause of an Error'],
  'mocking/mockOptionsCheck': ['undefined is not passed: it never throws'],
  'mocking/mockSeed': ['reproduces Temporal values (compared by string — instances are not structurally deep-equal)'],
  'features/circular': ['builtin class values inside a cycle converge'],
  'features/encoderWireAgreement': [
    'leaves out a non-enumerable value and writes an enumerable one on every strategy',
    'every strategy round-trips',
    'removeUnknownKeys keeps every item',
    'a bigint after the rest round-trips',
    'writes both keys on clone and compact',
  ],
  'features/formatErrorType': ['narrows on format.name'],
  'features/jsonSchemaClosedness': ["the 'compact' wire refuses — positional arrays are not what this document describes"],
  'features/mockCustomGenerators': ['throw on a value that is not a string'],
  'features/prototypeKeys': ['a JSON body cannot swap the prototype of a rebuilt instance'],
  'features/rtUtils': ['derives the body from the live factory when code is absent (functions mode)'],
  'features/transformSpellings': [
    'the wrapper keeps a nominal brand and still transforms',
    'a format with no transform bag rejects the wrapper at compile time',
  ],
  'features/unknownKeys': [
    'compiles an all-required named child to the key-count compare',
    'keeps the key scan for a shape with an optional key',
    'dep-calls the strict child entry from the parent, not the plain one',
  ],
};

const NO_COMPILE_REASONS = {
  'parse/DateTime': 'Temporal (scriptc 0.5.1 SC2020)',
  'mocking/containsClassItems': 'URL and Temporal array values (scriptc 0.5.1 SC2009, SC2020)',
  'mocking/mockGeneratorNames': 'reads repo files via node:fs (JS-only test)',
  'mocking/mockNoValue': 'an Error class value (scriptc 0.5.1 SC1090)',
  'mocking/mockObjectKeys': 'an Error class value (scriptc 0.5.1 SC1090)',
  'mocking/mockOptionsCheck': 'undefined in an unknown record (scriptc 0.5.1 SC2001)',
  'mocking/mockSeed': 'Temporal (scriptc 0.5.1 SC2020)',
  'features/circular': 'URL/Temporal inside circular type (scriptc 0.5.1 SC2020)',
  'features/encoderWireAgreement':
    'middle-rest tuple values (scriptc 0.5.1 SC2001), Object.defineProperty (SC2020), union value with a sibling key (SC2003)',
  'features/formatErrorType': 'asserts the per-format errorType a brand types; mion compile strips brands for scriptc',
  'features/jsonSchemaClosedness': 'tuple rest wire type conversion (scriptc 0.5.1 SC2009)',
  'features/mockCustomGenerators': 'non-string argument to typed generator (scriptc 0.5.1 SC1090)',
  'features/prototypeKeys': 'class-to-record layout conversion (scriptc 0.5.1 SC2002)',
  'features/rtUtils': 'Function.prototype.toString body derivation (scriptc 0.5.1 SC1090)',
  'features/transformSpellings': 'asserts brand typing with @ts-expect-error; mion compile strips brands for scriptc',
  'features/unknownKeys': 'generated function .toString() inspection (scriptc 0.5.1 SC1090)',
};

const JS_ONLY_FILES = [
  {file: 'features/classRebuild.test.ts', reason: 'checks the rebuilt instance, which scriptc 0.5.1 copies into the decoder data-only return; scriptcStrictClassRebuild covers it there'},
  {file: 'features/classSerializerGenericsWarn.test.ts', reason: 'uses vi.spyOn(console, "warn")'},
  {file: 'features/countEnumKeys.test.ts', reason: 'monkey-patches Object.keys to count invocations'},
  {file: 'features/cyclicErrorsSmallHeap.integration.test.ts', reason: 'spawns mion compile and a small-heap node over temp files'},
  {file: 'features/entryTupleLiveFactoryFill.test.ts', reason: 'spies on globalThis.Function and tests new Function fallback'},
  {file: 'features/entryTuplePureFn.test.ts', reason: 'tests new Function code-string reconstruction of pure fns'},
  {file: 'features/formatRelativeBounds.test.ts', reason: 'uses vi.useFakeTimers() / vi.setSystemTime()'},
  {file: 'features/generatedCodeAudit.test.ts', reason: 'audits emitted JS code strings via Function.prototype.toString()'},
  {file: 'features/generatedMockDispatch.test.ts', reason: 'wraps a cached function to count its runs; the native build copies the cache entry'},
  {file: 'suites/generated-mocks/Array.test.ts', reason: 'async cases, which the native runner does not wait for; ArrayNative covers it there'},
  {file: 'suites/generated-mocks/Atomic.test.ts', reason: 'async cases, which the native runner does not wait for; AtomicNative covers it there'},
  {file: 'suites/generated-mocks/Class.test.ts', reason: 'async cases, which the native runner does not wait for; ClassNative covers it there'},
  {file: 'suites/generated-mocks/ClassNode.test.ts', reason: 'types scriptc refuses in a test file, and async cases'},
  {file: 'suites/generated-mocks/Contains.test.ts', reason: 'async cases, which the native runner does not wait for; ContainsNative covers it there'},
  {file: 'suites/generated-mocks/Format.test.ts', reason: 'async cases, which the native runner does not wait for; FormatNative covers it there'},
  {file: 'suites/generated-mocks/FormatDate.test.ts', reason: 'async cases, which the native runner does not wait for; FormatDateNative covers it there'},
  {file: 'suites/generated-mocks/FormatDateLimits.test.ts', reason: 'Temporal, which the TypeScript scriptc bundles does not know, and async cases'},
  {file: 'suites/generated-mocks/FormatTemporal.test.ts', reason: 'Temporal, which the TypeScript scriptc bundles does not know, and async cases'},
  {file: 'suites/generated-mocks/FormatNode.test.ts', reason: 'a URL run type, which a native build cannot load, and async cases'},
  {file: 'suites/generated-mocks/FormatRegistered.test.ts', reason: 'a URL run type, which a native build cannot load, and async cases'},
  {file: 'suites/generated-mocks/Frozen.test.ts', reason: 'fake timers and a snapshot file; the native suites check the shared part of the same table'},
  {file: 'suites/generated-mocks/Generator.test.ts', reason: 'async cases, which the native runner does not wait for; GeneratorNative covers it there'},
  {file: 'suites/generated-mocks/GeneratorNode.test.ts', reason: 'a URL run type, which a native build cannot load, and async cases'},
  {file: 'suites/generated-mocks/Invalid.test.ts', reason: 'reads wrong values, which a binary throws on instead of holding; mockInvalidNative covers it there'},
  {file: 'suites/generated-mocks/KeyRules.test.ts', reason: 'async cases, which the native runner does not wait for; KeyRulesNative covers it there'},
  {file: 'suites/generated-mocks/Object.test.ts', reason: 'async cases, which the native runner does not wait for; ObjectNative covers it there'},
  {file: 'suites/generated-mocks/ObjectNode.test.ts', reason: 'types scriptc refuses in a test file, and async cases'},
  {file: 'suites/generated-mocks/Promise.test.ts', reason: 'async cases, which the native runner does not wait for; PromiseNative covers it there'},
  {file: 'suites/generated-mocks/Record.test.ts', reason: 'async cases, which the native runner does not wait for; RecordNative covers it there'},
  {file: 'suites/generated-mocks/Recursive.test.ts', reason: 'async cases, which the native runner does not wait for; RecursiveNative covers it there'},
  {file: 'suites/generated-mocks/RecursiveRequired.test.ts', reason: 'async cases, which the native runner does not wait for; RecursiveRequiredNative covers it there'},
  {file: 'suites/generated-mocks/RecursiveNode.test.ts', reason: 'a slot bag without maxMockRecursion, which a native build refuses, and async cases'},
  {file: 'suites/generated-mocks/RulesNode.test.ts', reason: 'types scriptc refuses in a test file, a value of the wrong kind, and async cases'},
  {file: 'suites/generated-mocks/Structural.test.ts', reason: 'async cases, which the native runner does not wait for; StructuralNative covers it there'},
  {file: 'suites/generated-mocks/StructuralNode.test.ts', reason: 'types scriptc refuses in a test file, and async cases'},
  {file: 'suites/generated-mocks/StructuralRegistered.test.ts', reason: 'reads the types of StructuralNode, and async cases'},
  {file: 'suites/generated-mocks/Transform.test.ts', reason: 'async cases, which the native runner does not wait for; TransformNative covers it there'},
  {file: 'suites/generated-mocks/Tuple.test.ts', reason: 'async cases, which the native runner does not wait for; TupleNative covers it there'},
  {file: 'suites/generated-mocks/Union.test.ts', reason: 'async cases, which the native runner does not wait for; UnionNative covers it there'},
  {file: 'suites/generated-mocks/UnionNode.test.ts', reason: 'a native build throws on a cast to a type no value fits, and async cases'},
  {file: 'suites/generated-mocks/coverage.test.ts', reason: 'async cases, which the native runner does not wait for'},
  {file: 'features/jsonSchemaAgreement.test.ts', reason: 'runs the documents through Ajv, which compiles its checks with new Function'},
  {file: 'features/jsonSchemaTupleAgreement.test.ts', reason: 'runs the documents through Ajv, which compiles its checks with new Function'},
  {file: 'features/jsonSchemaDialectSpecCoverage.test.ts', reason: 'reads spec markdown and test file from repo via node:fs'},
  {file: 'suites/mocking/mockDateBoundKeys.test.ts', reason: 'uses vi.useFakeTimers() / vi.setSystemTime()'},
  {file: 'features/mockFormatPinsNode.test.ts', reason: 'a URL run type and Temporal, which a native build cannot load'},
  {file: 'features/mockRedrawPinsNode.test.ts', reason: 'a URL run type, which a native build cannot load'},
  {file: 'suites/mocking/mockSeededNow.test.ts', reason: 'uses vi.useFakeTimers() / vi.setSystemTime()'},
  {file: 'features/mockFormatSideEffects.test.ts', reason: 'spawns Vite production builds and dynamically imports outputs'},
  {file: 'features/mockPromiseTimer.test.ts', reason: 'natively a mock of never is a never-returning stub'},
  {file: 'features/mockPromiseTransform.test.ts', reason: 'async cases, which the native runner does not wait for'},
  {file: 'features/mockInvalid.test.ts', reason: 'reads wrong values, which a binary throws on instead of holding; mockInvalidNative covers it there'},
  {file: 'features/mockRegisteredClasses.test.ts', reason: 'checks the instance, which scriptc 0.5.1 copies into the data-only return; scriptcStrictMockClass covers it there'},
  {file: 'features/nativeDateFormatRelative.test.ts', reason: 'uses vi.useFakeTimers() / vi.setSystemTime()'},
  {file: 'features/nonDataMembersSkipped.test.ts', reason: 'its samples hold symbols, functions and Map<string, symbol>, which scriptc 0.5.1 cannot hold'},
  {file: 'features/parseFailureFromScriptc.test.ts', reason: 'reads the pinned scriptc version from the root package.json via node:fs'},
  {file: 'features/precompiledLibraryDedupe.test.ts', reason: 'uses vi.spyOn(console, "warn")'},
  {file: 'features/publicCompiledFnExports.test.ts', reason: 'tests new Function code reconstruction and Function.prototype.toString()'},
  {file: 'features/mockSharedValues.test.ts', reason: 'which object, function or symbol a mock gives; natively they come back as copies or not at all'},
  {file: 'features/mockTemporalDraws.test.ts', reason: 'Temporal, which scriptc 0.5.1 cannot build (SC2020)'},
  {file: 'features/uniqueItemsMockCallables.test.ts', reason: 'mocks callables, which scriptc does not support'},
  {file: 'features/temporalDtsGuard.test.ts', reason: 'reads published dist/**/*.d.ts files from disk via node:fs'},
  {file: 'features/typedPureFnModules.integration.test.ts', reason: 'spawns mion compile and tsc over temp files'},
  {file: 'features/unsupported-conversion.test.ts', reason: 'spawns mion convert subprocesses over temp files'},
  {file: 'features/wireTypesEveryNode.integration.test.ts', reason: 'spawns mion compile and tsc over temp files'},
  {file: 'features/wireTypesEveryNodeJs.test.ts', reason: 'the scriptc target refuses any, unknown, a method, a record of undefined, a template key index and the mutate strategy; the binary refuses a serialized class through PrepareForJsonFn'},
];

const PACKAGE_JSON = JSON.parse(readFileSync(path.join(PACKAGE_ROOT, 'package.json'), 'utf8'));
const SOURCE_EXPORTS = Object.fromEntries(
  Object.entries(PACKAGE_JSON.exports).map(
    ([subpath, conditions]) => [path.posix.join('@mionjs/run-types', subpath), path.join(PACKAGE_ROOT, conditions.source)]
  )
);

function relativeSpecifier(fromFile, toFile) {
  const relative = path.relative(path.dirname(fromFile), toFile).split(path.sep).join('/');
  return relative.startsWith('.') ? relative : './' + relative;
}

const copyPathOf = (file) => path.join(COPY_ROOT, path.relative(TEST_ROOT, file));
const isTestFile = (file) => file.startsWith(TEST_ROOT + path.sep) && !file.startsWith(COPY_ROOT + path.sep);
const suiteRelPath = (suite) =>
  suite.name.startsWith('features/') ? `${suite.name}.test.ts` : `suites/${suite.name}.test.ts`;

function moduleSpecifiers(sourceFile) {
  const found = [];
  const visit = (node) => {
    if ((ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) && node.moduleSpecifier)
      found.push(node.moduleSpecifier);
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  return found;
}

// Extracts scriptc skip flags from a case literal; `=` matches exact test names, `$` matches suffixes.
function caseFlag(objectLiteral, mode) {
  const property = (owner, name) =>
    owner.properties.find((prop) => ts.isPropertyAssignment(prop) && prop.name.getText() === name)?.initializer;
  const flag = property(objectLiteral, 'scriptc');
  const title = property(objectLiteral, 'title');
  if (!flag || !ts.isObjectLiteralExpression(flag) || !title || !ts.isStringLiteralLike(title)) return undefined;
  const skip = property(flag, 'skip');
  if (!skip || !ts.isStringLiteralLike(skip)) return undefined;
  const reasonNode = property(flag, 'reason');
  const reason = reasonNode && ts.isStringLiteralLike(reasonNode) ? reasonNode.text : 'unspecified';
  const forms = property(flag, 'forms');
  const formNames = forms && ts.isArrayLiteralExpression(forms) ? forms.elements.map((form) => form.getText().slice(1, -1)) : [];
  let prefixes;
  if (mode === 'cloning') {
    prefixes = [`=clone - ${title.text}`];
  } else if (mode === 'serialization') {
    prefixes = formNames.length ? formNames.map((form) => `=${form} - ${title.text}`) : [`$ - ${title.text}`];
  } else {
    prefixes = formNames.length ? formNames.map((form) => `${title.text} — ${form}`) : [`${title.text} — `];
  }
  return {title: title.text, skip: skip.text, reason, prefixes, hasForms: formNames.length > 0};
}

/** Copies `entry` and every test file it reaches, rewritten for the native build; the `keepTitle` case stays in. */
function copySuite(
  entry,
  flags = {noRun: [], noCompile: [], reasons: new Map()},
  copied = new Set(),
  keepTitle = undefined,
  noCompileTests = undefined,
  suiteScope = undefined
) {
  if (copied.has(entry)) return flags;
  copied.add(entry);
  const target = copyPathOf(entry);
  const runnerRel = relativeSpecifier(target, copyPathOf(RUNNER));
  const specifierFor = (specifier) => {
    if (specifier === 'vitest') {
      copySuite(RUNNER, flags, copied, keepTitle);
      return runnerRel;
    }
    if (SOURCE_EXPORTS[specifier]) return relativeSpecifier(target, SOURCE_EXPORTS[specifier]);
    if (!specifier.startsWith('.')) return undefined;
    const file = path.resolve(path.dirname(entry), specifier);
    // A test file is copied next to this one, so its relative specifier stays as written.
    if (isTestFile(file)) return void copySuite(file, flags, copied, keepTitle);
    return relativeSpecifier(target, file);
  };
  if (suiteScope) copySuite(RUNNER, flags, copied, keepTitle);
  const rewritten = rewriteSuiteSource(
    entry,
    readFileSync(entry, 'utf8'),
    specifierFor,
    keepTitle,
    noCompileTests,
    suiteScope ? {suiteKey: suiteScope, runnerSpec: runnerRel} : undefined
  );
  flags.noRun.push(...rewritten.noRun);
  flags.noCompile.push(...rewritten.noCompile);
  const suiteDir = path.basename(path.dirname(entry));
  flags.suiteDirs ??= new Map();
  for (const prefix of [...rewritten.noRun, ...rewritten.noCompile]) {
    let dirs = flags.suiteDirs.get(prefix);
    if (!dirs) flags.suiteDirs.set(prefix, (dirs = new Set()));
    dirs.add(suiteDir);
  }
  for (const [prefix, reason] of rewritten.reasons) flags.reasons.set(prefix, reason);
  mkdirSync(path.dirname(target), {recursive: true});
  writeFileSync(target, rewritten.output);
  return flags;
}

/** `specifierFor` returns new specifier text or undefined to keep it; `no-compile` cases but `keepTitle` are cut. */
export function rewriteSuiteSource(
  fileName,
  text,
  specifierFor,
  keepTitle = undefined,
  noCompileTests = undefined,
  suiteScope = undefined
) {
  const sourceFile = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const edits = [];
  const noRun = [];
  const noCompile = [];
  const reasons = new Map();
  const noCompileSet = noCompileTests?.length ? new Set(noCompileTests) : undefined;
  for (const literal of moduleSpecifiers(sourceFile)) {
    const replacement = specifierFor(literal.text);
    if (replacement !== undefined) edits.push({start: literal.getStart() + 1, end: literal.getEnd() - 1, text: replacement});
  }
  const mode = /[\\/]cloning[\\/]/.test(fileName)
    ? 'cloning'
    : /[\\/](?:format-)?serialization[\\/]/.test(fileName)
      ? 'serialization'
      : 'validation';
  const visit = (node) => {
    if (ts.isModuleDeclaration(node) && ts.isStringLiteral(node.name) && node.name.text === 'vitest') {
      edits.push({start: node.getFullStart(), end: node.getEnd(), text: ''});
      return;
    }
    if (
      noCompileSet &&
      ts.isExpressionStatement(node) &&
      ts.isCallExpression(node.expression) &&
      ts.isIdentifier(node.expression.expression) &&
      (node.expression.expression.text === 'it' || node.expression.expression.text === 'test') &&
      node.expression.arguments.length >= 2 &&
      ts.isStringLiteralLike(node.expression.arguments[0])
    ) {
      const title = node.expression.arguments[0].text;
      if (noCompileSet.has(title) && title !== keepTitle) {
        noCompile.push(`=${title}`);
        edits.push({start: node.getFullStart(), end: node.getEnd(), text: ''});
        return;
      }
    }
    if (ts.isObjectLiteralExpression(node)) {
      for (const prop of node.properties) {
        if (!ts.isPropertyAssignment(prop) || !ts.isObjectLiteralExpression(prop.initializer)) continue;
        const flag = caseFlag(prop.initializer, mode);
        if (!flag || flag.title === keepTitle) continue;
        if (flag.skip === 'no-run') {
          noRun.push(...flag.prefixes);
          for (const prefix of flag.prefixes) reasons.set(prefix, flag.reason);
        } else if (flag.skip === 'no-compile') {
          if (flag.hasForms) throw new Error(`scriptc-suites: ${fileName}: case "${flag.title}": no-compile removes the whole case, it takes no forms`);
          noCompile.push(...flag.prefixes);
          for (const prefix of flag.prefixes) reasons.set(prefix, flag.reason);
          const end = text[prop.getEnd()] === ',' ? prop.getEnd() + 1 : prop.getEnd();
          edits.push({start: prop.getFullStart(), end, text: ''});
        } else throw new Error(`scriptc-suites: ${fileName}: case "${flag.title}" has unknown skip '${flag.skip}'`);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  if (suiteScope) {
    let insertPos = 0;
    for (const stmt of sourceFile.statements) {
      if (ts.isImportDeclaration(stmt)) insertPos = stmt.getEnd();
      else break;
    }
    edits.push({
      start: insertPos,
      end: insertPos,
      text: `\nimport {setCurrentSuite as __mionSetSuite} from ${JSON.stringify(suiteScope.runnerSpec)};\n__mionSetSuite(${JSON.stringify(suiteScope.suiteKey)});\n`,
    });
  }
  let output = text;
  for (const edit of edits.sort((a, b) => b.start - a.start))
    output = output.slice(0, edit.start) + edit.text + output.slice(edit.end);
  return {output, noRun, noCompile, reasons};
}

function writeRunnerFlags(noRunEntries, fixedTuples = false) {
  const runnerCopy = copyPathOf(RUNNER);
  const text = readFileSync(runnerCopy, 'utf8');
  const filled = text
    .replace('const NO_RUN_FORMS: string[] = [];', `const NO_RUN_FORMS: string[] = ${JSON.stringify(NO_RUN_FORMS)};`)
    .replace(
      'const NO_RUN_PREFIXES: [string, string[]][] = [];',
      `const NO_RUN_PREFIXES: [string, string[]][] = ${JSON.stringify(noRunEntries)};`
    )
    .replace('const FIXED_TUPLES = false;', `const FIXED_TUPLES = ${fixedTuples ? 'true' : 'false'};`);
  if (
    filled.split('const NO_RUN_').length !== 3 ||
    !filled.includes(`const FIXED_TUPLES = ${fixedTuples ? 'true' : 'false'};`) ||
    (filled === text && (NO_RUN_FORMS.length || noRunEntries.length || fixedTuples))
  )
    throw new Error('scriptc-suites: the flag lists in test/util/nativeRunner.ts moved; update writeRunnerFlags');
  writeFileSync(runnerCopy, filled);
}

// The generated modules import their types from `@mionjs/run-types/runtime`: point the package at the compiled
// copy of src/ in the output, so scriptc reads one copy of every module.
function linkPackage() {
  const exports = Object.fromEntries(
    Object.entries(PACKAGE_JSON.exports).map(([subpath, conditions]) => [subpath, conditions.source])
  );
  // The `scriptc` condition swaps in the unbranded collection types.
  const imports = Object.fromEntries(
    Object.entries(PACKAGE_JSON.imports).map(([specifier, conditions]) => [specifier, conditions.scriptc ?? conditions.source])
  );
  writeFileSync(path.join(OUT_DIR, 'package.json'), JSON.stringify({name: PACKAGE_JSON.name, type: 'module', exports, imports}, null, 2));
  mkdirSync(path.join(OUT_DIR, 'node_modules/@mionjs'), {recursive: true});
  symlinkSync('../..', path.join(OUT_DIR, 'node_modules/@mionjs/run-types'));
}

function compileCopies(stdout = 'inherit', fixedTuples = false, strictTarget = false) {
  console.log(
    `-> mion compile --emit-mode ts${fixedTuples ? ' --fixed-tuples' : ''}${strictTarget ? ' --target scriptc' : ''}`
  );
  const compileArgs = [
    'compile',
    '--tsconfig',
    TSCONFIG,
    '--emit-mode',
    'ts',
    ...(fixedTuples ? ['--fixed-tuples'] : []),
    ...(strictTarget ? ['--target', 'scriptc'] : []),
    '--gen-dir',
    path.join(OUT_DIR, '.mion'),
  ];
  // Both lanes strip brands and metadata from the written sources: scriptc cannot compile them.
  execFileSync(BINARY, [...compileArgs, '--log-style', 'lines'], {
    cwd: PACKAGE_ROOT,
    stdio: ['ignore', stdout, 'pipe'],
    env: {...process.env, MION_STRIP_METADATA: '1'},
  });
}

/** Lists flags a newer scriptc no longer needs: a `no-run` test that passes, a `no-compile` case that builds alone. */
function recheckFlags(suites, tasks, flagsBySuite, noRunBySuite, fixedTuples = false) {
  const stale = [];
  const unchecked = [];
  for (const suite of suites) {
    if (suite.noCompileReason) continue;
    const key = suite.name;
    const binaries = tasks
      .filter((task) => (task.suite === suite || task.piggyback?.includes(suite) || task.batchSuites?.includes(suite)) && existsSync(task.binary))
      .map((task) => task.binary);
    if (binaries.length === 0) continue;
    const native = new Map();
    for (const binary of binaries) {
      const run = spawnSync(binary, ['--run-skipped', '--suite', key], {encoding: 'utf8', maxBuffer: 256 * 1024 * 1024});
      for (const line of (run.stdout ?? '').split('\n')) {
        if (!line.startsWith('@@scriptc-test\t')) continue;
        const [, status, name, suiteCol] = line.split('\t');
        if (suiteCol !== undefined && suiteCol !== key) continue;
        native.set(name, status);
      }
    }
    for (const name of noRunBySuite.get(key)) {
      if (native.get(name) === 'pass') stale.push(`no-run: ${name}`);
      // A crash ends the binary: the tests after it report nothing.
      else if (!native.has(name)) unchecked.push(`no-run: ${name}`);
    }
  }
  const runnerCopy = copyPathOf(RUNNER);
  if (!existsSync(runnerCopy) && suites.some((suite) => suite.noCompileReason)) {
    copySuite(RUNNER);
    writeRunnerFlags([], fixedTuples);
    compileCopies('ignore', fixedTuples);
    linkPackage();
    mkdirSync(BIN_DIR, {recursive: true});
  }
  for (const suite of suites) {
    const key = suite.name;
    const entry = path.join(TEST_ROOT, suiteRelPath(suite));
    if (suite.noCompileReason) {
      console.log(`-> recheck whole-file no-compile: ${key}`);
      copySuite(entry, undefined, new Set([RUNNER]));
      try {
        compileCopies('ignore', fixedTuples);
      } catch {
        rmSync(copyPathOf(entry), {force: true});
        continue;
      }
      const binary = path.join(BIN_DIR, 'recheck');
      const caseEntry = path.join(OUT_DIR, 'test/scriptc-suites', suiteRelPath(suite));
      const build = spawnSync(SCRIPTC, ['build', caseEntry, '-o', binary], {cwd: OUT_DIR, encoding: 'utf8'});
      if (build.status === 0) stale.push(`no-compile: ${key} (whole file) builds`);
      rmSync(copyPathOf(entry), {force: true});
      continue;
    }
    const noCompileTests = NO_COMPILE_TESTS[key];
    for (const prefix of flagsBySuite.get(key).noCompile) {
      const title = prefix.startsWith('=clone - ')
        ? prefix.slice('=clone - '.length)
        : prefix.startsWith('=')
          ? prefix.slice(1)
          : prefix.startsWith('$ - ')
            ? prefix.slice('$ - '.length)
            : prefix.startsWith('$ — ')
              ? prefix.slice('$ — '.length)
              : prefix.slice(0, -' — '.length);
      console.log(`-> recheck no-compile: ${key} "${title}"`);
      copySuite(entry, undefined, new Set([RUNNER]), title, noCompileTests);
      // mion compile rejecting the case means the flag is still needed, not that the lane failed.
      try {
        compileCopies('ignore', fixedTuples);
      } catch {
        continue;
      }
      const binary = path.join(BIN_DIR, 'recheck');
      const caseEntry = path.join(OUT_DIR, 'test/scriptc-suites', suiteRelPath(suite));
      const build = spawnSync(SCRIPTC, ['build', caseEntry, '-o', binary], {cwd: OUT_DIR, encoding: 'utf8'});
      if (build.status === 0) stale.push(`no-compile: ${key} "${title}" builds`);
    }
    if (flagsBySuite.get(key).noCompile.length) copySuite(entry, undefined, new Set([RUNNER]), undefined, noCompileTests);
  }
  // Back to the generated modules of the restored copies, for `--keep`.
  if (suites.some((suite) => suite.noCompileReason || flagsBySuite.get(suite.name).noCompile.length)) compileCopies('ignore', fixedTuples);
  if (!existsSync(runnerCopy)) throw new Error('scriptc-suites: the recheck lost the runner copy');
  if (unchecked.length) console.log(`-> not rechecked, the binary stopped before them:\n  ${unchecked.join('\n  ')}`);
  console.log(stale.length ? `-> flags no longer needed:\n  ${stale.join('\n  ')}` : '-> no flag found stale');
}

function nodeResults(suites, fixedTuples = false) {
  const reportFile = path.join(COPY_ROOT, 'vitest-report.json');
  const files = suites.map((suite) => `test/${suiteRelPath(suite)}`);
  spawnSync(
    'pnpm',
    [
      'exec',
      'vitest',
      'run',
      '--config',
      fixedTuples ? VITEST_FIXED_TUPLES_CONFIG : VITEST_CONFIG,
      '--fileParallelism=false',
      '--maxWorkers=1',
      '--reporter=json',
      `--outputFile=${reportFile}`,
      ...files,
    ],
    {cwd: PACKAGE_ROOT, stdio: ['ignore', 'ignore', 'inherit']}
  );
  if (!existsSync(reportFile)) throw new Error('scriptc-suites: vitest wrote no JSON report');
  const report = JSON.parse(readFileSync(reportFile, 'utf8'));
  const byFile = new Map();
  for (const file of report.testResults) byFile.set(path.relative(TEST_ROOT, file.name), {testResults: [file]});
  return byFile;
}

function matchesPattern(leafName, pattern) {
  if (pattern.startsWith('=')) return leafName === pattern.slice(1);
  if (pattern.startsWith('$')) return leafName.endsWith(pattern.slice(1));
  const sep = pattern.indexOf('\0');
  if (sep !== -1) return leafName.startsWith(pattern.slice(0, sep)) && leafName.endsWith(pattern.slice(sep + 1));
  return leafName.startsWith(pattern);
}

function namesFor(node, prefixes) {
  return new Set(
    [...node.keys()].filter((name) =>
      prefixes.some((prefix) => matchesPattern(prefix.includes(' > ') ? name : name.split(' > ').at(-1), prefix))
    )
  );
}

function countReasons(node, prefixes, reasonsMap, defaultReason) {
  const counts = new Map();
  for (const name of node.keys()) {
    const leaf = name.split(' > ').at(-1);
    const matched = prefixes.find((prefix) => matchesPattern(prefix.includes(' > ') ? name : leaf, prefix));
    if (!matched) continue;
    const reason = reasonsMap.get(matched) ?? defaultReason;
    counts.set(reason, (counts.get(reason) ?? 0) + 1);
  }
  return counts;
}

// `[suiteName, groupName, fileBase]` batches per shard binary; each further splits on its `SUITES` `shardBounds`.
const ID_INTEGRITY_SHARDS = {
  validation: [
    [
      ['validation', 'REALWORLD', 'Realworld'],
      ['validation', 'ATOMIC', 'Atomic'],
      ['validation', 'ARRAY', 'Array'],
      ['validation', 'TUPLE', 'Tuple'],
    ],
    [
      ['validation', 'OBJECT', 'Object'],
      ['validation', 'UNION', 'Union'],
    ],
    [
      ['validation', 'TEMPLATE_LITERAL', 'TemplateLiteral'],
      ['validation', 'NATIVE', 'Native'],
      ['validation', 'CIRCULAR', 'Circular'],
      ['validation', 'UTILITY', 'Utility'],
      ['validation', 'TYPE_MAPPINGS', 'TypeMappings'],
      ['validation', 'DATETIME', 'DateTime'],
    ],
    [
      ['format-validation', 'REALWORLD', 'Realworld'],
      ['format-validation', 'STRUCTURAL_FORMAT', 'StructuralFormat'],
      ['format-validation', 'NUMBER_FORMAT', 'NumberFormat'],
      ['format-validation', 'BIGINT_FORMAT', 'BigintFormat'],
    ],
    [['format-validation', 'STRING_FORMAT', 'StringFormat']],
    [['format-validation', 'DATETIME', 'DateTime']],
  ],
  serialization: [
    [
      ['serialization', 'REALWORLD', 'Realworld'],
      ['serialization', 'ATOMIC', 'Atomic'],
      ['serialization', 'ARRAYS', 'Arrays'],
      ['serialization', 'TUPLES', 'Tuples'],
      ['serialization', 'FUNCTIONS', 'Functions'],
    ],
    [['serialization', 'OBJECTS', 'Objects']],
    [
      ['serialization', 'RECORDS', 'Records'],
      ['serialization', 'UNIONS', 'Unions'],
      ['serialization', 'UTILITY_TYPES', 'UtilityTypes'],
    ],
    [
      ['serialization', 'ITERABLES', 'Iterables'],
      ['serialization', 'CIRCULAR_REFS', 'CircularRefs'],
      ['serialization', 'TEMPLATE_LITERALS', 'TemplateLiterals'],
      ['serialization', 'OTHERS', 'Others'],
      ['serialization', 'EXTRA_PARAMS', 'ExtraParams'],
      ['serialization', 'LARGE_OBJECTS', 'LargeObjects'],
      ['serialization', 'DATETIME', 'DateTime'],
    ],
    [
      ['format-serialization', 'REALWORLD', 'Realworld'],
      ['format-serialization', 'STRING_FORMAT', 'StringFormat'],
      ['format-serialization', 'NUMBER_FORMAT', 'NumberFormat'],
      ['format-serialization', 'BIGINT_FORMAT', 'BigintFormat'],
      ['format-serialization', 'DATETIME', 'DateTime'],
    ],
  ],
};

function idIntegrityCaseType(groups) {
  return groups === 'serialization'
    ? {caseType: 'SerializationCase', caseTypeFile: '../serialization/types.ts'}
    : {caseType: 'ValidationCase', caseTypeFile: '../validation/types.ts'};
}

function idIntegrityLoopLine(suiteName, groupName, assertFn, casesVar) {
  return `  for (const c of Object.values(${casesVar})) it(\`${suiteName} / ${groupName} — \${c.title}\`, () => ${assertFn}(c));`;
}

function shardDataFile(dataFile, base, shardBounds, suffix) {
  const dataText = readFileSync(dataFile, 'utf8');
  const sourceFile = ts.createSourceFile(dataFile, dataText, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const caseProps = [];
  const visit = (node) => {
    if (ts.isObjectLiteralExpression(node)) {
      for (const prop of node.properties) {
        if (!ts.isPropertyAssignment(prop) || !ts.isObjectLiteralExpression(prop.initializer)) continue;
        const hasTitle = prop.initializer.properties.some(
          (inner) => ts.isPropertyAssignment(inner) && inner.name.getText() === 'title' && ts.isStringLiteralLike(inner.initializer)
        );
        if (hasTitle) caseProps.push(prop);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  const cuts = [0, ...shardBounds.filter((cut) => cut > 0 && cut < caseProps.length), caseProps.length];
  if (cuts.length <= 2) return [`${base}.ts`];
  const dir = path.dirname(dataFile);
  const names = [];
  for (let shard = 0; shard < cuts.length - 1; shard++) {
    let shardData = dataText;
    for (let i = caseProps.length - 1; i >= 0; i--) {
      if (i >= cuts[shard] && i < cuts[shard + 1]) continue;
      const prop = caseProps[i];
      const end = dataText[prop.getEnd()] === ',' ? prop.getEnd() + 1 : prop.getEnd();
      shardData = shardData.slice(0, prop.getFullStart()) + shardData.slice(end);
    }
    const shardDataName = `${base}.${suffix}${shard}.ts`;
    writeFileSync(path.join(dir, shardDataName), shardData);
    names.push(shardDataName);
  }
  return names;
}

// Splits suites to stay under scriptc 0.5.1's per-binary limits.
function shardEntries(suite) {
  const rel = suiteRelPath(suite);
  const entry = path.join(OUT_DIR, 'test/scriptc-suites', rel);
  const binary = path.join(BIN_DIR, suite.name.replaceAll('/', '-'));
  if (suite.idIntegrity) {
    const {describe: desc, assertFn, groups} = suite.idIntegrity;
    const outSuitesDir = path.join(OUT_DIR, 'test/scriptc-suites/suites');
    const idDir = path.dirname(entry);
    const base = path.basename(suite.name);
    const tasks = [];
    let shardIndex = 0;
    const {caseType, caseTypeFile} = idIntegrityCaseType(groups);
    const writeShard = (items) => {
      const shardEntry = path.join(idDir, `${base}.__shard${shardIndex}.test.ts`);
      const imports = items
        .map(({suiteName, groupName, dataName}, idx) => `import {${groupName} as G${idx}} from '../${suiteName}/${dataName}';`)
        .join('\n');
      const loops = items
        .map(
          ({suiteName, groupName}, idx) =>
            `  const c${idx}: Record<string, ${caseType}> = G${idx};\n` + idIntegrityLoopLine(suiteName, groupName, assertFn, `c${idx}`)
        )
        .join('\n');
      const code =
        `import {describe, it} from '../../util/nativeRunner.ts';\n` +
        `${imports}\n` +
        `import type {${caseType}} from '${caseTypeFile}';\n` +
        `import {${assertFn}} from '../../util/idIntegrityAsserts.ts';\n` +
        `describe(${JSON.stringify(desc)}, () => {\n${loops}\n});\n`;
      writeFileSync(shardEntry, code);
      tasks.push({suite, entry: shardEntry, binary: `${binary}__shard${shardIndex}`});
      shardIndex++;
    };
    for (const batch of ID_INTEGRITY_SHARDS[groups]) {
      const bounds =
        batch.length === 1 ? SUITES.find((candidate) => candidate.name === `${batch[0][0]}/${batch[0][2]}`)?.shardBounds : undefined;
      if (bounds?.length) {
        const [suiteName, groupName, fileBase] = batch[0];
        const dataFile = path.join(outSuitesDir, suiteName, `${fileBase}.ts`);
        const dataNames = shardDataFile(dataFile, fileBase, bounds, `__id_${base}_`);
        for (const dataName of dataNames) writeShard([{suiteName, groupName, dataName}]);
      } else {
        writeShard(batch.map(([suiteName, groupName, fileBase]) => ({suiteName, groupName, dataName: `${fileBase}.ts`})));
      }
    }
    return tasks;
  }
  if (!suite.shardBounds?.length) return [{suite, entry, binary}];
  const dataFile = path.join(OUT_DIR, 'test/scriptc-suites', rel.replace(/\.test\.ts$/, '.ts'));
  const testText = readFileSync(entry, 'utf8');
  const base = path.basename(suite.name);
  const dir = path.dirname(dataFile);
  const dataNames = shardDataFile(dataFile, base, suite.shardBounds, '__shard');
  if (dataNames.length <= 1) return [{suite, entry, binary}];
  return dataNames.map((shardDataName, shard) => {
    const shardEntry = path.join(dir, `${base}.__shard${shard}.test.ts`);
    writeFileSync(shardEntry, testText.replaceAll(`./${base}.ts`, `./${shardDataName}`));
    return {suite, entry: shardEntry, binary: `${binary}__shard${shard}`};
  });
}

function walkTestFiles(dir, prefix = '') {
  const found = [];
  for (const entry of readdirSync(dir, {withFileTypes: true})) {
    const rel = prefix ? `${prefix}/${entry.name}` : entry.name;
    if (entry.isDirectory()) found.push(...walkTestFiles(path.join(dir, entry.name), rel));
    else if (/\.(?:test|spec)\.ts$/.test(entry.name)) found.push(rel);
  }
  return found.sort();
}

const FEATURE_BATCH_SIZE = 5;

async function runPass({suites, fixedTuples, strictTarget = false, keep, recheck, noBatch, summaryEntries}) {
  let failed = false;
  const label = strictTarget ? ' [strict-scriptc]' : fixedTuples ? ' [fixed-tuples]' : '';
  try {
    rmSync(COPY_ROOT, {recursive: true, force: true});
    const flagsBySuite = new Map();
    const noRunEntries = [];
    const compiledSuites = suites.filter((suite) => !suite.noCompileReason);
    // Strict pins are per suite, so a strict build never shares a binary.
    const batchableFeatures = noBatch || strictTarget
      ? []
      : compiledSuites.filter((suite) => suite.name.startsWith('features/') && !suite.solo && !suite.shardBounds?.length);
    const batchedKeys = new Set(batchableFeatures.length > 1 ? batchableFeatures.map((suite) => suite.name) : []);
    for (const suite of suites) {
      const key = suite.name;
      if (suite.noCompileReason) {
        flagsBySuite.set(key, {noRun: [], noCompile: [], reasons: new Map()});
        continue;
      }
      const flags = copySuite(
        path.join(TEST_ROOT, suiteRelPath(suite)),
        undefined,
        undefined,
        undefined,
        NO_COMPILE_TESTS[key],
        batchedKeys.has(key) ? key : undefined
      );
      if (suite.idIntegrity) {
        const mapTitle = (prefix) =>
          prefix.startsWith('$ - ')
            ? prefix.slice('$ - '.length)
            : prefix.endsWith(' — ')
              ? prefix.slice(0, -' — '.length)
              : prefix;
        const mappedNoCompile = [];
        const mappedNoRun = [];
        const mappedReasons = new Map();
        const patternsFor = (prefix) => {
          const suffix = ` — ${mapTitle(prefix)}`;
          const dirs = flags.suiteDirs?.get(prefix);
          return dirs?.size ? [...dirs].map((dir) => `${dir} / \0${suffix}`) : [`$${suffix}`];
        };
        for (const prefix of flags.noCompile) {
          for (const pattern of patternsFor(prefix)) {
            mappedNoCompile.push(pattern);
            if (flags.reasons.has(prefix)) mappedReasons.set(pattern, flags.reasons.get(prefix));
          }
        }
        if (suite.idIntegrity.groups === 'serialization') {
          for (const prefix of flags.noRun) {
            if (!prefix.startsWith('$ - ')) continue;
            const pattern = `$ — ${mapTitle(prefix)}`;
            mappedNoRun.push(pattern);
            if (flags.reasons.has(prefix)) mappedReasons.set(pattern, flags.reasons.get(prefix));
          }
        }
        flags.noCompile = [...new Set(mappedNoCompile)];
        flags.noRun = [...new Set(mappedNoRun)];
        flags.reasons = mappedReasons;
      }
      if (NO_RUN_TESTS[key] && !strictTarget) flags.noRun.push(...NO_RUN_TESTS[key]);
      flagsBySuite.set(key, flags);
      if (flags.noRun.length) noRunEntries.push([key, flags.noRun]);
    }
    const nativeBySuite = new Map(suites.map((suite) => [suite.name, new Map()]));
    const noRunBySuite = new Map();
    const tasks = [];
    if (compiledSuites.length > 0) {
      writeRunnerFlags(noRunEntries, fixedTuples);
      compileCopies('inherit', fixedTuples, strictTarget);
      linkPackage();
      mkdirSync(BIN_DIR, {recursive: true});
      const suiteKeysInPass = new Set(compiledSuites.map((suite) => suite.name));
      const sourceMetaByKey = new Map();
      for (const [groups, batches] of Object.entries(ID_INTEGRITY_SHARDS)) {
        for (const batch of batches) {
          for (const [suiteName, groupName, fileBase] of batch) {
            sourceMetaByKey.set(`${suiteName}/${fileBase}`, {groups, suiteName, groupName, fileBase});
          }
        }
      }
      const piggybackByGroups = new Map();
      const piggybackedKeys = new Set();
      for (const suite of compiledSuites) {
        if (!suite.idIntegrity) continue;
        const {groups} = suite.idIntegrity;
        const allSourcesPresent = ID_INTEGRITY_SHARDS[groups].every((batch) =>
          batch.every(([suiteName, , fileBase]) => suiteKeysInPass.has(`${suiteName}/${fileBase}`))
        );
        if (!allSourcesPresent) continue;
        piggybackedKeys.add(suite.name);
        const list = piggybackByGroups.get(groups) ?? [];
        list.push(suite);
        piggybackByGroups.set(groups, list);
      }
      for (const suite of compiledSuites) {
        if (piggybackedKeys.has(suite.name) || batchedKeys.has(suite.name)) continue;
        tasks.push(...shardEntries(suite));
      }
      if (batchedKeys.size > 0) {
        const outFeatDir = path.join(OUT_DIR, 'test/scriptc-suites/features');
        for (let i = 0; i < batchableFeatures.length; i += FEATURE_BATCH_SIZE) {
          const chunk = batchableFeatures.slice(i, i + FEATURE_BATCH_SIZE);
          const batchIdx = i / FEATURE_BATCH_SIZE;
          const batchEntry = path.join(outFeatDir, `__batch${batchIdx}.test.ts`);
          const code = chunk.map((suite) => `import './${path.basename(suiteRelPath(suite))}';`).join('\n') + '\n';
          writeFileSync(batchEntry, code);
          tasks.push({
            suite: chunk[0],
            batchSuites: chunk,
            entry: batchEntry,
            binary: path.join(BIN_DIR, `features-__batch${batchIdx}`),
          });
        }
      }
      for (const task of tasks) {
        if (task.batchSuites) continue;
        const meta = sourceMetaByKey.get(task.suite.name);
        const piggybacks = meta ? piggybackByGroups.get(meta.groups) : undefined;
        if (!piggybacks?.length) continue;
        task.piggyback = piggybacks;
        const entryText = readFileSync(task.entry, 'utf8');
        const dataMatch = entryText.match(new RegExp(`from '\\./(${meta.fileBase}(?:\\.__shard\\d+)?\\.ts)'`));
        const dataName = dataMatch ? dataMatch[1] : `${meta.fileBase}.ts`;
        const {caseType, caseTypeFile} = idIntegrityCaseType(meta.groups);
        const assertFns = [...new Set(piggybacks.map((entry) => entry.idIntegrity.assertFn))].join(', ');
        const blocks = piggybacks
          .map(
            (entry) =>
              `describe(${JSON.stringify(entry.idIntegrity.describe)}, () => {\n` +
              `${idIntegrityLoopLine(meta.suiteName, meta.groupName, entry.idIntegrity.assertFn, '__idCases')}\n` +
              `});`
          )
          .join('\n');
        const appendix =
          `\nimport {${meta.groupName} as __idGroup} from './${dataName}';\n` +
          `import type {${caseType} as __IdCase} from '${caseTypeFile}';\n` +
          `import {${assertFns}} from '../../util/idIntegrityAsserts.ts';\n` +
          `const __idCases: Record<string, __IdCase> = __idGroup;\n` +
          `${blocks}\n`;
        writeFileSync(task.entry, entryText + appendix);
      }
      const concurrency = availableParallelism();
      console.log(
        `-> scriptc build + run${label} (${compiledSuites.length} entries, ${tasks.length} binaries, concurrency ${Math.min(tasks.length, concurrency)})`
      );
      await runPool(tasks, concurrency, async ({suite, entry, binary, piggyback, batchSuites}) => {
        const key = batchSuites ? batchSuites.map((batchSuite) => batchSuite.name).join(', ') : suite.name;
        if (strictTarget) {
          // scriptc attaches synthetic runtime bridges (for nativeRunner's dynamic expect helpers) to entry line 1.
          const entrySrc = readFileSync(entry, 'utf8');
          const nl = entrySrc.indexOf('\n');
          if (nl !== -1 && !entrySrc.slice(0, nl).includes('scriptc-allow')) {
            writeFileSync(entry, entrySrc.slice(0, nl) + ' // scriptc-allow SC6107' + entrySrc.slice(nl));
          }
        }
        const scriptcBuild = (args) =>
          execAsync(SCRIPTC, [...args, entry, '-o', binary], {cwd: OUT_DIR, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024});
        let build;
        if (strictTarget && !suite.plainBuild) {
          build = await scriptcBuild(['build', '--strict', '--tier', 'static-only', '--print', 'diagnostics']);
          const problem = strictPinProblem(suite.strictDiagnostics ?? {}, build);
          if (problem) {
            console.error(`scriptc-suites: ${key}${label}: ${problem}`);
            failed = true;
            return;
          }
          if (build.status !== 0) {
            console.log(`-> ${key}${label}: strict build fails within its pin, running a plain build of the same output`);
            build = await scriptcBuild(['build']);
          }
        } else {
          build = await scriptcBuild(['build']);
        }
        if (build.status !== 0) {
          console.error(`scriptc-suites: scriptc build failed for ${key}${label}\n${build.stdout}${build.stderr}`);
          failed = true;
          return;
        }
        const suiteArg = batchSuites
          ? batchSuites.map((batchSuite) => batchSuite.name).join(',')
          : piggyback?.length
            ? [suite.name, ...piggyback.map((piggybackSuite) => piggybackSuite.name)].join(',')
            : suite.name;
        const run = await execAsync(binary, ['--suite', suiteArg], {encoding: 'utf8', maxBuffer: 256 * 1024 * 1024});
        let hadFail = false;
        if (batchSuites) {
          for (const line of run.stdout.split('\n')) {
            if (!line.startsWith('@@scriptc-test\t')) continue;
            const [, status, name, suiteCol] = line.split('\t');
            if (status === 'fail') hadFail = true;
            const targetMap = nativeBySuite.get(suiteCol);
            if (targetMap) targetMap.set(name, status);
          }
        } else {
          const merged = nativeBySuite.get(suite.name);
          for (const [name, status] of parseNativeResults(run.stdout)) {
            if (status === 'fail') hadFail = true;
            const target = piggyback?.find((entry) => name.startsWith(entry.idIntegrity.describe + ' > '));
            if (target) nativeBySuite.get(target.name).set(name, status);
            else merged.set(name, status);
          }
        }
        if (run.status !== 0 && !hadFail) {
          const how = run.signal ? `killed by ${run.signal}` : `exited ${run.status}`;
          console.error(`scriptc-suites: binary ${how} for ${key}${label}\n${run.stderr}`);
          failed = true;
        }
      });
      if (failed) throw new Error(`scriptc-suites: build or binary execution failed${label}`);
    }
    console.log(`-> vitest${label}`);
    const nodeByFile = nodeResults(suites, fixedTuples);
    for (const suite of suites) {
      const key = suite.name;
      const rel = suiteRelPath(suite);
      const node = parseVitestResults(nodeByFile.get(rel) ?? {testResults: []});
      const native = nativeBySuite.get(key);
      const copied = flagsBySuite.get(key);
      const deserializeNoRun = suite.noCompileReason
        ? []
        : [...node.keys()].filter((name) => NO_RUN_FORMS.some((form) => name.endsWith(' — ' + form)));
      const noRun = suite.noCompileReason ? new Set() : new Set([...deserializeNoRun, ...namesFor(node, copied.noRun)]);
      const noCompile = suite.noCompileReason ? new Set(node.keys()) : namesFor(node, copied.noCompile);
      const unmatched = suite.noCompileReason
        ? []
        : [...copied.noRun, ...copied.noCompile].filter((prefix) => namesFor(node, [prefix]).size === 0);
      noRunBySuite.set(key, noRun);
      const flags = {noRun, noCompile, unmatched, expected: suite};
      const problems = compareSuite({node, native, flags});
      const totals = summarize({node, native, flags});
      const noRunReasons = suite.noCompileReason
        ? new Map()
        : countReasons(node, copied.noRun, copied.reasons, 'scriptc runtime limit');
      if (deserializeNoRun.length) {
        noRunReasons.set('new Function (deserialize form)', (noRunReasons.get('new Function (deserialize form)') ?? 0) + deserializeNoRun.length);
      }
      const noCompileReasons = suite.noCompileReason
        ? new Map([[suite.noCompileReason, noCompile.size]])
        : countReasons(node, copied.noCompile, copied.reasons, NO_COMPILE_REASONS[key] ?? 'scriptc compile limit');
      summaryEntries.push({totals, noRunReasons, noCompileReasons});
      console.log(
        `-> ${key}${label}: ${totals.total} tests, ${totals.passed} passed in the binary, ` +
          `${totals.skipped} skipped at run time (no-run), ${totals.leftOut} left out of the build (no-compile)`
      );
      if (problems.length > 0) {
        failed = true;
        console.error(`scriptc-suites: ${key}${label} differs between node and the binary:\n  ${problems.join('\n  ')}`);
      }
    }
    if (recheck) recheckFlags(suites, tasks, flagsBySuite, noRunBySuite, fixedTuples);
  } catch (error) {
    failed = true;
    if (!(error && typeof error === 'object' && 'status' in error)) console.error(String(error?.message ?? error));
    else {
      console.error(`scriptc-suites${label}: ${String(error.message).split('\n')[0]} (exit ${error.status}), pass stopped`);
      if (error.stderr) console.error(String(error.stderr));
    }
  } finally {
    if (keep) console.log(`-> --keep: left ${path.relative(REPO_ROOT, COPY_ROOT)} in place`);
    else rmSync(COPY_ROOT, {recursive: true, force: true});
  }
  return failed;
}

async function main() {
  const args = process.argv.slice(2);
  const keep = args.includes('--keep');
  const recheck = args.includes('--recheck-flags');
  const noBatch = args.includes('--no-batch');
  const fixedTuplesOnly = args.includes('--fixed-tuples');
  const strictOnly = args.includes('--strict');
  const only = args.includes('--suite') ? args[args.indexOf('--suite') + 1] : '';
  const shardArg = args.includes('--shard') ? args[args.indexOf('--shard') + 1] : '';
  let shard = null;
  if (args.includes('--shard')) {
    const match = /^(\d+)\/(\d+)$/.exec(shardArg ?? '');
    const index = match ? Number(match[1]) : 0;
    const total = match ? Number(match[2]) : 0;
    if (!match || index < 1 || total < 1 || index > total) {
      console.error(`scriptc-suites: --shard needs <index>/<total> (e.g. 1/4), got '${shardArg ?? ''}'.`);
      process.exit(2);
    }
    shard = {index, total};
  }
  const activePool = strictOnly ? STRICT_SCRIPTC_SUITES : fixedTuplesOnly ? FIXED_TUPLES_SUITES : SUITES;
  const allKeys = activePool.map((suite) => suite.name);
  const filters = only ? only.split(',').filter(Boolean) : [];
  if (args.includes('--suite') && (!only || filters.length === 0)) {
    console.error(`scriptc-suites: --suite needs a name. Try: ${allKeys.slice(0, 10).join(' | ')} ...`);
    process.exit(2);
  }
  const matchesFilter = (key, filter) => (filter.endsWith('/') ? key.startsWith(filter) : key === filter);
  const unmatchedFilters = filters.filter((filter) => !allKeys.some((key) => matchesFilter(key, filter)));
  if (unmatchedFilters.length > 0) {
    console.error(`scriptc-suites: unknown --suite '${unmatchedFilters.join(', ')}'.`);
    process.exit(2);
  }
  const filtered =
    filters.length === 0 ? activePool : activePool.filter((suite) => filters.some((filter) => matchesFilter(suite.name, filter)));
  const selectedSuites = shard ? filtered.filter((_, index) => index % shard.total === shard.index - 1) : filtered;
  if (!existsSync(BINARY)) {
    console.error('scriptc-suites: mion-bin/mion is missing — run `pnpm miondevx core build` first.');
    process.exit(1);
  }
  if (!only && !fixedTuplesOnly && !strictOnly && (!shard || shard.index === 1)) {
    const diskFiles = [
      ...walkTestFiles(path.join(TEST_ROOT, 'suites'), 'suites'),
      ...walkTestFiles(path.join(TEST_ROOT, 'features'), 'features'),
    ].sort();
    const coveredFiles = [
      ...new Set([...SUITES.map(suiteRelPath), ...FIXED_TUPLES_SUITES.map(suiteRelPath), ...STRICT_SCRIPTC_SUITES.map(suiteRelPath)]),
    ];
    const coverageProblems = findCoverageProblems({diskFiles, coveredFiles, jsOnlyEntries: JS_ONLY_FILES});
    if (coverageProblems.length > 0) {
      console.error(`scriptc-suites: test file coverage check failed:\n  ${coverageProblems.join('\n  ')}`);
      process.exit(1);
    }
  }
  ensureScriptc();
  const summaryEntries = [];
  let failed = false;
  if (strictOnly) {
    failed = await runPass({suites: selectedSuites, fixedTuples: false, strictTarget: true, keep, recheck, noBatch, summaryEntries});
  } else if (fixedTuplesOnly) {
    failed = await runPass({suites: selectedSuites, fixedTuples: true, keep, recheck, noBatch, summaryEntries});
  } else {
    failed = await runPass({suites: selectedSuites, fixedTuples: false, keep: keep && Boolean(only), recheck, noBatch, summaryEntries});
    if (!only && (!shard || shard.index === 1)) {
      const fixedFailed = await runPass({suites: FIXED_TUPLES_SUITES, fixedTuples: true, keep: false, recheck, noBatch, summaryEntries});
      const strictFailed = await runPass({
        suites: STRICT_SCRIPTC_SUITES,
        fixedTuples: false,
        strictTarget: true,
        keep,
        recheck,
        noBatch,
        summaryEntries,
      });
      failed = failed || fixedFailed || strictFailed;
    }
  }
  console.log(formatRunSummary(summarizeRun({entries: summaryEntries, jsOnlyCount: JS_ONLY_FILES.length})));
  if (failed) process.exitCode = 1;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) await main();
