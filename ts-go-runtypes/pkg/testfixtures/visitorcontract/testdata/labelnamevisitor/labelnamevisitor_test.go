package labelnamevisitor

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"testing"
)

func TestWalk_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		walk(&reflection.RunType{Kind: kind})
	}
}
