package typeid

import "testing"

func TestDigestID_HoldsNoSalt(t *testing.T) {
	// The plain SHA-256 of "abc".
	const want = "#ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := digestID("abc"); got != want {
		t.Errorf("the JSON numbers union members by this text, so it may not change between releases: got %s, want %s", got, want)
	}
}
