package provenpurity

import (
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"

	coderulebook "github.com/ianflanagan1/code-rulebook"
	"github.com/ianflanagan1/code-rulebook/gocatalog"
)

// modeledSyntax lists the operations of the syntax that the analyzer
// classifies and judges by their entries. Every other operation of the
// syntax must have no ambient effect, no tagged parameter and no
// within-run platform-variance: loadCatalog checks that, so that an entry
// that gains one makes the analyzer fail rather than ignore it.
func modeledSyntax() []string {
	return []string{
		opPackageRead, opPackageAssign, opPackageUpdate,
		opPointerFieldWrite, opDerefWrite, opSliceWrite, opArrayPtrWrite,
		opMapWrite, opIfaceMapWrite, opMapRead, opIfaceMapRead, opMapLiteral, opIfaceMapLiteral,
		opIdentityCompare, opIfaceCompare, opValueCompare,
		opFloatArith, opFloatDivision,
		opChanSend, opChanReceive, opChanRange, opMapRange, opFuncRange,
		opArrayPtrRange, opSequenceRange, opSelect, opGo, opDefer,
		opFuncValueCall, opIfaceCall, opPointerToUintptr, opUintptrToPointer, opIdentityReread, opMismatchedReread, opBuildSelectedUse,
	}
}

// The names of the cataloged operations of the syntax that the analyzer
// classifies.
const (
	opPackageRead       = "package-variable-read"
	opPackageAssign     = "package-variable-assignment"
	opPackageUpdate     = "package-variable-update"
	opPointerFieldWrite = "pointer-field-write"
	opDerefWrite        = "pointer-dereference-write"
	opSliceWrite        = "slice-index-write"
	opArrayPtrWrite     = "array-pointer-index-write"
	opMapWrite          = "map-element-write"
	opIfaceMapWrite     = "interface-keyed-map-element-write"
	opMapRead           = "map-index-read"
	opIfaceMapRead      = "interface-keyed-map-index-read"
	opMapLiteral        = "map-literal"
	opIfaceMapLiteral   = "interface-keyed-map-literal"
	opIdentityCompare   = "identity-comparison"
	opIfaceCompare      = "interface-comparison"
	opValueCompare      = "value-comparison"
	opFloatArith        = "float-arithmetic"
	opFloatDivision     = "float-division"
	opChanSend          = "channel-send"
	opChanReceive       = "channel-receive"
	opChanRange         = "channel-range"
	opMapRange          = "map-range"
	opFuncRange         = "func-range"
	opArrayPtrRange     = "array-pointer-range"
	opSequenceRange     = "sequence-range"
	opSelect            = "select-statement"
	opGo                = "go-statement"
	opDefer             = "defer-statement"
	opFuncValueCall     = "func-value-call"
	opIfaceCall         = "interface-method-call"
	opPointerToUintptr  = "pointer-to-uintptr-conversion"
	opUintptrToPointer  = "uintptr-to-pointer-conversion"
	opIdentityReread    = "identity-reread-conversion"
	opMismatchedReread  = "mismatched-reread-conversion"
	opBuildSelectedUse  = "build-selected-declaration-use"
)

// loadCatalog reads the catalog from code-rulebook's embedded files, and
// checks that it was checked at the running Go release and that the
// analyzer models every operation of the syntax whose entry it would
// otherwise miss.
func loadCatalog() (gocatalog.Catalog, error) {
	catalog, err := gocatalog.Read(coderulebook.Files())
	if err != nil {
		return gocatalog.Catalog{}, fmt.Errorf("reading code-rulebook's catalog: %w", err)
	}
	if err := catalog.CheckRelease(runtime.Version()); err != nil {
		return gocatalog.Catalog{}, fmt.Errorf("reading code-rulebook's catalog: %w", err)
	}
	if problems := unmodeledProblems(catalog.Operations); len(problems) > 0 {
		return gocatalog.Catalog{}, fmt.Errorf("reading code-rulebook's catalog: %s", strings.Join(problems, "; "))
	}
	return catalog, nil
}

// anyCall is the shown of [verdictOf] for the calls of an operation
// taken together, some of which may meet no condition.
func anyCall([]gocatalog.Condition) bool {
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// unmodeledProblems lists each operation of the syntax that the analyzer
// doesn't classify but whose entry names something it would have to judge,
// and each modeled operation the catalog lacks.
func unmodeledProblems(operations map[string]gocatalog.Operation) []string {
	modeled := modeledSyntax()
	var problems []string
	for _, name := range modeled {
		if _, ok := operations[name]; !ok {
			problems = append(problems, "no entry for "+name)
		}
	}
	for _, name := range sortedKeys(operations) {
		op := operations[name]
		if op.Form != gocatalog.FormFunction && !slices.Contains(modeled, name) && needsJudging(op) {
			problems = append(problems, name+" has an effect, a tagged parameter or a within-run platform-variance the analyzer doesn't model")
		}
	}
	slices.Sort(problems)
	return problems
}

// needsJudging reports whether op's entry claims anything that can fail a
// function.
func needsJudging(op gocatalog.Operation) bool {
	return op.Isolation != gocatalog.IsolationIsolated || len(op.AmbientReads)+len(op.AmbientWrites) > 0 || len(op.WithinRunPlatformVariances) > 0 ||
		len(op.ArgumentChanging)+len(op.IdentityReading)+len(op.CodeRunning) > 0
}

// identityRead lists each parameter of op that a call may read the identity
// of: each that its entry tags, other than one with conditions that the
// call is shown to meet.
func identityRead(op gocatalog.Operation, shown func(conditions []gocatalog.Condition) bool) []string {
	return slices.DeleteFunc(slices.Clone(op.IdentityReading), func(param string) bool { return shown(op.IdentityIgnoringWhen[param]) })
}

// verdictOf is what the catalog says of a call to op: a failure for each
// ambient effect that the call isn't free of, each argument-changing
// parameter, each parameter the call may read the identity of, and each
// within-run platform-variance. shown reports whether the call is shown to
// meet conditions, of which there may be none.
func verdictOf(op gocatalog.Operation, shown func(conditions []gocatalog.Condition) bool) Verdict {
	var failures []Failure
	add := func(aspect Aspect, param string, cause string) {
		failures = append(failures, Failure{Aspect: aspect, Parameter: param, Cause: cause, Position: "", Via: nil, Uncataloged: noUncataloged()})
	}
	for _, effect := range op.AmbientReads {
		if !shown(op.EffectFreeWhen[effect]) {
			add(AspectMutableAmbientRead, "", fmt.Sprintf("%s reads %s", op.Name, effect))
		}
	}
	for _, effect := range op.AmbientWrites {
		if !shown(op.EffectFreeWhen[effect]) {
			add(AspectAmbientWrite, "", fmt.Sprintf("%s writes %s", op.Name, effect))
		}
	}
	for _, param := range op.ArgumentChanging {
		add(AspectArgumentChanging, param, fmt.Sprintf("%s changes what its %s is bound to", op.Name, param))
	}
	for _, param := range identityRead(op, shown) {
		add(AspectIdentityReading, param, fmt.Sprintf("%s reads the identity of its %s", op.Name, param))
	}
	for _, variance := range op.WithinRunPlatformVariances {
		add(AspectWithinRunPlatformVariance, "", fmt.Sprintf("%s shows %s within one run", op.Name, variance))
	}
	return Verdict{Failures: failures, CodeRunningParameters: slices.Clone(op.CodeRunning), ResultRunningParameters: slices.Clone(op.CodeRunning), ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}
}
