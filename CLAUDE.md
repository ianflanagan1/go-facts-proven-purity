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

## Checks

Every linter, analyzer and unit test runs from the git pre-commit hook,
`.githooks/pre-commit`, which `task setup` turns on. It runs `task
pre-commit`, the fast local gate, which adds what the fixers changed to the
commit. That task refuses to run while the working tree has unstaged changes
or untracked files, so commit with `git add -A && git commit -m "…"`, and
stage everything before running it by hand. No Claude
Code hook checks this project: static-checks leaves alone a project with a
`pre-commit` task.

Run each as `devbox run -- task <name>`:

| Task | Runs |
|---|---|
| `fix` | Every auto-fixer, fixes applied: `golangci-lint fmt`, the custom fixers, `golangci-lint run --fix` and `go mod tidy`. Fails only when a tool errors, never on a finding it can't fix |
| `fix:check` | The same fixers without fixing; fails if any would change a file |
| `lint` | The project's own rules: the pinned toolchain, no import from `testdata/`, and `coupled` |
| `analyze` | `go vet`, golangci-lint (with exhaustruct, which requires every field in every struct literal, and exhaustive, which requires every constant of an enum in each switch on it), the custom analyzers, govulncheck and deadcode |
| `test:unit` | `go test -race ./...` |
| `test:all` (alias `test`) | `go test -race -tags integration ./...`, which would add integration tests; there are none yet |
| `pre-commit` | Refuses unless everything is staged, then `fix`, `lint`, `analyze`, `test:unit`, in that order, then `git add -A`; the hook and `task agent:land` run it |
| `check` | `fix:check`, `lint`, `analyze`, `test:all`; for CI, and changes nothing |

## Tools and layout

The tasks and linter settings come from go-preset-ianf-strict-2
(`~/projects/go/presets/ianf-strict-2`): each task in `Taskfile.yml` runs the
preset's task of the same name from its `Taskfile.project.yml`, and
golangci-lint reads the preset's `.config/.golangci.yml`. Change a check
there, not here.

`devbox.json` pins its own tools rather than including the preset's
`plugin.json`. Its `GOTOOLCHAIN` must match the one in `plugin.json`, which
`lint` checks: when the preset moves to a new Go release, change it here too.

code-rulebook and the custom analyzers aren't required in `go.mod` yet.
Until they are published and pinned, `go.work` (not committed, a symlink to
`../../shared.go.work`, the workspace the Go projects in `~/projects/go`
share) lists their modules, this module's among them, and the preset's `fix`,
`fix:check` and `analyze` tasks build the custom analyzers from there and run
them on `./...`.

`provenpurity` declares records (the catalog's YAML) and shells, so a value
struct can't be declared in it: one goes in a package of its own under
`internal/`, with its parse function, as `internal/argumentcondition` is.

The analyzer reports nothing, so its tests read its result through a
test-only probe analyzer in `provenpurity_test.go` that reports each
function's verdict, and check that with `// want` expectations in the
fixtures under `provenpurity/testdata/src`.

Parallel agent sessions each work in a slot of the agent worktree pool
(`task agent:start`; see `~/projects/agent-worktrees/README.md`), configured by
`.agent-worktrees.toml`. A slot is at `~/agent-worktrees/go/facts/proven-purity/slot-NN`,
so a path to anything outside the repository must not be relative: each slot
gets its own `go.work`, written from the main checkout's with the slot's path in
place of the main checkout's.

@~/projects/agent-worktrees/AGENT.md
