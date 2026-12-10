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
	fixture "github.com/iDigimon/go-validator/gen/testdata"
	"github.com/iDigimon/go-validator/schema"
)

func TestGeneratedMethod(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "form_validate.gen.go")
	if err := gen.WriteFile(output, reflect.TypeFor[*fixture.Form]()); err != nil {
		t.Fatal(err)
	}
	files := []string{output}
	for _, name := range []string{"model.go", "model_test.go"} {
		src, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, src, 0600); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"test", "-count=1"}, files...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compiled validator: %v\n%s", err, out)
	}
}

func TestNilableCollectionsAreGuardedBeforeTraversal(t *testing.T) {
	src, err := gen.Generate(reflect.TypeFor[fixture.Form]())
	if err != nil {
		t.Fatal(err)
	}
	// A nil range would also pass the runtime cases. Check that both levels
	// explicitly guard the collection before descending into its elements.
	code := strings.Join(strings.Fields(string(src)), " ")
	for _, want := range []string{
		"if v.Groups != nil { for i0, item0 := range v.Groups {",
		"if item0 != nil { for i1 := range item0 {",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("missing nil guard before collection traversal: %s", want)
		}
	}
}

func TestUserGeneratedFileIsCurrent(t *testing.T) {
	file, err := os.ReadFile("../schema/user_validate.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	got, err := gen.Generate(reflect.TypeFor[schema.User]())
	if err != nil || !bytes.Equal(got, file) {
		t.Fatal("regenerate the example with go generate ./schema")
	}
}

func TestGenerationErrors(t *testing.T) {
	type badRules struct {
		Count int `validate:"NotNil"`
	}
	type badNested struct{ Items []badRules }
	type badNegation struct {
		Count int `validate:"!NotNil"`
	}
	type syntax struct {
		V string `validate:"NotBlank ||"`
	}
	type overflow struct {
		V int8 `validate:"OneOf(128)"`
	}
	type unsigned struct {
		V uint `validate:"NotIn(-1)"`
	}
	type precision struct {
		V float32 `validate:"Range(min=0,max=16777217)"`
	}
	type length struct {
		V map[string]bool `validate:"Length(min=2,max=1)"`
	}
	type wrongKind struct {
		V *int `validate:"Length(1)"`
	}
	type unknown struct {
		V string `validate:"Custom"`
	}
	type unknownPreset struct {
		V string `validate:"Regexp(Custom)"`
	}
	type numericEmail struct {
		V int `validate:"Regexp(Email)"`
	}
	type numericURL struct {
		V *int `validate:"Regexp(URL)"`
	}
	type invalidIPv4 struct {
		V []byte `validate:"Regexp(IPv4)"`
	}
	type invalidIPv6 struct {
		V [16]byte `validate:"Regexp(IPv6)"`
	}
	type invalidNumeric struct {
		V int `validate:"Regexp(Numeric)"`
	}
	type invalidDecimal struct {
		V int `validate:"Regexp(Decimal)"`
	}
	type invalidBinary struct {
		V []byte `validate:"Regexp(Binary)"`
	}
	type invalidOctal struct {
		V uint `validate:"Regexp(Octal)"`
	}
	type invalidHexadecimal struct {
		V [16]byte `validate:"Regexp(Hexadecimal)"`
	}
	type invalidASCII struct {
		V byte `validate:"Regexp(ASCII)"`
	}
	type invalidAlpha struct {
		V rune `validate:"Regexp(Alpha)"`
	}
	type invalidBoolean struct {
		V bool `validate:"Regexp(Boolean)"`
	}
	type nonComparable struct {
		V struct{ Slice []int } `validate:"NotBlank"`
	}
	type recursive struct{ Child *recursive }
	type conflicting struct{ Valid bool }
	type recursivePointer *recursivePointer

	for _, tc := range []struct {
		host reflect.Type
		want []string
	}{
		{nil, []string{"named"}},
		{reflect.TypeFor[int](), []string{"named"}},
		{reflect.TypeFor[badNested](), []string{"badNested.Items[].Count", "NotNil"}},
		{reflect.TypeFor[badNegation](), []string{"badNegation.Count", "NotNil", "int"}},
		{reflect.TypeFor[syntax](), []string{"syntax.V", "byte"}},
		{reflect.TypeFor[overflow](), []string{"overflow.V", "int8", "128"}},
		{reflect.TypeFor[unsigned](), []string{"unsigned.V", "-1"}},
		{reflect.TypeFor[precision](), []string{"precision.V", "16777217"}},
		{reflect.TypeFor[length](), []string{"length.V", "Length"}},
		{reflect.TypeFor[wrongKind](), []string{"wrongKind.V", "Length"}},
		{reflect.TypeFor[unknown](), []string{"unknown.V", "Custom"}},
		{reflect.TypeFor[unknownPreset](), []string{"unknownPreset.V", "unknown regexp preset", "Custom"}},
		{reflect.TypeFor[numericEmail](), []string{"numericEmail.V", "Email", "string"}},
		{reflect.TypeFor[numericURL](), []string{"numericURL.V", "URL", "string"}},
		{reflect.TypeFor[invalidIPv4](), []string{"invalidIPv4.V", "IPv4", "string"}},
		{reflect.TypeFor[invalidIPv6](), []string{"invalidIPv6.V", "IPv6", "string"}},
		{reflect.TypeFor[invalidNumeric](), []string{"invalidNumeric.V", "Numeric", "string"}},
		{reflect.TypeFor[invalidDecimal](), []string{"invalidDecimal.V", "Decimal", "string"}},
		{reflect.TypeFor[invalidBinary](), []string{"invalidBinary.V", "Binary", "string"}},
		{reflect.TypeFor[invalidOctal](), []string{"invalidOctal.V", "Octal", "string"}},
		{reflect.TypeFor[invalidHexadecimal](), []string{"invalidHexadecimal.V", "Hexadecimal", "string"}},
		{reflect.TypeFor[invalidASCII](), []string{"invalidASCII.V", "ASCII", "string"}},
		{reflect.TypeFor[invalidAlpha](), []string{"invalidAlpha.V", "Alpha", "string"}},
		{reflect.TypeFor[invalidBoolean](), []string{"invalidBoolean.V", "Boolean", "string"}},
		{reflect.TypeFor[nonComparable](), []string{"nonComparable.V", "NotBlank"}},
		{reflect.TypeFor[conflicting](), []string{"Valid", "field"}},
		{reflect.TypeFor[recursivePointer](), []string{"recursive pointer"}},
		{reflect.TypeFor[recursive](), []string{"recursive.Child", "recursive type"}},
	} {
		src, err := gen.Generate(tc.host)
		if err == nil || src != nil {
			t.Fatalf("%v: expected only a generation error, got %s, %v", tc.host, src, err)
		}
		for _, part := range tc.want {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("%v: expected %q in %v", tc.host, part, err)
			}
		}
	}
	out := filepath.Join(t.TempDir(), "validate.gen.go")
	if err := os.WriteFile(out, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := gen.WriteFile(out, reflect.TypeFor[badNested]()); err == nil {
		t.Fatal("incompatible rules were accepted")
	}
	if src, err := os.ReadFile(out); err != nil || string(src) != "previous" {
		t.Fatalf("previous output lost: %s, %v", src, err)
	}
}
