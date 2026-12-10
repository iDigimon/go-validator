%{
package validator
%}

%union {
	pos int
	s string
	i int64
	expr ExprNode
	stmt StmtNode
	bounds RangeFnNode
	strBounds StringRangeFnNode
	ss StringSlice
	ns NumberSlice
}

%token <s> tString
%token <i> tNumber
%token LPAREN LBRACK LBRACE COMMA PERIOD RPAREN RBRACK RBRACE SEMICOLON EQ QUOTE DQUOTE TILDE
%token kwRange kwOneOf kwNotIn kwMin kwMax kwNotNil kwLength kwAnd kwOr
%token <s> tName kwStartsWith kwEndsWith kwNotBlank kwRegexp
%token BANG

%type <stmt> Expression Primary
%type <expr> FnNode
%type <bounds> NumberBounds
%type <strBounds> StringBounds
%type <ns> NumberSlice
%type <ss> StringSlice
%type <s> Name StringValue

%start main

%%
main: Expression { yylex.(*lex).root = $1 }

Expression: Primary
| Expression kwAnd Primary { $$ = joinAnd($1, $3) }
| Expression kwOr Primary { $$ = joinOr($1, $3) }

Primary: FnNode { $$ = &ExprStmt{$1} }
| Name { $$ = &ExprStmt{&NameNode{s: $1, pos: $<pos>1}} }
| LPAREN Expression RPAREN { $$ = $2 }
| BANG Primary { $$ = &NotStmt{Child: $2} }

NumberBounds: kwMin EQ tNumber COMMA kwMax EQ tNumber { $$ = RangeFnNode{Min: $3, Max: $7} }
| kwMax EQ tNumber COMMA kwMin EQ tNumber { $$ = RangeFnNode{Min: $7, Max: $3} }

StringBounds: kwMin EQ StringValue COMMA kwMax EQ StringValue { $$ = StringRangeFnNode{Min: $3, Max: $7} }
| kwMax EQ StringValue COMMA kwMin EQ StringValue { $$ = StringRangeFnNode{Min: $7, Max: $3} }

// These function names remain valid bare identifiers outside a call.
Name: tName | kwStartsWith | kwEndsWith | kwRegexp

StringValue: tString | Name | kwNotBlank

StringSlice: StringValue { $$ = StringSlice{$1} }
| StringSlice COMMA StringValue { $$ = append($1, $3) }

NumberSlice: tNumber { $$ = NumberSlice{$1} }
| NumberSlice COMMA tNumber { $$ = append($1, $3) }

FnNode: kwRange LPAREN NumberBounds RPAREN { bounds := $3; $$ = &bounds }
| kwRange LPAREN StringBounds RPAREN { bounds := $3; $$ = &bounds }
| kwLength LPAREN tNumber RPAREN { $$ = &LengthFnNode{Length: $3} }
| kwLength LPAREN kwMin EQ tNumber RPAREN { $$ = &MinLengthFnNode{Min: $5} }
| kwLength LPAREN NumberBounds RPAREN { bounds := LengthRangeFnNode($3); $$ = &bounds }
| kwNotNil LPAREN RPAREN { $$ = &NotNilFnNode{} }
| kwNotNil { $$ = &NotNilFnNode{} }
| kwNotBlank LPAREN RPAREN { $$ = &NotBlankFnNode{} }
| kwNotBlank { $$ = &NotBlankFnNode{} }
| kwOneOf LPAREN NumberSlice RPAREN { $$ = &OneOfFnNode[int64]{Candidates: $3} }
| kwOneOf LPAREN StringSlice RPAREN { $$ = &OneOfFnNode[string]{Candidates: $3} }
| kwNotIn LPAREN NumberSlice RPAREN { $$ = &NotInFnNode[int64]{Candidates: $3} }
| kwNotIn LPAREN StringSlice RPAREN { $$ = &NotInFnNode[string]{Candidates: $3} }
| kwStartsWith LPAREN StringValue RPAREN { $$ = &StartsWithFnNode{Prefix: $3} }
| kwEndsWith LPAREN StringValue RPAREN { $$ = &EndsWithFnNode{Suffix: $3} }
| kwRegexp LPAREN Name RPAREN { $$ = &RegexpFnNode{Name: $3} }
