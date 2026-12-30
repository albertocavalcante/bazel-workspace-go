package bazelworkspace

import (
	"bytes"
	"os"
	"path"
	"path/filepath"

	"go.starlark.net/syntax"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// RepoBinding records whether an apparent repository or extension file is bound
// in non-dev and/or dev_dependency=True contexts in MODULE.bazel.
type RepoBinding struct {
	NonDev bool
	Dev    bool
}

// Module holds static metadata parsed from MODULE.bazel and its include()d
// segment files without evaluating Starlark code.
type Module struct {
	// Present is true when MODULE.bazel existed and parsed cleanly.
	Present bool

	// Name and RepoName come from module(name = ..., repo_name = ...).
	Name     string
	RepoName string

	// Apparent maps every apparent repository name declared via module(),
	// bazel_dep(), use_repo(), or use_repo_rule() to its dev/non-dev binding.
	Apparent map[string]RepoBinding

	// RenamedDeps maps bazel_dep(name = "foo", repo_name = "bar") -> "bar"
	// when repo_name differs from name.
	RenamedDeps map[string]string

	// ExtensionFiles maps repo-relative slash paths named by use_extension()
	// or use_repo_rule() to their dev/non-dev usage.
	ExtensionFiles map[string]RepoBinding
}

// SelfName returns the apparent name by which the module refers to itself
// (RepoName if set, otherwise Name).
func (m *Module) SelfName() string {
	if m == nil {
		return ""
	}
	if m.RepoName != "" {
		return m.RepoName
	}
	return m.Name
}

// IsSelfRepo reports whether apparentRepo refers to this main module.
func (m *Module) IsSelfRepo(apparentRepo string) bool {
	if m == nil || !m.Present || apparentRepo == "" {
		return false
	}
	if m.RepoName != "" && apparentRepo == m.RepoName {
		return true
	}
	if m.Name != "" && apparentRepo == m.Name {
		if m.RepoName != "" {
			if _, ok := m.Apparent[m.Name]; ok {
				return false
			}
		}
		return true
	}
	return false
}

// IsDevOnlyRepo reports whether apparentRepo is bound exclusively with
// dev_dependency = True.
func (m *Module) IsDevOnlyRepo(apparentRepo string) bool {
	if m == nil || !m.Present {
		return false
	}
	b, ok := m.Apparent[apparentRepo]
	return ok && b.Dev && !b.NonDev
}

// RenamedTarget returns the aliased repo_name if origName was renamed via
// bazel_dep(name = origName, repo_name = alias) and origName has no apparent
// binding of its own.
func (m *Module) RenamedTarget(origName string) (string, bool) {
	if m == nil || !m.Present {
		return "", false
	}
	alias, ok := m.RenamedDeps[origName]
	if !ok {
		return "", false
	}
	if _, bound := m.Apparent[origName]; bound {
		return "", false
	}
	return alias, true
}

// IsDevOnlyExtension reports whether repo-relative slash path rel is referenced
// only by dev_dependency = True use_extension() calls.
func (m *Module) IsDevOnlyExtension(rel string) bool {
	if m == nil || !m.Present {
		return false
	}
	b := m.ExtensionFiles[rel]
	return b.Dev && !b.NonDev
}

func (m *Module) addApparent(name string, isDev bool) {
	if name != "" {
		bindRepo(m.Apparent, name, isDev)
	}
}

func bindRepo(bindings map[string]RepoBinding, key string, isDev bool) {
	b := bindings[key]
	if isDev {
		b.Dev = true
	} else {
		b.NonDev = true
	}
	bindings[key] = b
}

// LoadModule parses <repoRoot>/MODULE.bazel and any include()d segment files.
// Returns (nil, nil) if MODULE.bazel does not exist.
func LoadModule(fs FS, repoRoot string) (*Module, error) {
	fs = defaultFS(fs)
	modPath := filepath.Join(repoRoot, "MODULE.bazel")
	if !fs.FileExists(modPath) {
		return nil, nil
	}
	info := &Module{
		Apparent:       make(map[string]RepoBinding),
		RenamedDeps:    make(map[string]string),
		ExtensionFiles: make(map[string]RepoBinding),
	}
	visited := make(map[string]bool)
	if err := parseModuleFile(fs, repoRoot, modPath, info, visited); err != nil {
		return nil, err
	}
	info.Present = true
	return info, nil
}

// BazelModuleName returns the apparent self-name (repo_name or name) of the
// MODULE.bazel rooted at dir, using os.OpenRoot so symlinks cannot escape dir.
// Returns "" if MODULE.bazel is absent, malformed, or uses non-literal args.
func BazelModuleName(dir string) string {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return ""
	}
	defer func() { _ = root.Close() }()
	if info, err := root.Stat("MODULE.bazel"); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	src, err := root.ReadFile("MODULE.bazel")
	if err != nil {
		return ""
	}
	file, err := (&syntax.FileOptions{}).Parse("MODULE.bazel", stripBOM(src), 0)
	if err != nil {
		return ""
	}
	for _, stmt := range file.Stmts {
		expr, ok := stmt.(*syntax.ExprStmt)
		if !ok {
			continue
		}
		call, ok := expr.X.(*syntax.CallExpr)
		if !ok {
			continue
		}
		if fn, ok := call.Fn.(*syntax.Ident); ok && fn.Name == "module" {
			return strictModuleCallName(call)
		}
	}
	return ""
}

func strictModuleCallName(call *syntax.CallExpr) string {
	args := make(map[string]string, 2) //nolint:mnd // name and repo_name
	for _, arg := range call.Args {
		bin, ok := arg.(*syntax.BinaryExpr)
		if !ok || bin.Op != syntax.EQ {
			return "" // **kwargs or positional arg could set either name
		}
		key, ok := bin.X.(*syntax.Ident)
		if !ok || (key.Name != "name" && key.Name != "repo_name") {
			continue
		}
		lit, ok := bin.Y.(*syntax.Literal)
		if !ok {
			return ""
		}
		val, ok := lit.Value.(string)
		if !ok {
			return ""
		}
		args[key.Name] = val
	}
	if args["repo_name"] != "" {
		return args["repo_name"]
	}
	return args["name"]
}

func parseModuleFile(fs FS, repoRoot, modPath string, info *Module, visited map[string]bool) error {
	clean := filepath.Clean(modPath)
	if visited[clean] {
		return nil
	}
	visited[clean] = true

	src, err := fs.ReadFile(clean)
	if err != nil {
		return err
	}
	file, err := (&syntax.FileOptions{}).Parse(clean, stripBOM(src), 0)
	if err != nil {
		return err
	}

	extDev := make(map[string]bool)
	repoRules := make(map[string]bool)

	for _, stmt := range file.Stmts {
		switch s := stmt.(type) {
		case *syntax.AssignStmt:
			handleModuleAssign(s, extDev, repoRules)
		case *syntax.ExprStmt:
			handleModuleExpr(fs, repoRoot, clean, s, info, extDev, repoRules, visited)
		}
	}
	addExtensionFiles(info, file)
	return nil
}

func handleModuleAssign(s *syntax.AssignStmt, extDev, repoRules map[string]bool) {
	if s.Op != syntax.EQ {
		return
	}
	lhs, ok := s.LHS.(*syntax.Ident)
	if !ok {
		return
	}
	call, ok := s.RHS.(*syntax.CallExpr)
	if !ok {
		return
	}
	fn, ok := call.Fn.(*syntax.Ident)
	if !ok {
		return
	}
	switch fn.Name {
	case "use_extension":
		extDev[lhs.Name] = kwDevDependency(call)
	case "use_repo_rule":
		repoRules[lhs.Name] = true
	}
}

func handleModuleExpr(
	fs FS,
	repoRoot, cleanPath string,
	s *syntax.ExprStmt,
	info *Module,
	extDev, repoRules, visited map[string]bool,
) {
	call, ok := s.X.(*syntax.CallExpr)
	if !ok {
		return
	}
	fn, ok := call.Fn.(*syntax.Ident)
	if !ok {
		return
	}
	switch fn.Name {
	case "module":
		handleModuleDecl(call, info)
	case "bazel_dep":
		handleBazelDep(call, info)
	case "use_repo":
		handleUseRepo(call, info, extDev)
	case "include":
		handleModuleInclude(fs, repoRoot, cleanPath, call, info, visited)
	default:
		if repoRules[fn.Name] {
			if name, ok := kwString(call, "name"); ok && name != "" {
				info.addApparent(name, kwDevDependency(call))
			}
		}
	}
}

func handleModuleDecl(call *syntax.CallExpr, info *Module) {
	name, _ := kwString(call, "name")
	repoName, _ := kwString(call, "repo_name")
	if name != "" {
		info.Name = name
	}
	if repoName != "" {
		info.RepoName = repoName
	}
	if repoName != "" {
		info.addApparent(repoName, false)
	} else if name != "" {
		info.addApparent(name, false)
	}
}

func handleBazelDep(call *syntax.CallExpr, info *Module) {
	name, hasName := kwString(call, "name")
	if !hasName || name == "" {
		return
	}
	repoName, hasRepoName := kwString(call, "repo_name")
	isDev := kwDevDependency(call)
	apparent := name
	if hasRepoName && repoName != "" {
		apparent = repoName
		if repoName != name {
			if _, exists := info.RenamedDeps[name]; !exists {
				info.RenamedDeps[name] = repoName
			}
		}
	}
	info.addApparent(apparent, isDev)
}

func handleUseRepo(call *syntax.CallExpr, info *Module, extDev map[string]bool) {
	const minUseRepoArgs = 2
	if len(call.Args) < minUseRepoArgs {
		return
	}
	extID, ok := call.Args[0].(*syntax.Ident)
	if !ok {
		return
	}
	isDev := extDev[extID.Name]
	for _, arg := range call.Args[1:] {
		switch a := arg.(type) {
		case *syntax.Literal:
			if s, ok := a.Value.(string); ok && s != "" {
				info.addApparent(s, isDev)
			}
		case *syntax.BinaryExpr:
			if a.Op == syntax.EQ {
				if key, ok := a.X.(*syntax.Ident); ok && key.Name != "" {
					info.addApparent(key.Name, isDev)
				}
			}
		}
	}
}

func handleModuleInclude(fs FS, repoRoot, cleanPath string, call *syntax.CallExpr, info *Module, visited map[string]bool) {
	if len(call.Args) != 1 {
		return
	}
	lit, ok := call.Args[0].(*syntax.Literal)
	if !ok {
		return
	}
	labelStr, ok := lit.Value.(string)
	if !ok || !IsLabel(labelStr) {
		return
	}
	lbl, err := ParseLabel(labelStr)
	if err != nil || lbl.Repo != "" {
		return
	}
	var incPath string
	if lbl.Relative {
		incPath = filepath.Join(filepath.Dir(cleanPath), filepath.FromSlash(lbl.File))
	} else {
		incPath = filepath.Join(repoRoot, filepath.FromSlash(lbl.Package), filepath.FromSlash(lbl.File))
	}
	if fs.FileExists(incPath) {
		// Best-effort include parsing: a malformed segment does not abort MODULE.bazel.
		_ = parseModuleFile(fs, repoRoot, incPath, info, visited)
	}
}

func addExtensionFiles(info *Module, file *syntax.File) {
	syntax.Walk(file, func(n syntax.Node) bool {
		call, ok := n.(*syntax.CallExpr)
		if !ok {
			return true
		}
		fn, ok := call.Fn.(*syntax.Ident)
		if !ok {
			return true
		}
		keyword, isDev := "", false
		switch fn.Name {
		case "use_extension":
			keyword, isDev = "extension_bzl_file", kwDevDependency(call)
		case "use_repo_rule":
			keyword = "repo_rule_bzl_file"
		default:
			return true
		}
		label, ok := kwString(call, keyword)
		if !ok && len(call.Args) > 0 {
			if lit, isLit := call.Args[0].(*syntax.Literal); isLit {
				label, ok = lit.Value.(string)
			}
		}
		if !ok || !IsLabel(label) {
			return true
		}
		lbl, err := ParseLabel(label)
		if err == nil && (lbl.Repo == "" || lbl.Main || lbl.Repo == info.Name || lbl.Repo == info.RepoName) {
			bindRepo(info.ExtensionFiles, path.Join(lbl.Package, lbl.File), isDev)
		}
		return true
	})
}

func kwString(call *syntax.CallExpr, keyName string) (string, bool) {
	for _, arg := range call.Args {
		bin, ok := arg.(*syntax.BinaryExpr)
		if !ok || bin.Op != syntax.EQ {
			continue
		}
		id, ok := bin.X.(*syntax.Ident)
		if !ok || id.Name != keyName {
			continue
		}
		lit, ok := bin.Y.(*syntax.Literal)
		if !ok {
			return "", false
		}
		s, ok := lit.Value.(string)
		return s, ok
	}
	return "", false
}

func kwDevDependency(call *syntax.CallExpr) bool {
	for _, arg := range call.Args {
		bin, ok := arg.(*syntax.BinaryExpr)
		if !ok || bin.Op != syntax.EQ {
			continue
		}
		id, ok := bin.X.(*syntax.Ident)
		if !ok || id.Name != "dev_dependency" {
			continue
		}
		val, ok := bin.Y.(*syntax.Ident)
		return ok && val.Name == "True"
	}
	return false
}

func stripBOM(src []byte) []byte {
	return bytes.TrimPrefix(src, utf8BOM)
}
