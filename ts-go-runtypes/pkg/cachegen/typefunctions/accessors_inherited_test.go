package typefunctions

import "testing"

// TestIsInheritedPropertyName_EveryObjectPrototypeMember: each name `({})` answers from Object.prototype takes the
// own-key test; `__proto__` is dropped as a member, and an ordinary name never is inherited.
func TestIsInheritedPropertyName_EveryObjectPrototypeMember(t *testing.T) {
	inherited := []string{
		"__defineGetter__", "__defineSetter__", "__lookupGetter__", "__lookupSetter__", "constructor", "hasOwnProperty",
		"isPrototypeOf", "propertyIsEnumerable", "toLocaleString", "toString", "valueOf",
	}
	for _, name := range inherited {
		if !isInheritedPropertyName(name) {
			t.Errorf("%s: an absent key reads Object.prototype.%s, so it needs the own-key test", name, name)
		}
	}
	for _, name := range []string{"__proto__", "prototype", "name", "length", "a"} {
		if isInheritedPropertyName(name) {
			t.Errorf("%s: not an Object.prototype member read through `({})`", name)
		}
	}
}
