package otherenums

// shape is a small fixture enum closed by a count constant.
type shape int

const (
	shapeA shape = iota
	shapeB
	shapeC
	shapeCount
)

// color has no count constant: a row test names each member instead.
type color int

const (
	red color = iota
	green
)

//mion:visitor TestShape_EveryKindHasARow
func shapeVisitor(value shape, depth int) int {
	switch value {
	case shapeA, shapeB:
		return depth
	case shapeC:
		return shapeVisitor(shapeA, depth+1)
	}
	panic("unreachable")
}

//mion:every-kind TestColor_EveryKindHasARow
func colorName(value color) string {
	switch value {
	case red:
		return "red"
	case green:
		return "green"
	}
	panic("unreachable")
}

// rootOnlyVisitor answers every kind alike: no switch, still a row test.
//
//mion:visitor TestRootOnly_EveryKindHasARow
func rootOnlyVisitor() bool { return true }

// rootOnly is the every-kind twin of rootOnlyVisitor.
//
//mion:every-kind TestRootOnlyAll_EveryKindHasARow
func rootOnly() bool { return true }
