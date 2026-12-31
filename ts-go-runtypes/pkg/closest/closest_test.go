package closest

import "testing"

func TestName(t *testing.T) {
	candidates := []string{"min", "max", "maxLength", "minLength", "lowercase"}
	for unknown, want := range map[string]string{
		"maxLenght": "maxLength",
		"MAXLENGTH": "maxLength",
		"mni":       "min",
		"mn":        "min",
		"mxa":       "max",
		"lowrcase":  "lowercase",
		"color":     "",
		"":          "",
	} {
		if got := Name(unknown, candidates); got != want {
			t.Errorf("Name(%q) = %q, want %q", unknown, got, want)
		}
	}
}
