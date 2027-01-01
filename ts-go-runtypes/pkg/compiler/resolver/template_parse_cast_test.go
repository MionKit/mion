package resolver_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// TestParse_CastsATemplateField: inlined for a type first seen without a name, the check narrows the value to `string`,
// which TypeScript refuses in a template field.
func TestParse_CastsATemplateField(t *testing.T) {
	const imports = `import {createParseFn, createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
`
	const unnamed = "export const byId = createValidateFn<Record<`id-${string}` & TF.String<{maxLength: 6}>, number>>();\n"
	const named = "type ShortId = `id-${string}` & TF.String<{maxLength: 6}>;\nexport const isId = createValidateFn<ShortId>();\n"
	calls := map[string]string{
		"static":  "export const parse = createParseFn<Holder>();\n",
		"reflect": "declare const holder: Holder;\nexport const parse = createParseFn(holder);\n",
	}
	required := regexp.MustCompile(`const r0:T_\w+=\{id:el0 as T_\w+,`)
	optional := regexp.MustCompile(`r0\.note=el\d+ as T_\w+\}`)
	for order, first := range map[string]string{"unnamed first": unnamed + named, "named first": named + unnamed} {
		for shape, call := range calls {
			t.Run(order+"/"+shape, func(t *testing.T) {
				source := imports + first + "interface Holder {id: ShortId; state: ShortId | 0; note?: ShortId}\n" + call
				session := setupInlineWith(t, map[string]string{"entry.ts": source}, func(_ *program.Options, opts *resolver.Options) {
					opts.EmitMode = constants.EmitTS
				})
				resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"entry.ts"}, IncludeEntryModules: true})
				if resp.Error != "" {
					t.Fatal(resp.Error)
				}
				var module string
				for _, text := range resp.EntryModules {
					if strings.Contains(text, "familyTag:'prs'") && strings.Contains(text, "typeName:'Holder'") {
						module = text
					}
				}
				for _, want := range []*regexp.Regexp{required, optional} {
					if !want.MatchString(module) {
						t.Errorf("no %s in %s", want, module)
					}
				}
			})
		}
	}
}
