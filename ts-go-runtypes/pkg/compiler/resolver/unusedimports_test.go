package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// Every lane that replaces code leaves its imports clean, and only in a TypeScript tree.
func TestTransform_ImportsLeftUnused(t *testing.T) {
	for _, row := range []struct{ name, source, kept, cleaned string }{
		{"a pure fn", "import {registerPureFn} from '@mionjs/run-types/runtime';\nimport type {A} from './deps.ts';\nregisterPureFn((x: A): boolean => x.a === 1);\n",
			"import type {A} from './deps.ts';\n", ""},
		{"an override", "import {overrideValidate} from '@mionjs/run-types';\nimport {limit} from './deps.ts';\ninterface Own { own: 1 }\noverrideValidate<Own>((v): v is Own => typeof v === typeof limit);\n",
			"import {limit} from './deps.ts';\n", "import {} from './deps.ts';\n"},
		{"a class registration", "import {registerClassSerializer} from '@mionjs/run-types/runtime';\nimport {Point} from './deps.ts';\nregisterClassSerializer(Point);\n",
			"import {registerClassSerializer} from '@mionjs/run-types/runtime';\n", "import {} from '@mionjs/run-types/runtime';\n"},
	} {
		for _, tree := range []bool{false, true} {
			session := setupInlineWith(t, map[string]string{"entry.ts": row.source, "deps.ts": "export interface A { a: number }\nexport const limit = 1;\nexport class Point { x = 0 }\n"},
				func(_ *program.Options, opts *resolver.Options) {
					opts.Target, opts.EmitMode, opts.FixedTuples = constants.TargetScriptc, constants.EmitTS, true
					if tree {
						opts.SourceTreeSrc, opts.SourceTreeOut = opts.Cwd, opts.Cwd+"/out"
					}
				})
			response := session.Dispatch(protocol.Request{Op: protocol.OpTransform, Files: []string{"entry.ts"}})
			if response.Error != "" {
				t.Fatalf("%s: %s", row.name, response.Error)
			}
			code := response.Transformed["entry.ts"].Code
			if kept := strings.Contains(code, row.kept); kept == tree || tree && !strings.Contains(code, row.cleaned) {
				t.Errorf("%s, TypeScript tree %v:\n%s", row.name, tree, code)
			}
		}
	}
}
