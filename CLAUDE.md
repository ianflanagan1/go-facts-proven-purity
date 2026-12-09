# go-facts-proven-purity

A library: the analyzer in `provenpurity` judges whether each Go function is
proven-purity-preserving, as code-rulebook's vocabulary defines the term
(`rulebook/vocabulary/terms.yaml`), and on failure names each item of the
definition it fails, with the parameter, the cause, the position and the call
chain. It exports a fact per function and per package and reports nothing. It
has no command.

It reads code-rulebook's Go operation-catalog and its list of changeable
standard-library value-holders from code-rulebook's embedded files
(`coderulebook.Files()`), never a copy. `loadCatalog` fails when an operation
of the syntax that the analyzer doesn't classify gains an ambient effect, a
tagged parameter or a within-run platform-variance: model it in
`syntax.go` and add it to `modeledSyntax`.

`devbox run -- task check` runs every check: vet, golangci-lint (with
exhaustruct and exhaustive), the custom analyzers and the tests.

The tasks and linter settings come from go-preset-ianf-strict-2
(`~/projects/go/presets/ianf-strict-2`): each task in `Taskfile.yml` runs the
preset's task of the same name from its `Taskfile.project.yml`, and
golangci-lint reads the preset's `.config/.golangci.yml`. Change a check
there, not here.

code-rulebook and the custom analyzers aren't required in `go.mod` yet.
Until they are published and pinned, `go.work` (not committed, a symlink to
`../../shared.go.work`, the workspace the Go projects in `~/projects/go`
share) lists their modules, this module's among them.

`provenpurity` declares records (the catalog's YAML) and shells, so a value
struct can't be declared in it: one goes in a package of its own under
`internal/`, with its parse function, as `internal/argumentcondition` is.

The analyzer reports nothing, so its tests read its result through a
test-only probe analyzer in `provenpurity_test.go` that reports each
function's verdict, and check that with `// want` expectations in the
fixtures under `provenpurity/testdata/src`.
