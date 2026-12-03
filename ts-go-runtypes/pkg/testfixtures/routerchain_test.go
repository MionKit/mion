package testfixtures

import (
	"os"
	"strings"
	"testing"
)

// TestRouterChainDTS_SpellsTheShippedChainTypes: the stub the chain tests use still spells the real carrier and member.
func TestRouterChainDTS_SpellsTheShippedChainTypes(t *testing.T) {
	compact := func(text string) string { return strings.Join(strings.Fields(text), "") }
	for _, pin := range RouterChainPins {
		shipped, err := os.ReadFile(Repo(pin.File))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(compact(string(shipped)), compact(pin.Spelling)) {
			t.Errorf("%s no longer spells %q", pin.File, pin.Spelling)
		}
		if !strings.Contains(compact(RouterChainDTS), compact(pin.Spelling)) {
			t.Errorf("RouterChainDTS no longer spells %q", pin.Spelling)
		}
	}
}
