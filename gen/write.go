package gen

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/tools/go/ast/astutil"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/imports"
)

// A generator may update several receivers in the same source file.
var writeMu sync.Mutex

// WriteFile updates the host's Valid method wherever it is declared in the
// destination package directory. If it is missing, it is added at path.
func WriteFile(path string, host reflect.Type) error {
	src, err := Generate(host)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	generated, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return err
	}
	method := generated.Decls[len(generated.Decls)-1].(*ast.FuncDecl)
	hostName, _ := receiverType(method)
	writeMu.Lock()
	defer writeMu.Unlock()

	target, err := locateMethod(filepath.Clean(path), generated.Name.Name, hostName, nil, nil)
	if err != nil {
		return err
	}
	var mode os.FileMode = 0600
	if target != nil {
		path = target.path
		src, err = target.merge(fset, generated, method, "")
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if bytes.Equal(src, target.src) {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		mode = info.Mode().Perm()
	}
	return writeSource(path, src, mode, target != nil)
}

// Publish a complete file. Link provides create-only semantics even if another
// generator creates the destination after the directory scan.
func writeSource(path string, src []byte, mode os.FileMode, replace bool) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".validate-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = tmp.Chmod(mode)
	if err == nil {
		_, err = tmp.Write(src)
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if !replace {
		return os.Link(tmp.Name(), path)
	}
	return os.Rename(tmp.Name(), path)
}

type sourceFile struct {
	path          string
	src           []byte
	fset          *token.FileSet
	file          *ast.File
	method        *ast.FuncDecl
	valueReceiver bool
}

func receiverType(fn *ast.FuncDecl) (name string, pointer bool) {
	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return "", false
	}
	return localType(fn.Recv.List[0].Type)
}

func localType(expr ast.Expr) (name string, pointer bool) {
	t := ast.Unparen(expr)
	if star, ok := t.(*ast.StarExpr); ok {
		pointer, t = true, ast.Unparen(star.X)
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name, pointer
	}
	return "", pointer
}

func locateMethod(path, pkg, host string, pending []byte, activeFiles map[string]bool) (*sourceFile, error) {
	dir := filepath.Dir(path)
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var destination, owner *sourceFile
	var ambiguous string
	type candidate struct {
		file *sourceFile
		fn   *ast.FuncDecl
	}
	var methods []candidate
	aliases := make(map[string]ast.Expr)
	// Include the in-memory destination while assembling a multi-method file.
	names := make([]string, 0, len(files)+1)
	for _, entry := range files {
		name := entry.Name()
		filePath := filepath.Join(dir, name)
		if activeFiles != nil && filePath != path && !activeFiles[filePath] {
			continue
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || (strings.HasSuffix(name, "_test.go") && filePath != path) {
			continue
		}
		if pending == nil || filePath != path {
			names = append(names, filePath)
		}
	}
	if pending != nil {
		names = append(names, path)
	}
	for _, filePath := range names {
		src := pending
		if filePath != path || src == nil {
			src, err = os.ReadFile(filePath)
			if err != nil {
				return nil, err
			}
		}
		fset := token.NewFileSet()
		header, err := parser.ParseFile(fset, filePath, src, parser.PackageClauseOnly)
		if err != nil {
			return nil, err
		}
		if header.Name.Name != pkg {
			if filePath == path {
				return nil, fmt.Errorf("%s declares package %s, expected %s", path, header.Name, pkg)
			}
			continue
		}
		file, err := parser.ParseFile(fset, filePath, src, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		current := &sourceFile{path: filePath, src: src, fset: fset, file: file}
		if filePath == path {
			destination = current
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if alias, ok := spec.(*ast.TypeSpec); ok && alias.Assign.IsValid() {
						aliases[alias.Name.Name] = alias.Type
					}
				}
			case *ast.FuncDecl:
				if d.Recv != nil && d.Name.Name == "Valid" {
					methods = append(methods, candidate{current, d})
				}
			}
		}
	}
	for _, candidate := range methods {
		name, pointer := receiverType(candidate.fn)
		for depth := 0; aliases[name] != nil && depth <= len(aliases); depth++ {
			next, indirect := localType(aliases[name])
			name, pointer = next, pointer || indirect
		}
		if name != host {
			continue
		}
		current := candidate.file
		if current.method != nil {
			return nil, fmt.Errorf("duplicate %s.Valid in %s", host, current.path)
		}
		current.method, current.valueReceiver = candidate.fn, !pointer
		if owner == nil {
			owner = current
		} else {
			ambiguous = current.path
		}
	}
	if destination != nil && destination.method != nil {
		return destination, nil
	}
	if ambiguous != "" {
		return nil, fmt.Errorf("%s.Valid occurs in both %s and %s; specify the intended file", host, owner.path, ambiguous)
	}
	if owner != nil {
		return owner, nil
	}
	if destination == nil {
		// Never treat an existing file omitted from the Go source scan as new.
		if _, err := os.Lstat(path); err == nil || !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("expected a Go source destination: %s", path)
		}
	}
	return destination, nil
}

type edit struct {
	start, end int
	text       string
}

func (s *sourceFile) offset(pos token.Pos) int { return s.fset.PositionFor(pos, false).Offset }

func (s *sourceFile) merge(fset *token.FileSet, generated *ast.File, method *ast.FuncDecl, methodDoc string) ([]byte, error) {
	used := map[string]bool{}
	ast.Inspect(s.file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			used[id.Name] = true
		}
		return true
	})
	aliases := map[string]string{}
	var extra strings.Builder
	var edits []edit
	for _, needed := range generated.Imports {
		path, _ := strconv.Unquote(needed.Path.Value)
		base := importPathBase(path)
		qualifier := base
		if needed.Name != nil {
			qualifier = needed.Name.Name
		}
		alias := qualifier
		var existing *ast.ImportSpec
		for _, spec := range s.file.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			if importPath == path {
				existing = spec
				break
			}
		}
		if existing != nil && existing.Name != nil {
			alias = existing.Name.Name
		}
		if existing == nil || alias == "_" {
			alias = qualifier
			for i := 2; used[alias]; i++ {
				alias = qualifier + strconv.Itoa(i)
			}
			if existing != nil {
				edits = append(edits, edit{s.offset(existing.Name.Pos()), s.offset(existing.Name.End()), alias})
			} else if alias == base {
				fmt.Fprintf(&extra, "\nimport %q", path)
			} else {
				fmt.Fprintf(&extra, "\nimport %s %q", alias, path)
			}
		}
		used[alias] = true
		aliases[qualifier] = alias
	}
	if s.valueReceiver {
		recv := method.Recv.List[0]
		recv.Type = recv.Type.(*ast.StarExpr).X
		method.Body.List = method.Body.List[1:] // only pointer receivers need the nil guard
	}
	qualifyMethod(method, aliases)
	var decl bytes.Buffer
	if err := format.Node(&decl, fset, method); err != nil {
		return nil, err
	}
	replacement := methodDoc + decl.String()
	if s.method == nil {
		sep := "\n\n"
		if bytes.HasSuffix(s.src, []byte("\n")) {
			sep = "\n"
		}
		edits = append(edits, edit{len(s.src), len(s.src), sep + replacement + "\n"})
	} else {
		start := s.offset(s.method.Pos())
		lineStart := bytes.LastIndexByte(s.src[:start], '\n') + 1
		if methodDoc != "" && len(bytes.TrimSpace(s.src[lineStart:start])) != 0 {
			replacement = "\n" + replacement
		}
		edits = append(edits, edit{start, s.offset(s.method.End()), replacement})
	}
	if extra.Len() != 0 {
		_, pos := importBounds(s.fset, s.file, s.src)
		edits = append(edits, edit{pos, pos, "\n" + extra.String()})
	}
	slices.SortStableFunc(edits, func(a, b edit) int { return b.start - a.start })
	src := bytes.Clone(s.src)
	for _, e := range edits {
		src = slices.Replace(src, e.start, e.end, []byte(e.text)...)
	}
	if bytes.Equal(src, s.src) {
		return src, nil
	}
	return cleanImports(s.path, src)
}

// Keep existing import aliases. Rename a generated local if an alias shadows it.
func qualifyMethod(method *ast.FuncDecl, aliases map[string]string) {
	unavailable := map[string]bool{}
	for _, name := range aliases {
		unavailable[name] = true
	}
	locals := map[*ast.Object]string{}
	astutil.Apply(method, func(c *astutil.Cursor) bool {
		switch n := c.Node().(type) {
		case *ast.Ident:
			if n.Obj != nil && n.Obj.Kind == ast.Var && unavailable[n.Name] {
				name := locals[n.Obj]
				if name == "" {
					name = n.Name + "_"
					for unavailable[name] {
						name += "_"
					}
					locals[n.Obj] = name
				}
				n.Name = name
			}
		case *ast.SelectorExpr:
			if id, ok := n.X.(*ast.Ident); ok && id.Obj == nil {
				if alias, found := aliases[id.Name]; found {
					if alias == "." {
						c.Replace(n.Sel)
					} else {
						id.Name = alias
					}
				}
			}
		}
		return true
	}, nil)
}

// Include trailing inline comments in the import header, leaving the first
// type or method and its documentation in the untouched suffix.
func importBounds(fset *token.FileSet, file *ast.File, src []byte) (int, int) {
	pos := func(p token.Pos) token.Position { return fset.PositionFor(p, false) }
	lineEnd := func(end token.Pos) int {
		for _, group := range file.Comments {
			if group.Pos() > end && pos(group.Pos()).Line == pos(end).Line &&
				len(bytes.TrimSpace(src[pos(end).Offset:pos(group.Pos()).Offset])) == 0 {
				end = group.End()
			}
		}
		return pos(end).Offset
	}
	start := lineEnd(file.Name.End())
	end := start
	for _, d := range file.Decls {
		decl, ok := d.(*ast.GenDecl)
		if !ok || decl.Tok != token.IMPORT {
			break
		}
		end = lineEnd(decl.End())
	}
	return start, end
}

// goimports intentionally retains dot imports. Ask the type checker which
// ones became unused when the old method was removed.
func cleanDotImports(path string, src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	dots := make(map[string]bool)
	for _, spec := range file.Imports {
		if spec.Name != nil && spec.Name.Name == "." {
			name, _ := strconv.Unquote(spec.Path.Value)
			dots[name] = true
		}
	}
	if len(dots) == 0 {
		return src, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedTypes | packages.NeedSyntax, Overlay: map[string][]byte{abs: src},
	}, "file="+abs)
	if err != nil {
		return nil, err
	}
	changed := false
	for _, pkg := range pkgs {
		for _, diag := range pkg.TypeErrors {
			if diag.Fset.PositionFor(diag.Pos, false).Filename != abs {
				continue
			}
			for name := range dots {
				if diag.Msg == strconv.Quote(name)+" imported and not used" {
					changed = astutil.DeleteNamedImport(fset, file, ".", name) || changed
				}
			}
		}
	}
	if !changed {
		return src, nil
	}
	var buf bytes.Buffer
	err = format.Node(&buf, fset, file)
	return buf.Bytes(), err
}

func cleanImports(path string, src []byte) ([]byte, error) {
	fixed, err := imports.Process(path, src, &imports.Options{Comments: true, TabIndent: true, TabWidth: 8})
	if err != nil {
		return nil, err
	}
	fixed, err = cleanDotImports(path, fixed)
	if err != nil {
		return nil, err
	}
	bounds := func(data []byte) (int, int, error) {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, data, parser.ImportsOnly|parser.ParseComments)
		if err != nil {
			return 0, 0, err
		}
		a, b := importBounds(fset, file, data)
		return a, b, nil
	}
	a, b, err := bounds(src)
	if err != nil {
		return nil, err
	}
	x, y, err := bounds(fixed)
	if err != nil {
		return nil, err
	}
	return slices.Replace(src, a, b, fixed[x:y]...), nil
}
