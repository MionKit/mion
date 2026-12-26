package missingmembers

import "testing"

func TestShapeName_EveryKindHasARow(t *testing.T) {
	for value := shapeA; value < shapeCount; value++ {
		shapeName(value)
	}
}

func TestColorName_EveryKindHasARow(t *testing.T) {
	for _, value := range []color{red, green} {
		colorName(value)
	}
}
