// Package contents passes fmt values that it prints by reading what they
// hold, or by the name of their type.
package contents

import (
	"fmt"
	"io"
)

// fmt prints a slice by its elements, under every verb but %p.

func Strings(names []string) error { return fmt.Errorf("unexpected arguments: %v", names) } // want `Strings: proven`

func Verbs(names []string) string { // want `Verbs: proven`
	return fmt.Sprintf("%v %s %q %x %X %d %z", names, names, names, names, names, names, names)
}

func Flags(names []string) string { // want `Flags: proven`
	return fmt.Sprintf("%#v %+v % x %-9.3s", names, names, names, names)
}

func Bytes(text []byte) string { return fmt.Sprintf("%s %x", text, text) } // want `Bytes: proven`

func Printed(names []string) string { return fmt.Sprint(names) + fmt.Sprintln(names) } // want `Printed: proven`

func ToWriter(w io.Writer, names []string) { _, _ = fmt.Fprint(w, names) } // want `ToWriter: proven; runs code through w`

func Surplus(names []string) string { return fmt.Sprintf("names", names) } // want `Surplus: proven`

func Wrapping(names []string) error { return fmt.Errorf("%w", names) } // want `Wrapping: proven`

func Beside(err error, names []string) error { return fmt.Errorf("%v: %w", names, err) } // want `Beside: proven; runs code through err`

func Address(names []string) string { return fmt.Sprintf("%p", names) } // want `Address: fails mutable-ambient-read, identity-reading\(names\)`

func AddressWithoutPrefix(names []string) string { return fmt.Sprintf("%#p", names) } // want `AddressWithoutPrefix: fails mutable-ambient-read, identity-reading\(names\)`

func AddressFlagged(names []string) string { return fmt.Sprintf("%+20p", names) } // want `AddressFlagged: fails mutable-ambient-read, identity-reading\(names\)`

func AddressSecond(names []string) string { return fmt.Sprintf("%v %p", names, names) } // want `AddressSecond: fails mutable-ambient-read, identity-reading\(names\)`

func AddressOfNumber(n int, names []string) string { return fmt.Sprintf("%p %v", n, names) } // want `AddressOfNumber: proven`

// A format that the check doesn't follow can have a %p.

func GivenFormat(format string, names []string) string { return fmt.Sprintf(format, names) } // want `GivenFormat: fails mutable-ambient-read, identity-reading\(names\)`

func Indexed(names []string) string { return fmt.Sprintf("%[1]p", names) } // want `Indexed: fails mutable-ambient-read, identity-reading\(names\)`

func Starred(width int, names []string) string { return fmt.Sprintf("%*p", width, names) } // want `Starred: fails mutable-ambient-read, identity-reading\(names\)`

func SeveralResults(names []string) (string, []string) { return "%p", names } // want `SeveralResults: proven`

func Passed(names []string) string { return fmt.Sprintf(SeveralResults(names)) } // want `Passed: fails mutable-ambient-read, .*identity-reading\(names\)`

// What the elements are, and what holds the slice, is judged in turn.

type Names []string

func Named(names Names) string { return fmt.Sprint(names) } // want `Named: proven`

func Nested(rows [][]int) string { return fmt.Sprint(rows) } // want `Nested: proven`

type Table struct {
	Rows  [][]int
	names [2]Names
}

func Held(table Table) string { return fmt.Sprintf("%+v", table) } // want `Held: proven`

func HeldAddress(table Table) string { return fmt.Sprintf("%p", table) } // want `HeldAddress: fails mutable-ambient-read, identity-reading\(table\)`

type Tree []Tree

func Recursive(tree Tree) string { return fmt.Sprint(tree) } // want `Recursive: proven`

type Directory struct{ Children []Directory }

func RecursiveStruct(directory Directory) string { return fmt.Sprint(directory) } // want `RecursiveStruct: proven`

func Pointers(ps []*int) string { return fmt.Sprint(ps) } // want `Pointers: fails mutable-ambient-read, identity-reading\(ps\)`

func Functions(fs []func()) string { return fmt.Sprint(fs) } // want `Functions: fails mutable-ambient-read, identity-reading\(fs\); runs code through fs`

func Anything(vs []any) string { return fmt.Sprint(vs) } // want `Anything: fails mutable-ambient-read, identity-reading\(vs\); runs code through vs`

func Elements[E any](es []E) string { return fmt.Sprint(es) } // want `Elements: fails mutable-ambient-read, identity-reading\(es\); runs code through es`

func Maps(ms []map[string]int) string { return fmt.Sprint(ms) } // want `Maps: fails mutable-ambient-read, identity-reading\(ms\)`

func PointerToSlice(p *[]string) string { return fmt.Sprintf("%d", p) } // want `PointerToSlice: fails mutable-ambient-read, identity-reading\(p\)`

// fmt runs no method of what it prints but String, Error, Format and
// GoString, so a method of another name, such as a marker, changes nothing.

type Setting interface{ isSetting() }

type Cap int

func (Cap) isSetting() {} // want `isSetting: proven`

type Root string

func (*Root) isSetting() {} // want `isSetting: proven`

func (r *Root) Clear() { *r = "" } // want `Clear: fails argument-changing\(this\)`

func Marked(limit Cap) string { return fmt.Sprintf("a cap of %d", limit) } // want `Marked: proven`

func MarkedByPointer(root Root) string { return fmt.Sprintf("in %s", root) } // want `MarkedByPointer: proven`

func MarkedUnderGivenFormat(format string, limit Cap) string { return fmt.Sprintf(format, limit) } // want `MarkedUnderGivenFormat: proven`

func MarkedElements(limits []Cap) string { return fmt.Sprint(limits) } // want `MarkedElements: proven`

type Limits struct {
	Cap
	Root Root
}

func MarkedEmbedded(limits Limits) string { return fmt.Sprint(limits) } // want `MarkedEmbedded: proven`

type Port int

func (Port) String() string { return "port" } // want `String: proven`

type Code int

func (Code) GoString() string { return "code" } // want `GoString: proven`

type Level int

func (Level) Format(fmt.State, rune) {} // want `Format: proven`

func HasString(port Port) string { return fmt.Sprint(port) } // want `HasString: fails mutable-ambient-read`

func HasGoString(code Code) string { return fmt.Sprintf("%#v", code) } // want `HasGoString: fails mutable-ambient-read`

func HasFormat(level Level) string { return fmt.Sprint(level) } // want `HasFormat: fails mutable-ambient-read`

func ElementsHaveString(ports []Port) string { return fmt.Sprint(ports) } // want `ElementsHaveString: fails mutable-ambient-read, identity-reading\(ports\)`

type Endpoint struct{ port Port }

func FieldHasString(endpoint Endpoint) string { return fmt.Sprint(endpoint) } // want `FieldHasString: fails mutable-ambient-read`

type Server struct{ Port }

func Promoted(server Server) string { return fmt.Sprint(server) } // want `Promoted: fails mutable-ambient-read`

func PromotedUnnamed(server struct{ Port }) string { return fmt.Sprint(server) } // want `PromotedUnnamed: fails mutable-ambient-read`

func Interface(setting Setting) string { return fmt.Sprint(setting) } // want `Interface: fails mutable-ambient-read, identity-reading\(setting\); runs code through setting`

// Under %T, fmt prints the name of the type, whatever the value holds.

func Unknown(setting Setting) string { return fmt.Sprintf("unknown Setting %T", setting) } // want `Unknown: proven; runs code through setting`

func TypeOfPointer(p *int) string { return fmt.Sprintf("%T", p) } // want `TypeOfPointer: proven`

func TypeOfAnything(v any) error { return fmt.Errorf("a %-20T isn't allowed", v) } // want `TypeOfAnything: proven; runs code through v`

func TypeWithFlag(v any) string { return fmt.Sprintf("%#T", v) } // want `TypeWithFlag: fails mutable-ambient-read, identity-reading\(v\); runs code through v`

func TypeOfNil() string { return fmt.Sprintf("%T", nil) } // want `TypeOfNil: proven`

func TypeAndValue(v any) string { return fmt.Sprintf("%T %v", v, v) } // want `TypeAndValue: fails mutable-ambient-read, identity-reading\(v\); runs code through v`

func TypeOutOfTurn(v any) string { return fmt.Sprintf("%[1]T %[1]v", v) } // want `TypeOutOfTurn: fails mutable-ambient-read, identity-reading\(v\); runs code through v`

func LowerCase(v any) string { return fmt.Sprintf("%t", v) } // want `LowerCase: fails mutable-ambient-read, identity-reading\(v\); runs code through v`
