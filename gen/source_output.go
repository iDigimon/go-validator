package gen

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const sourceMarker = "// validator:source "

func sourceComment(fn *ast.FuncDecl) *ast.Comment {
	if fn.Doc != nil {
		for _, c := range fn.Doc.List {
			if strings.HasPrefix(c.Text, sourceMarker) {
				return c
			}
		}
	}
	return nil
}

// Prepare the output in memory so a failed rule or failed type check leaves the
// previous file intact. Only methods owned by this input can become obsolete.
func prepareOutput(input, output, pkg string, original []byte, models map[string]bool, scope *types.Scope, modelBuild constraint.Expr) ([]byte, bool, error) {
	var build constraint.Expr = &constraint.NotExpr{X: &constraint.TagExpr{Tag: "validator_generate"}}
	if modelBuild != nil {
		build = &constraint.AndExpr{X: build, Y: modelBuild}
	}
	header := generatedNotice + "\n//go:build " + build.String() + "\n"
	if original == nil {
		return []byte(header + "\npackage " + pkg + "\n"), false, nil
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, output, original, parser.ParseComments)
	if err != nil {
		return nil, false, err
	}
	if file.Name.Name != pkg {
		return nil, false, fmt.Errorf("%s declares package %s, expected %s", output, file.Name.Name, pkg)
	}
	s := &sourceFile{path: output, src: original, file: file, fset: fset}
	ownedFile := input != output && bytes.HasPrefix(original, []byte(generatedNotice+"\n//go:build "))
	marker := sourceMarker + strconv.Quote(filepath.Base(input))
	data := bytes.Clone(original)
	removed, shared := false, false
	for i := len(file.Decls) - 1; i >= 0; i-- {
		fn, ok := file.Decls[i].(*ast.FuncDecl)
		if !ok || fn.Name.Name != "Valid" {
			continue
		}
		name, _ := receiverType(fn)
		if name == "" {
			continue
		}
		start := fn.Pos()
		owned := false
		if fn.Doc != nil {
			if c := sourceComment(fn); c != nil {
				owned = c.Text == marker
				if !owned && models[name] {
					// A model can move between inputs that share an output.
					data = slices.Replace(data, s.offset(c.Pos()), s.offset(c.End()), []byte(marker)...)
				} else if !owned {
					shared = true
				}
			}
			start = fn.Doc.Pos()
		} else if ownedFile && scope.Lookup(name) == nil {
			owned = s.legacyValid(fn, name)
		}
		if owned && !models[name] {
			a, b := s.offset(start), s.offset(fn.End())
			for b < len(data) && data[b] == '\n' {
				b++
			}
			data = append(data[:a], data[b:]...)
			removed = true
		}
	}
	if ownedFile {
		// Only replace the canonical generator header. Keep the package docs,
		// declarations and any handwritten comments after it.
		_, rest, _ := bytes.Cut(data[len(generatedNotice)+1:], []byte("\n"))
		if shared && !bytes.HasPrefix(data, []byte(header)) {
			return nil, false, fmt.Errorf("%s contains methods with different build constraints; use a separate output", output)
		}
		data = append([]byte(header), rest...)
	} else if input != output && modelBuild != nil {
		outBuild, err := sourceBuildExpr(output, file)
		if err != nil {
			return nil, false, err
		}
		if outBuild == nil || (outBuild.String() != modelBuild.String() && outBuild.String() != build.String()) {
			return nil, false, fmt.Errorf("%s must share the model's build constraints; use a separate output", output)
		}
	}
	if removed {
		data, err = cleanImports(output, data)
	}
	return data, removed, err
}

// Only recognize the old generator's canonical nil guard, field checks and
// success return. An ambiguous orphan is left for the type checker to report.
func (s *sourceFile) legacyValid(fn *ast.FuncDecl, name string) bool {
	signature := fmt.Sprintf("func (v *%s) Valid() error {\n\tif v == nil {\n\t\treturn fmt.Errorf(%q)\n\t}", name, name+": nil receiver")
	code := s.src[s.offset(fn.Pos()):s.offset(fn.End())]
	if !bytes.HasPrefix(code, []byte(signature)) || !bytes.HasSuffix(code, []byte("\n\treturn nil\n}")) {
		return false
	}
	for _, check := range fn.Body.List[1 : len(fn.Body.List)-1] {
		valid := true
		ast.Inspect(check, func(n ast.Node) bool {
			if !valid {
				return false
			}
			switch stmt := n.(type) {
			case *ast.BlockStmt, *ast.IfStmt, *ast.RangeStmt:
			case *ast.ReturnStmt:
				valid = bytes.HasPrefix(s.src[s.offset(stmt.Pos()):], []byte("return fmt.Errorf(\""+name+"."))
			case ast.Stmt:
				valid = false
			}
			return valid
		})
		if !valid {
			return false
		}
	}
	return true
}
