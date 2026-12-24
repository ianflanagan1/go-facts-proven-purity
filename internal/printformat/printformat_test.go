package printformat_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ianflanagan1/go-facts-proven-purity/internal/printformat"
)

func TestEachOperandOfAFormatIsPrintedByTheVerbInItsPlace(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		format string
		verbs  []string
	}{
		"no verb":                       {"failed", nil},
		"one":                           {"opening: %w", []string{"w"}},
		"several":                       {"%s-%d: %v", []string{"s", "d", "v"}},
		"a percent sign":                {"100%% %v", []string{"v"}},
		"a percent sign with a width":   {"%5% %v", []string{"v"}},
		"flags":                         {"%+v %-s % x %0d", []string{"v", "s", "x", "d"}},
		"the # flag":                    {"%#v %+#x", []string{"#v", "#x"}},
		"a width and a precision":       {"%8.3f %.2s %.v %08d", []string{"f", "s", "v", "d"}},
		"a verb outside ASCII":          {"%é %v", []string{"é", "v"}},
		"a point that ends the format":  {"%.", []string{"."}},
		"a format cut short":            {"%v %", []string{"v"}},
		"a format cut short at a width": {"%v %-12.3", []string{"v"}},
		"a verb that fmt doesn't know":  {"%! %v", []string{"!", "v"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			verbs, inOrder := printformat.OperandVerbs(c.format)
			if !inOrder {
				t.Fatalf("OperandVerbs(%q) refused it, want %q", c.format, c.verbs)
			}
			if !slices.Equal(verbs, c.verbs) {
				t.Errorf("OperandVerbs(%q) = %q, want %q", c.format, verbs, c.verbs)
			}
		})
	}
}

func TestAFormatThatTakesOperandsOutOfTurnIsRefused(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"an operand by its index":             "%[2]v %v",
		"an index after a width":              "%8[1]v",
		"a width from an operand":             "%*v",
		"a precision from an operand":         "%.*v",
		"an indexed width":                    "%[1]*v",
		"a width too large for fmt":           "%12345678v",
		"a precision too large for fmt":       "%.12345678v",
		"one such verb after others in order": "%v %s %[1]v",
	}
	for name, format := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if verbs, inOrder := printformat.OperandVerbs(format); inOrder {
				t.Errorf("OperandVerbs(%q) = %q, true, want it refused", format, verbs)
			}
		})
	}
}

// told is an operand that records the verb and the # flag fmt prints it by.
// The fuzz test holds it as a fmt.Formatter, so the compiler checks Format.
type told struct{ by *[]string }

func (o told) Format(state fmt.State, verb rune) {
	name := string(verb)
	if state.Flag('#') {
		name = "#" + name
	}
	*o.by = append(*o.by, name)
}

// FuzzFmtPrintsEachOperandByTheVerbTheFormatGivesIt holds OperandVerbs to
// what fmt does. An operand that no verb names fmt prints by v. fmt itself
// prints one under %p and %T, with no call of Format.
func FuzzFmtPrintsEachOperandByTheVerbTheFormatGivesIt(f *testing.F) {
	for _, seed := range []string{
		"", "%v", "%+v %#v", "%5.3v%%%s", "%é", "%.", "%", "%v %", "%-08.3x%!", "%#+w", "%.3", "%1000000v", "%999999v", "% ", "%\xff%v", "%0.0.v", "%..v", "%5 v", "%-",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, format string) {
		verbs, inOrder := printformat.OperandVerbs(format)
		if !inOrder || slices.ContainsFunc(verbs, func(v string) bool { return strings.ContainsAny(v, "pTw") }) {
			return
		}
		const operands = 4
		want := slices.Clone(verbs)
		for len(want) < operands {
			want = append(want, "v")
		}
		var by []string
		args := make([]any, operands)
		for i := range args {
			var operand fmt.Formatter = told{by: &by}
			args[i] = operand
		}
		_ = fmt.Sprintf(format, args...)
		if !slices.Equal(by, want[:operands]) {
			t.Errorf("fmt printed the operands of %q by %q, OperandVerbs says %q", format, by, want[:operands])
		}
	})
}
