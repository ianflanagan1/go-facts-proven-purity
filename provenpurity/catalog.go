package provenpurity

import (
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"

	coderulebook "github.com/ianflanagan1/code-rulebook"
	"go.yaml.in/yaml/v3"

	"github.com/ianflanagan1/go-facts-proven-purity/internal/argumentcondition"
)

// The vocabulary files the analyzer reads, inside code-rulebook's embedded
// files.
const (
	catalogPath  = "rulebook/vocabulary/operation-catalogs/go.yaml"
	holdersPath  = "rulebook/vocabulary/changeable-standard-library-value-holders.yaml"
	holdersOfGo  = "go"
	readingDir   = "reading"
	writingDir   = "writing"
	tagChanging  = "argument-changing"
	tagIdentity  = "identity-reading"
	tagRunsCode  = "code-running"
	receiverName = "this"
)

// catalogFile is the operation-catalog file as YAML gives it.
type catalogFile struct {
	Catalog catalogRecord `yaml:"operation-catalog"`
}

// catalogRecord is the operation-catalog itself.
type catalogRecord struct {
	Version     string                     `yaml:"version"`
	CompleteFor completeForRecord          `yaml:"complete-for"`
	PartialFor  partialForRecord           `yaml:"partial-for"`
	Operations  map[string]operationRecord `yaml:"operations"`
}

// partialForRecord is what the catalog has an entry for some operations of.
type partialForRecord struct {
	Packages []string `yaml:"packages"`
}

// completeForRecord is what the catalog has an entry for every operation of.
type completeForRecord struct {
	Packages []string `yaml:"packages"`
	Builtins bool     `yaml:"builtins"`
	Syntax   bool     `yaml:"syntax"`
}

// operationRecord is one cataloged operation as YAML gives it. FreeWhen
// maps an ambient effect, and IgnoringWhen an identity-reading parameter, to
// conditions, each a map of the condition's name to the parameter it is
// about, or to a mapping where it is about more.
type operationRecord struct {
	Form           string                            `yaml:"form"`
	AmbientEffects map[string][]string               `yaml:"ambient-effects"`
	FreeWhen       map[string][]map[string]yaml.Node `yaml:"ambient-effect-free-when"`
	Isolated       bool                              `yaml:"isolated"`
	Parameters     map[string][]string               `yaml:"parameters"`
	IgnoringWhen   map[string][]map[string]yaml.Node `yaml:"identity-ignoring-when"`
	WithinRun      []string                          `yaml:"within-run-platform-variances"`
}

// holdersFile is the changeable standard-library value-holders file as YAML
// gives it.
type holdersFile struct {
	Holders map[string]map[string]holderRecord `yaml:"changeable-standard-library-value-holders"`
}

// holderRecord is one changeable value-holder as YAML gives it.
type holderRecord struct {
	Summary string `yaml:"summary"`
}

// operation is what the catalog records of one operation that matters to
// the analyzer: its ambient effects by direction, the conditions on its
// arguments that free it of one, what it does with each parameter, the
// conditions on its arguments with which it reads no identity of one, and
// the platform-variances it shows within one run.
type operation struct {
	Name   string
	Reads  []string
	Writes []string
	// FreeWhen maps an ambient effect to the conditions that a call's
	// arguments must all meet for the call to make no access by it.
	FreeWhen map[string][]argumentcondition.Condition
	Changing []string
	Identity []string
	// IgnoringWhen maps a parameter of Identity to the conditions that a
	// call's arguments must all meet for the call to read no identity of it.
	IgnoringWhen map[string][]argumentcondition.Condition
	RunsCode     []string
	WithinRun    []string
}

// catalog is the Go operation-catalog and the changeable standard-library
// value-holders, read once.
type catalog struct {
	Version string
	Ops     map[string]operation
	// Packages holds the import path of each package of the standard
	// library that the catalog has an entry for every function of, so that
	// the analyzer reads none of its bodies.
	Packages map[string]bool
	// Partial holds the import path of each package that the catalog has
	// an entry for some functions of: the analyzer judges a function of
	// one by its entry where it has one, and by its body otherwise.
	Partial map[string]bool
	Holders map[string]bool
}

// modeledSyntax lists the operations of the syntax that the analyzer
// classifies and judges by their entries. Every other operation of the
// syntax must have no ambient effect, no tagged parameter and no
// within-run platform-variance: loadCatalog checks that, so that an entry
// that gains one makes the analyzer fail rather than ignore it.
func modeledSyntax() []string {
	return []string{
		opPackageRead, opPackageAssign, opPackageUpdate,
		opPointerFieldWrite, opDerefWrite, opSliceWrite, opArrayPtrWrite,
		opMapWrite, opIfaceMapWrite, opMapRead, opIfaceMapRead,
		opIdentityCompare, opIfaceCompare, opValueCompare,
		opFloatArith, opFloatDivision,
		opChanSend, opChanReceive, opChanRange, opMapRange, opFuncRange,
		opArrayPtrRange, opSequenceRange, opSelect, opGo, opDefer,
		opFuncValueCall, opIfaceCall, opPointerToUintptr, opBuildSelectedUse,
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
	opBuildSelectedUse  = "build-selected-declaration-use"
)

// builtinParameters gives each predeclared function's parameters in the
// order a call passes them, named as the catalog names them. A call's
// arguments past the last go to the last.
func builtinParameters() map[string][]string {
	return map[string][]string{
		"append":  {"slice", "elems"},
		"cap":     {"v"},
		"clear":   {"t"},
		"close":   {"c"},
		"complex": {"r", "i"},
		"copy":    {"dst", "src"},
		"delete":  {"m", "key"},
		"imag":    {"c"},
		"len":     {"v"},
		"make":    {"t", "size"},
		"max":     {"x", "y"},
		"min":     {"x", "y"},
		"new":     {"_0"},
		"panic":   {"v"},
		"print":   {"args"},
		"println": {"args"},
		"real":    {"c"},
		"recover": {},
	}
}

// loadCatalog reads the catalog and the changeable value-holders from
// code-rulebook's embedded files, and checks that the analyzer models
// every operation of the syntax whose entry it would otherwise miss.
func loadCatalog() (catalog, error) {
	files := coderulebook.Files()
	file := catalogFile{Catalog: catalogRecord{
		Version:     "",
		CompleteFor: completeForRecord{Packages: nil, Builtins: false, Syntax: false},
		PartialFor:  partialForRecord{Packages: nil},
		Operations:  map[string]operationRecord{},
	}}
	if err := readYAML(files, catalogPath, &file); err != nil {
		return catalog{}, err
	}
	holders := holdersFile{Holders: map[string]map[string]holderRecord{}}
	if err := readYAML(files, holdersPath, &holders); err != nil {
		return catalog{}, err
	}
	ops := make(map[string]operation, len(file.Catalog.Operations))
	for name, rec := range file.Catalog.Operations {
		ops[name] = parseOperation(name, rec)
	}
	if problems := unmodeledProblems(file.Catalog.Operations); len(problems) > 0 {
		return catalog{}, fmt.Errorf("operation-catalog %s: %s", catalogPath, strings.Join(problems, "; "))
	}
	held := map[string]bool{}
	for name := range holders.Holders[holdersOfGo] {
		held[name] = true
	}
	return catalog{
		Version:  file.Catalog.Version,
		Ops:      ops,
		Packages: set(file.Catalog.CompleteFor.Packages),
		Partial:  set(file.Catalog.PartialFor.Packages),
		Holders:  held,
	}, nil
}

func set(names []string) map[string]bool {
	held := make(map[string]bool, len(names))
	for _, name := range names {
		held[name] = true
	}
	return held
}

func readYAML(files fs.FS, path string, into any) error {
	data, err := fs.ReadFile(files, path)
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, into); err != nil {
		return fmt.Errorf("parsing %s: %w", path, err)
	}
	return nil
}

func parseOperation(name string, rec operationRecord) operation {
	reads, writes := effectsByDirection(rec.AmbientEffects)
	// An operation the catalog doesn't take as isolated, with no effect named,
	// can't be shown to read or change nothing outside.
	if !rec.Isolated && len(reads) == 0 && len(writes) == 0 {
		reads, writes = []string{"not-isolated"}, []string{"not-isolated"}
	}
	return operation{
		Name:         name,
		Reads:        reads,
		Writes:       writes,
		FreeWhen:     parseEachConditions(rec.FreeWhen),
		Changing:     paramsTagged(rec.Parameters, tagChanging),
		Identity:     paramsTagged(rec.Parameters, tagIdentity),
		IgnoringWhen: parseEachConditions(rec.IgnoringWhen),
		RunsCode:     paramsTagged(rec.Parameters, tagRunsCode),
		WithinRun:    slices.Sorted(slices.Values(rec.WithinRun)),
	}
}

// parseEachConditions reads, for each ambient effect or parameter, the
// conditions with which an operation is free of the effect or reads no
// identity of the parameter. One with a condition the analyzer can't show
// gets none, so that no call-site is taken to meet its conditions.
func parseEachConditions(records map[string][]map[string]yaml.Node) map[string][]argumentcondition.Condition {
	each := make(map[string][]argumentcondition.Condition, len(records))
	for about, conditionRecords := range records {
		conditions, ok := parseConditions(conditionRecords)
		if ok && len(conditions) > 0 {
			each[about] = conditions
		}
	}
	return each
}

// parseConditions reads each condition, a map of its name to what it is
// on. It reports false where one of them isn't one the analyzer can show.
func parseConditions(records []map[string]yaml.Node) ([]argumentcondition.Condition, bool) {
	conditions := make([]argumentcondition.Condition, 0, len(records))
	for _, record := range records {
		if len(record) != 1 {
			return nil, false
		}
		for name, about := range record {
			condition, err := parseCondition(name, about)
			if err != nil {
				return nil, false
			}
			conditions = append(conditions, condition)
		}
	}
	return conditions, true
}

// onFormatRecord is what the catalog gives of a formats-no-identity
// condition.
type onFormatRecord struct {
	Operands      string   `yaml:"operands"`
	Format        string   `yaml:"format"`
	ErrorVerbs    []string `yaml:"error-verbs"`
	TypeVerbs     []string `yaml:"type-verbs"`
	IdentityVerbs []string `yaml:"identity-verbs"`
}

// parseCondition reads the condition the catalog names name from what the
// catalog says it is on. It fails for one of a kind the analyzer can't show.
func parseCondition(name string, about yaml.Node) (argumentcondition.Condition, error) {
	if name == argumentcondition.FormatsNoIdentity {
		record := onFormatRecord{Operands: "", Format: "", ErrorVerbs: nil, TypeVerbs: nil, IdentityVerbs: nil}
		if err := about.Decode(&record); err != nil {
			return nil, fmt.Errorf("argument-condition %s: %w", name, err)
		}
		condition, err := argumentcondition.ParseOnFormat(record.Operands, record.Format, record.ErrorVerbs, record.TypeVerbs, record.IdentityVerbs)
		if err != nil {
			return nil, fmt.Errorf("reading an argument-condition: %w", err)
		}
		return condition, nil
	}
	if about.Kind != yaml.ScalarNode {
		return nil, fmt.Errorf("argument-condition %s is on more than a parameter", name)
	}
	condition, err := argumentcondition.ParseOnParameter(name, about.Value)
	if err != nil {
		return nil, fmt.Errorf("reading an argument-condition: %w", err)
	}
	return condition, nil
}

func effectsByDirection(effects map[string][]string) ([]string, []string) {
	var reads, writes []string
	for _, effect := range sortedKeys(effects) {
		if slices.Contains(effects[effect], readingDir) {
			reads = append(reads, effect)
		}
		if slices.Contains(effects[effect], writingDir) {
			writes = append(writes, effect)
		}
	}
	return reads, writes
}

func paramsTagged(params map[string][]string, tag string) []string {
	var tagged []string
	for _, param := range sortedKeys(params) {
		if slices.Contains(params[param], tag) {
			tagged = append(tagged, param)
		}
	}
	return tagged
}

// anyCall is the shown of [operation.verdict] for the calls of an operation
// taken together, some of which may meet no condition.
func anyCall([]argumentcondition.Condition) bool {
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// unmodeledProblems lists each operation of the syntax that the analyzer
// doesn't classify but whose entry names something it would have to judge,
// each modeled operation the catalog lacks, and each predeclared function
// whose parameters the catalog names otherwise than builtinParameters.
func unmodeledProblems(records map[string]operationRecord) []string {
	builtins := builtinParameters()
	modeled := modeledSyntax()
	var problems []string
	for _, name := range modeled {
		if _, ok := records[name]; !ok {
			problems = append(problems, "no entry for "+name)
		}
	}
	for _, name := range sortedKeys(builtins) {
		if _, ok := records[name]; !ok {
			problems = append(problems, "no entry for the predeclared "+name)
		}
	}
	for name, rec := range records {
		if problem, ok := recordProblem(name, rec, builtins, modeled); ok {
			problems = append(problems, problem)
		}
	}
	sort.Strings(problems)
	return problems
}

// recordProblem gives what is wrong with one entry for the analyzer: a
// predeclared function whose parameters it names otherwise, or an
// operation of the syntax it doesn't classify that has something to judge.
func recordProblem(name string, rec operationRecord, builtins map[string][]string, modeled []string) (string, bool) {
	if params, ok := builtins[name]; ok {
		if slices.Equal(slices.Sorted(slices.Values(params)), sortedKeys(rec.Parameters)) {
			return "", false
		}
		return fmt.Sprintf("%s's parameters are %v, not %v", name, sortedKeys(rec.Parameters), params), true
	}
	if rec.Form == "function" || slices.Contains(modeled, name) {
		return "", false
	}
	if len(rec.AmbientEffects) > 0 || !rec.Isolated || len(rec.WithinRun) > 0 || hasTag(rec.Parameters) {
		return name + " has an effect, a tagged parameter or a within-run platform-variance the analyzer doesn't model", true
	}
	return "", false
}

func hasTag(params map[string][]string) bool {
	for _, tags := range params {
		if len(tags) > 0 {
			return true
		}
	}
	return false
}

// identityRead lists each parameter of op that a call may read the identity
// of: each that its entry tags, other than one with conditions that the
// call is shown to meet.
func (op operation) identityRead(shown func(conditions []argumentcondition.Condition) bool) []string {
	return slices.DeleteFunc(slices.Clone(op.Identity), func(param string) bool { return shown(op.IgnoringWhen[param]) })
}

// verdict is what the catalog says of a call to op: a failure for each
// ambient effect that the call isn't free of, each argument-changing
// parameter, each parameter the call may read the identity of, and each
// within-run platform-variance. shown reports whether the call is shown to
// meet conditions, of which there may be none.
func (op operation) verdict(shown func(conditions []argumentcondition.Condition) bool) Verdict {
	var failures []Failure
	add := func(aspect Aspect, param string, cause string) {
		failures = append(failures, Failure{Aspect: aspect, Parameter: param, Cause: cause, Position: "", Via: nil, Uncataloged: nil})
	}
	for _, effect := range op.Reads {
		if !shown(op.FreeWhen[effect]) {
			add(AspectAmbientRead, "", fmt.Sprintf("%s reads %s", op.Name, effect))
		}
	}
	for _, effect := range op.Writes {
		if !shown(op.FreeWhen[effect]) {
			add(AspectAmbientWrite, "", fmt.Sprintf("%s writes %s", op.Name, effect))
		}
	}
	for _, param := range op.Changing {
		add(AspectArgumentChanging, param, fmt.Sprintf("%s changes what its %s is bound to", op.Name, param))
	}
	for _, param := range op.identityRead(shown) {
		add(AspectIdentityReading, param, fmt.Sprintf("%s reads the identity of its %s", op.Name, param))
	}
	for _, variance := range op.WithinRun {
		add(AspectWithinRunPlatformVariance, "", fmt.Sprintf("%s shows %s within one run", op.Name, variance))
	}
	return Verdict{Failures: failures, CodeRunningParameters: slices.Clone(op.RunsCode)}
}
