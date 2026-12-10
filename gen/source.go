package gen

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

// WriteSourceFile generates Valid methods for the defined struct types in one
// Go source file. Existing output is merged only when overwrite is enabled.
func WriteSourceFile(in, out, pkgName string, overwrite bool) error {
	input, err := filepath.Abs(in)
	if err != nil {
		return err
	}
	output, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if filepath.Dir(input) != filepath.Dir(output) {
		return fmt.Errorf("output must be in the input package directory")
	}
	if input == output || filepath.Ext(output) != ".go" || strings.HasSuffix(output, "_test.go") {
		return fmt.Errorf("output must be a separate non-test Go file")
	}

	writeMu.Lock()
	defer writeMu.Unlock()
	var mode os.FileMode = 0600
	info, err := os.Lstat(output)
	switch {
	case err == nil:
		if !overwrite {
			return fmt.Errorf("%s already exists (use --overwrite to update it)", out)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", out)
		}
		mode = info.Mode().Perm()
	case !errors.Is(err, os.ErrNotExist):
		return err
	}

	cfg := &packages.Config{Dir: filepath.Dir(input), Mode: packages.LoadSyntax}
	pkgs, err := packages.Load(cfg, "file="+input)
	if err != nil {
		return err
	}
	if len(pkgs) != 1 {
		return fmt.Errorf("expected one package in %s", cfg.Dir)
	}
	pkg := pkgs[0]
	for _, diagnostic := range pkg.Errors {
		if diagnostic.Kind == packages.ParseError || pkg.TypesInfo == nil || len(pkg.Syntax) == 0 {
			return diagnostic
		}
	}
	if pkgName != "" && pkg.Name != pkgName {
		return fmt.Errorf("--package %s does not match input package %s", pkgName, pkg.Name)
	}

	var source *ast.File
	for _, file := range pkg.Syntax {
		if pkg.Fset.PositionFor(file.Package, false).Filename == input {
			source = file
			break
		}
	}
	if source == nil {
		return fmt.Errorf("%s is not a buildable source file in package %s", in, pkg.Name)
	}

	models := make(map[string]bool)
	var hosts []*types.TypeName
	for _, ts := range packageTypeSpecs(source) {
		if ts.Assign.IsValid() || ts.Name.Name == "_" {
			continue
		}
		obj, ok := pkg.TypesInfo.Defs[ts.Name].(*types.TypeName)
		if !ok {
			return fmt.Errorf("cannot resolve type %s in %s", ts.Name.Name, input)
		}
		t := obj.Type()
		if _, ok := t.Underlying().(*types.Struct); !ok {
			continue
		}
		if ts.TypeParams != nil {
			return fmt.Errorf("%s: generic structs are unsupported", ts.Name.Name)
		}
		models[ts.Name.Name] = true
		hosts = append(hosts, obj)
	}
	build, err := sourceBuildExpr(input, source)
	if err != nil {
		return err
	}
	var original []byte
	if info != nil {
		original, err = os.ReadFile(output)
		if err != nil {
			return err
		}
	}
	pending, removed, err := prepareOutput(input, output, pkg.Name, original, models, pkg.Types.Scope(), build)
	if err != nil {
		return err
	}
	// Once the final model has been removed, repeating generation is a no-op.
	emptyOutputIsCurrent := bytes.HasPrefix(original, []byte(generatedNotice+"\n")) && bytes.Equal(original, pending)
	if len(hosts) == 0 && !removed && !emptyOutputIsCurrent {
		return fmt.Errorf("no defined struct types in %s", in)
	}
	activeFiles := make(map[string]bool, len(pkg.GoFiles))
	for _, path := range pkg.GoFiles {
		activeFiles[path] = true
	}
	doc := sourceMarker + strconv.Quote(filepath.Base(input)) + "\n"
	for _, host := range hosts {
		name := host.Name()
		src, err := generate(sourceType{host.Type(), pkg.TypesSizes}, name, pkg.Name, pkg.PkgPath)
		if err != nil {
			return err
		}
		target, err := locateMethod(output, pkg.Name, name, pending, activeFiles)
		if err != nil {
			return err
		}
		if target.path != output {
			return fmt.Errorf("%s.Valid already exists in %s", name, target.path)
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "", src, 0)
		if err != nil {
			return err
		}
		pending, err = target.merge(fset, file, file.Decls[len(file.Decls)-1].(*ast.FuncDecl), doc)
		if err != nil {
			return err
		}
	}

	// During the first load, callers and interface assertions may refer to a
	// method that doesn't exist yet, or the old file may refer to a removed
	// receiver. Check the actual candidate file before accepting these errors.
	if len(pkg.Errors) != 0 {
		cfg.Overlay = map[string][]byte{output: pending}
		checked, err := packages.Load(cfg, "file="+input)
		if err != nil {
			return err
		}
		if len(checked) != 1 {
			return fmt.Errorf("expected one package in %s", cfg.Dir)
		}
		if len(checked[0].Errors) != 0 {
			return checked[0].Errors[0]
		}
	}
	if bytes.Equal(original, pending) {
		return nil
	}
	return writeSource(output, pending, mode, info != nil)
}

func packageTypeSpecs(file *ast.File) []*ast.TypeSpec {
	var specs []*ast.TypeSpec
	for _, d := range file.Decls {
		decl, ok := d.(*ast.GenDecl)
		if ok && decl.Tok == token.TYPE {
			for _, item := range decl.Specs {
				specs = append(specs, item.(*ast.TypeSpec))
			}
		}
	}
	return specs
}
