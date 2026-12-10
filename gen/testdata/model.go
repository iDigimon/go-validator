package fixture

type Label string
type Score int8
type Weights map[string]float64

type Entry struct {
	Label Label `validate:"StartsWith('中') or EndsWith('%') and NotIn('中禁用')"`
	Score Score `validate:"Range(min=-1,max=3) && OneOf(-1,1,3)"`
}

type Section struct {
	Required *Entry `validate:"NotNil"`
}

type Form struct {
	Absent  *int                `validate:"!NotNil"`
	Role    *string             `validate:"!(OneOf('guest') || OneOf('bot'))"`
	Names   []string            `validate:"NotBlank && Length(min=1,max=3)"`
	Groups  map[string][]*Entry `validate:"Length(min=0,max=2)"`
	Primary *Entry
	Section **Section
	Extra   struct {
		Code **Label `validate:"OneOf('OK')"`
	}
	Pair    [2]int  `validate:"Length(2) && NotBlank"`
	Weights Weights `validate:"NotBlank && Length(1)"`
	Price   float32 `validate:"NotIn(1,2)"`
	Alias   Label   `validate:"Range(min='a',max='z')"`
	Email   Label   `validate:"Regexp(Email)"`
	Website *string `validate:"Regexp(URL)"`
	IPv4    Label   `validate:"Regexp(ipv4)"`
	IPv6    string  `validate:"Regexp(IPv6)"`
	PIN     string  `validate:"Regexp(Numeric)"`
	Amount  string  `validate:"Regexp(Decimal)"`
	Bits    Label   `validate:"Regexp(Binary)"`
	Mode    string  `validate:"Regexp(Octal)"`
	Digest  string  `validate:"Regexp(Hexadecimal)"`
	Text    string  `validate:"Regexp(ASCII)"`
	Letters string  `validate:"Regexp(Alpha)"`
	Flag    string  `validate:"Regexp(Boolean)"`
	Skip    *Form   `validate:"-"`
}
