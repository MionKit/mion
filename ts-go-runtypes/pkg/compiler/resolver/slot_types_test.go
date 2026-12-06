package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The marker slot types are the entry the build injects, intersected with the brand. The scanner must still read
// `T` from them exactly, `undefined` included: an optional brand adds `undefined`, and a slot type that split into a
// union once lost the marker's name and turned `T = undefined` into `never`.

func TestSlotType_UndefinedStatic(t *testing.T) {
	_, tn := resolveInline(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<undefined>();
`)
	if tn.Kind != reflection.KindUndefined {
		t.Fatalf("getRunTypeId<undefined>() resolved kind %d, want undefined", tn.Kind)
	}
}

func TestSlotType_UndefinedReflect(t *testing.T) {
	_, tn := resolveInline(t, `import {getRunTypeId} from '@mionjs/run-types';
const u: undefined = undefined;
getRunTypeId(u);
`)
	if tn.Kind != reflection.KindUndefined {
		t.Fatalf("getRunTypeId(u) resolved kind %d, want undefined", tn.Kind)
	}
}

// A wrapper's own InjectRunTypeId slot, both call shapes, one id.
func TestSlotType_WrapperFormEquivalence(t *testing.T) {
	const wrapper = `import {type InjectRunTypeId} from '@mionjs/run-types';
export function idOf<T>(_value?: T, id?: InjectRunTypeId<T>): unknown { return id; }
`
	r := setupInline(t, map[string]string{
		"wrapper.ts": wrapper,
		"static.ts":  "import {idOf} from './wrapper.ts';\nidOf<undefined>();\n",
		"reflect.ts": "import {idOf} from './wrapper.ts';\nconst u: undefined = undefined;\nidOf(u);\n",
	})
	static := resolveFile(t, r, "static.ts")
	reflect := resolveFile(t, r, "reflect.ts")
	if static.Kind != reflection.KindUndefined || reflect.Kind != reflection.KindUndefined {
		t.Fatalf("wrapper slot resolved kinds %d / %d, want undefined", static.Kind, reflect.Kind)
	}
	if static.ID != reflect.ID {
		t.Fatalf("static and reflect wrapper calls differ: %q vs %q", static.ID, reflect.ID)
	}
}

// A function-family slot (createValidateFn's InjectTypeFnArgs), both call shapes, one id.
func TestSlotType_FnFamilyFormEquivalence(t *testing.T) {
	r := setupInline(t, map[string]string{
		"static.ts":  "import {createValidateFn} from '@mionjs/run-types';\ncreateValidateFn<undefined>();\n",
		"reflect.ts": "import {createValidateFn} from '@mionjs/run-types';\nconst u: undefined = undefined;\ncreateValidateFn(u);\n",
	})
	static := resolveFile(t, r, "static.ts")
	reflect := resolveFile(t, r, "reflect.ts")
	if static.Kind != reflection.KindUndefined || reflect.Kind != reflection.KindUndefined {
		t.Fatalf("createValidateFn slot resolved kinds %d / %d, want undefined", static.Kind, reflect.Kind)
	}
	if static.ID != reflect.ID {
		t.Fatalf("static and reflect createValidateFn calls differ: %q vs %q", static.ID, reflect.ID)
	}
}

// PureFunction admits the injected entry too; the scanner still finds the slot and replaces the inline function.
func TestSlotType_PureFunctionStillDetected(t *testing.T) {
	r := setupInline(t, map[string]string{
		"a.ts": "import {registerPureFn} from '@mionjs/run-types/runtime';\nexport const shout = registerPureFn((text: string) => text.toUpperCase());\n",
	})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}})
	if resp.Error != "" {
		t.Fatal(resp.Error)
	}
	for _, replacement := range resp.Replacements {
		if strings.Contains(replacement.Text, "__rt_pf") {
			return
		}
	}
	t.Fatalf("no pure-fn entry replaced the inline function: %+v", resp.Replacements)
}
