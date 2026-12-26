package string

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/formatstest"
)

// The decode names the check's own parameter, whatever the value is called: `a` also starts `atob`.
func TestJSONContentCheck_DecodesItsOwnParameter(t *testing.T) {
	params := map[string]any{"contentMediaType": "application/json", "contentEncoding": "base64"}
	ctx := formatstest.NewContext()
	got := stringFormatEmitter{}.EmitValidateCheck(annotationOf("stringFormat", params), codenode.Argument("a"), ctx).Src()
	want := "const okJson0=function(s){try{JSON.parse(atob(s));return true}catch{return false}}"
	if !strings.Contains(got, "okJson0(a)") || ctx.Items["okJson0"] != want {
		t.Fatalf("got  %s with %s\nwant okJson0(a) with %s", got, ctx.Items["okJson0"], want)
	}
}
