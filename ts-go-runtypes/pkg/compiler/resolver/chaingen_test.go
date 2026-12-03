package resolver_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// chainServer is the fixture router: a raw middleware, a private and a public middleware around a group.
const chainServer = `import {createMionRouter, addStartMiddlewares, addEndMiddlewares} from '@mionjs/router';
import {RpcError} from '@mionjs/core';
import type {CallContext} from '@mionjs/router';
const mion = createMionRouter();
const rateLimit = {type: 4 as const, handler: (ctx: CallContext<{a: 1}>, req: Request): void => {}, options: {alwaysRun: true as const}};
addStartMiddlewares({rateLimit});
addEndMiddlewares({accessLog: {type: 2 as const, handler: (ctx: CallContext<{a: 1}>): void => {}}});
const shared = {
  auth: {type: 2 as const, handler: async (ctx: CallContext<{a: 1}>, token: string): Promise<RpcError<'denied'> | void> => {}},
};
export const api = mion.initRoutes({
  ...shared,
  users: {
    getById: {type: 1 as const, handler: (ctx: CallContext<{a: 1}>, id: number): {id: number} => ({id})},
    audit: {type: 2 as const, handler: (ctx: CallContext<{a: 1}>): void => {}},
  },
  raw: {type: 4 as const, handler: (ctx: CallContext<{a: 1}>, req: any, resp: unknown) => {}},
});
`

func chainSources(server string) map[string]string {
	return map[string]string{"router.d.ts": testfixtures.RouterChainDTS, "server.ts": server}
}

// generateChain runs a static server build and returns chain.json (nil when absent) plus the static-chain-* diagnostics.
func generateChain(t *testing.T, sources map[string]string) (*resolver.ChainFile, []diagnostics.Diagnostic) {
	t.Helper()
	return generateChainIn(t, sources, constants.EmitStatic)
}

// generateChainIn is generateChain in the given emit mode, empty for the default.
func generateChainIn(t *testing.T, sources map[string]string, mode constants.EmitMode) (*resolver.ChainFile, []diagnostics.Diagnostic) {
	t.Helper()
	genDir := t.TempDir()
	session := setupChain(t, sources, genDir, mode)
	gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	var diags []diagnostics.Diagnostic
	for _, diag := range gen.Diagnostics {
		if strings.HasPrefix(diag.Code, "static-chain-") {
			diags = append(diags, diag)
		}
	}
	text, err := os.ReadFile(filepath.Join(genDir, constants.ApiModuleDir, constants.ApiChainFile))
	if os.IsNotExist(err) {
		return nil, diags
	}
	if err != nil {
		t.Fatal(err)
	}
	file := &resolver.ChainFile{}
	if err := json.Unmarshal(text, file); err != nil {
		t.Fatalf("chain.json: %v\n%s", err, text)
	}
	return file, diags
}

// setupChain is setupApi in the given emit mode.
func setupChain(t *testing.T, sources map[string]string, genDir string, mode constants.EmitMode) *resolver.Session {
	t.Helper()
	return setupInlineWith(t, sources, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.GenDir = genDir
		resolverOpts.TransformRelative = true
		resolverOpts.EmitMode = mode
	})
}

// unreadableChainServer raises each static-chain-* code once.
const unreadableChainServer = chainHead + `declare const always: boolean;
declare const first: boolean;
declare function make(): {m: {type: 2; handler: (ctx: CallContext<{a: 1}>) => void}};
declare const loose: any;
addStartMiddlewares({s: {type: 4 as const, handler: (ctx: CallContext<{a: 1}>): void => {}}}, first);
mion.initRoutes({g: make(), m: {type: 2 as const, handler: (ctx: CallContext<{a: 1}>): void => {}, options: {alwaysRun: always}}});
mion.initRoutes(loose);
`

var staticChainCodes = []string{diagnostics.CodeStaticChainRoutesUnreadable, diagnostics.CodeStaticChainOrderUnproven, diagnostics.CodeStaticChainGlobalMiddlewaresUnproven, diagnostics.CodeStaticChainOptionWidened}

// Only a static build reports the static-chain-* codes; every build writes the same chain.json, apart from the
// params ids: a static build names its own params twin.
func TestChainGen_OnlyAStaticBuildReportsTheCodes(t *testing.T) {
	var chains []string
	for _, mode := range []constants.EmitMode{"", constants.EmitStatic} {
		file, diags := generateChainIn(t, chainSources(unreadableChainServer), mode)
		raised := map[string]bool{}
		for _, diag := range diags {
			raised[diag.Code] = true
		}
		for _, code := range staticChainCodes {
			if raised[code] != (mode == constants.EmitStatic) {
				t.Errorf("emit mode %q: %s reported %v", mode, code, raised[code])
			}
		}
		if file == nil || len(file.Routers) != 2 || file.Routers[0].Complete || file.Routers[1].Complete {
			t.Fatalf("emit mode %q: both routers must be written incomplete: %+v", mode, file)
		}
		text, _ := json.Marshal(file)
		chains = append(chains, string(text))
	}
	paramsIds := regexp.MustCompile(`"paramsId":"[^"]+"`)
	defaultIds, staticIds := paramsIds.FindAllString(chains[0], -1), paramsIds.FindAllString(chains[1], -1)
	if len(defaultIds) == 0 || len(defaultIds) != len(staticIds) || slices.ContainsFunc(staticIds, func(id string) bool {
		return slices.Contains(defaultIds, id)
	}) {
		t.Errorf("want each static params id apart from the default one: %v %v", defaultIds, staticIds)
	}
	if paramsIds.ReplaceAllString(chains[0], "") != paramsIds.ReplaceAllString(chains[1], "") {
		t.Errorf("chain.json differs by emit mode:\n%s\n%s", chains[0], chains[1])
	}
}

func TestChainGen_WritesEveryMemberAndOrderedChain(t *testing.T) {
	file, diags := generateChain(t, chainSources(chainServer))
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	if file == nil || len(file.Routers) != 1 {
		t.Fatalf("expected one router, got %+v", file)
	}
	router := file.Routers[0]
	text, _ := json.MarshalIndent(router, "", "  ")
	t.Logf("%s", text)
	if !router.Complete {
		t.Fatalf("expected a complete router: %+v", router.Unproven)
	}
	if got := strings.Join(router.Start, ","); got != "rateLimit,mionDeserializeRequest" {
		t.Errorf("start: %s", got)
	}
	if got := strings.Join(router.End, ","); got != "mionSerializeResponse,accessLog" {
		t.Errorf("end: %s", got)
	}
	route := router.Routes["users/getById"]
	if got := strings.Join(route.Methods, ","); got != "rateLimit,mionDeserializeRequest,auth,users/getById,users/audit,raw,mionSerializeResponse,accessLog" {
		t.Errorf("getById chain: %s", got)
	}
	if route.RouteIndex != 3 || route.Path == nil || *route.Path != "/users/getById" {
		t.Errorf("getById row: %+v", route)
	}
}

// chainRouter builds one server and returns its only router plus the static-chain-* codes raised.
func chainRouter(t *testing.T, server string) (resolver.ChainRouter, []string) {
	t.Helper()
	file, diags := generateChain(t, chainSources(server))
	if file == nil || len(file.Routers) != 1 {
		t.Fatalf("expected one router, got %+v", file)
	}
	codes := []string{}
	for _, diag := range diags {
		codes = append(codes, diag.Code)
	}
	return file.Routers[0], codes
}

const chainHead = `import {createMionRouter, addStartMiddlewares} from '@mionjs/router';
import {RpcError} from '@mionjs/core';
import type {CallContext} from '@mionjs/router';
const mion = createMionRouter();
`

func TestChainGen_NoRouterWritesNoFile(t *testing.T) {
	file, diags := generateChain(t, chainSources("export const x = 1;\n"))
	if file != nil || len(diags) != 0 {
		t.Fatalf("no initRoutes call must write no chain.json: %+v %+v", file, diags)
	}
}

func TestChainGen_TwoRoutersEachGetARow(t *testing.T) {
	file, _ := generateChain(t, map[string]string{
		"router.d.ts": testfixtures.RouterChainDTS,
		"server.ts":   chainHead + "mion.initRoutes({a: {type: 1 as const, handler: (ctx: CallContext<{a: 1}>): number => 1}});\n",
		"second.ts":   chainHead + "mion.initRoutes({b: {type: 1 as const, handler: (ctx: CallContext<{a: 1}>): number => 1}});\n",
	})
	if file == nil || len(file.Routers) != 2 || file.Routers[0].File != "second.ts" || file.Routers[1].File != "server.ts" {
		t.Fatalf("expected two routers sorted by file: %+v", file)
	}
}

func TestChainGen_MemberFacts(t *testing.T) {
	router, codes := chainRouter(t, chainHead+`mion.initRoutes({
  fails: {type: 2 as const, handler: (ctx: CallContext<{a: 1}>): RpcError<'no'> | void => {}},
  rawLoose: {type: 4 as const, handler: (ctx: CallContext<{a: 1}>, req: any, resp: unknown) => {}},
  rawAsync: {type: 4 as const, handler: async (ctx: CallContext<{a: 1}>): Promise<void> => {}},
  ctxLoose: {type: 1 as const, handler: (ctx: CallContext<any>, a: number, b?: string): number => a},
});
`)
	if len(codes) != 0 || !router.Complete {
		t.Fatalf("a loose type only fills the loose lists: %v %+v", codes, router.Unproven)
	}
	members := router.Members
	if !members["fails"].ReturnsError || members["ctxLoose"].ReturnsError {
		t.Errorf("returnsError: fails %v ctxLoose %v", members["fails"].ReturnsError, members["ctxLoose"].ReturnsError)
	}
	if raw := members["rawLoose"]; raw.ChainRawFacts == nil || raw.RawRequestType != "loose" || raw.RawResponseType != "loose" || len(raw.Loose) != 2 || raw.HandlerParams != 3 {
		t.Errorf("rawLoose: %+v", raw)
	}
	if !members["rawAsync"].IsAsync || members["rawLoose"].IsAsync {
		t.Errorf("a raw handler's async flag comes from its type")
	}
	ctxLoose := members["ctxLoose"]
	if len(ctxLoose.Loose) != 1 || ctxLoose.Loose[0].Slot != "context" || ctxLoose.HandlerParams != 3 || ctxLoose.ParamsRequired != 1 {
		t.Errorf("ctxLoose: %+v", ctxLoose)
	}
}

func TestChainGen_UnionHandlerIsRefusedNotGuessed(t *testing.T) {
	// a declared union, as a function returning either def gives: `flag ? sync : lazy` would reduce to sync's type
	router, codes := chainRouter(t, chainHead+`type Sync = {type: 2; handler: (ctx: CallContext<{a: 1}>) => RpcError<'a'> | void};
type Lazy = {type: 2; handler: (ctx: CallContext<{a: 1}>) => Promise<RpcError<'b'> | void>};
declare const either: Sync | Lazy;
mion.initRoutes({either, r: {type: 1 as const, handler: (ctx: CallContext<{a: 1}>): number => 1}});
`)
	if _, kept := router.Routes["r"]; kept || router.Complete || !slices.Contains(codes, diagnostics.CodeStaticChainRoutesUnreadable) {
		t.Fatalf("a union member must leave the router unreadable: %v %+v", codes, router)
	}
	if !strings.Contains(router.Unproven[0].Reason, "one of several handlers") {
		t.Errorf("reason: %s", router.Unproven[0].Reason)
	}
}

func TestChainGen_UnprovenGlobalsLeaveEveryChainOut(t *testing.T) {
	router, codes := chainRouter(t, chainHead+`declare const first: boolean;
addStartMiddlewares({s: {type: 4 as const, handler: (ctx: CallContext<{a: 1}>): void => {}}}, first);
mion.initRoutes({r: {type: 1 as const, handler: (ctx: CallContext<{a: 1}>): number => 1}});
`)
	if !slices.Contains(codes, diagnostics.CodeStaticChainGlobalMiddlewaresUnproven) || router.Complete {
		t.Fatalf("codes %v", codes)
	}
	if len(router.Start) != 0 || len(router.End) != 0 || len(router.NotFound) != 0 || len(router.Routes) != 0 {
		t.Errorf("an unknown start list leaves every chain out, mion's own routes too: %+v", router)
	}
	if _, ok := router.Members["r"]; !ok {
		t.Errorf("the members are still listed")
	}
}

func TestChainGen_UnprovenOrderLeavesTheLevelsRoutesOut(t *testing.T) {
	router, codes := chainRouter(t, chainHead+`declare function make(): {m: {type: 2; handler: (ctx: CallContext<{a: 1}>) => void}};
mion.initRoutes({g: make(), r: {type: 1 as const, handler: (ctx: CallContext<{a: 1}>): number => 1}});
`)
	if !slices.Contains(codes, diagnostics.CodeStaticChainOrderUnproven) || router.Complete {
		t.Fatalf("codes %v", codes)
	}
	if _, kept := router.Routes["r"]; !kept {
		t.Errorf("a route outside the unproven level keeps its chain: %+v", router.Routes)
	}
}

func TestChainGen_WidenedMemberOptionLeavesItsChainsOut(t *testing.T) {
	router, codes := chainRouter(t, chainHead+`declare const always: boolean;
mion.initRoutes({
  m: {type: 2 as const, handler: (ctx: CallContext<{a: 1}>): void => {}, options: {alwaysRun: always}},
  r: {type: 1 as const, handler: (ctx: CallContext<{a: 1}>): number => 1},
});
`)
	if !slices.Contains(codes, diagnostics.CodeStaticChainOptionWidened) || router.Complete {
		t.Fatalf("codes %v", codes)
	}
	if _, kept := router.Routes["r"]; kept {
		t.Errorf("a chain holding a widened option is left out")
	}
	if got := router.Members["m"].WidenedOptions; len(got) != 1 || got[0] != "alwaysRun" {
		t.Errorf("widenedOptions %v", got)
	}
}

// TestChainGen_MarkerFormsAgreeWithTheChainParamsId follows ts-go-runtypes/AGENTS.md marker coverage.
func TestChainGen_MarkerFormsAgreeWithTheChainParamsId(t *testing.T) {
	genDir := t.TempDir()
	sources := chainSources(chainServer + `import {getRunTypeId} from '@mionjs/run-types';
export const staticId = getRunTypeId<[id: number]>();
declare const params: [id: number];
export const valueId = getRunTypeId(params);
`)
	r := setupApi(t, sources, genDir, "")
	tr := r.Dispatch(protocol.Request{Op: protocol.OpTransform, Files: []string{"server.ts"}})
	if tr.Error != "" {
		t.Fatalf("transform: %s", tr.Error)
	}
	code := tr.Transformed["server.ts"].Code
	staticForm, valueForm := injectedId(t, code, "staticId"), injectedId(t, code, "valueId")
	if staticForm != valueForm {
		t.Fatalf("the two getRunTypeId forms must resolve to one id, got %q and %q", staticForm, valueForm)
	}
	if gen := r.Dispatch(protocol.Request{Op: protocol.OpGenerate}); gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	file := &resolver.ChainFile{}
	if err := json.Unmarshal([]byte(readGenerated(t, filepath.Join(genDir, constants.ApiModuleDir), constants.ApiChainFile)), file); err != nil {
		t.Fatal(err)
	}
	if paramsId := file.Routers[0].Members["users/getById"].ParamsId; paramsId == nil || *paramsId != staticForm {
		t.Fatalf("chain.json paramsId %v must be the id both marker forms name, %q", paramsId, staticForm)
	}
}

// Each static-chain-* code comes from the whole-program generate pass only, never from a per-file transform.
func TestChainGen_CodesAreRaisedByGenerateOnly(t *testing.T) {
	session := setupChain(t, chainSources(unreadableChainServer), t.TempDir(), constants.EmitStatic)
	tr := session.Dispatch(protocol.Request{Op: protocol.OpTransform, Files: []string{"server.ts"}})
	for _, diag := range tr.Diagnostics {
		if strings.HasPrefix(diag.Code, "static-chain-") {
			t.Errorf("transform raised %s", diag.Code)
		}
	}
	gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	raised := map[string]bool{}
	for _, diag := range gen.Diagnostics {
		raised[diag.Code] = true
	}
	for _, code := range staticChainCodes {
		if !raised[code] {
			t.Errorf("generate did not raise %s", code)
		}
	}
}

// Finding 2: a destructured initRoutes is found by its declaration, so both api files are written.
func TestChainGen_DestructuredInitRoutesWritesBothFiles(t *testing.T) {
	genDir := t.TempDir()
	server := `import {createMionRouter} from '@mionjs/router';
import type {CallContext} from '@mionjs/router';
const {initRoutes: start} = createMionRouter();
export const api = start({r: {type: 1 as const, handler: (ctx: CallContext<{a: 1}>, id: number): number => id}});
`
	r := setupApi(t, chainSources(server), genDir, "")
	if gen := r.Dispatch(protocol.Request{Op: protocol.OpGenerate}); gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	apiDir := filepath.Join(genDir, constants.ApiModuleDir)
	if !strings.Contains(readGenerated(t, apiDir, constants.ApiManifestFile), `"r"`) {
		t.Errorf("manifest.json must list r")
	}
	if !strings.Contains(readGenerated(t, apiDir, constants.ApiChainFile), `"r"`) {
		t.Errorf("chain.json must list r")
	}
}

func TestChainGen_APackageReadOnlyAsTypesThatImportsTheRouterLeavesTheListsUnproven(t *testing.T) {
	const routes = "mion.initRoutes({r: {type: 1 as const, handler: (ctx: CallContext<{a: 1}>): number => 1}});\n"
	cases := []struct {
		name     string
		plugin   string
		use      string
		unproven bool
	}{
		{"imports the router, used as a value", "import type {CallContext} from '@mionjs/router';\nexport declare function plug(ctx?: CallContext): void;\n", "import {plug} from './plugin';\nplug();\n", true},
		{"imports the router, used only as a type", "import type {CallContext} from '@mionjs/router';\nexport declare function plug(ctx?: CallContext): void;\n", "import {plug} from './plugin';\ntype P = typeof plug;\n", false},
		{"no router import", "export declare function plug(): void;\n", "import {plug} from './plugin';\nplug();\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file, diags := generateChain(t, map[string]string{
				"router.d.ts": testfixtures.RouterChainDTS,
				"plugin.d.ts": tc.plugin,
				"server.ts":   chainHead + tc.use + routes,
			})
			router := file.Routers[0]
			flagged := slices.ContainsFunc(diags, func(diag diagnostics.Diagnostic) bool {
				return diag.Code == diagnostics.CodeStaticChainGlobalMiddlewaresUnproven && slices.Contains(diag.Args, "./plugin")
			})
			if flagged != tc.unproven || router.Complete == tc.unproven {
				t.Errorf("flagged %v complete %v, want unproven %v: %+v", flagged, router.Complete, tc.unproven, diags)
			}
		})
	}
}

// A default build raises no static-chain-* code for a directive to silence.
func TestChainGen_ExpectErrorIsJudgedOnlyByAStaticBuild(t *testing.T) {
	server := chainHead + "declare const loose: any;\n// @mion-expect-error " + diagnostics.CodeStaticChainRoutesUnreadable + "\nmion.initRoutes(loose);\n"
	for _, mode := range []constants.EmitMode{"", constants.EmitStatic} {
		session := setupChain(t, chainSources(server), t.TempDir(), mode)
		gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
		if gen.Error != "" {
			t.Fatalf("emit mode %q: generate: %s", mode, gen.Error)
		}
		for _, diag := range gen.Diagnostics {
			if diag.Code == diagnostics.CodeExpectErrorUnused || diag.Code == diagnostics.CodeStaticChainRoutesUnreadable {
				t.Errorf("emit mode %q: unexpected %s: %+v", mode, diag.Code, diag)
			}
		}
	}
}
