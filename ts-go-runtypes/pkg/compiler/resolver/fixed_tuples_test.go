package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
)

const fixedTuplesStatic = `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<[number, string?]>();
`

const fixedTuplesReflect = `import {getRunTypeId} from '@mionjs/run-types';
const pair: [number, string?] = [1];
getRunTypeId(pair);
`

// fixedTuplesID resolves the one getRunTypeId site of source with the fixedTuples wire on or off.
func fixedTuplesID(t *testing.T, source string, fixedTuples bool) string {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"main.ts": source}, func(_ *program.Options, resolverOpts *resolver.Options) {
		resolverOpts.FixedTuples = fixedTuples
	})
	return resolveFile(t, session, "main.ts").ID
}

// TestFixedTuples_StaticFormIdPerMode: `getRunTypeId<T>()` gets another id with the fixedTuples wire on.
func TestFixedTuples_StaticFormIdPerMode(t *testing.T) {
	off, on := fixedTuplesID(t, fixedTuplesStatic, false), fixedTuplesID(t, fixedTuplesStatic, true)
	if off == "" || off == on {
		t.Fatalf("want distinct ids per mode, got off %q on %q", off, on)
	}
}

// TestFixedTuples_ReflectFormIdPerMode: `getRunTypeId(value)` gets another id with the fixedTuples wire on, the same
// id as the static form in each mode.
func TestFixedTuples_ReflectFormIdPerMode(t *testing.T) {
	for _, fixedTuples := range []bool{false, true} {
		static, reflect := fixedTuplesID(t, fixedTuplesStatic, fixedTuples), fixedTuplesID(t, fixedTuplesReflect, fixedTuples)
		if static != reflect {
			t.Errorf("fixedTuples=%v: static %q and reflect %q forms differ", fixedTuples, static, reflect)
		}
	}
	if off, on := fixedTuplesID(t, fixedTuplesReflect, false), fixedTuplesID(t, fixedTuplesReflect, true); off == on {
		t.Fatalf("want distinct ids per mode, both %q", off)
	}
}
