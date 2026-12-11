package resolver_test

import (
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// isUUIDModule is the isUUID module a uuid validator's scan serves, run-types installed as it ships when shipped.
func isUUIDModule(t *testing.T, emitMode constants.EmitMode, shipped bool) string {
	t.Helper()
	code := `import {createValidateFn} from '@mionjs/run-types';
type TypeFormat<Base, Name extends string, Params> = Base & {
  readonly __rtFormatName?: Name;
  readonly __rtFormatParams?: Params;
};
export const v = createValidateFn<TypeFormat<string, 'uuid', {version: '4'}>>();
`
	session := setupInlineWith(t, map[string]string{"a.ts": code}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = emitMode
		if !shipped {
			return
		}
		files, err := testfixtures.ShippedMarkerPackage()
		if err != nil {
			t.Fatal(err)
		}
		for rel, content := range files {
			programOpts.Overlay[tspath.ResolvePath(programOpts.Cwd, rel)] = content
		}
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" || len(resp.Diagnostics) != 0 {
		t.Fatalf("scan: %s %+v", resp.Error, resp.Diagnostics)
	}
	module, ok := resp.EntryModules[entrymodules.ModuleName(purefnids.IsUUID, entrymodules.KindPureFn)]
	if !ok {
		t.Fatalf("isUUID not served: %v", keys(resp.EntryModules))
	}
	return module
}

// A ts build types a run-types built-in from the `src` the package ships; without it the module is typed loose.
func TestPureFnShippedSources_TypeBuiltinsInATsBuild(t *testing.T) {
	const typed = "_isUUID(value: string, params: UUIDParams): boolean"
	if module := isUUIDModule(t, constants.EmitTS, true); !strings.Contains(module, typed) {
		t.Errorf("shipped sources: want %q in\n%s", typed, module)
	}
	if module := isUUIDModule(t, constants.EmitTS, false); strings.Contains(module, "UUIDParams") {
		t.Errorf("no sources shipped: the module must not be typed from them:\n%s", module)
	}
}
