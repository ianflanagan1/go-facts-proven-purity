// Package printformat reads the format of one of fmt's printing functions,
// such as fmt.Errorf, as fmt does.
package printformat

import (
	"strings"
	"unicode/utf8"
)

// maxDigits is the most digits a width or a precision is read with. fmt
// stops reading the format at a number past a million.
const maxDigits = 6

// OperandVerbs lists the verb by which fmt prints each operand in turn,
// with "#" before it where the format gives it that flag: "%s: %#v" gives
// "s" and "#v". An operand past the last one is named by no verb. It
// reports false for a format that takes an operand out of its turn, as
// "%[1]v" does, or for a width, as "%*v" does, which it doesn't follow.
func OperandVerbs(format string) ([]string, bool) {
	var verbs []string
	_, rest, found := strings.Cut(format, "%")
	for found {
		verb, after, ok := readVerb(rest)
		if !ok {
			return nil, false
		}
		if verb != "" {
			verbs = append(verbs, verb)
		}
		_, rest, found = strings.Cut(after, "%")
	}
	return verbs, true
}

// readVerb reads what follows a percent sign: it gives the verb, which is
// empty where no operand is printed, since the verb is a percent sign or the
// format ends before it, and what of the format is left. It reports false
// where the format takes an operand out of its turn or for a width.
func readVerb(directive string) (string, string, bool) {
	rest := strings.TrimLeft(directive, "#0+- ")
	flags := directive[:len(directive)-len(rest)]
	rest, ok := afterNumber(rest)
	if !ok {
		return "", "", false
	}
	// A point that ends the format is the verb.
	if len(rest) > 1 && rest[0] == '.' {
		rest, ok = afterNumber(rest[1:])
		if !ok {
			return "", "", false
		}
	}
	if rest == "" {
		return "", "", true
	}
	verb, size := utf8.DecodeRuneInString(rest)
	after := rest[size:]
	switch {
	case verb == '*' || verb == '[':
		return "", "", false
	case verb == '%':
		return "", after, true
	case strings.Contains(flags, "#"):
		return "#" + string(verb), after, true
	default:
		return string(verb), after, true
	}
}

// afterNumber gives what of s is left after the digits it starts with, and
// reports false where they are more than fmt is sure to read.
func afterNumber(s string) (string, bool) {
	rest := strings.TrimLeft(s, "0123456789")
	return rest, len(s)-len(rest) <= maxDigits
}
