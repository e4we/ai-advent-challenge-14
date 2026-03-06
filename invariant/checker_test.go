package invariant

import "testing"

func assertEqual(t *testing.T, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRule_Check_Match(t *testing.T) {
	t.Parallel()
	r := Rule{Description: "no panic", Severity: "error", Pattern: `panic\(`}
	if err := r.Compile(); err != nil {
		t.Fatal(err)
	}
	// Pattern found → invariant violated → Check returns false.
	assertEqual(t, r.Check("panic(\"oh no\")"), false)
}

func TestRule_Check_NoMatch(t *testing.T) {
	t.Parallel()
	r := Rule{Description: "no panic", Severity: "error", Pattern: `panic\(`}
	if err := r.Compile(); err != nil {
		t.Fatal(err)
	}
	assertEqual(t, r.Check("clean code"), true)
}

func TestChecker_MixedSeverity(t *testing.T) {
	t.Parallel()
	errRule := Rule{Description: "no eval", Severity: "error", Pattern: `eval\(`}
	warnRule := Rule{Description: "avoid println", Severity: "warning", Pattern: `println\(`}
	if err := errRule.Compile(); err != nil {
		t.Fatal(err)
	}
	if err := warnRule.Compile(); err != nil {
		t.Fatal(err)
	}

	c := Checker{Rules: []Rule{errRule, warnRule}}
	passed, errs, warns := c.Check("eval(x); println(y)")

	assertEqual(t, passed, false)
	assertEqual(t, len(errs), 1)
	assertEqual(t, len(warns), 1)
}
