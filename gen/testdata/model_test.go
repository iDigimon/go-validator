package fixture

import (
	"strings"
	"testing"
)

func TestGeneratedValid(t *testing.T) {
	code := Label("OK")
	ptr := &code
	for _, tc := range []struct {
		name     string
		change   func(*Form)
		wantPath string
	}{
		{"valid", func(*Form) {}, ""},
		{"must be nil", func(f *Form) { f.Absent = new(int) }, "Form.Absent: !NotNil()"},
		{"allowed role", func(f *Form) { f.Role = new("member") }, ""},
		{"excluded role", func(f *Form) { f.Role = new("bot") }, `Form.Role: !(OneOf("guest") or OneOf("bot"))`},
		{"nil optional map", func(f *Form) { f.Groups = nil }, ""},
		{"at maximum map length", func(f *Form) { f.Groups["other"] = nil }, ""},
		{"above maximum map length", func(f *Form) { f.Groups["two"], f.Groups["three"] = nil, nil }, "Form.Groups:"},
		{"wrong exact map length", func(f *Form) { f.Weights["second"] = 0 }, "Form.Weights:"},
		{"nil nested slice", func(f *Form) { f.Groups["team"] = nil }, ""},
		{"nil inner struct pointer", func(f *Form) { f.Section = new(*Section) }, ""},
		{"missing required child", func(f *Form) {
			s := &Section{}
			f.Section = &s
		}, "Form.Section.Required:"},
		{"invalid child past two pointers", func(f *Form) {
			s := &Section{Required: &Entry{Label: "中", Score: 0}}
			f.Section = &s
		}, "Form.Section.Required.Score:"},
		{"skipped branch still checks siblings", func(f *Form) {
			f.Groups = nil
			f.Section = new(*Section)
			f.Alias = "0"
		}, "Form.Alias:"},
		{"empty slice", func(f *Form) { f.Names = nil }, "Form.Names:"},
		{"nested numeric rule", func(f *Form) { f.Groups["team"][1].Score = 0 }, "Form.Groups[team][1].Score:"},
		{"mixed logical operators", func(f *Form) { f.Groups["team"][1].Label = "中禁用" }, "Form.Groups[team][1].Label:"},
		{"nested pointer", func(f *Form) { f.Primary = &Entry{Label: "no"} }, "Form.Primary.Label:"},
		{"nil outer pointer", func(f *Form) { f.Extra.Code = nil }, "Form.Extra.Code:"},
		{"nil inner pointer", func(f *Form) { f.Extra.Code = new(*Label) }, "Form.Extra.Code:"},
		{"zero array", func(f *Form) { f.Pair = [2]int{} }, "Form.Pair:"},
		{"empty map", func(f *Form) { f.Weights = map[string]float64{} }, "Form.Weights:"},
		{"excluded numeric value", func(f *Form) { f.Price = 1 }, "Form.Price:"},
		{"string range", func(f *Form) { f.Alias = "0" }, "Form.Alias:"},
		{"invalid email", func(f *Form) { f.Email = "missing-domain@" }, "Form.Email: Regexp(Email)"},
		{"invalid URL", func(f *Form) { *f.Website = "/relative" }, "Form.Website: Regexp(URL)"},
		{"nil URL", func(f *Form) { f.Website = nil }, "Form.Website: Regexp(URL)"},
		{"invalid IPv4", func(f *Form) { f.IPv4 = "::1" }, "Form.IPv4: Regexp(ipv4)"},
		{"invalid IPv6", func(f *Form) { f.IPv6 = "192.0.2.1" }, "Form.IPv6: Regexp(IPv6)"},
		{"invalid PIN", func(f *Form) { f.PIN = "12a" }, "Form.PIN: Regexp(Numeric)"},
		{"invalid decimal", func(f *Form) { f.Amount = "1.5" }, "Form.Amount: Regexp(Decimal)"},
		{"invalid binary", func(f *Form) { f.Bits = "102" }, "Form.Bits: Regexp(Binary)"},
		{"invalid octal", func(f *Form) { f.Mode = "758" }, "Form.Mode: Regexp(Octal)"},
		{"invalid hexadecimal", func(f *Form) { f.Digest = "abcz" }, "Form.Digest: Regexp(Hexadecimal)"},
		{"non-ASCII text", func(f *Form) { f.Text = "你好" }, "Form.Text: Regexp(ASCII)"},
		{"mixed letters and digits", func(f *Form) { f.Letters = "go2" }, "Form.Letters: Regexp(Alpha)"},
		{"invalid boolean", func(f *Form) { f.Flag = "yes" }, "Form.Flag: Regexp(Boolean)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			website := "https://example.org/path"
			f := Form{
				Names: []string{""}, Groups: map[string][]*Entry{"team": {nil, {Label: "100%", Score: 3}}},
				Pair: [2]int{1}, Weights: map[string]float64{"v": 0}, Alias: "m",
				Email: "user+tag@example.org", Website: &website,
				IPv4: "192.0.2.1", IPv6: "2001:db8::1", PIN: "007", Text: "go!", Letters: "Go", Flag: "false",
				Amount: "009", Bits: "00101", Mode: "0755", Digest: "aB9F",
			}
			f.Skip = &f
			f.Extra.Code = &ptr
			tc.change(&f)
			err := f.Valid()
			if tc.wantPath == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.HasPrefix(err.Error(), tc.wantPath) {
				t.Fatalf("want error at %s, got %v", tc.wantPath, err)
			}
		})
	}
	if err := (*Form)(nil).Valid(); err == nil {
		t.Fatal("nil receiver passed")
	}
}
