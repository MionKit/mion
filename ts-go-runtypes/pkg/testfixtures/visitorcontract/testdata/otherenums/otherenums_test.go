package otherenums

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"testing"
)

func TestShape_EveryKindHasARow(t *testing.T) {
	for value := shapeA; value < shapeCount; value++ {
		shapeVisitor(value, 0)
	}
}

func TestColor_EveryKindHasARow(t *testing.T) {
	for _, value := range []color{red, green} {
		colorName(value)
	}
}

func TestRootOnly_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		rootOnlyVisitor()
	}
}

func TestRootOnlyAll_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		rootOnly()
	}
}
