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
	condition, err := argumentcondition.ParseOnFormat("a", "format", []string{"v", "X", "w"}, []string{"T"}, []string{"p", "P"})
	if err != nil {
		t.Fatal(err)
	}
	if condition.Operands != "a" || condition.Format != "format" {
		t.Errorf("got operands %q and format %q, want a and format", condition.Operands, condition.Format)
	}
	if condition.ErrorVerbs != "vXw" || condition.TypeVerbs != "T" || condition.IdentityVerbs != "pP" {
		t.Errorf("got error verbs %q, type verbs %q and identity verbs %q, want vXw, T and pP", condition.ErrorVerbs, condition.TypeVerbs, condition.IdentityVerbs)
	}
}

func TestAConditionOnAFormatCanSayThatNoVerbPrintsATypeOrAnIdentity(t *testing.T) {
	t.Parallel()
	condition, err := argumentcondition.ParseOnFormat("a", "format", []string{"v"}, []string{}, []string{})
	if err != nil {
		t.Fatal(err)
	}
	if condition.TypeVerbs != "" || condition.IdentityVerbs != "" {
		t.Errorf("got type verbs %q and identity verbs %q, want none", condition.TypeVerbs, condition.IdentityVerbs)
	}
}

func TestAConditionOnAFormatThatLacksAPartIsRefused(t *testing.T) {
	t.Parallel()
	letter := []string{"v"}
	cases := map[string]struct {
		operands      string
		format        string
		errorVerbs    []string
		typeVerbs     []string
		identityVerbs []string
	}{
		"no operands":                    {"", "format", letter, letter, letter},
		"no format":                      {"a", "", letter, letter, letter},
		"no error verb":                  {"a", "format", nil, letter, letter},
		"nothing on type verbs":          {"a", "format", letter, nil, letter},
		"nothing on identity verbs":      {"a", "format", letter, letter, nil},
		"an empty verb":                  {"a", "format", []string{"v", ""}, letter, letter},
		"a verb with a flag":             {"a", "format", []string{"#v"}, letter, letter},
		"a verb that isn't a letter":     {"a", "format", []string{"%"}, letter, letter},
		"several verbs written together": {"a", "format", []string{"vs"}, letter, letter},
		"a type verb with a flag":        {"a", "format", letter, []string{"#T"}, letter},
		"an identity verb with a flag":   {"a", "format", letter, letter, []string{"#p"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := argumentcondition.ParseOnFormat(c.operands, c.format, c.errorVerbs, c.typeVerbs, c.identityVerbs); err == nil {
				t.Error("it succeeded, want it refused")
			}
		})
	}
}
