package resolver

import (
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/microsoft/typescript-go/shim/vfs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// srcOnceFS serves each file under src to its first read only (the registration scan), so the side program misses it.
type srcOnceFS struct {
	vfs.FS
	src  string
	read map[string]bool
}

func (fs *srcOnceFS) ReadFile(path string) (string, bool) {
	if strings.HasPrefix(path, fs.src) {
		if fs.read[path] {
			return "", false
		}
		fs.read[path] = true
	}
	return fs.FS.ReadFile(path)
}

// A ts build whose installed package's src cannot be typed fails with purefn-src-untyped, never purefn-artifact-unreadable.
func TestServePackagePureFns_UntypedSrcFails(t *testing.T) {
	cwd := tspath.NormalizePath(t.TempDir())
	file := tspath.ResolvePath(cwd, "a.ts")
	overlay := map[string]string{file: `import {createValidateFn} from '@mionjs/run-types';
type TypeFormat<Base, Name extends string, Params> = Base & {
  readonly __rtFormatName?: Name;
  readonly __rtFormatParams?: Params;
};
export const v = createValidateFn<TypeFormat<string, 'uuid', {version: '4'}>>();
`}
	shipped, err := testfixtures.ShippedMarkerPackage()
	if err != nil {
		t.Fatal(err)
	}
	for rel, content := range shipped {
		overlay[tspath.ResolvePath(cwd, rel)] = content
	}
	prog, err := program.NewInferred(program.Options{Cwd: cwd, SingleThreaded: true, Overlay: overlay}, []string{file})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := New(prog, Options{Cwd: cwd, SingleThreaded: true, EmitMode: constants.EmitTS})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sess.Close)
	host := sess.pureFnIndex.Bound()
	src := tspath.ResolvePath(cwd, testfixtures.MarkerPackagePrefix+"src") + "/"
	sess.pureFnIndex.Bind(&srcOnceFS{FS: prog.FS, src: src, read: map[string]bool{}}, host)
	resp := sess.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	if len(resp.Diagnostics) != 1 || resp.Diagnostics[0].Code != diagnostics.CodePureFnSrcUntyped {
		t.Fatalf("want one purefn-src-untyped, got %+v", resp.Diagnostics)
	}
	if args := resp.Diagnostics[0].Args; len(args) != 2 || args[0] != "@mionjs/run-types" || !strings.Contains(args[1], "missing from the installed package") {
		t.Errorf("purefn-src-untyped must name the package and the side program's error, got %v", args)
	}
	if resp.Diagnostics[0].Severity != diagnostics.SeverityError {
		t.Errorf("untyped rows break a typed module: an error, got %d", resp.Diagnostics[0].Severity)
	}
}
