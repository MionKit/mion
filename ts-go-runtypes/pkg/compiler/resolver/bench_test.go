package resolver_test

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// Micro-benchmarks for the resolver pipeline. These isolate OUR pipeline
// phases against a warm checker so `benchstat` deltas reflect Go-side changes,
// not tsgo program-construction noise.
//
// Run:  go test ./pkg/compiler/resolver -bench=. -benchmem -run='^$' -count=10
// Compare: benchstat old.txt new.txt
//
// Stationarity: every iteration that mutates resolver state first restores
// a fixed starting point (SetProgram resets sites/scannedFiles and clears
// the pointer cache; Cache().Clear() additionally drops the structural
// table + hash dicts). Dump-based render benchmarks are stationary as-is.

const benchAtomicTS = `import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
export const a = createValidateFn<string>();
export const b = createValidateFn<number>();
export const c = createValidateFn<boolean>();
export const d = getRunTypeId<string[]>();
`

const benchObjectTS = `import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
interface Address {street: string; city: string; zip?: string}
interface User {
  id: number;
  name: string;
  email: string;
  active: boolean;
  tags: string[];
  address: Address;
  friends: User[];
  createdAt: Date;
  meta: {[key: string]: string};
}
export const v = createValidateFn<User>();
export const e = createGetValidationErrorsFn<User>();
export const enc = createJsonEncoderFn<User>();
export const dec = createJsonDecoderFn<User>();
`

const benchUnionTS = `import {createValidateFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
type Shape = {kind: 'circle'; radius: number} | {kind: 'square'; size: number} | {kind: 'rect'; w: number; h: number};
type Mixed = string | number | Date | {a: string} | string[];
export const v = createValidateFn<Shape>();
export const je = createJsonEncoderFn<Shape>();
export const jd = createJsonDecoderFn<Shape>();
export const me = createJsonEncoderFn<Mixed>();
export const md = createJsonDecoderFn<Mixed>();
`

// benchLargeTS is a generated 48-property object (mixed kinds, nested
// blocks, arrays, optionals, a union and a Date per block) that stresses
// projection, structural-id text building, and the per-family walkers.
var benchLargeTS = func() string {
	var sb strings.Builder
	sb.WriteString("import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';\n")
	sb.WriteString("interface Big {\n")
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&sb, "  s%d: string; n%d: number; o%d?: {a: string; b: number[]; c: 'x' | 'y' | %d}; d%d: Date;\n", i, i, i, i, i)
	}
	sb.WriteString("}\n")
	sb.WriteString("export const v = createValidateFn<Big>();\n")
	sb.WriteString("export const e = createGetValidationErrorsFn<Big>();\n")
	sb.WriteString("export const enc = createJsonEncoderFn<Big>();\n")
	sb.WriteString("export const dec = createJsonDecoderFn<Big>();\n")
	return sb.String()
}()

var benchFixtures = []struct {
	name string
	code string
}{
	{"atomic", benchAtomicTS},
	{"object", benchObjectTS},
	{"union", benchUnionTS},
	{"large", benchLargeTS},
}

func benchScanRequest(files []string, includeEntryModules bool) protocol.Request {
	return protocol.Request{Op: protocol.OpScanFiles, Files: files, IncludeEntryModules: includeEntryModules}
}

// BenchmarkScan_ColdCache measures the full our-side pipeline per scan —
// AST walk, marker detection, structural-id computation, projection,
// purefn extraction, response prep — with a warm checker and a cold
// resolver cache. No cache sources requested (the Vite transform shape).
func BenchmarkScan_ColdCache(b *testing.B) {
	for _, fixture := range benchFixtures {
		b.Run(fixture.name, func(b *testing.B) {
			r := setupInline(b, map[string]string{"a.ts": fixture.code})
			prog := r.Program
			files := []string{"a.ts"}
			if resp := r.Dispatch(benchScanRequest(files, false)); resp.Error != "" {
				b.Fatalf("warmup scan: %s", resp.Error)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := r.SetProgram(prog); err != nil {
					b.Fatalf("SetProgram: %v", err)
				}
				r.Cache().Clear()
				if resp := r.Dispatch(benchScanRequest(files, false)); resp.Error != "" {
					b.Fatalf("scan: %s", resp.Error)
				}
			}
		})
	}
}

// BenchmarkScan_WarmCache is BenchmarkScan_ColdCache with the structural
// table kept — every AssignID recomputes the structural id (the pointer
// cache is dropped by SetProgram) but hits byStructural, so projection
// and hash-dict work are excluded. The delta against ColdCache isolates
// projection + dict cost.
func BenchmarkScan_WarmCache(b *testing.B) {
	for _, fixture := range benchFixtures {
		b.Run(fixture.name, func(b *testing.B) {
			r := setupInline(b, map[string]string{"a.ts": fixture.code})
			prog := r.Program
			files := []string{"a.ts"}
			if resp := r.Dispatch(benchScanRequest(files, false)); resp.Error != "" {
				b.Fatalf("warmup scan: %s", resp.Error)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := r.SetProgram(prog); err != nil {
					b.Fatalf("SetProgram: %v", err)
				}
				if resp := r.Dispatch(benchScanRequest(files, false)); resp.Error != "" {
					b.Fatalf("scan: %s", resp.Error)
				}
			}
		})
	}
}

// BenchmarkRender measures the dump-driven cache renders over a session holding all bench fixtures, every family
// per op. `all` times the plain dump. `validate` runs the same op with metrics on and adds the validate families'
// collect time (validate-ms/op) beside every family's (families-ms/op). Both report peak-live-B/op (peakLiveDelta).
// Stationary: the session is scanned once, renders are pure reads.
func BenchmarkRender(b *testing.B) {
	sources := map[string]string{
		"object.ts": benchObjectTS,
		"union.ts":  benchUnionTS,
		"large.ts":  benchLargeTS,
	}
	setup := func(b *testing.B, req protocol.Request) *resolver.Session {
		r := setupInline(b, sources)
		if resp := r.Dispatch(benchScanRequest([]string{"object.ts", "union.ts", "large.ts"}, false)); resp.Error != "" {
			b.Fatalf("warmup scan: %s", resp.Error)
		}
		if resp := r.Dispatch(req); resp.Error != "" {
			b.Fatalf("warmup dump: %s", resp.Error)
		}
		return r
	}
	dump := func(b *testing.B, r *resolver.Session, req protocol.Request) protocol.Response {
		resp := r.Dispatch(req)
		if resp.Error != "" {
			b.Fatalf("dump: %s", resp.Error)
		}
		return resp
	}
	b.Run("all", func(b *testing.B) {
		req := protocol.Request{Op: protocol.OpDump}
		r := setup(b, req)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			dump(b, r, req)
		}
		b.StopTimer()
		b.ReportMetric(float64(peakLiveDelta(func() { dump(b, r, req) })), "peak-live-B/op")
	})
	b.Run("validate", func(b *testing.B) {
		req := protocol.Request{Op: protocol.OpDump, IncludeMetrics: true}
		r := setup(b, req)
		var validateMs, familiesMs float64
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			renderMs := dump(b, r, req).Metrics.RenderMs
			for _, spec := range typefunctions.Families {
				familiesMs += renderMs[spec.Key]
			}
			validateMs += renderMs["validate"] + renderMs["validateStrict"] + renderMs["validateUnionKeys"]
		}
		b.StopTimer()
		b.ReportMetric(validateMs/float64(b.N), "validate-ms/op")
		b.ReportMetric(familiesMs/float64(b.N), "families-ms/op")
		b.ReportMetric(float64(peakLiveDelta(func() { dump(b, r, req) })), "peak-live-B/op")
	})
}

// peakLiveOps is how many ops peakLiveDelta takes the max over.
const peakLiveOps = 5

// peakLiveDelta is the largest live heap a GC cycle marked during op, minus the live heap before it, over peakLiveOps
// runs. GC percent 1 puts many cycles inside one op; a cleanup on a sentinel, re-armed each cycle, reads the live
// heap per cycle. Resolution is one cycle, about 1% of the live heap: a smaller peak can read as 0.
func peakLiveDelta(op func()) uint64 {
	defer debug.SetGCPercent(debug.SetGCPercent(1))
	var peak uint64
	for range peakLiveOps {
		runtime.GC()
		before := readLiveHeap()
		var opPeak atomic.Uint64
		var running atomic.Bool
		running.Store(true)
		armLiveHeapProbe(&running, &opPeak)
		op()
		running.Store(false)
		if live := opPeak.Load(); live > before && live-before > peak {
			peak = live - before
		}
	}
	return peak
}

// liveHeapSentinel holds a pointer so the tiny allocator never batches it, which could delay its cleanup.
type liveHeapSentinel struct {
	next *liveHeapSentinel
	_    [16]byte
}

// armLiveHeapProbe reads the live heap once the next GC cycle frees a fresh sentinel, then re-arms while running.
func armLiveHeapProbe(running *atomic.Bool, peak *atomic.Uint64) {
	runtime.AddCleanup(new(liveHeapSentinel), func(struct{}) {
		if !running.Load() {
			return
		}
		live := readLiveHeap()
		for {
			seen := peak.Load()
			if live <= seen || peak.CompareAndSwap(seen, live) {
				break
			}
		}
		armLiveHeapProbe(running, peak)
	}, struct{}{})
}

func readLiveHeap() uint64 {
	sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(sample)
	return sample[0].Value.Uint64()
}

// BenchmarkScanWithCaches measures the scanFiles-with-cache-sources shape
// the bench harness and tests drive (scan + scoped projection + per-family
// renders in one dispatch), per fixture, all families.
func BenchmarkScanWithCaches(b *testing.B) {
	for _, fixture := range benchFixtures {
		b.Run(fixture.name, func(b *testing.B) {
			r := setupInline(b, map[string]string{"a.ts": fixture.code})
			prog := r.Program
			files := []string{"a.ts"}
			if resp := r.Dispatch(benchScanRequest(files, true)); resp.Error != "" {
				b.Fatalf("warmup scan: %s", resp.Error)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := r.SetProgram(prog); err != nil {
					b.Fatalf("SetProgram: %v", err)
				}
				r.Cache().Clear()
				if resp := r.Dispatch(benchScanRequest(files, true)); resp.Error != "" {
					b.Fatalf("scan: %s", resp.Error)
				}
			}
		})
	}
}

// benchMultiFileSources builds n files from the object template with
// per-file-unique type names, so structural dedup cannot collapse the
// cross-file checker work the parallel scan distributes across the pool.
func benchMultiFileSources(n int) (map[string]string, []string) {
	sources := make(map[string]string, n)
	files := make([]string, 0, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("f%02d.ts", i)
		var sb strings.Builder
		sb.WriteString("import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';\n")
		fmt.Fprintf(&sb, "interface Address%d {street: string; city: string; zip?: string}\n", i)
		fmt.Fprintf(&sb, "interface User%d {\n", i)
		fmt.Fprintf(&sb, "  id: number;\n  name: string;\n  email: string;\n  active: boolean;\n")
		fmt.Fprintf(&sb, "  tags: string[];\n  address: Address%d;\n  friends: User%d[];\n", i, i)
		fmt.Fprintf(&sb, "  createdAt: Date;\n  meta: {[key: string]: string};\n  choice: 'a%d' | 'b%d' | number;\n}\n", i, i)
		fmt.Fprintf(&sb, "export const v%d = createValidateFn<User%d>();\n", i, i)
		fmt.Fprintf(&sb, "export const e%d = createGetValidationErrorsFn<User%d>();\n", i, i)
		fmt.Fprintf(&sb, "export const enc%d = createJsonEncoderFn<User%d>();\n", i, i)
		fmt.Fprintf(&sb, "export const dec%d = createJsonDecoderFn<User%d>();\n", i, i)
		sources[name] = sb.String()
		files = append(files, name)
	}
	return sources, files
}

// BenchmarkScanMultiFile measures one multi-file scanFiles dispatch (no
// cache sources — the rewrite-pipeline shape) in three configurations:
// serialST (single-threaded program — the historical bench baseline),
// serialMT (4-checker pool, parallel disabled — isolates pool/program
// cost), and parallelMT (4-checker pool, parallel scan on — the shipped
// default). Cold resolver cache per iteration, warm checkers, mirroring
// BenchmarkScan_ColdCache.
func BenchmarkScanMultiFile(b *testing.B) {
	modes := []struct {
		name   string
		mutate func(*program.Options, *resolver.Options)
	}{
		{"serialST", func(programOpts *program.Options, resolverOpts *resolver.Options) {
			programOpts.SingleThreaded = true
			resolverOpts.SingleThreaded = true
		}},
		{"serialMT", func(_ *program.Options, resolverOpts *resolver.Options) {
			resolverOpts.DisableParallelScan = true
			resolverOpts.DisableParallelRender = true
		}},
		{"parallelMT", nil},
	}
	for _, fileCount := range []int{8, 16} {
		sources, files := benchMultiFileSources(fileCount)
		for _, mode := range modes {
			b.Run(fmt.Sprintf("files%d/%s", fileCount, mode.name), func(b *testing.B) {
				r := setupInlineWith(b, sources, mode.mutate)
				prog := r.Program
				if resp := r.Dispatch(benchScanRequest(files, false)); resp.Error != "" {
					b.Fatalf("warmup scan: %s", resp.Error)
				}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if err := r.SetProgram(prog); err != nil {
						b.Fatalf("SetProgram: %v", err)
					}
					r.Cache().Clear()
					if resp := r.Dispatch(benchScanRequest(files, false)); resp.Error != "" {
						b.Fatalf("scan: %s", resp.Error)
					}
				}
			})
		}
	}
}

// BenchmarkRenderParallel is BenchmarkRender with the render fan-out on
// (scan stays serial so the fan-out is the only variable). Compare against
// BenchmarkRender's matching variants to size the render-track win.
func BenchmarkRenderParallel(b *testing.B) {
	sources := map[string]string{
		"object.ts": benchObjectTS,
		"union.ts":  benchUnionTS,
		"large.ts":  benchLargeTS,
	}
	b.Run("all", func(b *testing.B) {
		r := setupInlineWith(b, sources, func(_ *program.Options, resolverOpts *resolver.Options) {
			resolverOpts.DisableParallelScan = true
		})
		if resp := r.Dispatch(benchScanRequest([]string{"object.ts", "union.ts", "large.ts"}, false)); resp.Error != "" {
			b.Fatalf("warmup scan: %s", resp.Error)
		}
		req := protocol.Request{Op: protocol.OpDump}
		if resp := r.Dispatch(req); resp.Error != "" {
			b.Fatalf("warmup dump: %s", resp.Error)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if resp := r.Dispatch(req); resp.Error != "" {
				b.Fatalf("dump: %s", resp.Error)
			}
		}
	})
}
