package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// Parse loads the user's own rewrite, which is one entry whatever the options parse is compiled with.
func TestParse_LoadsTheOwnRewriteOfAType(t *testing.T) {
	const source = `import {createParseFn, overrideFormatTransform} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
type Own = TF.String<{maxLength: 47; mockSamples: ['A']}>;
overrideFormatTransform<Own>((value) => value);
declare const own: {name: Own};
export const parse = `
	for name, call := range map[string]string{"static": "createParseFn<{name: Own}>()", "reflect": "createParseFn(own)"} {
		for _, mode := range []string{"", constants.NumberModeTypeof} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				session := setupInlineWith(t, map[string]string{"a.ts": source + call + ";\n"}, func(_ *program.Options, opts *resolver.Options) {
					opts.ValidateDefaults = resolver.ValidateDefaults{NumberMode: mode}
				})
				for path, module := range scanWithModules(t, session, []string{"a.ts"}).EntryModules {
					if strings.Contains(module, "=[3,") {
						t.Errorf("%s stands for a function that is missing:\n%s", path, module)
					}
				}
			})
		}
	}
}
