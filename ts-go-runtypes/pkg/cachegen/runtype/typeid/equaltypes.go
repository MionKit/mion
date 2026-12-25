package typeid

import "github.com/microsoft/typescript-go/shim/checker"

// A tuple merge asks if two slot types are one type (tuplemerge.go), and inside a cycle the answer decides the very ids
// it is about. So a question is answered on its own, from the two types alone: every question met on the way is assumed
// true, the ids are computed under that, and a question whose two ids differ turns false for good, until none does.
// Two types that are equal only while another pair differs may so be called different: the merge is then never, which
// refuses values and never lets a wrong one pass.
// The id side and the projection ask the same function, so they cannot merge differently.

type typePair struct{ left, right *checker.Type }

// equality is one question being answered: the questions met so far, in the order met.
type equality struct {
	pairs []typePair
	holds map[typePair]bool
}

func (question *equality) assume(pair typePair) bool {
	holds, known := question.holds[pair]
	if !known {
		question.pairs = append(question.pairs, pair)
		question.holds[pair] = true
		return true
	}
	return holds
}

// EqualTypes reports whether two types get one id, whatever this computer walked before.
func (computer *Computer) EqualTypes(left, right *checker.Type) bool {
	if left == right {
		return true
	}
	if left == nil || right == nil {
		return false
	}
	if !isCompositeType(left) && !isCompositeType(right) {
		return computer.Compute(left) == computer.Compute(right)
	}
	// Known apart without an assumption: a wrong "true" could turn another question false for good.
	if isCompositeType(left) != isCompositeType(right) && (left.Flags()|right.Flags())&checker.TypeFlagsObject != 0 {
		return false
	}
	pair := typePair{left, right}
	if computer.question != nil {
		return computer.question.assume(pair)
	}
	if holds, known := computer.equal[pair]; known {
		return holds
	}
	question := &equality{holds: map[typePair]bool{}}
	question.assume(pair)
	settled, allHold := false, true
	for !settled {
		// One computer per round: its cached ids rest on that round's assumptions.
		round := New(computer.typeChecker).SetEnvironment(computer.environment)
		round.question = question
		var differ []typePair
		for i := 0; i < len(question.pairs); i++ {
			met := question.pairs[i]
			if question.holds[met] && round.Compute(met.left) != round.Compute(met.right) {
				differ = append(differ, met)
			}
			if round.depthExceeded {
				computer.depthExceeded, computer.depthCulprit = true, round.depthCulprit
				return false
			}
		}
		for _, met := range differ {
			question.holds[met] = false
			allHold = false
		}
		settled = len(differ) == 0
	}
	if computer.equal == nil {
		computer.equal = map[typePair]bool{}
	}
	computer.equal[pair] = question.holds[pair]
	if allHold {
		for _, met := range question.pairs {
			computer.equal[met] = true
		}
	}
	return question.holds[pair]
}

func isCompositeType(tsType *checker.Type) bool {
	return tsType.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsUnionOrIntersection|checker.TypeFlagsInstantiable) != 0
}
