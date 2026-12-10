package gen

import (
	"fmt"
	"go/types"
	"iter"
	"reflect"
)

// Both entry points walk the same field metadata and emit the same rules.
type modelType interface {
	fmt.Stringer
	Kind() reflect.Kind
	Comparable() bool
	named() bool
	bits() int
	elem() modelType
	fields() iter.Seq[modelField]
}

type modelField struct {
	name, privatePkg string
	tag              reflect.StructTag
	typ              modelType
}

type reflectedType struct{ reflect.Type }

func (t reflectedType) named() bool     { return t.PkgPath() != "" }
func (t reflectedType) bits() int       { return t.Bits() }
func (t reflectedType) elem() modelType { return reflectedType{t.Elem()} }
func (t reflectedType) fields() iter.Seq[modelField] {
	return func(yield func(modelField) bool) {
		for f := range t.Fields() {
			if !yield(modelField{f.Name, f.PkgPath, f.Tag, reflectedType{f.Type}}) {
				return
			}
		}
	}
}

type sourceType struct {
	types.Type
	sizes types.Sizes
}

func (t sourceType) Comparable() bool { return types.Comparable(t.Type) }
func (t sourceType) named() bool {
	_, ok := types.Unalias(t.Type).(*types.Named)
	return ok
}
func (t sourceType) bits() int { return int(t.sizes.Sizeof(t.Type) * 8) }

var basicKinds = [...]reflect.Kind{
	types.Bool: reflect.Bool, types.Int: reflect.Int, types.Int8: reflect.Int8, types.Int16: reflect.Int16,
	types.Int32: reflect.Int32, types.Int64: reflect.Int64, types.Uint: reflect.Uint, types.Uint8: reflect.Uint8,
	types.Uint16: reflect.Uint16, types.Uint32: reflect.Uint32, types.Uint64: reflect.Uint64,
	types.Uintptr: reflect.Uintptr, types.Float32: reflect.Float32, types.Float64: reflect.Float64,
	types.Complex64: reflect.Complex64, types.Complex128: reflect.Complex128,
	types.String: reflect.String, types.UnsafePointer: reflect.UnsafePointer,
}

func (t sourceType) Kind() reflect.Kind {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return basicKinds[u.Kind()]
	case *types.Pointer:
		return reflect.Pointer
	case *types.Struct:
		return reflect.Struct
	case *types.Array:
		return reflect.Array
	case *types.Slice:
		return reflect.Slice
	case *types.Map:
		return reflect.Map
	case *types.Interface:
		return reflect.Interface
	case *types.Signature:
		return reflect.Func
	case *types.Chan:
		return reflect.Chan
	}
	return reflect.Invalid
}

func (t sourceType) elem() modelType {
	u := t.Underlying().(interface{ Elem() types.Type })
	return sourceType{types.Unalias(u.Elem()), t.sizes}
}

func (t sourceType) fields() iter.Seq[modelField] {
	return func(yield func(modelField) bool) {
		s := t.Underlying().(*types.Struct)
		for i := range s.NumFields() {
			f := s.Field(i)
			var privatePkg string
			if !f.Exported() && f.Pkg() != nil {
				privatePkg = f.Pkg().Path()
			}
			if !yield(modelField{f.Name(), privatePkg, reflect.StructTag(s.Tag(i)), sourceType{types.Unalias(f.Type()), t.sizes}}) {
				return
			}
		}
	}
}
