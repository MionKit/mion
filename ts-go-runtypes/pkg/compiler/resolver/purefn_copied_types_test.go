package resolver_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// copiedTypesSources registers one pure fn whose parameter type names a chain of n types.
func copiedTypesSources(n int, packageJSON string) map[string]string {
	var types strings.Builder
	for i := 1; i <= n; i++ {
		next := "string"
		if i < n {
			next = "T" + strconv.Itoa(i+1)
		}
		types.WriteString("export interface T" + strconv.Itoa(i) + " { next: " + next + "; }\n")
	}
	sources := map[string]string{
		"types.ts": types.String(),
		"fn.ts": `import {registerPureFn} from '@mionjs/run-types/runtime';
import type {T1} from './types.ts';
export const walk = registerPureFn((value: T1): boolean => value !== undefined);
`,
	}
	if packageJSON != "" {
		sources["package.json"] = packageJSON
	}
	return sources
}

func copiedTypesReported(response protocol.Response) bool {
	for _, diag := range response.Diagnostics {
		if diag.Code == diagnostics.CodePureFnTooManyCopiedTypes {
			return true
		}
	}
	return false
}

// copiedTypesSession opens sources under emitMode with a fresh gen dir.
func copiedTypesSession(t *testing.T, sources map[string]string, emitMode constants.EmitMode) *resolver.Session {
	t.Helper()
	genDir := t.TempDir()
	session := setupInlineWith(t, sources, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.GenDir = genDir
		resolverOpts.EmitMode = emitMode
	})
	return session
}

// Typed text, and so the code, exist only under emit mode ts: a named package's artifact ships none in js.
func TestPureFnTooManyCopiedTypes_OnlyUnderTypedEmit(t *testing.T) {
	cases := []struct {
		name        string
		packageJSON string
		emitMode    constants.EmitMode
		want        bool
	}{
		{"js, nameless root", "", constants.EmitCode, false},
		{"js, named package", `{"name":"@acme/app"}`, constants.EmitCode, false},
		{"ts, nameless root", "", constants.EmitTS, true},
		{"ts, named package", `{"name":"@acme/app"}`, constants.EmitTS, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			session := copiedTypesSession(t, copiedTypesSources(diagnostics.MaxCopiedTypes+1, tc.packageJSON), tc.emitMode)
			scan := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"fn.ts"}})
			gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
			if gen.Error != "" {
				t.Fatalf("generate: %s", gen.Error)
			}
			if got := copiedTypesReported(scan); got != tc.want {
				t.Errorf("scan reported = %v, want %v: %+v", got, tc.want, scan.Diagnostics)
			}
			if got := copiedTypesReported(gen); got != tc.want {
				t.Errorf("generate reported = %v, want %v: %+v", got, tc.want, gen.Diagnostics)
			}
			if tc.packageJSON == "" {
				return
			}
			index, found := gen.PureFnArtifact["index.json"]
			if !found {
				t.Fatalf("no artifact index in %v", gen.PureFnArtifact)
			}
			if got := strings.Contains(string(index), `"typedCode"`); got != tc.want {
				t.Errorf("artifact carries typedCode = %v, want %v:\n%s", got, tc.want, index)
			}
		})
	}
}

// `@mion-expect-error` above the registration is the per-pure-fn exception; `@mion-downgrade-error` keeps it, no halt.
// A js build cannot raise the code, so the same comment is not reported unused there.
func TestPureFnTooManyCopiedTypes_CommentStandsItDown(t *testing.T) {
	for _, emitMode := range []constants.EmitMode{constants.EmitTS, constants.EmitCode} {
		for _, directive := range []string{"@mion-expect-error", "@mion-downgrade-error"} {
			t.Run(string(emitMode)+"/"+directive, func(t *testing.T) {
				sources := copiedTypesSources(diagnostics.MaxCopiedTypes+1, "")
				sources["fn.ts"] = strings.Replace(sources["fn.ts"], "export const walk",
					"// "+directive+" "+diagnostics.CodePureFnTooManyCopiedTypes+"\nexport const walk", 1)
				session := copiedTypesSession(t, sources, emitMode)
				for _, response := range []protocol.Response{
					session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"fn.ts"}}),
					session.Dispatch(protocol.Request{Op: protocol.OpGenerate}),
				} {
					for _, diag := range response.Diagnostics {
						if diag.Code == diagnostics.CodePureFnTooManyCopiedTypes && !diag.Downgraded {
							t.Errorf("%s left an error: %+v", directive, diag)
						}
						if strings.HasPrefix(diag.Code, "comment-") {
							t.Errorf("%s reported %+v", directive, diag)
						}
					}
				}
			})
		}
	}
}
