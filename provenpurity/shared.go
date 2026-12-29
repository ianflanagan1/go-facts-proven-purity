package provenpurity

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// Go's code takes it that a string's bytes never change: a map keeps a key
// where the hash of its bytes was, by a seed that the runtime chose, and the
// compiler drops a copy that only a change could tell. So a string that shares
// the bytes of a slice, which code makes by rereading the slice's storage as a
// string, is one only as long as nothing changes those bytes. The flows don't
// trace strings, so the check asks that of every change to the bytes that can
// come after the string is made, whether the code uses the string then or not.

// share is where code makes a string that shares bytes it has another way, by
// a reread or by a call of a function that does so with what it is passed.
type share struct {
	// Of is the expression that the code has those bytes by: what it
	// rereads, or what it passes.
	Of ast.Expr
	// Storage is every place that those bytes can be in.
	Storage []origin
	Pos     token.Pos
}

// sharesOperands records that a call at pos that passes operands shares the
// bytes that a function whose verdict is v says it can.
func (j *judge) sharesOperands(v Verdict, operands map[string][]ast.Expr, pos token.Pos) {
	for _, param := range v.SharedParameters {
		for _, e := range operands[param] {
			j.Shares = append(j.Shares, share{Of: e, Storage: j.Flows.yielded(e), Pos: pos})
		}
	}
}

// changesStorage records that the code at pos changes what is in each piece of
// storage that origins names.
func (j *judge) changesStorage(origins []origin, pos token.Pos) {
	for _, o := range origins {
		if isStorage(o) {
			j.Changed[o] = append(j.Changed[o], pos)
		}
	}
}

// assignsOwn records an assignment of dst where that is a local variable, or a
// part of one that the code reaches through no pointer, slice or map. One of a
// reference changes which storage the variable refers to, and no byte there.
// times says how often the code assigns dst.
func (j *judge) assignsOwn(dst ast.Expr, times assignmentTimes) {
	root := rootIdent(dst)
	if root == nil || !j.isOwnStorage(dst) || isReference(j.Pass.TypesInfo.TypeOf(dst)) {
		return
	}
	// A variable that the code declares there is a new one each time, but for
	// a loop's, which Go before 1.22 keeps for every iteration.
	v, ok := j.Flows.objectOf(root).(*types.Var)
	if ok && !isPackageLevel(v) && (j.Pass.TypesInfo.Uses[root] != nil || times == assignedEachIteration) {
		j.changesStorage([]origin{varOrigin(originLocal, v)}, dst.Pos())
	}
}

// hands records that the code passes each of values to code that the check
// doesn't read, which can keep it and change it at any time.
func (j *judge) hands(values []ast.Expr) {
	for _, e := range values {
		for _, o := range j.Flows.yielded(e) {
			j.Handed.add(o)
		}
	}
}

// settleShares judges each string that decl, the function judged, makes of
// bytes it has another way: names the parameters whose bytes one can share,
// since the function's caller can change those, and fails it where the bytes
// can change otherwise.
func (j *judge) settleShares(decl *ast.FuncDecl) {
	if len(j.Shares) == 0 {
		return
	}
	kept := j.kept(decl)
	given := originSet{}
	for _, loop := range j.Flows.Loops {
		for _, o := range j.Flows.yielded(loop.X) {
			given.add(o)
		}
	}
	order := newSequence(decl.Body)
	var changing []share
	for _, s := range j.Shares {
		j.namesShared(s)
		if slices.ContainsFunc(s.Storage, func(o origin) bool {
			return !isReferenceVariable(o) && (given.has(o) || kept.has(o) || j.mayChange(o, s, order))
		}) {
			changing = append(changing, s)
		}
	}
	j.failsShares(changing)
}

// isReferenceVariable reports whether o is a local variable that only refers
// to other storage, and so has none of a slice's bytes in its own.
func isReferenceVariable(o origin) bool {
	return o.Kind == originLocal && isReference(o.Var.Type())
}

// failsShares fails the code for each of shares, whose bytes something may
// change later, as code that the check can't settle: what the code then finds
// in a map by the string turns on the seed that the runtime chose, and what it
// reads from a copy of the string on whether the compiler makes the copy,
// which it can at one call-site and not at another. The catalog records no
// operation for it.
func (j *judge) failsShares(shares []share) {
	for _, s := range shares {
		j.unsettled(s.Pos, changingShare("a slice"), nil)
	}
}

// changingShare is the cause of a failure for a string that shares the bytes
// of what the code names of.
func changingShare(of string) string {
	return fmt.Sprintf("a string that shares the bytes of %s, which the check can't tell that nothing changes later", of)
}

// namesShared records each of the function's parameters whose bytes s shares.
func (j *judge) namesShared(s share) {
	for _, o := range s.Storage {
		if o.Kind != originParam {
			continue
		}
		if name, ok := j.Params[o.Var]; ok {
			j.SharedParameters.add(name)
		}
	}
}

// mayChange reports whether what is in the storage that o names can change
// once the code has made s, other than by what the function's caller does
// later: the code changes it and the check can't tell that it does so before,
// or code that the check doesn't read here can. What the caller supplied
// changes nothing that the caller passed, since whether a function is proven
// is asked only of calls where it doesn't.
func (j *judge) mayChange(o origin, s share, order sequence) bool {
	switch o.Kind {
	case originParam:
		if _, isOwn := j.Params[o.Var]; !isOwn {
			return true
		}
	case originGlobal, originUnknown, originGiven:
		return true
	case originFresh, originLocal:
	case originLiteral, originFunc, originCopy, originTyped, originUntold:
		return false
	}
	return slices.ContainsFunc(j.Changed[o], func(pos token.Pos) bool { return !order.isBefore(pos, s) })
}

// kept is the storage that the function built and that code can reach other
// than by a string once the function has returned, or that the function hands
// to code that the check doesn't read.
func (j *judge) kept(decl *ast.FuncDecl) originSet {
	set := originSet{}
	set.addAll(j.Handed)
	set.addAll(j.storedOutside())
	set.addAll(j.returned(decl))
	j.Flows.follow(set)
	j.Flows.addResults(set)
	for o := range set {
		if _, isOwn := j.Params[o.Var]; isOwn && fromVariable(o) {
			delete(set, o)
		}
	}
	return set
}

// storedOutside is what the code stores where code outside the function can
// find it: in what a parameter is bound to, in what a package-level variable
// holds, or in storage that the check can't trace.
func (j *judge) storedOutside() originSet {
	set := originSet{}
	for o, held := range j.Flows.Held {
		switch o.Kind {
		case originParam, originGlobal, originUnknown:
			set.addAll(held)
		case originFresh, originLocal, originLiteral, originFunc, originCopy, originTyped, originUntold, originGiven:
		}
	}
	return set
}

// returned is what decl gives its caller, and each variable that a return
// statement of it, or of a function literal in it, assigns: a named result
// that holds its bytes in itself, as an array does.
func (j *judge) returned(decl *ast.FuncDecl) originSet {
	set := originSet{}
	for _, ret := range returnsIn(decl.Body) {
		for _, e := range ret.Results {
			set.addAll(j.Flows.of(e))
		}
	}
	results := fieldNames(decl.Type.Results)
	for _, name := range results {
		set.addAll(j.Flows.of(name))
	}
	for _, lit := range literalsIn(decl.Body) {
		results = append(results, fieldNames(lit.Type.Results)...)
	}
	for _, name := range results {
		if v, ok := j.Pass.TypesInfo.Defs[name].(*types.Var); ok && !isReference(v.Type()) {
			set.add(varOrigin(originLocal, v))
		}
	}
	return set
}

// sequence tells which code of a function's body runs before which.
type sequence struct {
	Body *ast.BlockStmt
	// Jumps is whether the body has a goto, which can go back.
	Jumps jumping
}

func newSequence(body *ast.BlockStmt) sequence {
	jumps := false
	ast.Inspect(body, func(n ast.Node) bool {
		branch, ok := n.(*ast.BranchStmt)
		jumps = jumps || ok && branch.Tok == token.GOTO
		return true
	})
	if jumps {
		return sequence{Body: body, Jumps: jumpsWithGoto}
	}
	return sequence{Body: body, Jumps: jumpsNowhere}
}

// isBefore reports whether the change at pos is always done when the code
// makes s, and never done again: it is in an earlier statement, or in what s
// is made of, and no loop, deferred call or function literal can run it later.
func (q sequence) isBefore(pos token.Pos, s share) bool {
	if q.Jumps == jumpsWithGoto {
		return false
	}
	statement := ast.Stmt(q.Body)
	for _, n := range q.around(pos) {
		if runsLater(n, s) {
			return false
		}
		if inner, ok := n.(ast.Stmt); ok {
			statement = inner
		}
	}
	return statement.End() <= s.Pos || s.Of.Pos() <= pos && pos < s.Of.End()
}

// around lists the nodes of the body that pos is in, the outermost first.
func (q sequence) around(pos token.Pos) []ast.Node {
	var nodes []ast.Node
	ast.Inspect(q.Body, func(n ast.Node) bool {
		if n == nil || pos < n.Pos() || pos >= n.End() {
			return false
		}
		nodes = append(nodes, n)
		return true
	})
	return nodes
}

// runsLater reports whether n, a node that some code is in, can run that code
// once the code has made s: n is a function literal or a deferred call, which
// run whenever they are called, or a loop that makes s too.
func runsLater(n ast.Node, s share) bool {
	switch n.(type) {
	case *ast.FuncLit, *ast.DeferStmt, *ast.GoStmt:
		return true
	case *ast.ForStmt, *ast.RangeStmt:
		return n.Pos() <= s.Pos && s.Pos < n.End()
	default:
		return false
	}
}

// unnamedLookup gives unnamed of each verdict that lookup gives.
func unnamedLookup(lookup func(fn *types.Func) (Verdict, bool)) func(fn *types.Func) (Verdict, bool) {
	return func(fn *types.Func) (Verdict, bool) {
		v, ok := lookup(fn)
		if !ok {
			return Verdict{Failures: nil, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesNoActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}, false
		}
		return unnamed(v), true
	}
}

// unnamed is the verdict v for code that reaches the function other than by a
// call that names it, such as code that takes it as a value: nothing there
// says whose bytes a string then shares, so it fails what code that the check
// can't settle does.
func unnamed(v Verdict) Verdict {
	if len(v.SharedParameters) == 0 {
		return v
	}
	cause := changingShare("its " + v.SharedParameters[0])
	failures := slices.Clone(v.Failures)
	for _, aspect := range []Aspect{AspectMutableAmbientRead, AspectAmbientWrite, AspectWithinRunPlatformVariance} {
		failures = append(failures, Failure{Aspect: aspect, Parameter: "", Cause: cause, Position: "", Via: nil, Uncataloged: noUncataloged()})
	}
	sortFailures(failures)
	return Verdict{
		Failures: failures, CodeRunningParameters: v.CodeRunningParameters, ResultRunningParameters: v.ResultRunningParameters,
		ShallowChangedParameters: v.ShallowChangedParameters, ArgumentFilledParameters: v.ArgumentFilledParameters, Gives: v.Gives, ConvertedTypeParameters: v.ConvertedTypeParameters, SharedParameters: nil,
	}
}

// assignmentTimes is how often code assigns a place.
type assignmentTimes int

const (
	// assignedOnce is once each time the statement runs.
	assignedOnce assignmentTimes = iota
	// assignedEachIteration is once for each iteration of a loop whose
	// variable the place is.
	assignedEachIteration
)

// jumping is whether a function's body has a goto, which can go back.
type jumping int

const (
	// jumpsNowhere is that it has none.
	jumpsNowhere jumping = iota
	// jumpsWithGoto is that it has one.
	jumpsWithGoto
)
