package missingmembers

type shape int

const (
	shapeA shape = iota
	shapeB
	shapeC
	shapeCount
)

type color int

const (
	red color = iota
	green
)

//mion:every-kind TestShapeName_EveryKindHasARow
func shapeName(value shape) string {
	switch value {
	case shapeA, shapeB:
		return "ab"
	}
	panic("unreachable")
}

//mion:every-kind TestColorName_EveryKindHasARow
func colorName(value color) string {
	switch value {
	case red:
		return "red"
	}
	panic("unreachable")
}
