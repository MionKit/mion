package resolver_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const mockCircularHeader = `import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
`

var mockCallShapes = map[string]string{
	"static": `createMockDataFn<T>(); getRunTypeId<T>();`,
	"value":  `declare const value: T; createMockDataFn(value); getRunTypeId(value);`,
}

var mockEnterKey = "pf/" + strings.Replace(purefnids.MockEnter, ":", "/", 1)

// Each `T` reaches a loop.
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

// mockCircularNoLoop: the only loop runs through a method, which a mock leaves out with a note.
var mockCircularNoLoop = map[string]string{
	"method":           `interface T {clone(): T; name: string}`,
	"type argument":    `interface Box<Item> {size: number; take(value: Item): void} interface T {box: Box<T>}`,
	"parent interface": `interface Base {make(): T; name: string} interface T extends Base {extra: boolean}`,
}

func diagnosticCodes(resp protocol.Response) (codes []string) {
	for _, diagnostic := range resp.Diagnostics {
		codes = append(codes, diagnostic.Code)
	}
	return codes
}

func TestMockCircular_Generated(t *testing.T) {
	for _, group := range []struct {
		types map[string]string
		loops bool
		notes []string
	}{{mockCircularTypes, true, nil}, {mockCircularNoLoop, false, []string{diagnostics.CodeMKMethodDropped}}} {
		for name, types := range group.types {
			for shape, site := range mockCallShapes {
				resp := scopeScan(t, mockCircularHeader+types+"\n"+site)
				if len(resp.Sites) != 2 || resp.Sites[0].ID != resp.Sites[1].ID {
					t.Errorf("%s, %s: the two sites must share one id: %+v", name, shape, resp.Sites)
				}
				if !slices.Contains(mockFunctionKeys(resp), keyPrefixFor("mock")+resp.Sites[0].ID) || !slices.Equal(diagnosticCodes(resp), group.notes) {
					t.Errorf("%s, %s: got mock functions %v and diagnostics %+v", name, shape, mockFunctionKeys(resp), resp.Diagnostics)
				}
				if _, got := resp.EntryModules[mockEnterKey]; got != group.loops {
					t.Errorf("%s, %s: counts visits = %v, want %v", name, shape, got, group.loops)
				}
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

// The type arguments of a labeled `RT.tuple` loop, its value does not: it has a mock.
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

// TestMockCircular_ScanOrderAndDiskCache: both ends of the pair count their visits, whichever the scan meets first.
func TestMockCircular_ScanOrderAndDiskCache(t *testing.T) {
	const pair = mockCircularHeader + `type A = [n: number, b?: B]; type B = [s: string, a?: A];
declare const a: A; declare const b: B;
`
	for shape, sites := range map[string][2]string{
		"static": {`getRunTypeId<A>(); createMockDataFn<A>(); createMockDataFn<B>();`, `getRunTypeId<B>(); createMockDataFn<B>(); createMockDataFn<A>();`},
		"value":  {`getRunTypeId(a); createMockDataFn(a); createMockDataFn(b);`, `getRunTypeId(b); createMockDataFn(b); createMockDataFn(a);`},
	} {
		cacheDir := t.TempDir()
		var builds [3]map[string]string
		for build, code := range []string{sites[0], sites[1], sites[1]} {
			dir := cacheDir
			if build == 2 {
				dir = t.TempDir()
			}
			modules, diags := driftScan(t, pair+code, dir, constants.EmitFunctions, 0)
			if len(diags) > 0 {
				t.Errorf("%s, build %d: %+v", shape, build, diags)
			}
			builds[build] = map[string]string{}
			for key, source := range modules {
				if strings.HasPrefix(key, keyPrefixFor("mock")) && strings.Contains(source, "function ") {
					builds[build][key] = source
				}
			}
			if _, enters := modules[mockEnterKey]; !enters || len(builds[build]) != 2 {
				t.Errorf("%s, build %d: %d mock functions, want 2 that count their visits", shape, build, len(builds[build]))
			}
			if build == 0 {
				saved := 0
				walkCacheEntries(t, cacheDir, func(path string, _ diskcache.RTEntry) {
					if strings.HasSuffix(path, "mk.json") {
						saved++
					}
				})
				if saved < 2 {
					t.Errorf("%s: %d saved mocks, so the second build reads no cache", shape, saved)
				}
			}
		}
		if !maps.Equal(builds[0], builds[1]) || !maps.Equal(builds[1], builds[2]) {
			t.Errorf("%s: scan order or the cache changed the text: %v", shape, builds)
		}
	}
}
