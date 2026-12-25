package typeid

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/loops"
)

// A tuple merge asks if two slot types are one type (tuplemerge.go), and inside a cycle the answer decides the very ids
// it compares. So a question is answered from its two types alone: ids are computed as if every question met on the way
// holds, and an answer is final only once every question it rests on is. Questions that rest on each other settle
// together: all hold, or those whose ids differ do not and the rest are computed again. A wrong assumption can make two
// equal types differ, so types that differ outside their tuples are told apart before anything is assumed. What is left:
// two types that are one only if another pair of the same loop differs inside a tuple are called different. The id side and the projection both ask EqualTypes,
// so they cannot merge differently.

type typePair struct{ left, right *checker.Type }

// question is one pair being compared; restsOn lists the open questions its ids asked about.
type question struct {
	typePair
	stale   bool
	differs bool
	restsOn []typePair
}

// equality answers one question at a time. A final answer depends on its two types alone, so it outlives the question.
type equality struct {
	final map[typePair]bool
	queue []*question
	// open is each question's position in queue.
	open map[typePair]int
	// outline computes ids that are equal for equal types whatever the merges give: a merge gives a tuple or never.
	outline *Computer
}

// ask answers for a computer working out the ids of asker.
func (equality *equality) ask(asker *question, pair typePair) bool {
	if holds, known := equality.final[pair]; known {
		return holds
	}
	if _, known := equality.open[pair]; !known {
		equality.add(&question{typePair: pair, stale: true})
	}
	asker.restsOn = append(asker.restsOn, pair)
	return true
}

func (equality *equality) add(asked *question) {
	equality.open[asked.typePair] = len(equality.queue)
	equality.queue = append(equality.queue, asked)
}

func (equality *equality) outlinesDiffer(left, right *checker.Type) bool {
	outline := equality.outline
	outline.ResetDepthExceeded()
	differ := outline.Compute(left) != outline.Compute(right)
	// Too deep: the comparison itself reports it.
	return differ && !outline.DepthExceeded()
}

// mergeOutline stands for a tuple, never, or a merge of tuples, whatever is added to it (contains checks, a format).
const mergeOutline = "?"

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
	// Apart whatever is assumed, and the outline cannot tell a tuple from never.
	if isCompositeType(left) != isCompositeType(right) && (left.Flags()|right.Flags())&checker.TypeFlagsObject != 0 {
		return false
	}
	if computer.equality == nil {
		outline := New(computer.typeChecker).SetEnvironment(computer.environment)
		outline.outlining = true
		computer.equality = &equality{final: map[typePair]bool{}, outline: outline}
	}
	if computer.equality.outlinesDiffer(left, right) {
		return false
	}
	pair := typePair{left, right}
	if computer.asker != nil {
		return computer.equality.ask(computer.asker, pair)
	}
	equality := computer.equality
	if holds, known := equality.final[pair]; known {
		return holds
	}
	equality.queue, equality.open = nil, map[typePair]int{}
	equality.add(&question{typePair: pair, stale: true})
	for {
		for i := 0; i < len(equality.queue); i++ {
			if asked := equality.queue[i]; asked.stale && !computer.compare(asked) {
				return false
			}
		}
		equality.settle()
		if holds, known := equality.final[pair]; known {
			return holds
		}
	}
}

// compare sets asked.differs; false when a type is too deep for an id.
func (computer *Computer) compare(asked *question) bool {
	// A computer of its own: its cached ids rest on what is assumed now.
	worker := New(computer.typeChecker).SetEnvironment(computer.environment)
	worker.equality, worker.asker = computer.equality, asked
	asked.stale, asked.restsOn = false, nil
	asked.differs = worker.Compute(asked.left) != worker.Compute(asked.right)
	if worker.depthExceeded {
		computer.depthExceeded, computer.depthCulprit = true, worker.depthCulprit
		return false
	}
	return true
}

// settle gives a final answer to every loop of questions that rests on no other open question.
func (equality *equality) settle() {
	restsOn := make([][]int, len(equality.queue))
	for i, asked := range equality.queue {
		for _, other := range asked.restsOn {
			restsOn[i] = append(restsOn[i], equality.open[other])
		}
	}
	for _, loop := range loops.Find(restsOn) {
		ready, holds := true, true
		for _, member := range loop {
			holds = holds && !equality.queue[member].differs
			for _, other := range restsOn[member] {
				ready = ready && (slices.Contains(loop, other) || equality.final[equality.queue[other].typePair])
			}
		}
		for _, member := range loop {
			if asked := equality.queue[member]; ready && (holds || asked.differs) {
				equality.final[asked.typePair] = holds
			}
		}
	}
	queue := equality.queue
	equality.queue, equality.open = nil, map[typePair]int{}
	for _, asked := range queue {
		if _, settled := equality.final[asked.typePair]; settled {
			continue
		}
		equality.add(asked)
		asked.restsOn = slices.DeleteFunc(asked.restsOn, func(other typePair) bool {
			holds, settled := equality.final[other]
			asked.stale = asked.stale || (settled && !holds)
			return settled
		})
	}
}

func isCompositeType(tsType *checker.Type) bool {
	return tsType.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsUnionOrIntersection|checker.TypeFlagsInstantiable) != 0
}
