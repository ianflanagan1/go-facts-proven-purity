// Package argumentcondition holds the conditions on a call's arguments that
// an entry of code-rulebook's operation-catalog gives, of the kinds the
// analyzer can show a call-site meets.
package argumentcondition

import (
	"errors"
	"fmt"
)

// Kind is which condition on an argument a Condition is.
type Kind string

// The kinds of condition the analyzer can show a call-site meets, each
// named as the operation-catalog names it.
const (
	// KindNotNull is not-null: the argument isn't nil.
	KindNotNull Kind = "not-null"
	// KindHoldsNoIdentity is holds-no-identity: the argument is, holds and
	// reaches no value with an identity.
	KindHoldsNoIdentity Kind = "holds-no-identity"
	// KindSuppliesNoCode is supplies-no-code: the argument is, holds and
	// reaches no function and no value of a type with a method.
	KindSuppliesNoCode Kind = "supplies-no-code"
)

// Condition is one condition on the argument of one of an operation's
// parameters, which Parameter names as the operation-catalog does.
type Condition struct {
	Kind      Kind
	Parameter string
}

// ParseCondition reads the condition that the operation-catalog names name,
// on the argument of parameter. It fails for a condition of a kind the
// analyzer has no way to show, and for one on no parameter.
func ParseCondition(name string, parameter string) (Condition, error) {
	kind, err := parseKind(name)
	if err != nil {
		return Condition{}, err
	}
	if parameter == "" {
		return Condition{}, errors.New("argument-condition " + name + " names no parameter")
	}
	return Condition{Kind: kind, Parameter: parameter}, nil
}

func parseKind(name string) (Kind, error) {
	switch name {
	case string(KindNotNull):
		return KindNotNull, nil
	case string(KindHoldsNoIdentity):
		return KindHoldsNoIdentity, nil
	case string(KindSuppliesNoCode):
		return KindSuppliesNoCode, nil
	default:
		return "", fmt.Errorf("argument-condition %q isn't one the analyzer can show", name)
	}
}
