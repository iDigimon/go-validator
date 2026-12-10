package gen

import (
	"fmt"
	"go/constant"
	"reflect"
	"strconv"
	"strings"

	"github.com/iDigimon/go-validator"
)

// regexpPresets maps case-insensitive tag names to Go validator functions.
var regexpPresets = map[string]string{
	"email": "Email", "url": "URL",
	"ipv4": "IPv4", "ipv6": "IPv6",
	"numeric": "Numeric", "ascii": "ASCII", "alpha": "Alpha", "boolean": "Boolean",
	"decimal": "Decimal", "binary": "Binary", "octal": "Octal", "hexadecimal": "Hexadecimal",
}

// failure emits a short-circuit Go condition that is true when the rule fails.
func (g *generator) failure(stmt validator.StmtNode, t modelType, value string) (string, error) {
	var children []validator.StmtNode
	var op string
	switch n := stmt.(type) {
	case *validator.ExprStmt:
		return g.predicate(n.ExprNode, t, value)
	case *validator.NotStmt:
		part, err := g.failure(n.Child, t, value)
		if err != nil {
			return "", err
		}
		return "!(" + part + ")", nil
	case *validator.AndStmt:
		children, op = n.Children, " || "
	case *validator.OrStmt:
		children, op = n.Children, " && "
	default:
		return "", fmt.Errorf("unknown statement %T", stmt)
	}
	parts := make([]string, 0, len(children))
	for _, child := range children {
		part, err := g.failure(child, t, value)
		if err != nil {
			return "", err
		}
		parts = append(parts, "("+part+")")
	}
	return "(" + strings.Join(parts, op) + ")", nil
}

func (g *generator) predicate(rule validator.ExprNode, t modelType, value string) (string, error) {
	switch rule.(type) {
	case *validator.NotNilFnNode:
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface, reflect.Chan, reflect.Func, reflect.UnsafePointer:
			return value + " == nil", nil
		}
	case *validator.NotBlankFnNode:
		switch {
		case t.Kind() == reflect.Map || t.Kind() == reflect.Slice:
			return "len(" + value + ") == 0", nil
		case t.Comparable():
			g.usesRules = true
			return g.qual + "CheckNotBlank(" + value + ") != nil", nil
		}
	default:
		// Each value predicate guards its own dereferences, including inside OR.
		if t.Kind() == reflect.Pointer {
			base, depth, err := indirect(t)
			if err != nil {
				return "", err
			}
			var guards []string
			for range depth {
				guards = append(guards, value+" == nil")
				value = "(*" + value + ")"
			}
			test, err := g.predicate(rule, base, value)
			if err != nil {
				return "", err
			}
			return "(" + strings.Join(append(guards, test), " || ") + ")", nil
		}
		switch n := rule.(type) {
		case *validator.LengthFnNode:
			return lengthFailure(t, value, n.Length, n.Length, true)
		case *validator.MinLengthFnNode:
			return lengthFailure(t, value, n.Min, 0, false)
		case *validator.LengthRangeFnNode:
			return lengthFailure(t, value, n.Min, n.Max, true)
		case *validator.RangeFnNode:
			if n.Min > n.Max {
				return "", fmt.Errorf("reversed bounds in %s", n)
			}
			return g.numericCall("Range", t, value, []int64{n.Min, n.Max})
		case *validator.OneOfFnNode[int64]:
			return g.numericCall("OneOf", t, value, n.Candidates)
		case *validator.NotInFnNode[int64]:
			return g.numericCall("NotIn", t, value, n.Candidates)
		case *validator.StringRangeFnNode:
			if n.Min > n.Max {
				return "", fmt.Errorf("reversed bounds in %s", n)
			}
			return g.stringCall("Range[string]", t, value, []string{n.Min, n.Max})
		case *validator.OneOfFnNode[string]:
			return g.stringCall("OneOf[string]", t, value, n.Candidates)
		case *validator.NotInFnNode[string]:
			return g.stringCall("NotIn[string]", t, value, n.Candidates)
		case *validator.StartsWithFnNode:
			return g.stringCall("StartsWith", t, value, []string{n.Prefix})
		case *validator.EndsWithFnNode:
			return g.stringCall("EndsWith", t, value, []string{n.Suffix})
		case *validator.RegexpFnNode:
			name, ok := regexpPresets[strings.ToLower(n.Name)]
			if !ok {
				return "", fmt.Errorf("unknown regexp preset %q", n.Name)
			}
			return g.stringCall(name, t, value, nil)
		case *validator.NameNode:
			return "", fmt.Errorf("unknown validation rule %q", n.String())
		}
	}
	return "", fmt.Errorf("%s is incompatible with %s", rule, t)
}

func lengthFailure(t modelType, value string, min, max int64, bounded bool) (string, error) {
	switch t.Kind() {
	case reflect.String, reflect.Slice, reflect.Map, reflect.Array, reflect.Chan:
	default:
		return "", fmt.Errorf("Length is incompatible with %s", t)
	}
	if min < 0 || (bounded && max < min) {
		return "", fmt.Errorf("invalid Length bounds")
	}
	size := "int64(len(" + value + "))"
	if !bounded {
		return fmt.Sprintf("%s < %d", size, min), nil
	}
	if min == max {
		return fmt.Sprintf("%s != %d", size, min), nil
	}
	return fmt.Sprintf("(%s < %d || %s > %d)", size, min, size, max), nil
}

func (g *generator) stringCall(name string, t modelType, value string, args []string) (string, error) {
	if t.Kind() != reflect.String {
		return "", fmt.Errorf("%s requires a string field, got %s", name, t)
	}
	literals := make([]string, len(args))
	for i, arg := range args {
		literals[i] = strconv.Quote(arg)
	}
	return g.call(name, literals, builtinValue(t, value)), nil
}

func (g *generator) numericCall(name string, t modelType, value string, args []int64) (string, error) {
	literals := make([]string, len(args))
	for i, arg := range args {
		var fits bool
		switch t.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			fits = constant.BitLen(constant.MakeInt64(arg)) < t.bits() || arg == -1<<(t.bits()-1)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			fits = arg >= 0 && constant.BitLen(constant.MakeInt64(arg)) <= t.bits()
		case reflect.Float32:
			_, fits = constant.Float32Val(constant.MakeInt64(arg))
		case reflect.Float64:
			_, fits = constant.Float64Val(constant.MakeInt64(arg))
		default:
			return "", fmt.Errorf("%s with integer arguments is incompatible with %s", name, t)
		}
		if !fits {
			return "", fmt.Errorf("%s argument %d cannot be represented exactly by %s", name, arg, t)
		}
		literals[i] = strconv.FormatInt(arg, 10)
	}
	base := t.Kind().String()
	return g.call(name+"["+base+"]", literals, builtinValue(t, value)), nil
}

func builtinValue(t modelType, value string) string {
	if !t.named() {
		return value
	}
	return t.Kind().String() + "(" + value + ")"
}

func (g *generator) call(name string, args []string, value string) string {
	g.usesRules = true
	return fmt.Sprintf("%s%s(%s)(%s) != nil", g.qual, name, strings.Join(args, ", "), value)
}
