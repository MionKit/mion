package diagnostics

// Mock family: a mock holds only data, so a type or member with none reports the way `validate` does.
const (
	CodeMKNeverRoot               = "mock-never-root"
	CodeMKNonSerializableRoot     = "mock-non-data-root"
	CodeMKSymbolRoot              = "mock-symbol-root"
	CodeMKFunctionRoot            = "mock-function-root"
	CodeMKAllSkippedRoot          = "mock-all-members-skipped-root"
	CodeMKFunctionPropDropped     = "mock-function-property-dropped"
	CodeMKMethodDropped           = "mock-method-dropped"
	CodeMKStaticDropped           = "mock-static-dropped"
	CodeMKSymbolKeyedDropped      = "mock-symbol-key-dropped"
	CodeMKUnionMemberDropped      = "mock-union-member-dropped"
	CodeMKNonSerializablePropDrop = "mock-non-data-property-dropped"
	CodeMKInvalidAcceptsAll       = "mock-invalid-accepts-all"
)

func init() {
	const rootHeadline = "Type `{type}` can never be mocked: the generated function will always fail."
	for _, definition := range []Definition{
		{Code: CodeMKNeverRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: rootHeadline,
			Summary:  "Your type resolves to `never`, so no value can ever match it and there is nothing to mock. Use a concrete type that matches your data.",
			Fix:      `type Tag = 'pending' | 'active' | 'done';`,
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
export const mockData = createMockDataFn<never>();`,
		},
		{Code: CodeMKNonSerializableRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: rootHeadline,
			Summary:  "A mock holds only data. Your type is a built-in class with no JSON form, such as `URLSearchParams`, `Intl.DateTimeFormat`, `WeakMap`, `Promise`, `RegExp`, `Buffer` or a typed array like `Uint8Array`. Only `Date`, `Map`, `Set`, `URL` and the Temporal types are supported. Mock plain data and build the value from it.",
			Fix: `const mockBytes = createMockDataFn<number[]>();
const bytes = Uint8Array.from(mockBytes());`,
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
export const mockData = createMockDataFn<Uint8Array>();`,
		},
		{Code: CodeMKSymbolRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: rootHeadline,
			Summary:  "A mock holds only data. Your type is a `symbol`, or one named symbol such as `typeof mySymbol`, whose identity is lost when it crosses a network, a worker or a process. Use a string union instead.",
			Fix:      `type Status = 'pending' | 'active' | 'done';`,
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
export const mockData = createMockDataFn<symbol>();`,
		},
		{Code: CodeMKFunctionRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: rootHeadline,
			Summary:  "Your type is a function, a method, or an interface with a call signature. A function is code, not data. Mock what it takes or returns instead.",
			Fix: `const mockArgs = createMockDataFn<Parameters<typeof handler>>();
const mockResult = createMockDataFn<Awaited<ReturnType<typeof handler>>>();`,
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
export const mockData = createMockDataFn<() => void>();`,
		},
		{Code: CodeMKAllSkippedRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be mocked: every member is dropped ({members}), so the generated function will always fail.",
			Summary:  "Every member of your type is dropped because its value holds no data: functions, symbols, standard library classes with no JSON form, or values made only of those. An object, record or class with nothing left to mock is no data either, and the same goes for a union whose every member is dropped. Inside an object such a value is dropped instead (mock-non-data-property-dropped). Keep at least one data member. A written `{}`, an empty interface and an all-optional data interface are data.",
			Fix: `interface Tagged {
  label: string; // a data member next to the symbol
  id: symbol;
}`,
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
export const mockData = createMockDataFn<{id: symbol}>();`,
		},
		{Code: CodeMKInvalidAcceptsAll, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "No invalid mock exists",
			Headline: "`invalid: true` on `any` or `unknown` always throws: every value is valid for this type.",
			Summary:  "An invalid mock is a value that the validator of your type refuses. `any` and `unknown` refuse nothing, so the mock function throws. Write the type you expect, or remove `invalid`. Inside another type both are fine: `{id: any}` still refuses a text. A type for any JSON throws too, but only when you call the mock function.",
			Fix:      "const mockBadUser = createMockDataFn<User>(undefined, {mock: {invalid: true}}); // instead of <unknown>",
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
export const mockData = createMockDataFn<unknown>(undefined, {mock: {invalid: true}});`,
		},
		{Code: CodeMKFunctionPropDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` is a function, which is not data: the mock is made without it.",
			Summary:  "A mock holds only data, so the property is left out and the others are still mocked. You see this for an optional function property or one in a union member. A required one reports `mock-method-dropped`. Remove the property, or replace it with the data it would produce.",
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
interface Button { label: string; onClick?: () => void }
export const mockButton = createMockDataFn<Button>();`,
			NestedExample: `import {createMockDataFn} from '@mionjs/run-types/mocking';
interface Toolbar { button: { label: string; onClick?: () => void } }
export const mockToolbar = createMockDataFn<Toolbar>();`,
		},
		{Code: CodeMKMethodDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Method `{method}` is not data: the mock is made without it.",
			Summary:  "A method like `greet(): string`, or a function property like `onClick: () => void`, is not data, so the mock leaves it out. The mock of a registered class is an instance, which has the methods of its class.",
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
interface User { name: string; greet(): string; }
export const mockUser = createMockDataFn<User>();`,
			NestedExample: `import {createMockDataFn} from '@mionjs/run-types/mocking';
interface Account { user: { name: string; greet(): string } }
export const mockAccount = createMockDataFn<Account>();`,
		},
		{Code: CodeMKStaticDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Static member `{member}` is not part of instance data: the mock is made without it.",
			Summary:  "Static members belong to the class, not its instances, so the mock leaves them out.",
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
class Config { static version = 1; name = ''; }
export const mockConfig = createMockDataFn<Config>();`,
			NestedExample: `import {createMockDataFn} from '@mionjs/run-types/mocking';
class Config { static version = 1; name = ''; }
interface App { config: Config }
export const mockApp = createMockDataFn<App>();`,
		},
		{Code: CodeMKSymbolKeyedDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Symbol-keyed property `{property}` is not data: the mock is made without it.",
			Summary:  "JSON has string keys only, so the mock leaves out a symbol-keyed property. Use a string key if the property holds real data.",
			Fix: `interface Item {
  id: string; // instead of [Symbol.for('id')]: string
}`,
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
const tag = Symbol('tag');
interface Item { id: string; [tag]: string }
export const mockItem = createMockDataFn<Item>();`,
			NestedExample: `import {createMockDataFn} from '@mionjs/run-types/mocking';
const tag = Symbol('tag');
interface Item { id: string; [tag]: string }
interface Order { item: Item }
export const mockOrder = createMockDataFn<Order>();`,
		},
		{Code: CodeMKUnionMemberDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Union member(s) of type `{type}` can't be represented as data: the mock is always one of the remaining members.",
			Summary:  "A mock holds only data, so `Date | symbol` is mocked as `Date`. A member holding only non-data inside, like `symbol[]`, is dropped too. If no member has a data form, the whole type fails with `mock-all-members-skipped-root`.",
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
export const mockData = createMockDataFn<Date | symbol>();`,
			NestedExample: `import {createMockDataFn} from '@mionjs/run-types/mocking';
interface Event { at: Date | symbol }
export const mockEvent = createMockDataFn<Event>();`,
		},
		{Code: CodeMKNonSerializablePropDrop, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` {reason}, so it holds no data: the mock is made without it.",
			Summary:  "A property holding a symbol, a `Promise` or a built-in class with no data form (a typed array, `ArrayBuffer`, `URLSearchParams` and similar) is left out, so `{ id: symbol; name: string }` is mocked as `{ name: string }`. A value that holds only such values inside, like `symbol[]`, `Map<string, symbol>` or `{s: symbol}`, is dropped the same way, and the note says why. When every member is dropped, the whole type fails with `mock-all-members-skipped-root`.",
			Example: `import {createMockDataFn} from '@mionjs/run-types/mocking';
interface Box { id: symbol; name: string; }
export const mockBox = createMockDataFn<Box>();`,
			NestedExample: `import {createMockDataFn} from '@mionjs/run-types/mocking';
interface Shelf { box: { id: symbol; name: string } }
export const mockShelf = createMockDataFn<Shelf>();`,
		},
	} {
		Register(definition)
	}
}
