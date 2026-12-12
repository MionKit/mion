package diagnostics

import "testing"

func TestResolveLevels(t *testing.T) {
	if show, err := ResolveLevels(""); err != nil || show {
		t.Errorf("unset must hide Info; got show=%v err=%v", show, err)
	}
	if show, err := ResolveLevels(levelsAll); err != nil || !show {
		t.Errorf("%q must show Info; got show=%v err=%v", levelsAll, show, err)
	}
	if _, err := ResolveLevels("warning"); err == nil {
		t.Error("an unknown value must error, a typo would otherwise read as working")
	}
}

func TestShownHidesOnlyInfo(t *testing.T) {
	for _, level := range []Level{LevelError, LevelRuntimeError, LevelDevError, LevelWarning} {
		if !Shown(Diagnostic{Level: level}, false) {
			t.Errorf("level %d must always show", level)
		}
	}
	if Shown(Diagnostic{Level: LevelInfo}, false) {
		t.Error("Info must be hidden by default")
	}
	if !Shown(Diagnostic{Level: LevelInfo}, true) {
		t.Error("Info must show with levels: all")
	}
}

func TestResolveLogStyle(t *testing.T) {
	for value, want := range map[string]bool{"": true, LogStyleGrouped: true, LogStyleLines: false} {
		if grouped, err := ResolveLogStyle(value); err != nil || grouped != want {
			t.Errorf("ResolveLogStyle(%q) = %v, %v; want %v", value, grouped, err, want)
		}
	}
	if _, err := ResolveLogStyle("line"); err == nil {
		t.Error("an unknown value must error, a typo would otherwise read as working")
	}
}

// TestDevErrorActsLikeRuntimeError: the two levels differ only in name, so every rule that reads one reads both.
func TestDevErrorActsLikeRuntimeError(t *testing.T) {
	for level, want := range map[Level]uint8{LevelError: 1, LevelRuntimeError: 2, LevelWarning: 3, LevelInfo: 4, LevelDevError: 5} {
		if uint8(level) != want {
			t.Errorf("level %d moved to %d: the level is numeric on the wire, append a value, never renumber", want, level)
		}
	}
	if severityOf(LevelDevError) != SeverityError {
		t.Error("a DevError prints as an error, like a RuntimeError")
	}
	if LevelLabel(LevelDevError) != "devError" {
		t.Errorf("LevelLabel(LevelDevError) = %q", LevelLabel(LevelDevError))
	}
	for _, code := range []string{CodeVLSymbolRoot, CodeRouteThrowInHandler} {
		if !Downgradeable(code) || !Suppressible(code) {
			t.Errorf("%s must be downgradeable and silenceable", code)
		}
		set, err := ResolveDowngrade([]string{code})
		if err != nil || !set.Downgraded(Diagnostic{Code: code, Level: LevelOf(code)}) {
			t.Errorf("downgradeErrors must lower %s: %v", code, err)
		}
	}
	if !(DowngradeSet{all: true}).Downgraded(Diagnostic{Code: "ext-unknown", Level: LevelDevError}) {
		t.Error("the wildcard must lower a DevError read off the wire")
	}
}
