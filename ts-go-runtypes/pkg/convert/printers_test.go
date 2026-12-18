package convert

import (
	"reflect"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// An embedded printer would answer a kind its output never chose, so each output spells all of them.
func TestPrinters_EmbedNothing(t *testing.T) {
	for _, printer := range []typeprint.Printer{&sourceTypePrinter{}, &declTypePrinter{}, &dataOnlyPrinter{}} {
		typ := reflect.TypeOf(printer).Elem()
		for i := range typ.NumField() {
			if typ.Field(i).Anonymous {
				t.Errorf("%s embeds %s", typ.Name(), typ.Field(i).Type)
			}
		}
	}
}
