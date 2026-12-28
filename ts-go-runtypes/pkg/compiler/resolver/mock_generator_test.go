package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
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

// Word lists are large, so a type loads only those of the names it uses.
func TestMockGenerator_OnlyTheNamedWords_Static(t *testing.T) { expectOnlyTheNamedWords(t, "static") }
func TestMockGenerator_OnlyTheNamedWords_Value(t *testing.T)  { expectOnlyTheNamedWords(t, "value") }

func expectOnlyTheNamedWords(t *testing.T, shape string) {
	t.Helper()
	source := func(limit string) string {
		return strings.ReplaceAll(mockGeneratorTypes, "MAX", limit) + mockCallShapes[shape]
	}
	for _, mode := range []constants.EmitMode{constants.EmitTS, constants.EmitCode} {
		modules, _ := driftScan(t, source("9"), "", mode, 0)
		loads := func(id string) bool {
			_, ok := modules[entrymodules.ModuleName(id, entrymodules.KindPureFn)]
			return ok
		}
		if !loads(purefnids.CityShapes) {
			t.Error("the city words are missing")
		}
		for _, unread := range []string{purefnids.CountryShapes, purefnids.EmailShapes, purefnids.LoremIpsumShapes, purefnids.StateShapes} {
			if loads(unread) {
				t.Errorf("loads %s, which no type names", purefnids.NameOf(unread))
			}
		}
		expectWarmEqualsCold(t, source("9"), source("9"), mode, 0)
		expectWarmEqualsCold(t, source("9"), source("8"), mode, 0)
	}
}
