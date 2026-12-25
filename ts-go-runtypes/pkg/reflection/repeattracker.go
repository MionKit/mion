package reflection

// maxRepeatedNodes is the largest type a text may hold twice: copies double at every level of a type that repeats inside itself.
// Nodes, not characters: a long pattern of a text format repeats without doubling.
const maxRepeatedNodes = 32

// RepeatTracker finds the large types one generated text would hold twice. Only a whole first pass can tell, and by then
// it wrote one copy: the caller writes the text again with Repeated as the next tracker's Shared.
type RepeatTracker struct {
	// Shared is every type the text only refers to.
	Shared map[string]bool
	// Repeated is every large type met again after the text already held it.
	Repeated map[string]bool

	nodes int
	large map[string]bool
}

func NewRepeatTracker(shared map[string]bool) *RepeatTracker {
	return &RepeatTracker{Shared: shared, Repeated: map[string]bool{}, large: map[string]bool{}}
}

// Open counts one written node and returns the mark its Close takes.
func (tracker *RepeatTracker) Open() int {
	tracker.nodes++
	return tracker.nodes
}

// Close ends the type opened at mark, whose size is every node opened since, itself included.
func (tracker *RepeatTracker) Close(id string, mark int) {
	if id != "" && tracker.nodes-mark+1 > maxRepeatedNodes {
		tracker.large[id] = true
	}
}

// MustRefer reports whether the text must refer to id instead of writing it out.
func (tracker *RepeatTracker) MustRefer(id string) bool {
	if tracker.large[id] {
		tracker.Repeated[id] = true
	}
	return tracker.Shared[id] || tracker.large[id]
}
