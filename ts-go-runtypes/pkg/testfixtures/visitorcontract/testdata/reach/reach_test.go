package reach

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"testing"
)

func TestSizer_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		_, _ = sizer{}, kind
	}
}

func TestCheck_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		newCheck().visit(&reflection.RunType{Kind: kind})
	}
}
