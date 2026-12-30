# bazel-workspace-go

Bazel workspace discovery, `.bazelignore`, package boundaries, canonical load labels, `MODULE.bazel` parsing, and Starlark load-graph analysis for Go.

## Commands

```bash
just setup     # Install hooks and tools
just build     # Build
just test      # Run tests
just lint      # Run linter
just fmt       # Format code
just check     # Run all quality checks (what CI runs)
```

## Conventions

- Conventional Commits: `type(scope): description` (max 72 chars)
- Format with gofmt before committing
- Lint with golangci-lint -- all warnings are errors
- Tests must pass with race detector enabled
- Keep root `go.mod` free of dev-only tool dependencies (use `tools.go.mod` / `tools/lint/go.mod`)
