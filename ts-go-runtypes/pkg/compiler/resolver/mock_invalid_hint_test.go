package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

const mockInvalidHeader = `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {RunType} from '@mionjs/run-types';
type Json = string | number | boolean | null | Json[] | {[key: string]: Json};
declare const free: unknown;
declare const loose: any;
declare const schema: RunType<unknown>;
declare const flag: boolean;
declare const overrides: {invalid?: boolean};
declare const options: {mock?: {seed?: number}};
declare const invalid: boolean;
const preset = {mock: {invalid: true}} as const;
const wrong = {invalid: true} as const;
`

func countInvalidHints(t *testing.T, code string) int {
	t.Helper()
	resp := scanMockValidator(t, map[string]string{"a.ts": mockInvalidHeader + code + "\n"}, "")
	count := 0
	for _, diag := range resp.Diagnostics {
		if diag.Code == diagnostics.CodeMKInvalidAcceptsAll {
			count++
		}
	}
	return count
}

// TestMockInvalidHint_Static: `invalid: true` the build can read, on a type that refuses nothing, is an error.
func TestMockInvalidHint_Static(t *testing.T) {
	for _, code := range []string{
		`createMockDataFn<any>(undefined, {mock: {invalid: true}});`,
		`createMockDataFn<unknown>(undefined, {mock: {invalid: true, seed: 1}});`,
		`createMockDataFn<string | unknown>(undefined, {mock: {invalid: true}});`,
		`createMockDataFn<unknown>(undefined, preset);`,
		`createMockDataFn<unknown>(undefined, {mock: {...wrong}});`,
		`createMockDataFn<unknown>(undefined, {mock: {invalid: false, ...wrong}});`,
		`createMockDataFn<unknown>(undefined, {mock: {...overrides, invalid: true}});`,
	} {
		if got := countInvalidHints(t, code); got != 1 {
			t.Errorf("%s: %d errors, want 1", code, got)
		}
	}
	for _, code := range []string{
		`createMockDataFn<unknown>();`,
		`createMockDataFn<unknown>(undefined, {mock: {invalid: false}});`,
		`createMockDataFn<unknown>(undefined, {mock: {...wrong, invalid: false}});`,
		`createMockDataFn<unknown>(undefined, {mock: {...wrong, invalid: flag}});`,
		`createMockDataFn<unknown>(undefined, {mock: {invalid: flag}});`,
		`createMockDataFn<unknown>(undefined, {mock: {invalid: true, ...overrides}});`,
		`createMockDataFn<unknown>(undefined, {mock: {...wrong, invalid}});`,
		`createMockDataFn<unknown>(undefined, {mock: {invalid: true, ['invalid']: flag}});`,
		`createMockDataFn<unknown>(undefined, {mock: {invalid: true}, ...options});`,
		`createMockDataFn<unknown>(undefined, {...preset, mock: {seed: 1}});`,
		`createMockDataFn<unknown>(undefined, {...preset, mock: overrides});`,
		`createMockDataFn<unknown>()({mock: {invalid: true}});`,
		`createMockDataFn<{a: any}>(undefined, {mock: {invalid: true}});`,
		`createMockDataFn<any[]>(undefined, {mock: {invalid: true}});`,
		`createMockDataFn<Json>(undefined, {mock: {invalid: true}});`,
		`overrideValidate<unknown>((value): value is unknown => value !== 1); createMockDataFn<unknown>(undefined, {mock: {invalid: true}});`,
		`createMockDataFn<unknown>(undefined, {mock: {invalid: true}}); overrideValidate<unknown>((value): value is unknown => value !== 1);`,
		`createMockDataFn<Missing>(undefined, {mock: {invalid: true}});`,
		`import type {Gone} from './gone'; createMockDataFn<Gone>(undefined, {mock: {invalid: true}});`,
	} {
		if got := countInvalidHints(t, code); got != 0 {
			t.Errorf("%s: %d errors, want none", code, got)
		}
	}
}

// TestMockInvalidHint_Value: a value may be a schema at run time, which brings its own type, so the call throws instead.
func TestMockInvalidHint_Value(t *testing.T) {
	for _, code := range []string{
		`createMockDataFn(free, {mock: {invalid: true}});`,
		`createMockDataFn(loose, {mock: {invalid: true}});`,
		`createMockDataFn(schema, {mock: {invalid: true}});`,
		`createMockDataFn(free, preset);`,
	} {
		if got := countInvalidHints(t, code); got != 0 {
			t.Errorf("%s: %d errors, want none", code, got)
		}
	}
}
