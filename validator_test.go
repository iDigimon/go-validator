package validator

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRegenerateParser(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"go.mod", "go.sum", "lexer.go", "lexer.y"} {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), src, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "generate", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go generate: %v\n%s", err, out)
	}
	got, err := os.ReadFile(filepath.Join(dir, "out.go"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("out.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("regenerate out.go with go generate .")
	}
}

func TestParseLogic(t *testing.T) {
	for _, tt := range []struct{ input, tree string }{
		{"A and B", "and(A,B)"},
		{"notBlank && Length(min=1)", "and(NotBlank(),Length(min=1))"},
		{"NotNil || Length(min=1)", "or(NotNil(),Length(min=1))"},
		{"!NotNil", "not(NotNil())"},
		{"!!NotNil()", "not(not(NotNil()))"},
		{"!A or B && ! C", "and(or(not(A),B),not(C))"},
		{"!(A and !B) || C", "or(not(and(A,not(B))),C)"},
		{"!(A || B)", "not(or(A,B))"},
		{`!StartsWith('!')`, `not(StartsWith("!"))`},
		{"甲||乙&&丙", "and(or(甲,乙),丙)"},
		{"(A || B) and C", "and(or(A,B),C)"},
		{"A && B or C", "or(and(A,B),C)"},
		{`StartsWith('||') && EndsWith('&&')`, `and(StartsWith("||"),EndsWith("&&"))`},
		{"A or B", "or(A,B)"},
		{"A and B or C", "or(and(A,B),C)"},
		{"A or B and C", "and(or(A,B),C)"},
		{"A || (B and C)", "or(A,and(B,C))"},
		{"A or B && C || D and E", "and(or(and(or(A,B),C),D),E)"},
		{"(A or B) and C", "and(or(A,B),C)"},
		{"A and (B or (C and D))", "and(A,or(B,and(C,D)))"},
		{"A and B and C and D", "and(A,B,C,D)"},
		{"A or B or C or D", "or(A,B,C,D)"},
		{"甲 AND (乙 and 丙)", "and(甲,乙,丙)"},
		{"((名字))", "名字"},
		{`sTaRtsWiTh('京') and ENDSWITH(".pdf")`, `and(StartsWith("京"),EndsWith(".pdf"))`},
		{"StartsWith or EndsWith", "or(StartsWith,EndsWith)"},
		{"reGexp(Email) || Regexp(url)", "or(Regexp(Email),Regexp(url))"},
		{"notNil Or Length(1) aNd A", "and(or(NotNil(),Length(1)),A)"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			root, err := Parse(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if got := treeShape(root); got != tt.tree {
				t.Fatalf("got %s, want %s", got, tt.tree)
			}
			again, err := Parse(root.String())
			if err != nil || treeShape(again) != tt.tree {
				t.Fatalf("round trip of %q: got %v, %v", root.String(), again, err)
			}
		})
	}
}

// Include every group so ordering, flattening and precedence are tested independently of String.
func treeShape(node Node) string {
	var op string
	var children []StmtNode
	switch group := node.(type) {
	case *NotStmt:
		return "not(" + treeShape(group.Child) + ")"
	case *AndStmt:
		op, children = "and", group.Children
	case *OrStmt:
		op, children = "or", group.Children
	default:
		return node.String()
	}
	parts := make([]string, len(children))
	for i, child := range children {
		parts[i] = treeShape(child)
	}
	return op + "(" + strings.Join(parts, ",") + ")"
}

func TestParseFunctions(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  Node
	}{
		{`StartsWith('京"字')`, &StartsWithFnNode{Prefix: `京"字`}},
		{`EndsWith('')`, &EndsWithFnNode{Suffix: ""}},
		{"EndsWith(大学)", &EndsWithFnNode{Suffix: "大学"}},
		{"Regexp(Email)", &RegexpFnNode{Name: "Email"}},
		{"OneOf(Regexp,Email,URL)", &OneOfFnNode[string]{Candidates: []string{"Regexp", "Email", "URL"}}},
		{"OneOf(StartsWith,EndsWith)", &OneOfFnNode[string]{Candidates: []string{"StartsWith", "EndsWith"}}},
		{"NotBlank", &NotBlankFnNode{}},
		{"NotBlank()", &NotBlankFnNode{}},
		{"OneOf(NoTbLaNk)", &OneOfFnNode[string]{Candidates: []string{"NoTbLaNk"}}},
		{"NotNil", &NotNilFnNode{}},
		{"NotNil()", &NotNilFnNode{}},
		{"Length(0)", &LengthFnNode{Length: 0}},
		{"Length(min=0)", &MinLengthFnNode{Min: 0}},
		{"Length(min=1,max=10)", &LengthRangeFnNode{Min: 1, Max: 10}},
		{"Range(min=1,max=64)", &RangeFnNode{Min: 1, Max: 64}},
		{"Range(max=0,min=-9223372036854775808)", &RangeFnNode{Min: -1 << 63, Max: 0}},
		{"Range(min='aa',max='bb')", &StringRangeFnNode{Min: "aa", Max: "bb"}},
		{`Range(max="甲",min='')`, &StringRangeFnNode{Min: "", Max: "甲"}},
		{"OneOf(0,1,2)", &OneOfFnNode[int64]{Candidates: []int64{0, 1, 2}}},
		{`OneOf("and", 'it\'s', 普通, "a,b", "c\\d")`, &OneOfFnNode[string]{Candidates: []string{"and", "it's", "普通", "a,b", `c\d`}}},
		{"NotIn(2,-1)", &NotInFnNode[int64]{Candidates: []int64{2, -1}}},
		{"NotIn(甲,乙)", &NotInFnNode[string]{Candidates: []string{"甲", "乙"}}},
	} {
		t.Run(tt.input, func(t *testing.T) {
			root, err := Parse(tt.input)
			if err != nil || !reflect.DeepEqual(root, &ExprStmt{tt.want}) {
				t.Fatalf("Parse(%q) = %#v, %v; want %#v", tt.input, root, err, tt.want)
			}
			again, err := Parse(root.String())
			if err != nil || !reflect.DeepEqual(again, root) {
				t.Fatalf("round trip of %q: got %#v, %v", root.String(), again, err)
			}
		})
	}
}

func TestParseRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{
		"", " ", "A and", "(A or B", "A)", "A B", "A@B", "A\x00", "A 0",
		"Unknown()", "NotBlank(1)", "OneOf(1,)", "NotIn(1,'two')", "OneOf('unfinished)",
		`OneOf("bad\q")`, "Length(9223372036854775808)", "Length(-)",
		"A | B", "A & B", "A ||| B", "A & & B", "A ||", "&& B",
		"!", "!()", "A!", "A && !", "! or B",
		"Length(min=)", "Length(min=1,)", "Length(min=1,min=2)",
		"StartsWith()", "StartsWith(1)", "StartsWith('a','b')",
		"EndsWith()", "EndsWith(1)", "EndsWith('a','b')",
		"Regexp()", "Regexp(1)", "Regexp(Email,URL)",
		"Range(min=1,min=2)", "Range(min=1,max='two')",
	} {
		t.Run(input, func(t *testing.T) {
			if node, err := Parse(input); err == nil || node != nil {
				t.Fatalf("Parse(%q) = %v, %v; want only an error", input, node, err)
			}
		})
	}
	if _, err := Parse("甲 @"); err == nil || !strings.Contains(err.Error(), "byte 5") {
		t.Fatalf("expected the byte offset of @, got %v", err)
	}
}
