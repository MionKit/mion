package twoswitches

// shape is a small fixture enum closed by a count constant.
type shape int

const (
	shapeA shape = iota
	shapeB
	shapeC
	shapeCount
)

//mion:every-kind TestShape_EveryKindHasARow
func shapeName(value, other shape) string {
	switch value {
	case shapeA, shapeB, shapeC:
	}
	switch other {
	case shapeA, shapeB, shapeC:
	}
	panic("unreachable")
}
