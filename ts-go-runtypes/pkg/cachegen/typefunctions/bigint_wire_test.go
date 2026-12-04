package typefunctions

import (
	"strings"
	"testing"

	_ "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/all"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// bigintDecodeShapes: every place a bigint decoder runs, keyed by a label.
func bigintDecodeShapes() map[string]protocol.Dump {
	big := func() *reflection.RunType { return &reflection.RunType{ID: "big", Kind: reflection.KindBigInt} }
	formatted := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "bigintFormat", Params: map[string]any{"min": "0"}}}
	return map[string]protocol.Dump{
		"bare":    {RunTypes: []*reflection.RunType{big()}},
		"object":  objWithProp(big(), false),
		"union":   unionDump(big(), mkStr()),
		"literal": {RunTypes: []*reflection.RunType{{ID: "lbig", Kind: reflection.KindLiteral, Literal: "12", Flags: []string{"bigint"}}}},
		"format":  {RunTypes: []*reflection.RunType{formatted}},
	}
}

// A JSON number never becomes a bigint: past 2^53 it has already lost digits, so only the digit string converts.
func TestBigintRestore_OnlyTheDigitStringConverts(t *testing.T) {
	for label, dump := range bigintDecodeShapes() {
		for _, fam := range jsonDecodeFamilies {
			body := renderModule(t, dump, fam)
			if !strings.Contains(body, "=== 'string' && reBigWire.test(") {
				t.Errorf("[%s %s] the bigint restore must require the digit string; got:\n%s", fam, label, body)
			}
			if strings.Contains(body, "Number.isInteger(") {
				t.Errorf("[%s %s] a JSON number must not convert to a bigint; got:\n%s", fam, label, body)
			}
		}
	}
}
