package importpath

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

func TestVirtualSpelling(t *testing.T) {
	cases := []struct {
		target Target
		want   string
	}{
		{Module("fns/val"), constants.EntryModulePrefix + "fns/val" + constants.EntryModuleSuffix},
		{RpcFile("batches.generated.js"), constants.RpcModulePrefix + "batches.generated.js"},
		{ApiModule("s/abc"), constants.ApiModulePrefix + "s/abc" + constants.EntryModuleSuffix},
		{SourceFile("/app/src/types.ts"), constants.TypeSourcePrefix + "/app/src/types.ts"},
		{PackageSpec("@acme/types"), "@acme/types"},
	}
	for _, testCase := range cases {
		if got := Virtual(testCase.target); got != testCase.want {
			t.Errorf("Virtual(%+v) = %q, want %q", testCase.target, got, testCase.want)
		}
		if got := VirtualModules("any/module")(testCase.target); got != testCase.want {
			t.Errorf("VirtualModules(%+v) = %q, want %q", testCase.target, got, testCase.want)
		}
	}
}

func TestOnDiskSiblings(t *testing.T) {
	cases := []struct{ from, dep, ext, want string }{
		{"val_Foo", "runtypes", ".js", "./runtypes.js"},
		{"runtypes", "val_Foo", ".js", "./val_Foo.js"},
		{"fns/val", "runtypes", ".js", "../runtypes.js"},
		{"pf/rt/foo", "val_X", ".js", "../../val_X.js"},
		{"fns/val", "fns/verr", ".js", "./verr.js"},
		{"fns/val", "t/x", ".ts", "../t/x.ts"},
	}
	for _, testCase := range cases {
		if got := OnDisk("/app/.mion/types", testCase.ext)(testCase.from)(Module(testCase.dep)); got != testCase.want {
			t.Errorf("OnDisk(%q)(%q) = %q, want %q", testCase.from, testCase.dep, got, testCase.want)
		}
	}
}

func TestOnDiskTypeSources(t *testing.T) {
	cases := []struct{ rootDir, module, source, want string }{
		{"/app/.mion/types", "pf/x", "/app/src/types.ts", "../../../src/types.ts"},
		{"/app/.mion/types", "x", "/app/.mion/types/shared.ts", "./shared.ts"},
		// A root filepath.Rel cannot relate to an absolute source keeps the absolute path, which TypeScript resolves too.
		{"", "x", "/app/src/types.ts", "/app/src/types.ts"},
	}
	for _, testCase := range cases {
		if got := OnDisk(testCase.rootDir, ".ts")(testCase.module)(SourceFile(testCase.source)); got != testCase.want {
			t.Errorf("OnDisk(%q)(%q)(%q) = %q, want %q", testCase.rootDir, testCase.module, testCase.source, got, testCase.want)
		}
	}
	// Package, Rpc and Api targets, which no generated module spells as a path, stay as read.
	for _, target := range []Target{PackageSpec("@acme/types"), RpcFile("b.js"), ApiModule("lane")} {
		if got := OnDisk("/app/.mion/types", ".ts")("x")(target); got != target.Virtual() {
			t.Errorf("OnDisk(%+v) = %q, want %q", target, got, target.Virtual())
		}
	}
}

func TestAtFile(t *testing.T) {
	cases := []struct {
		file, genDir, ext string
		target            Target
		want              string
	}{
		// A file beside a dot-folder gen dir: `.mion/types/x.js` starts with a dot yet is bare until prefixed.
		{"src/user.ts", "src/.mion", ".js", Module("val_Foo1234"), "./.mion/types/val_Foo1234.js"},
		{"src/models/user.ts", "src/.mion", ".js", Module("val_Foo1234"), "../.mion/types/val_Foo1234.js"},
		{"src/user.ts", "src/.mion", ".ts", Module("x"), "./.mion/types/x.ts"},
		{"/app/src/server.ts", "/app/.mion", ".ts", RpcFile("batches.generated.ts"), "../.mion/rpc/batches.generated.ts"},
		// Api modules are `.js` whatever the emit mode.
		{"/app/src/client.ts", "/app/.mion", ".ts", ApiModule("lane"), "../.mion/api/lane.js"},
		{"/app/src/client.ts", "/app/.mion", ".js", ApiModule("s/abc"), "../.mion/api/s/abc.js"},
		{"/app/src/a.ts", "/app/.mion", ".js", SourceFile("/app/src/types.ts"), "./types.ts"},
		{"/app/src/a.ts", "/app/.mion", ".js", PackageSpec("@acme/types"), "@acme/types"},
		// Mismatched absolute and relative bases cannot be related: the virtual spelling stays.
		{"src/user.ts", "/app/.mion", ".js", Module("x"), constants.EntryModulePrefix + "x" + constants.EntryModuleSuffix},
		{"src/user.ts", "/app/.mion", ".js", RpcFile("b.js"), constants.RpcModulePrefix + "b.js"},
		{"src/user.ts", "/app/.mion", ".js", ApiModule("lane"), constants.ApiModulePrefix + "lane" + constants.EntryModuleSuffix},
	}
	for _, testCase := range cases {
		if got := AtFile(testCase.file, testCase.genDir, testCase.ext)(testCase.target); got != testCase.want {
			t.Errorf("AtFile(%q, %q)(%+v) = %q, want %q", testCase.file, testCase.genDir, testCase.target, got, testCase.want)
		}
	}
}

// TestQuoteInPath pins that a project path holding a `'` comes out whole once the caller quotes the spelling.
func TestQuoteInPath(t *testing.T) {
	spelled := OnDisk("/home/o'neil/app/.mion/types", ".ts")("pf/x")(SourceFile("/home/o'neil/app/src/types.ts"))
	if spelled != "../../../src/types.ts" {
		t.Fatalf("spelled = %q", spelled)
	}
	virtual := jsquote.Single(Virtual(SourceFile("/home/o'neil/app/src/types.ts")))
	if want := `'rtsrc://home/o\'neil/app/src/types.ts'`; virtual != want {
		t.Fatalf("virtual = %s, want %s", virtual, want)
	}
	unrelated := jsquote.Single(OnDisk("", ".ts")("x")(SourceFile("/home/o'neil/src/types.ts")))
	if want := `'/home/o\'neil/src/types.ts'`; unrelated != want {
		t.Fatalf("unrelated = %s, want %s", unrelated, want)
	}
}

func TestEnsureDotPrefix(t *testing.T) {
	cases := []struct{ rel, want string }{
		{"foo/bar.js", "./foo/bar.js"},
		{"./foo.js", "./foo.js"},
		{"../foo.js", "../foo.js"},
		{".mion/types/x.js", "./.mion/types/x.js"},
		{".", "."},
	}
	for _, testCase := range cases {
		if got := EnsureDotPrefix(testCase.rel); got != testCase.want {
			t.Errorf("EnsureDotPrefix(%q) = %q, want %q", testCase.rel, got, testCase.want)
		}
	}
}
