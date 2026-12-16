// Package argumentcondition holds the conditions on a call's arguments that
// an entry of code-rulebook's operation-catalog gives, of the kinds the
// analyzer can show a call-site meets.
package argumentcondition

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Condition is one condition on a call's arguments.
//
//sumtype:decl
type Condition interface{ isCondition() }

// Kind is which condition on one parameter's argument an OnParameter is.
type Kind string

// The kinds of condition on one parameter's argument that the analyzer can
// show a call-site meets, each named as the operation-catalog names it.
const (
	// KindNotNull is not-null: the argument isn't nil.
	KindNotNull Kind = "not-null"
	// KindHoldsNoIdentity is holds-no-identity: the argument is, holds and
	// reaches no value with an identity.
	KindHoldsNoIdentity Kind = "holds-no-identity"
	// KindSuppliesNoCode is supplies-no-code: the argument is, holds and
	// reaches no function and no value of a type with a method.
	KindSuppliesNoCode Kind = "supplies-no-code"
	// KindPrintsNoIdentity is prints-no-identity: the argument prints by
	// what it holds, which has no identity but a slice's and no method that
	// the operation runs to print it, or is an error, which prints by its
	// own Error method.
	KindPrintsNoIdentity Kind = "prints-no-identity"
)

// FormatsNoIdentity is the operation-catalog's name for the condition an
// OnFormat is.
const FormatsNoIdentity = "formats-no-identity"

// OnParameter is one condition on the argument of one of an operation's
// parameters, which Parameter names as the operation-catalog does.
type OnParameter struct {
	Kind      Kind
	Parameter string
}

func (OnParameter) isCondition() {}

// OnFormat is the condition that no value the parameter Operands takes
// shows an identity when it is printed by the verb that the argument of the
// parameter Format gives it. ErrorVerbs holds the letter of each verb that
// prints an error by its own Error method, TypeVerbs of each that prints
// only the name of a value's type, and IdentityVerbs of each that prints a
// value's identity, as Go's %p prints the address of a slice.
type OnFormat struct {
	Operands      string
	Format        string
	ErrorVerbs    string
	TypeVerbs     string
	IdentityVerbs string
}

func (OnFormat) isCondition() {}

// ParseOnParameter reads the condition that the operation-catalog names
// name, on the argument of parameter. It fails for a condition of a kind the
// analyzer has no way to show, and for one on no parameter.
func ParseOnParameter(name string, parameter string) (OnParameter, error) {
	kind, err := parseKind(name)
	if err != nil {
		return OnParameter{}, err
	}
	if parameter == "" {
		return OnParameter{}, errors.New("argument-condition " + name + " names no parameter")
	}
	return OnParameter{Kind: kind, Parameter: parameter}, nil
}

// ParseOnFormat reads a formats-no-identity condition on the values that
// operands takes and the format that format takes. It fails where either is
// empty, where errorVerbs names no verb, where typeVerbs or identityVerbs is
// nil, which says nothing of whether there is such a verb, and where a verb
// isn't a letter.
func ParseOnFormat(operands string, format string, errorVerbs []string, typeVerbs []string, identityVerbs []string) (OnFormat, error) {
	if operands == "" || format == "" {
		return OnFormat{}, errors.New("argument-condition " + FormatsNoIdentity + " names no operands or no format")
	}
	if len(errorVerbs) == 0 {
		return OnFormat{}, errors.New("argument-condition " + FormatsNoIdentity + " names no verb that prints an error by its method")
	}
	if typeVerbs == nil || identityVerbs == nil {
		return OnFormat{}, errors.New("argument-condition " + FormatsNoIdentity + " doesn't say which verbs print a type or an identity")
	}
	for _, verb := range slices.Concat(errorVerbs, typeVerbs, identityVerbs) {
		if len(verb) != 1 || !isLetter(verb[0]) {
			return OnFormat{}, fmt.Errorf("argument-condition %s names the verb %q, which isn't a letter", FormatsNoIdentity, verb)
		}
	}
	return OnFormat{
		Operands: operands, Format: format, ErrorVerbs: strings.Join(errorVerbs, ""),
		TypeVerbs: strings.Join(typeVerbs, ""), IdentityVerbs: strings.Join(identityVerbs, ""),
	}, nil
}

func isLetter(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

func parseKind(name string) (Kind, error) {
	switch name {
	case string(KindNotNull):
		return KindNotNull, nil
	case string(KindHoldsNoIdentity):
		return KindHoldsNoIdentity, nil
	case string(KindSuppliesNoCode):
		return KindSuppliesNoCode, nil
	case string(KindPrintsNoIdentity):
		return KindPrintsNoIdentity, nil
	default:
		return "", fmt.Errorf("argument-condition %q isn't one the analyzer can show", name)
	}
}
