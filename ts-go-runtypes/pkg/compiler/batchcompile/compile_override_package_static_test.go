package batchcompile

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// TestCompileStatic_PackageOverride: an override an installed package ships stops a static build only when the build
// uses the type it overrides, in both call shapes; a build that never reaches that type is clean.
func TestCompileStatic_PackageOverride(t *testing.T) {
	dist, _ := buildOverrideLibrary(t)
	cases := map[string]struct {
		source string
		want   int
	}{
		"used, static shape": {"import {createValidateFn} from '@mionjs/run-types';\nimport type {Cents} from '@acme/money';\n" +
			"export const isCents = createValidateFn<Cents>();\n", 1},
		"used, value shape": {"import {createValidateFn} from '@mionjs/run-types';\nimport type {Cents} from '@acme/money';\n" +
			"declare const cents: Cents;\nexport const isCents = createValidateFn(cents);\n", 1},
		"unused": {"import {createValidateFn} from '@mionjs/run-types';\nimport type {Cents} from '@acme/money';\n" +
			"export type Kept = Cents;\nexport const isName = createValidateFn<{name: string}>();\n", 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			consumer := writeProject(t, map[string]string{"main.ts": c.source})
			installOverrideLibrary(t, consumer, dist)
			result := compileProject(t, consumer, func(opts *Options) {
				opts.ResolverOpts.EmitMode = constants.EmitStatic
				opts.GenDir = filepath.Join(consumer, ".mion")
			})
			// The scan and the generate pass both report; the printed log shows each distinct one once.
			distinct := map[string]bool{}
			for _, diag := range result.Diagnostics {
				if diag.Code == diagnostics.CodeStaticOverrideUnsupported {
					distinct[strings.Join(diag.Args, " ")+diag.Site.FilePath] = true
				}
			}
			if got := len(distinct); got != c.want {
				t.Fatalf("want %d %s, got %+v", c.want, diagnostics.CodeStaticOverrideUnsupported, result.Diagnostics)
			}
		})
	}
}
