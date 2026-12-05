package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// scanTupleRest scans one file in a fixedTuples mode and returns its marker-tuple-rest-not-last diagnostics and site count.
func scanTupleRest(t *testing.T, source string, fixedTuples bool) ([]diagnostics.Diagnostic, int) {
	t.Helper()
	r := setupInlineWith(t, map[string]string{"a.ts": source}, func(_ *program.Options, resolverOpts *resolver.Options) {
		resolverOpts.FixedTuples = fixedTuples
	})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	var found []diagnostics.Diagnostic
	for _, diagnostic := range resp.Diagnostics {
		if diagnostic.Code == diagnostics.CodeMarkerTupleRestNotLast {
			found = append(found, diagnostic)
		}
	}
	return found, len(resp.Sites)
}

// requireTupleRestRefused: refused with fixedTuples on, built as before with it off.
func requireTupleRestRefused(t *testing.T, source, wantType string) {
	t.Helper()
	if found, sites := scanTupleRest(t, source, false); len(found) != 0 || sites == 0 {
		t.Fatalf("without fixedTuples a rest anywhere builds, got %+v and %d sites", found, sites)
	}
	found, sites := scanTupleRest(t, source, true)
	if len(found) != 1 {
		t.Fatalf("expected one marker-tuple-rest-not-last, got %+v", found)
	}
	if found[0].Severity != diagnostics.SeverityError {
		t.Fatalf("marker-tuple-rest-not-last must be an error, got %d", found[0].Severity)
	}
	if len(found[0].Args) != 1 || found[0].Args[0] != wantType {
		t.Fatalf("must name the tuple %q, got %v", wantType, found[0].Args)
	}
	if sites != 0 {
		t.Fatalf("no function may be built for a refused tuple, got %d sites", sites)
	}
}

func TestScan_TupleRestNotLast_LeadingStatic(t *testing.T) {
	requireTupleRestRefused(t, `import {createValidateFn} from '@mionjs/run-types';
export const isLead = createValidateFn<[...string[], number]>();
`, "[...string[], number]")
}

func TestScan_TupleRestNotLast_LeadingValue(t *testing.T) {
	requireTupleRestRefused(t, `import {createValidateFn} from '@mionjs/run-types';
declare const lead: [...string[], number];
export const isLead = createValidateFn(lead);
`, "[...string[], number]")
}

func TestScan_TupleRestNotLast_MiddleNestedStatic(t *testing.T) {
	requireTupleRestRefused(t, `import {createJsonEncoderFn} from '@mionjs/run-types';
type Round = {scores: Array<[boolean, ...string[], number]>};
export const encode = createJsonEncoderFn<Round>({strategy: 'compact'});
`, "[boolean, ...string[], number]")
}

func TestScan_TupleRestNotLast_MiddleNestedValue(t *testing.T) {
	requireTupleRestRefused(t, `import {createJsonEncoderFn} from '@mionjs/run-types';
type Round = {scores: Array<[boolean, ...string[], number]>};
declare const round: Round;
export const encode = createJsonEncoderFn(round, {strategy: 'compact'});
`, "[boolean, ...string[], number]")
}

func requireTupleRestAccepted(t *testing.T, source string) {
	t.Helper()
	for _, fixedTuples := range []bool{false, true} {
		if found, sites := scanTupleRest(t, source, fixedTuples); len(found) != 0 || sites != 1 {
			t.Fatalf("fixedTuples %v: a trailing rest must build, got %+v and %d sites", fixedTuples, found, sites)
		}
	}
}

// A rest written last, alone or after optional items, stays legal.
func TestScan_TupleRestLast_AcceptedStatic(t *testing.T) {
	requireTupleRestAccepted(t, `import {createValidateFn} from '@mionjs/run-types';
export const isTrailing = createValidateFn<{a: [string, ...number[]]; b: [string, boolean?, ...number[]]; c: string[]}>();
`)
}

func TestScan_TupleRestLast_AcceptedValue(t *testing.T) {
	requireTupleRestAccepted(t, `import {createValidateFn} from '@mionjs/run-types';
declare const trailing: {a: [string, ...number[]]; b: [string, boolean?, ...number[]]; c: string[]};
export const isTrailing = createValidateFn(trailing);
`)
}

// The multi-slot path a route wrapper takes: the handler's params tuple is refused, its type written out.
func TestScan_TupleRestNotLast_HandlerParamsStatic(t *testing.T) {
	requireTupleRestRefused(t, `import type {InjectTypeFnArgs} from '@mionjs/run-types';
type Handler = (ctx: unknown, ...rest: any[]) => unknown;
function route<H extends Handler>(handler: H, fns?: InjectTypeFnArgs<Parameters<H>, 'isType'>) {
  return {handler, fns};
}
type Tail = (ctx: unknown, ...items: [...string[], number]) => number;
export const tail = route<Tail>((ctx, ...items) => items.length);
`, "[ctx: unknown, ...string[], number]")
}

// The value shape: the handler's type is inferred from the function passed.
func TestScan_TupleRestNotLast_HandlerParamsValue(t *testing.T) {
	requireTupleRestRefused(t, `import type {InjectTypeFnArgs} from '@mionjs/run-types';
type Handler = (ctx: unknown, ...rest: any[]) => unknown;
function route<H extends Handler>(handler: H, fns?: InjectTypeFnArgs<Parameters<H>, 'isType'>) {
  return {handler, fns};
}
export const tail = route((ctx: unknown, ...items: [...string[], number]) => items.length);
`, "[ctx: unknown, ...string[], number]")
}
