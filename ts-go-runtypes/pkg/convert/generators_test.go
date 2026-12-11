package convert

import (
	"reflect"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// An embedded generator would answer a kind its output never chose, so each output spells all of them.
func TestGenerators_EmbedNothing(t *testing.T) {
	for _, gen := range []typeprint.Generator{&sourceTypeGen{}, &declGen{}, &dataOnlyGen{}, &cloneWireGen{}} {
		typ := reflect.TypeOf(gen).Elem()
		for i := range typ.NumField() {
			if typ.Field(i).Anonymous {
				t.Errorf("%s embeds %s", typ.Name(), typ.Field(i).Type)
			}
		}
	}
}
