package resolver

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

func TestRelWithinTypes(t *testing.T) {
	cases := []struct{ from, dep, want string }{
		{"val_Foo", "runtypes", "./runtypes.js"},
		{"runtypes", "val_Foo", "./val_Foo.js"},
		{"fns/val", "runtypes", "../runtypes.js"},
		{"pf/rt/foo", "val_X", "../../val_X.js"},
		{"fns/val", "fns/verr", "./verr.js"},
	}
	for _, c := range cases {
		if got := relWithinTypes(c.from, c.dep, jsModuleExt); got != c.want {
			t.Errorf("relWithinTypes(%q, %q) = %q, want %q", c.from, c.dep, got, c.want)
		}
	}
}

func TestRelativizeModuleImports(t *testing.T) {
	src := "import {__rt_runtypes} from 'rtmod:/runtypes.js';\nexport const __rt_fns_val=[1];\n"
	got := relativizeModuleImports("fns/val", src, jsModuleExt)
	if want := "from '../runtypes.js'"; !strings.Contains(got, want) {
		t.Fatalf("expected relative import %q in:\n%s", want, got)
	}
	if strings.Contains(got, "rtmod:/") {
		t.Fatalf("virtual specifier survived relativization:\n%s", got)
	}
}

func TestRelativizeTypeSources(t *testing.T) {
	cases := []struct{ module, target, want string }{
		{"/app/.mion/types/pf/x.ts", "/app/src/types.ts", "../../../src/types.ts"},
		{"/app/.mion/types/x.ts", "/app/.mion/types/shared.ts", "./shared.ts"},
	}
	for _, testCase := range cases {
		src := "import type * as T$a from '" + constants.TypeSourcePrefix + testCase.target + "';\nimport {x} from 'rtmod:/runtypes.ts';\n"
		got := relativizeTypeSources(testCase.module, src)
		if !strings.Contains(got, "from '"+testCase.want+"'") || !strings.Contains(got, "'rtmod:/runtypes.ts'") {
			t.Errorf("relativizeTypeSources(%q) = %q, want %q and the rtmod import untouched", testCase.module, got, testCase.want)
		}
	}
}

// TestEnsureDotPrefix pins that a dot-FOLDER target is still a bare specifier
// until it gets its `./`: the default output root is `.mion`, so a user file
// sitting beside it relates as `.mion/types/x.js`, which starts with a dot and
// yet resolves as a package name unless prefixed.
func TestEnsureDotPrefix(t *testing.T) {
	cases := []struct{ rel, want string }{
		{"foo/bar.js", "./foo/bar.js"},
		{"./foo.js", "./foo.js"},
		{"../foo.js", "../foo.js"},
		{".mion/types/x.js", "./.mion/types/x.js"},
		{".", "."},
	}
	for _, c := range cases {
		if got := ensureDotPrefix(c.rel); got != c.want {
			t.Errorf("ensureDotPrefix(%q) = %q, want %q", c.rel, got, c.want)
		}
	}
}

func TestRelativizeUserImports_FileBesideOutputRoot(t *testing.T) {
	code := "import {__rt_val_Foo1234} from 'rtmod:/val_Foo1234.js';\n"
	got := relativizeUserImports("src/user.ts", "src/.mion", code, jsModuleExt)
	if want := "from './.mion/types/val_Foo1234.js'"; !strings.Contains(got, want) {
		t.Fatalf("expected %q for a file beside the output root, got:\n%s", want, got)
	}
}

func TestRelativizeUserImports(t *testing.T) {
	code := "import {__rt_val_Foo1234} from 'rtmod:/val_Foo1234.js';\nconst v = createValidateFn(__rt_val_Foo1234);\n"
	got := relativizeUserImports("src/models/user.ts", "src/.mion", code, jsModuleExt)
	if want := "from '../.mion/types/val_Foo1234.js'"; !strings.Contains(got, want) {
		t.Fatalf("expected relative import %q in:\n%s", want, got)
	}
	if strings.Contains(got, "rtmod:/") {
		t.Fatalf("virtual specifier survived relativization:\n%s", got)
	}
	// Rewriting only the specifier text must not change the line count (source
	// map stays valid — the injected import block is a single physical line).
	if strings.Count(got, "\n") != strings.Count(code, "\n") {
		t.Fatalf("relativization changed the line count: %d != %d", strings.Count(got, "\n"), strings.Count(code, "\n"))
	}
}

func TestRelativizeImports_TsExtension(t *testing.T) {
	if got := relativizeModuleImports("fns/val", "import {a} from 'rtmod:/t/x.js';", tsModuleExt); got != "import {a} from '../t/x.ts';" {
		t.Errorf("module import = %q", got)
	}
	if got := relativizeUserImports("src/user.ts", "src/.mion", "import {a} from 'rtmod:/x.js';", tsModuleExt); got != "import {a} from './.mion/types/x.ts';" {
		t.Errorf("user import = %q", got)
	}
}
