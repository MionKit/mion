package metastrip_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/metastrip"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/sourcerewrite"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// stripSources strips main.ts of a program holding the real run-types package and returns its new text.
func stripSources(t testing.TB, sources map[string]string) string {
	t.Helper()
	text, _ := stripSourcesWithKinds(t, sources)
	return text
}

// stripSourcesWithKinds is stripSources plus every syntax kind main.ts holds.
func stripSourcesWithKinds(t testing.TB, sources map[string]string) (string, map[ast.Kind]bool) {
	t.Helper()
	var text string
	kinds := map[ast.Kind]bool{}
	withProgram(t, sources, func(prog *program.Program, typeChecker *checker.Checker, sourceFile *ast.SourceFile) {
		replacements, err := metastrip.New(prog.TS, typeChecker).Replacements(sourceFile, "main.ts")
		if err != nil {
			t.Fatalf("strip: %v", err)
		}
		text, _ = sourcerewrite.Apply("main.ts", sourceFile.Text(), 0, nil, replacements)
		var walk func(node *ast.Node) bool
		walk = func(node *ast.Node) bool {
			kinds[node.Kind] = true
			node.ForEachChild(walk)
			return false
		}
		walk(sourceFile.AsNode())
	})
	return text, kinds
}

// stripError is the error the strip reports for main.ts, nil when it has none.
func stripError(t testing.TB, source string) error {
	t.Helper()
	var err error
	withProgram(t, map[string]string{"main.ts": source}, func(prog *program.Program, typeChecker *checker.Checker, sourceFile *ast.SourceFile) {
		_, err = metastrip.New(prog.TS, typeChecker).Replacements(sourceFile, "main.ts")
	})
	return err
}

// withProgram runs fn over main.ts of a program holding the real run-types package.
func withProgram(t testing.TB, sources map[string]string, fn func(prog *program.Program, typeChecker *checker.Checker, sourceFile *ast.SourceFile)) {
	t.Helper()
	cwd := tspath.NormalizePath(t.TempDir())
	overlay := map[string]string{}
	markerFiles, err := testfixtures.RealMarkerPackage()
	if err != nil {
		t.Fatalf("real marker package unavailable (build packages/run-types dist first): %v", err)
	}
	for rel, content := range markerFiles {
		overlay[tspath.ResolvePath(cwd, rel)] = content
	}
	names := make([]string, 0, len(sources))
	for rel, content := range sources {
		overlay[tspath.ResolvePath(cwd, rel)] = content
		// A package file is served to module resolution, never a root, as in tsc.
		if !strings.HasPrefix(rel, "node_modules/") {
			names = append(names, tspath.ResolvePath(cwd, rel))
		}
	}
	sort.Strings(names)
	prog, err := program.NewInferred(program.Options{Cwd: cwd, Overlay: overlay, SingleThreaded: true}, names)
	if err != nil {
		t.Fatalf("build program: %v", err)
	}
	session, err := resolver.New(prog, resolver.Options{Cwd: cwd, SingleThreaded: true, JSEngine: jsengine.NewSidecar("")})
	if err != nil {
		t.Fatalf("build resolver: %v", err)
	}
	defer session.Close()
	fn(prog, session.Checker(), prog.SourceFile(tspath.ResolvePath(cwd, "main.ts")))
}

// strip strips a lone main.ts.
func strip(t testing.TB, source string) string {
	t.Helper()
	return stripSources(t, map[string]string{"main.ts": source, "temporal.d.ts": testfixtures.TemporalDTS})
}
