package typefunctions

import (
	"strings"
	"testing"

	_ "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/all"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// bigintDecodeShapes covers every place a bigint decoder runs.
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

// Past 2^53 a JSON number has already lost digits, so it must never become a bigint.
func TestBigintRestore_OnlyTheDigitStringConverts(t *testing.T) {
	for label, dump := range bigintDecodeShapes() {
		for _, fam := range jsonDecodeFamilies {
			body := renderModule(t, dump, fam)
			hasRestoreGuard := strings.Contains(body, "=== 'string' && reBigWire.test(")
			hasParseGuard := strings.Contains(body, "!== 'string'") && strings.Contains(body, "!reBigWire.test(")
			if !hasRestoreGuard && !hasParseGuard {
				t.Errorf("[%s %s] the bigint restore must require the digit string; got:\n%s", fam, label, body)
			}
			if strings.Contains(body, "Number.isInteger(") {
				t.Errorf("[%s %s] a JSON number must not convert to a bigint; got:\n%s", fam, label, body)
			}
		}
	}
}
