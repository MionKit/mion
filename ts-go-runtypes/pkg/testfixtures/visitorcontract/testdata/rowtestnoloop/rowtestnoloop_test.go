package rowtestnoloop

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"testing"
)

func TestWalk_EveryKindHasARow(t *testing.T) {
	walkVisitor(&reflection.RunType{Kind: reflection.KindString})
}

func TestColor_EveryKindHasARow(t *testing.T) {
	colorName(red)
}

// Looping every RunType kind does not loop shape.
func TestShape_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		shapeName(shapeA)
	}
}
