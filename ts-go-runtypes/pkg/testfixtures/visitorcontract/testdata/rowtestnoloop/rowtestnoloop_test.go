package rowtestnoloop

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"testing"
)

func TestWalk_EveryKindHasARow(t *testing.T) {
	walkVisitor(&reflection.RunType{Kind: reflection.KindString})
}
