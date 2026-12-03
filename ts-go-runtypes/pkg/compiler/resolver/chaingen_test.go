package resolver_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// generateChain runs a server build and returns chain.json (nil when absent) plus the rpc-chain-* diagnostics.
func generateChain(t *testing.T, sources map[string]string) (*resolver.ChainFile, []diagnostics.Diagnostic) {
	t.Helper()
	genDir := t.TempDir()
	r := setupApi(t, sources, genDir, "")
	gen := r.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	var diags []diagnostics.Diagnostic
	for _, diag := range gen.Diagnostics {
		if strings.HasPrefix(diag.Code, "rpc-chain-") {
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
