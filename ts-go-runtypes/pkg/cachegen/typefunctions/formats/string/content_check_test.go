package string

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
)

// The decode names the check's own parameter, whatever the value is called: `a` also starts `atob`.
func TestJSONContentCheck_DecodesItsOwnParameter(t *testing.T) {
	params := map[string]any{"contentMediaType": "application/json", "contentEncoding": "base64"}
	got := stringFormatEmitter{}.EmitValidateCheck(annotationOf("stringFormat", params), codenode.Argument("a"), newCardStubCtx()).Src()
	if want := "((s) => {try {JSON.parse(atob(s));return true;} catch (e) {if (e instanceof RangeError) throw e;return false;}})(a)"; !strings.Contains(got, want) {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
