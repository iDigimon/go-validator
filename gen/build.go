package gen

import (
	"go/ast"
	"go/build/constraint"
	"path/filepath"
	"slices"
	"strings"
)

// The filename matcher in go/build also recognizes retired and reserved targets.
var (
	filenameOS   = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos")
	filenameArch = strings.Fields("386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm")
)

func filenameTags(path string) []string {
	stem, _, _ := strings.Cut(filepath.Base(path), ".")
	parts := strings.Split(stem, "_")
	last := len(parts) - 1
	if last > 0 && slices.Contains(filenameArch, parts[last]) {
		if last > 1 && slices.Contains(filenameOS, parts[last-1]) {
			return parts[last-1:]
		}
		return parts[last:]
	}
	if last > 0 && slices.Contains(filenameOS, parts[last]) {
		return parts[last:]
	}
	return nil
}

func sourceBuildExpr(path string, file *ast.File) (constraint.Expr, error) {
	var expr constraint.Expr
	add := func(x constraint.Expr) {
		if expr == nil {
			expr = x
		} else {
			expr = &constraint.AndExpr{X: expr, Y: x}
		}
	}
headers:
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, c := range group.List {
			if constraint.IsGoBuild(c.Text) {
				// A modern directive takes precedence over legacy +build lines.
				x, err := constraint.Parse(c.Text)
				if err != nil {
					return nil, err
				}
				expr = x
				break headers
			}
			if group != file.Doc && constraint.IsPlusBuild(c.Text) {
				x, err := constraint.Parse(c.Text)
				if err != nil {
					return nil, err
				}
				add(x)
			}
		}
	}
	for _, tag := range filenameTags(path) {
		add(&constraint.TagExpr{Tag: tag})
	}
	for _, spec := range file.Imports {
		if spec.Path.Value == `"C"` {
			add(&constraint.TagExpr{Tag: "cgo"})
		}
	}
	return expr, nil
}
