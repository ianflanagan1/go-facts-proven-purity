# go-facts-proven-purity

A Go analysis library that judges, from the code, whether each function is
**proven-purity-preserving**, as [code-rulebook](https://github.com/ianflanagan1/code-rulebook)'s
vocabulary defines it, and when it isn't, says which items of the definition
it fails and what fails each. It reports nothing itself.

A function is proven-purity-preserving exactly when:

1. **ambient-read**: no code it can reach reads an ambient effect (the clock,
   a file, an environment variable, global state…), and the global
   initialization code its package loads, outside the standard library,
   performs no ambient operation;
2. **ambient-write**: no code it can reach writes one;
3. each parameter, its receiver among them, is
   (a) **argument-changing**-free: no code it can reach changes what the
   parameter is bound to, and
   (b) **identity-reading**-free: no code it can reach compares it by identity;
4. **within-run-platform-variance**: no code it can reach holds an operation
   whose result can differ within one run, such as a floating-point
   multiply-add the compiler fuses at some call-sites;
5. **foreign-code**: no code it can reach is written in another language.

What code can reach is its body, every function literal in it, every
function it calls or takes as a value, and every method of every type it
builds. Operations of the standard library and the syntax are judged by
code-rulebook's Go operation-catalog rather than their bodies. Calls through
a function value or an interface value the function was passed are its
caller's code; other calls the code doesn't settle fail items 1, 2 and 4.

Naming a declaration of the project's own that the build selects fails
item 1: another build of the same source can hold another declaration of
that name, so the name reads the build's choice. The build selects a
declaration in a file with a build constraint (a `//go:build` or `// +build`
line, or a file name ending in an operating system or an architecture, such
as `_linux.go`), and a constant, variable or type declared from one. The
project's own is every package in a module with no version: the module
being built and the modules of its workspace. What a dependency selects by
build is a platform-variance, and fails nothing.

The check is sound, not complete: what it proves is purity-preserving under
the vocabulary's assumptions, and some purity-preserving functions fail it.
One of those assumptions is that the code it reads is the code that runs.
It reads one build, so it shows nothing of the code a dependency declares
for another build, or of global initialization code in a file another build
selects: run it once for each platform the program is built for.

## Using it

```go
provenpurityAnalyzer, err := provenpurity.NewAnalyzer()
// list it in your analyzer's Requires, then:
res := pass.ResultOf[provenpurityAnalyzer].(provenpurity.Result)
v, ok := res.VerdictOf(fn) // any *types.Func: local, imported or cataloged
if ok && !v.Proven() {
	for _, f := range v.Failures {
		// f.Aspect, f.Parameter, f.Cause, f.Position, f.Via
	}
}
```

`Verdict.CodeRunningParameters` names the parameters through which the
function runs code its caller supplies (those that aren't
proven-code-ignoring).

The analyzer tells the project's own packages from a dependency's by
`pass.Module`, so the driver must set it: `go vet` does, and a program that
loads with `go/packages` must ask for `packages.NeedModule`. A package the
driver gives no module counts as the project's own, so every declaration it
selects by build fails the functions that name it.
