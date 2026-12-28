package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

const mockGeneratorTypes = `import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
declare module '@mionjs/run-types/formats' {
  interface CustomMockGenerators {
    mine: true;
  }
}
type T = {place: TF.String<{generator: 'city'; maxLength: MAX}>; own: TF.String<{generator: 'mine'; maxLength: MAX}> | TF.Email<{maxLength: 1MAX}>};
`

// TestMockGenerator_OnlyTheNamedWords: a word list is large, so a type loads those of the names it uses. A name
// registered at run time loads none, and a second build reads the same text from the cache.
func TestMockGenerator_OnlyTheNamedWords(t *testing.T) {
	source := func(site, limit string) string {
		return strings.ReplaceAll(mockGeneratorTypes, "MAX", limit) + site
	}
	for shape, site := range mockCallShapes {
		for _, mode := range []constants.EmitMode{constants.EmitTS, constants.EmitCode} {
			modules, _ := driftScan(t, source(site, "9"), "", mode, 0)
			all := ""
			for name, module := range modules {
				all += name + "\n" + module
			}
			if !strings.Contains(all, purefnids.CityShapes) {
				t.Errorf("%s: the city words are missing", shape)
			}
			for _, unread := range []string{purefnids.CountryShapes, purefnids.EmailShapes, purefnids.LoremIpsumShapes, purefnids.StateShapes} {
				if strings.Contains(all, unread) {
					t.Errorf("%s: loads %s, which no type names", shape, purefnids.NameOf(unread))
				}
			}
			expectWarmEqualsCold(t, source(site, "9"), source(site, "9"), mode, 0)
			expectWarmEqualsCold(t, source(site, "9"), source(site, "8"), mode, 0)
		}
	}
}
