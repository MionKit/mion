package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

const mockCircularHeader = `import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
`

var mockCallShapes = map[string]string{
	"static": `createMockDataFn<T>(); getRunTypeId<T>();`,
	"value":  `declare const value: T; createMockDataFn(value); getRunTypeId(value);`,
}

// mockCircularTypes stay on the walker: each `T` reaches a loop.
var mockCircularTypes = map[string]string{
	"array of itself":               `type T = T[];`,
	"parent of an array of itself":  `type Loop = Loop[]; type T = [string, Loop];`,
	"optional slot":                 `type T = [T?];`,
	"parent of an optional slot":    `type Loop = [Loop?]; type T = Loop[];`,
	"rest":                          `type T = [number, ...T[]];`,
	"parent of a rest":              `type Loop = [number, ...Loop[]]; type T = [Loop?];`,
	"mutual pair":                   `type T = [n: number, b?: B]; type B = [s: string, a?: T];`,
	"mutual pair, other end":        `type A = [n: number, b?: T]; type T = [s: string, a?: A];`,
	"parent of a mutual pair":       `type A = [n: number, b?: B]; type B = [s: string, a?: A]; type T = [B, A][];`,
	"parent of a loop through data": `interface Node {next?: Node} type T = Node[];`,
	"optional member":               `interface T {next?: T}`,
	"member through an array":       `interface T {name: string; kids: T[]}`,
	"record of itself":              `interface T {[key: string]: T}`,
	"parent of a record of itself":  `interface Loop {[key: string]: Loop} type T = {loop?: Loop};`,
	"union arm":                     `type T = string | T[];`,
	"parent of a union arm":         `type Loop = null | {next: Loop}; type T = Loop[];`,
	"mutual pair of objects":        `interface T {b?: B} interface B {a?: T}`,
}

func TestMockCircular_StaysOnTheWalker(t *testing.T) {
	for name, types := range mockCircularTypes {
		for shape, site := range mockCallShapes {
			resp := scopeScan(t, mockCircularHeader+types+"\n"+site)
			if len(resp.Sites) != 2 || resp.Sites[0].ID != resp.Sites[1].ID {
				t.Errorf("%s, %s: the two sites must share one id: %+v", name, shape, resp.Sites)
			}
			if keys := mockFunctionKeys(resp); len(keys) > 0 || len(resp.Diagnostics) > 0 {
				t.Errorf("%s, %s: got mock functions %v and diagnostics %+v", name, shape, keys, resp.Diagnostics)
			}
		}
	}
}

func TestMockCircular_RepeatedTypeIsNoLoop(t *testing.T) {
	for name, site := range map[string]string{
		"static": `createMockDataFn<string[][]>(); createMockDataFn<[Row, Row]>(); createMockDataFn<{a: Row; b?: Row}>(); getRunTypeId<[Row, Row]>();`,
		"value":  `declare const lists: string[][]; declare const rows: [Row, Row]; declare const both: {a: Row; b?: Row}; createMockDataFn(lists); createMockDataFn(rows); createMockDataFn(both); getRunTypeId(rows);`,
	} {
		resp := scopeScan(t, mockCircularHeader+"type Row = string[];\n"+site)
		for _, demanded := range resp.Sites {
			if !slices.Contains(mockFunctionKeys(resp), keyPrefixFor("mock")+demanded.ID) {
				t.Errorf("%s: %s has no mock function", name, demanded.ID)
			}
		}
	}
}

// The type arguments of a labeled `RT.tuple` loop, its value does not: it has a generated mock.
func TestMockCircular_LoopInATypeArgumentIsNoLoop(t *testing.T) {
	const labeled = mockCircularHeader + `import type {InferType} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
const labeled = RT.tuple({required: [RT.slot('size', RT.boolean())]});
`
	for shape, sites := range map[string]string{
		"static": `type T = InferType<typeof labeled>; createMockDataFn<T>(); getRunTypeId<T>();`,
		"value":  `createMockDataFn(labeled); getRunTypeId(labeled);`,
	} {
		resp := scopeScan(t, labeled+sites)
		demanded := resp.Sites[len(resp.Sites)-1].ID
		if !slices.Contains(mockFunctionKeys(resp), keyPrefixFor("mock")+demanded) || len(resp.Diagnostics) > 0 {
			t.Errorf("%s: want a mock function for %s, got %v and diagnostics %+v", shape, demanded, mockFunctionKeys(resp), resp.Diagnostics)
		}
	}
}

// TestMockCircular_ScanOrderAndDiskCache: scan order picks the flagged end of the pair, and a cached body keeps no flag.
// Checking one node's flag would ship a pair with no depth guard.
func TestMockCircular_ScanOrderAndDiskCache(t *testing.T) {
	const pair = mockCircularHeader + `type A = [n: number, b?: B]; type B = [s: string, a?: A];
declare const a: A; declare const b: B;
`
	for shape, sites := range map[string][2]string{
		"static": {`getRunTypeId<A>(); createMockDataFn<A>(); createMockDataFn<B>();`, `getRunTypeId<B>(); createMockDataFn<B>(); createMockDataFn<A>();`},
		"value":  {`getRunTypeId(a); createMockDataFn(a); createMockDataFn(b);`, `getRunTypeId(b); createMockDataFn(b); createMockDataFn(a);`},
	} {
		cacheDir := t.TempDir()
		for build, code := range sites {
			modules, diags := driftScan(t, pair+code, cacheDir, constants.EmitFunctions, 0)
			for key, source := range modules {
				if strings.HasPrefix(key, keyPrefixFor("mock")) && strings.Contains(source, "function ") {
					t.Errorf("%s, build %d: a mock function was written: %s", shape, build, source)
				}
			}
			if len(diags) > 0 {
				t.Errorf("%s, build %d: %+v", shape, build, diags)
			}
			walkCacheEntries(t, cacheDir, func(path string, _ diskcache.RTEntry) {
				if strings.HasSuffix(path, "mk.json") {
					t.Errorf("%s, build %d: %s was written", shape, build, path)
				}
			})
		}
	}
}
