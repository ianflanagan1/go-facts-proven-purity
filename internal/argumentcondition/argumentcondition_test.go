package argumentcondition_test

import (
	"testing"

	"github.com/ianflanagan1/go-facts-proven-purity/internal/argumentcondition"
)

func TestAConditionTheCheckCanShowIsParsedWithItsKindAndItsParameter(t *testing.T) {
	t.Parallel()
	cases := map[string]argumentcondition.Kind{
		"not-null":          argumentcondition.KindNotNull,
		"holds-no-identity": argumentcondition.KindHoldsNoIdentity,
		"supplies-no-code":  argumentcondition.KindSuppliesNoCode,
	}
	for name, kind := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			condition, err := argumentcondition.ParseCondition(name, "v")
			if err != nil {
				t.Fatalf("ParseCondition(%q, %q) failed: %v", name, "v", err)
			}
			if condition.Kind != kind || condition.Parameter != "v" {
				t.Errorf("ParseCondition(%q, %q) = %s on %q, want %s on %q",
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
			if _, err := argumentcondition.ParseCondition(given[0], given[1]); err == nil {
				t.Errorf("ParseCondition(%q, %q) succeeded, want it refused", given[0], given[1])
			}
		})
	}
}
