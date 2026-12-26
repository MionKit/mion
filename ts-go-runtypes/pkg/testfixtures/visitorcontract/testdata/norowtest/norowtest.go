package norowtest

//mion:visitor TestMissing_EveryKindHasARow
func rootOnlyVisitor() bool { return true }

//mion:every-kind TestMissingToo_EveryKindHasARow
func rootOnly() bool { return true }
