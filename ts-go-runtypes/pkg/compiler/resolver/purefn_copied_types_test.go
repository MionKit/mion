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

// The code is reported only where typed text ships (typed modules or the pure-fn artifact), the same on dev scan and build.
func TestPureFnTooManyCopiedTypes_OnlyWhereTypedTextShips(t *testing.T) {
	cases := []struct {
		name        string
		packageJSON string
		emitMode    constants.EmitMode
		want        bool
	}{
		{"js, nameless root: no typed text", "", constants.EmitCode, false},
		{"ts emit", "", constants.EmitTS, true},
		{"named package: ships the artifact", `{"name":"@acme/app"}`, constants.EmitCode, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			session := setupInlineWith(t, copiedTypesSources(diagnostics.MaxCopiedTypes+1, tc.packageJSON), func(programOpts *program.Options, resolverOpts *resolver.Options) {
				programOpts.SingleThreaded = true
				resolverOpts.SingleThreaded = true
				resolverOpts.GenDir = t.TempDir()
				resolverOpts.EmitMode = tc.emitMode
			})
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
		})
	}
}

// `@mion-expect-error` above the registration is the per-pure-fn exception; `@mion-downgrade-error` keeps it, no halt.
func TestPureFnTooManyCopiedTypes_CommentStandsItDown(t *testing.T) {
	for _, directive := range []string{"@mion-expect-error", "@mion-downgrade-error"} {
		t.Run(directive, func(t *testing.T) {
			sources := copiedTypesSources(diagnostics.MaxCopiedTypes+1, "")
			sources["fn.ts"] = strings.Replace(sources["fn.ts"], "export const walk",
				"// "+directive+" "+diagnostics.CodePureFnTooManyCopiedTypes+"\nexport const walk", 1)
			session := setupInlineWith(t, sources, func(programOpts *program.Options, resolverOpts *resolver.Options) {
				programOpts.SingleThreaded = true
				resolverOpts.SingleThreaded = true
				resolverOpts.GenDir = t.TempDir()
				resolverOpts.EmitMode = constants.EmitTS
			})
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
