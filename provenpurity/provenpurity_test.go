package provenpurity_test

import (
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/ianflanagan1/go-facts-proven-purity/provenpurity"
)

// Fixtures live under testdata/src at dotted import paths, such as
// example.com/basic, so that they don't count as the standard library's.
//
// The analyzer reports nothing, so its verdicts are tested through probe,
// a test-only analyzer that reports, at each function, the aspects it
// fails, each argument-changing or identity-reading one with its
// parameter, and the parameters it runs code through.

func newProbe(t *testing.T, report func(provenpurity.Result, *types.Func) string) *analysis.Analyzer {
	t.Helper()
	provenpurityAnalyzer, err := provenpurity.NewAnalyzer()
	if err != nil {
		t.Fatal(err)
	}
	return &analysis.Analyzer{
		Name:             "probe",
		Doc:              "reports what the provenpurity result says of each function",
		Requires:         []*analysis.Analyzer{provenpurityAnalyzer},
		URL:              "",
		Flags:            *flag.NewFlagSet("probe", flag.ContinueOnError),
		RunDespiteErrors: false,
		ResultType:       nil,
		FactTypes:        nil,
		Run: func(pass *analysis.Pass) (any, error) {
			res, ok := pass.ResultOf[provenpurityAnalyzer].(provenpurity.Result)
			if !ok {
				return nil, errors.New("no provenpurity result")
			}
			for _, f := range pass.Files {
				for _, d := range f.Decls {
					fd, ok := d.(*ast.FuncDecl)
					if !ok {
						continue
					}
					fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
					if !ok {
						continue
					}
					pass.Reportf(fd.Name.Pos(), "%s", report(res, fn))
				}
			}
			return nil, nil
		},
	}
}

func describe(res provenpurity.Result, fn *types.Func) string {
	v, ok := res.VerdictOf(fn)
	if !ok {
		return fn.Name() + ": no verdict"
	}
	var parts []string
	for _, f := range v.Failures {
		part := string(f.Aspect)
		if f.Parameter != "" {
			part += "(" + f.Parameter + ")"
		}
		if !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}
	verdict := "proven"
	if len(parts) > 0 {
		verdict = "fails " + strings.Join(parts, ", ")
	}
	if len(v.CodeRunningParameters) > 0 {
		verdict += fmt.Sprintf("; runs code through %s", strings.Join(v.CodeRunningParameters, ", "))
	}
	return fn.Name() + ": " + verdict
}

func run(t *testing.T, pkgs ...string) {
	t.Helper()
	analysistest.Run(t, analysistest.TestData(), newProbe(t, describe), pkgs...)
}

// detail reports each failure with its cause and the chain of functions
// through which the function reaches it.
func detail(res provenpurity.Result, fn *types.Func) string {
	v, ok := res.VerdictOf(fn)
	if !ok {
		return fn.Name() + ": no verdict"
	}
	lines := make([]string, 0, len(v.Failures))
	for _, f := range v.Failures {
		line := string(f.Aspect)
		if f.Parameter != "" {
			line += "(" + f.Parameter + ")"
		}
		line += ": " + f.Cause
		if len(f.Via) > 0 {
			line += " via " + strings.Join(f.Via, " > ")
		}
		lines = append(lines, line)
	}
	return fn.Name() + ": " + strings.Join(lines, "; ")
}

// through reports the functions of the standard library with no catalog
// entry that the function's failures go through, and whether every failure
// goes through one of them (alone) or some go through none (among others).
func through(res provenpurity.Result, fn *types.Func) string {
	v, ok := res.VerdictOf(fn)
	if !ok {
		return fn.Name() + ": no verdict"
	}
	var names []string
	extent := "alone"
	for _, f := range v.Failures {
		if len(f.Uncataloged) == 0 {
			extent = "among others"
		}
		for _, name := range f.Uncataloged {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return fn.Name() + ": through nothing"
	}
	slices.Sort(names)
	return fn.Name() + ": through " + strings.Join(names, ", ") + " " + extent
}

func TestAPureFunctionIsProven(t *testing.T) {
	t.Parallel()
	run(t, "example.com/basic")
}

func TestAParameterIsJudgedByWhatTheCodeDoesWithWhatItIsBoundTo(t *testing.T) {
	t.Parallel()
	run(t, "example.com/params")
}

func TestAChangeThroughTheAddressOfAPartOfWhatAParameterIsBoundToIsAChangeToIt(t *testing.T) {
	t.Parallel()
	run(t, "example.com/params/addresses")
}

func TestWhatIsStoredThroughOneNameForStorageIsReachedThroughEveryOther(t *testing.T) {
	t.Parallel()
	run(t, "example.com/params/shared")
}

func TestAValuesMethodsRunOnWhateverIsEverStoredInIt(t *testing.T) {
	t.Parallel()
	run(t, "example.com/params/filled")
}

func TestTheMethodsOfAValueAnotherFunctionBuiltRunOnWhatIsStoredInItUnderANameOfAnyType(t *testing.T) {
	t.Parallel()
	run(t, "example.com/params/refilled")
}

func TestACallOfAnInterfacesMethodRunsCodeThroughTheValueHoweverItNamesTheMethod(t *testing.T) {
	t.Parallel()
	run(t, "example.com/codes/promoted")
}

func TestACallOfAnInterfacesMethodRunsNoOtherMethodOfWhatItIsCalledOn(t *testing.T) {
	t.Parallel()
	run(t, "example.com/codes/named")
}

func TestACallOfAnInterfacesMethodRunsTheCodeThatTheValueForwardsItTo(t *testing.T) {
	t.Parallel()
	run(t, "example.com/codes/forwarded")
}

func TestACallThroughAnInterfaceRunsTheMethodsOfAStructFilledAfterAnotherFunctionBuiltIt(t *testing.T) {
	t.Parallel()
	run(t, "example.com/codes/filled")
}

func TestAMethodBoundToWhatAParameterHoldsIsJudgedAsCodeThatCallsItThere(t *testing.T) {
	t.Parallel()
	run(t, "example.com/params/bound")
}

func TestReadingAPackageVariableReadsGlobalStateOnlyWhereCodeCanChangeIt(t *testing.T) {
	t.Parallel()
	run(t, "example.com/globals")
}

func TestAChangeThroughThePackageVariablesAddressIsAChangeToIt(t *testing.T) {
	t.Parallel()
	run(t, "example.com/globals/addresses")
}

func TestReadingAPackageVariableReadsGlobalStateWhereAFunctionReturnsWhatItHolds(t *testing.T) {
	t.Parallel()
	run(t, "example.com/globals/returned", "example.com/globals/returned/user")
}

func TestReadingAPackageVariableReadsGlobalStateWhereWhatItHoldsIsLetOutToCodeThatCanChangeIt(t *testing.T) {
	t.Parallel()
	run(t, "example.com/globals/letout", "example.com/globals/letout/other")
}

func TestAFunctionLiteralThatInitializationBuildsChangesAPackageVariableAfterInitialization(t *testing.T) {
	t.Parallel()
	run(t, "example.com/globals/later")
}

func TestTheCauseThatStandsForAFailureIsTheSameInEveryRun(t *testing.T) {
	t.Parallel()
	for range 3 {
		analysistest.Run(t, analysistest.TestData(), newProbe(t, detail), "example.com/stable")
	}
}

func TestAFailureThatAPackageVariableCausesSaysWhyAndHowToDeclareASentinelErrorInstead(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), newProbe(t, detail), "example.com/globals/causes")
}

func TestAFunctionFailsWhatEveryFunctionItCallsOrTakesFails(t *testing.T) {
	t.Parallel()
	run(t, "example.com/calls")
}

func TestCodeACallerSuppliesIsTheCallersAndCodeNoOneSettlesFails(t *testing.T) {
	t.Parallel()
	run(t, "example.com/codes")
}

func TestAMethodADeclaredTypeWritesAndAFunctionTheCodeNamesOrWritesAreTheFunctionsOwnCodeWhereverTheyGo(t *testing.T) {
	t.Parallel()
	run(t, "example.com/owncode", "example.com/owncode/built")
}

func TestAConstantCarriesTheMethodsOfItsTypeAsAnyValueTheCodeBuildsDoes(t *testing.T) {
	t.Parallel()
	run(t, "example.com/owncode/constants")
}

func TestAFailureReachedThroughOwnCodeAValueSuppliesNamesThatCode(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), newProbe(t, detail), "example.com/owncode/causes")
}

func TestAnOperationOfTheSyntaxChangesOnlyWhatItsOperandIsNotWhatThatReaches(t *testing.T) {
	t.Parallel()
	run(t, "example.com/referents")
}

func TestAFunctionWithNoGoBodyIsForeignCode(t *testing.T) {
	t.Parallel()
	run(t, "example.com/foreign")
}

func TestAFunctionFailsWhatFillingAVariableItNamesFailsAndNothingElseThatLoadingRuns(t *testing.T) {
	t.Parallel()
	run(t, "example.com/loaded/variables", "example.com/loaded/user", "example.com/loaded/dirty",
		"example.com/loaded/registry", "example.com/loaded/clock", "example.com/loaded/clean")
}

func TestAFailureOfFillingAVariableNamesTheVariable(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), newProbe(t, detail), "example.com/loaded/causes")
}

func TestEachFailureNamesItsCauseAndTheChainThatReachesIt(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), newProbe(t, detail), "example.com/chains")
}

func TestAFailureReachedThroughSeveralChainsNamesTheShortest(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), newProbe(t, detail), "example.com/shortest")
}

func TestAFailureNamesEveryStandardLibraryFunctionOutsideTheCatalogThatItOrAFailureItStandsForGoesThrough(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), newProbe(t, through),
		"example.com/uncataloged", "example.com/uncataloged/lib", "example.com/uncataloged/initialized",
		"example.com/uncataloged/several")
}

func TestAnOperationIsFreeOfAnAmbientEffectWhereItsArgumentsMeetTheConditionsItsEntryGives(t *testing.T) {
	t.Parallel()
	run(t, "example.com/conditional")
}

func TestFmtPrintsNoAddressOfAnErrorWhereItPrintsTheErrorByItsErrorMethod(t *testing.T) {
	t.Parallel()
	run(t, "example.com/printed")
}

func TestAnErrorIsComparedByIdentityWithASentinelThatIsAVariable(t *testing.T) {
	t.Parallel()
	run(t, "example.com/sentinels/exported", "example.com/sentinels/unexported")
}

func TestAnErrorIsComparedByItsTypeAndDataWithAValueThatHoldsNoIdentitySuchAsAConstantSentinel(t *testing.T) {
	t.Parallel()
	run(t, "example.com/sentinels/constants")
}

func TestAFunctionOfAPackageTheCatalogIsPartialForIsJudgedByItsEntryWhereItHasOne(t *testing.T) {
	t.Parallel()
	run(t, "example.com/partial")
}

func TestAFunctionOfAPackageTheCatalogIsPartialForIsJudgedByItsBodyWhereItHasNoEntry(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), newProbe(t, through), "example.com/partial/bodies")
}

func TestNamingADeclarationABuildConstraintSelectsReadsTheBuild(t *testing.T) {
	t.Parallel()
	run(t, "example.com/selected")
}

// The fixture declares one function for each of linux and darwin, and one
// for each of amd64 and arm64, so it builds only for those.
func TestAFileNameEndingInAnOperatingSystemOrAnArchitectureSelectsItsDeclarations(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), newProbe(t, detail), "example.com/selected/suffixed")
}

func TestADeclarationTheBuildSelectsIsOneToEveryPackageThatNamesIt(t *testing.T) {
	t.Parallel()
	run(t, "example.com/selected/user", "example.com/selected/lib")
}

func TestGlobalInitializationCodeThatNamesADeclarationTheBuildSelectsFailsTheFunctionsThatNameWhatItFills(t *testing.T) {
	t.Parallel()
	run(t, "example.com/selected/initialized")
}

// The fixture is a module of its own, so that the package it imports
// belongs to a dependency: a module at a version.
func TestADeclarationADependencySelectsByBuildIsNoAmbientRead(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(analysistest.TestData(), "versioned")
	analysistest.Run(t, dir, newProbe(t, describe), "example.com/project")
}

func TestTheVerdictOnACatalogedOperationComesFromItsEntry(t *testing.T) {
	t.Parallel()
	provenpurityAnalyzer, err := provenpurity.NewAnalyzer()
	if err != nil {
		t.Fatal(err)
	}
	probe := &analysis.Analyzer{
		Name:             "vettedprobe",
		Doc:              "reports the verdicts on the functions the package takes as values",
		Requires:         []*analysis.Analyzer{provenpurityAnalyzer},
		URL:              "",
		Flags:            *flag.NewFlagSet("vettedprobe", flag.ContinueOnError),
		RunDespiteErrors: false,
		ResultType:       nil,
		FactTypes:        nil,
		Run: func(pass *analysis.Pass) (any, error) {
			res, ok := pass.ResultOf[provenpurityAnalyzer].(provenpurity.Result)
			if !ok {
				return nil, errors.New("no provenpurity result")
			}
			for id, obj := range pass.TypesInfo.Uses {
				if fn, ok := obj.(*types.Func); ok {
					pass.Reportf(id.Pos(), "%s", describe(res, fn))
				}
			}
			return nil, nil
		},
	}
	analysistest.Run(t, analysistest.TestData(), probe, "example.com/vetted")
}
