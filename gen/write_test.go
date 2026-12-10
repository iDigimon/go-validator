package gen_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/iDigimon/go-validator/gen"
)

type Record struct {
	Name string `validate:"StartsWith('ok')"`
}

func TestWriteFileReplacesOnlyHostValid(t *testing.T) {
	const otherMethods = `// Hook is called after validation.
func (r *Record) Hook() { r.Name += "!" }

func (r Record) Validate() string { return v.Sprint("kept") }
func (Other) Valid() error        { return keep.CheckNotBlank(1) }
func Valid() string               { return "package function" }`
	const original = `//go:build !some_other_build

package gen_test

import (
	. "errors"
	v "fmt"
	keep "github.com/iDigimon/go-validator"
)

type Record struct{ Name string }
type Other struct{}
type Alias = Record

` + otherMethods + `

// Valid is part of the value method set.
func (r Alias) Valid() error { return New("old body") }

var _ interface{ Valid() error } = Record{}
`
	dir := t.TempDir()
	owner := filepath.Join(dir, "schema_methods.go")
	if err := os.WriteFile(owner, []byte(original), 0640); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "record.gen.go")
	if err := gen.WriteFile(dst, reflect.TypeFor[*Record]()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("unexpected second file: %v", err)
	}
	src, err := os.ReadFile(owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{otherMethods, "// Valid is part of the value method set.", "//go:build !some_other_build", "var _ interface{ Valid() error } = Record{}"} {
		if !bytes.Contains(src, []byte(want)) {
			t.Fatalf("lost original source %q:\n%s", want, src)
		}
	}
	if bytes.Contains(src, []byte("old body")) || bytes.Contains(src, []byte(`"errors"`)) {
		t.Fatalf("obsolete body or unused import retained:\n%s", src)
	}
	if !bytes.Contains(src, []byte(`keep.StartsWith("ok")`)) || bytes.Count(src, []byte(`"github.com/iDigimon/go-validator"`)) != 1 {
		t.Fatalf("generated rule did not reuse the runtime import alias:\n%s", src)
	}
	if err := gen.WriteFile(owner, reflect.TypeFor[Record]()); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(owner)
	if err != nil || !bytes.Equal(src, again) {
		t.Fatalf("second generation changed the result: %v\n%s", err, again)
	}

	test := filepath.Join(dir, "schema_test.go")
	if err := os.WriteFile(test, []byte(`package gen_test
import "testing"
func TestMethods(t *testing.T) {
	r := Record{"ok"}
	if r.Valid() != nil || (Record{"wrong"}).Valid() == nil { t.Fatal("wrong generated rule") }
	r.Hook()
	if r.Name != "ok!" || r.Validate() != "kept" || (Other{}).Valid() != nil || Valid() != "package function" {
		t.Fatal("changed handwritten method")
	}
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "go", "test", owner, test).CombinedOutput(); err != nil {
		t.Fatalf("merged methods: %v\n%s", err, out)
	}
}

func TestWriteFileAppendsToExistingSchema(t *testing.T) {
	const original = `package gen_test

import fmt "strings"

type Record struct{ Name string }
func (r Record) Label() string { return fmt.TrimSpace(r.Name) }
`
	path := filepath.Join(t.TempDir(), "schema.go")
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := gen.WriteFile(path, reflect.TypeFor[Record]()); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), original[strings.Index(original, "type Record"):]) || bytes.Count(src, []byte(" Valid() error")) != 1 {
		t.Fatalf("unexpected schema after generation:\n%s", src)
	}
	if out, err := exec.CommandContext(t.Context(), "go", "test", path).CombinedOutput(); err != nil {
		t.Fatalf("merged imports: %v\n%s", err, out)
	}
}
