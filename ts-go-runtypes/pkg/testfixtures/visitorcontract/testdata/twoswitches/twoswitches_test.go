package twoswitches

import "testing"

func TestShape_EveryKindHasARow(t *testing.T) {
	for value := shapeA; value < shapeCount; value++ {
		shapeName(value, value)
	}
}
