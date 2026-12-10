package validator

import (
	"math"
	"net/netip"
	"regexp"
	"strings"
	"testing"
)

func TestOrderedRules(t *testing.T) {
	for _, tt := range []struct {
		name string
		rule func(float64) error
		want [5]bool // for -1, 0, 1, 2 and NaN
	}{
		{"Lt", Lt(1.0), [5]bool{true, true, false, false, false}},
		{"Lte", Lte(1.0), [5]bool{true, true, true, false, false}},
		{"Gt", Gt(0.0), [5]bool{false, false, true, true, false}},
		{"Gte", Gte(0.0), [5]bool{false, true, true, true, false}},
		{"Range", Range(0.0, 1.0), [5]bool{false, true, true, false, false}},
		{"ReversedRange", Range(1.0, 0.0), [5]bool{}},
		{"NaNBound", Range(0.0, math.NaN()), [5]bool{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for i, v := range []float64{-1, 0, 1, 2, math.NaN()} {
				if err := tt.rule(v); (err == nil) != tt.want[i] {
					t.Errorf("value %v: got %v, want valid=%t", v, err, tt.want[i])
				}
			}
		})
	}
}

func TestStringRange(t *testing.T) {
	rule := Range("aa", "bb")
	for _, tc := range []struct {
		value string
		valid bool
	}{{"a", false}, {"aa", true}, {"b", true}, {"bb", true}, {"bc", false}} {
		if err := rule(tc.value); (err == nil) != tc.valid {
			t.Errorf("Range(%q, %q)(%q) = %v", "aa", "bb", tc.value, err)
		}
	}
}

func TestRegexp(t *testing.T) {
	if Regexp(nil)("x") == nil {
		t.Fatal("nil regexp accepted")
	}
	rule := Regexp(regexp.MustCompile("^[a-z]+$"))
	if rule("ok") != nil || rule("123") == nil {
		t.Fatal("unexpected regexp result")
	}
}

func TestRegexpPresets(t *testing.T) {
	for _, tc := range []struct {
		name    string
		rule    func(string) error
		valid   []string
		invalid []string
	}{
		{
			name: "Email", rule: Email(),
			valid: []string{"a@b.co", "first.last+tag@sub.example.com", "O'Neil@EXAMPLE.org"},
			invalid: []string{"", "a@localhost", ".a@example.com", "a..b@example.com", "a.@example.com",
				"a@@example.com", "a@-example.org", "a@example..org", " a@example.org", "a@example.org\n"},
		},
		{
			name: "URL", rule: URL(),
			valid: []string{"https://example.com", "HTTP://localhost:8080/a%20b?q=go#top",
				"https://127.0.0.1/", "https://sub.example.com?q=x/y", "https://example.com#top"},
			invalid: []string{"", "/relative", "ftp://example.org", "https://", "https:///path",
				"https://a..b", "https://-bad.example", "https://host:abc", "https://host/a b",
				"https://host/%ZZ", "https://host/\n", "https://[::1]/"},
		},
		{
			name: "IPv4", rule: IPv4(),
			valid: []string{"0.0.0.0", "99.100.249.250", "192.0.2.1", "255.255.255.255"},
			invalid: []string{"", "256.0.0.1", "192.00.2.1", "127.1", "1.2.3.4.5",
				"::ffff:192.0.2.1", "192.0.2.1:80", "192.0.2.1/24", "192.0.2.1\n"},
		},
		{
			name: "IPv6", rule: IPv6(),
			valid: []string{"::", "::1", "2001:DB8::", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff",
				"::ffff:192.0.2.1", "1:2:3:4:5:6:192.0.2.1"},
			invalid: []string{"", ":", "1:::2", "1::2::3", "2001:db8:10000::", "g::",
				"192.0.2.1", "::ffff:256.0.2.1", "::ffff:192.00.2.1", "[::1]", "fe80::1%eth0", "::1/128"},
		},
		{
			name: "Numeric", rule: Numeric(),
			valid:   []string{"0", "00123", "9876543210"},
			invalid: []string{"", "-1", "+1", "1.0", "12e3", "１２", "12\n"},
		},
		{
			name: "Decimal", rule: Decimal(),
			valid:   []string{"0", "009", "123456789012345678901234567890"},
			invalid: []string{"", "a", "-1", "+1", "2.5", "1e2", "１２", "1_000"},
		},
		{
			name: "Binary", rule: Binary(),
			valid:   []string{"0", "1", "00101"},
			invalid: []string{"", "2", "102", "0b10", "-1", "10_01", "1\n"},
		},
		{
			name: "Octal", rule: Octal(),
			valid:   []string{"0", "7", "00751"},
			invalid: []string{"", "8", "79", "0o77", "+7", "7 1"},
		},
		{
			name: "Hexadecimal", rule: Hexadecimal(),
			valid:   []string{"0", "f", "00aF", "dEAdBEEF"},
			invalid: []string{"", "G", "0xFF", "-a", "ff_ee", "ＦＦ", "ff\n"},
		},
		{
			name: "ASCII", rule: ASCII(),
			valid:   []string{"", "Go 123!", "\x00\t\n\x7f"},
			invalid: []string{"é", "中文", "a\x80", "\xff"},
		},
		{
			name: "Alpha", rule: Alpha(),
			valid:   []string{"a", "Z", "Alpha"},
			invalid: []string{"", "a1", "a_b", "A Z", "É", "字", "a\n"},
		},
		{
			name: "Boolean", rule: Boolean(),
			valid:   []string{"true", "false"},
			invalid: []string{"", "True", "FALSE", "0", "1", " false", "true\n", "untrue"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, value := range tc.valid {
				if err := tc.rule(value); err != nil {
					t.Errorf("rejected %q: %v", value, err)
				}
			}
			for _, value := range tc.invalid {
				if tc.rule(value) == nil {
					t.Errorf("accepted %q", value)
				}
			}
		})
	}
}

// Exercise each possible position of "::", including cases with too many groups.
func TestIPv6Compression(t *testing.T) {
	for left := 0; left <= 8; left++ {
		for right := 0; right <= 8; right++ {
			prefix := strings.TrimSuffix(strings.Repeat("abcd:", left), ":") + "::"
			suffix := strings.Repeat("f:", right)
			for _, addr := range []string{prefix + strings.TrimSuffix(suffix, ":"), prefix + suffix + "192.0.2.1"} {
				parsed, err := netip.ParseAddr(addr)
				want := err == nil && parsed.Is6()
				if valid := IPv6()(addr) == nil; valid != want {
					t.Errorf("IPv6(%q): got valid=%t, want %t", addr, valid, want)
				}
			}
		}
	}
}

func TestStartsWithAndEndsWith(t *testing.T) {
	for _, tc := range []struct {
		value, part    string
		prefix, suffix bool
	}{
		{"北京大学", "北京", true, false},
		{"北京大学", "大学", false, true},
		{"北京大学", "京大", false, false},
		{"Go", "go", false, false},
		{".pdf", ".pdf", true, true},
		{"xpdf", ".pdf", false, false},
		{"Go", "", true, true},
		{"", "", true, true},
		{"", "a", false, false},
	} {
		if err := StartsWith(tc.part)(tc.value); (err == nil) != tc.prefix {
			t.Errorf("StartsWith(%q)(%q) = %v, want valid=%t", tc.part, tc.value, err, tc.prefix)
		}
		if err := EndsWith(tc.part)(tc.value); (err == nil) != tc.suffix {
			t.Errorf("EndsWith(%q)(%q) = %v, want valid=%t", tc.part, tc.value, err, tc.suffix)
		}
	}
}

func checkBlankValues[T any](t *testing.T, rule func(T) error, present T, blank ...T) {
	t.Helper()
	for _, value := range blank {
		if err := rule(value); err == nil {
			t.Errorf("expected blank %T to fail", value)
		}
	}
	if err := rule(present); err != nil {
		t.Errorf("expected nonblank %T to pass: %v", present, err)
	}
}

func TestNotBlank(t *testing.T) {
	type userID uint64
	type profile struct{ ID userID }

	checkBlankValues(t, NotBlank[string](), " ", "")
	checkBlankValues(t, NotBlank[int](), -1, 0)
	checkBlankValues(t, NotBlank[userID](), 1, 0)
	checkBlankValues(t, NotBlank[float32](), 0.5, 0)
	checkBlankValues(t, NotBlank[complex128](), 1i, 0)
	checkBlankValues(t, NotBlank[bool](), true, false)
	checkBlankValues(t, NotBlank[*int](), new(int), nil)
	checkBlankValues(t, NotBlank[chan int](), make(chan int), nil)
	checkBlankValues(t, NotBlank[[2]int](), [2]int{0, 1}, [2]int{})
	checkBlankValues(t, NotBlank[profile](), profile{ID: 1}, profile{})

	// An interface holding a typed nil is distinct from a nil interface.
	checkBlankValues(t, NotBlank[any](), any((*int)(nil)), nil)
}

func TestNotBlankCollections(t *testing.T) {
	type names []string
	type scores map[string][]int

	checkBlankValues(t, NotBlankSlice[names](), names{""}, nil, names{})
	checkBlankValues(t, NotBlankMap[scores](), scores{"a": nil}, nil, scores{})
}

func TestLengthMap(t *testing.T) {
	type groups map[int][]string
	for _, tc := range []struct {
		name     string
		min, max int
		value    groups
		valid    bool
	}{
		{"nil counts as zero", 0, 0, nil, true},
		{"allocated empty counts as zero", 0, 0, groups{}, true},
		{"below minimum", 1, 2, nil, false},
		{"at minimum with nil value", 1, 2, groups{1: nil}, true},
		{"at maximum", 1, 2, groups{1: {"a", "b", "c"}, 2: nil}, true},
		{"above maximum", 1, 2, groups{1: nil, 2: nil, 3: nil}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := LengthMap[groups](tc.min, tc.max)(tc.value); (err == nil) != tc.valid {
				t.Errorf("length %d, bounds [%d, %d]: got %v", len(tc.value), tc.min, tc.max, err)
			}
		})
	}
	if err := LengthMap[map[string]int](1, 1)(map[string]int{"score": 0}); err != nil {
		t.Fatal(err)
	}
}
