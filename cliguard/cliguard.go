package cliguard

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// RepoRoot walks upward from the current working directory to locate the
// nearest directory containing go.mod.
func RepoRoot(tb testing.TB) string {
	tb.Helper()
	dir, err := os.Getwd()
	if err != nil {
		tb.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			tb.Fatalf("no go.mod found above current directory")
		}
		dir = parent
	}
}

// StdlibOnly asserts that gomodPath declares zero external module dependencies.
func StdlibOnly(tb testing.TB, gomodPath string) {
	tb.Helper()
	DirectRequires(tb, gomodPath)
}

// DirectRequires asserts that every direct `require` module path in gomodPath
// appears in allowed.
func DirectRequires(tb testing.TB, gomodPath string, allowed ...string) {
	tb.Helper()
	raw, err := os.ReadFile(gomodPath)
	if err != nil {
		tb.Fatalf("read %s: %v", gomodPath, err)
	}
	allowSet := make(map[string]bool, len(allowed))
	for _, m := range allowed {
		allowSet[m] = true
	}
	inBlock := false
	for lineNo, line := range strings.Split(string(raw), "\n") {
		s := strings.TrimSpace(line)
		isIndirect := strings.Contains(s, "// indirect")
		if idx := strings.Index(s, "//"); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
		if s == "" {
			continue
		}
		switch {
		case s == "require (":
			inBlock = true
			continue
		case inBlock && s == ")":
			inBlock = false
			continue
		case strings.HasPrefix(s, "require "):
			rest := strings.TrimSpace(strings.TrimPrefix(s, "require "))
			fields := strings.Fields(rest)
			if len(fields) > 0 && !isIndirect && !allowSet[fields[0]] {
				tb.Errorf("%s:%d: disallowed direct dependency %q", gomodPath, lineNo+1, fields[0])
			}
		case inBlock:
			fields := strings.Fields(s)
			if len(fields) > 0 && !isIndirect && !allowSet[fields[0]] {
				tb.Errorf("%s:%d: disallowed direct dependency %q", gomodPath, lineNo+1, fields[0])
			}
		}
	}
}

// GofmtClean asserts that every .go file under dirs is formatted according to
// go/format.Source (skipping vendor, testdata, and hidden directories).
func GofmtClean(tb testing.TB, dirs ...string) {
	tb.Helper()
	for _, root := range dirs {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				name := d.Name()
				if name != "." && name != ".." && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				tb.Errorf("read %s: %v", path, err)
				return nil
			}
			formatted, err := format.Source(src)
			if err != nil {
				tb.Errorf("parse %s: %v", path, err)
				return nil
			}
			if !bytes.Equal(src, formatted) {
				tb.Errorf("%s is not gofmt-clean", path)
			}
			return nil
		})
		if err != nil {
			tb.Fatalf("walk %s: %v", root, err)
		}
	}
}

// GofmtDirs verifies that a Makefile variable lists every top-level directory
// under root that contains .go files.
func GofmtDirs(tb testing.TB, root, makefilePath, variable string) {
	tb.Helper()
	raw, err := os.ReadFile(makefilePath)
	if err != nil {
		tb.Fatalf("read %s: %v", makefilePath, err)
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		s := strings.TrimSpace(line)
		for _, op := range []string{":=", "?=", "="} {
			prefix := variable + " " + op
			if strings.HasPrefix(s, prefix) || strings.HasPrefix(s, variable+op) {
				_, rhs, _ := strings.Cut(s, op)
				for _, f := range strings.Fields(rhs) {
					listed[strings.TrimSuffix(f, "/")] = true
				}
			}
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		tb.Fatalf("readdir %s: %v", root, err)
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == "vendor" || e.Name() == "testdata" {
			continue
		}
		hasGo := false
		_ = filepath.WalkDir(filepath.Join(root, e.Name()), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") {
				hasGo = true
			}
			return nil
		})
		if hasGo && !listed[e.Name()] {
			tb.Errorf("%s contains .go files but is missing from %s in %s", e.Name(), variable, makefilePath)
		}
	}
}

// KnobRows verifies that every `<PREFIX>_*` env var referenced in Go source under
// root and every flag returned by verbFlags appears in the documentation file
// at tablePath.
func KnobRows(tb testing.TB, root, prefix, tablePath string, verbFlags func() []string) {
	tb.Helper()
	docBytes, err := os.ReadFile(tablePath)
	if err != nil {
		tb.Fatalf("read %s: %v", tablePath, err)
	}
	doc := string(docBytes)
	envRe := regexp.MustCompile(`\b` + regexp.QuoteMeta(strings.TrimSuffix(prefix, "_")+"_") + `[A-Z0-9_]+\b`)
	foundEnvs := map[string]bool{}
	for _, pf := range loadGoFiles(tb, root) {
		ast.Inspect(pf.syn, func(n ast.Node) bool {
			bl, ok := n.(*ast.BasicLit)
			if !ok || bl.Kind != token.STRING {
				return true
			}
			lit, err := strconv.Unquote(bl.Value)
			if err != nil {
				return true
			}
			for _, m := range envRe.FindAllString(lit, -1) {
				foundEnvs[m] = true
			}
			return true
		})
	}
	var envs []string
	for e := range foundEnvs {
		envs = append(envs, e)
	}
	slices.Sort(envs)
	for _, e := range envs {
		if !strings.Contains(doc, e) {
			tb.Errorf("env knob %s is referenced in source but undocumented in %s", e, tablePath)
		}
	}
	if verbFlags != nil {
		for _, fl := range verbFlags() {
			name := "--" + strings.TrimPrefix(fl, "-")
			if !strings.Contains(doc, name) {
				tb.Errorf("flag %s is registered on a verb but undocumented in %s", name, tablePath)
			}
		}
	}
}

type retiredGlyph struct {
	code rune
	name string
}

// Defined via integer rune codepoints so cliguard.go itself holds zero retired
// or sealed glyphs inside string literals.
var retiredGlyphs = []retiredGlyph{
	{0x26a0, "warning sign"},
	{0x2714, "heavy check mark"},
	{0x2190, "leftwards arrow"},
	{0x2039, "single left-pointing angle quotation mark"},
	{0x203a, "single right-pointing angle quotation mark"},
	{0x22ef, "midline horizontal ellipsis"},
	{0x2588, "full block"},
	{0x2591, "light shade"},
	{0x2194, "left right arrow"},
	{0x2264, "less-than or equal to"},
	{0x2013, "en dash"},
	{0x2014, "em dash"},
}

var sealedMarkRunes = []rune{
	0x2713, // check mark
	0x2717, // ballot x
	0x25cf, // black circle (light on)
	0x25cb, // white circle (light off)
	0x276f, // heavy right-pointing angle quotation mark ornament (cursor)
	0x2501, // box drawings heavy horizontal (bar done)
	0x2500, // box drawings light horizontal (bar left / rule)
	0x2502, // box drawings light vertical (accent / tree stem)
	0x251c, // box drawings light vertical and right (tree branch)
	0x2514, // box drawings light up and right (tree last)
}

var markSelectorMatch = regexp.MustCompile(`^(Mark[A-Z]\w*|Light(On|Off)|Cursor|Bar(Done|Left))$`).MatchString

// NoRetiredGlyphs scans every non-test Go string literal under dirs and fails
// on any retired status glyph, en-dash, or em-dash.
func NoRetiredGlyphs(tb testing.TB, dirs ...string) {
	tb.Helper()
	for _, pf := range loadGoFiles(tb, dirs...) {
		ast.Inspect(pf.syn, func(n ast.Node) bool {
			bl, ok := n.(*ast.BasicLit)
			if !ok || bl.Kind != token.STRING {
				return true
			}
			lit, err := strconv.Unquote(bl.Value)
			if err != nil {
				return true
			}
			for _, g := range retiredGlyphs {
				if strings.ContainsRune(lit, g.code) {
					pos := pf.fset.Position(bl.Pos())
					tb.Errorf("%s:%d: retired glyph %s (U+%04X) in string literal %q", pf.rel, pos.Line, g.name, g.code, lit)
				}
			}
			return true
		})
	}
}

// MarksRouteOpts configures MarksRoute.
type MarksRouteOpts struct {
	// Root normalizes file paths relative to the repository root before
	// checking AllowedMarkFiles.
	Root string
	// AllowedMarkFiles maps slash-normalized paths (e.g. "term/marks.go") that
	// are allowed to define the sealed UTF-8 mark and braille spinner literals.
	AllowedMarkFiles map[string]bool
	// CommandDirs lists directories whose non-test Go files must not reference
	// raw mark constants (e.g. term.MarkDone) directly instead of Mode's GlyphSet.
	CommandDirs []string
	// TermPkgNames lists package qualifier names checked for raw mark selectors
	// (defaults to "term" and "render").
	TermPkgNames []string
}

// MarksRoute enforces that sealed UTF-8 mark, connector, and braille spinner
// runes appear only in AllowedMarkFiles and that CommandDirs access marks
// solely via Mode-selected GlyphSets.
func MarksRoute(tb testing.TB, opts MarksRouteOpts, dirs ...string) {
	tb.Helper()
	pkgs := map[string]bool{"term": true, "render": true}
	if len(opts.TermPkgNames) > 0 {
		pkgs = map[string]bool{}
		for _, p := range opts.TermPkgNames {
			pkgs[p] = true
		}
	}
	for _, pf := range loadGoFilesWithRoot(tb, opts.Root, dirs...) {
		if opts.AllowedMarkFiles[pf.rel] {
			continue
		}
		ast.Inspect(pf.syn, func(n ast.Node) bool {
			bl, ok := n.(*ast.BasicLit)
			if !ok || bl.Kind != token.STRING {
				return true
			}
			lit, err := strconv.Unquote(bl.Value)
			if err != nil {
				return true
			}
			pos := pf.fset.Position(bl.Pos())
			for _, mr := range sealedMarkRunes {
				if strings.ContainsRune(lit, mr) {
					tb.Errorf("%s:%d: inline mark rune U+%04X; route through term.Glyphs.For(mode)", pf.rel, pos.Line, mr)
				}
			}
			for _, r := range lit {
				if r >= 0x2800 && r <= 0x28ff {
					tb.Errorf("%s:%d: inline braille spinner rune U+%04X; route through term.Glyphs.For(mode)", pf.rel, pos.Line, r)
					break
				}
			}
			return true
		})
	}
	if len(opts.CommandDirs) > 0 {
		for _, pf := range loadGoFilesWithRoot(tb, opts.Root, opts.CommandDirs...) {
			ast.Inspect(pf.syn, func(n ast.Node) bool {
				se, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if id, ok := se.X.(*ast.Ident); ok && pkgs[id.Name] && markSelectorMatch(se.Sel.Name) {
					pos := pf.fset.Position(se.Pos())
					tb.Errorf("%s:%d: direct constant %s.%s in command package; use term.Glyphs.For(mode)", pf.rel, pos.Line, id.Name, se.Sel.Name)
				}
				return true
			})
		}
	}
}

// HermeticEnvOpts configures HermeticEnv.
type HermeticEnvOpts struct {
	Root            string
	Dirs            []string
	AllowedEnv      map[string]string // env var name -> documented reason
	ReadExemptFiles map[string]bool   // slash-normalized paths exempt from literal-name requirement
}

// HermeticEnv scans non-test Go files in opts.Dirs for ambient environment
// reads (`os.Getenv`, `os.LookupEnv`, `os.Environ`, `os.UserHomeDir`,
// `os.UserConfigDir`) and verifies every read is accounted for in AllowedEnv.
func HermeticEnv(tb testing.TB, opts HermeticEnvOpts) {
	tb.Helper()
	for _, pf := range loadGoFilesWithRoot(tb, opts.Root, opts.Dirs...) {
		if opts.ReadExemptFiles[pf.rel] {
			continue
		}
		ast.Inspect(pf.syn, func(n ast.Node) bool {
			ce, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			se, ok := ce.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkgIdent, ok := se.X.(*ast.Ident)
			if !ok || pkgIdent.Name != "os" {
				return true
			}
			pos := pf.fset.Position(ce.Pos())
			switch se.Sel.Name {
			case "Environ":
				tb.Errorf("%s:%d: os.Environ() reads unenumerated ambient environment", pf.rel, pos.Line)
			case "UserHomeDir", "UserConfigDir":
				if _, ok := opts.AllowedEnv["HOME"]; !ok {
					tb.Errorf("%s:%d: os.%s() requires HOME in AllowedEnv", pf.rel, pos.Line, se.Sel.Name)
				}
			case "Getenv", "LookupEnv":
				if len(ce.Args) != 1 {
					return true
				}
				bl, ok := ce.Args[0].(*ast.BasicLit)
				if !ok || bl.Kind != token.STRING {
					tb.Errorf("%s:%d: os.%s with non-literal key; inject getenv func or exempt neutralizer file", pf.rel, pos.Line, se.Sel.Name)
					return true
				}
				envName, err := strconv.Unquote(bl.Value)
				if err != nil {
					return true
				}
				if _, ok := opts.AllowedEnv[envName]; !ok {
					tb.Errorf("%s:%d: undocumented ambient env read %q", pf.rel, pos.Line, envName)
				}
			}
			return true
		})
	}
}

// DefaultAmbientVars lists the standard terminal and locale variables
// neutralized by NeutralizeEnv.
var DefaultAmbientVars = []string{
	"NO_COLOR",
	"COLORTERM",
	"TERM",
	"COLUMNS",
	"CI",
	"CLI_ACCESSIBLE",
	"CLI_VOICE",
	"LC_ALL",
	"LC_CTYPE",
	"LANG",
}

// NeutralizeEnv unsets DefaultAmbientVars plus extra for deterministic test
// execution and returns a cleanup function restoring prior values.
func NeutralizeEnv(extra ...string) func() {
	type saved struct {
		val string
		set bool
	}
	keys := append(append([]string(nil), DefaultAmbientVars...), extra...)
	prev := make(map[string]saved, len(keys))
	for _, k := range keys {
		if _, dup := prev[k]; dup {
			continue
		}
		v, ok := os.LookupEnv(k)
		prev[k] = saved{val: v, set: ok}
		_ = os.Unsetenv(k)
	}
	return func() {
		for k, s := range prev {
			if s.set {
				_ = os.Setenv(k, s.val)
			} else {
				_ = os.Unsetenv(k)
			}
		}
	}
}

type parsedFile struct {
	rel  string
	fset *token.FileSet
	syn  *ast.File
}

func loadGoFiles(tb testing.TB, dirs ...string) []parsedFile {
	tb.Helper()
	return loadGoFilesWithRoot(tb, "", dirs...)
}

func loadGoFilesWithRoot(tb testing.TB, root string, dirs ...string) []parsedFile {
	tb.Helper()
	var out []parsedFile
	fset := token.NewFileSet()
	for _, d := range dirs {
		walkRoot := d
		if root != "" && !filepath.IsAbs(d) {
			walkRoot = filepath.Join(root, d)
		}
		err := filepath.WalkDir(walkRoot, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				name := entry.Name()
				if name != "." && name != ".." && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			syn, perr := parser.ParseFile(fset, path, nil, 0)
			if perr != nil {
				tb.Fatalf("parse %s: %v", path, perr)
			}
			rel := path
			if root != "" {
				if r, rerr := filepath.Rel(root, path); rerr == nil {
					rel = r
				}
			}
			out = append(out, parsedFile{rel: filepath.ToSlash(rel), fset: fset, syn: syn})
			return nil
		})
		if err != nil {
			tb.Fatalf("walk %s: %v", walkRoot, err)
		}
	}
	return out
}
