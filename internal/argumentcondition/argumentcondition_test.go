package argumentcondition_test

import (
	"testing"

	"github.com/ianflanagan1/go-facts-proven-purity/internal/argumentcondition"
)

func TestAConditionTheCheckCanShowIsParsedWithItsKindAndItsParameter(t *testing.T) {
	t.Parallel()
	cases := map[string]argumentcondition.Kind{
		"not-null":           argumentcondition.KindNotNull,
		"holds-no-identity":  argumentcondition.KindHoldsNoIdentity,
		"supplies-no-code":   argumentcondition.KindSuppliesNoCode,
		"prints-no-identity": argumentcondition.KindPrintsNoIdentity,
	}
	for name, kind := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			condition, err := argumentcondition.ParseOnParameter(name, "v")
			if err != nil {
				t.Fatalf("ParseOnParameter(%q, %q) failed: %v", name, "v", err)
			}
			if condition.Kind != kind || condition.Parameter != "v" {
				t.Errorf("ParseOnParameter(%q, %q) = %s on %q, want %s on %q",
					name, "v", condition.Kind, condition.Parameter, kind, "v")
			}
		})
	}
}

func TestAConditionTheCheckCannotShowIsRefused(t *testing.T) {
	t.Parallel()
	cases := map[string][2]string{
		"one of a kind the check doesn't know": {"non-negative", "n"},
		"one with no name":                     {"", "v"},
		"one about no parameter":               {"not-null", ""},
	}
	for name, given := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := argumentcondition.ParseOnParameter(given[0], given[1]); err == nil {
				t.Errorf("ParseOnParameter(%q, %q) succeeded, want it refused", given[0], given[1])
			}
		})
	}
}

func TestAConditionOnAFormatIsParsedWithItsParametersAndItsVerbs(t *testing.T) {
	t.Parallel()
	condition, err := argumentcondition.ParseOnFormat("a", "format", []string{"v", "X", "w"})
	if err != nil {
		t.Fatal(err)
	}
	if condition.Operands != "a" || condition.Format != "format" || condition.ErrorVerbs != "vXw" {
		t.Errorf("got operands %q, format %q and verbs %q, want a, format and vXw", condition.Operands, condition.Format, condition.ErrorVerbs)
	}
}

func TestAConditionOnAFormatThatLacksAPartIsRefused(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		operands string
		format   string
		verbs    []string
	}{
		"no operands":                    {"", "format", []string{"v"}},
		"no format":                      {"a", "", []string{"v"}},
		"no verb":                        {"a", "format", nil},
		"an empty verb":                  {"a", "format", []string{"v", ""}},
		"a verb with a flag":             {"a", "format", []string{"#v"}},
		"a verb that isn't a letter":     {"a", "format", []string{"%"}},
		"several verbs written together": {"a", "format", []string{"vs"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := argumentcondition.ParseOnFormat(c.operands, c.format, c.verbs); err == nil {
				t.Error("it succeeded, want it refused")
			}
		})
	}
}
