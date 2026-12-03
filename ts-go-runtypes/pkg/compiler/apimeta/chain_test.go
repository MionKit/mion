package apimeta

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

const chainPrelude = `import {createMionRouter} from '@mionjs/router';
import {RpcError} from '@mionjs/core';
import type {CallContext} from '@mionjs/router';
type Ctx = CallContext<{a: 1}>;
declare class Req { url: string }
declare class Res { end(): void }
class NotFound extends RpcError<'not-found'> {}
const mion = createMionRouter();
`

// walkRoutes walks the ChainApi of the one `initRoutes` call in a.ts, written after chainPrelude.
func walkRoutes(t *testing.T, routes string) (*ChainLevel, string) {
	t.Helper()
	overlay := setupOverlay(t, map[string]string{
		"router.d.ts": testfixtures.RouterChainDTS,
		"a.ts":        chainPrelude + "mion.initRoutes(" + routes + ");\n",
	})
	files := sourceFiles(overlay)
	calls := RouterCalls(overlay.typeChecker, overlay.markerOpts, files["a.ts"], InitRoutesName)
	if len(calls) != 1 {
		t.Fatalf("expected one initRoutes call, got %d", len(calls))
	}
	carrier := ChainParam(overlay.typeChecker, calls[0])
	if carrier == nil {
		t.Fatalf("no chain carrier")
	}
	return WalkChain(overlay.typeChecker, carrier.Routes)
}

func mustWalk(t *testing.T, routes string) map[string]*ChainMember {
	t.Helper()
	level, problem := walkRoutes(t, routes)
	if problem != "" {
		t.Fatalf("WalkChain: %s", problem)
	}
	members := map[string]*ChainMember{}
	var collect func(level *ChainLevel)
	collect = func(level *ChainLevel) {
		for _, entry := range level.Entries {
			if entry.Group != nil {
				collect(entry.Group)
				continue
			}
			members[strings.Join(append(append([]string{}, level.Pointer...), entry.Key), "/")] = entry.Member
		}
	}
	collect(level)
	return members
}

// One member per handler kind plus a group: the walk's switch must give each its own arm.
var chainKindCases = map[chainEntryKind]string{
	chainEntryRoute:             "{type: 1 as const, handler: (ctx: Ctx): number => 1}",
	chainEntryMiddleware:        "{type: 2 as const, handler: (ctx: Ctx): void => {}}",
	chainEntryHeadersMiddleware: "{type: 3 as const, handler: (ctx: Ctx, h: {authorization: string}): void => {}}",
	chainEntryRawMiddleware:     "{type: 4 as const, handler: (ctx: Ctx): void => {}}",
	chainEntryGroup:             "{leaf: {type: 1 as const, handler: (ctx: Ctx): number => 1}}",
}

func TestWalkChain_EveryEntryKindHasAnArm(t *testing.T) {
	for kind := chainEntryRefused + 1; kind <= chainEntryGroup; kind++ {
		source, ok := chainKindCases[kind]
		if !ok {
			t.Errorf("entry kind %d has no case", kind)
			continue
		}
		level, problem := walkRoutes(t, "{x: "+source+"}")
		if problem != "" {
			t.Errorf("kind %d: %s", kind, problem)
			continue
		}
		entry := level.Entries[0]
		switch kind {
		case chainEntryGroup:
			if entry.Group == nil || len(entry.Group.Entries) != 1 || strings.Join(entry.Group.Pointer, "/") != "x" {
				t.Errorf("group: %+v", entry)
			}
		default:
			if entry.Member == nil || entry.Member.Type != int(kind) {
				t.Errorf("kind %d read as %+v", kind, entry.Member)
			}
		}
	}
	if _, problem := walkRoutes(t, "{x: {type: 9 as const, handler: (ctx: Ctx): void => {}}}"); !strings.Contains(problem, "neither a route, a middleware nor a group") {
		t.Errorf("an unknown kind must be refused: %q", problem)
	}
}

func TestWalkChain_HandlerParamsCountsTheContext(t *testing.T) {
	members := mustWalk(t, `{
  none: {type: 1 as const, handler: (): number => 1},
  ctx: {type: 1 as const, handler: (ctx: Ctx): number => 1},
  two: {type: 1 as const, handler: (ctx: Ctx, a: number, b: string): number => a},
  rest: {type: 1 as const, handler: (ctx: Ctx, ...ids: number[]): number => 1},
  head: {type: 3 as const, handler: (ctx: Ctx, h: {authorization: string}, a: number): void => {}},
  raw1: {type: 4 as const, handler: (ctx: Ctx): void => {}},
  raw2: {type: 4 as const, handler: (ctx: Ctx, req: Req): void => {}},
  raw3: {type: 4 as const, handler: (ctx: Ctx, req: Req, res: Res): void => {}},
  raw4: {type: 4 as const, handler: (ctx: Ctx, req: Req, res: Res, opts: object): void => {}},
}`)
	want := map[string]int{"none": 0, "ctx": 1, "two": 3, "rest": 2, "head": 3, "raw1": 1, "raw2": 2, "raw3": 3, "raw4": 4}
	for id, count := range want {
		if got := members[id].HandlerParams; got != count {
			t.Errorf("%s: handlerParams %d, want %d", id, got, count)
		}
	}
}

func TestWalkChain_ReturnsErrorReadsTheAwaitedReturnType(t *testing.T) {
	members := mustWalk(t, `{
  rpc: {type: 1 as const, handler: (ctx: Ctx): RpcError<'x'> => new RpcError()},
  subclass: {type: 1 as const, handler: (ctx: Ctx): NotFound => new NotFound()},
  union: {type: 1 as const, handler: (ctx: Ctx): number | RpcError<'x'> => 1},
  promised: {type: 1 as const, handler: async (ctx: Ctx): Promise<RpcError<'x'> | void> => {}},
  plain: {type: 1 as const, handler: (ctx: Ctx): Error | number => 1},
  data: {type: 1 as const, handler: (ctx: Ctx): number => 1},
  nothing: {type: 2 as const, handler: (ctx: Ctx): void => {}},
  rawError: {type: 4 as const, handler: (ctx: Ctx): RpcError<'x'> | void => {}},
  rawVoid: {type: 4 as const, handler: (ctx: Ctx): void => {}},
}`)
	for id, want := range map[string]bool{"rpc": true, "subclass": true, "union": true, "promised": true, "plain": true, "data": false, "nothing": false, "rawError": true, "rawVoid": false} {
		if got := members[id].ReturnsError; got != want {
			t.Errorf("%s: returnsError %v, want %v", id, got, want)
		}
	}
}

func TestWalkChain_LooseListsOnlyTheSlotsWithNoTypeId(t *testing.T) {
	members := mustWalk(t, `{
  reqAny: {type: 4 as const, handler: (ctx: Ctx, req: any): void => {}},
  resUnknown: {type: 4 as const, handler: (ctx: Ctx, req: Req, res: unknown): void => {}},
  inferred: {type: 4 as const, handler: (ctx: Ctx, req): void => {}},
  ctxAny: {type: 1 as const, handler: (ctx: CallContext<any>): number => 1},
  ctxUnknownShared: {type: 1 as const, handler: (ctx: CallContext<unknown>): number => 1},
  paramUnknown: {type: 1 as const, handler: (ctx: Ctx, value: unknown): number => 1},
  typed: {type: 4 as const, handler: (ctx: Ctx, req: Req, res: Res): void => {}},
  short: {type: 4 as const, handler: (ctx: Ctx): void => {}},
}`)
	slots := func(id string) string {
		var out []string
		for _, slot := range members[id].Loose {
			out = append(out, slot.Slot)
		}
		return strings.Join(out, ",")
	}
	for id, want := range map[string]string{"reqAny": "rawRequest", "resUnknown": "rawResponse", "inferred": "rawRequest", "ctxAny": "context", "ctxUnknownShared": "context", "paramUnknown": "", "typed": "", "short": ""} {
		if got := slots(id); got != want {
			t.Errorf("%s: loose %q, want %q", id, got, want)
		}
	}
	verdicts := map[string][2]string{
		"reqAny": {RawParamLoose, RawParamNone}, "resUnknown": {RawParamClass, RawParamLoose},
		"typed": {RawParamClass, RawParamClass}, "short": {RawParamNone, RawParamNone},
	}
	for id, want := range verdicts {
		if got := [2]string{members[id].RawRequestType, members[id].RawResponseType}; got != want {
			t.Errorf("%s: raw verdicts %v, want %v", id, got, want)
		}
	}
	if members["typed"].Params != nil || members["typed"].Return != nil {
		t.Errorf("a raw member has no params or return type")
	}
}

func TestWalkChain_RawOptionsAndAsyncByType(t *testing.T) {
	members := mustWalk(t, `{
  always: {type: 4 as const, handler: (ctx: Ctx): void => {}, options: {alwaysRun: true as const}},
  widened: {type: 4 as const, handler: (ctx: Ctx): void => {}, options: {alwaysRun: Math.random() > 1}},
  lazy: {type: 4 as const, handler: async (ctx: Ctx): Promise<void> => {}},
  promised: {type: 4 as const, handler: (ctx: Ctx): Promise<void> => Promise.resolve()},
  sync: {type: 4 as const, handler: (ctx: Ctx): void => {}},
}`)
	if members["always"].Options["alwaysRun"] != true {
		t.Errorf("literal alwaysRun: %v", members["always"].Options)
	}
	if got := strings.Join(members["widened"].WidenedOptions, ","); got != "alwaysRun" {
		t.Errorf("widened alwaysRun: %q", got)
	}
	if !members["lazy"].IsAsync || !members["promised"].IsAsync || members["sync"].IsAsync {
		t.Errorf("isAsync: lazy %v promised %v sync %v", members["lazy"].IsAsync, members["promised"].IsAsync, members["sync"].IsAsync)
	}
}

func TestSharedLoose_ReadsOneLevel(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{"a.ts": `export declare const loose: any;
export declare const looseMember: {user: unknown; id: number};
export declare const typed: {user: {name: string}};
`})
	files := sourceFiles(overlay)
	for _, statement := range files["a.ts"].Statements.Nodes {
		declaration := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes[0]
		name := declaration.Name().Text()
		got := SharedLoose(overlay.typeChecker, overlay.typeChecker.GetTypeAtLocation(declaration.Name()))
		if got != (name != "typed") {
			t.Errorf("%s: sharedLoose %v", name, got)
		}
	}
}

func TestChainParam_IsTheChainTypesParameterNotARoutesObjectOfTheSameShape(t *testing.T) {
	members := mustWalk(t, `{
  routes: {a: {type: 1 as const, handler: (ctx: Ctx): number => 1}},
  router: {b: {type: 1 as const, handler: (ctx: Ctx): number => 1}},
}`)
	if members["routes/a"] == nil || members["router/b"] == nil || len(members) != 2 {
		t.Errorf("members %v", members)
	}
}
