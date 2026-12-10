package gen_test

import (
	"bytes"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/iDigimon/go-validator/gen"
)

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(wantErr string, args ...string) {
		t.Helper()
		runCLI(t, filepath.Join(dir, "model.go"), wantErr, args...)
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	write("go.mod", "module example.com/model\n\ngo 1.26.0\nrequire github.com/iDigimon/go-validator v0.0.0\nreplace github.com/iDigimon/go-validator => "+filepath.ToSlash(root)+"\n")
	const model = `package model

type code int8
type child struct { Code code ` + "`validate:\"OneOf(-128,127)\"`" + ` }
type Form struct { Child *child }
type Alias = Form
`
	write("model.go", model)
	write("caller.go", "package model\nvar _ interface{ Valid() error } = (*Form)(nil)\nfunc Check(f *Form) error { return f.Valid() }\n")
	file := filepath.Join(dir, "model_validate.gen.go")
	read := func() []byte {
		t.Helper()
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return src
	}
	run("does not match", "--package", "other")
	run("")
	first := read()
	run("already exists", "--out", file)
	run("", "--package", "model", "--out", file, "--overwrite")
	if !bytes.Equal(first, read()) {
		t.Fatal("second generation changed the output")
	}

	write("model_test.go", `package model

import "testing"

func TestForm(t *testing.T) {
	if Check(&Form{&child{127}}) != nil || Check(&Form{&child{0}}) == nil {
		t.Fatal("unexpected validation result")
	}
}
`)
	cmd := exec.CommandContext(t.Context(), "go", "test", ".")
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated package: %v\n%s", err, output)
	}

	updated := strings.Replace(model, "127", "5", 1)
	write("model.go", updated)
	write(filepath.Base(file), string(first)+"\nconst Keep = true\n")
	run("", "--overwrite")
	latest := read()
	if !bytes.Contains(latest, []byte("const Keep = true")) || !bytes.Contains(latest, []byte("OneOf[int8](-128, 5)")) {
		t.Fatalf("expected updated rule and preserved declaration:\n%s", latest)
	}

	write("model.go", model+"type Broken struct { ID int `validate:\"NotNil\"` }\n")
	run("Broken.ID", "--overwrite")
	if !bytes.Equal(latest, read()) {
		t.Fatal("failed generation changed the output")
	}

	write("model.go", model)
	write("broken.go", "package model\nvar _ interface{ Missing() } = (*Form)(nil)\n")
	run("missing method Missing", "--overwrite")
	if !bytes.Equal(latest, read()) {
		t.Fatal("unrelated type error changed the output")
	}
}

func runCLI(t *testing.T, input, wantErr string, flags ...string) {
	t.Helper()
	args := append([]string{"run", "../main.go", "--in", input}, flags...)
	output, err := exec.CommandContext(t.Context(), "go", args...).CombinedOutput()
	if (err != nil) != (wantErr != "") || !strings.Contains(string(output), wantErr) {
		t.Fatalf("CLI %v: %v\n%s", args, err, output)
	}
}

func writeFixture(t *testing.T, path, source string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
}

func compileFixture(t *testing.T, dir string, flags ...string) {
	t.Helper()
	args := append([]string{"test"}, flags...)
	cmd := exec.CommandContext(t.Context(), "go", append(args, ".")...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %v\n%s", cmd.Args, err, out)
	}
}

func TestCLIInPlace(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "go.mod"), "module example.com/model\n\ngo 1.26.0\n")
	path := filepath.Join(dir, "model.go")
	const header = "//go:build !minimal\n\n// Package model holds the form.\npackage model\n"
	const declarations = "type Form struct { Name string `validate:\"Length(2)\"` }\n" +
		"func (f Form) Label() string { return f.Name }\n" +
		"type Extra struct{}\n"
	const doc = "// Valid checks the form."
	original := header + "\n" + declarations + "\n" + doc + "\nfunc (Form) Valid() error { return nil }\n"
	writeFixture(t, path, original)
	run := func(wantErr string, flags ...string) {
		t.Helper()
		runCLI(t, path, wantErr, append([]string{"--out", path}, flags...)...)
	}
	read := func() string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	run("already exists")
	if read() != original {
		t.Fatal("generation without --overwrite changed the input")
	}
	run("", "--overwrite")
	first := read()
	for _, want := range []string{header, declarations, doc, "func (v Form) Valid() error", "func (v *Extra) Valid() error"} {
		if !strings.Contains(first, want) {
			t.Fatalf("missing %q after in-place generation:\n%s", want, first)
		}
	}
	writeFixture(t, filepath.Join(dir, "model_test.go"), `package model
import "testing"
func TestForm(t *testing.T) {
	if (Form{"ok"}).Valid() != nil || (Form{}).Valid() == nil { t.Fatal("wrong generated rule") }
}
`)
	compileFixture(t, dir, "-tags=validator_generate")
	run("", "--overwrite")
	if read() != first {
		t.Fatal("repeat generation changed the input")
	}
	broken := first + "\ntype Broken struct { ID int `validate:\"NotNil\"` }\n"
	writeFixture(t, path, broken)
	run("Broken.ID", "--overwrite")
	if read() != broken {
		t.Fatal("failed generation changed the input")
	}

	caller := header + declarations + "\nfunc (Form) Valid() bool { return true }\nvar OK bool = Form{}.Valid()\n"
	writeFixture(t, path, caller)
	run("as bool", "--overwrite")
	if read() != caller {
		t.Fatal("generation that broke a caller changed the input")
	}

	writeFixture(t, path, strings.Replace(first, declarations, "", 1))
	run("", "--overwrite")
	cleaned := read()
	if !strings.HasPrefix(cleaned, header) || strings.Contains(cleaned, "Valid") || strings.Contains(cleaned, "import") {
		t.Fatalf("unexpected source after removing both models:\n%s", cleaned)
	}
	run("", "--overwrite")
	if read() != cleaned {
		t.Fatal("repeat generation after removing both models changed the input")
	}

	writeFixture(t, path, original)
	writeFixture(t, filepath.Join(dir, "other.go"), "package model\nfunc (Extra) Valid() error { return nil }\n")
	run("Extra.Valid already exists", "--overwrite")
	if read() != original {
		t.Fatal("a conflicting method in another file changed the input")
	}
}

func TestSourceRemovesObsoleteMethods(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "current"
		if legacy {
			name = "legacy"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFixture(t, filepath.Join(dir, "go.mod"), "module example.com/model\n\ngo 1.26.0\n")
			model := filepath.Join(dir, "model.go")
			output := filepath.Join(dir, "rules.go")
			generate := func() {
				t.Helper()
				if err := gen.WriteSourceFile(model, output, "", true); err != nil {
					t.Fatal(err)
				}
			}
			writeFixture(t, model, "package model\ntype Old struct{ Code string `validate:\"Length(2)\"` }\n")
			generate()
			src, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if legacy {
				src = bytes.ReplaceAll(src, []byte("// validator:source \"model.go\"\n"), nil)
			}
			const handwritten = "type Other struct{}\nfunc (Other) Valid() error { return nil }\nconst Keep = true\n"
			writeFixture(t, output, string(src)+"\n"+handwritten)
			writeFixture(t, model, "package model\ntype New struct{}\n")
			generate()
			compileFixture(t, dir)
			writeFixture(t, model, "package model\n")
			generate()
			generate()
			compileFixture(t, dir)
			src, err = os.ReadFile(output)
			if err != nil || !bytes.Contains(src, []byte(handwritten)) || bytes.Contains(src, []byte("nil receiver")) {
				t.Fatalf("unexpected output after removing the last model: %v\n%s", err, src)
			}
		})
	}
}

func TestSourceInheritsBuildConstraints(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "go.mod"), "module example.com/model\n\ngo 1.26.0\n")
	writeFixture(t, filepath.Join(dir, "base.go"), "package model\ntype Base int\n")
	input := filepath.Join(dir, "model_"+runtime.GOOS+"_"+runtime.GOARCH+".go")
	output := filepath.Join(dir, "rules.go")
	writeFixture(t, input, "package model\ntype Form struct{ ID Base }\n")
	if err := gen.WriteSourceFile(input, output, "", false); err != nil {
		t.Fatal(err)
	}
	// Add a custom constraint to an already-generated platform-specific file.
	writeFixture(t, input, "//go:build !lite || full\n\npackage model\ntype Form struct{ ID Base }\n")
	if err := gen.WriteSourceFile(input, output, "", true); err != nil {
		t.Fatal(err)
	}
	compileFixture(t, dir)
	compileFixture(t, dir, "-tags=lite")
	compileFixture(t, dir, "-tags=lite,full")
	for _, conf := range []struct {
		os, arch string
		tags     []string
	}{
		{runtime.GOOS, runtime.GOARCH, nil}, {runtime.GOOS, runtime.GOARCH, []string{"lite"}},
		{runtime.GOOS, runtime.GOARCH, []string{"lite", "full"}}, {"linux", "arm64", nil}, {"windows", "amd64", nil},
	} {
		ctx := build.Default
		ctx.GOOS, ctx.GOARCH, ctx.BuildTags = conf.os, conf.arch, conf.tags
		want, err := ctx.MatchFile(dir, filepath.Base(input))
		if err != nil {
			t.Fatal(err)
		}
		got, err := ctx.MatchFile(dir, filepath.Base(output))
		if err != nil || want != got {
			t.Errorf("constraints for %v: model=%t output=%t (%v)", conf, want, got, err)
		}
	}
	compileFixture(t, dir, "-tags=validator_generate")
}
