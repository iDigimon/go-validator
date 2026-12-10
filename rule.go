package validator

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Countable interface {
	~string | ~[]any | ~map[any]any | ~chan any | ~[0]any
}

func Lt[T cmp.Ordered](max T) func(v T) error {
	return func(v T) error {
		if v < max {
			return nil
		}
		return fmt.Errorf("value must be less than %v", max)
	}
}
func Gte[T cmp.Ordered](min T) func(v T) error {
	return func(v T) error {
		if v >= min {
			return nil
		}
		return fmt.Errorf("value must be greater than or equal to %v", min)
	}
}
func Lte[T cmp.Ordered](max T) func(v T) error {
	return func(v T) error {
		if v <= max {
			return nil
		}
		return fmt.Errorf("value must be less than or equal to %v", max)
	}
}
func Gt[T cmp.Ordered](min T) func(v T) error {
	return func(v T) error {
		if v > min {
			return nil
		}
		return fmt.Errorf("value must be greater than %v", min)
	}
}
func Equal[T cmp.Ordered](r T) func(v T) error {
	return func(v T) error {
		if r != v {
			return fmt.Errorf("value not equal [%v,%v]", r, v)
		}
		return nil
	}
}
func Range[T cmp.Ordered](min, max T) func(v T) error {
	return func(v T) error {
		if min <= v && v <= max {
			return nil
		}
		return fmt.Errorf("value out of range [%v, %v]", min, max)
	}
}
func OneOf[T comparable](candidates ...T) func(v T) error {
	return func(v T) error {
		if slices.Contains(candidates, v) {
			return nil
		}
		return fmt.Errorf("value %v is not one of %v", v, candidates)
	}
}
func Length[T Countable](min, max int) func(v T) error {
	check := Range(min, max)
	return func(v T) error {
		return check(len(v))
	}
}

// LengthMap checks the number of entries against inclusive bounds.
// A nil map has length zero.
func LengthMap[M ~map[K]V, K comparable, V any](min, max int) func(M) error {
	check := Range(min, max)
	return func(v M) error {
		return check(len(v))
	}
}

func NotIn[T comparable](candidates ...T) func(v T) error {
	return func(v T) error {
		if slices.Contains(candidates, v) {
			return errors.New("value is in")
		}
		return nil
	}
}

// NotBlank rejects the zero value of the declared comparable type T.
func NotBlank[T comparable]() func(T) error {
	return CheckNotBlank[T]
}

// CheckNotBlank checks a comparable value with T inferred from its argument.
func CheckNotBlank[T comparable](value T) error {
	var zero T
	return requireNonBlank(value != zero)
}

// NotBlankSlice requires at least one element, including for named slice types.
func NotBlankSlice[S ~[]E, E any]() func(S) error {
	return func(value S) error {
		return requireNonBlank(len(value) > 0)
	}
}

// NotBlankMap requires at least one entry, including for named map types.
func NotBlankMap[M ~map[K]V, K comparable, V any]() func(M) error {
	return func(value M) error {
		return requireNonBlank(len(value) > 0)
	}
}

func requireNonBlank(present bool) error {
	if present {
		return nil
	}
	return errors.New("value is blank")
}

// StartsWith checks for a literal, case-sensitive prefix.
func StartsWith(prefix string) func(string) error {
	return func(value string) error {
		if strings.HasPrefix(value, prefix) {
			return nil
		}
		return fmt.Errorf("value must start with %q", prefix)
	}
}

// EndsWith checks for a literal, case-sensitive suffix.
func EndsWith(suffix string) func(string) error {
	return func(value string) error {
		if strings.HasSuffix(value, suffix) {
			return nil
		}
		return fmt.Errorf("value must end with %q", suffix)
	}
}

const (
	emailAtom   = "[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+"
	domainLabel = `[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?`

	// EmailPattern matches an ASCII dot-atom address with a dotted domain.
	EmailPattern = "^" + emailAtom + `(?:\.` + emailAtom + `)*@` + domainLabel + `(?:\.` + domainLabel + `)+$`

	urlChar            = `(?:[A-Za-z0-9._~!$&'()*+,;=:@-]|%[0-9A-Fa-f]{2})`
	urlQueryOrFragment = `(?:` + urlChar + `|[/?])*`

	// URLPattern matches an absolute HTTP(S) URL with an ASCII hostname.
	URLPattern = `^(?i:https?)://` + domainLabel + `(?:\.` + domainLabel + `)*(?::[0-9]+)?` +
		`(?:/` + urlChar + `*)*(?:\?` + urlQueryOrFragment + `)?(?:#` + urlQueryOrFragment + `)?$`
)

var (
	emailRule = Regexp(regexp.MustCompile(EmailPattern))
	urlRule   = Regexp(regexp.MustCompile(URLPattern))
)

// Email returns the precompiled validator for EmailPattern.
func Email() func(string) error { return emailRule }

// URL returns the precompiled validator for URLPattern.
func URL() func(string) error { return urlRule }

func Regexp(reg *regexp.Regexp) func(v string) error {
	return func(v string) error {
		if reg == nil {
			return errors.New("nil regexp")
		}
		if !reg.MatchString(v) {
			return errors.New("value does not match regexp")
		}
		return nil
	}
}
func NotNil[T any]() func(v *T) error {
	return func(v *T) error {
		if v == nil {
			return errors.New("value is nil")
		}
		return nil
	}
}
