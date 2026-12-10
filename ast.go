package validator

import (
	"fmt"
	"strings"
)

type NodeType int

const (
	nodeBegin NodeType = iota

	ndNameNode
	ndFuncNode
	ndAndStmtNode
	ndOrStmtNode
	ndNotStmtNode
)

type NumberSlice []int64
type StringSlice []string

type FuncRule func() error
type AndRules []FuncRule
type OrRules []FuncRule
type IPos interface {
	Pos() int
}

type Node interface {
	Type() NodeType
	String() string
}
type NameNode struct {
	s   string
	pos int
}

func (nn NameNode) Type() NodeType {
	return ndNameNode
}
func (nn NameNode) String() string {
	return nn.s
}

type NumberNode struct {
	i int64
}

func (nn NumberNode) Type() NodeType {
	return ndNameNode
}
func (nn NumberNode) String() string {
	return fmt.Sprintf("%d", nn.i)
}

type StringNode struct {
	s string
}

func (ns StringNode) Type() NodeType {
	return ndNameNode
}
func (ns StringNode) String() string {
	return ns.s
}

type ExprNode interface {
	Node
}
type StmtNode interface {
	Node
	Receive(nod Node, lexer yyLexer)
}

// ExprStmt is a single predicate, either a name or a function call.
type ExprStmt struct {
	ExprNode
}

func (*ExprStmt) Receive(_ Node, lexer yyLexer) {
	if lexer != nil {
		lexer.Error("a predicate cannot have children")
	}
}

func asStmt(n Node) StmtNode {
	if stmt, ok := n.(StmtNode); ok {
		return stmt
	}
	return &ExprStmt{n}
}

type FnNode struct {
	FuncName string
}

func (FnNode) Type() NodeType {
	return ndFuncNode
}

type RangeFnNode struct {
	Min, Max int64
}

func (n RangeFnNode) Type() NodeType {
	return ndFuncNode
}

func (n RangeFnNode) String() string {
	return fmt.Sprintf("Range(min=%d,max=%d)", n.Min, n.Max)
}

type StringRangeFnNode struct {
	Min, Max string
}

func (StringRangeFnNode) Type() NodeType { return ndFuncNode }

func (n StringRangeFnNode) String() string {
	return fmt.Sprintf("Range(min=%q,max=%q)", n.Min, n.Max)
}

// MinLengthFnNode represents a length lower bound with no upper bound.
type MinLengthFnNode struct {
	Min int64
}

func (MinLengthFnNode) Type() NodeType { return ndFuncNode }

func (n MinLengthFnNode) String() string {
	return fmt.Sprintf("Length(min=%d)", n.Min)
}

type LengthRangeFnNode RangeFnNode

func (LengthRangeFnNode) Type() NodeType { return ndFuncNode }

func (n LengthRangeFnNode) String() string {
	return fmt.Sprintf("Length(min=%d,max=%d)", n.Min, n.Max)
}

type LengthFnNode struct {
	Length int64
}

func (n LengthFnNode) Type() NodeType {
	return ndFuncNode
}
func (n LengthFnNode) String() string {
	return fmt.Sprintf("Length(%d)", n.Length)
}

type StartsWithFnNode struct {
	Prefix string
}

func (StartsWithFnNode) Type() NodeType { return ndFuncNode }

func (n StartsWithFnNode) String() string {
	return fmt.Sprintf("StartsWith(%q)", n.Prefix)
}

type EndsWithFnNode struct {
	Suffix string
}

func (EndsWithFnNode) Type() NodeType { return ndFuncNode }

func (n EndsWithFnNode) String() string {
	return fmt.Sprintf("EndsWith(%q)", n.Suffix)
}

// RegexpFnNode selects a built-in regular expression by name.
type RegexpFnNode struct {
	Name string
}

func (RegexpFnNode) Type() NodeType { return ndFuncNode }

func (n RegexpFnNode) String() string { return "Regexp(" + n.Name + ")" }

type OneOfFnNode[T comparable] struct {
	Candidates []T
}

func (n OneOfFnNode[T]) Type() NodeType {
	return ndFuncNode
}
func (n OneOfFnNode[T]) String() string {
	return formatCandidates("OneOf", n.Candidates)
}

type NotInFnNode[T comparable] struct {
	Candidates []T
}

func (n NotInFnNode[T]) Type() NodeType {
	return ndFuncNode
}
func (n NotInFnNode[T]) String() string {
	return formatCandidates("NotIn", n.Candidates)
}

type NotBlankFnNode struct{}

func (NotBlankFnNode) Type() NodeType { return ndFuncNode }
func (NotBlankFnNode) String() string { return "NotBlank()" }

type NotNilFnNode struct {
}

func (n NotNilFnNode) Type() NodeType {
	return ndFuncNode
}
func (n NotNilFnNode) String() string {
	return "NotNil()"
}

func formatCandidates[T comparable](name string, values []T) string {
	args := make([]string, len(values))
	for i, v := range values {
		args[i] = fmt.Sprintf("%#v", v)
	}
	return name + "(" + strings.Join(args, ",") + ")"
}

// NotStmt negates its operand.
type NotStmt struct {
	Child StmtNode
}

func (*NotStmt) Type() NodeType { return ndNotStmtNode }

func (n *NotStmt) String() string { return "!" + formatOperand(n.Child) }

func (n *NotStmt) Receive(child Node, lexer yyLexer) {
	if n.Child != nil {
		if lexer != nil {
			lexer.Error("negation takes one operand")
		}
		return
	}
	n.Child = asStmt(child)
}

// AndStmt holds the operands of a conjunction in source order.
type AndStmt struct {
	NameNode
	Children []StmtNode
}

func (*AndStmt) Type() NodeType { return ndAndStmtNode }

func (n *AndStmt) String() string { return joinChildren(n.Children, " and ") }

func (n *AndStmt) Receive(child Node, _ yyLexer) {
	if group, ok := child.(*AndStmt); ok {
		n.Children = append(n.Children, group.Children...)
	} else {
		n.Children = append(n.Children, asStmt(child))
	}
}

func joinAnd(left, right StmtNode) *AndStmt {
	group, ok := left.(*AndStmt)
	if !ok {
		group = &AndStmt{Children: []StmtNode{left}}
	}
	group.Receive(right, nil)
	return group
}

// OrStmt holds the operands of a disjunction in source order.
type OrStmt struct {
	Children []StmtNode
}

func (*OrStmt) Type() NodeType { return ndOrStmtNode }

func (n *OrStmt) String() string { return joinChildren(n.Children, " or ") }

func (n *OrStmt) Receive(child Node, _ yyLexer) {
	if group, ok := child.(*OrStmt); ok {
		n.Children = append(n.Children, group.Children...)
	} else {
		n.Children = append(n.Children, asStmt(child))
	}
}

func joinOr(left, right StmtNode) *OrStmt {
	group, ok := left.(*OrStmt)
	if !ok {
		group = &OrStmt{Children: []StmtNode{left}}
	}
	group.Receive(right, nil)
	return group
}

func joinChildren(children []StmtNode, op string) string {
	parts := make([]string, len(children))
	for i, child := range children {
		parts[i] = formatOperand(child)
	}
	return strings.Join(parts, op)
}

func formatOperand(child StmtNode) string {
	switch child.Type() {
	case ndAndStmtNode, ndOrStmtNode:
		return "(" + child.String() + ")"
	}
	return child.String()
}
