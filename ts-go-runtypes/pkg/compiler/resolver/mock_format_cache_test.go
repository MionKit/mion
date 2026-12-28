package resolver_test

import (
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// mockPoolSource mocks a type holding `format`. Samples are no part of a type id, but a mock entry prints them.
func mockPoolSource(byValue bool, format, extra string) string {
	mock := "export const mockT = createMockDataFn<T>();\n"
	if byValue {
		mock = "declare const value: T;\nexport const mockT = createMockDataFn(value);\n"
	}
	return `import {createValidateFn, createFormatTransformFn, overrideFormatTransform} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
type Part = ` + format + `;
interface T {part: Part; other: {n: number}}
interface Other {o: TF.String<{mockSamples: ['kept']; maxLength: 30}>}
export const isT = createValidateFn<T>();
export const mockOther = createMockDataFn<Other>();
` + mock + extra
}

func expectPoolEditSeen(t *testing.T, byValue bool) {
	t.Helper()
	for name, format := range map[string]string{
		"samples":           "TF.String<{mockSamples: ['SAMPLE']; maxLength: 9}>",
		"disallowed chars":  "TF.String<{disallowedChars: {val: '<'; mockSamples: 'SAMPLE'}; maxLength: 9}>",
		"disallowed values": "TF.String<{disallowedValues: {val: ['x']; mockSamples: ['SAMPLE']}; maxLength: 9}>",
		"domain part":       "TF.DomainParts<{maxLength: 100; names: {maxLength: 9; mockSamples: ['SAMPLE']}; tld: {maxLength: 5; mockSamples: 'net'}}>",
	} {
		first := mockPoolSource(byValue, strings.ReplaceAll(format, "SAMPLE", "one"), "")
		second := mockPoolSource(byValue, strings.ReplaceAll(format, "SAMPLE", "two"), "")
		for _, mode := range []constants.EmitMode{constants.EmitTS, constants.EmitCode} {
			before, _ := driftScan(t, first, "", mode, 0)
			after, _ := driftScan(t, second, "", mode, 0)
			if maps.Equal(before, after) {
				t.Fatalf("%s: the edit changes no module, so this pair proves nothing", name)
			}
			expectWarmEqualsCold(t, first, second, mode, 0)
		}
		expectOnlyEditedPoolsRebuilt(t, name, first, second)
	}
}

// expectOnlyEditedPoolsRebuilt marks every cached entry: one the second build writes again loses the mark.
func expectOnlyEditedPoolsRebuilt(t *testing.T, name, first, second string) {
	t.Helper()
	const mark = "'MARKED'"
	cacheDir := t.TempDir()
	driftScan(t, first, cacheDir, constants.EmitCode, 0)
	mockFile := "/" + constants.CacheModules["mock"].Tag + ".json"
	walkCacheEntries(t, cacheDir, func(path string, entry diskcache.RTEntry) {
		stored, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(stored), `"pool"`) != strings.HasSuffix(path, mockFile) {
			t.Errorf("%s: %s: only a mock entry holds the hash of its samples", name, path)
		}
		entry.Args[1] = mark
		raw, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	driftScan(t, second, cacheDir, constants.EmitCode, 0)
	rebuilt, kept := 0, 0
	walkCacheEntries(t, cacheDir, func(path string, entry diskcache.RTEntry) {
		switch {
		case entry.Args[1] == mark && strings.HasSuffix(path, mockFile):
			kept++
		case entry.Args[1] == mark:
		case strings.HasSuffix(path, mockFile):
			rebuilt++
		default:
			t.Errorf("%s: %s reads no sample and was built again", name, path)
		}
	})
	if rebuilt != 1 || kept != 1 {
		t.Errorf("%s: want only T's mock built again, got %d built and %d read", name, rebuilt, kept)
	}
}

func TestDiskCacheDrift_MockSamples_Static(t *testing.T) { expectPoolEditSeen(t, false) }

func TestDiskCacheDrift_MockSamples_Value(t *testing.T) { expectPoolEditSeen(t, true) }

func TestDiskCacheDrift_MockOfAnOverriddenRewrite(t *testing.T) {
	const format = "TF.String<{transform: {lowercase: true}; maxLength: 9}>"
	const override = "overrideFormatTransform<Part>(value => value);\n"
	for _, byValue := range []bool{false, true} {
		plain, overridden := mockPoolSource(byValue, format, ""), mockPoolSource(byValue, format, override)
		for _, pair := range [][2]string{{plain, overridden}, {overridden, plain}} {
			expectWarmEqualsCold(t, pair[0], pair[1], constants.EmitCode, 0)
		}
	}
}
