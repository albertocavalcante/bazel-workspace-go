# bazel-workspace-go

[![CI](https://github.com/albertocavalcante/bazel-workspace-go/actions/workflows/ci.yml/badge.svg)](https://github.com/albertocavalcante/bazel-workspace-go/actions/workflows/ci.yml)
[![Quality Gate Status](https://sonarcloud.io/api/project_badges/measure?project=albertocavalcante_bazel-workspace-go&metric=alert_status)](https://sonarcloud.io/summary/new_code?id=albertocavalcante_bazel-workspace-go)
[![Coverage](https://sonarcloud.io/api/project_badges/measure?project=albertocavalcante_bazel-workspace-go&metric=coverage)](https://sonarcloud.io/summary/new_code?id=albertocavalcante_bazel-workspace-go)
[![Go Reference](https://pkg.go.dev/badge/github.com/albertocavalcante/bazel-workspace-go.svg)](https://pkg.go.dev/github.com/albertocavalcante/bazel-workspace-go)

Bazel workspace discovery, `.bazelignore`, package boundaries, canonical load labels, `MODULE.bazel` parsing, and Starlark load-graph analysis for Go.

Extracted and unified from [`albertocavalcante/sky`](https://github.com/albertocavalcante/sky) (`workspacecheck`, `linter/workspace.go`, `dialects/repository`, `resolver/label.go`, and `query/index/graph.go`).

## Features

- **Workspace & package discovery (`locate.go`)**: Thread-safe `Locator` with symlink-confined `os.OpenRoot` lookups, `FindRepoRoot`, `FindPackageDir`, and pluggable `FS` interface for in-memory LSP overlays.
- **`.bazelignore` (`ignore.go`)**: Reads `<repoRoot>/.bazelignore` as Bazel does, including what it rejects, and matches repo-relative slash paths against the ignored directories.
- **Canonical load labels (`label.go`)**: Strict `IsLabel` / `ParseLabel` supporting `:file`, `//pkg:file`, `@//pkg:file`, `@@//pkg:file`, `@repo//pkg:file`, and `@@repo//pkg:file` with path-traversal protection.
- **`MODULE.bazel` metadata (`module.go`)**: Static Starlark syntax parsing (no execution) of `MODULE.bazel` and `include()`d segments for `module()`, `bazel_dep()`, `use_extension()`, `use_repo()`, and `use_repo_rule()` bindings, plus `BazelModuleName`.
- **Load graph (`graph.go`)**: Directed import graph with direct/transitive `Imports`, `Importers`, and deterministic `DetectCycles`.

## Development

```bash
just setup      # install lefthook git hooks
just test-race  # run tests with race detector
just check      # lint-config, fmt-check, vet, lint, test
```

## License

Apache-2.0. See [LICENSE](LICENSE).
