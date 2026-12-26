package defaultcase

// shape is a small fixture enum closed by a count constant.
type shape int

const (
	shapeA shape = iota
	shapeB
	shapeC
	shapeCount
)

//mion:every-kind TestShape_EveryKindHasARow
func shapeName(value shape) string {
	switch value {
	case shapeA, shapeB, shapeC:
		return "known"
	default:
		return "other"
	}
}
